// SPDX-License-Identifier: AGPL-3.0-or-later
// DMRHub - Run a DMR network server in a single binary
// Copyright (C) 2023-2026 Jacob McSwain
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

package hub

import (
	"log/slog"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/transcode"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
)

// decryptPrivacy takes the privacy of packet off a stream whose repeater has
// the key that a Privacy Indicator header named. The header carries the first
// Message Indicator of the call; each superframe after it advances the MI, so
// the keystream of a burst comes from the burst's place in the superframe.
// A stream without a configured key is left alone and stays ciphertext.
//
// The MIC and the FEC stay untouched: only the 49-bit voice frames are XORed,
// which is what makes the call readable for the transcoder and the web radio.
func (h *Hub) decryptPrivacy(packet *models.Packet, sc *streamCodec) {
	if sc == nil {
		return
	}
	raw := layer2.RawBurst(packet.DMRData)
	dt, isData := transcode.DataTypeOf(packet)
	if isData && dt == enums.DataTypePIHeader {
		payload, ok := raw.MMDVMHostPayload(dt)
		if !ok {
			return
		}
		header, ok := privacy.ParseHeader(payload[:])
		if !ok || !header.IsRC4() {
			return
		}
		key, found := h.RepeaterPrivacyKey(packet.Repeater, header.KeyID)
		sc.privacySeen = true
		sc.privacyMI = header.MI
		if !found {
			sc.privacyKey = nil
			slog.Info("Enhanced Privacy call without its key, leaving it encrypted",
				"repeater", packet.Repeater, "keyID", header.KeyID, "stream", packet.StreamID)
			return
		}
		sc.privacyKey = &key
		slog.Info("Enhanced Privacy call has its key",
			"repeater", packet.Repeater, "keyID", header.KeyID, "stream", packet.StreamID)
		return
	}
	if sc.privacyKey == nil || !sc.privacySeen || !transcode.IsVoice(packet) {
		// A call that this hub cannot decipher is forwarded as ciphertext so
		// that a repeater with the key gets it untouched.
		if sc.privacySeen && sc.privacyKey == nil {
			packet.Encrypted = true
		}
		return
	}
	idx := int(packet.DTypeOrVSeq)
	if idx < 0 || idx >= layer2.VoiceBurstsPerSuperframe {
		return
	}
	frames, _ := raw.AMBEFrames()
	out := make([]vocoder.AMBEFrame, len(frames))
	copy(out, frames[:])
	ks := privacy.Keystream(*sc.privacyKey, sc.privacyMI, privacy.SuperframeBytes)
	privacy.Apply(out, ks[idx*layer2.VoiceSlotsPerBurst*privacy.FrameBytes:])
	for i := range frames {
		frames[i] = out[i]
	}
	rebuilt, err := layer2.BuildVoiceBurst(frames, enums.VoiceBurstA, raw.EMB(), [4]byte{}, layer2.SyncSourceBS)
	if err != nil {
		slog.Warn("Cannot rebuild a decrypted voice burst", "stream", packet.StreamID, "error", err)
		return
	}
	raw.SetVoiceSlots(rebuilt.VoiceSlots())
	packet.DMRData = raw
	if idx == layer2.VoiceBurstsPerSuperframe-1 {
		sc.privacyMI = privacy.AdvanceMI(sc.privacyMI)
	}
}
