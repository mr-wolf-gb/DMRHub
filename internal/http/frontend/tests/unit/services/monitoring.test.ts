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
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest';

vi.mock('@/services/API', () => ({
  default: {
    get: vi.fn(),
  },
}));

import API from '@/services/API';
import {
  deviceOf,
  emptyFilters,
  exportMonitoringEvents,
  getMonitoringEvents,
  mergeEvents,
  summaryOf,
  type MonitorEvent,
} from '@/services/monitoring';

const mockAPI = API as unknown as { get: Mock };

const event = (id: string, timestamp: string, over: Partial<MonitorEvent> = {}): MonitorEvent => ({
  id,
  timestamp,
  severity: 'INFO',
  category: 'connection',
  protocol: 'ipsc',
  type: 'ipsc.connection.accepted',
  ...over,
});

describe('monitoring service', () => {
  beforeEach(() => {
    mockAPI.get.mockReset();
  });

  it('merges by ID, newest first, without duplicates', () => {
    const older = event('1', '2026-12-08T18:00:00Z');
    const newer = event('2', '2026-12-08T18:00:02Z', { severity: 'WARNING' });
    const merged = mergeEvents([newer], [older, newer]);
    expect(merged.map((e) => e.id)).toEqual(['2', '1']);
  });

  it('caps the merged stream', () => {
    const events = Array.from({ length: 10 }, (_, i) =>
      event(String(i), new Date(Date.UTC(2026, 11, 8, 18, 0, i)).toISOString()),
    );
    expect(mergeEvents([], events, 3)).toHaveLength(3);
  });

  it('drops empty filters from the request', async () => {
    mockAPI.get.mockResolvedValue({ data: { events: [], counts: {}, matched: 0, evicted: 0 } });
    await getMonitoringEvents({ ...emptyFilters(), severity: 'WARNING', q: 'ipsc' }, 50);
    expect(mockAPI.get).toHaveBeenCalledWith('/monitoring/events', {
      params: { limit: 50, severity: 'WARNING', q: 'ipsc' },
    });
  });

  it('sends the device filters and the page offset', async () => {
    mockAPI.get.mockResolvedValue({ data: { events: [], counts: {}, matched: 0, evicted: 0 } });
    await getMonitoringEvents(
      { ...emptyFilters(), repeater_id: '13000201', radio_id: '3002068', talkgroup_id: '9' },
      100,
      '',
      200,
    );
    expect(mockAPI.get).toHaveBeenCalledWith('/monitoring/events', {
      params: { limit: 100, offset: 200, repeater_id: '13000201', radio_id: '3002068', talkgroup_id: '9' },
    });
  });

  it('survives a malformed answer', async () => {
    mockAPI.get.mockResolvedValue({ data: null });
    await expect(getMonitoringEvents(emptyFilters())).resolves.toEqual({
      events: [],
      counts: {},
      matched: 0,
      evicted: 0,
    });
  });

  it('downloads the matching events in the chosen format', async () => {
    mockAPI.get.mockResolvedValue({ data: 'csv-data' });
    const blob = await exportMonitoringEvents(
      { ...emptyFilters(), severity: 'WARNING', q: 'ipsc' },
      'csv',
      '2026-12-08T18:00:00Z',
    );
    expect(mockAPI.get).toHaveBeenCalledWith('/monitoring/events/export', {
      params: { format: 'csv', severity: 'WARNING', q: 'ipsc', since: '2026-12-08T18:00:00Z' },
      responseType: 'blob',
    });
    expect(blob).toBe('csv-data');
  });

	it('names the device an event is about', () => {
    expect(deviceOf(event('1', '', { repeater_id: 300206801 }))).toBe('R300206801');
    expect(deviceOf(event('2', '', { radio_id: 3002068 }))).toBe('ID 3002068');
    expect(deviceOf(event('3', '', { source_radio_id: 1, destination_radio_id: 2 }))).toBe('1 → 2');
    expect(deviceOf(event('4', '', { talkgroup_id: 9 }))).toBe('TG 9');
    expect(deviceOf(event('5', ''))).toBe('');
  });

  it('summarizes the reason and explanation', () => {
    expect(summaryOf(event('1', '', { reason_code: 'auth_response_mismatch', explanation: 'bad key' }))).toBe(
      'auth_response_mismatch · bad key',
    );
    expect(summaryOf(event('2', ''))).toBe('');
  });
});
