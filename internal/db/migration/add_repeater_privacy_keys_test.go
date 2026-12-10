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

package migration_test

import (
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/db"
	"github.com/USA-RedDragon/DMRHub/internal/db/migration"
	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/USA-RedDragon/DMRHub/internal/testutils/memdb"
	"github.com/USA-RedDragon/configulator/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAddRepeaterPrivacyKeysCreatesItsTableAndRollsBack runs the migration on a
// database without the table, stores a key in it, and rolls it back. It uses
// the SQLite backend, which needs no Docker; the other backends run the same
// statement in the repeater_events migration test.
func TestAddRepeaterPrivacyKeysCreatesItsTableAndRollsBack(t *testing.T) {
	t.Parallel()
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	memdb.UseEmpty(t, &cfg)
	testutils.SQLiteMemoryBackend().Setup(t, &cfg)
	database, err := db.MakeDB(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	m := database.Migrator()
	require.NoError(t, m.DropTable(&models.RepeaterPrivacyKey{}))
	require.NoError(t, database.Exec("DELETE FROM migrations WHERE id = ?", "202612100930").Error)
	require.NoError(t, migration.Migrate(database, &cfg))
	require.True(t, m.HasTable(&models.RepeaterPrivacyKey{}))

	require.NoError(t, database.Create(&models.User{ID: 1000001, Callsign: "N0CALL", Username: "n0call", Password: "hash"}).Error)
	require.NoError(t, database.Create(&models.Repeater{RepeaterConfiguration: models.RepeaterConfiguration{ID: 100000101}, OwnerID: 1000001, Password: "pw"}).Error)
	require.NoError(t, models.SetRepeaterPrivacyKeys(database, 100000101, []models.RepeaterPrivacyKey{
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}))
	keys, err := models.RepeaterPrivacyKeys(database, 100000101)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "0A1B2C3D4E", keys[0].Key)

	require.NoError(t, migration.Rollback(database, &cfg, "202612100930"))
	require.False(t, m.HasTable("repeater_privacy_keys"))
}

// TestAddRepeaterPrivacyKeysKeepsExistingRows checks that migrating a database
// that already has its rows leaves the repeater rows alone.
func TestAddRepeaterPrivacyKeysKeepsExistingRows(t *testing.T) {
	t.Parallel()
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	memdb.UseEmpty(t, &cfg)
	testutils.SQLiteMemoryBackend().Setup(t, &cfg)
	database, err := db.MakeDB(&cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	require.NoError(t, database.Create(&models.User{ID: 1000002, Callsign: "N1CALL", Username: "n1call", Password: "hash"}).Error)
	require.NoError(t, database.Create(&models.Repeater{RepeaterConfiguration: models.RepeaterConfiguration{ID: 100000102, ColorCode: 7}, OwnerID: 1000002, Password: "pw"}).Error)

	m := database.Migrator()
	require.NoError(t, m.DropTable(&models.RepeaterPrivacyKey{}))
	require.NoError(t, database.Exec("DELETE FROM migrations WHERE id = ?", "202612100930").Error)
	require.NoError(t, migration.Migrate(database, &cfg))

	var repeater models.Repeater
	require.NoError(t, database.First(&repeater, "id = ?", 100000102).Error)
	assert.Equal(t, "pw", repeater.Password)
	assert.Equal(t, uint8(7), repeater.ColorCode)
}
