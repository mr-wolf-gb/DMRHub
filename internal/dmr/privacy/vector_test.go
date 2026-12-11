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

package privacy_test

import (
	"encoding/hex"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The published DMR Enhanced Privacy vector, as used by the mototrbo-arc4
// service's own tests: key 373374ABE8, MI 0x531699C4, and the clear frames
// F815F8CE4CBF00 / F815F8CE4CFC80 becoming AB67353A058400 / D212DB39BAAD80.
// It pins both the keystream and the 49-bit span, because the seventh octet's
// seven padding bits stay as they were.
func TestApplyMatchesThePublishedVector(t *testing.T) {
	t.Parallel()
	key, err := privacy.ParseKey(15, "373374ABE8")
	require.NoError(t, err)

	const mi = uint32(0x531699C4)
	clear := []string{"F815F8CE4CBF00", "F815F8CE4CFC80"}
	secret := []string{"AB67353A058400", "D212DB39BAAD80"}

	frames := make([]vocoder.AMBEFrame, len(clear))
	for i, h := range clear {
		raw, err := hex.DecodeString(h)
		require.NoError(t, err)
		copy(frames[i][:], raw)
	}

	ks := privacy.Keystream(key, mi, privacy.SuperframeBytes)
	privacy.Apply(frames, ks)
	for i, h := range secret {
		raw, err := hex.DecodeString(h)
		require.NoError(t, err)
		assert.Equal(t, raw, frames[i][:], "frame %d ciphertext", i)
	}

	privacy.Apply(frames, ks)
	for i, h := range clear {
		raw, err := hex.DecodeString(h)
		require.NoError(t, err)
		assert.Equal(t, raw, frames[i][:], "frame %d round trip", i)
	}
}

// TestParseHeaderReadsThePublishedHeader pins the PI header layout: algorithm,
// feature set, key ID, message indicator, destination, then the masked CRC.
func TestParseHeaderReadsThePublishedHeader(t *testing.T) {
	t.Parallel()
	raw, err := hex.DecodeString("21100F531699C40000010810")
	require.NoError(t, err)

	header, ok := privacy.ParseHeader(raw)
	require.True(t, ok, "the published header carries a valid CRC")
	assert.Equal(t, privacy.AlgorithmRC4, header.Algorithm)
	assert.Equal(t, privacy.FeatureSetDMRA, header.FeatureSet)
	assert.Equal(t, uint8(0x0F), header.KeyID)
	assert.Equal(t, uint32(0x531699C4), header.MI)
	assert.Equal(t, uint32(1), header.Destination)
	assert.True(t, header.IsRC4())
	encoded := header.Bytes()
	assert.Equal(t, raw, encoded[:], "encoding the header reproduces it byte for byte")
}
