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
	"net/http"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func radioPatch(colorCode, slots uint8) apimodels.RepeaterPatch {
	p := apimodels.RepeaterPatch{}
	p.ColorCode = &colorCode
	p.Slots = &slots
	return p
}

// TestPATCHRepeaterRadioConfiguration sets the color code and the timeslots
// of a repeater, which start empty for an internally allocated ID, as the
// owner and as an admin. Another user may not, and a value outside the
// range is refused without changing the repeater.
func TestPATCHRepeaterRadioConfiguration(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	owner := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, ownerJar := testutils.CreateAndLoginUser(t, router, owner)
	other := apimodels.UserRegistration{DMRId: 3002069, Callsign: "N0CALL", Username: "other", Password: "password"}
	_, _, otherJar := testutils.CreateAndLoginUser(t, router, other)
	repeaterPost := apimodels.RepeaterPost{RadioID: 15000203}
	_, w := testutils.CreateRepeater(t, router, ownerJar, repeaterPost)
	require.Equal(t, http.StatusOK, w.Code)

	stored := models.Repeater{}
	require.NoError(t, tdb.DB().First(&stored, repeaterPost.RadioID).Error)
	assert.Zero(t, stored.ColorCode, "an internal ID starts with no color code")
	assert.Zero(t, stored.Slots)

	_, w = testutils.PatchRepeater(t, router, repeaterPost.RadioID, otherJar, radioPatch(7, 2))
	assert.Equal(t, http.StatusForbidden, w.Code, "only the owner or an admin may change the radio settings")

	_, w = testutils.PatchRepeater(t, router, repeaterPost.RadioID, ownerJar, radioPatch(16, 2))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	_, w = testutils.PatchRepeater(t, router, repeaterPost.RadioID, ownerJar, radioPatch(7, 5))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	stored = models.Repeater{}
	require.NoError(t, tdb.DB().First(&stored, repeaterPost.RadioID).Error)
	assert.Zero(t, stored.ColorCode, "a refused color code leaves the repeater unchanged")
	assert.Zero(t, stored.Slots)

	_, w = testutils.PatchRepeater(t, router, repeaterPost.RadioID, ownerJar, radioPatch(7, 2))
	require.Equal(t, http.StatusOK, w.Code)
	stored = models.Repeater{}
	require.NoError(t, tdb.DB().First(&stored, repeaterPost.RadioID).Error)
	assert.Equal(t, uint8(7), stored.ColorCode)
	assert.Equal(t, uint(2), stored.Slots)

	_, _, adminJar := testutils.LoginAdmin(t, router)
	_, w = testutils.PatchRepeater(t, router, repeaterPost.RadioID, adminJar, radioPatch(1, 1))
	require.Equal(t, http.StatusOK, w.Code)
	stored = models.Repeater{}
	require.NoError(t, tdb.DB().First(&stored, repeaterPost.RadioID).Error)
	assert.Equal(t, uint8(1), stored.ColorCode)
	assert.Equal(t, uint(1), stored.Slots)
}
