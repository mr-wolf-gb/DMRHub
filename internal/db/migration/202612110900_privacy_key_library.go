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

package migration

import (
	"fmt"
	"log/slog"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// privacy_key_library_migration_202612110900 seeds the network-wide key
// library from the keys that repeaters already hold. A key ID is fleet-wide in
// a codeplug, so the library holds one value per ID.
//
// Two repeaters that hold different values for the same key ID cannot both be
// right: the first row in ID order wins and the conflict is logged, because the
// value is a secret and must not be printed. The losing repeater keeps its own
// assignment value as the fallback, so its calls still decrypt until an
// operator settles which value is correct.
//
// Rollback leaves the library table in place, because AutoMigrate recreates it
// and dropping it would be the only destructive part of this migration. Rows
// that predate the library stay unchanged, so rolling back the code restores
// the previous behaviour without touching any key.
func privacy_key_library_migration_202612110900(_ *gorm.DB, _ *config.Config) *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612110900",
		Migrate: func(tx *gorm.DB) error {
			if !tx.Migrator().HasTable(&models.RepeaterPrivacyKey{}) || !tx.Migrator().HasTable(&models.PrivacyKey{}) {
				return nil
			}
			var rows []models.RepeaterPrivacyKey
			if err := tx.Order("id").Find(&rows).Error; err != nil {
				return fmt.Errorf("could not read the repeater privacy keys: %w", err)
			}
			seeded := make(map[uint8]string, len(rows))
			for _, row := range rows {
				value, err := models.NormalizePrivacyKeyHex(row.Key)
				if err != nil {
					slog.Warn("Skipping a malformed privacy key while seeding the library",
						"repeaterID", row.RepeaterID, "keyID", row.KeyID)
					continue
				}
				if have, ok := seeded[row.KeyID]; ok {
					if have != value {
						slog.Warn("Repeaters hold different values for one privacy key ID, keeping the first",
							"keyID", row.KeyID)
					}
					continue
				}
				seeded[row.KeyID] = value
				if err := models.SetPrivacyKey(tx, row.Name, row.KeyID, value); err != nil {
					return fmt.Errorf("could not seed privacy key ID %d: %w", row.KeyID, err)
				}
			}
			return nil
		},
		Rollback: func(_ *gorm.DB) error { return nil },
	}
}
