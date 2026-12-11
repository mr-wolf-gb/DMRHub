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
	"github.com/USA-RedDragon/DMRHub/internal/dmr/transcode"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
	"github.com/USA-RedDragon/dmrgo/v2/layer3"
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
	keep := h.decryptPrivacy(&pi, sc)
	assert.False(t, keep, "a deciphered PI header is dropped")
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

// TestDecryptPrivacyIgnoresADamagedHeader checks that a header whose CRC does
// not verify seeds nothing: neither a key nor an MI. The stream then stays
// ciphertext instead of being XORed with a guessed chain.
func TestDecryptPrivacyIgnoresADamagedHeader(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	header := privacy.Header{Algorithm: privacy.AlgorithmRC4, FeatureSet: privacy.FeatureSetDMRA,
		KeyID: key.ID, MI: 0x0F21BBDC, Destination: 16777215}
	block := header.Bytes()
	block[11] ^= 0xFF
	raw, err := layer2.BuildDataBurst(block, enums.DataTypePIHeader, 1, layer2.SyncSourceMS)
	require.NoError(t, err)
	damaged := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 13000003, Dst: 16777215,
		Repeater: privacyTestRepeater, GroupCall: true, FrameType: dmrconst.FrameDataSync,
		DTypeOrVSeq: uint(enums.DataTypePIHeader), StreamID: 4242, DMRData: raw}

	sc := &streamCodec{}
	h.decryptPrivacy(&damaged, sc)
	assert.Nil(t, sc.privacyKey)
	assert.False(t, sc.privacySeen, "a damaged header does not mark the stream as privacy")

	_, bursts := privacyCall(t, key, 0x0F21BBDC)
	before := bursts[0].DMRData
	h.decryptPrivacy(&bursts[0], sc)
	assert.Equal(t, before, bursts[0].DMRData, "the burst must stay ciphertext")
}

// TestDecryptPrivacyStampsAClearCallFromAKeyedSource checks that a stream
// that arrives with no PI header at all, from a repeater that holds a
// configured key, still carries that key ID. This is the browser hotspot
// case: the browser sends clear AMBE and holds no cipher of its own, so an
// egress that must deliver privacy to the radio behind the keyless SLR relay
// has to learn the key ID from the source.
func TestDecryptPrivacyStampsAClearCallFromAKeyedSource(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(1300194, cachedRepeater{keys: []privacy.Key{key}})

	// A clear LC header packet and a clear voice burst, neither with the
	// privacy bit: the browser hotspot sends both plain.
	lc, err := pdu.NewVoiceLCBytes(true, 16777215, 1947, layer3.ServiceOptions{})
	require.NoError(t, err)
	vt, err := layer2.NewVoiceTransmitter(&layer2.VoiceTransmitterOptions{LC: pdu.DecodeFullLinkControlBytes(lc), ColorCode: 1, Source: layer2.SyncSourceMS})
	require.NoError(t, err)
	header := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
		Repeater: 1300194, GroupCall: true, FrameType: dmrconst.FrameDataSync,
		DTypeOrVSeq: uint(enums.DataTypeVoiceLCHeader), StreamID: 99, DMRData: vt.Header()}
	voiceBursts, err := vt.AddSlots(make([][9]byte, layer2.VoiceSlotsPerBurst)...)
	require.NoError(t, err)
	voice := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
		Repeater: 1300194, GroupCall: true, FrameType: dmrconst.FrameVoiceSync,
		DTypeOrVSeq: 0, StreamID: 99, DMRData: voiceBursts[0]}

	sc := &streamCodec{}
	assert.True(t, h.decryptPrivacy(&header, sc))
	assert.Equal(t, uint8(35), header.PrivacyKeyID, "the clear LC of a keyed source must be stamped with the first key")
	assert.True(t, h.decryptPrivacy(&voice, sc))
	assert.Equal(t, uint8(35), voice.PrivacyKeyID, "the clear burst of a keyed source must be stamped too")
	assert.False(t, sc.privacySeen, "stamping a clear call must not invent a PI header")
	assert.False(t, voice.Encrypted, "a clear call stays clear for the hub")

	// A source with no configured keys stamps nothing, so the call can go
	// to a keyless destination clear.
	voice2 := voice
	voice2.Repeater = privacyTestRepeater
	voice2.PrivacyKeyID = 0
	assert.True(t, h.decryptPrivacy(&voice2, &streamCodec{}))
	assert.Zero(t, voice2.PrivacyKeyID, "a giver with no keys must not invent a key ID")
}

