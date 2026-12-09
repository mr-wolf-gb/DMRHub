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

package mmdvm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/monitoring"
	"github.com/USA-RedDragon/dmrgo/v2/transport/dmrd"
	"github.com/USA-RedDragon/dmrgo/v2/transport/dmrd/dmrdauth"
	dmrdsession "github.com/USA-RedDragon/dmrgo/v2/transport/dmrd/dmrdsession"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// captureEvents replaces the emitter of s with one that keeps its events,
// so that a test reads only the events of its own server.
func captureEvents(s *Server) *monitoring.Recorder {
	rec := monitoring.NewRecorder(32)
	s.monitor = monitoring.NewEmitter(rec)
	return rec
}

// findEvent returns the only event of the recorder with kind.
func findEvent(t *testing.T, rec *monitoring.Recorder, kind string) monitoring.Event {
	t.Helper()
	var found []monitoring.Event
	for _, ev := range rec.Recent(0) {
		if ev.Type == kind {
			found = append(found, ev)
		}
	}
	require.Len(t, found, 1, "events of type %s", kind)
	return found[0]
}

// TestALoginRecordsConnectionAuthAndConfigEvents logs a repeater in and
// checks the events of its accepted connection, its authentication and its
// config. No event may carry the password or the token of the login.
func TestALoginRecordsConnectionAuthAndConfigEvents(t *testing.T) {
	t.Parallel()
	r := newRecordRig(t, 311896)
	rec := captureEvents(r.a)

	r.auth()
	r.a.handleFrom(context.Background(), r.from, rptc(t, dmrd.DialectMMDVM, r.id), time.Now())
	require.Equal(t, dmrd.CommandRPTACK, r.next(r.pa, "RPTACK of the config"))
	r.a.lookups.Wait()

	accepted := findEvent(t, rec, "mmdvm.connection.accepted")
	assert.Equal(t, monitoring.CategoryConnection, accepted.Category)
	assert.Equal(t, monitoring.ProtocolMMDVM, accepted.Protocol)
	assert.Equal(t, monitoring.ResultAccepted, accepted.Result)
	assert.Equal(t, uint(r.id), accepted.RepeaterID)
	assert.Equal(t, "127.0.0.1", accepted.SourceIP)

	auth := findEvent(t, rec, "mmdvm.auth.succeeded")
	assert.Equal(t, monitoring.CategoryAuthentication, auth.Category)
	assert.Equal(t, monitoring.ResultAccepted, auth.Result)
	assert.Equal(t, uint(r.id), auth.RepeaterID)

	config := findEvent(t, rec, "mmdvm.config.accepted")
	assert.Equal(t, monitoring.CategoryConnection, config.Category)
	assert.Equal(t, uint(r.id), config.RepeaterID)

	for _, ev := range []monitoring.Event{accepted, auth, config} {
		raw, err := json.Marshal(ev)
		require.NoError(t, err)
		assert.NotContains(t, strings.ToLower(string(raw)), strings.ToLower(testPassword), "an event carried the password")
		assert.Empty(t, ev.Metadata)
	}
}

// TestAnUnknownRepeaterIsRejected records a login of an ID that is not a
// repeater as a rejected connection with unknown_repeater.
func TestAnUnknownRepeaterIsRejected(t *testing.T) {
	t.Parallel()
	r := newRecordRig(t, 311897)
	rec := captureEvents(r.a)

	const unknown = uint32(999999)
	r.send(r.a, dmrd.Control{Command: dmrd.CommandRPTL, ID: unknown})
	r.a.lookups.Wait()
	r.next(r.pa, "refusal of the login")

	ev := findEvent(t, rec, "mmdvm.connection.rejected")
	assert.Equal(t, monitoring.CategoryConnection, ev.Category)
	assert.Equal(t, monitoring.ResultRejected, ev.Result)
	assert.Equal(t, monitoring.ReasonUnknownRepeater, ev.ReasonCode)
	assert.Equal(t, uint(unknown), ev.RepeaterID)
	assert.Equal(t, "127.0.0.1", ev.SourceIP)
}

// TestAWrongTokenIsRejected records a login whose token does not match the
// password as a failed authentication.
func TestAWrongTokenIsRejected(t *testing.T) {
	t.Parallel()
	r := newRecordRig(t, 311898)
	rec := captureEvents(r.a)

	r.send(r.a, dmrd.Control{Command: dmrd.CommandRPTL, ID: r.id})
	require.Equal(t, dmrd.CommandRPTACK, r.next(r.pa, "salt"))
	token, err := dmrdauth.Token(dmrd.DialectMMDVM, testSalt, []byte("not-the-password"))
	require.NoError(t, err)
	r.send(r.a, dmrd.Control{Command: dmrd.CommandRPTK, ID: r.id, Token: token})
	r.next(r.pa, "refusal of the login")

	ev := findEvent(t, rec, "mmdvm.auth.failed")
	assert.Equal(t, monitoring.CategoryAuthentication, ev.Category)
	assert.Equal(t, monitoring.SeverityWarning, ev.Severity)
	assert.Equal(t, monitoring.ResultRejected, ev.Result)
	assert.Equal(t, monitoring.ReasonAuthResponseMismatch, ev.ReasonCode)
	assert.Equal(t, uint(r.id), ev.RepeaterID)
}

// TestAPacketThatDoesNotDecodeIsRejected records a data packet of a known
// command that cannot be decoded.
func TestAPacketThatDoesNotDecodeIsRejected(t *testing.T) {
	t.Parallel()
	r := newRecordRig(t, 311899)
	rec := captureEvents(r.a)

	r.a.data(context.Background(), dmrdsession.Output{
		Kind:    dmrdsession.OutputData,
		Command: dmrd.CommandDMRD,
		Packet:  []byte("DMRD"),
		ID:      r.id,
	}, time.Now())

	ev := findEvent(t, rec, "mmdvm.packet.rejected")
	assert.Equal(t, monitoring.CategoryPacket, ev.Category)
	assert.Equal(t, monitoring.ResultRejected, ev.Result)
	assert.Equal(t, monitoring.ReasonMalformedPacket, ev.ReasonCode)
	assert.Equal(t, uint(r.id), ev.RepeaterID)
}

func TestDownEventNamesTimeoutsAndCloses(t *testing.T) {
	t.Parallel()
	kind, reason, severity, ok := downEvent(dmrdsession.Output{Reason: dmrdsession.ReasonTimeout})
	assert.True(t, ok)
	assert.Equal(t, "mmdvm.connection.timeout", kind)
	assert.Equal(t, monitoring.ReasonPeerTimeout, reason)
	assert.Equal(t, monitoring.SeverityWarning, severity)

	kind, reason, severity, ok = downEvent(dmrdsession.Output{Reason: dmrdsession.ReasonClosed})
	assert.True(t, ok)
	assert.Equal(t, "mmdvm.connection.closed", kind)
	assert.Equal(t, monitoring.ReasonPeerClosed, reason)
	assert.Equal(t, monitoring.SeverityInfo, severity)

	_, _, _, ok = downEvent(dmrdsession.Output{Reason: dmrdsession.ReasonLogin})
	assert.False(t, ok, "a new login is not the end of a connection")
}
