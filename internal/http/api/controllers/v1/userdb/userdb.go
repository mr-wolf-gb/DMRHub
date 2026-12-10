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

package userdb

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/utils"
	"github.com/USA-RedDragon/DMRHub/internal/userdb"
	"github.com/biter777/countries"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type UserDBResponse struct {
	userdb.DMRUser
	Flag string `json:"flag"`
}

// alpha2ToFlag converts a 2-letter country code (e.g. "US") into a flag emoji
// by mapping each ASCII letter to its Regional Indicator Symbol counterpart.
func alpha2ToFlag(alpha2 string) string {
	if len(alpha2) != 2 {
		return ""
	}
	const regionalA = '\U0001F1E6' // Regional Indicator Symbol Letter A
	r0 := regionalA + rune(alpha2[0]) - 'A'
	r1 := regionalA + rune(alpha2[1]) - 'A'
	return string([]rune{r0, r1})
}

// hideNames reports whether the request is from a visitor who is not
// logged in while visibility is hide-names.
func hideNames(c *gin.Context) bool {
	cfg, ok := c.Value("Config").(*config.Config)
	if !ok || cfg.Visibility.Mode() != config.VisibilityHideNames {
		return false
	}
	_, loggedIn := sessions.Default(c).Get("user_id").(uint)
	return !loggedIn
}

// localUser returns the hub's own record of a radio ID as a user database
// entry, for an ID that RadioID does not know. found reports whether the ID
// belongs to a local user; ok is false only when the lookup failed, in which
// case it has already written the error response.
func localUser(c *gin.Context, id uint) (dmrUser userdb.DMRUser, found, ok bool) {
	db, ok := utils.GetDB(c)
	if !ok {
		return userdb.DMRUser{}, false, false
	}
	// The ID is either a user's own ID or a second radio ID they own; both
	// answer with that user's callsign.
	userID, owned, err := models.RadioIDOwner(db, id)
	if err != nil {
		slog.Error("Error looking up the owner of a radio ID", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Try again later"})
		return userdb.DMRUser{}, false, false
	}
	if !owned {
		return userdb.DMRUser{}, false, true
	}
	var user models.User
	err = db.Select("id", "callsign").First(&user, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userdb.DMRUser{}, false, true
	}
	if err != nil {
		slog.Error("Error looking up a local user for the user database", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Try again later"})
		return userdb.DMRUser{}, false, false
	}
	return userdb.DMRUser{ID: id, RadioID: id, Callsign: user.Callsign}, true, true
}

func GETUserDBEntry(c *gin.Context) {
	id := c.Param("id")

	userID, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid User ID"})
		return
	}

	dmrUser, ok := userdb.Get(uint(userID))
	if !ok {
		// ONPC allocates its IDs locally, so they need not exist in RadioID.
		// Fall back to the local users table rather than failing a lookup of
		// an ID the hub itself handed out.
		var found, known bool
		dmrUser, found, known = localUser(c, uint(userID))
		if !known {
			return
		}
		ok = found
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found in RadioID database"})
		return
	}

	alpha2 := countries.ByName(dmrUser.Country).Alpha2()
	flag := alpha2ToFlag(alpha2)

	resp := UserDBResponse{
		DMRUser: dmrUser,
		Flag:    flag,
	}
	if hideNames(c) {
		resp.Name, resp.FName, resp.Surname, resp.City, resp.State = "", "", "", "", ""
	}

	c.JSON(http.StatusOK, resp)
}
