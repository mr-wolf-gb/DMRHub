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

import en from '@/lib/i18n/locales/en.json';
import fr from '@/lib/i18n/locales/fr.json';
import {
  LOCALE_STORAGE_KEY,
  applyDocumentLang,
  normalizeLocale,
  persistLocale,
  preferredLocale,
} from '@/lib/i18n/locale';

function flatten(value: Record<string, unknown>, prefix = ''): string[] {
  return Object.entries(value).flatMap(([key, child]) => {
    const path = prefix ? `${prefix}.${key}` : key;
    if (child && typeof child === 'object') return flatten(child as Record<string, unknown>, path);
    return [path];
  });
}

function storageWith(saved: string | null, fail = false) {
  return {
    getItem: (key: string) => {
      if (fail) throw new Error('storage disabled');
      return key === LOCALE_STORAGE_KEY ? saved : null;
    },
    setItem: (key: string, value: string) => {
      if (fail) throw new Error('storage disabled');
      expect(key).toBe(LOCALE_STORAGE_KEY);
      expect(value).toMatch(/^(en|fr)$/);
    },
  };
}

describe('locale preference', () => {
  it('reads a saved language, including a regional tag', () => {
    expect(normalizeLocale('fr')).toBe('fr');
    expect(normalizeLocale('fr-FR')).toBe('fr');
    expect(normalizeLocale('FR_ca')).toBe('fr');
    expect(normalizeLocale('de-DE')).toBeNull();
    expect(normalizeLocale('')).toBeNull();
  });

  it('prefers the saved choice over the browser language', () => {
    expect(preferredLocale(storageWith('fr'), ['en-US'])).toBe('fr');
  });

  it('falls back to the first supported browser language, then English', () => {
    expect(preferredLocale(storageWith(null), ['de-DE', 'fr-FR', 'en-US'])).toBe('fr');
    expect(preferredLocale(storageWith(null), ['de-DE', 'es-ES'])).toBe('en');
    expect(preferredLocale(storageWith('klingon'), ['fr'])).toBe('fr');
  });

  it('still works when the browser disables storage', () => {
    expect(preferredLocale(storageWith(null, true), ['fr-CA'])).toBe('fr');
    expect(preferredLocale(storageWith(null, true), [])).toBe('en');
  });

  it('persists under the contract key and updates the document language', () => {
    const writes: string[] = [];
    const storage = {
      getItem: () => null,
      setItem: (key: string, value: string) => writes.push(`${key}=${value}`),
    };
    persistLocale(storage, 'fr');
    expect(writes).toEqual(['locale=fr']);

    const doc = { documentElement: { lang: 'en' } };
    applyDocumentLang(doc as unknown as Pick<Document, 'documentElement'>, 'fr');
    expect(doc.documentElement.lang).toBe('fr');
  });
});

describe('French catalog', () => {
  it('has exactly the keys of the English catalog', () => {
    expect(flatten(fr).sort()).toEqual(flatten(en).sort());
  });

  it('translates the shared shell, not only the keys', () => {
    expect(fr.app.nav.lastHeard).toBe('Derniers appels');
    expect(fr.app.nav.repeaters).toBe('Répéteurs');
    expect(fr.app.nav.settings).toBe('Paramètres');
    expect(fr.auth.login.title).toBe('Connexion');
    expect(fr.auth.login.password).toBe('Mot de passe');
  });
});
