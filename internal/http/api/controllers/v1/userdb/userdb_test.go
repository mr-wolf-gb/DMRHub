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

package userdb_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGETUserDBEntryFallsBackToLocalUser(t *testing.T) {
	router, tdb, err := testutils.CreateTestDBRouter()
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)

	const id = uint(13000003)
	const callsign = "ONPC03"
	require.NoError(t, tdb.DB().Create(&models.User{
		ID:       id,
		Callsign: callsign,
		Username: "onpc03",
		Approved: true,
	}).Error)

	w := testutils.Do(t, router, testutils.CookieJar{}, http.MethodGet, fmt.Sprintf("/api/v1/userdb/%d", id), nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var body struct {
		ID       uint   `json:"id"`
		RadioID  uint   `json:"radio_id"`
		Callsign string `json:"callsign"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, id, body.ID)
	assert.Equal(t, id, body.RadioID)
	assert.Equal(t, callsign, body.Callsign)
}

func TestGETUserDBEntryResolvesAnOwnedRadioID(t *testing.T) {
	router, tdb, err := testutils.CreateTestDBRouter()
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)

	const userID = uint(1947)
	const radioID = uint(13000003)
	const callsign = "ONPC-IT"
	require.NoError(t, tdb.DB().Create(&models.User{
		ID:       userID,
		Callsign: callsign,
		Username: "o1947",
		Approved: true,
	}).Error)
	require.NoError(t, tdb.DB().Create(&models.UserRadioID{
		UserID:     userID,
		RadioID:    radioID,
		VerifiedAt: time.Now(),
	}).Error)

	w := testutils.Do(t, router, testutils.CookieJar{}, http.MethodGet, fmt.Sprintf("/api/v1/userdb/%d", radioID), nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var body struct {
		ID       uint   `json:"id"`
		Callsign string `json:"callsign"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, radioID, body.ID)
	assert.Equal(t, callsign, body.Callsign)
}

func TestGETUserDBEntryUnknownIDIsNotFound(t *testing.T) {
	router, tdb, err := testutils.CreateTestDBRouter()
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)

	w := testutils.Do(t, router, testutils.CookieJar{}, http.MethodGet, "/api/v1/userdb/13000099", nil)
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
}

func TestGETUserDBEntryRejectsInvalidID(t *testing.T) {
	router, tdb, err := testutils.CreateTestDBRouter()
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)

	w := testutils.Do(t, router, testutils.CookieJar{}, http.MethodGet, "/api/v1/userdb/notanumber", nil)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
}
