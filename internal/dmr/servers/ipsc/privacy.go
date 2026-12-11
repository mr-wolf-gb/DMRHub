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

// dataColorCode returns the color code the repeater transmits on, for a
// data burst (Voice LC Header, PI header, terminator) that this hub rebuilds
// during encryption. Falls back to fallback (the color code of the burst as
// received) when the repeater has none configured.
func (s *IPSCServer) dataColorCode(repeaterID uint32, fallback enums.ColorCode) enums.ColorCode {
	if s.hub != nil {
		if dc, ok := s.hub.RepeaterColorCode(uint(repeaterID)); ok {
			return enums.ColorCode(dc)
		}
	}
	return fallback
}

// setLCPrivacy puts the EP signalling of a Motorola repeater into the LC:
// what an SLR 5500 sends in capture is LC octets 00 10 48 - FID Motorola
// (0x10, octet 1) and Service Options with the privacy bit and the
// Broadcast bit set (0x48, octet 2) - on the Voice LC Header and the
// Terminator With LC alike. The LC this hub received (a browser hotspot's
// synthesized LC) carries FID Standardized (0x00) and no Broadcast bit, so
// only setting the privacy bit left the rebuilt header 00 00 40. An SLR
// relaying to a radio behind it treats Enhanced Privacy signalling as
// Motorola-FID only - the PI header is 21 10 ..., algorithm 0x21 FID 0x10 -
// so a standardized-FID EP header is not put on air as a privacy call (RX
// activity, no decrypted audio on the DP4401, live 2026-12-11 ep7). Set the
// Motorola FID and, for a group call, the Broadcast bit, reseal, and
// rebuild the burst with cc, the color code of the repeater the call goes
// to. It reports false when the LC cannot be rebuilt, in which case the
// caller sends the packet as it arrived.
func setLCPrivacy(pkt models.Packet, dt enums.DataType, cc enums.ColorCode) (models.Packet, bool) {
	raw := layer2.RawBurst(pkt.DMRData)
	payload, ok := raw.MMDVMHostPayload(dt)
	if !ok {
		return pkt, false
	}
	lc := pdu.LCBytes(payload[:9])
	so, ok := lc.ServiceOptions()
	if !ok {
		return pkt, false
	}
	so.IsPrivacy = true
	if pkt.GroupCall {
		so.IsBroadcast = true
	}
	if err := lc.SetServiceOptions(so); err != nil {
		return pkt, false
	}
	lc.SetFID(enums.FIDMotorola)
	code, err := lc.Codeword(dt)
	if err != nil {
		return pkt, false
	}
	rebuilt, err := layer2.BuildDataBurst(code, dt, cc, layer2.SyncSourceBS)
	if err != nil {
		return pkt, false
	}
	pkt.DMRData = rebuilt
	return pkt, true
}

