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

package monitoring_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/config"
	"github.com/USA-RedDragon/DMRHub/internal/http/api/apimodels"
	"github.com/USA-RedDragon/DMRHub/internal/monitoring"
	"github.com/USA-RedDragon/DMRHub/internal/testutils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type eventList struct {
	Events  []monitoring.Event `json:"events"`
	Counts  map[string]int     `json:"counts"`
	Matched int                `json:"matched"`
	Evicted uint64             `json:"evicted"`
}

func adminRouter(t *testing.T) (*gin.Engine, *testutils.CookieJar) {
	t.Helper()
	router, tdb, err := testutils.CreateTestDBRouterWithConfig(func(c *config.Config) {
		c.Secret = "a-secret-that-is-long-enough-for-the-check"
		c.PasswordSalt = "a-salt-that-is-long-enough-for-the-check"
	})
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)
	_, w, jar := testutils.LoginAdmin(t, router)
	require.Equal(t, http.StatusOK, w.Code)
	return router, &jar
}

// seed records events whose type carries token, so that a test sees only its
// own events in the shared process-wide recorder.
func seed(t *testing.T, token string) {
	t.Helper()
	em := monitoring.NewEmitter(monitoring.DefaultRecorder())
	base := monitoring.Event{
		Severity: monitoring.SeverityInfo,
		Category: monitoring.CategoryConnection,
		Protocol: monitoring.ProtocolIPSC,
		Type:     token + ".accepted",
		Result:   monitoring.ResultAccepted,
	}
	require.True(t, em.Emit(base))
	failed := base
	failed.Severity = monitoring.SeverityWarning
	failed.Category = monitoring.CategoryAuthentication
	failed.Type = token + ".auth.failed"
	failed.Result = monitoring.ResultRejected
	failed.ReasonCode = monitoring.ReasonAuthResponseMismatch
	failed.RepeaterID = 13000201
	require.True(t, em.Emit(failed))
	debug := base
	debug.Severity = monitoring.SeverityDebug
	debug.Type = token + ".debug"
	require.True(t, em.Emit(debug))
	mmdvm := base
	mmdvm.Protocol = monitoring.ProtocolMMDVM
	mmdvm.Type = token + ".mmdvm"
	require.True(t, em.Emit(mmdvm))
}

