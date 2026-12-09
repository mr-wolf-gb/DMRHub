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
import API from '@/services/API';

export const SEVERITIES = ['DEBUG', 'INFO', 'NOTICE', 'WARNING', 'ERROR', 'CRITICAL'] as const;
export type Severity = (typeof SEVERITIES)[number];

export const CATEGORIES = ['connection', 'authentication', 'identity', 'call', 'packet', 'routing', 'system'] as const;
export const PROTOCOLS = ['ipsc', 'mmdvm', 'openbridge', 'internal'] as const;
export const RESULTS = ['info', 'accepted', 'rejected', 'unknown'] as const;

/** MonitorEvent is one structured event of the monitoring pipeline. */
export type MonitorEvent = {
  id: string;
  timestamp: string;
  severity: Severity;
  category: string;
  protocol: string;
  type: string;
  correlation_id?: string;
  source_ip?: string;
  source_port?: number;
  destination_ip?: string;
  destination_port?: number;
  repeater_id?: number;
  radio_id?: number;
  source_radio_id?: number;
  destination_radio_id?: number;
  talkgroup_id?: number;
  timeslot?: number;
  call_type?: string;
  result?: string;
  reason_code?: string;
  explanation?: string;
  metadata?: Record<string, unknown>;
};

export type EventFilters = {
  /** The least severe event to show. Empty means the server default, INFO. */
  severity: string;
  category: string;
  protocol: string;
  result: string;
  /** Repeater ID, as digits; empty means every device. */
  repeater_id: string;
  /** Radio ID, matching the radio or either end of a call; empty means all. */
  radio_id: string;
  talkgroup_id: string;
  q: string;
};

export type EventList = {
  events: MonitorEvent[];
  counts: Record<string, number>;
  matched: number;
  evicted: number;
};

export const emptyFilters = (): EventFilters => ({
  severity: '',
  category: '',
  protocol: '',
  result: '',
  repeater_id: '',
  radio_id: '',
  talkgroup_id: '',
  q: '',
});

export type ExportFormat = 'csv' | 'json';

function filterParams(filters: EventFilters, since: string): Record<string, string | number> {
  const params: Record<string, string | number> = {};
  for (const [key, value] of Object.entries(filters)) {
    if (value !== '') {
      params[key] = value;
    }
  }
  if (since !== '') {
    params.since = since;
  }
  return params;
}

export async function getMonitoringEvents(
  filters: EventFilters,
  limit = 200,
  since = '',
  offset = 0,
): Promise<EventList> {
  const params: Record<string, string | number> = { limit, ...filterParams(filters, since) };
  if (offset > 0) {
    params.offset = offset;
  }
  const res = await API.get('/monitoring/events', { params });
  return {
    events: Array.isArray(res.data?.events) ? res.data.events : [],
    counts: res.data?.counts ?? {},
    matched: typeof res.data?.matched === 'number' ? res.data.matched : 0,
    evicted: typeof res.data?.evicted === 'number' ? res.data.evicted : 0,
  };
}

/** exportMonitoringEvents downloads every event that matches the filters. */
export async function exportMonitoringEvents(
  filters: EventFilters,
  format: ExportFormat,
  since = '',
): Promise<Blob> {
  const res = await API.get('/monitoring/events/export', {
    params: { format, ...filterParams(filters, since) },
    responseType: 'blob',
  });
  return res.data as Blob;
}

/** mergeEvents keeps one copy of each event, newest first, capped at max. */
export function mergeEvents(current: MonitorEvent[], incoming: MonitorEvent[], max = 500): MonitorEvent[] {
  const byID = new Map<string, MonitorEvent>();
  for (const ev of [...current, ...incoming]) {
    if (ev && typeof ev.id === 'string') {
      byID.set(ev.id, ev);
    }
  }
  return [...byID.values()]
    .sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp))
    .slice(0, max);
}

/** deviceOf names the repeater, radio or talkgroup an event is about. */
export function deviceOf(ev: MonitorEvent): string {
  if (ev.repeater_id) {
    return `R${ev.repeater_id}`;
  }
  if (ev.radio_id) {
    return `ID ${ev.radio_id}`;
  }
  if (ev.source_radio_id || ev.destination_radio_id) {
    return `${ev.source_radio_id ?? '?'} → ${ev.destination_radio_id ?? '?'}`;
  }
  if (ev.talkgroup_id) {
    return `TG ${ev.talkgroup_id}`;
  }
  return '';
}

/** summaryOf is the one-line detail of an event: its reason or explanation. */
export function summaryOf(ev: MonitorEvent): string {
  return [ev.reason_code, ev.explanation].filter((s) => !!s).join(' · ');
}
