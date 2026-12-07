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

/** The storage key of the saved language, fixed by the localization contract. */
export const LOCALE_STORAGE_KEY = 'locale';

/** The languages DMRHub ships. English is the fallback. */
export const SUPPORTED_LOCALES = ['en', 'fr'] as const;

export type Locale = (typeof SUPPORTED_LOCALES)[number];

export const DEFAULT_LOCALE: Locale = 'en';

/** The name of each language in that language, so the selector reads naturally. */
export const LOCALE_NAMES: Record<Locale, string> = {
  en: 'English',
  fr: 'Français',
};

type ReadableStorage = Pick<Storage, 'getItem'>;
type WritableStorage = Pick<Storage, 'setItem'>;
type LanguageDocument = Pick<Document, 'documentElement'>;

/** Returns whether value is a language that DMRHub ships. */
export function isLocale(value: unknown): value is Locale {
  return typeof value === 'string' && (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

/**
 * normalizeLocale reads a stored or browser tag such as `fr`, `fr-FR` or
 * `FR` and returns the supported language, or null when there is none.
 */
export function normalizeLocale(value: string | null | undefined): Locale | null {
  if (!value) return null;
  const base = value.trim().toLowerCase().split(/[-_]/)[0];
  return isLocale(base) ? base : null;
}

/**
 * preferredLocale returns the saved choice, then the first browser language
 * that DMRHub ships, then English. A disabled or full storage must not break
 * the page, so a storage error falls through to the browser language.
 */
export function preferredLocale(storage: ReadableStorage, languages: readonly string[]): Locale {
  try {
    const saved = normalizeLocale(storage.getItem(LOCALE_STORAGE_KEY));
    if (saved) return saved;
  } catch {
    // Storage can be disabled by the browser; the language still works.
  }
  for (const language of languages) {
    const supported = normalizeLocale(language);
    if (supported) return supported;
  }
  return DEFAULT_LOCALE;
}

/** persistLocale saves an explicit choice. A storage failure is ignored. */
export function persistLocale(storage: WritableStorage, locale: Locale): void {
  try {
    storage.setItem(LOCALE_STORAGE_KEY, locale);
  } catch {
    // The page keeps the choice for this session even when storage refuses.
  }
}

/** applyDocumentLang keeps the `lang` attribute of the page in step with the choice. */
export function applyDocumentLang(doc: LanguageDocument, locale: Locale): void {
  doc.documentElement.lang = locale;
}
