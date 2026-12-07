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

import { currentLocale } from './index';
import type { Locale } from './locale';

/** Anything the browser can turn into a date, plus Date and epoch numbers. */
export type DateInput = Date | number | string;

function toDate(value: DateInput): Date {
  return value instanceof Date ? value : new Date(value);
}

/**
 * formatDateTime renders a date and time in the reader's language, for
 * example `2 janv. 2026, 03:04` in French. It falls back to the raw input
 * when the value is not a valid date, so a bad record cannot blank a table.
 */
export function formatDateTime(
  value: DateInput,
  locale: Locale = currentLocale(),
  options: Intl.DateTimeFormatOptions = {},
): string {
  const date = toDate(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat(locale, {
    dateStyle: 'medium',
    timeStyle: 'short',
    ...options,
  }).format(date);
}

/** formatDate renders only the date part in the reader's language. */
export function formatDate(
  value: DateInput,
  locale: Locale = currentLocale(),
  options: Intl.DateTimeFormatOptions = {},
): string {
  const date = toDate(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', ...options }).format(date);
}

/** formatTime renders only the time part in the reader's language. */
export function formatTime(
  value: DateInput,
  locale: Locale = currentLocale(),
  options: Intl.DateTimeFormatOptions = {},
): string {
  const date = toDate(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat(locale, { timeStyle: 'short', ...options }).format(date);
}

/**
 * formatNumber groups digits the way the reader expects: `1 234` in French
 * and `1,234` in English.
 */
export function formatNumber(
  value: number,
  locale: Locale = currentLocale(),
  options: Intl.NumberFormatOptions = {},
): string {
  return new Intl.NumberFormat(locale, options).format(value);
}

/** formatPercent renders a 0-1 ratio as a localized percentage. */
export function formatPercent(
  ratio: number,
  locale: Locale = currentLocale(),
  options: Intl.NumberFormatOptions = {},
): string {
  return new Intl.NumberFormat(locale, { style: 'percent', ...options }).format(ratio);
}
