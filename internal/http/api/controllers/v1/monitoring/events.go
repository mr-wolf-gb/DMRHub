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

// Package monitoring serves the structured monitoring events that the
// protocol servers record. The events live in memory: the recorder keeps the
// newest ones and forgets them at restart, until persistence exists.
package monitoring

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/monitoring"
	"github.com/gin-gonic/gin"
)

const (
	errorKey = "error"

	defaultLimit = 200
	maxLimit     = 500
)

// EventList is the answer to a Live Events poll: the matching events, newest
// first, how many matched before the limit, and severity counts of the match.
type EventList struct {
	Events  []monitoring.Event `json:"events"`
	Counts  map[string]int     `json:"counts"`
	Matched int                `json:"matched"`
	Evicted uint64             `json:"evicted"`
}

// GETEvents returns the recorded events that match the filters. It is the
// poll that the Live Events page makes; filters are applied over the whole
// in-memory history and the newest limit events are returned.
func GETEvents(c *gin.Context) {
	limit := defaultLimit
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxLimit {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: fmt.Sprintf("limit must be from 1 to %d", maxLimit)})
			return
		}
		limit = n
	}

	min, err := monitoring.ParseSeverity(c.Query("severity"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "severity must be one of DEBUG, INFO, NOTICE, WARNING, ERROR or CRITICAL"})
		return
	}
	category := monitoring.Category(strings.TrimSpace(c.Query("category")))
	if category != "" && !category.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "unknown category"})
		return
	}
	protocol := monitoring.Protocol(strings.TrimSpace(c.Query("protocol")))
	if protocol != "" && !protocol.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "unknown protocol"})
		return
	}
	result := monitoring.Result(strings.TrimSpace(c.Query("result")))
	if result != "" && !result.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "unknown result"})
		return
	}
	var since time.Time
	if raw := c.Query("since"); raw != "" {
		since, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{errorKey: "since must be an RFC 3339 time"})
			return
		}
	}
	query := strings.ToLower(strings.TrimSpace(c.Query("q")))

	recorder := monitoring.DefaultRecorder()
	matching := make([]monitoring.Event, 0, monitoring.DefaultCapacity)
	counts := map[string]int{
		string(monitoring.SeverityDebug):    0,
		string(monitoring.SeverityInfo):     0,
		string(monitoring.SeverityNotice):   0,
		string(monitoring.SeverityWarning):  0,
		string(monitoring.SeverityError):    0,
		string(monitoring.SeverityCritical): 0,
	}
	for _, ev := range recorder.Recent(0) {
		if !ev.Severity.AtLeast(min) {
			continue
		}
		if category != "" && ev.Category != category {
			continue
		}
		if protocol != "" && ev.Protocol != protocol {
			continue
		}
		if result != "" && ev.Result != result {
			continue
		}
		if !since.IsZero() && !ev.Timestamp.After(since) {
			continue
		}
		if query != "" && !matches(ev, query) {
			continue
		}
		matching = append(matching, ev)
		counts[string(ev.Severity)]++
	}

	matched := len(matching)
	if matched > limit {
		matching = matching[matched-limit:]
	}
	events := make([]monitoring.Event, len(matching))
	for i := range matching {
		events[i] = matching[len(matching)-1-i]
	}
	c.JSON(http.StatusOK, EventList{
		Events:  events,
		Counts:  counts,
		Matched: matched,
		Evicted: recorder.Evicted(),
	})
}

// matches reports whether the search words of query appear in what the event
// shows: its type, reasons, addresses and IDs. It searches no metadata that
// a protocol did not fill.
func matches(ev monitoring.Event, query string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		ev.Type,
		string(ev.Category),
		string(ev.Protocol),
		string(ev.Result),
		ev.ReasonCode,
		ev.Explanation,
		ev.SourceIP,
		ev.CorrelationID,
		fmt.Sprint(ev.RepeaterID),
		fmt.Sprint(ev.RadioID),
		fmt.Sprint(ev.SourceRadioID),
		fmt.Sprint(ev.DestinationRadioID),
		fmt.Sprint(ev.TalkgroupID),
	}, " "))
	return strings.Contains(haystack, query)
}