// privacyLC builds a Voice LC Header packet whose LC carries the given
// service options, as the radio behind the SLR relay sends it.
func privacyLC(t *testing.T, so layer3.ServiceOptions) models.Packet {
	t.Helper()
	lc, err := pdu.NewVoiceLCBytes(true, 16777215, 13000003, so)
	require.NoError(t, err)
	vt, err := layer2.NewVoiceTransmitter(&layer2.VoiceTransmitterOptions{LC: pdu.DecodeFullLinkControlBytes(lc), ColorCode: 1, Source: layer2.SyncSourceMS})
	require.NoError(t, err)
	return models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 13000003, Dst: 16777215,
		Repeater: privacyTestRepeater, GroupCall: true, FrameType: dmrconst.FrameDataSync,
		DTypeOrVSeq: uint(enums.DataTypeVoiceLCHeader), StreamID: 4242, DMRData: vt.Header()}
}

// TestDecryptPrivacyStripsPIAndLCPrivacyBit checks that a call the hub
// deciphered loses the privacy signalling it forwards: the PI header packet
// reports keep false so routing drops it, and the Voice LC Header (and its
// terminator) goes out with the privacy bit cleared. This is the fix for
// the browser hearing nothing: the browser has no ARC4 implementation and
// must receive a plain clear call.
func TestDecryptPrivacyStripsPIAndLCPrivacyBit(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	pi, bursts := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{}
	assert.False(t, h.decryptPrivacy(&pi, sc), "the deciphered PI header must not be forwarded")
	require.NotNil(t, sc.privacyKey)

	for idx := range bursts {
		assert.True(t, h.decryptPrivacy(&bursts[idx], sc), "voice keeps going")
	}

	lc := privacyLC(t, layer3.ServiceOptions{IsPrivacy: true})
	before, ok := transcode.HeaderLC(&lc)
	require.True(t, ok)
	require.True(t, transcode.Encrypted(before), "the LC starts with the privacy bit set")
	assert.True(t, h.decryptPrivacy(&lc, sc))
	after, ok := transcode.HeaderLC(&lc)
	require.True(t, ok, "the rebuilt LC must still pass its check")
	assert.False(t, transcode.Encrypted(after), "the deciphered LC must not ask for privacy")
	assert.Equal(t, before.FID(), after.FID(), "no other LC field but the privacy bit changes")

	// A call the hub cannot decipher keeps its bit and its PI header.
	other, err := privacy.ParseKey(7, "9988776655")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{other}})
	pi2, _ := privacyCall(t, key, 0x0F21BBDC)
	sc2 := &streamCodec{}
	assert.True(t, h.decryptPrivacy(&pi2, sc2), "a header with no key stays for a downstream that has it")
	lc2 := privacyLC(t, layer3.ServiceOptions{IsPrivacy: true})
	assert.True(t, h.decryptPrivacy(&lc2, sc2))
	kept, ok := transcode.HeaderLC(&lc2)
	require.True(t, ok)
	assert.True(t, transcode.Encrypted(kept), "an undeciphered call keeps its privacy bit")
}

// TestDecryptPrivacyTakesTheKeyIDOfTheHeader checks that a header selects its
// key by ID when the repeater holds several, rather than the first one.
func TestDecryptPrivacyTakesTheKeyIDOfTheHeader(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	spare, err := privacy.ParseKey(1, "11223344AA")
	require.NoError(t, err)
	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{spare, key}})

	pi, bursts := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	require.NotNil(t, sc.privacyKey)
	assert.Equal(t, uint8(35), sc.privacyKey.ID, "the header names key 35, not the lowest ID")

	h.decryptPrivacy(&bursts[0], sc)
	frames, _ := layer2.RawBurst(bursts[0].DMRData).AMBEFrames()
	assert.Equal(t, withoutC3(vocoder.AMBEFrame{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x00}), withoutC3(frames[0]))
}

