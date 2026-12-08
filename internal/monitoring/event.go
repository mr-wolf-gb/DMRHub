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

// Package monitoring defines the structured events that DMRHub records about
// connections, authentication, identities, calls, packets, routing and its own
// services. The protocol servers emit these events at the points where they
// accept, reject or route traffic; the Live Events page streams them.
//
// Events are deliberately separate from the text logs and from the connection
// log of a repeater: a single event model keeps severities, reason codes and
// filters consistent across IPSC, MMDVM and OpenBridge.
package monitoring

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Severity is how important an event is. The order is significant: a minimum
// severity filters out everything below it.
type Severity string

const (
	SeverityDebug    Severity = "DEBUG"
	SeverityInfo     Severity = "INFO"
	SeverityNotice   Severity = "NOTICE"
	SeverityWarning  Severity = "WARNING"
	SeverityError    Severity = "ERROR"
	SeverityCritical Severity = "CRITICAL"
)

// Rank returns the order of s, from 0 for DEBUG to 5 for CRITICAL, and false
// for an unknown severity.
func (s Severity) Rank() (int, bool) {
	switch s {
	case SeverityDebug:
		return 0, true
	case SeverityInfo:
		return 1, true
	case SeverityNotice:
		return 2, true
	case SeverityWarning:
		return 3, true
	case SeverityError:
		return 4, true
	case SeverityCritical:
		return 5, true
	}
	return 0, false
}

// AtLeast reports whether s is at least min. An unknown severity is never at
// least min.
func (s Severity) AtLeast(min Severity) bool {
	sr, ok := s.Rank()
	if !ok {
		return false
	}
	mr, ok := min.Rank()
	if !ok {
		return false
	}
	return sr >= mr
}

// ParseSeverity reads a severity in any case. An empty string is INFO.
func ParseSeverity(s string) (Severity, error) {
	if s == "" {
		return SeverityInfo, nil
	}
	v := Severity(strings.ToUpper(strings.TrimSpace(s)))
	if _, ok := v.Rank(); !ok {
		return "", fmt.Errorf("unknown severity %q", s)
	}
	return v, nil
}

// Category groups events for the category filter.
type Category string

const (
	CategoryConnection     Category = "connection"
	CategoryAuthentication Category = "authentication"
	CategoryIdentity       Category = "identity"
	CategoryCall           Category = "call"
	CategoryPacket         Category = "packet"
	CategoryRouting        Category = "routing"
	CategorySystem         Category = "system"
)

// Valid reports whether c is a known category.
func (c Category) Valid() bool {
	switch c {
	case CategoryConnection, CategoryAuthentication, CategoryIdentity,
		CategoryCall, CategoryPacket, CategoryRouting, CategorySystem:
		return true
	}
	return false
}

// Protocol is the protocol that produced an event.
type Protocol string

const (
	ProtocolIPSC       Protocol = "ipsc"
	ProtocolMMDVM      Protocol = "mmdvm"
	ProtocolOpenBridge Protocol = "openbridge"
	ProtocolInternal   Protocol = "internal"
)

// Valid reports whether p is a known protocol.
func (p Protocol) Valid() bool {
	switch p {
	case ProtocolIPSC, ProtocolMMDVM, ProtocolOpenBridge, ProtocolInternal:
		return true
	}
	return false
}

// Result is what happened to the subject of an event.
type Result string

const (
	ResultInfo     Result = "info"
	ResultAccepted Result = "accepted"
	ResultRejected Result = "rejected"
	ResultUnknown  Result = "unknown"
)

// Valid reports whether r is a known result.
func (r Result) Valid() bool {
	switch r {
	case ResultInfo, ResultAccepted, ResultRejected, ResultUnknown:
		return true
	}
	return false
}

