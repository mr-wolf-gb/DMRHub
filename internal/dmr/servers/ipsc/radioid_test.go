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

package ipsc

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
	ipscwire "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc"
	ipscauth "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc/ipscauth"
	"github.com/stretchr/testify/require"
)

// TestSevenAndEightDigitPeersAuthenticateWithStoredKey registers a 7-digit
// and an 8-digit IPSC repeater against the real DB key lookup, which is the
// path a manual auth key takes after SetRepeaterPassword.
func TestSevenAndEightDigitPeersAuthenticateWithStoredKey(t *testing.T) {
	t.Parallel()
	dbConn := testDB(t)
	for _, id := range []uint{2000001, 16000001} {
		require.NoError(t, dbConn.Create(&models.Repeater{
			RepeaterConfiguration: models.RepeaterConfiguration{
				ID:       id,
				Callsign: fmt.Sprintf("I%04dST", id%10000),
			},
			Type:     models.RepeaterTypeIPSC,
			Password: testHexKey,
		}).Error)
	}

	s, srv := newHubServer(t, dbConn)
	for _, id := range []uint32{2000001, 16000001} {
		client, addr := dialServer(t, srv)
		if err := s.handlePacket(context.Background(), signTestPacket(t, control(t, ipscwire.OpRegisterRequest, id)), addr); err != nil {
			t.Fatalf("register %d: %v", id, err)
		}
		if r := readUDP(t, client); ipscwire.Opcode(r[0]) != ipscwire.OpRegisterReply {
			t.Fatalf("register reply for %d has opcode 0x%02x", id, r[0])
		}
		if got := peers(s, id); got != 1 {
			t.Fatalf("peer %d registered %d times, want once", id, got)
		}
	}
}

// TestEightDigitPeerWithWrongKeyIsRejected proves an 8-digit repeater must
// present the key stored for it; another key is ignored and it never
// registers.
func TestEightDigitPeerWithWrongKeyIsRejected(t *testing.T) {
	t.Parallel()
	dbConn := testDB(t)
	require.NoError(t, dbConn.Create(&models.Repeater{
		RepeaterConfiguration: models.RepeaterConfiguration{ID: 16000001, Callsign: "I0001ST"},
		Type:                  models.RepeaterTypeIPSC,
		Password:              testHexKey,
	}).Error)

	s, _ := newHubServer(t, dbConn)
	wrong, err := ipscauth.ParseKey("1111111111111111111111111111111111111111")
	require.NoError(t, err)
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 62031}
	err = s.handlePacket(context.Background(), signWith(t, wrong, control(t, ipscwire.OpRegisterRequest, 16000001)), addr)
	require.ErrorIs(t, err, ErrPacketIgnored)
	require.Zero(t, peers(s, 16000001))
}
