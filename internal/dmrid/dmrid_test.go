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

package dmrid

import (
	"errors"
	"testing"
)

func TestValidSubscriber(t *testing.T) {
	t.Parallel()
	valid := []uint{1000000, 3002068, 9999999, 10000000, 13230034, 16777215}
	for _, id := range valid {
		if !Valid(id, Subscriber) {
			t.Errorf("%d should be a valid subscriber ID", id)
		}
	}
	invalid := []uint{0, 9, 99999, 999999, 100000000, 16777216, 99999999}
	for _, id := range invalid {
		if Valid(id, Subscriber) {
			t.Errorf("%d should not be a valid subscriber ID", id)
		}
	}
}

func TestValidRepeater(t *testing.T) {
	t.Parallel()
	valid := []uint{100000, 991360, 1300020, 13000201, 16777215}
	for _, id := range valid {
		if !Valid(id, Repeater) {
			t.Errorf("%d should be a valid repeater ID", id)
		}
	}
	invalid := []uint{0, 9999, 99999, 132300345, 16777216}
	for _, id := range invalid {
		if Valid(id, Repeater) {
			t.Errorf("%d should not be a valid repeater ID", id)
		}
	}
}

func TestValidHotspot(t *testing.T) {
	t.Parallel()
	valid := []uint{3002068, 300206801, 999999999}
	for _, id := range valid {
		if !Valid(id, Hotspot) {
			t.Errorf("%d should be a valid hotspot ID", id)
		}
	}
	// An 8-digit ID is a repeater, never a hotspot.
	invalid := []uint{0, 13230034, 13000201, 1000000000}
	for _, id := range invalid {
		if Valid(id, Hotspot) {
			t.Errorf("%d should not be a valid hotspot ID", id)
		}
	}
}

func TestInRange(t *testing.T) {
	t.Parallel()
	if InRange(0) || !InRange(1) || !InRange(Max) || InRange(Max+1) {
		t.Error("InRange does not bound the 24-bit field")
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		id      uint
		ownerID uint
		role    Role
		ok      bool
	}{
		{"six digit repeater", 991360, 3002068, Repeater, true},
		{"seven digit repeater", 1300020, 3002068, Repeater, true},
		{"eight digit ONPC repeater is never a hotspot", 13000201, 1300001, Repeater, true},
		{"seven digit hotspot carries the owner", 3002068, 3002068, Hotspot, true},
		{"nine digit hotspot", 300206801, 3002068, Hotspot, true},
		{"five digit ID", 13000, 3002068, Repeater, false},
		{"ten digit ID", 1000000000, 3002068, Repeater, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			role, ok := Classify(tc.id, tc.ownerID)
			if ok != tc.ok || (ok && role != tc.role) {
				t.Errorf("Classify(%d, %d) = %v, %v; want %v, %v", tc.id, tc.ownerID, role, ok, tc.role, tc.ok)
			}
		})
	}
}

func TestParseAndFormat(t *testing.T) {
	t.Parallel()
	id, err := Parse("13230034")
	if err != nil || id != 13230034 {
		t.Fatalf("Parse(13230034) = %d, %v", id, err)
	}
	if Format(id) != "13230034" {
		t.Errorf("Format(%d) = %q", id, Format(id))
	}
	for _, s := range []string{"", "abc", "12a", "-1", " 13230034", "16777216", "99999999999999999999"} {
		if _, err := Parse(s); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Parse(%q) error = %v, want ErrInvalidID", s, err)
		}
	}
}

func TestDigits(t *testing.T) {
	t.Parallel()
	cases := map[uint]int{0: 1, 9: 1, 10: 2, 999999: 6, 1000000: 7, 13230034: 8, 999999999: 9}
	for id, want := range cases {
		if got := Digits(id); got != want {
			t.Errorf("Digits(%d) = %d, want %d", id, got, want)
		}
	}
}
