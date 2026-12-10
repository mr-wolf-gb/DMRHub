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

package ipsc

import (
	"crypto/rand"
	"log/slog"
	"sync"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/dmrconst"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/transcode"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
)

// egressPrivacyStream identifies one call on one timeslot of one repeater.
type egressPrivacyStream struct {
	peer   uint32
	slot   bool
	stream uint
}

// egressPrivacyCall is the key and the Message Indicator of an outbound call.
type egressPrivacyCall struct {
	key privacy.Key
	mi  uint32
}

// egressPrivacy keeps the cipher state of the calls that go out encrypted.
type egressPrivacy struct {
	mu      sync.Mutex
	streams map[egressPrivacyStream]egressPrivacyCall
}

func newEgressPrivacy() *egressPrivacy {
	return &egressPrivacy{streams: map[egressPrivacyStream]egressPrivacyCall{}}
}

// randomMI returns a Message Indicator for a new outbound call. Zero is not
// used, so an all-zero MI means "no call".
func randomMI() uint32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 1
	}
	mi := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	if mi == 0 {
		mi = 1
	}
	return mi
}

// encryptForRepeater encrypts the voice of pkt for a repeater that has privacy
// keys, and returns the packet to send with the extra Privacy Indicator frame
// that must follow its Voice LC Header. A call that is already ciphertext
// because this hub has no key for it is forwarded untouched.
//
// The key ID is the lowest one configured for the repeater: a channel carries
// one active key, and the list holds the spare ones.
func (s *IPSCServer) encryptForRepeater(pkt models.Packet, repeaterID uint32) (models.Packet, *models.Packet) {
	if s.hub == nil || s.egressCrypto == nil || pkt.Encrypted {
		return pkt, nil
	}
	keys := s.hub.RepeaterPrivacyKeys(uint(repeaterID))
	if len(keys) == 0 {
		return pkt, nil
	}
	dt, isData := transcode.DataTypeOf(&pkt)
	key := egressPrivacyStream{peer: repeaterID, slot: pkt.Slot, stream: pkt.StreamID}

	if isData && dt == enums.DataTypeVoiceLCHeader {
		call := egressPrivacyCall{key: keys[0], mi: randomMI()}
		s.egressCrypto.mu.Lock()
		s.egressCrypto.streams[key] = call
		s.egressCrypto.mu.Unlock()

		raw := layer2.RawBurst(pkt.DMRData)
		payload, ok := raw.MMDVMHostPayload(dt)
		if !ok {
			return pkt, nil
		}
		lc := pdu.LCBytes(payload[:9])
		so, ok := lc.ServiceOptions()
		if !ok {
			return pkt, nil
		}
		so.IsPrivacy = true
		octet, err := so.Encode()
		if err != nil {
			slog.Warn("Cannot set the privacy bit of an outbound call", "repeater", repeaterID, "error", err)
			return pkt, nil
		}
		lc[2] = octet[0]
		code, err := lc.Codeword(dt)
		if err != nil {
			slog.Warn("Cannot encode an encrypted Voice LC Header", "repeater", repeaterID, "error", err)
			return pkt, nil
		}
		rebuilt, err := layer2.BuildDataBurst(code, dt, raw.SlotType().ColorCode, layer2.SyncSourceBS)
		if err != nil {
			slog.Warn("Cannot rebuild an encrypted Voice LC Header", "repeater", repeaterID, "error", err)
			return pkt, nil
		}
		pkt.DMRData = rebuilt

		header := privacy.Header{
			Algorithm:   privacy.AlgorithmRC4,
			FeatureSet:  privacy.FeatureSetDMRA,
			KeyID:       call.key.ID,
			MI:          call.mi,
			Destination: uint32(pkt.Dst),
		}
		block := header.Bytes()
		piBurst, err := layer2.BuildDataBurst(block, enums.DataTypePIHeader, raw.SlotType().ColorCode, layer2.SyncSourceBS)
		if err != nil {
			slog.Warn("Cannot build a Privacy Indicator header", "repeater", repeaterID, "error", err)
			return pkt, nil
		}
		pi := pkt
		pi.FrameType = dmrconst.FrameDataSync
		pi.DTypeOrVSeq = uint(enums.DataTypePIHeader)
		pi.DMRData = piBurst
		slog.Info("Encrypting an outbound call", "repeater", repeaterID, "keyID", call.key.ID, "stream", pkt.StreamID)
		return pkt, &pi
	}

	if !transcode.IsVoice(&pkt) {
		return pkt, nil
	}
	idx := int(pkt.DTypeOrVSeq)
	if idx < 0 || idx >= layer2.VoiceBurstsPerSuperframe {
		slog.Info("Outbound privacy burst has no superframe position", "repeater", repeaterID, "idx", idx, "stream", pkt.StreamID)
		return pkt, nil
	}
	s.egressCrypto.mu.Lock()
	call, ok := s.egressCrypto.streams[key]
	if ok && idx == layer2.VoiceBurstsPerSuperframe-1 {
		s.egressCrypto.streams[key] = egressPrivacyCall{key: call.key, mi: privacy.AdvanceMI(call.mi)}
	}
	s.egressCrypto.mu.Unlock()
	if !ok {
		slog.Info("Outbound privacy burst has no call state", "repeater", repeaterID, "idx", idx, "stream", pkt.StreamID, "slot", pkt.Slot)
		return pkt, nil
	}
	raw := layer2.RawBurst(pkt.DMRData)
	frames, _ := raw.AMBEFrames()
	out := make([]vocoder.AMBEFrame, len(frames))
	copy(out, frames[:])
	ks := privacy.Keystream(call.key, call.mi, privacy.SuperframeBytes)
	privacy.Apply(out, ks[idx*layer2.VoiceSlotsPerBurst*privacy.FrameBytes:])
	for i := range frames {
		frames[i] = out[i]
	}
	rebuilt, err := layer2.BuildVoiceBurst(frames, enums.VoiceBurstA, raw.EMB(), [4]byte{}, layer2.SyncSourceBS)
	if err != nil {
		slog.Warn("Cannot rebuild an encrypted voice burst", "repeater", repeaterID, "error", err)
		return pkt, nil
	}
	// A radio that missed the Privacy Indicator header joins the call from the
	// next superframe's MI in the C3 bits of these frames. Every burst of the
	// superframe carries the same MI, spread over three Golay codewords.
	nibs := privacy.IVNibbles(privacy.AdvanceMI(call.mi))
	slots := rebuilt.VoiceSlots()
	for k := range layer2.VoiceSlotsPerBurst {
		privacy.SetIVNibble(&slots[k], nibs[idx*layer2.VoiceSlotsPerBurst+k])
	}
	raw.SetVoiceSlots(slots)
	pkt.DMRData = raw
	return pkt, nil
}
