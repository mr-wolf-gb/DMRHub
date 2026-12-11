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

package models

import (
	"errors"
	"strings"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"gorm.io/gorm"
)

// ErrDuplicatePrivacyKeyID is a key list with two entries for one key ID.
var ErrDuplicatePrivacyKeyID = errors.New("two privacy keys have the same key ID")

// RepeaterPrivacyKey is one Enhanced Privacy key of a repeater. A key belongs
// to the repeater, not to a talkgroup, because a radio's channel selects the
// key and a private call has no talkgroup at all.
//
// Key is the 40-bit value in 10 hexadecimal digits. It is never returned by
// an API response, never logged, and only the owner of the repeater or an
// admin may set it.
type RepeaterPrivacyKey struct {
	ID         uint   `json:"id" gorm:"primaryKey"`
	RepeaterID uint   `json:"repeater_id" gorm:"not null;uniqueIndex:idx_repeater_privacy_keys_repeater_keyid,priority:1"`
	Name       string `json:"name" gorm:"size:64;not null;default:''"`
	KeyID      uint8  `json:"key_id" gorm:"not null;uniqueIndex:idx_repeater_privacy_keys_repeater_keyid,priority:2"`
	Key        string `json:"-" gorm:"size:10;not null"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PrivacyKey returns the key as the cipher expects it. ok is false for a
// stored value that is not 10 hexadecimal digits.
func (k RepeaterPrivacyKey) PrivacyKey() (privacy.Key, bool) {
	key, err := privacy.ParseKey(k.KeyID, k.Key)
	if err != nil {
		return privacy.Key{}, false
	}
	return key, true
}

// SetRepeaterPrivacyKeys replaces the assigned key list of a repeater with
// keys. It normalizes each value to upper case and rejects a list with a
// duplicate key ID or a value that is not 10 hexadecimal digits. An empty list
// removes every assignment. The rows are replaced in one transaction, so a
// failed write leaves the previous list in place.
//
// A key ID is fleet-wide in a codeplug, so each value is also written to the
// key library: rotating key 35 from one repeater rotates it for every repeater
// that assigns key 35. The assignment row keeps its own copy as the fallback
// for a database whose library entry was removed.
func SetRepeaterPrivacyKeys(db *gorm.DB, repeaterID uint, keys []RepeaterPrivacyKey) error {
	seen := make(map[uint8]struct{}, len(keys))
	for i := range keys {
		if _, err := privacy.ParseKey(keys[i].KeyID, keys[i].Key); err != nil {
			return err
		}
		if _, dup := seen[keys[i].KeyID]; dup {
			return ErrDuplicatePrivacyKeyID
		}
		seen[keys[i].KeyID] = struct{}{}
		keys[i].RepeaterID = repeaterID
		keys[i].Key = strings.ToUpper(keys[i].Key)
		keys[i].Name = strings.TrimSpace(keys[i].Name)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repeater_id = ?", repeaterID).Delete(&RepeaterPrivacyKey{}).Error; err != nil {
			return err
		}
		for i := range keys {
			if err := SetPrivacyKey(tx, keys[i].Name, keys[i].KeyID, keys[i].Key); err != nil {
				return err
			}
		}
		if len(keys) == 0 {
			return nil
		}
		return tx.Create(&keys).Error
	})
}

// RepeaterPrivacyKeys returns the key list of a repeater, in key ID order.
func RepeaterPrivacyKeys(db *gorm.DB, repeaterID uint) ([]RepeaterPrivacyKey, error) {
	var keys []RepeaterPrivacyKey
	if err := db.Where("repeater_id = ?", repeaterID).Order("key_id").Find(&keys).Error; err != nil {
		return nil, err
	}
	return keys, nil
}
