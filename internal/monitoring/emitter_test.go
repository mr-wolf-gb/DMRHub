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
	"testing"
	"time"
)

func connectionEvent() Event {
	return Event{
		Severity: SeverityInfo,
		Category: CategoryConnection,
		Protocol: ProtocolIPSC,
		Type:     "ipsc.connection.accepted",
		Result:   ResultAccepted,
	}
}

func TestEmitterFillsIdentityAndTimestamp(t *testing.T) {
	t.Parallel()
	var got []Event
	e := NewEmitter(SinkFunc(func(ev Event) { got = append(got, ev) }))
	if !e.Enabled() {
		t.Fatal("emitter with a sink should be enabled")
	}
	if !e.Emit(connectionEvent()) {
		t.Fatal("a valid event should be accepted")
	}
	if len(got) != 1 {
		t.Fatalf("sink got %d events, want 1", len(got))
	}
	if got[0].ID == "" {
		t.Error("emitter did not give the event an ID")
	}
	if got[0].Timestamp.IsZero() {
		t.Error("emitter did not give the event a timestamp")
	}
	if !e.Emit(connectionEvent()) {
		t.Fatal("the second valid event should be accepted")
	}
	if len(got) != 2 {
		t.Fatalf("sink got %d events, want 2", len(got))
	}
	if got[1].ID == got[0].ID {
		t.Error("two events got the same ID")
	}
}

func TestEmitterDropsInvalidEvents(t *testing.T) {
	t.Parallel()
	var got []Event
	e := NewEmitter(SinkFunc(func(ev Event) { got = append(got, ev) }))
	bad := []Event{
		{Severity: SeverityInfo, Category: CategoryConnection, Protocol: ProtocolIPSC},
		{Type: "x", Category: CategoryConnection, Protocol: ProtocolIPSC},
		{Type: "x", Severity: "LOUD", Category: CategoryConnection, Protocol: ProtocolIPSC},
		{Type: "x", Severity: SeverityInfo, Category: "calls", Protocol: ProtocolIPSC},
	}
	for i, ev := range bad {
		if e.Emit(ev) {
			t.Errorf("event %d was invalid but was accepted", i)
		}
	}
	if len(got) != 0 {
		t.Fatalf("sink got %d invalid events", len(got))
	}
}

func TestEmitterIsSafeWhenDisabled(t *testing.T) {
	t.Parallel()
	var e *Emitter
	if e.Enabled() {
		t.Error("a nil emitter should not be enabled")
	}
	if e.Emit(connectionEvent()) {
		t.Error("a nil emitter should accept nothing")
	}
	if NewEmitter(nil).Emit(connectionEvent()) {
		t.Error("an emitter without a sink should accept nothing")
	}
}

func TestRecorderKeepsTheNewestEventsInOrder(t *testing.T) {
	t.Parallel()
	r := NewRecorder(2)
	first, second, third := connectionEvent(), connectionEvent(), connectionEvent()
	first.Type, second.Type, third.Type = "first", "second", "third"
	r.Emit(first)
	r.Emit(second)
	if got := r.Recent(0); len(got) != 2 || got[0].Type != "first" || got[1].Type != "second" {
		t.Fatalf("recent = %v", got)
	}
	r.Emit(third)
	got := r.Recent(10)
	if len(got) != 2 || got[0].Type != "second" || got[1].Type != "third" {
		t.Fatalf("after the ring wrapped, recent = %v", got)
	}
	if r.Evicted() != 1 {
		t.Errorf("evicted = %d, want 1", r.Evicted())
	}
	if got := r.Recent(1); len(got) != 1 || got[0].Type != "third" {
		t.Errorf("Recent(1) = %v", got)
	}
}

func TestRecorderSubscriptionDeliversAndEnds(t *testing.T) {
	t.Parallel()
	r := NewRecorder(4)
	ch, stop := r.Subscribe()
	r.Emit(connectionEvent())
	select {
	case ev := <-ch:
		if ev.Type != "ipsc.connection.accepted" {
			t.Errorf("got %q", ev.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("the subscriber got no event")
	}
	stop()
	if _, open := <-ch; open {
		t.Error("the channel should close when the subscription ends")
	}
	// An event after the subscription ended must not panic or block.
	r.Emit(connectionEvent())
}

func TestRecorderDoesNotBlockOnASlowSubscriber(t *testing.T) {
	t.Parallel()
	r := NewRecorder(4)
	_, stop := r.Subscribe()
	defer stop()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 500; i++ {
			r.Emit(connectionEvent())
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a subscriber that does not read held up the recorder")
	}
}

func TestDefaultPipelineIsWired(t *testing.T) {
	t.Parallel()
	if DefaultEmitter() == nil || DefaultRecorder() == nil {
		t.Fatal("the default emitter and recorder should exist")
	}
	before := len(DefaultRecorder().Recent(0))
	// An all-zero event is invalid and must not reach the history.
	if DefaultEmitter().Emit(Event{}) {
		t.Error("the default emitter accepted an empty event")
	}
	if after := len(DefaultRecorder().Recent(0)); after != before {
		t.Errorf("the history changed from %d to %d for an invalid event", before, after)
	}
}
