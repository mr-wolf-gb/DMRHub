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
	"strings"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"gorm.io/gorm"
)

// PrivacyKey is one Enhanced Privacy key of the network-wide library. A CPS
// codeplug holds one key per key ID for the whole fleet, so the value lives
// here once and repeaters assign the key IDs they may use. Rotating a key for
// every radio is then a single edit instead of one per repeater.
//
// Key is the 40-bit value in 10 hexadecimal digits. It is never returned by an
// API response, never logged, and only an admin may set it.
type PrivacyKey struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	Name      string `json:"name" gorm:"size:64;not null;default:''"`
	KeyID     uint8  `json:"key_id" gorm:"not null;uniqueIndex:idx_privacy_keys_keyid"`
	Key       string `json:"-" gorm:"size:10;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Cipher returns the key as the cipher expects it. ok is false for a stored
// value that is not 10 hexadecimal digits.
func (k PrivacyKey) Cipher() (privacy.Key, bool) {
	key, err := privacy.ParseKey(k.KeyID, k.Key)
	if err != nil {
		return privacy.Key{}, false
	}
	return key, true
}

// NormalizePrivacyKeyHex returns hexDigits in the form the library stores, and
// an error when it is not 10 hexadecimal digits. The value is not echoed in
// the error.
func NormalizePrivacyKeyHex(hexDigits string) (string, error) {
	if _, err := privacy.ParseKey(0, hexDigits); err != nil {
		return "", err
	}
	return strings.ToUpper(hexDigits), nil
}

// PrivacyKeys returns the whole key library, in key ID order.
func PrivacyKeys(db *gorm.DB) ([]PrivacyKey, error) {
	var keys []PrivacyKey
	if err := db.Order("key_id").Find(&keys).Error; err != nil {
		return nil, err
	}
	return keys, nil
}

// SetPrivacyKey creates or replaces the library entry of a key ID. It
// normalizes the value to upper case and rejects a value that is not 10
// hexadecimal digits. The stored value is replaced in place, so repeaters that
// assign the key ID pick up the new value on their next reload.
func SetPrivacyKey(db *gorm.DB, name string, keyID uint8, hexDigits string) error {
	if _, err := privacy.ParseKey(keyID, hexDigits); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	value := strings.ToUpper(hexDigits)
	var existing PrivacyKey
	err := db.Where("key_id = ?", keyID).First(&existing).Error
	switch {
	case err == nil:
		return db.Model(&PrivacyKey{}).Where("id = ?", existing.ID).
			Updates(map[string]any{"name": name, "key": value}).Error
	case err == gorm.ErrRecordNotFound:
		return db.Create(&PrivacyKey{Name: name, KeyID: keyID, Key: value}).Error
	default:
		return err
	}
}

// DeletePrivacyKey removes a key ID from the library. Repeaters that still
// assign the key ID keep their assignment but no longer resolve a key, so the
// calls stay ciphertext rather than being guessed at.
func DeletePrivacyKey(db *gorm.DB, keyID uint8) error {
	return db.Where("key_id = ?", keyID).Delete(&PrivacyKey{}).Error
}

// assignedPrivacyKeys returns the library keys that repeaterID assigns, joined
// through the assignment table. A key ID that the library no longer holds is
// absent from the result.
func assignedPrivacyKeys(db *gorm.DB, repeaterID uint) ([]PrivacyKey, error) {
	var keys []PrivacyKey
	err := db.Model(&PrivacyKey{}).
		Joins("JOIN repeater_privacy_keys ON repeater_privacy_keys.key_id = privacy_keys.key_id").
		Where("repeater_privacy_keys.repeater_id = ?", repeaterID).
		Order("privacy_keys.key_id").
		Find(&keys).Error
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// EffectiveRepeaterPrivacyKeys returns the keys a repeater may use: the library
// value of every key ID it assigns, falling back to the value stored on the
// assignment itself for rows that predate the library or were written while
// the library had no entry. The library wins, so rotating there is enough.
func EffectiveRepeaterPrivacyKeys(db *gorm.DB, repeaterID uint) ([]privacy.Key, error) {
	rows, err := RepeaterPrivacyKeys(db, repeaterID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	library, err := assignedPrivacyKeys(db, repeaterID)
	if err != nil {
		return nil, err
	}
	byID := make(map[uint8]privacy.Key, len(library))
	for _, row := range library {
		if key, ok := row.Cipher(); ok {
			byID[row.KeyID] = key
		}
	}
	keys := make([]privacy.Key, 0, len(rows))
	for _, row := range rows {
		if key, ok := byID[row.KeyID]; ok {
			keys = append(keys, key)
			continue
		}
		if key, ok := row.PrivacyKey(); ok {
			keys = append(keys, key)
		}
	}
	return keys, nil
}
