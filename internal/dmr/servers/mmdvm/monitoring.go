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
	"errors"
	"net"
	"strconv"

	"github.com/USA-RedDragon/DMRHub/internal/monitoring"
	dmrdsession "github.com/USA-RedDragon/dmrgo/v2/transport/dmrd/dmrdsession"
)

// Monitor returns the emitter of the server. Tests replace its sink to read
// the events that the server records.
func (s *Server) Monitor() *monitoring.Emitter {
	return s.monitor
}

// emitEvent records ev. It is a no-op when the server has no emitter.
func (s *Server) emitEvent(ev monitoring.Event) {
	if s == nil || s.monitor == nil {
		return
	}
	s.monitor.Emit(ev)
}

// eventSource fills the source of ev from the address of the repeater at ep.
func eventSource(ev *monitoring.Event, ep endpoint) {
	if ep.addr == nil {
		return
	}
	if addr, ok := ep.addr.(*net.UDPAddr); ok {
		if addr.IP != nil {
			ev.SourceIP = addr.IP.String()
		}
		if addr.Port > 0 && addr.Port <= 65535 {
			ev.SourcePort = uint16(addr.Port)
		}
		return
	}
	host, port, err := net.SplitHostPort(ep.addr.String())
	if err != nil {
		ev.SourceIP = ep.addr.String()
		return
	}
	ev.SourceIP = host
	if n, err := strconv.Atoi(port); err == nil && n > 0 && n <= 65535 {
		ev.SourcePort = uint16(n)
	}
}

// packetRejected records a packet of the repeater id that its command names
// but that could not be decoded.
func (s *Server) packetRejected(id uint32, explanation string) {
	s.emitEvent(monitoring.Event{
		Severity:    monitoring.SeverityWarning,
		Category:    monitoring.CategoryPacket,
		Protocol:    monitoring.ProtocolMMDVM,
		Type:        "mmdvm.packet.rejected",
		Result:      monitoring.ResultRejected,
		ReasonCode:  monitoring.ReasonMalformedPacket,
		Explanation: explanation,
		RepeaterID:  uint(id),
	})
}

// loginFailureReason names why the login of a repeater was refused before
// it could authenticate. An error that is neither known stays without a
// reason code rather than guessing one.
func loginFailureReason(err error) string {
	switch {
	case errors.Is(err, errUnknownRepeater):
		return monitoring.ReasonUnknownRepeater
	case errors.Is(err, errNoPassword):
		return monitoring.ReasonInvalidAuthKey
	}
	return ""
}

// downEvent words the end of a session. A reason that has no code is left
// without one, and only a timeout or a close is an end of the connection.
func downEvent(o dmrdsession.Output) (string, string, monitoring.Severity, bool) {
	switch o.Reason { //nolint:exhaustive
	case dmrdsession.ReasonTimeout:
		return "mmdvm.connection.timeout", monitoring.ReasonPeerTimeout, monitoring.SeverityWarning, true
	case dmrdsession.ReasonClosed:
		return "mmdvm.connection.closed", monitoring.ReasonPeerClosed, monitoring.SeverityInfo, true
	}
	return "", "", "", false
}
