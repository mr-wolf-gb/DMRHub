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
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/dmrconst"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const privacyTestRepeater = 13000203

// privacyCall returns the PI header packet and the six encrypted voice bursts
// of one superframe, with the clear frames they hide.
func privacyCall(t *testing.T, key privacy.Key, mi uint32) (models.Packet, []models.Packet) {
	t.Helper()
	var clear [privacy.FramesPerSuperframe]vocoder.AMBEFrame
	for i := range clear {
		for b := range clear[i] {
			clear[i][b] = byte(i*7 + b + 1)
		}
		clear[i][6] &= 0x80 // a 49-bit frame leaves the last seven bits clear
	}
	header := privacy.Header{
		Algorithm:   privacy.AlgorithmRC4,
		FeatureSet:  privacy.FeatureSetDMRA,
		KeyID:       key.ID,
		MI:          mi,
		Destination: 16777215,
	}
	block := header.Bytes()
	rawHeader, err := layer2.BuildDataBurst(block, enums.DataTypePIHeader, 1, layer2.SyncSourceMS)
	require.NoError(t, err)

	ks := privacy.Keystream(key, mi, privacy.SuperframeBytes)
	packet := func(raw layer2.RawBurst, frame dmrconst.FrameType, value uint) models.Packet {
		return models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 13000003, Dst: 16777215,
			Repeater: privacyTestRepeater, GroupCall: true, FrameType: frame, DTypeOrVSeq: value,
			StreamID: 4242, DMRData: raw}
	}

	pi := packet(rawHeader, dmrconst.FrameDataSync, uint(enums.DataTypePIHeader))
	bursts := make([]models.Packet, 0, layer2.VoiceBurstsPerSuperframe)
	var slots [privacy.FramesPerSuperframe][9]byte
	for idx := 0; idx < layer2.VoiceBurstsPerSuperframe; idx++ {
		var three [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
		copy(three[:], clear[idx*3:idx*3+3])
		secret := make([]vocoder.AMBEFrame, 3)
		copy(secret, three[:])
		privacy.Apply(secret, ks[idx*3*privacy.FrameBytes:])
		var encrypted [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
		copy(encrypted[:], secret)
		raw, err := layer2.BuildVoiceBurst(encrypted, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceMS)
		require.NoError(t, err)
		got := raw.VoiceSlots()
		copy(slots[idx*layer2.VoiceSlotsPerBurst:], got[:])
		bursts = append(bursts, packet(raw, dmrconst.FrameVoice, uint(idx)))
	}
	// A radio repeats the next superframe's MI in the C3 bits.
	privacy.EmbedIV(&slots, privacy.AdvanceMI(mi))
	for idx := range bursts {
		raw := layer2.RawBurst(bursts[idx].DMRData)
		var three [layer2.VoiceSlotsPerBurst][9]byte
		copy(three[:], slots[idx*layer2.VoiceSlotsPerBurst:])
		raw.SetVoiceSlots(three)
		bursts[idx].DMRData = raw
	}
	return pi, bursts
}

// withoutC3 returns frame with the four C3 bits clear, which carry the
// embedded MI on air and are not voice.
func withoutC3(frame vocoder.AMBEFrame) vocoder.AMBEFrame {
	frame[5] &^= 0x07
	frame[6] &^= 0x80
	return frame
}

// TestDecryptPrivacyTakesTheKeyOfTheHeader checks that a stream whose repeater
// holds the key named by the PI header comes out as its clear frames, and that
// the MI advances once per superframe.
func TestDecryptPrivacyTakesTheKeyOfTheHeader(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	mi := uint32(0x0F21BBDC)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	pi, bursts := privacyCall(t, key, mi)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	require.NotNil(t, sc.privacyKey, "the header names a configured key")
	assert.Equal(t, mi, sc.privacyMI)

	// The call above was built with a single keystream, so rebuilding the
	// streams of one superframe with the same MI must match it.
	var want [privacy.FramesPerSuperframe]vocoder.AMBEFrame
	for i := range want {
		for b := range want[i] {
			want[i][b] = byte(i*7 + b + 1)
		}
		want[i][6] &= 0x80
	}
	for idx, burst := range bursts {
		h.decryptPrivacy(&burst, sc)
		frames, _ := layer2.RawBurst(burst.DMRData).AMBEFrames()
		for k := 0; k < layer2.VoiceSlotsPerBurst; k++ {
			assert.Equalf(t, withoutC3(want[idx*3+k]), withoutC3(frames[k]), "burst %d frame %d", idx, k)
		}
	}
	assert.Equal(t, privacy.AdvanceMI(mi), sc.privacyMI, "the MI advances after the last burst of the superframe")
	assert.True(t, sc.privacyTrack.Known())
}

// TestDecryptPrivacyResyncsOnTheEmbeddedMI checks that a verified embedded MI
// wins over a lost prediction, so that the next superframe decrypts even when
// the header chain was wrong.
func TestDecryptPrivacyResyncsOnTheEmbeddedMI(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	mi := uint32(0x0F21BBDC)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	pi, bursts := privacyCall(t, key, mi)
	// The header names something else, as a receiver that joined a damaged
	// stream would have heard. The embedded MI is the authority.
	wrong := mi ^ 0x00000001
	header := privacy.Header{
		Algorithm:   privacy.AlgorithmRC4,
		FeatureSet:  privacy.FeatureSetDMRA,
		KeyID:       key.ID,
		MI:          wrong,
		Destination: 16777215,
	}
	rawHeader, err := layer2.BuildDataBurst(header.Bytes(), enums.DataTypePIHeader, 1, layer2.SyncSourceMS)
	require.NoError(t, err)
	pi.DMRData = rawHeader

	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	assert.Equal(t, wrong, sc.privacyMI)

	for idx := range bursts {
		h.decryptPrivacy(&bursts[idx], sc)
	}
	assert.Equal(t, privacy.AdvanceMI(mi), sc.privacyMI, "the verified embedded MI resynchronizes the chain")
}

// TestDecryptPrivacyLeavesAnUnknownKeyEncrypted checks that a call whose key the
// repeater does not hold stays ciphertext and keeps its copy suppressed.
func TestDecryptPrivacyLeavesAnUnknownKeyEncrypted(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	other, err := privacy.ParseKey(7, "9988776655")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{other}})

	pi, bursts := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{encrypted: true}
	h.decryptPrivacy(&pi, sc)
	assert.Nil(t, sc.privacyKey, "a key under another ID is never used")

	before := bursts[0].DMRData
	h.decryptPrivacy(&bursts[0], sc)
	assert.Equal(t, before, bursts[0].DMRData, "the burst must not change")
}
