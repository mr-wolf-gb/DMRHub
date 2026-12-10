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

	pkt, pi := s.encryptForRepeater(egressVoiceLC(t, true), privacyEgressRepeater)
	require.NotNil(t, pi, "an encrypted call needs its Privacy Indicator header")

	raw := layer2.RawBurst(pkt.DMRData)
	payload, ok := raw.MMDVMHostPayload(enums.DataTypeVoiceLCHeader)
	require.True(t, ok)
	lc := pdu.LCBytes(payload[:9])
	so, ok := lc.ServiceOptions()
	require.True(t, ok)
	assert.True(t, so.IsPrivacy, "the Voice LC Header must ask for privacy")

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
	enc, extra := s.encryptForRepeater(voice, privacyEgressRepeater)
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

	_, pi := s.encryptForRepeater(egressVoiceLC(t, true), privacyEgressRepeater)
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
			enc, extra := s.encryptForRepeater(voice, privacyEgressRepeater)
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

// TestEncryptForRepeaterPassesCiphertextThrough checks that a call this hub
// cannot read is not encrypted a second time.
func TestEncryptForRepeaterPassesCiphertextThrough(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)

	pkt := egressVoiceLC(t, true)
	pkt.Encrypted = true
	got, pi := s.encryptForRepeater(pkt, privacyEgressRepeater)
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
// no configured key gets its calls as they are.
func TestEncryptForRepeaterLeavesARepeaterWithoutKeys(t *testing.T) {
	t.Parallel()
	s := privacyEgressServer(t)
	pkt := egressVoiceLC(t, true)
	pkt.Repeater = 13000999
	got, pi := s.encryptForRepeater(pkt, 13000999)
	assert.Nil(t, pi)
	assert.Equal(t, pkt.DMRData, got.DMRData)
}
