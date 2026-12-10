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

package repeaters

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/hub"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/privacy"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/utils"
	"github.com/gin-gonic/gin"
)

const (
	msgPrivacyKeyID   = "A privacy key ID must be 1 to 255"
	msgPrivacyKeyList = "The privacy key list has two entries with the same key ID"
	msgPrivacyKeyName = "A privacy key name must be 64 characters or fewer"
	msgPrivacyKeyHex  = "A privacy key must be 10 hexadecimal digits"
	msgPrivacyKeys    = "Privacy keys updated"
)

// GETRepeaterPrivacyKeys returns the key list of a repeater for its owner or
// an admin: the name, the key ID and whether a value is stored. It never
// returns a key value.
func GETRepeaterPrivacyKeys(c *gin.Context) {
	db, ok := utils.GetDB(c)
	if !ok {
		return
	}
	repeaterID, err := validateRepeaterID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: err.Error()})
		return
	}
	if _, err := validateAndFetchRepeater(db, repeaterID); err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: err.Error()})
		} else {
			slog.Error("Error validating repeater", "function", "GETRepeaterPrivacyKeys", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgErrGettingRepeater})
		}
		return
	}
	keys, err := models.RepeaterPrivacyKeys(db, repeaterID)
	if err != nil {
		slog.Error("Error reading privacy keys", "function", "GETRepeaterPrivacyKeys", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgTryAgainLater})
		return
	}
	out := make([]apimodels.RepeaterPrivacyKey, 0, len(keys))
	for _, k := range keys {
		out = append(out, apimodels.RepeaterPrivacyKey{
			ID:     k.ID,
			Name:   k.Name,
			KeyID:  k.KeyID,
			HasKey: k.Key != "",
		})
	}
	c.JSON(http.StatusOK, gin.H{"keys": out})
}

// PUTRepeaterPrivacyKeys replaces the key list of a repeater. Only the owner or
// an admin of the repeater may call it. An entry without a key value keeps the
// value stored for its key ID, so a rename never needs the secret again.
func PUTRepeaterPrivacyKeys(c *gin.Context) {
	db, ok := utils.GetDB(c)
	if !ok {
		return
	}
	repeaterID, err := validateRepeaterID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: err.Error()})
		return
	}
	if _, err := validateAndFetchRepeater(db, repeaterID); err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: err.Error()})
		} else {
			slog.Error("Error validating repeater", "function", "PUTRepeaterPrivacyKeys", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgErrGettingRepeater})
		}
		return
	}

	var json apimodels.RepeaterPrivacyKeysPut
	if err := c.ShouldBindJSON(&json); err != nil {
		slog.Error(msgInvalidJSON, "function", "PUTRepeaterPrivacyKeys", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{errorKey: msgInvalidJSON})
		return
	}

	stored, err := models.RepeaterPrivacyKeys(db, repeaterID)
	if err != nil {
		slog.Error("Error reading privacy keys", "function", "PUTRepeaterPrivacyKeys", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgTryAgainLater})
		return
	}
	kept := make(map[uint8]string, len(stored))
	for _, k := range stored {
		kept[k.KeyID] = k.Key
	}

	seen := make(map[uint8]struct{}, len(json.Keys))
	keys := make([]models.RepeaterPrivacyKey, 0, len(json.Keys))
	for _, entry := range json.Keys {
		if entry.KeyID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: msgPrivacyKeyID})
			return
		}
		if _, dup := seen[entry.KeyID]; dup {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: msgPrivacyKeyList})
			return
		}
		seen[entry.KeyID] = struct{}{}
		name := strings.TrimSpace(entry.Name)
		if len(name) > 64 {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: msgPrivacyKeyName})
			return
		}
		value := entry.Key
		if value == "" {
			value = kept[entry.KeyID]
		}
		if _, err := privacy.ParseKey(entry.KeyID, value); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: msgPrivacyKeyHex})
			return
		}
		keys = append(keys, models.RepeaterPrivacyKey{Name: name, KeyID: entry.KeyID, Key: value})
	}

	if err := models.SetRepeaterPrivacyKeys(db, repeaterID, keys); err != nil {
		slog.Error("Error saving privacy keys", "function", "PUTRepeaterPrivacyKeys", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgTryAgainLater})
		return
	}

	if dmrHub, ok := c.MustGet("Hub").(*hub.Hub); ok && dmrHub != nil {
		dmrHub.ReloadRepeater(c.Request.Context(), repeaterID)
	}
	// The response never echoes a key value, not even one that was just sent.
	c.JSON(http.StatusOK, gin.H{messageKey: msgPrivacyKeys})
}