// TestDecryptPrivacyReanchorsOnALaterHeader checks that a second PI header in
// the same call replaces the MI chain, which is what a rekey or a late entry
// looks like on air.
func TestDecryptPrivacyReanchorsOnALaterHeader(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	first := uint32(0x0F21BBDC)
	second := uint32(0x51C3A7E9)
	pi, bursts := privacyCall(t, key, first)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	for idx := range bursts {
		h.decryptPrivacy(&bursts[idx], sc)
	}
	assert.Equal(t, privacy.AdvanceMI(first), sc.privacyMI)

	pi2, bursts2 := privacyCall(t, key, second)
	h.decryptPrivacy(&pi2, sc)
	assert.Equal(t, second, sc.privacyMI, "the later header is authoritative for the new superframe")

	h.decryptPrivacy(&bursts2[0], sc)
	frames, _ := layer2.RawBurst(bursts2[0].DMRData).AMBEFrames()
	want := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x00}
	assert.Equal(t, withoutC3(vocoder.AMBEFrame(want)), withoutC3(frames[0]),
		"the first burst of the new chain decrypts with the header's MI")
}

// TestDecryptPrivacyKeepsTheKeyIDOnThePacket checks that the header's key ID
// travels with the packet, so that an IPSC egress can encrypt towards every
// repeater that holds that key instead of guessing.
func TestDecryptPrivacyKeepsTheKeyIDOnThePacket(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	pi, _ := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	require.NotNil(t, sc.privacyKey)
	assert.Equal(t, uint8(35), pi.PrivacyKeyID, "the packet must carry the key ID the header named")

	// A call that never showed a header has no key ID, and may go to a
	// repeater with no key in the clear.
	clearPacket := models.Packet{Repeater: privacyTestRepeater}
	assert.Zero(t, clearPacket.PrivacyKeyID)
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

// TestDecryptPrivacyFallsBackToAKeyOnAnotherRepeater checks that a call arriving
// from a transparent relay (no key of its own) is decrypted when any other
// repeater holds the key the PI header names, so the browser/web egress gets
// clear audio. This is the SLR 5500 case: the repeater has no EP key, the
// radios behind it do the privacy, and the key is configured on the browser
// hotspot repeater.
func TestDecryptPrivacyFallsBackToAKeyOnAnotherRepeater(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	// Key lives on another repeater (1300194), not on the source (13000203).
	h.repeaters.entries.Store(1300194, cachedRepeater{keys: []privacy.Key{key}})

	pi, bursts := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	require.NotNil(t, sc.privacyKey, "the call must decrypt with the key held by another repeater")
	assert.Equal(t, uint8(35), sc.privacyKey.ID)

	h.decryptPrivacy(&bursts[0], sc)
	frames, _ := layer2.RawBurst(bursts[0].DMRData).AMBEFrames()
	assert.Equal(t, withoutC3(vocoder.AMBEFrame{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x00}), withoutC3(frames[0]),
		"the first burst decrypts with the fallback key")
}

// TestDecryptPrivacyStampsTheKeyIDOnEveryPacket checks that after the PI
// header, every packet of the stream carries PrivacyKeyID, so egress key
// selection never has to guess from the destination's list.
func TestDecryptPrivacyStampsTheKeyIDOnEveryPacket(t *testing.T) {
	t.Parallel()
	h := NewHub(nil, nil, nil, nil)
	t.Cleanup(func() { h.Stop(t.Context()) })

	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	h.repeaters.entries.Store(privacyTestRepeater, cachedRepeater{keys: []privacy.Key{key}})

	pi, bursts := privacyCall(t, key, 0x0F21BBDC)
	sc := &streamCodec{}
	h.decryptPrivacy(&pi, sc)
	for idx := range bursts {
		h.decryptPrivacy(&bursts[idx], sc)
		assert.Equalf(t, uint8(35), bursts[idx].PrivacyKeyID, "burst %d must carry the call key ID", idx)
	}
}
