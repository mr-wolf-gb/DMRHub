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

import { createI18n } from 'vue-i18n';

import en from './locales/en.json';
import fr from './locales/fr.json';
import {
  applyDocumentLang,
  DEFAULT_LOCALE,
  LOCALE_NAMES,
  persistLocale,
  preferredLocale,
  SUPPORTED_LOCALES,
  type Locale,
} from './locale';

export { LOCALE_NAMES, LOCALE_STORAGE_KEY, SUPPORTED_LOCALES, type Locale } from './locale';

function browserLanguages(): string[] {
  if (typeof navigator === 'undefined') return [];
  if (navigator.languages && navigator.languages.length > 0) {
    return [...navigator.languages];
  }
  return navigator.language ? [navigator.language] : [];
}

function initialLocale(): Locale {
  if (typeof window === 'undefined') return DEFAULT_LOCALE;
  return preferredLocale(window.localStorage, browserLanguages());
}

/** i18n is created before the app mounts, so the first render is localized. */
export const i18n = createI18n({
  legacy: false,
  locale: initialLocale(),
  fallbackLocale: DEFAULT_LOCALE,
  messages: { en, fr },
  missingWarn: import.meta.env.DEV,
  fallbackWarn: import.meta.env.DEV,
});

if (typeof document !== 'undefined') {
  applyDocumentLang(document, i18n.global.locale.value as Locale);
}

/**
 * translate resolves a key against the active language. It is for code that
 * runs outside a component, such as module-level messages and helpers.
 */
export function translate(key: string, named?: Record<string, unknown>): string {
  return named ? i18n.global.t(key, named) : i18n.global.t(key);
}

/** currentLocale returns the active language. */
export function currentLocale(): Locale {
  return i18n.global.locale.value as Locale;
}

/**
 * setLocale switches the interface and saves the choice under the `locale`
 * key, so it survives a reload. It also keeps `<html lang>` accurate.
 */
export function setLocale(locale: Locale): void {
  i18n.global.locale.value = locale;
  if (typeof window !== 'undefined') {
    persistLocale(window.localStorage, locale);
  }
  if (typeof document !== 'undefined') {
    applyDocumentLang(document, locale);
  }
}

/** localeOptions lists the languages for the selector. */
export function localeOptions(): { value: Locale; label: string }[] {
  return SUPPORTED_LOCALES.map((value) => ({ value, label: LOCALE_NAMES[value] }));
}
