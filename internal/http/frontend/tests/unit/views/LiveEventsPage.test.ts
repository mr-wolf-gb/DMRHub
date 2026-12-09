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
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia } from 'pinia';

vi.mock('@/services/API', () => ({
  default: {
    get: vi.fn(),
  },
}));

vi.mock('@unhead/vue', () => ({
  useHead: vi.fn(),
}));

import API from '@/services/API';
import LiveEventsPage from '@/views/monitoring/LiveEventsPage.vue';
import type { MonitorEvent } from '@/services/monitoring';

const mockAPI = API as unknown as { get: Mock };

const event = (id: string, over: Partial<MonitorEvent> = {}): MonitorEvent => ({
  id,
  timestamp: '2026-12-08T18:00:00Z',
  severity: 'INFO',
  category: 'connection',
  protocol: 'ipsc',
  type: 'ipsc.connection.accepted',
  repeater_id: 300206801,
  result: 'accepted',
  source_ip: '192.0.2.10',
  ...over,
});

const answer = (events: MonitorEvent[], over = {}) => ({
  data: {
    events,
    counts: { DEBUG: 0, INFO: events.length, NOTICE: 0, WARNING: 1, ERROR: 0, CRITICAL: 0 },
    matched: events.length,
    evicted: 0,
    ...over,
  },
});

const mountPage = () =>
  mount(LiveEventsPage, { global: { plugins: [createPinia()] } });

