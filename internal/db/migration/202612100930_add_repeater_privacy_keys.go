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
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// repeaterPrivacyKey is the table this migration creates, kept local so that
// the migration does not change when the model gains a field.
type repeaterPrivacyKey struct {
	ID         uint   `gorm:"primaryKey"`
	RepeaterID uint   `gorm:"not null;uniqueIndex:idx_repeater_privacy_keys_repeater_keyid,priority:1"`
	Name       string `gorm:"size:64;not null;default:''"`
	KeyID      uint8  `gorm:"not null;uniqueIndex:idx_repeater_privacy_keys_repeater_keyid,priority:2"`
	Key        string `gorm:"size:10;not null"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// add_repeater_privacy_keys_migration_202612100930 creates the table of the
// Enhanced Privacy keys of a repeater. The table is separate from `repeaters`
// because a repeater carries a list of keys and the PI header selects one by
// key ID. No existing row changes.
func add_repeater_privacy_keys_migration_202612100930(_ *gorm.DB, _ *config.Config) *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612100930",
		Migrate: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasTable("repeater_privacy_keys") {
				return nil
			}
			if err := m.CreateTable(&repeaterPrivacyKey{}); err != nil {
				return fmt.Errorf("could not create the repeater_privacy_keys table: %w", err)
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			// Removing the table drops the keys it holds: an operator who
			// rolls back must re-enter each key from CPS.
			if err := tx.Migrator().DropTable("repeater_privacy_keys"); err != nil {
				return fmt.Errorf("could not drop the repeater_privacy_keys table: %w", err)
			}
			return nil
		},
	}
}
