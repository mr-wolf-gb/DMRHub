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
		if !ok {
			// A damaged header names no usable MI or key ID. Leaving the
			// stream as it was keeps a good chain running instead of
			// replacing it with a guess.
			slog.Warn("Ignoring a Privacy Indicator header with a bad checksum",
				"repeater", packet.Repeater, "stream", packet.StreamID)
			return
		}
		if !header.IsRC4() {
			slog.Info("Ignoring a Privacy Indicator header for another algorithm",
				"repeater", packet.Repeater, "stream", packet.StreamID,
				"algorithm", header.Algorithm, "featureSet", header.FeatureSet)
			return
		}
		// A header mid-call re-anchors the chain: that is what a radio sends
		// when it rekeys or when a receiver joins a call already in progress.
		if sc.privacySeen && sc.privacyKey != nil && sc.privacyKey.ID != header.KeyID {
			slog.Info("Enhanced Privacy call changed its key ID mid-call",
				"repeater", packet.Repeater, "stream", packet.StreamID,
				"from", sc.privacyKey.ID, "to", header.KeyID)
		}
		key, found := h.RepeaterPrivacyKey(packet.Repeater, header.KeyID)
		sc.privacySeen = true
		sc.privacyMI = header.MI
		sc.privacyTrack.SetHeaderMI(header.MI)
		sc.privacyMask = 0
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
	// Keep the on-air frames before the rebuild overwrites them: the four C3
	// bits of each one are the fragments of the next superframe's MI.
	if idx == 0 {
		sc.privacyMask = 0
	}
	slots := raw.VoiceSlots()
	for k := range layer2.VoiceSlotsPerBurst {
		sc.privacySlots[idx*layer2.VoiceSlotsPerBurst+k] = slots[k]
	}
	sc.privacyMask |= 1 << uint(idx) //nolint:gosec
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
		advancePrivacyMI(sc, packet)
	}
}

// advancePrivacyMI moves the stream to the MI of its next superframe. A radio
// repeats the next MI in the C3 bits of the superframe it just sent, so a
// verified embedded value is authoritative; the LFSR only fills in when the
// codewords are damaged or a burst is missing. The tracker keeps the chain
// across a missed superframe and a late entry.
func advancePrivacyMI(sc *streamCodec, packet *models.Packet) {
	var embedded uint32
	var corrected int
	ok := false
	if sc.privacyMask == 1<<layer2.VoiceBurstsPerSuperframe-1 {
		embedded, corrected, ok = privacy.ExtractEmbeddedIV(sc.privacySlots)
	}
	before := sc.privacyTrack.Mismatches
	if sc.privacyTrack.Known() || ok {
		sc.privacyTrack.Next(embedded, ok, corrected)
	}
	if next, known := sc.privacyTrack.NextMI(); known {
		sc.privacyMI = next
	} else {
		sc.privacyMI = privacy.AdvanceMI(sc.privacyMI)
	}
	slog.Debug("Enhanced Privacy superframe MI",
		"repeater", packet.Repeater, "stream", packet.StreamID,
		"mask", sc.privacyMask, "embedded", ok, "corrected", corrected,
		"mi", sc.privacyMI, "known", sc.privacyTrack.Known(),
		"mismatches", sc.privacyTrack.Mismatches, "predicted", sc.privacyTrack.Predicted)
	if sc.privacyTrack.Mismatches > before {
		slog.Info("Enhanced Privacy embedded MI disagreed with its prediction",
			"repeater", packet.Repeater, "stream", packet.StreamID,
			"embedded", ok, "corrected", corrected,
			"mismatches", sc.privacyTrack.Mismatches,
			"predicted", sc.privacyTrack.Predicted)
	}
}
