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

/**
 * DEFAULT_CENTER is the initial map viewport for ONPC: Tunisia, in MapLibre's
 * [longitude, latitude] order. It centers on the country at a level that shows
 * the whole territory; it does not restrict panning or zooming.
 */
export const DEFAULT_CENTER: [number, number] = [9.5375, 33.8869];

/** DEFAULT_ZOOM is a country-level view of Tunisia. */
export const DEFAULT_ZOOM = 6;
