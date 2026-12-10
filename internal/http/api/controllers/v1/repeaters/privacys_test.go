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

package repeaters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func privacyKeysRequest(t *testing.T, router *gin.Engine, method string, id uint, jar testutils.CookieJar, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	w := httptest.NewRecorder()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("/api/v1/repeaters/%d/privacy-keys", id), &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range jar.Cookies() {
		req.Header.Add("Cookie", cookie.String())
	}
	router.ServeHTTP(w, req)
	return w
}

// TestPrivacyKeysRoundTrip checks that the owner stores a key, that no response
// ever contains its value, and that a rename without a value keeps it.
func TestPrivacyKeysRoundTrip(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	owner := apimodels.UserRegistration{DMRId: 3002071, Callsign: "N6KEY", Username: "keyowner", Password: "password"}
	_, _, ownerJar := testutils.CreateAndLoginUser(t, router, owner)
	repeaterPost := apimodels.RepeaterPost{RadioID: 15000205, Type: "ipsc", Kind: apimodels.RepeaterKindRepeater}
	_, w := testutils.CreateRepeater(t, router, ownerJar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	put := apimodels.RepeaterPrivacyKeysPut{Keys: []apimodels.RepeaterPrivacyKeyPut{
		{Name: "main", KeyID: 35, Key: "0A1B2C3D4E"},
	}}
	w = privacyKeysRequest(t, router, http.MethodPut, repeaterPost.RadioID, ownerJar, put)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "0A1B2C3D4E", "the response never echoes the key")
	assert.NotContains(t, w.Body.String(), "0a1b2c3d4e")

	var stored models.RepeaterPrivacyKey
	require.NoError(t, tdb.DB().First(&stored, "repeater_id = ?", repeaterPost.RadioID).Error)
	assert.Equal(t, "0A1B2C3D4E", stored.Key)
	assert.Equal(t, uint8(35), stored.KeyID)

	w = privacyKeysRequest(t, router, http.MethodGet, repeaterPost.RadioID, ownerJar, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "0A1B2C3D4E", "the list never returns the key")
	assert.NotContains(t, w.Body.String(), "0a1b2c3d4e")
	var list struct {
		Keys []apimodels.RepeaterPrivacyKey `json:"keys"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Len(t, list.Keys, 1)
	assert.Equal(t, uint8(35), list.Keys[0].KeyID)
	assert.Equal(t, "main", list.Keys[0].Name)
	assert.True(t, list.Keys[0].HasKey)

	// A rename without a value keeps the stored secret, so the UI never has to
	// ask for it again.
	rename := apimodels.RepeaterPrivacyKeysPut{Keys: []apimodels.RepeaterPrivacyKeyPut{
		{Name: "renamed", KeyID: 35},
	}}
	w = privacyKeysRequest(t, router, http.MethodPut, repeaterPost.RadioID, ownerJar, rename)
	require.Equal(t, http.StatusOK, w.Code)
	stored = models.RepeaterPrivacyKey{}
	require.NoError(t, tdb.DB().First(&stored, "repeater_id = ?", repeaterPost.RadioID).Error)
	assert.Equal(t, "renamed", stored.Name)
	assert.Equal(t, "0A1B2C3D4E", stored.Key)
}

// TestPrivacyKeysAuthorization checks that only the owner or an admin may read
// or replace the list.
func TestPrivacyKeysAuthorization(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	owner := apimodels.UserRegistration{DMRId: 3002072, Callsign: "N6OWN", Username: "own2", Password: "password"}
	_, _, ownerJar := testutils.CreateAndLoginUser(t, router, owner)
	repeaterPost := apimodels.RepeaterPost{RadioID: 15000206, Type: "ipsc", Kind: apimodels.RepeaterKindRepeater}
	_, w := testutils.CreateRepeater(t, router, ownerJar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	other := apimodels.UserRegistration{DMRId: 3002073, Callsign: "N6OTH", Username: "oth2", Password: "password"}
	_, _, otherJar := testutils.CreateAndLoginUser(t, router, other)

	put := apimodels.RepeaterPrivacyKeysPut{Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "mine", KeyID: 1, Key: "9988776655"}}}
	assert.Equal(t, http.StatusForbidden, privacyKeysRequest(t, router, http.MethodPut, repeaterPost.RadioID, otherJar, put).Code)
	assert.Equal(t, http.StatusForbidden, privacyKeysRequest(t, router, http.MethodGet, repeaterPost.RadioID, otherJar, nil).Code)

	var count int64
	require.NoError(t, tdb.DB().Model(&models.RepeaterPrivacyKey{}).Where("repeater_id = ?", repeaterPost.RadioID).Count(&count).Error)
	assert.Zero(t, count, "a refused write stores nothing")

	_, _, adminJar := testutils.LoginAdmin(t, router)
	require.Equal(t, http.StatusOK, privacyKeysRequest(t, router, http.MethodPut, repeaterPost.RadioID, adminJar, put).Code)
	require.Equal(t, http.StatusOK, privacyKeysRequest(t, router, http.MethodGet, repeaterPost.RadioID, adminJar, nil).Code)
}

// TestPrivacyKeysValidation checks the refusals of a bad key list.
func TestPrivacyKeysValidation(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	owner := apimodels.UserRegistration{DMRId: 3002074, Callsign: "N6VAL", Username: "val2", Password: "password"}
	_, _, ownerJar := testutils.CreateAndLoginUser(t, router, owner)
	repeaterPost := apimodels.RepeaterPost{RadioID: 15000207, Type: "ipsc", Kind: apimodels.RepeaterKindRepeater}
	_, w := testutils.CreateRepeater(t, router, ownerJar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	for name, put := range map[string]apimodels.RepeaterPrivacyKeysPut{
		"key id zero":     {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "a", KeyID: 0, Key: "0A1B2C3D4E"}}},
		"duplicate id":    {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "a", KeyID: 5, Key: "0A1B2C3D4E"}, {Name: "b", KeyID: 5, Key: "9988776655"}}},
		"short value":     {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "a", KeyID: 5, Key: "0A1B2C3D4"}}},
		"not hexadecimal": {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "a", KeyID: 5, Key: "0A1B2C3D4Z"}}},
		"name too long":   {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: string(bytes.Repeat([]byte("n"), 65)), KeyID: 5, Key: "0A1B2C3D4E"}}},
		"missing value":   {Keys: []apimodels.RepeaterPrivacyKeyPut{{Name: "a", KeyID: 5}}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, http.StatusBadRequest, privacyKeysRequest(t, router, http.MethodPut, repeaterPost.RadioID, ownerJar, put).Code)
		})
	}

	var count int64
	require.NoError(t, tdb.DB().Model(&models.RepeaterPrivacyKey{}).Where("repeater_id = ?", repeaterPost.RadioID).Count(&count).Error)
	assert.Zero(t, count, "a refused list stores nothing")
}
