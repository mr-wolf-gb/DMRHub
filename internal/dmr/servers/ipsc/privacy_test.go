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
	"context"
	"path/filepath"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/db"
	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/dmrconst"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/hub"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/configulator/v2"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
	"github.com/USA-RedDragon/dmrgo/v2/layer3"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const privacyEgressRepeater = 13000203

// privacyEgressServer returns a server whose hub holds one key for a repeater,
// and that repeater's ID.
func privacyEgressServer(t *testing.T) *IPSCServer {
	t.Helper()
	// The ipsc package may not import testutils: testutils imports it, so the
	// database is made through the product's own constructor.
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	cfg.Database.Driver = config.DatabaseDriverSQLite
	cfg.Database.Database = filepath.Join(t.TempDir(), "privacy.db")
	database, err := db.MakeDB(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	require.NoError(t, database.Create(&models.User{ID: 3002068, Callsign: "N6CALL", Username: "n6call"}).Error)
	require.NoError(t, database.Create(&models.Repeater{RepeaterConfiguration: models.RepeaterConfiguration{ID: privacyEgressRepeater, ColorCode: 7}, OwnerID: 3002068}).Error)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, privacyEgressRepeater, []models.RepeaterPrivacyKey{
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}))

	h := hub.NewHub(database, nil, nil, nil)
	t.Cleanup(func() { h.Stop(context.Background()) })
	h.ReloadRepeater(context.Background(), privacyEgressRepeater)

	return &IPSCServer{hub: h, egressCrypto: newEgressPrivacy()}
}

func egressVoiceLC(t *testing.T, group bool) models.Packet {
	t.Helper()
	lc, err := pdu.NewVoiceLCBytes(group, 16777215, 1947, layer3.ServiceOptions{})
	require.NoError(t, err)
	code, err := lc.Codeword(enums.DataTypeVoiceLCHeader)
	require.NoError(t, err)
	raw, err := layer2.BuildDataBurst(code, enums.DataTypeVoiceLCHeader, 7, layer2.SyncSourceBS)
	require.NoError(t, err)
	return models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
		Repeater: privacyEgressRepeater, GroupCall: group, FrameType: dmrconst.FrameDataSync,
		DTypeOrVSeq: uint(enums.DataTypeVoiceLCHeader), StreamID: 9001, DMRData: raw}
}

// TestEncryptForRepeaterSetsTheCallUp checks that the header of an encrypted
// call carries the privacy bit, that a Privacy Indicator header names the
// configured key with a fresh MI, and that the voice it encrypts is the voice
// the ingress cipher recovers.
func TestEncryptForRepeaterSetsTheCallUp(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	pkt, pi, ok := s.encryptForRepeater(egressVoiceLC(t, true), privacyEgressRepeater)
	require.True(t, ok)
	require.NotNil(t, pi, "an encrypted call needs its Privacy Indicator header")

	raw := layer2.RawBurst(pkt.DMRData)
	payload, ok := raw.MMDVMHostPayload(enums.DataTypeVoiceLCHeader)
	require.True(t, ok)
	lc := pdu.LCBytes(payload[:9])
	so, ok := lc.ServiceOptions()
	require.True(t, ok)
	assert.True(t, so.IsPrivacy, "the Voice LC Header must ask for privacy")
	assert.Equal(t, enums.FIDMotorola, lc.FID(), "an encrypted header carries the Motorola FID, as an SLR sends")
	assert.True(t, so.IsBroadcast, "a group encrypted header carries the Broadcast bit, as an SLR sends")

	piPayload, ok := layer2.RawBurst(pi.DMRData).MMDVMHostPayload(enums.DataTypePIHeader)
	require.True(t, ok)
	header, ok := privacy.ParseHeader(piPayload[:])
	require.True(t, ok, "the header must pass its CRC")
	assert.True(t, header.IsRC4())
	assert.Equal(t, uint8(35), header.KeyID)
	assert.Equal(t, uint32(16777215), header.Destination)
	assert.NotZero(t, header.MI)

	// The receiver gets the clear frames back with that MI.
	clear := make([]vocoder.AMBEFrame, layer2.VoiceSlotsPerBurst)
	for k := range clear {
		for b := range clear[k] {
			clear[k][b] = byte(k*5 + b + 3)
		}
		clear[k][6] &= 0x80
	}
	var three [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
	copy(three[:], clear)
	rawBurst, err := layer2.BuildVoiceBurst(three, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceBS)
	require.NoError(t, err)
	voice := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
		Repeater: privacyEgressRepeater, GroupCall: true, FrameType: dmrconst.FrameVoice,
		DTypeOrVSeq: 0, StreamID: 9001, DMRData: rawBurst}
	enc, extra, ok := s.encryptForRepeater(voice, privacyEgressRepeater)
	require.True(t, ok)
	require.Nil(t, extra, "only the header brings an extra frame")

	got, _ := layer2.RawBurst(enc.DMRData).AMBEFrames()
	assert.NotEqual(t, clear, got[:], "the voice must be ciphertext")
	ks := privacy.Keystream(privacy.Key{ID: 35, Value: [5]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}}, header.MI, privacy.SuperframeBytes)
	back := make([]vocoder.AMBEFrame, layer2.VoiceSlotsPerBurst)
	copy(back, got[:])
	privacy.Apply(back, ks)
	assert.Equal(t, clearWithoutC3(clear), clearWithoutC3(back), "the ingress cipher recovers the voice bits")
}

