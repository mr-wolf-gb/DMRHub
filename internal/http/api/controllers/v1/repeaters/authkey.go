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
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

package repeaters

import (
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/hub"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/utils"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ipscAuthKeyHexLen is the length of the 20-byte HMAC-SHA1 key that IPSC
// authentication uses, in hexadecimal.
const ipscAuthKeyHexLen = 40

var errInvalidAuthKey = errors.New("the auth key must be exactly 40 hexadecimal characters")

// normalizeAuthKey checks an operator-supplied IPSC auth key and returns it
// in lowercase hex. It does not change the key bytes: the case of hex digits
// carries no meaning.
func normalizeAuthKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if len(key) != ipscAuthKeyHexLen {
		return "", errInvalidAuthKey
	}
	if _, err := hex.DecodeString(key); err != nil {
		return "", errInvalidAuthKey
	}
	return strings.ToLower(key), nil
}

// PUTRepeaterAuthKey changes the IPSC auth key of a repeater. Mode keep
// leaves it alone, manual stores the exact supplied key, and generate makes
// a new random one. The response never contains a stored key.
//
// The key lives in the existing password column, so no migration is needed.
// A change ends the sessions that logged in with the old key, exactly as a
// rotation does.
func PUTRepeaterAuthKey(c *gin.Context) {
	if utils.ViaToken(c) {
		c.JSON(http.StatusForbidden, apimodels.NewError(apimodels.CodeRepeaterAuthKeySignIn, "Sign in to change the auth key of a repeater", nil))
		return
	}
	db, ok := utils.GetDB(c)
	if !ok {
		return
	}
	repeaterID, err := validateRepeaterID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, apimodels.NewError(apimodels.CodeRepeaterInvalidID, err.Error(), nil))
		return
	}

	var repeater models.Repeater
	if err := db.Select("id", "type").First(&repeater, repeaterID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, apimodels.NewError(apimodels.CodeRepeaterNotFound, msgNoRepeater, nil))
			return
		}
		slog.Error(msgErrGettingRepeater, "function", "PUTRepeaterAuthKey", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgTryAgainLater})
		return
	}
	if repeater.Type != models.RepeaterTypeIPSC {
		c.JSON(http.StatusBadRequest, apimodels.NewError(apimodels.CodeRepeaterAuthKeyNotIPSC, "Only an IPSC repeater has an auth key", nil))
		return
	}

	var req apimodels.RepeaterAuthKeyPost
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apimodels.NewError(apimodels.CodeInvalidJSON, msgInvalidJSON, nil))
		return
	}

	var secret string
	switch req.Mode {
	case apimodels.AuthKeyModeKeep:
		c.JSON(http.StatusOK, apimodels.RepeaterAuthKeyResponse{Changed: false})
		return
	case apimodels.AuthKeyModeManual:
		secret, err = normalizeAuthKey(req.Key)
		if err != nil {
			c.JSON(http.StatusBadRequest, apimodels.NewError(apimodels.CodeRepeaterAuthKeyInvalid, err.Error(), nil))
			return
		}
	case apimodels.AuthKeyModeGenerate:
		secret, err = newSecret(repeater.Type)
		if err != nil {
			slog.Error("Failed to generate an IPSC auth key", "repeaterID", repeaterID, "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgTryAgainLater})
			return
		}
	default:
		c.JSON(http.StatusBadRequest, apimodels.NewError(apimodels.CodeRepeaterAuthKeyBadMode, "Mode must be keep, manual or generate", nil))
		return
	}

	if err := models.SetRepeaterPassword(db, repeaterID, secret); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, apimodels.NewError(apimodels.CodeRepeaterNotFound, msgNoRepeater, nil))
			return
		}
		slog.Error(msgErrSavingRepeater, "function", "PUTRepeaterAuthKey", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: msgErrSavingRepeater})
		return
	}

	rotatedAt := time.Now()
	if dmrHub, ok := c.MustGet("Hub").(*hub.Hub); ok && dmrHub != nil {
		dmrHub.ReloadRepeater(c.Request.Context(), repeaterID)
		dmrHub.RepeaterSecretChanged(repeaterID)
	}
	// The key is a secret: log the action and the mode, never the key.
	slog.Info("Repeater auth key changed", "repeaterID", repeaterID, "mode", req.Mode, "by", sessions.Default(c).Get("user_id"))
	resp := apimodels.RepeaterAuthKeyResponse{Changed: true, RotatedAt: rotatedAt}
	if req.Mode == apimodels.AuthKeyModeGenerate {
		// The operator has to program the repeater with the key DMRHub just
		// made, so it is shown once. A manual key is never echoed back.
		resp.Key = secret
	}
	c.JSON(http.StatusOK, resp)
}
