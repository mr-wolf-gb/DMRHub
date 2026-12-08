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

import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';

import RelativeTimestamp from '@/components/RelativeTimestamp.vue';
import { setLocale } from '@/lib/i18n';

const daysAgo = (n: number) => new Date(Date.now() - n * 86400000);

describe('RelativeTimestamp', () => {
  it('writes the distance in English by default', () => {
    const w = mount(RelativeTimestamp, { props: { time: daysAgo(3) } });
    expect(w.text()).toContain('3 days ago');
  });

  it('follows the interface language when it changes', async () => {
    const w = mount(RelativeTimestamp, { props: { time: daysAgo(3) } });
    expect(w.text()).toContain('3 days ago');
    setLocale('fr');
    await w.vm.$nextTick();
    expect(w.text()).toContain('il y a 3 jours');
  });

  it('shows the active marker instead of an age on an active call', () => {
    const w = mount(RelativeTimestamp, { props: { time: daysAgo(1), active: true } });
    expect(w.text()).toContain('Active');
    expect(w.text()).not.toContain('days ago');
  });

  it('shows a dash for an unreadable time', () => {
    const w = mount(RelativeTimestamp, { props: { time: 'not a date' } });
    expect(w.text()).toContain('-');
    expect(w.text()).not.toContain('Invalid');
  });
});
