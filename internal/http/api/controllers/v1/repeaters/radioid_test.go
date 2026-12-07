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
	"net/http"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPOSTRepeaterRadioIDKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		post apimodels.RepeaterPost
		code int
	}{
		{"six digit repeater", apimodels.RepeaterPost{RadioID: 991360}, http.StatusOK},
		{"seven digit repeater", apimodels.RepeaterPost{RadioID: 1300020}, http.StatusOK},
		{"eight digit ONPC repeater", apimodels.RepeaterPost{RadioID: 13000201}, http.StatusOK},
		{"eight digit IPSC repeater", apimodels.RepeaterPost{RadioID: 13230099, Type: "ipsc"}, http.StatusOK},
		{"existing nine digit hotspot", apimodels.RepeaterPost{RadioID: 300206801}, http.StatusOK},
		{"five digit ID", apimodels.RepeaterPost{RadioID: 13000}, http.StatusBadRequest},
		{"ten digit ID", apimodels.RepeaterPost{RadioID: 1300020100}, http.StatusBadRequest},
		{"eight digit above the 24-bit field", apimodels.RepeaterPost{RadioID: 16777216}, http.StatusBadRequest},
		{"eight digit above the 24-bit field, high", apimodels.RepeaterPost{RadioID: 99999999}, http.StatusBadRequest},
		{"an eight digit repeater is not a hotspot", apimodels.RepeaterPost{RadioID: 13000201, Kind: apimodels.RepeaterKindHotspot}, http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router, tdb, err := testutils.CreateTestDBRouterWithHub()
			require.NoError(t, err)
			defer tdb.CloseDB()

			user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
			_, _, jar := testutils.CreateAndLoginUser(t, router, user)

			_, w := testutils.CreateRepeater(t, router, jar, tc.post)
			assert.Equal(t, tc.code, w.Code, w.Body.String())
		})
	}
}
