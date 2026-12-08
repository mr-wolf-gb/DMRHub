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

import { beforeEach, describe, expect, it } from 'vitest';

import { clearViewport, loadViewport, saveViewport } from '@/lib/map/viewport';

const KEY = 'dmrhub:map-viewport';

describe('map viewport preference', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('has no viewport on a fresh install', () => {
    expect(loadViewport()).toBeNull();
  });

  it('round-trips a viewport', () => {
    saveViewport({ center: [9.5375, 33.8869], zoom: 6.5 });
    expect(loadViewport()).toEqual({ center: [9.5375, 33.8869], zoom: 6.5 });
  });

  it('forgets a viewport that is cleared', () => {
    saveViewport({ center: [-97.74, 30.27], zoom: 11 });
    clearViewport();
    expect(loadViewport()).toBeNull();
  });

  it('ignores a stored value that is not a viewport', () => {
    localStorage.setItem(KEY, JSON.stringify({ center: [1, 2] }));
    expect(loadViewport()).toBeNull();
    expect(localStorage.getItem(KEY)).toBeNull();
  });

  it('ignores coordinates outside the world', () => {
    localStorage.setItem(KEY, JSON.stringify({ center: [200, 33], zoom: 6 }));
    expect(loadViewport()).toBeNull();
  });

  it('ignores malformed JSON', () => {
    localStorage.setItem(KEY, '{not json');
    expect(loadViewport()).toBeNull();
  });

  it('clamps a zoom outside the MapLibre range', () => {
    localStorage.setItem(KEY, JSON.stringify({ center: [9.5, 33.9], zoom: 40 }));
    expect(loadViewport()?.zoom).toBe(22);
    localStorage.setItem(KEY, JSON.stringify({ center: [9.5, 33.9], zoom: -3 }));
    expect(loadViewport()?.zoom).toBe(0);
  });

  it('does not save a value that is not a viewport', () => {
    saveViewport({ center: [Number.NaN, 0], zoom: 4 });
    expect(localStorage.getItem(KEY)).toBeNull();
  });
});
