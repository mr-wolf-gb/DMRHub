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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var miTable = []uint32{
	0,
	1,
	2,
	3,
	0x0F21BBDC,
	0xCEFFAFAA,
	0xD61824D3,
	0x7FFFFFFF,
	0x80000000,
	0xFFFFFFFE,
	0xFFFFFFFF,
}

// TestRewindMIInvertsAdvanceMI checks that the LFSR step can be run backwards.
func TestRewindMIInvertsAdvanceMI(t *testing.T) {
	t.Parallel()
	for _, want := range miTable {
		assert.Equal(t, want, RewindMI(AdvanceMI(want)), "RewindMI(AdvanceMI(%08X))", want)
		assert.Equal(t, want, AdvanceMI(RewindMI(want)), "AdvanceMI(RewindMI(%08X))", want)
	}
}

// TestEmbeddedIVRoundTrip checks that a radio's embedded next-superframe MI is
// recovered from the C3 bits of all 18 frames, without touching any other bit.
func TestEmbeddedIVRoundTrip(t *testing.T) {
	t.Parallel()
	for _, want := range miTable {
		var frames [superframeFrames][9]byte
		for i := range frames {
			for b := range frames[i] {
				frames[i][b] = byte(i*17 + b*31 + 7)
			}
		}
		// Remember the bits the embedding is not allowed to change.
		before := frames
		EmbedIV(&frames, want)
		for i := range frames {
			for bit := range 72 {
				if bit == 71 || bit == 67 || bit == 63 || bit == 59 {
					continue
				}
				got := (frames[i][bit/8] >> uint(7-bit%8)) & 1
				got2 := (before[i][bit/8] >> uint(7-bit%8)) & 1
				require.Equal(t, got, got2, "frame %d bit %d changed", i, bit)
			}
		}

		got, corrected, ok := ExtractEmbeddedIV(frames)
		require.True(t, ok, "MI %08X must verify", want)
		assert.Zero(t, corrected)
		assert.Equal(t, want, got)
	}
}

// TestEmbeddedIVRepairsItsParityBit checks that a single damaged overall
// parity bit is repaired; more serious damage is rejected so the receiver can
// fall back on its own prediction.
func TestEmbeddedIVRepairsItsParityBit(t *testing.T) {
	t.Parallel()
	const want = uint32(0x0F21BBDC)
	var frames [superframeFrames][9]byte
	EmbedIV(&frames, want)

	// The overall parity is the lowest bit of the third codeword, which is
	// frame 5*3+2, C3 bit 59.
	damaged := frames
	damaged[5*framesPerBurst+2][59/8] ^= 1 << uint(7-59%8)

	got, corrected, ok := ExtractEmbeddedIV(damaged)
	require.True(t, ok)
	assert.Equal(t, 1, corrected)
	assert.Equal(t, want, got)

	// Damage a data bit instead: the decoder cannot place it and must say so.
	bad := frames
	bad[0][71/8] ^= 1 << uint(7-71%8)
	_, _, ok = ExtractEmbeddedIV(bad)
	assert.False(t, ok)
}

// TestTracker follows the next-superframe MI through the cases a call meets:
// no embedded value, a verified chain, a superframe missed cleanly, a damaged
// embedded value, and a late entry.
func TestTracker(t *testing.T) {
	t.Parallel()
	m0 := uint32(0x0F21BBDC)
	m1 := AdvanceMI(m0)
	m2 := AdvanceMI(m1)

	t.Run("verified chain", func(t *testing.T) {
		var tr Tracker
		tr.SetHeaderMI(m0)

		got, ok := tr.Next(m1, true, 0)
		require.True(t, ok)
		assert.Equal(t, m0, got)
		next, known := tr.NextMI()
		require.True(t, known)
		assert.Equal(t, m1, next)

		got, ok = tr.Next(m2, true, 0)
		require.True(t, ok)
		assert.Equal(t, m1, got)
		next, _ = tr.NextMI()
		assert.Equal(t, m2, next)
		assert.Zero(t, tr.Mismatches)
		assert.Zero(t, tr.Predicted)
	})

	t.Run("no embedded value predicts", func(t *testing.T) {
		var tr Tracker
		tr.SetHeaderMI(m0)

		for _, want := range []uint32{m0, m1, m2} {
			got, ok := tr.Next(0, false, 0)
			require.True(t, ok)
			assert.Equal(t, want, got)
		}
		assert.Zero(t, tr.Mismatches)
		assert.Equal(t, 3, tr.Predicted)
	})

	t.Run("clean mismatch re-derives", func(t *testing.T) {
		var tr Tracker
		tr.SetHeaderMI(m0)

		// The stream skipped m1, so the next embedded value is m2.
		got, ok := tr.Next(m2, true, 0)
		require.True(t, ok)
		assert.Equal(t, m1, got, "the current superframe is the one whose next MI is m2")
		next, _ := tr.NextMI()
		assert.Equal(t, m2, next)
		assert.Equal(t, 1, tr.Mismatches)
	})

	t.Run("corrected mismatch holds the prediction", func(t *testing.T) {
		var tr Tracker
		tr.SetHeaderMI(m0)

		got, ok := tr.Next(m2, true, 1)
		require.True(t, ok)
		assert.Equal(t, m0, got, "a damaged embedded value is not trusted")
		next, _ := tr.NextMI()
		assert.Equal(t, m1, next)
		assert.Equal(t, 1, tr.Mismatches)
		assert.Equal(t, 1, tr.Predicted)
	})

	t.Run("late entry rewinds", func(t *testing.T) {
		var tr Tracker
		got, ok := tr.Next(m1, true, 0)
		require.True(t, ok)
		assert.Equal(t, m0, got)
		next, known := tr.NextMI()
		require.True(t, known)
		assert.Equal(t, m1, next)
	})

	t.Run("no value and no prediction", func(t *testing.T) {
		var tr Tracker
		got, ok := tr.Next(0, false, 0)
		assert.False(t, ok)
		assert.Zero(t, got)
		assert.False(t, tr.Known())
	})

	t.Run("reset forgets the chain", func(t *testing.T) {
		var tr Tracker
		tr.SetHeaderMI(m0)
		tr.Reset()
		assert.False(t, tr.Known())
		_, known := tr.NextMI()
		assert.False(t, known)
	})
}
