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

// Package dmrid holds the one definition of a DMR Radio ID that the rest of
// DMRHub validates against: the 24-bit protocol range, the lengths that each
// kind of device may use, and the rule that tells a repeater from a hotspot.
//
// DMR addresses are a 24-bit field, so an on-air ID is at most 16777215.
// ONPC also allocates 8-digit subscriber and repeater IDs, which fit in that
// range. A 9-digit hotspot ID is not an on-air address: it is the subscriber
// ID followed by the two-digit ESSID that the hotspot software uses, and it
// is deliberately exempt from the 24-bit limit.
package dmrid

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Min and Max bound an on-air DMR address: a 24-bit field, with 0 unassigned.
const (
	Min uint = 1
	Max uint = 1<<24 - 1
)

// Role is the kind of device that a Radio ID belongs to.
type Role int

const (
	// Subscriber is a radio that a person uses: a handheld or a mobile.
	Subscriber Role = iota
	// Repeater is a fixed repeater.
	Repeater
	// Hotspot is a personal hotspot, including its 9-digit ESSID form.
	Hotspot
)

func (r Role) String() string {
	switch r {
	case Subscriber:
		return "subscriber"
	case Repeater:
		return "repeater"
	case Hotspot:
		return "hotspot"
	}
	return "unknown"
}

// ErrInvalidID is returned by Parse for text that is not a decimal DMR ID.
var ErrInvalidID = errors.New("invalid DMR Radio ID")

// Digits returns the number of decimal digits of id, at least 1.
func Digits(id uint) int {
	n := 1
	for v := id; v >= 10; v /= 10 {
		n++
	}
	return n
}

// InRange reports whether id is an on-air DMR address.
func InRange(id uint) bool {
	return id >= Min && id <= Max
}

// Valid reports whether id is a well-formed ID for role.
func Valid(id uint, role Role) bool {
	switch role {
	case Subscriber:
		// Seven-digit IDs, plus the 8-digit ONPC allocation, capped by the
		// 24-bit field.
		return (Digits(id) == 7 || Digits(id) == 8) && InRange(id)
	case Repeater:
		return (Digits(id) == 6 || Digits(id) == 7 || Digits(id) == 8) && InRange(id)
	case Hotspot:
		if Digits(id) == 9 {
			// Subscriber ID + 2-digit ESSID: an internal connection ID,
			// not an on-air address, so the 24-bit cap does not apply.
			return id > 0
		}
		return Digits(id) == 7 && InRange(id)
	}
	return false
}

// HasOwnerPrefix reports whether id begins with the decimal ownerID, which is
// how DMRHub recognises a personal hotspot ID.
func HasOwnerPrefix(id, ownerID uint) bool {
	if ownerID == 0 {
		return false
	}
	return strings.HasPrefix(strconv.FormatUint(uint64(id), 10), strconv.FormatUint(uint64(ownerID), 10))
}

// Classify returns the role of a repeater-or-hotspot enrollment. An explicit
// kind must be used when the answer matters: a 7-digit ID is a hotspot only
// when it carries the owner's ID as its prefix, as the MMDVM convention does.
// Eight-digit IDs are repeaters, never hotspots.
func Classify(id, ownerID uint) (Role, bool) {
	switch Digits(id) {
	case 6, 8:
		return Repeater, Valid(id, Repeater)
	case 9:
		return Hotspot, Valid(id, Hotspot)
	case 7:
		if HasOwnerPrefix(id, ownerID) {
			return Hotspot, Valid(id, Hotspot)
		}
		return Repeater, Valid(id, Repeater)
	}
	return Repeater, false
}

// Parse reads a decimal DMR ID. Surrounding spaces are not accepted; callers
// that read a form field should trim it before calling Parse.
func Parse(s string) (uint, error) {
	if s == "" {
		return 0, ErrInvalidID
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: %q is not decimal", ErrInvalidID, s)
		}
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil || v > uint64(Max) {
		return 0, fmt.Errorf("%w: %q is outside the 24-bit range", ErrInvalidID, s)
	}
	return uint(v), nil
}

// Format returns the canonical decimal form of id, without leading zeros.
func Format(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}