func get(t *testing.T, router *gin.Engine, jar *testutils.CookieJar, query string) *eventList {
	t.Helper()
	w := testutils.Do(t, router, *jar, http.MethodGet, "/api/v1/monitoring/events?"+query, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var list eventList
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	return &list
}

func TestMonitoringEventsNeedAnAdmin(t *testing.T) {
	t.Parallel()
	router, tdb, err := testutils.CreateTestDBRouterWithConfig(func(c *config.Config) {
		c.Secret = "a-secret-that-is-long-enough-for-the-check"
		c.PasswordSalt = "a-salt-that-is-long-enough-for-the-check"
		// The test registers a user without the Radio ID database.
		c.DMR.RadioIDChecks.UserID = false
		c.DMR.RadioIDChecks.Callsign = false
	})
	require.NoError(t, err)
	t.Cleanup(tdb.CloseDB)

	for _, path := range []string{"/api/v1/monitoring/events", "/api/v1/monitoring/events/export"} {
		w := testutils.Do(t, router, testutils.CookieJar{}, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusUnauthorized, w.Code, path)
	}

	_, _, jar := testutils.CreateAndLoginUser(t, router, apimodels.UserRegistration{
		DMRId: 3007771, Callsign: "N7USER", Username: "listener", Password: testutils.TestPassword,
	})
	for _, path := range []string{"/api/v1/monitoring/events", "/api/v1/monitoring/events/export"} {
		w := testutils.Do(t, router, jar, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusForbidden, w.Code, path)
	}
}

func TestMonitoringEventsReturnNewestFirstWithCounts(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	token := "events-order"
	seed(t, token)

	list := get(t, router, jar, "severity=DEBUG&q="+url.QueryEscape(token))
	require.Equal(t, 4, list.Matched)
	require.Len(t, list.Events, 4)
	assert.Equal(t, token+".mmdvm", list.Events[0].Type, "the newest event comes first")
	assert.Equal(t, token+".accepted", list.Events[3].Type)
	assert.Equal(t, 1, list.Counts["WARNING"])
	assert.Equal(t, 1, list.Counts["DEBUG"])
	assert.Equal(t, 2, list.Counts["INFO"])
	assert.Zero(t, list.Counts["CRITICAL"])
	for _, ev := range list.Events {
		assert.NotEmpty(t, ev.ID)
		assert.False(t, ev.Timestamp.IsZero())
	}
}

func TestMonitoringEventsFilterBySeverityAndCategory(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	token := "events-filter"
	seed(t, token)

	warn := get(t, router, jar, "severity=WARNING&q="+url.QueryEscape(token))
	require.Len(t, warn.Events, 1)
	assert.Equal(t, token+".auth.failed", warn.Events[0].Type)

	auth := get(t, router, jar, "category=authentication&q="+url.QueryEscape(token))
	require.Len(t, auth.Events, 1)
	assert.Equal(t, monitoring.ReasonAuthResponseMismatch, auth.Events[0].ReasonCode)

	rejected := get(t, router, jar, "result=rejected&q="+url.QueryEscape(token))
	require.Len(t, rejected.Events, 1)

	// INFO is the minimum, so the DEBUG event stays out of the default list.
	all := get(t, router, jar, "q="+url.QueryEscape(token))
	assert.Equal(t, 3, all.Matched)
}

func TestMonitoringEventsFilterByProtocolLimitAndSince(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	token := "events-page"
	seed(t, token)

	mmdvm := get(t, router, jar, "protocol=mmdvm&q="+url.QueryEscape(token))
	require.Len(t, mmdvm.Events, 1)
	assert.Equal(t, monitoring.ProtocolMMDVM, mmdvm.Events[0].Protocol)

	page := get(t, router, jar, "limit=2&q="+url.QueryEscape(token))
	assert.Equal(t, 3, page.Matched)
	require.Len(t, page.Events, 2)
	assert.Equal(t, token+".mmdvm", page.Events[0].Type)

	since := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	empty := get(t, router, jar, "q="+url.QueryEscape(token)+"&since="+url.QueryEscape(since))
	assert.Zero(t, empty.Matched)
	assert.Empty(t, empty.Events)
}

func TestMonitoringEventsRejectBadFilters(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	for _, path := range []string{"/api/v1/monitoring/events?", "/api/v1/monitoring/events/export?"} {
		for _, query := range []string{
			"severity=LOUD",
			"category=calls",
			"protocol=carrier-pigeon",
			"result=maybe",
			"limit=0",
			"limit=501",
			"limit=ten",
			"since=yesterday",
		} {
			w := testutils.Do(t, router, *jar, http.MethodGet, path+query, nil)
			if !assert.Equal(t, http.StatusBadRequest, w.Code, path+query) {
				continue
			}
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.True(t, strings.TrimSpace(body["error"].(string)) != "", path+query)
		}
	}
}

func TestMonitoringEventsExportCSV(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	token := "events-export-csv"
	seed(t, token)

	// A value with a comma, quotes and a newline must stay one CSV cell.
	em := monitoring.NewEmitter(monitoring.DefaultRecorder())
	require.True(t, em.Emit(monitoring.Event{
		Severity:    monitoring.SeverityWarning,
		Category:    monitoring.CategoryConnection,
		Protocol:    monitoring.ProtocolIPSC,
		Type:        token + ".escaped",
		Result:      monitoring.ResultRejected,
		RepeaterID:  13000201,
		ReasonCode:  monitoring.ReasonUnknownPeer,
		Explanation: "a, b \"c\"\nd",
	}))

	w := testutils.Do(t, router, *jar, http.MethodGet,
		"/api/v1/monitoring/events/export?format=csv&severity=DEBUG&q="+url.QueryEscape(token), nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Header().Get("Content-Type"), "text/csv")
	assert.Contains(t, w.Header().Get("Content-Disposition"), "attachment")
	assert.Contains(t, w.Header().Get("Content-Disposition"), ".csv")

	body := w.Body.String()
	assert.Contains(t, body, "Time,Severity,Category,Protocol,Type,Result,Reason")
	assert.Contains(t, body, token+".escaped")
	assert.Contains(t, body, `a, b ""c""`) // one quoted cell, not three columns
	assert.NotContains(t, body, "password")
	assert.NotContains(t, body, "auth_key")

	// The same filters as the list apply to the export.
	mmdvm := testutils.Do(t, router, *jar, http.MethodGet,
		"/api/v1/monitoring/events/export?format=csv&severity=DEBUG&protocol=mmdvm&q="+url.QueryEscape(token), nil)
	require.Equal(t, http.StatusOK, mmdvm.Code, mmdvm.Body.String())
	lines := strings.Split(strings.TrimSpace(mmdvm.Body.String()), "\n")
	require.Len(t, lines, 2, "one header and the matching event")
	assert.Contains(t, lines[1], token+".mmdvm")
}

func TestMonitoringEventsExportJSON(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	token := "events-export-json"
	seed(t, token)

	w := testutils.Do(t, router, *jar, http.MethodGet,
		"/api/v1/monitoring/events/export?format=json&severity=DEBUG&q="+url.QueryEscape(token), nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Header().Get("Content-Type"), "application/json")
	assert.Contains(t, w.Header().Get("Content-Disposition"), ".json")

	var events []monitoring.Event
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &events))
	require.Len(t, events, 4)
	assert.Equal(t, token+".mmdvm", events[0].Type, "the newest event comes first")
	assert.Equal(t, token+".accepted", events[3].Type)
	for _, ev := range events {
		assert.NotEmpty(t, ev.ID)
		assert.False(t, ev.Timestamp.IsZero())
	}
}

func TestMonitoringEventsExportNeedsAKnownFormat(t *testing.T) {
	t.Parallel()
	router, jar := adminRouter(t)
	for _, format := range []string{"xml", "txt"} {
		w := testutils.Do(t, router, *jar, http.MethodGet,
			"/api/v1/monitoring/events/export?format="+format, nil)
		assert.Equal(t, http.StatusBadRequest, w.Code, format)
	}
}
