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

package models_test

import (
	"encoding/json"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPrivacyKeyLibraryWinsOverTheAssignment checks that a repeater decrypts
// with the library value after the key is rotated there, without touching the
// repeater's own row.
func TestPrivacyKeyLibraryWinsOverTheAssignment(t *testing.T) {
	database := privacyKeyDB(t)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, 13000203, []models.RepeaterPrivacyKey{
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}))
	require.NoError(t, models.SetPrivacyKey(database, "main", 35, "FFEEDDCCBB"))

	keys, err := models.EffectiveRepeaterPrivacyKeys(database, 13000203)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, uint8(35), keys[0].ID)
	assert.Equal(t, [5]byte{0xFF, 0xEE, 0xDD, 0xCC, 0xBB}, keys[0].Value,
		"the rotated library value is what the repeater uses")
}

// TestEffectiveRepeaterPrivacyKeysFallsBackToTheRow checks that an assignment
// whose key ID left the library still resolves, so removing a library entry
// never silently changes which key a call is decrypted with.
func TestEffectiveRepeaterPrivacyKeysFallsBackToTheRow(t *testing.T) {
	database := privacyKeyDB(t)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, 13000203, []models.RepeaterPrivacyKey{
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}))
	require.NoError(t, models.DeletePrivacyKey(database, 35))

	keys, err := models.EffectiveRepeaterPrivacyKeys(database, 13000203)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, [5]byte{0x0A, 0x1B, 0x2C, 0x3D, 0x4E}, keys[0].Value)
}

// TestSetRepeaterPrivacyKeysSeedsTheLibrary checks that writing a key from a
// repeater also stores it once in the library, so other repeaters can assign
// the same key ID.
func TestSetRepeaterPrivacyKeysSeedsTheLibrary(t *testing.T) {
	database := privacyKeyDB(t)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, 13000203, []models.RepeaterPrivacyKey{
		{Name: " main ", KeyID: 35, Key: "0a1b2c3d4e"},
	}))

	library, err := models.PrivacyKeys(database)
	require.NoError(t, err)
	require.Len(t, library, 1)
	assert.Equal(t, uint8(35), library[0].KeyID)
	assert.Equal(t, "main", library[0].Name)
	assert.Equal(t, "0A1B2C3D4E", library[0].Key)

	// The secret never reaches JSON.
	encoded, err := json.Marshal(library[0])
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "0A1B2C3D4E")
}

// TestSetPrivacyKeyRejectsABadValue checks that a value that is not 40 bits of
// hexadecimal is refused and leaves the library untouched.
func TestSetPrivacyKeyRejectsABadValue(t *testing.T) {
	database := privacyKeyDB(t)
	require.Error(t, models.SetPrivacyKey(database, "main", 35, "ABCD"))
	require.Error(t, models.SetPrivacyKey(database, "main", 35, "GGGGGGGGGG"))

	library, err := models.PrivacyKeys(database)
	require.NoError(t, err)
	assert.Empty(t, library)
}
