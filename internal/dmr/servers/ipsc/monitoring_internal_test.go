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

package ipsc

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/USA-RedDragon/DMRHub/internal/monitoring"
	ipscwire "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc"
	ipscauth "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc/ipscauth"
	ipscsession "github.com/USA-RedDragon/dmrgo/v2/transport/ipsc/ipscsession"
	"github.com/stretchr/testify/require"
)

// captureEvents points the server at a recorder and returns it.
func captureEvents(s *IPSCServer) *monitoring.Recorder {
	rec := monitoring.NewRecorder(16)
	s.monitor = monitoring.NewEmitter(rec)
	return rec
}

func findEvent(t *testing.T, events []monitoring.Event, kind string) monitoring.Event {
	t.Helper()
	for _, ev := range events {
		if ev.Type == kind {
			return ev
		}
	}
	t.Fatalf("no %q event in %v", kind, events)
	return monitoring.Event{}
}

func TestRecordsAnAcceptedIPSCConnectionAndItsAuth(t *testing.T) {
	t.Parallel()
	const id = uint32(13000201)
	s, _ := newTestServerWithUDP(t)
	rec := captureEvents(s)
	addr := &net.UDPAddr{IP: net.IPv4(10, 1, 2, 3), Port: 51000}

	require.NoError(t, s.handlePacket(context.Background(), signTestPacket(t, control(t, ipscwire.OpRegisterRequest, id)), addr))

	events := rec.Recent(0)
	accepted := findEvent(t, events, "ipsc.connection.accepted")
	if accepted.Result != monitoring.ResultAccepted {
		t.Errorf("result = %q", accepted.Result)
	}
	if accepted.RepeaterID != uint(id) {
		t.Errorf("repeater = %d, want %d", accepted.RepeaterID, id)
	}
	if accepted.SourceIP != "10.1.2.3" || accepted.SourcePort != 51000 {
		t.Errorf("source = %s:%d", accepted.SourceIP, accepted.SourcePort)
	}
	if accepted.Category != monitoring.CategoryConnection || accepted.Protocol != monitoring.ProtocolIPSC {
		t.Errorf("category/protocol = %s/%s", accepted.Category, accepted.Protocol)
	}

	auth := findEvent(t, events, "ipsc.auth.succeeded")
	if auth.Result != monitoring.ResultAccepted || auth.RepeaterID != uint(id) {
		t.Errorf("auth event = %+v", auth)
	}
	if auth.Category != monitoring.CategoryAuthentication {
		t.Errorf("auth category = %s", auth.Category)
	}
	for _, ev := range []monitoring.Event{accepted, auth} {
		if ev.ID == "" || ev.Timestamp.IsZero() {
			t.Errorf("event without identity or time: %+v", ev)
		}
	}
}

func TestRecordsAFailedIPSCAuthWithoutTheKey(t *testing.T) {
	t.Parallel()
	s, _ := newTestServerWithUDP(t)
	rec := captureEvents(s)
	other, err := ipscauth.ParseKey(strings.Repeat("00", 18) + "5678")
	require.NoError(t, err)
	addr := &net.UDPAddr{IP: net.IPv4(10, 4, 5, 6), Port: 52000}

	packet := signWith(t, other, control(t, ipscwire.OpRegisterRequest, 13000202))
	err = s.handlePacket(context.Background(), packet, addr)
	require.ErrorIs(t, err, ErrPacketIgnored)

	ev := findEvent(t, rec.Recent(0), "ipsc.auth.failed")
	if ev.Result != monitoring.ResultRejected {
		t.Errorf("result = %q, want rejected", ev.Result)
	}
	if ev.ReasonCode != monitoring.ReasonAuthResponseMismatch {
		t.Errorf("reason = %q", ev.ReasonCode)
	}
	if ev.RepeaterID != 13000202 || ev.SourceIP != "10.4.5.6" || ev.SourcePort != 52000 {
		t.Errorf("event = %+v", ev)
	}
	if ev.Explanation == "" || strings.Contains(ev.Explanation, testHexKey) {
		t.Errorf("explanation leaks the key or says nothing: %q", ev.Explanation)
	}
	if ev.Metadata != nil {
		t.Errorf("auth event carries metadata that could hold key material: %v", ev.Metadata)
	}
	if len(rec.Recent(0)) != 1 {
		t.Errorf("a failed auth should record one event, got %d", len(rec.Recent(0)))
	}
}

func TestRecordsATimedOutPeer(t *testing.T) {
	t.Parallel()
	const id = uint32(13000203)
	s, _ := newTestServerWithUDP(t)
	rec := captureEvents(s)
	addr := &net.UDPAddr{IP: net.IPv4(10, 7, 8, 9), Port: 53000}
	require.NoError(t, s.handlePacket(context.Background(), signTestPacket(t, control(t, ipscwire.OpRegisterRequest, id)), addr))
	from, ok := ipscsession.AddrOf(addr.IP, addr.Port)
	require.True(t, ok)

	s.mu.Lock()
	s.apply(context.Background(), []ipscsession.Output{{
		Kind:   ipscsession.OutputDown,
		ID:     id,
		Reason: ipscsession.ReasonTimeout,
		Addr:   from,
	}})
	s.mu.Unlock()

	ev := findEvent(t, rec.Recent(0), "ipsc.connection.timeout")
	if ev.ReasonCode != monitoring.ReasonPeerTimeout || ev.Severity != monitoring.SeverityWarning {
		t.Errorf("timeout event = %+v", ev)
	}
	if ev.RepeaterID != uint(id) {
		t.Errorf("repeater = %d", ev.RepeaterID)
	}
}

func TestRecordsARejectedUnknownPeer(t *testing.T) {
	t.Parallel()
	s, _ := newHubServer(t, testDB(t))
	rec := captureEvents(s)
	addr := &net.UDPAddr{IP: net.IPv4(10, 10, 10, 10), Port: 54000}

	err := s.handlePacket(context.Background(), control(t, ipscwire.OpRegisterRequest, 42), addr)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnknownPeer), "err = %v", err)

	ev := findEvent(t, rec.Recent(0), "ipsc.connection.rejected")
	if ev.Result != monitoring.ResultRejected || ev.ReasonCode != monitoring.ReasonUnknownPeer {
		t.Errorf("rejected event = %+v", ev)
	}
	if ev.RepeaterID != 42 || ev.SourceIP != "10.10.10.10" || ev.SourcePort != 54000 {
		t.Errorf("event = %+v", ev)
	}
}
