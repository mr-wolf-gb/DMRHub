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

import en from '@/lib/i18n/locales/en.json';
import fr from '@/lib/i18n/locales/fr.json';

type Catalog = { [key: string]: string | Catalog };

/** flatten turns nested catalogs into dotted keys for easy comparison. */
function flatten(catalog: Catalog, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(catalog)) {
    const path = prefix ? `${prefix}.${key}` : key;
    if (typeof value === 'string') {
      out[path] = value;
    } else {
      Object.assign(out, flatten(value, path));
    }
  }
  return out;
}

/**
 * placeholders lists the distinct named {vars} a message interpolates. A
 * translation may mention a value once where English repeats it, so only the
 * set matters, not how often each name appears.
 */
function placeholders(message: string): string[] {
  return [...new Set([...message.matchAll(/\{(\w+)\}/g)].map((match) => match[1]))].sort();
}

const english = flatten(en as Catalog);
const french = flatten(fr as Catalog);

describe('translation catalogs', () => {
  it('translate every English key into French', () => {
    expect(Object.keys(french).sort()).toEqual(Object.keys(english).sort());
  });

  it('keep the same interpolation placeholders in every language', () => {
    for (const key of Object.keys(english)) {
      expect(placeholders(french[key]), key).toEqual(placeholders(english[key]));
    }
  });

  it('do not leave empty messages', () => {
    for (const [key, message] of Object.entries(french)) {
      expect(message.trim(), key).not.toBe('');
    }
  });
});
