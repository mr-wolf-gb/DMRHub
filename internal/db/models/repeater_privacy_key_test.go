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

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/db"
	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/USA-RedDragon/DMRHub/internal/testutils/memdb"
	"github.com/USA-RedDragon/configulator/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func privacyKeyDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	memdb.Use(t, &cfg)
	testutils.SQLiteMemoryBackend().Setup(t, &cfg)
	database, err := db.MakeDB(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, database.Create(&models.User{ID: 3002068, Callsign: "N6CALL", Username: "n6call"}).Error)
	require.NoError(t, database.Create(&models.Repeater{RepeaterConfiguration: models.RepeaterConfiguration{ID: 13000203}, OwnerID: 3002068}).Error)
	return database
}

func TestSetRepeaterPrivacyKeysStoresAndNormalizes(t *testing.T) {
	t.Parallel()
	db := privacyKeyDB(t)

	err := models.SetRepeaterPrivacyKeys(db, 13000203, []models.RepeaterPrivacyKey{
		{Name: " main ", KeyID: 35, Key: "0a1b2c3d4e"},
		{Name: "spare", KeyID: 1, Key: "11223344AA"},
	})
	require.NoError(t, err)

	keys, err := models.RepeaterPrivacyKeys(db, 13000203)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Equal(t, uint8(1), keys[0].KeyID, "the list is in key ID order")
	assert.Equal(t, "main", keys[1].Name)
	assert.Equal(t, "0A1B2C3D4E", keys[1].Key, "the value is stored uppercase")

	key, ok := keys[1].PrivacyKey()
	require.True(t, ok)
	assert.Equal(t, uint8(35), key.ID)
	assert.NotEmpty(t, key.Value)
}

func TestSetRepeaterPrivacyKeysReplacesTheList(t *testing.T) {
	t.Parallel()
	db := privacyKeyDB(t)
	require.NoError(t, models.SetRepeaterPrivacyKeys(db, 13000203, []models.RepeaterPrivacyKey{
		{Name: "old", KeyID: 35, Key: "0A1B2C3D4E"},
	}))
	require.NoError(t, models.SetRepeaterPrivacyKeys(db, 13000203, []models.RepeaterPrivacyKey{
		{Name: "new", KeyID: 7, Key: "9988776655"},
	}))

	keys, err := models.RepeaterPrivacyKeys(db, 13000203)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, uint8(7), keys[0].KeyID)
	assert.Equal(t, "new", keys[0].Name)
}

func TestSetRepeaterPrivacyKeysRemovesEveryKey(t *testing.T) {
	t.Parallel()
	db := privacyKeyDB(t)
	require.NoError(t, models.SetRepeaterPrivacyKeys(db, 13000203, []models.RepeaterPrivacyKey{
		{Name: "old", KeyID: 35, Key: "0A1B2C3D4E"},
	}))
	require.NoError(t, models.SetRepeaterPrivacyKeys(db, 13000203, nil))

	keys, err := models.RepeaterPrivacyKeys(db, 13000203)
	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestSetRepeaterPrivacyKeysRejectsBadInput(t *testing.T) {
	t.Parallel()
	db := privacyKeyDB(t)

	for name, keys := range map[string][]models.RepeaterPrivacyKey{
		"short value": {{Name: "a", KeyID: 1, Key: "0A1B2C3D4"}},
		"bad hex":     {{Name: "a", KeyID: 1, Key: "0A1B2C3D4Z"}},
		"duplicate": {
			{Name: "a", KeyID: 1, Key: "0A1B2C3D4E"},
			{Name: "b", KeyID: 1, Key: "9988776655"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, models.SetRepeaterPrivacyKeys(db, 13000203, keys))
		})
	}

	keys, err := models.RepeaterPrivacyKeys(db, 13000203)
	require.NoError(t, err)
	assert.Empty(t, keys, "a rejected list must not store anything")
}

func TestRepeaterPrivacyKeyNeverSerializesItsValue(t *testing.T) {
	t.Parallel()
	key, err := privacy.ParseKey(35, "0A1B2C3D4E")
	require.NoError(t, err)
	_ = key

	row := models.RepeaterPrivacyKey{ID: 1, RepeaterID: 13000203, Name: "main", KeyID: 35, Key: "0A1B2C3D4E"}
	body, err := json.Marshal(row)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "0A1B2C3D4E")
	assert.NotContains(t, string(body), "0a1b2c3d4e")
	assert.Contains(t, string(body), `"key_id":35`)
	assert.Contains(t, string(body), `"name":"main"`)
}