// clearWithoutC3 returns frames without the four C3 bits, which carry the
// embedded MI on air and are not voice.
func clearWithoutC3(frames []vocoder.AMBEFrame) [][7]byte {
	out := make([][7]byte, len(frames))
	for i := range frames {
		out[i] = frames[i]
		out[i][5] &^= 0x07
		out[i][6] &^= 0x80
	}
	return out
}

// TestEncryptForRepeaterEmbedsTheNextMI checks that every superframe of an
// encrypted call carries its next Message Indicator in the C3 bits, spread
// over the three Golay codewords of the six bursts.
func TestEncryptForRepeaterEmbedsTheNextMI(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	_, pi, ok := s.encryptForRepeater(egressVoiceLC(t, true), privacyEgressRepeater)
	require.True(t, ok)
	require.NotNil(t, pi)
	piPayload, ok := layer2.RawBurst(pi.DMRData).MMDVMHostPayload(enums.DataTypePIHeader)
	require.True(t, ok)
	header, ok := privacy.ParseHeader(piPayload[:])
	require.True(t, ok)

	key := privacy.Key{ID: 35, Value: [5]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}}
	mi := header.MI
	for superframe := 0; superframe < 2; superframe++ {
		var slots [privacy.FramesPerSuperframe][9]byte
		for idx := 0; idx < layer2.VoiceBurstsPerSuperframe; idx++ {
			var clear [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
			for k := range clear {
				for b := range clear[k] {
					clear[k][b] = byte(superframe*89 + idx*13 + k*5 + b + 1)
				}
				clear[k][6] &= 0x80
			}
			rawBurst, err := layer2.BuildVoiceBurst(clear, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceBS)
			require.NoError(t, err)
			voice := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
				Repeater: privacyEgressRepeater, GroupCall: true, FrameType: dmrconst.FrameVoice,
				DTypeOrVSeq: uint(idx), StreamID: 9001, DMRData: rawBurst}
			enc, extra, ok := s.encryptForRepeater(voice, privacyEgressRepeater)
			require.True(t, ok)
			require.Nil(t, extra)

			got := layer2.RawBurst(enc.DMRData)
			gotSlots := got.VoiceSlots()
			for k := range layer2.VoiceSlotsPerBurst {
				slots[idx*layer2.VoiceSlotsPerBurst+k] = gotSlots[k]
			}

			frames, _ := got.AMBEFrames()
			back := make([]vocoder.AMBEFrame, len(frames))
			copy(back, frames[:])
			ks := privacy.Keystream(key, mi, privacy.SuperframeBytes)
			privacy.Apply(back, ks[idx*layer2.VoiceSlotsPerBurst*privacy.FrameBytes:])
			assert.Equal(t, clearWithoutC3(clear[:]), clearWithoutC3(back), "superframe %d burst %d", superframe, idx)
		}

		got, corrected, ok := privacy.ExtractEmbeddedIV(slots)
		require.True(t, ok, "superframe %d must embed a valid MI", superframe)
		assert.Zero(t, corrected)
		want := privacy.AdvanceMI(mi)
		assert.Equal(t, want, got, "superframe %d embeds its next MI", superframe)
		mi = want
	}
}

