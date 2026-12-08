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

import { describe, it, expect, vi, beforeEach, type Mock } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia } from 'pinia';

vi.mock('@/services/API', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

import API from '@/services/API';
import DashboardPage from '@/views/DashboardPage.vue';
import { useSettingsStore, useUserStore } from '@/store';

const mockAPI = API as unknown as { get: Mock; post: Mock };

const now = new Date().toISOString();

const repeaters = [
  { id: 13000201, connected_time: now, disconnected_time: null },
  { id: 13000202, connected_time: now, disconnected_time: null },
  { id: 13000203, connected_time: '0001-01-01T00:00:00Z', disconnected_time: now },
];

const calls = [
  {
    id: 1,
    active: false,
    start_time: now,
    time_slot: false,
    group_call: true,
    repeater_id: 13000201,
    user: { id: 1000001, callsign: 'N0CALL' },
    repeater: { id: 13000201, callsign: 'N0CALL' },
    is_to_talkgroup: true,
    to_talkgroup: { id: 9 },
    is_to_repeater: false,
    is_to_user: false,
    destination_id: 9,
    duration: 0,
    ber: 0,
    loss: 0,
    jitter: 0,
    rssi: 0,
    kind: 'voice',
  },
];

function stubAPI(overrides: Record<string, unknown> = {}) {
  mockAPI.get.mockImplementation((path: string) => {
    for (const [prefix, body] of Object.entries(overrides)) {
      if (path.startsWith(prefix)) {
        return Promise.resolve({ data: body });
      }
    }
    if (path.startsWith('/repeaters')) {
      return Promise.resolve({ data: { total: repeaters.length, repeaters } });
    }
    if (path.startsWith('/users')) {
      return Promise.resolve({ data: { total: 12, users: [] } });
    }
    if (path.startsWith('/talkgroups')) {
      return Promise.resolve({ data: { total: 7, talkgroups: [] } });
    }
    if (path.startsWith('/peers')) {
      return Promise.resolve({ data: { total: 2, peers: [] } });
    }
    if (path.startsWith('/lastheard')) {
      return Promise.resolve({ data: { total: 1, calls } });
    }
    return Promise.resolve({ data: {} });
  });
}

async function mountPage(me?: { loggedIn: boolean; admin: boolean; openBridge?: boolean; loaded?: boolean }) {
  const pinia = createPinia();
  const user = useUserStore(pinia);
  user.loggedIn = me?.loggedIn ?? true;
  user.admin = me?.admin ?? true;
  user.loaded = me?.loaded ?? true;
  if (me?.openBridge) {
    useSettingsStore(pinia).openBridgeEnabled = true;
  }
  const wrapper = mount(DashboardPage, {
    global: {
      plugins: [pinia],
      stubs: { RouterLink: { template: '<a><slot /></a>' } },
    },
  });
  await flushPromises();
  return wrapper;
}

describe('dashboard', () => {
  beforeEach(() => {
    mockAPI.get.mockReset();
  });

  it('shows admin totals from the API, with connected repeaters counted', async () => {
    stubAPI();
    const wrapper = await mountPage({ loggedIn: true, admin: true, openBridge: true });

    const values = wrapper.findAll('[data-test="dashboard-stat-value"]').map((v) => v.text());
    expect(values).toEqual(['2 / 3', '12', '7', '2']);
    expect(wrapper.text()).toContain('Connected repeaters');
    expect(wrapper.text()).toContain('Users');
    expect(wrapper.text()).toContain('Talkgroups');
    expect(wrapper.text()).toContain('OpenBridge peers');
  });

  it('shows the five most recent calls', async () => {
    stubAPI();
    const wrapper = await mountPage({ loggedIn: true, admin: true });

    expect(wrapper.findAll('[data-test="dashboard-call"]')).toHaveLength(1);
    expect(wrapper.text()).toContain('N0CALL');
    expect(wrapper.text()).toContain('TG 9');
  });

  it('asks only for the user’s own repeaters and talkgroups when not an admin', async () => {
    stubAPI();
    const wrapper = await mountPage({ loggedIn: true, admin: false });

    const paths = mockAPI.get.mock.calls.map((c) => c[0] as string);
    expect(paths).toContain('/repeaters/my?limit=none');
    expect(paths).toContain('/talkgroups/my?limit=none');
    expect(paths.some((p) => p.startsWith('/users'))).toBe(false);
    expect(wrapper.text()).toContain('My connected repeaters');
  });

  it('shows public talkgroup totals, not “my” ones, to a visitor', async () => {
    stubAPI();
    const wrapper = await mountPage({ loggedIn: false, admin: false });

    expect(wrapper.findAll('[data-test="dashboard-stat-value"]').map((v) => v.text())).toEqual(['7']);
    expect(wrapper.text()).toContain('Talkgroups');
    expect(wrapper.text()).not.toContain('My talkgroups');
    const paths = mockAPI.get.mock.calls.map((c) => c[0] as string);
    expect(paths).toContain('/talkgroups?limit=none');
  });

  it('shows an error instead of numbers when the totals fail', async () => {
    mockAPI.get.mockImplementation((path: string) => {
      if (path.startsWith('/lastheard')) {
        return Promise.resolve({ data: { calls: [] } });
      }
      return Promise.reject({ response: { data: { error: 'Server is down' } } });
    });
    const wrapper = await mountPage({ loggedIn: true, admin: true });

    expect(wrapper.find('[data-test="dashboard-error"]').text()).toBe('Server is down');
  });

  it('shows the empty state when there are no calls', async () => {
    stubAPI({ '/lastheard': { total: 0, calls: [] } });
    const wrapper = await mountPage({ loggedIn: true, admin: true });

    expect(wrapper.find('[data-test="dashboard-calls-empty"]').text()).toBe('No calls yet');
  });
});
