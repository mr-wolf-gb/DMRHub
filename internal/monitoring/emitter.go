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
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Sink receives validated events. Emit runs on the protocol path that
// produced the event, so a sink must not block for long and must not panic.
type Sink interface {
	Emit(Event)
}

// SinkFunc adapts a function to a Sink.
type SinkFunc func(Event)

// Emit calls f.
func (f SinkFunc) Emit(e Event) {
	f(e)
}

// Emitter gives events their identity and time, drops the ones that are not
// valid, and hands the rest to its sink. A nil Emitter is valid and emits
// nothing, so a caller needs no nil check.
type Emitter struct {
	sink Sink
	now  func() time.Time
	seq  atomic.Uint64
}

// NewEmitter returns an emitter that writes to sink. A nil sink makes an
// emitter that keeps nothing.
func NewEmitter(sink Sink) *Emitter {
	return &Emitter{sink: sink, now: time.Now}
}

// Enabled reports whether the emitter has somewhere to write.
func (e *Emitter) Enabled() bool {
	return e != nil && e.sink != nil
}

// Emit fills in a missing ID and timestamp, validates the event and sends it
// to the sink. It reports whether the event was accepted. An invalid event is
// dropped, never sent with made-up facts.
func (e *Emitter) Emit(ev Event) bool {
	if e == nil || e.sink == nil {
		return false
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = e.now()
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("evt-%x-%d", ev.Timestamp.UnixNano(), e.seq.Add(1))
	}
	if err := ev.Validate(); err != nil {
		return false
	}
	e.sink.Emit(ev)
	return true
}

// Recorder keeps the newest events in memory for the API and the Live Events
// page, and fans them out to subscribers without blocking the emitter.
type Recorder struct {
	mu       sync.Mutex
	events   []Event
	capacity int
	evicted  atomic.Uint64
	subs     []*subscription
}

// subscription is one reader of a recorder. Its own lock keeps a send from
// racing the close that ends it.
type subscription struct {
	mu     sync.Mutex
	ch     chan Event
	closed bool
}

func (s *subscription) send(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.ch <- e:
	default:
	}
}

// NewRecorder returns a recorder that keeps capacity events. A capacity of
// zero or less becomes DefaultCapacity.
func NewRecorder(capacity int) *Recorder {
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	return &Recorder{
		events:   make([]Event, 0, capacity),
		capacity: capacity,
	}
}

// DefaultCapacity is how many events a recorder keeps unless told otherwise.
const DefaultCapacity = 1024

// Emit keeps e and sends it to every subscriber. A subscriber that is full
// misses the event rather than holding up the protocol server.
func (r *Recorder) Emit(e Event) {
	r.mu.Lock()
	if len(r.events) == r.capacity {
		copy(r.events, r.events[1:])
		r.events[len(r.events)-1] = e
		r.evicted.Add(1)
	} else {
		r.events = append(r.events, e)
	}
	subs := make([]*subscription, len(r.subs))
	copy(subs, r.subs)
	r.mu.Unlock()
	for _, sub := range subs {
		sub.send(e)
	}
}

// Recent returns up to n of the newest events, oldest first.
func (r *Recorder) Recent(n int) []Event {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 || n > len(r.events) {
		n = len(r.events)
	}
	out := make([]Event, n)
	copy(out, r.events[len(r.events)-n:])
	return out
}

// Evicted reports how many events fell out of the ring because it was full.
func (r *Recorder) Evicted() uint64 {
	if r == nil {
		return 0
	}
	return r.evicted.Load()
}

// Subscribe returns a channel of the events that follow, and a function that
// ends the subscription. The channel is buffered and never blocks the
// emitter; a slow reader loses events instead of stalling the server.
func (r *Recorder) Subscribe() (<-chan Event, func()) {
	sub := &subscription{ch: make(chan Event, 64)}
	if r == nil {
		close(sub.ch)
		return sub.ch, func() {}
	}
	r.mu.Lock()
	r.subs = append(r.subs, sub)
	r.mu.Unlock()
	var once sync.Once
	return sub.ch, func() {
		once.Do(func() {
			r.mu.Lock()
			for i, s := range r.subs {
				if s == sub {
					r.subs = append(r.subs[:i], r.subs[i+1:]...)
					break
				}
			}
			r.mu.Unlock()
			sub.mu.Lock()
			sub.closed = true
			close(sub.ch)
			sub.mu.Unlock()
		})
	}
}

var (
	defaultRecorder = NewRecorder(DefaultCapacity)
	defaultEmitter  = NewEmitter(defaultRecorder)
)

// DefaultEmitter is the process-wide emitter. Every protocol server records
// its events there, and the API and the Live Events page read them from
// DefaultRecorder.
func DefaultEmitter() *Emitter {
	return defaultEmitter
}

// DefaultRecorder holds the process-wide event history.
func DefaultRecorder() *Recorder {
	return defaultRecorder
}