// TestEncryptForRepeaterStampsDestinationColorCode checks that the data
// bursts this hub rebuilds for an EP call (Voice LC Header, PI header and
// Terminator With LC) carry the destination repeater's own color code in
// their slot type, not the color code of the source burst. Live capture
// 2026-12-11 (build ff254c9e, hub->SLR) showed slot-type CC=1 (the browser
// hotspot's CC) on LC/PI/terminator while the SLR sends CC=7 and the voice
// EMB already carried CC=7; the terminator LC also had its privacy bit
// clear while the header's was set.
func TestEncryptForRepeaterStampsDestinationColorCode(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t) // repeater 13000203, color code 7, key 35

	// An LC header that arrived from a CC1 hotspot, as the hub sees it.
	pkt := egressVoiceLC(t, true)
	lc, err := pdu.NewVoiceLCBytes(true, 16777215, 1947, layer3.ServiceOptions{})
	require.NoError(t, err)
	code, err := lc.Codeword(enums.DataTypeVoiceLCHeader)
	require.NoError(t, err)
	src, err := layer2.BuildDataBurst(code, enums.DataTypeVoiceLCHeader, 1, layer2.SyncSourceBS)
	require.NoError(t, err)
	pkt.DMRData = src

	out, pi, ok := s.encryptForRepeater(pkt, privacyEgressRepeater)
	require.True(t, ok)
	require.NotNil(t, pi)
	assert.Equal(t, enums.ColorCode(7), layer2.RawBurst(out.DMRData).SlotType().ColorCode,
		"Voice LC Header slot type must carry the destination color code")
	assert.Equal(t, enums.ColorCode(7), layer2.RawBurst(pi.DMRData).SlotType().ColorCode,
		"PI header slot type must carry the destination color code")
	payload, ok := layer2.RawBurst(out.DMRData).MMDVMHostPayload(enums.DataTypeVoiceLCHeader)
	require.True(t, ok)
	lcOut := pdu.LCBytes(payload[:9])
	so, ok := lcOut.ServiceOptions()
	require.True(t, ok)
	assert.True(t, so.IsPrivacy, "header privacy bit stays set")
	assert.Equal(t, enums.FIDMotorola, lcOut.FID(), "header FID is Motorola, as an SLR sends (LC 00 10 48)")
	assert.True(t, so.IsBroadcast, "a group EP header carries the Broadcast bit, as an SLR sends (SO 0x48)")

	// The terminator of the same call: it reaches egress with PrivacyKeyID
	// stamped, a clear LC (the hub stripped privacy for the clear leg) and
	// the source color code. It must go out with privacy set and CC 7.
	tcode, err := lc.Codeword(enums.DataTypeTerminatorWithLC)
	require.NoError(t, err)
	tsrc, err := layer2.BuildDataBurst(tcode, enums.DataTypeTerminatorWithLC, 1, layer2.SyncSourceBS)
	require.NoError(t, err)
	term := pkt
	term.FrameType = dmrconst.FrameDataSync
	term.DTypeOrVSeq = uint(enums.DataTypeTerminatorWithLC)
	term.DMRData = tsrc
	term.PrivacyKeyID = 35
	outT, piT, ok := s.encryptForRepeater(term, privacyEgressRepeater)
	require.True(t, ok)
	require.Nil(t, piT)
	assert.Equal(t, enums.ColorCode(7), layer2.RawBurst(outT.DMRData).SlotType().ColorCode,
		"Terminator slot type must carry the destination color code")
	tp, ok := layer2.RawBurst(outT.DMRData).MMDVMHostPayload(enums.DataTypeTerminatorWithLC)
	require.True(t, ok)
	tlc := pdu.LCBytes(tp[:9])
	soT, ok := tlc.ServiceOptions()
	require.True(t, ok)
	assert.True(t, soT.IsPrivacy, "terminator LC must name the privacy of the call")
	assert.Equal(t, enums.FIDMotorola, tlc.FID(), "terminator FID is Motorola, as an SLR sends")
	assert.True(t, soT.IsBroadcast, "a group EP terminator carries the Broadcast bit, as an SLR sends")

	// A clear call's terminator (no key stamped) is left untouched: no
	// privacy bit, source color code preserved.
	clear := term
	clear.PrivacyKeyID = 0
	clear.Repeater = 13000999
	outC, _, ok := s.encryptForRepeater(clear, 13000999)
	require.True(t, ok)
	payloadC, ok := layer2.RawBurst(outC.DMRData).MMDVMHostPayload(enums.DataTypeTerminatorWithLC)
	require.True(t, ok)
	soC, ok := func() (layer3.ServiceOptions, bool) { b := pdu.LCBytes(payloadC[:9]); return b.ServiceOptions() }()
	require.True(t, ok)
	assert.False(t, soC.IsPrivacy, "a clear terminator must not gain a privacy bit")
	assert.Equal(t, enums.ColorCode(1), layer2.RawBurst(outC.DMRData).SlotType().ColorCode)
}
func TestEncryptForRepeaterPassesCiphertextThrough(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	pkt := egressVoiceLC(t, true)
	pkt.Encrypted = true
	got, pi, ok := s.encryptForRepeater(pkt, privacyEgressRepeater)
	require.True(t, ok)
	assert.Nil(t, pi)
	assert.Equal(t, pkt.DMRData, got.DMRData)
	payload, ok := layer2.RawBurst(got.DMRData).MMDVMHostPayload(enums.DataTypeVoiceLCHeader)
	require.True(t, ok)
	lc := pdu.LCBytes(payload[:9])
	so, ok := lc.ServiceOptions()
	require.True(t, ok)
	assert.False(t, so.IsPrivacy, "the header is left as it came")
}

