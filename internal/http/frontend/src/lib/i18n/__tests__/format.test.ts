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
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

import { describe, expect, it } from 'vitest';

import { formatDate, formatDateTime, formatNumber, formatPercent, formatTime } from '@/lib/i18n/format';
import { i18n, setLocale } from '@/lib/i18n';

const instant = new Date('2026-01-02T03:04:00Z');

describe('locale-aware formatting', () => {
  it('renders dates in the language the reader chose', () => {
    expect(formatDate(instant, 'en', { timeZone: 'UTC' })).toContain('Jan');
    expect(formatDate(instant, 'fr', { timeZone: 'UTC' })).toContain('janv.');
  });

  it('renders times and date-times in the chosen language', () => {
    expect(formatTime(instant, 'fr', { timeZone: 'UTC' })).toMatch(/03:04|3:04/);
    expect(formatDateTime(instant, 'fr', { timeZone: 'UTC' })).toContain('2026');
  });

  it('follows the active language when none is passed', () => {
    setLocale('fr');
    expect(formatDate(instant, undefined, { timeZone: 'UTC' })).toContain('janv.');
    setLocale('en');
    expect(formatDate(instant, undefined, { timeZone: 'UTC' })).toContain('Jan');
  });

  it('groups numbers the way each language expects', () => {
    expect(formatNumber(1234, 'en')).toBe('1,234');
    expect(formatNumber(1234, 'fr')).not.toBe('1,234');
    expect(formatNumber(1234, 'fr').replace(/\s/g, ' ')).toBe('1 234');
  });

  it('renders percentages', () => {
    expect(formatPercent(0.25, 'fr').replace(/\s/g, ' ')).toBe('25 %');
  });

  it('returns unusable dates unchanged instead of throwing', () => {
    expect(formatDate('not a date', 'fr')).toBe('not a date');
    expect(formatDateTime('not a date', 'en')).toBe('not a date');
    expect(formatTime('not a date', 'en')).toBe('not a date');
  });

  it('uses the live i18n language for the page', () => {
    setLocale('fr');
    expect(i18n.global.locale.value).toBe('fr');
  });
});
