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

package monitoring

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func validEvent() Event {
	return Event{
		ID:        "event-1",
		Timestamp: time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC),
		Severity:  SeverityInfo,
		Category:  CategoryConnection,
		Protocol:  ProtocolIPSC,
		Type:      "ipsc.connection.accepted",
		Result:    ResultAccepted,
	}
}

func TestSeverityOrderAndFilter(t *testing.T) {
	t.Parallel()
	order := []Severity{SeverityDebug, SeverityInfo, SeverityNotice, SeverityWarning, SeverityError, SeverityCritical}
	for i, s := range order {
		rank, ok := s.Rank()
		if !ok || rank != i {
			t.Errorf("%s rank = %d, %v; want %d", s, rank, ok, i)
		}
	}
	if !SeverityWarning.AtLeast(SeverityInfo) {
		t.Error("WARNING should pass an INFO minimum")
	}
	if SeverityInfo.AtLeast(SeverityWarning) {
		t.Error("INFO should not pass a WARNING minimum")
	}
	if SeverityInfo.AtLeast("nonsense") || Severity("nonsense").AtLeast(SeverityDebug) {
		t.Error("an unknown severity must never pass a filter")
	}
}

func TestParseSeverity(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"debug", "INFO", " warning "} {
		if _, err := ParseSeverity(s); err != nil {
			t.Errorf("ParseSeverity(%q): %v", s, err)
		}
	}
	if _, err := ParseSeverity("loud"); err == nil {
		t.Error("an unknown severity must not parse")
	}
	if s, _ := ParseSeverity(""); s != SeverityInfo {
		t.Errorf("empty severity = %q, want INFO", s)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	if err := validEvent().Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}

	cases := map[string]func(Event) Event{
		"empty type":      func(e Event) Event { e.Type = ""; return e },
		"zero timestamp":  func(e Event) Event { e.Timestamp = time.Time{}; return e },
		"bad severity":    func(e Event) Event { e.Severity = "LOUD"; return e },
		"bad category":    func(e Event) Event { e.Category = "mystery"; return e },
		"bad protocol":    func(e Event) Event { e.Protocol = "carrier-pigeon"; return e },
		"bad result":      func(e Event) Event { e.Result = "maybe"; return e },
		"bad timeslot":    func(e Event) Event { e.Timeslot = 3; return e },
		"radio out of 24": func(e Event) Event { e.RadioID = 1 << 24; return e },
		"talkgroup out":   func(e Event) Event { e.TalkgroupID = 1 << 24; return e },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := mutate(validEvent()).Validate(); !errors.Is(err, ErrInvalidEvent) {
				t.Errorf("Validate() = %v, want ErrInvalidEvent", err)
			}
		})
	}
}

func TestHotspotRepeaterIDIsNotCapped(t *testing.T) {
	t.Parallel()
	e := validEvent()
	e.RepeaterID = 300206801 // a 9-digit hotspot proxy ID
	if err := e.Validate(); err != nil {
		t.Fatalf("a 9-digit hotspot ID must be valid as a device ID: %v", err)
	}
}

func TestUnknownFieldsAreOmitted(t *testing.T) {
	t.Parallel()
	b, err := json.Marshal(validEvent())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"correlation_id", "source_ip", "source_port", "radio_id", "talkgroup_id", "reason_code", "explanation", "metadata"} {
		if strings.Contains(string(b), `"`+field+`"`) {
			t.Errorf("unknown field %q should be omitted, got %s", field, b)
		}
	}
}

func TestIsZero(t *testing.T) {
	t.Parallel()
	if !(Event{}).IsZero() {
		t.Error("zero event not detected")
	}
	if validEvent().IsZero() {
		t.Error("a real event is not zero")
	}
}