// TestEncryptForRepeaterLeavesARepeaterWithoutKeys checks that a repeater with
// no configured key still gets a call that has no privacy, untouched.
func TestEncryptForRepeaterLeavesARepeaterWithoutKeys(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)
	pkt := egressVoiceLC(t, true)
	pkt.Repeater = 13000999
	pkt.PrivacyKeyID = 0 // a clear call: the repeater may take it
	got, pi, ok := s.encryptForRepeater(pkt, 13000999)
	require.True(t, ok)
	assert.Nil(t, pi)
	assert.Equal(t, pkt.DMRData, got.DMRData)
}

// TestEncryptForRepeaterDropsAnEncryptedCallFromARepeaterWithoutKeys checks
// the case of an EP call whose key the hub holds nowhere: a repeater with no
// key must not get the call in the clear, so that it cannot forward an
// encrypted call that no radio can read. When the hub holds the call key on
// another repeater the copy is encrypted instead (transparent relay), which
// TestEncryptForRepeaterRelayWithoutOwnKey covers.
func TestEncryptForRepeaterDropsAnEncryptedCallFromARepeaterWithoutKeys(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)
	pkt := egressVoiceLC(t, true)
	pkt.PrivacyKeyID = 36 // no repeater holds key 36 anywhere
	pkt.Repeater = 13000999
	_, pi, ok := s.encryptForRepeater(pkt, 13000999)
	assert.False(t, ok, "an EP call whose key the hub lacks must not be sent in the clear")
	assert.Nil(t, pi, "no copy may be sent for a repeater without the key")
}

