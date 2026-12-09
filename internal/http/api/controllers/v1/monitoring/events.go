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
	"encoding/csv"
	"encoding/json"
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

// eventFilters is the parsed set of filters that a monitor list or export
// applies. Its limit and offset are used by the list only.
type eventFilters struct {
	severity    monitoring.Severity
	category    monitoring.Category
	protocol    monitoring.Protocol
	result      monitoring.Result
	since       time.Time
	query       string
	repeaterID  uint
	radioID     uint
	talkgroupID uint
	limit       int
	offset      int
}

// parseEventFilters reads and validates the filters of a request. The second
// value is the error message to answer with, or empty when they are valid.
func parseEventFilters(c *gin.Context) (eventFilters, string) {
	f := eventFilters{limit: defaultLimit}
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxLimit {
			return f, fmt.Sprintf("limit must be from 1 to %d", maxLimit)
		}
		f.limit = n
	}

	min, err := monitoring.ParseSeverity(c.Query("severity"))
	if err != nil {
		return f, "severity must be one of DEBUG, INFO, NOTICE, WARNING, ERROR or CRITICAL"
	}
	f.severity = min

	f.category = monitoring.Category(strings.TrimSpace(c.Query("category")))
	if f.category != "" && !f.category.Valid() {
		return f, "unknown category"
	}
	f.protocol = monitoring.Protocol(strings.TrimSpace(c.Query("protocol")))
	if f.protocol != "" && !f.protocol.Valid() {
		return f, "unknown protocol"
	}
	f.result = monitoring.Result(strings.TrimSpace(c.Query("result")))
	if f.result != "" && !f.result.Valid() {
		return f, "unknown result"
	}
	if raw := c.Query("since"); raw != "" {
		f.since, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return f, "since must be an RFC 3339 time"
		}
	}
	f.query = strings.ToLower(strings.TrimSpace(c.Query("q")))

	for _, id := range []struct {
		name   string
		target *uint
	}{
		{"repeater_id", &f.repeaterID},
		{"radio_id", &f.radioID},
		{"talkgroup_id", &f.talkgroupID},
	} {
		raw := c.Query(id.name)
		if raw == "" {
			continue
		}
		n, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || n == 0 {
			return f, id.name + " must be a positive integer"
		}
		*id.target = uint(n)
	}

	if raw := c.Query("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return f, "offset must be zero or more"
		}
		f.offset = n
	}
	return f, ""
}

// GETEvents returns the recorded events that match the filters. It is the
// poll that the Live Events page makes; filters are applied over the whole
// in-memory history and the newest limit events are returned.
func GETEvents(c *gin.Context) {
	filters, msg := parseEventFilters(c)
	if msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: msg})
		return
	}

	matching, counts := matchingEvents(filters)
	matched := len(matching)
	if filters.offset >= matched {
		matching = nil
	} else {
		matching = matching[filters.offset:]
	}
	if len(matching) > filters.limit {
		matching = matching[:filters.limit]
	}
	c.JSON(http.StatusOK, EventList{
		Events:  matching,
		Counts:  counts,
		Matched: matched,
		Evicted: monitoring.DefaultRecorder().Evicted(),
	})
}

// GETEventsExport writes every event that matches the filters as CSV or
// JSON. It is the download beside the Live Events filters: the format is csv
// by default, and the answer is an attachment.
func GETEventsExport(c *gin.Context) {
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "csv")))
	if format != "csv" && format != "json" {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "format must be csv or json"})
		return
	}
	filters, msg := parseEventFilters(c)
	if msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: msg})
		return
	}

	events, _ := matchingEvents(filters)
	filename := "dmrhub-monitoring-" + time.Now().UTC().Format("20060102-150405")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s.%s", filename, format))

	switch format {
	case "json":
		c.JSON(http.StatusOK, events)
	case "csv":
		c.Header("Content-Type", "text/csv; charset=utf-8")
		w := csv.NewWriter(c.Writer)
		_ = w.Write([]string{
			"Time", "Severity", "Category", "Protocol", "Type", "Result", "Reason",
			"Repeater ID", "Radio ID", "Source Radio ID", "Destination Radio ID",
			"Talkgroup ID", "Timeslot", "Call Type", "Source IP", "Source Port",
			"Destination IP", "Destination Port", "Correlation ID", "Explanation", "Metadata",
		})
		for _, ev := range events {
			metadata := ""
			if len(ev.Metadata) > 0 {
				if raw, err := json.Marshal(ev.Metadata); err == nil {
					metadata = string(raw)
				}
			}
			_ = w.Write([]string{
				ev.Timestamp.UTC().Format(time.RFC3339Nano),
				string(ev.Severity),
				string(ev.Category),
				string(ev.Protocol),
				ev.Type,
				string(ev.Result),
				ev.ReasonCode,
				optionalUint(ev.RepeaterID),
				optionalUint(ev.RadioID),
				optionalUint(ev.SourceRadioID),
				optionalUint(ev.DestinationRadioID),
				optionalUint(ev.TalkgroupID),
				optionalUint(uint(ev.Timeslot)),
				ev.CallType,
				ev.SourceIP,
				optionalUint(uint(ev.SourcePort)),
				ev.DestinationIP,
				optionalUint(uint(ev.DestinationPort)),
				ev.CorrelationID,
				ev.Explanation,
				metadata,
			})
		}
		w.Flush()
	}
}

// matchingEvents returns the events that match f, newest first, and the
// severity counts of all matches.
func matchingEvents(f eventFilters) ([]monitoring.Event, map[string]int) {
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
		if !ev.Severity.AtLeast(f.severity) {
			continue
		}
		if f.category != "" && ev.Category != f.category {
			continue
		}
		if f.protocol != "" && ev.Protocol != f.protocol {
			continue
		}
		if f.result != "" && ev.Result != f.result {
			continue
		}
		if f.repeaterID != 0 && ev.RepeaterID != f.repeaterID {
			continue
		}
		if f.radioID != 0 && ev.RadioID != f.radioID && ev.SourceRadioID != f.radioID && ev.DestinationRadioID != f.radioID {
			continue
		}
		if f.talkgroupID != 0 && ev.TalkgroupID != f.talkgroupID {
			continue
		}
		if !f.since.IsZero() && !ev.Timestamp.After(f.since) {
			continue
		}
		if f.query != "" && !matches(ev, f.query) {
			continue
		}
		matching = append(matching, ev)
		counts[string(ev.Severity)]++
	}
	// The recorder returns oldest first; the page and the export show the
	// newest first.
	for i, j := 0, len(matching)-1; i < j; i, j = i+1, j-1 {
		matching[i], matching[j] = matching[j], matching[i]
	}
	return matching, counts
}

// optionalUint writes a zero value as an empty CSV cell, since zero means
// that the event does not carry the field.
func optionalUint(v uint) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(v), 10)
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