// encryptForRepeater encrypts the voice of pkt for a repeater, and returns the
// packet to send with the extra Privacy Indicator frame that must follow its
// Voice LC Header. A call that is already ciphertext because this hub has no
// key for it is forwarded untouched.
//
// The key of the call is the one its Privacy Indicator header named, kept in
// pkt.PrivacyKeyID when the hub saw it. Every repeater of the call is given
// that same key, not the lowest one it happens to hold, because a channel
// carries one active key and the list may hold spares. A repeater that does
// not hold that key is left without a copy of the call: sending it clear would
// put an encrypted call on air in the clear, which no radio can decode and
// which a repeater with a radio behind it would forward. A repeater that does
// not hold any key is therefore only sent the call when the call itself has no
// key, that is when pkt.PrivacyKeyID is zero.
//
// It reports false when the copy of pkt must not be sent to repeaterID at
// all, which is the case for an EP call whose key that repeater does not
// hold: the caller drops the packet instead of writing it out in the clear.
func (s *IPSCServer) encryptForRepeater(pkt models.Packet, repeaterID uint32) (models.Packet, *models.Packet, bool) {
	if s.hub == nil || s.egressCrypto == nil || pkt.Encrypted {
		return pkt, nil, true
	}
	keys := s.hub.RepeaterPrivacyKeys(uint(repeaterID))
	if len(keys) == 0 && pkt.PrivacyKeyID != 0 {
		// A repeater with no key listed can still carry an EP call when
		// the hub holds the call key anywhere: IPSC repeaters such as the
		// SLR 5500 relay the encrypted call through their IPSC port to
		// radios behind them that do the privacy themselves, without an
		// EP key in the repeater's own configuration. Encrypt with that
		// key below. Only when the hub has no key with this ID anywhere
		// is the copy refused, because sending it clear would put an
		// encrypted call on air in the clear.
		if k, ok := s.hub.PrivacyKeyByID(pkt.PrivacyKeyID); ok {
			keys = []privacy.Key{k}
		} else {
			return pkt, nil, false
		}
	}
	if len(keys) == 0 {
		return pkt, nil, true
	}
	dt, isData := transcode.DataTypeOf(&pkt)
	key := egressPrivacyStream{peer: repeaterID, slot: pkt.Slot, stream: pkt.StreamID}

	if isData && dt == enums.DataTypeVoiceLCHeader {
		// The call key is the header's key ID, or the first key of the
		// repeater when the hub never saw the header.
		callKey := keys[0]
		if pkt.PrivacyKeyID != 0 {
			for _, k := range keys {
				if k.ID == pkt.PrivacyKeyID {
					callKey = k
					break
				}
			}
			if callKey.ID != pkt.PrivacyKeyID {
				// The repeater does not hold the key of the call: no copy.
				return pkt, nil, false
			}
		}
		call := egressPrivacyCall{key: callKey, mi: randomMI()}
		s.egressCrypto.mu.Lock()
		s.egressCrypto.streams[key] = call
		s.egressCrypto.mu.Unlock()

		raw := layer2.RawBurst(pkt.DMRData)
		if rebuilt, done := setLCPrivacy(pkt, dt, s.dataColorCode(repeaterID, raw.SlotType().ColorCode)); done {
			pkt = rebuilt
		} else {
			return pkt, nil, true
		}

		header := privacy.Header{
			Algorithm:   privacy.AlgorithmRC4,
			FeatureSet:  privacy.FeatureSetDMRA,
			KeyID:       call.key.ID,
			MI:          call.mi,
			Destination: uint32(pkt.Dst),
		}
		block := header.Bytes()
		piBurst, err := layer2.BuildDataBurst(block, enums.DataTypePIHeader, s.dataColorCode(repeaterID, raw.SlotType().ColorCode), layer2.SyncSourceBS)
		if err != nil {
			slog.Warn("Cannot build a Privacy Indicator header", "repeater", repeaterID, "error", err)
			return pkt, nil, true
		}
		pi := pkt
		pi.FrameType = dmrconst.FrameDataSync
		pi.DTypeOrVSeq = uint(enums.DataTypePIHeader)
		pi.DMRData = piBurst
		slog.Info("Encrypting an outbound call", "repeater", repeaterID, "keyID", call.key.ID, "stream", pkt.StreamID)
		return pkt, &pi, true
	}

	if isData && dt == enums.DataTypeTerminatorWithLC {
		// The terminator of an EP call names the same privacy as its
		// header, as a Motorola repeater sends it. The hub stripped the
		// bit on the way to a clear egress, so put it back here and
		// stamp the color code the repeater transmits on.
		raw := layer2.RawBurst(pkt.DMRData)
		if rebuilt, done := setLCPrivacy(pkt, dt, s.dataColorCode(repeaterID, raw.SlotType().ColorCode)); done {
			pkt = rebuilt
		}
		return pkt, nil, true
	}

	if !transcode.IsVoice(&pkt) {
		return pkt, nil, true
	}
	idx := int(pkt.DTypeOrVSeq)
	if idx < 0 || idx >= layer2.VoiceBurstsPerSuperframe {
		slog.Info("Outbound privacy burst has no superframe position", "repeater", repeaterID, "idx", idx, "stream", pkt.StreamID)
		return pkt, nil, true
	}
	s.egressCrypto.mu.Lock()
	call, ok := s.egressCrypto.streams[key]
	if ok && idx == layer2.VoiceBurstsPerSuperframe-1 {
		s.egressCrypto.streams[key] = egressPrivacyCall{key: call.key, mi: privacy.AdvanceMI(call.mi)}
	}
	s.egressCrypto.mu.Unlock()
	var recoveryPI *models.Packet
	if !ok && pkt.PrivacyKeyID != 0 {
		// The LC header that normally starts the EP session never
		// reached egress (missed or reordered). Start a fresh session
		// here so the call is not silently dropped; the PI header tells
		// the radio which key/MI to use for this and following bursts.
		// The PI is returned alongside this voice burst and the normal
		// voice path below encrypts it with the new state.
		callKey := keys[0]
		for _, k := range keys {
			if k.ID == pkt.PrivacyKeyID {
				callKey = k
				break
			}
		}
		if callKey.ID != pkt.PrivacyKeyID {
			slog.Info("Outbound privacy burst has no call state and no matching key", "repeater", repeaterID, "idx", idx, "stream", pkt.StreamID, "slot", pkt.Slot)
			return pkt, nil, false
		}
		call = egressPrivacyCall{key: callKey, mi: randomMI()}
		s.egressCrypto.mu.Lock()
		// Another goroutine may have created state while we looked up the key.
		created := false
		if existing, exists := s.egressCrypto.streams[key]; exists {
			call = existing
		} else {
			if idx == layer2.VoiceBurstsPerSuperframe-1 {
				s.egressCrypto.streams[key] = egressPrivacyCall{key: call.key, mi: privacy.AdvanceMI(call.mi)}
			} else {
				s.egressCrypto.streams[key] = call
			}
			created = true
			slog.Info("Encrypting an outbound call from a mid-stream burst (missing LC header)", "repeater", repeaterID, "keyID", call.key.ID, "stream", pkt.StreamID, "idx", idx)
		}
		s.egressCrypto.mu.Unlock()
		if created {
			raw0 := layer2.RawBurst(pkt.DMRData)
			hdr := privacy.Header{Algorithm: privacy.AlgorithmRC4, FeatureSet: privacy.FeatureSetDMRA, KeyID: call.key.ID, MI: call.mi, Destination: uint32(pkt.Dst)}
			piBurst, err := layer2.BuildDataBurst(hdr.Bytes(), enums.DataTypePIHeader, s.dataColorCode(repeaterID, raw0.SlotType().ColorCode), layer2.SyncSourceBS)
			if err != nil {
				slog.Warn("Cannot build a Privacy Indicator header for mid-stream recovery", "repeater", repeaterID, "error", err)
				return pkt, nil, false
			}
			piPkt := pkt
			piPkt.FrameType = dmrconst.FrameDataSync
			piPkt.DTypeOrVSeq = uint(enums.DataTypePIHeader)
			piPkt.DMRData = piBurst
			recoveryPI = &piPkt
		}
		ok = true
	}
	if !ok {
		// No EP state and no key to start one with: the burst goes out
		// as it arrived (a clear call to a repeater that holds a key of
		// its own but has seen no LC for this stream yet).
		return pkt, nil, true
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
		return pkt, nil, true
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
	return pkt, recoveryPI, true
}