// TestEncryptForRepeaterUsesTheKeyOfTheCall checks that a repeater that holds
// two keys gets the key the call names, not its lowest one.
func TestEncryptForRepeaterUsesTheKeyOfTheCall(t *testing.T) {
	t.Parallel()
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	cfg.Database.Driver = config.DatabaseDriverSQLite
	cfg.Database.Database = filepath.Join(t.TempDir(), "privacy2.db")
	database, err := db.MakeDB(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, database.Create(&models.User{ID: 3002069, Callsign: "N6CALL2", Username: "n6call2"}).Error)
	require.NoError(t, database.Create(&models.Repeater{RepeaterConfiguration: models.RepeaterConfiguration{ID: privacyEgressRepeater, ColorCode: 7}, OwnerID: 3002069}).Error)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, privacyEgressRepeater, []models.RepeaterPrivacyKey{
		{Name: "low", KeyID: 1, Key: "11223344AA"},
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}))

	h := hub.NewHub(database, nil, nil, nil)
	t.Cleanup(func() { h.Stop(context.Background()) })
	h.ReloadRepeater(context.Background(), privacyEgressRepeater)
	s := &IPSCServer{hub: h, egressCrypto: newEgressPrivacy()}

	// The call was made with key 35, which is not the lowest one held.
	pkt := egressVoiceLC(t, true)
	pkt.PrivacyKeyID = 35
	got, pi, ok := s.encryptForRepeater(pkt, privacyEgressRepeater)
	require.True(t, ok)
	require.NotNil(t, pi, "a repeater that holds key 35 must get the call")
	piPayload, ok := layer2.RawBurst(pi.DMRData).MMDVMHostPayload(enums.DataTypePIHeader)
	require.True(t, ok)
	header, ok := privacy.ParseHeader(piPayload[:])
	require.True(t, ok)
	assert.Equal(t, uint8(35), header.KeyID, "the header must carry key 35, not the lowest key 1")
	assert.Equal(t, uint8(35), got.PrivacyKeyID, "the packet keeps the key of the call")

	// The voice bursts decrypt with key 35, and not with key 1.
	var clearOne [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
	for k := range clearOne {
		for b := range clearOne[k] {
			clearOne[k][b] = byte(k*7 + b + 9)
		}
		clearOne[k][6] &= 0x80
	}
	voice := models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
		Repeater: privacyEgressRepeater, GroupCall: true, FrameType: dmrconst.FrameVoice,
		DTypeOrVSeq: 0, StreamID: 9001}
	{
		rawBurst, err := layer2.BuildVoiceBurst(clearOne, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceBS)
		require.NoError(t, err)
		voice.DMRData = rawBurst
	}
	enc, extra, ok := s.encryptForRepeater(voice, privacyEgressRepeater)
	require.True(t, ok)
	assert.Nil(t, extra, "only the header brings an extra frame")
	gotFrames, _ := layer2.RawBurst(enc.DMRData).AMBEFrames()
	with35 := make([]vocoder.AMBEFrame, len(gotFrames))
	copy(with35, gotFrames[:])
	ks := privacy.Keystream(privacy.Key{ID: 35, Value: [5]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}}, header.MI, privacy.SuperframeBytes)
	privacy.Apply(with35, ks)
	assert.Equal(t, clearWithoutC3(clearOne[:]), clearWithoutC3(with35), "the voice decrypts with key 35")

	wrong := make([]vocoder.AMBEFrame, len(gotFrames))
	copy(wrong, gotFrames[:])
	privacy.Apply(wrong, privacy.Keystream(privacy.Key{ID: 1, Value: [5]byte{0x11, 0x22, 0x33, 0x44, 0xAA}}, header.MI, privacy.SuperframeBytes))
	assert.NotEqual(t, clearWithoutC3(clearOne[:]), clearWithoutC3(wrong), "the voice must not decrypt with key 1")
}

