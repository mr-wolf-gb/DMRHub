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

package repeaters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func putAuthKey(t *testing.T, router *gin.Engine, id uint, jar testutils.CookieJar, body apimodels.RepeaterAuthKeyPost) (apimodels.RepeaterAuthKeyResponse, *httptest.ResponseRecorder) {
	t.Helper()
	jsonBytes, err := json.Marshal(body)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "/api/v1/repeaters/"+strconv.FormatUint(uint64(id), 10)+"/auth-key", bytes.NewBuffer(jsonBytes))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range jar.Cookies() {
		req.Header.Add("Cookie", cookie.String())
	}
	router.ServeHTTP(w, req)
	var resp apimodels.RepeaterAuthKeyResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp, w
}

func TestPUTRepeaterAuthKeyManual(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)

	repeaterPost := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, jar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	manual := strings.Repeat("Ab", 20)
	resp, w := putAuthKey(t, router, repeaterPost.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "manual", Key: manual})
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, resp.Changed)
	assert.Empty(t, resp.Key, "a manual key must never be echoed back")

	var stored models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&stored, repeaterPost.RadioID).Error)
	assert.Equal(t, strings.Repeat("ab", 20), stored.Password, "the manual key is stored in lowercase without changing its bytes")

	// The stored key must never come back in an API response.
	_, w = testutils.GetRepeater(t, router, repeaterPost.RadioID, jar)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), manual)
	assert.NotContains(t, w.Body.String(), "password")
}

func TestPUTRepeaterAuthKeyRejectsMalformed(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)
	repeaterPost := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, jar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	var before models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&before, repeaterPost.RadioID).Error)

	for _, key := range []string{
		"",
		"abc",
		strings.Repeat("a", 39),
		strings.Repeat("a", 41),
		strings.Repeat("z", 40),
		strings.Repeat("a", 38) + "g0",
	} {
		_, w := putAuthKey(t, router, repeaterPost.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "manual", Key: key})
		assert.Equal(t, http.StatusBadRequest, w.Code, "key %q must be rejected", key)
	}

	var after models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&after, repeaterPost.RadioID).Error)
	assert.Equal(t, before.Password, after.Password, "a rejected key must not change the stored key")
}

// TestPUTRepeaterAuthKeyErrorsCarryCodes pins the stable codes the frontend
// localizes; the English message stays as a diagnostic fallback.
func TestPUTRepeaterAuthKeyErrorsCarryCodes(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)

	ipsc := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, jar, ipsc)
	require.Equal(t, http.StatusOK, w.Code)

	_, w = putAuthKey(t, router, ipsc.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "manual", Key: "abc"})
	require.Equal(t, http.StatusBadRequest, w.Code)
	var body apimodels.Error
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, apimodels.CodeRepeaterAuthKeyInvalid, body.Code)
	assert.Equal(t, "the auth key must be exactly 40 hexadecimal characters", body.Error)

	_, w = putAuthKey(t, router, ipsc.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "replace"})
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, apimodels.CodeRepeaterAuthKeyBadMode, body.Code)

	mmdvm := apimodels.RepeaterPost{RadioID: 300206801, Type: "mmdvm"}
	_, w = testutils.CreateRepeater(t, router, jar, mmdvm)
	require.Equal(t, http.StatusOK, w.Code)
	_, w = putAuthKey(t, router, mmdvm.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "generate"})
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, apimodels.CodeRepeaterAuthKeyNotIPSC, body.Code)
}

func TestPUTRepeaterAuthKeyKeepPreserves(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)
	repeaterPost := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, jar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	var before models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&before, repeaterPost.RadioID).Error)

	resp, w := putAuthKey(t, router, repeaterPost.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "keep"})
	require.Equal(t, http.StatusOK, w.Code)
	assert.False(t, resp.Changed)

	var after models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&after, repeaterPost.RadioID).Error)
	assert.Equal(t, before.Password, after.Password)
}

func TestPUTRepeaterAuthKeyGenerate(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)
	repeaterPost := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, jar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	var before models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&before, repeaterPost.RadioID).Error)

	resp, w := putAuthKey(t, router, repeaterPost.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "generate"})
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, resp.Changed)
	assert.Len(t, resp.Key, 40, "a generated key is shown once so the repeater can be programmed")

	var after models.Repeater
	require.NoError(t, tdb.DB().Select("id", "password").First(&after, repeaterPost.RadioID).Error)
	assert.Len(t, after.Password, 40)
	assert.NotEqual(t, before.Password, after.Password)
}

func TestPUTRepeaterAuthKeyRejectsMMDVM(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)
	repeaterPost := apimodels.RepeaterPost{RadioID: 300206801, Type: "mmdvm"}
	_, w := testutils.CreateRepeater(t, router, jar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	_, w = putAuthKey(t, router, repeaterPost.RadioID, jar, apimodels.RepeaterAuthKeyPost{Mode: "generate"})
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPUTRepeaterAuthKeyNeedsOwnership(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	owner := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, ownerJar := testutils.CreateAndLoginUser(t, router, owner)
	repeaterPost := apimodels.RepeaterPost{RadioID: 13000201, Type: "ipsc"}
	_, w := testutils.CreateRepeater(t, router, ownerJar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	other := apimodels.UserRegistration{DMRId: 3002069, Callsign: "N6CALL2", Username: "otheruser", Password: "password"}
	_, _, otherJar := testutils.CreateAndLoginUser(t, router, other)

	_, w = putAuthKey(t, router, repeaterPost.RadioID, otherJar, apimodels.RepeaterAuthKeyPost{Mode: "generate"})
	assert.Equal(t, http.StatusForbidden, w.Code)
}
