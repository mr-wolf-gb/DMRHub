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
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/dmr/servers/ipsc"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	ipscwire "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc"
	ipscauth "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc/ipscauth"
	ipscsession "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc/ipscsession"
	"github.com/USA-RedDragon/configulator/v2"
	"github.com/stretchr/testify/require"
)

// TestAuthKeyFromEndpointLogsInIPSCSession writes a key through the HTTP
// endpoint and then logs a real IPSC session in with that same key. The
// endpoint response never shows the manual key, so this is the only proof
// that what an operator saves is what the IPSC server verifies.
func TestAuthKeyFromEndpointLogsInIPSCSession(t *testing.T) {
	t.Parallel()

	router, tdb, err := testutils.CreateTestDBRouterWithHub()
	require.NoError(t, err)
	defer tdb.CloseDB()

	user := apimodels.UserRegistration{DMRId: 3002068, Callsign: "N6CALL", Username: "testuser", Password: "password"}
	_, _, jar := testutils.CreateAndLoginUser(t, router, user)

	const repeaterID = uint(13000201)
	_, w := testutils.CreateRepeater(t, router, jar, apimodels.RepeaterPost{RadioID: repeaterID, Type: "ipsc"})
	require.Equal(t, http.StatusOK, w.Code)

	key := strings.Repeat("5f", 20)
	resp, w := putAuthKey(t, router, repeaterID, jar, apimodels.RepeaterAuthKeyPost{Mode: "manual", Key: key})
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, resp.Changed)
	require.Empty(t, resp.Key)

	// Start the real IPSC server on the database and hub of the router, then
	// log in as the repeater with the key that the endpoint stored.
	cfg, err := configulator.New(config.ConfigSchema()).Default()
	require.NoError(t, err)
	cfg.DMR.IPSC.Enabled = true
	cfg.DMR.IPSC.Bind = "127.0.0.1"
	cfg.DMR.IPSC.Port = 0
	cfg.DMR.IPSC.NetworkID = 999999

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := ipsc.NewIPSCServer(&cfg, tdb.Hub(), tdb.DB())
	require.NoError(t, server.Start(ctx))
	defer func() { _ = server.Stop(context.Background()) }()

	parsedKey, err := ipscauth.ParseKey(key)
	require.NoError(t, err)
	packet, err := (&ipscwire.Control{
		Opcode: ipscwire.OpRegisterRequest,
		ID:     uint32(repeaterID),
		Mode:   ipscsession.ModeDefault,
	}).AppendBinary(nil)
	require.NoError(t, err)
	signed, err := ipscauth.NewKey(parsedKey).Sign(packet)
	require.NoError(t, err)

	conn, err := net.DialUDP("udp", nil, server.Addr().(*net.UDPAddr))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = conn.Write(signed)
	require.NoError(t, err)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	buf := make([]byte, 1500)
	n, _, err := conn.ReadFromUDP(buf)
	require.NoError(t, err, "the IPSC server did not answer the login")
	require.Equal(t, byte(ipscwire.OpRegisterReply), buf[0], "the key saved by the endpoint did not log the repeater in")
	require.Greater(t, n, 0)
}