// Reason codes. They are stable identifiers, not display text: the frontend
// translates them, and an explanation only restates facts that the emitting
// code knows.
const (
	ReasonAuthResponseMismatch = "auth_response_mismatch"
	ReasonInvalidAuthKey       = "invalid_auth_key"
	ReasonAuthTimeout          = "auth_timeout"
	ReasonPeerClosed           = "peer_closed"
	ReasonPeerTimeout          = "peer_timeout"
	ReasonUnknownPeer          = "unknown_peer"
	ReasonUnknownRepeater      = "unknown_repeater"
	ReasonUnknownHotspot       = "unknown_hotspot"
	ReasonUnknownRadio         = "unknown_radio"
	ReasonInvalidRadioID       = "invalid_radio_id"
	ReasonUnknownTalkgroup     = "unknown_talkgroup"
	ReasonMalformedPacket      = "malformed_packet"
	ReasonUnsupportedPacket    = "unsupported_packet"
	ReasonInvalidSequence      = "invalid_sequence"
	ReasonRoutingRestriction   = "routing_restriction"
	ReasonTimeslotRestriction  = "timeslot_restriction"
	ReasonAccessDenied         = "access_denied"
	ReasonNoRoute              = "no_route"
	ReasonInternalError        = "internal_error"
)

// Event is one structured monitoring event. A field that does not apply to an
// event is left at its zero value and omitted from JSON; it must never be
// filled with a guess.
type Event struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Severity  Severity  `json:"severity"`
	Category  Category  `json:"category"`
	Protocol  Protocol  `json:"protocol"`
	Type      string    `json:"type"`

	// CorrelationID links the events of one call or session when the
	// protocol metadata can establish it.
	CorrelationID string `json:"correlation_id,omitempty"`

	SourceIP        string `json:"source_ip,omitempty"`
	SourcePort      uint16 `json:"source_port,omitempty"`
	DestinationIP   string `json:"destination_ip,omitempty"`
	DestinationPort uint16 `json:"destination_port,omitempty"`

	RepeaterID         uint  `json:"repeater_id,omitempty"`
	RadioID            uint  `json:"radio_id,omitempty"`
	SourceRadioID      uint  `json:"source_radio_id,omitempty"`
	DestinationRadioID uint  `json:"destination_radio_id,omitempty"`
	TalkgroupID        uint  `json:"talkgroup_id,omitempty"`
	Timeslot           uint8 `json:"timeslot,omitempty"`

	CallType string `json:"call_type,omitempty"`
	Result   Result `json:"result,omitempty"`

	ReasonCode  string `json:"reason_code,omitempty"`
	Explanation string `json:"explanation,omitempty"`

	Metadata map[string]any `json:"metadata,omitempty"`
}

// ErrInvalidEvent is returned by Validate for an event that cannot be
// displayed or stored correctly.
var ErrInvalidEvent = errors.New("invalid monitoring event")

// Validate checks that the event has the required structure. It does not
// check whether the facts are true: only the emitting code can know that.
func (e Event) Validate() error {
	if strings.TrimSpace(e.Type) == "" {
		return fmt.Errorf("%w: type is empty", ErrInvalidEvent)
	}
	if e.Timestamp.IsZero() {
		return fmt.Errorf("%w: timestamp is zero", ErrInvalidEvent)
	}
	if _, ok := e.Severity.Rank(); !ok {
		return fmt.Errorf("%w: unknown severity %q", ErrInvalidEvent, e.Severity)
	}
	if !e.Category.Valid() {
		return fmt.Errorf("%w: unknown category %q", ErrInvalidEvent, e.Category)
	}
	if !e.Protocol.Valid() {
		return fmt.Errorf("%w: unknown protocol %q", ErrInvalidEvent, e.Protocol)
	}
	if e.Result != "" && !e.Result.Valid() {
		return fmt.Errorf("%w: unknown result %q", ErrInvalidEvent, e.Result)
	}
	// repeater_id is a connection identity: a 9-digit hotspot proxy ID is
	// valid there, so it is not held to the 24-bit on-air range.
	for _, v := range []struct {
		name string
		id   uint
	}{
		{"radio_id", e.RadioID},
		{"source_radio_id", e.SourceRadioID},
		{"destination_radio_id", e.DestinationRadioID},
		{"talkgroup_id", e.TalkgroupID},
	} {
		if v.id != 0 && v.id > 1<<24-1 {
			return fmt.Errorf("%w: %s %d is outside the 24-bit field", ErrInvalidEvent, v.name, v.id)
		}
	}
	if e.Timeslot > 2 {
		return fmt.Errorf("%w: timeslot %d is not 1 or 2", ErrInvalidEvent, e.Timeslot)
	}
	return nil
}

// IsZero reports whether e has no set fields, which lets a writer skip empty
// values that a protocol path did not produce.
func (e Event) IsZero() bool {
	return e.Type == "" && e.Timestamp.IsZero()
}