describe('LiveEventsPage', () => {
  beforeEach(() => {
    vi.useRealTimers();
    mockAPI.get.mockReset();
    URL.createObjectURL = vi.fn(() => 'blob:events');
    URL.revokeObjectURL = vi.fn();
  });

  it('loads and shows the newest events with severity counts', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([
      event('2', { severity: 'WARNING', type: 'ipsc.auth.failed', result: 'rejected', reason_code: 'auth_response_mismatch' }),
      event('1'),
    ]));
    const wrapper = mountPage();
    await flushPromises();

    const rows = wrapper.findAll('[data-test="event-row"]');
    expect(rows).toHaveLength(2);
    expect(rows[0].text()).toContain('ipsc.auth.failed');
    expect(rows[0].text()).toContain('auth_response_mismatch');
    expect(rows[1].text()).toContain('R300206801');
    expect(wrapper.get('[data-test="count-WARNING"]').text()).toBe('WARNING 1');
    expect(wrapper.get('[data-test="count-CRITICAL"]').text()).toBe('CRITICAL 0');
    expect(mockAPI.get).toHaveBeenCalledWith('/monitoring/events', { params: { limit: 200 } });
  });

  it('sends the chosen filters and replaces the list', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([event('1')]));
    const wrapper = mountPage();
    await flushPromises();

    mockAPI.get.mockResolvedValueOnce(answer([event('2', { severity: 'WARNING', category: 'authentication' })]));
    await wrapper.get('[data-test="filter-severity"]').setValue('WARNING');
    await wrapper.get('[data-test="filter-category"]').setValue('authentication');
    await new Promise((resolve) => setTimeout(resolve, 300));
    await flushPromises();

    const lastParams = mockAPI.get.mock.calls.at(-1)![1].params;
    expect(lastParams).toMatchObject({ severity: 'WARNING', category: 'authentication', limit: 200 });
    const rows = wrapper.findAll('[data-test="event-row"]');
    expect(rows).toHaveLength(1);
    expect(rows[0].text()).toContain('WARNING');
  });

  it('sends the device filters and pages through the matches', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([event('1')]));
    const wrapper = mountPage();
    await flushPromises();

    mockAPI.get.mockResolvedValueOnce(answer([event('2')], { matched: 500 }));
    await wrapper.get('[data-test="filter-repeater"]').setValue('13000201');
    await wrapper.get('[data-test="filter-radio"]').setValue('3002068');
    await wrapper.get('[data-test="filter-talkgroup"]').setValue('9');
    await new Promise((resolve) => setTimeout(resolve, 300));
    await flushPromises();

    expect(mockAPI.get.mock.calls.at(-1)![1].params).toMatchObject({
      limit: 200,
      repeater_id: '13000201',
      radio_id: '3002068',
      talkgroup_id: '9',
    });

    mockAPI.get.mockResolvedValueOnce(answer([event('3')], { matched: 500 }));
    await wrapper.get('[data-test="next-page"]').trigger('click');
    await flushPromises();
    expect(mockAPI.get.mock.calls.at(-1)![1].params).toMatchObject({ limit: 200, offset: 200, repeater_id: '13000201' });
    expect(wrapper.get('[data-test="page-indicator"]').text()).toContain('Page 2 of 3');

    mockAPI.get.mockResolvedValueOnce(answer([event('4')], { matched: 500 }));
    await wrapper.get('[data-test="previous-page"]').trigger('click');
    await flushPromises();
    expect(mockAPI.get.mock.calls.at(-1)![1].params.offset).toBeUndefined();
    expect(wrapper.get('[data-test="page-indicator"]').text()).toContain('Page 1 of 3');
  });

  it('changes the page size and starts again from the first page', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([event('1')], { matched: 60 }));
    const wrapper = mountPage();
    await flushPromises();

    mockAPI.get.mockResolvedValueOnce(answer([event('2')], { matched: 60 }));
    await wrapper.get('[data-test="page-size"]').setValue(50);
    await flushPromises();
    expect(mockAPI.get.mock.calls.at(-1)![1].params).toMatchObject({ limit: 50 });
    expect(mockAPI.get.mock.calls.at(-1)![1].params.offset).toBeUndefined();
    expect(wrapper.get('[data-test="next-page"]').attributes('disabled')).toBeUndefined();
  });

  it('pauses polling and resumes it, keeping the events it has', async () => {
    mockAPI.get.mockResolvedValue(answer([event('1')]));
    const wrapper = mountPage();
    await flushPromises();
    expect(mockAPI.get).toHaveBeenCalledTimes(1);

    await wrapper.get('[data-test="pause"]').trigger('click');
    expect(wrapper.find('[data-test="paused-badge"]').exists()).toBe(true);
    await new Promise((resolve) => setTimeout(resolve, 2200));
    expect(mockAPI.get).toHaveBeenCalledTimes(1);

    await wrapper.get('[data-test="pause"]').trigger('click');
    await flushPromises();
    expect(mockAPI.get).toHaveBeenCalledTimes(2);
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(1);
  });

  it('clears the visible stream without hiding the recorder', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([event('1')]));
    const wrapper = mountPage();
    await flushPromises();
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(1);

    await wrapper.get('[data-test="clear"]').trigger('click');
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(0);
    expect(wrapper.get('[data-test="events-empty"]').text()).toContain('kept');
  });

  it('downloads the filtered events as CSV and JSON', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([event('1')]));
    const wrapper = mountPage();
    await flushPromises();

    const blob = new Blob(['a,b'], { type: 'text/csv' });
    mockAPI.get.mockResolvedValueOnce({ data: blob });
    await wrapper.get('[data-test="export-csv"]').trigger('click');
    await flushPromises();
    expect(mockAPI.get).toHaveBeenLastCalledWith('/monitoring/events/export', {
      params: { format: 'csv' },
      responseType: 'blob',
    });

    mockAPI.get.mockResolvedValueOnce({ data: blob });
    await wrapper.get('[data-test="export-json"]').trigger('click');
    await flushPromises();
    expect(mockAPI.get).toHaveBeenLastCalledWith('/monitoring/events/export', {
      params: { format: 'json' },
      responseType: 'blob',
    });
    expect(URL.createObjectURL).toHaveBeenCalledTimes(2);
  });

  it('shows the empty state when nothing matches', async () => {
    mockAPI.get.mockResolvedValueOnce(answer([]));
    const wrapper = mountPage();
    await flushPromises();
    expect(wrapper.get('[data-test="events-empty"]').text()).toContain('No events yet');
  });

  it('tells a non-admin that the events are admin only', async () => {
    mockAPI.get.mockRejectedValueOnce({ response: { status: 403 } });
    const wrapper = mountPage();
    await flushPromises();
    expect(wrapper.find('[data-test="events-denied"]').exists()).toBe(true);
  });

  it('shows the error and retries', async () => {
    mockAPI.get.mockRejectedValueOnce({ response: { status: 500 } });
    const wrapper = mountPage();
    await flushPromises();
    expect(wrapper.find('[data-test="events-error"]').exists()).toBe(true);

    mockAPI.get.mockResolvedValueOnce(answer([event('1')]));
    await wrapper.get('[data-test="events-error"] button').trigger('click');
    await flushPromises();
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(1);
  });
});
