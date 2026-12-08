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

/** MapViewport is the last place the operator looked at on the map. */
export type MapViewport = {
  center: [number, number];
  zoom: number;
};

const KEY = 'dmrhub:map-viewport';

// MapLibre zooms from 0 to 22; anything outside that came from an older
// version or a hand-edited value.
const MIN_ZOOM = 0;
const MAX_ZOOM = 22;

function isViewport(v: unknown): v is MapViewport {
  const o = v as Partial<MapViewport> | null;
  if (!o || !Array.isArray(o.center) || o.center.length !== 2) {
    return false;
  }
  const [lng, lat] = o.center;
  return (
    typeof lng === 'number' &&
    typeof lat === 'number' &&
    Number.isFinite(lng) &&
    Number.isFinite(lat) &&
    Math.abs(lng) <= 180 &&
    Math.abs(lat) <= 90 &&
    typeof o.zoom === 'number' &&
    Number.isFinite(o.zoom)
  );
}

/** loadViewport returns the saved viewport, or null when there is none. */
export function loadViewport(): MapViewport | null {
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(KEY);
  } catch {
    return null;
  }
  if (!raw) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!isViewport(parsed)) {
      clearViewport();
      return null;
    }
    return {
      center: [parsed.center[0], parsed.center[1]],
      zoom: Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, parsed.zoom)),
    };
  } catch {
    clearViewport();
    return null;
  }
}

/** saveViewport remembers where the operator left the map. */
export function saveViewport(viewport: MapViewport): void {
  if (!isViewport(viewport)) {
    return;
  }
  try {
    localStorage.setItem(KEY, JSON.stringify(viewport));
  } catch {
    // Storage is full or blocked; the map still works without the memory.
  }
}

/** clearViewport forgets the saved viewport. */
export function clearViewport(): void {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // Nothing to do.
  }
}
