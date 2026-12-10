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

package privacy

import (
	"strings"
	"testing"

	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These three blocks were captured from an SLR 5500 repeating a DP4401 that
// transmits Enhanced Privacy with key ID 35. They are the literal on-air
// vectors the CRC and layout are pinned to.
var onAirHeaders = []struct {
	name   string
	octets []byte
	mi     uint32
}{
	{
		name:   "first keyup",
		octets: []byte{0x21, 0x10, 0x23, 0x0F, 0x21, 0xBB, 0xDC, 0xFF, 0xFF, 0xFF, 0x2D, 0xE0},
		mi:     0x0F21BBDC,
	},
	{
		name:   "second keyup",
		octets: []byte{0x21, 0x10, 0x23, 0xC2, 0x1E, 0xA6, 0xBE, 0xFF, 0xFF, 0xFF, 0xCA, 0xEA},
		mi:     0xC21EA6BE,
	},
	{
		name:   "third keyup",
		octets: []byte{0x21, 0x10, 0x23, 0x44, 0xCF, 0xB7, 0x3E, 0xFF, 0xFF, 0xFF, 0x52, 0x11},
		mi:     0x44CFB73E,
	},
}

func TestParseHeaderOnAir(t *testing.T) {
	t.Parallel()
	for _, tc := range onAirHeaders {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, ok := ParseHeader(tc.octets)
			require.True(t, ok, "the CRC of an on-air header must verify")
			assert.True(t, h.IsRC4())
			assert.Equal(t, AlgorithmRC4, h.Algorithm)
			assert.Equal(t, FeatureSetDMRA, h.FeatureSet)
			assert.Equal(t, uint8(35), h.KeyID)
			assert.Equal(t, tc.mi, h.MI)
			assert.Equal(t, uint32(16777215), h.Destination)
		})
	}
}

func TestParseHeaderRejectsABadCRC(t *testing.T) {
	t.Parallel()
	octets := append([]byte(nil), onAirHeaders[0].octets...)
	octets[11] ^= 0x01
	_, ok := ParseHeader(octets)
	assert.False(t, ok)
}

func TestHeaderBytesMatchTheAir(t *testing.T) {
	t.Parallel()
	for _, tc := range onAirHeaders {
		h, ok := ParseHeader(tc.octets)
		require.True(t, ok)
		assert.Equal(t, [HeaderLen]byte(tc.octets), h.Bytes())
	}
}

func TestAdvanceMI(t *testing.T) {
	t.Parallel()
	// Literal vectors computed independently from x^32+x^4+x^2+1 with feedback
	// (l>>31)^(l>>3)^(l>>1), 32 shifts per superframe.
	for _, tc := range []struct{ in, out uint32 }{
		{0x0F21BBDC, 0xFF158327},
		{0xFFFFFFFF, 0xFFFFFFFF},
		{0x00000001, 0x45145144},
		{0x80000000, 0xA28A28A2},
	} {
		assert.Equalf(t, tc.out, AdvanceMI(tc.in), "AdvanceMI(%08X)", tc.in)
	}
}

func TestKeystreamVector(t *testing.T) {
	t.Parallel()
	key, err := ParseKey(7, "0123456789")
	require.NoError(t, err)
	got := Keystream(key, 0x0F21BBDC, 14)
	// Literal vector from an independent RC4 implementation: RC4(0123456789 ||
	// 0F21BBDC), first 256 octets discarded.
	assert.Equal(t, []byte{
		0x56, 0x5A, 0xF2, 0xE9, 0x86, 0x8C, 0xE6, 0x15,
		0xC1, 0xE3, 0xB3, 0xE7, 0xF0, 0xC8,
	}, got)
}

func TestApplyIsItsOwnInverse(t *testing.T) {
	t.Parallel()
	key, err := ParseKey(7, "0123456789")
	require.NoError(t, err)

	frames := make([]vocoder.AMBEFrame, FramesPerSuperframe)
	for i := range frames {
		for b := range frames[i] {
			frames[i][b] = byte(i*7 + b + 1)
		}
	}
	original := append([]vocoder.AMBEFrame(nil), frames...)

	ks := Keystream(key, 0x0F21BBDC, SuperframeBytes)
	Apply(frames, ks)
	assert.NotEqual(t, original, frames, "the voice frames must change")
	Apply(frames, ks)
	assert.Equal(t, original, frames, "applying the same keystream twice must restore them")
}

func TestApplyLeavesSilenceInClear(t *testing.T) {
	t.Parallel()
	key, err := ParseKey(7, "0123456789")
	require.NoError(t, err)

	frames := make([]vocoder.AMBEFrame, FramesPerSuperframe)
	frames[3] = SilenceFrame
	ks := Keystream(key, 0x0F21BBDC, SuperframeBytes)
	Apply(frames, ks)
	assert.Equal(t, SilenceFrame, frames[3], "the silence vector is never scrambled")
	// The frames on either side still use their own slot of the keystream: a
	// zero frame becomes the first 49 bits of that slot.
	for _, i := range []int{2, 4} {
		var want vocoder.AMBEFrame
		copy(want[:], ks[i*FrameBytes:])
		want[6] &= 0x80 // only bit 48 of the 49-bit frame lands in the last octet
		assert.Equalf(t, want, frames[i], "frame %d", i)
	}
}

func TestParseKey(t *testing.T) {
	t.Parallel()
	key, err := ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	assert.Equal(t, uint8(35), key.ID)
	assert.Equal(t, [KeyLen]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}, key.Value)
	assert.Equal(t, "privacy key 35", key.String())
	assert.NotContains(t, key.String(), "0A1B", "a key must never format its value")

	lower, err := ParseKey(35, "0a1b2c3d4e")
	require.NoError(t, err)
	assert.True(t, key.Equal(lower), "case must not change the key bytes")

	for _, bad := range []string{"", "0A1B2C3D4", "0A1B2C3D4E5", "0A1B2C3D4Z", "zzzzzzzzzz"} {
		_, err := ParseKey(1, bad)
		assert.ErrorIs(t, err, ErrKey, "key %q", bad)
	}
}

func TestKeyZero(t *testing.T) {
	t.Parallel()
	key, err := ParseKey(1, "0000000000")
	require.NoError(t, err)
	assert.True(t, key.Zero())
	assert.False(t, strings.Contains(key.String(), "00000"))
}
