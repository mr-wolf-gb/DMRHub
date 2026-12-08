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

import { i18n, translate } from './index';

/** Shape of a backend error body that carries a stable code. */
export interface ApiErrorBody {
  error?: unknown;
  code?: unknown;
  params?: unknown;
}

/**
 * apiErrorMessage resolves a backend error code against the active language.
 * A code is a stable contract (`repeaters.authKey.invalid`), so rewording the
 * English message on the server never changes what the client shows. It
 * returns null when the body has no code or the catalog does not know it, so
 * the caller can fall back to the server message.
 */
export function apiErrorMessage(body: unknown): string | null {
  const data = body as ApiErrorBody | null | undefined;
  if (!data || typeof data.code !== 'string' || data.code === '') return null;
  const key = `apiErrors.${data.code}`;
  if (!i18n.global.te(key)) return null;
  const params =
    data.params && typeof data.params === 'object' ? (data.params as Record<string, unknown>) : {};
  return translate(key, params);
}
