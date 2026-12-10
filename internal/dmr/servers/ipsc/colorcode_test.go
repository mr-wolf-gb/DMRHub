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
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

package ipsc

import (
	"context"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/dmrconst"
	"github.com/USA-RedDragon/dmrgo/v2/enums"
	"github.com/USA-RedDragon/dmrgo/v2/layer2"
	"github.com/USA-RedDragon/dmrgo/v2/layer2/pdu"
	ipscwire "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWithColorCodeStampsTheTargetRepeater checks that a voice burst B to F
// carries the color code of the repeater it is sent to, not the color code
// of the source, and keeps the rest of the EMB. A burst A has no EMB and is
// left as it is, as is a data burst.
func TestWithColorCodeStampsTheTargetRepeater(t *testing.T) {
	t.Parallel()

	emb := pdu.EmbeddedSignalling{ColorCode: 1, LCSS: enums.LCSSFirstFragment}
	burst, err := layer2.BuildVoiceBurst([layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame{}, enums.VoiceBurstB, emb, [4]byte{}, layer2.SyncSourceMS)
	require.NoError(t, err)

	pkt := models.Packet{FrameType: dmrconst.FrameVoice, DTypeOrVSeq: 1, DMRData: burst}
	got := withColorCode(pkt, 7)

	gotEMB := layer2.RawBurst(got.DMRData).EMB()
	info, err := gotEMB.Info()
	require.NoError(t, err)
	assert.Equal(t, enums.ColorCode(7), info.ColorCode())
	assert.Equal(t, enums.LCSSFirstFragment, info.LCSS(), "the rest of the EMB is kept")
	before := [33]byte(burst)
	assert.Equal(t, before[:13], got.DMRData[:13], "the voice before the EMB is kept")
	assert.Equal(t, before[15:18], got.DMRData[15:18], "the embedded data is kept")
	assert.Equal(t, before[20:], got.DMRData[20:], "the voice after the EMB is kept")

	sync, err := layer2.BuildVoiceBurst([layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame{}, enums.VoiceBurstA, pdu.EmbeddedSignalling{}, [4]byte{}, layer2.SyncSourceMS)
	require.NoError(t, err)
	pkt = models.Packet{FrameType: dmrconst.FrameVoiceSync, DTypeOrVSeq: 0, DMRData: sync}
	assert.Equal(t, [33]byte(sync), [33]byte(withColorCode(pkt, 7).DMRData), "burst A has no EMB to stamp")

	pkt = models.Packet{FrameType: dmrconst.FrameDataSync, DTypeOrVSeq: uint(enums.DataTypeVoiceLCHeader), DMRData: burst}
	assert.Equal(t, [33]byte(burst), [33]byte(withColorCode(pkt, 7).DMRData), "a data burst keeps its content")
}

// TestEgressCarriesTheRepeatersColorCode sends a voice burst B, carrying
// the EMB of a source on color code 1, through the egress translator of a
// repeater stored with color code 7, and checks the IPSC packet that the
// translator builds for the peer.
func TestEgressCarriesTheRepeatersColorCode(t *testing.T) {
	t.Parallel()
	const id = uint32(15000203)
	rig := newRegisterRig(t, id)
	require.NoError(t, rig.s.db.Model(&models.Repeater{}).Where("id = ?", id).Update("color_code", 7).Error)
	rig.s.hub.ReloadRepeater(context.Background(), uint(id))

	emb := pdu.EmbeddedSignalling{ColorCode: 1, LCSS: enums.LCSSFirstFragment}
	burst, err := layer2.BuildVoiceBurst([layer2.VoiceSlotsPerBurst]vocoder.AMBEFrame{}, enums.VoiceBurstB, emb, [4]byte{}, layer2.SyncSourceMS)
	require.NoError(t, err)
	pkt := models.Packet{
		Signature: string(dmrconst.CommandDMRD), Src: 1000001, Dst: uint(id), Repeater: 100001,
		Slot: false, GroupCall: false, FrameType: dmrconst.FrameVoice, DTypeOrVSeq: 1,
		StreamID: 0xC207, DMRData: burst, BER: -1, RSSI: -1,
	}
	cc, ok := rig.s.egressColorCode(id)
	require.True(t, ok, "the repeater has a color code")
	frames := rig.s.egressTranslator(id).TranslateToIPSC(withColorCode(pkt, cc))
	require.NotEmpty(t, frames)

	u, err := ipscwire.DecodeUser(frames[0])
	require.NoError(t, err)
	require.Equal(t, uint32(1000001), u.Source, "the call reached the peer")
	assert.Equal(t, enums.ColorCode(7), u.Voice.EMB.ColorCode(), "the burst carries the repeater's color code")
}
