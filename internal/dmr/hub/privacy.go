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
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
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
//
// It reports keep false for a Privacy Indicator header of a call the hub
// deciphered: the header is hop-local signalling and the voice it announced
// is now clear, so nothing downstream may see it. Headers of a call the hub
// cannot decipher stay, so a repeater that holds the key still gets them.
func (h *Hub) decryptPrivacy(packet *models.Packet, sc *streamCodec) (keep bool) {
	if sc == nil {
		return true
	}
	raw := layer2.RawBurst(packet.DMRData)
	dt, isData := transcode.DataTypeOf(packet)
	if isData && dt == enums.DataTypePIHeader {
		payload, ok := raw.MMDVMHostPayload(dt)
		if !ok {
			return true
		}
		header, ok := privacy.ParseHeader(payload[:])
		if !ok {
			// A damaged header names no usable MI or key ID. Leaving the
			// stream as it was keeps a good chain running instead of
			// replacing it with a guess.
			slog.Warn("Ignoring a Privacy Indicator header with a bad checksum",
				"repeater", packet.Repeater, "stream", packet.StreamID)
			return true
		}
		if !header.IsRC4() {
			slog.Info("Ignoring a Privacy Indicator header for another algorithm",
				"repeater", packet.Repeater, "stream", packet.StreamID,
				"algorithm", header.Algorithm, "featureSet", header.FeatureSet)
			return true
		}
		// A header mid-call re-anchors the chain: that is what a radio sends
		// when it rekeys or when a receiver joins a call already in progress.
		if sc.privacySeen && sc.privacyKey != nil && sc.privacyKey.ID != header.KeyID {
			slog.Info("Enhanced Privacy call changed its key ID mid-call",
				"repeater", packet.Repeater, "stream", packet.StreamID,
				"from", sc.privacyKey.ID, "to", header.KeyID)
		}
		key, found := h.RepeaterPrivacyKey(packet.Repeater, header.KeyID)
		if !found {
			// A transparent relay (an IPSC repeater whose radios do the
			// privacy) carries the call without a key of its own. Any
			// configured key with this ID lets the hub decrypt for the
			// browser/web egress, which plays clear audio.
			key, found = h.PrivacyKeyByID(header.KeyID)
			if found {
				slog.Info("Enhanced Privacy call decrypted with a key configured on another repeater",
					"repeater", packet.Repeater, "keyID", header.KeyID, "stream", packet.StreamID)
			}
		}
		// The header names the key of this call. Keep it with the packet so
		// that an egress can encrypt towards every repeater that holds it,
		// instead of guessing from the destination's own key list.
		packet.PrivacyKeyID = header.KeyID
		sc.privacyKeyID = header.KeyID
		sc.privacySeen = true
		sc.privacyMI = header.MI
		sc.privacyTrack.SetHeaderMI(header.MI)
		sc.privacyMask = 0
		if !found {
			sc.privacyKey = nil
			slog.Info("Enhanced Privacy call without its key, leaving it encrypted",
				"repeater", packet.Repeater, "keyID", header.KeyID, "stream", packet.StreamID)
			return true
		}
		sc.privacyKey = &key
		slog.Info("Enhanced Privacy call has its key",
			"repeater", packet.Repeater, "keyID", header.KeyID, "stream", packet.StreamID)
		// The hub deciphered this call and now carries it clear, so the
		// header that announced the privacy has no downstream reader.
		return false
	}
	if sc.privacySeen {
		packet.PrivacyKeyID = sc.privacyKeyID
	}
	if !sc.privacySeen {
		// The call arrives clear of any Privacy Indicator header, because
		// the sender itself sends clear audio. Nameless clear calls stay
		// clear, but a call from a repeater that holds a configured key
		// goes out under that key, so an egress encrypts it on air and a
		// keyed radio can receive it (the browser hotspot case: the
		// browser plays clear AMBE and holds no cipher of its own).
		if keys := h.RepeaterPrivacyKeys(packet.Repeater); len(keys) > 0 {
			packet.PrivacyKeyID = keys[0].ID
		}
		return true
	}
	if sc.privacyKey != nil {
		// The hub deciphered this call: clear its privacy bit in the
		// headers it forwards, so no clear hop is told to expect privacy.
		// An egress that encrypts sets the bit for its own hop.
		clearPrivacyBit(packet)
	}
	if sc.privacyKey == nil || !transcode.IsVoice(packet) {
		// A call that this hub cannot decipher is forwarded as ciphertext so
		// that a repeater with the key gets it untouched.
		if sc.privacyKey == nil {
			packet.Encrypted = true
		}
		return true
	}
	idx := int(packet.DTypeOrVSeq)
	if idx < 0 || idx >= layer2.VoiceBurstsPerSuperframe {
		return true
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
		return true
	}
	raw.SetVoiceSlots(rebuilt.VoiceSlots())
	packet.DMRData = raw
	if idx == layer2.VoiceBurstsPerSuperframe-1 {
		advancePrivacyMI(sc, packet)
	}
	return true
}

// clearPrivacyBit clears the privacy bit of the Voice LC Header or the
// Terminator with LC of packet, leaving every other bit of its LC as sent.
// It is a no-op for any other packet. The LC is re-sealed with the same
// helper the header builders use, so it still passes its own check.
func clearPrivacyBit(packet *models.Packet) {
	dt, isData := transcode.DataTypeOf(packet)
	if !isData || (dt != enums.DataTypeVoiceLCHeader && dt != enums.DataTypeTerminatorWithLC) {
		return
	}
	raw := layer2.RawBurst(packet.DMRData)
	payload, ok := raw.MMDVMHostPayload(dt)
	if !ok {
		return
	}
	lc := pdu.LCBytes(payload[:9])
	so, ok := lc.ServiceOptions()
	if !ok || !so.IsPrivacy {
		return
	}
	so.IsPrivacy = false
	if err := lc.SetServiceOptions(so); err != nil {
		slog.Warn("Cannot clear the privacy bit of a deciphered call", "repeater", packet.Repeater, "stream", packet.StreamID, "error", err)
		return
	}
	code, err := lc.Codeword(dt)
	if err != nil {
		slog.Warn("Cannot rebuild a deciphered LC", "repeater", packet.Repeater, "stream", packet.StreamID, "error", err)
		return
	}
	syncSrc := layer2.SyncSourceBS
	if pattern, _ := raw.Sync(); pattern != 0 {
		if src, _, ok := layer2.SyncSourceOf(pattern); ok {
			syncSrc = src
		}
	}
	rebuilt, err := layer2.BuildDataBurst(code, dt, raw.SlotType().ColorCode, syncSrc)
	if err != nil {
		slog.Warn("Cannot rebuild the deciphered LC burst", "repeater", packet.Repeater, "stream", packet.StreamID, "error", err)
		return
	}
	packet.DMRData = rebuilt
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
