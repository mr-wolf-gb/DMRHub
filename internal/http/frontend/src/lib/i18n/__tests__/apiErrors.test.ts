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

import { afterEach, describe, expect, it } from 'vitest';

import { apiErrorMessage } from '@/lib/i18n/apiErrors';
import { setLocale } from '@/lib/i18n';
import { errorText } from '@/services/settings';

afterEach(() => {
  setLocale('en');
});

describe('backend error codes', () => {
  it('renders a known code in the active language', () => {
    setLocale('fr');
    expect(apiErrorMessage({ code: 'repeaters.authKey.invalid' })).toBe(
      "La clé d'authentification doit comporter exactement 40 caractères hexadécimaux.",
    );
    setLocale('en');
    expect(apiErrorMessage({ code: 'repeaters.authKey.invalid' })).toBe(
      'The auth key must be exactly 40 hexadecimal characters',
    );
  });

  it('interpolates the parameters the backend sends', () => {
    setLocale('fr');
    expect(apiErrorMessage({ code: 'radioIDs.alreadyListed', params: { id: '3002068' } })).toBe(
      '3002068 figure déjà dans votre liste.',
    );
  });

  it('returns null for an unknown code so the caller can fall back', () => {
    expect(apiErrorMessage({ code: 'repeaters.notACode' })).toBeNull();
    expect(apiErrorMessage({ error: 'no code here' })).toBeNull();
    expect(apiErrorMessage(null)).toBeNull();
  });
});

describe('errorText', () => {
  it('prefers the localized code over the English server message', () => {
    setLocale('fr');
    const err = {
      response: {
        data: {
          error: 'Repeater does not exist',
          code: 'repeaters.notFound',
        },
      },
    };
    expect(errorText(err, 'fallback')).toBe("Ce répéteur n'existe pas.");
  });

  it('keeps an unmapped server message', () => {
    const err = { response: { data: { error: 'Something specific' } } };
    expect(errorText(err, 'fallback')).toBe('Something specific');
  });

  it('uses the fallback when the response has no message', () => {
    expect(errorText(new Error('network down'), 'fallback')).toBe('fallback');
  });
});