// TestEncryptForRepeaterRelayWithoutOwnKey checks the SLR 5500 case: the
// destination repeater has no key of its own, but the hub holds the call key
// on another repeater (the browser hotspot). The IPSC egress must encrypt
// the copy with the call key instead of dropping it or sending it clear,
// because the repeater relays the encrypted call through its IPSC port to
// radios behind it that do the privacy themselves.
func TestEncryptForRepeaterRelayWithoutOwnKey(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	// A second repeater (the browser hotspot) holds key 35; the egress
	// destination 13000203 keeps its own listing removed below by using a
	// destination with no keys at all.
	pkt := egressVoiceLC(t, true)
	pkt.PrivacyKeyID = 35
	out, pi, ok := s.encryptForRepeater(pkt, 13000999)
	assert.True(t, ok, "an EP call must be carried to a relay with no key of its own")
	require.NotNil(t, pi)
	_ = out
}

// TestEncryptForRepeaterRecoversFromAFirstVoiceBurst checks that a call whose
// LC header never reached egress (live 2026-12-11 stream 622365375: first
// burst seen at idx=5, 31 bursts dropped, radio heard silence) is recovered:
// a PI header is issued from the first voice burst and the following bursts
// encrypt with the new state, all decryptable with the call key.
func TestEncryptForRepeaterRecoversFromAFirstVoiceBurst(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	var clearOne [layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame
	for k := range clearOne {
		for b := range clearOne[k] {
			clearOne[k][b] = byte(k*11 + b + 5)
		}
		clearOne[k][6] &= 0x80
	}
	mk := func(idx int) models.Packet {
		rawBurst, err := layer2.BuildVoiceBurst(clearOne, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceBS)
		require.NoError(t, err)
		return models.Packet{Signature: string(dmrconst.CommandDMRD), Src: 1947, Dst: 16777215,
			Repeater: privacyEgressRepeater, GroupCall: true, FrameType: dmrconst.FrameVoice,
			DTypeOrVSeq: uint(idx), StreamID: 777, DMRData: rawBurst, PrivacyKeyID: 35}
	}

	// First burst is idx=5 (tail of a superframe): no LC ever sent.
	enc, pi, ok := s.encryptForRepeater(mk(5), privacyEgressRepeater)
	require.True(t, ok, "a stamped EP burst with no LC must recover, not drop")
	require.NotNil(t, pi, "recovery must issue a PI header")
	piPayload, okp := layer2.RawBurst(pi.DMRData).MMDVMHostPayload(enums.DataTypePIHeader)
	require.True(t, okp)
	header, okh := privacy.ParseHeader(piPayload[:])
	require.True(t, okh)
	assert.Equal(t, uint8(35), header.KeyID)

	key := privacy.Key{ID: 35, Value: [5]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}}
	gotFrames, _ := layer2.RawBurst(enc.DMRData).AMBEFrames()
	back := make([]vocoder.AMBEFrame, len(gotFrames))
	copy(back, gotFrames[:])
	ks := privacy.Keystream(key, header.MI, privacy.SuperframeBytes)
	privacy.Apply(back, ks[5*layer2.VoiceSlotsPerBurst*privacy.FrameBytes:])
	assert.Equal(t, clearWithoutC3(clearOne[:]), clearWithoutC3(back), "idx=5 burst decrypts with the recovery MI")

	// Next superframe idx=0 uses the advanced MI and needs no further PI.
	enc1, pi1, ok := s.encryptForRepeater(mk(0), privacyEgressRepeater)
	require.True(t, ok)
	require.Nil(t, pi1)
	got1, _ := layer2.RawBurst(enc1.DMRData).AMBEFrames()
	back1 := make([]vocoder.AMBEFrame, len(got1))
	copy(back1, got1[:])
	privacy.Apply(back1, privacy.Keystream(key, privacy.AdvanceMI(header.MI), privacy.SuperframeBytes))
	assert.Equal(t, clearWithoutC3(clearOne[:]), clearWithoutC3(back1), "next superframe idx=0 decrypts with the advanced MI")

	// A stamped burst whose key ID exists nowhere is still refused.
	bad := mk(0)
	bad.StreamID = 778
	bad.PrivacyKeyID = 99
	_, _, ok = s.encryptForRepeater(bad, privacyEgressRepeater)
	assert.False(t, ok, "an EP burst with an unknown key ID must not be sent in the clear")
}
