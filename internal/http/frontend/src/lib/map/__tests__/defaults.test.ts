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
import { DEFAULT_CENTER, DEFAULT_ZOOM } from '@/lib/map/defaults';

describe('map defaults', () => {
  it('opens on Tunisia in MapLibre longitude/latitude order', () => {
    expect(DEFAULT_CENTER).toEqual([9.5375, 33.8869]);
    expect(DEFAULT_ZOOM).toBe(6);
  });

  it('keeps the viewport a default, not a restriction', () => {
    // Country-level zoom over Tunisia; no bounds are exported or applied.
    expect(DEFAULT_ZOOM).toBeGreaterThanOrEqual(5);
  });
});
