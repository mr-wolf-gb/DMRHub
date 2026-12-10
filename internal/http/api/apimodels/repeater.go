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

package apimodels

import (
	"time"

	"github.com/USA-RedDragon/DMRHub/internal/db/models"
)

// The kinds of device that an enrollment adds. DMRHub infers the kind from
// the ID when the request leaves it out, but an explicit kind is the only
// unambiguous answer for a 7-digit ID, which can be either.
const (
	RepeaterKindRepeater = "repeater"
	RepeaterKindHotspot  = "hotspot"
)

// RepeaterPost enrolls a repeater. Owner is the user ID of the owner; 0 is
// the requester. Only an admin can set another user. Kind is "repeater" or
// "hotspot" and is optional; when it is empty DMRHub classifies the ID.
type RepeaterPost struct {
	RadioID         uint   `json:"id" binding:"required"`
	Type            string `json:"type"`
	Kind            string `json:"kind,omitempty"`
	SimplexRepeater bool   `json:"simplex_repeater"`
	Owner           uint   `json:"owner,omitempty"`
}

// RepeaterAuthKeyPost changes the IPSC auth key of a repeater. Mode is
// "keep" (the default), "manual" with Key, or "generate". A stored key is
// never returned.
type RepeaterAuthKeyPost struct {
	Mode string `json:"mode" binding:"required"`
	Key  string `json:"key,omitempty"`
}

// The modes of RepeaterAuthKeyPost.
const (
	AuthKeyModeKeep     = "keep"
	AuthKeyModeManual   = "manual"
	AuthKeyModeGenerate = "generate"
)

// RepeaterAuthKeyResponse is the answer to a change of the auth key. Key is
// set only when DMRHub generated the key, so that the operator can program
// the repeater once; a manual key is never echoed back and a stored key is
// never returned at all.
type RepeaterAuthKeyResponse struct {
	Changed   bool      `json:"changed"`
	RotatedAt time.Time `json:"rotated_at,omitempty"`
	Key       string    `json:"key,omitempty"`
}

// RepeaterOwnerPost is the owner that an admin assigns to a repeater with
// no owner.
type RepeaterOwnerPost struct {
	Owner uint `json:"owner" binding:"required"`
}

type RepeaterTalkgroupsPost struct {
	TS1StaticTalkgroups []models.Talkgroup `json:"ts1_static_talkgroups"`
	TS2StaticTalkgroups []models.Talkgroup `json:"ts2_static_talkgroups"`
	TS1DynamicTalkgroup models.Talkgroup   `json:"ts1_dynamic_talkgroup"`
	TS2DynamicTalkgroup models.Talkgroup   `json:"ts2_dynamic_talkgroup"`
}

type RepeaterPatch struct {
	SimplexRepeater *bool `json:"simplex_repeater"`
	// Trusted lets the hub route private traffic to a radio from where this
	// repeater last heard it, whoever owns the radio. Only an admin may set
	// it.
	Trusted *bool `json:"trusted"`
	// TS1Codec and TS2Codec set the codec of each timeslot: "auto",
	// "codec2" or "ambe".
	TS1Codec *string `json:"ts1_codec"`
	TS2Codec *string `json:"ts2_codec"`
	// ColorCode and Slots are the on-air settings of the repeater, 0 to 15
	// and 0 to 4. They start empty for an internally allocated ID, which
	// RadioID.net does not list, so an owner or an admin enters them.
	ColorCode *uint8 `json:"color_code"`
	Slots     *uint8 `json:"slots"`
	// RXFrequency, TXFrequency (Hz), TXPower (W) and Height (m) are the
	// radio details of an IPSC repeater. IPSC does not report them, so an
	// owner or an admin enters them as for the color code and the slots.
	RXFrequency *uint   `json:"rx_frequency"`
	TXFrequency *uint   `json:"tx_frequency"`
	TXPower     *uint8  `json:"tx_power"`
	Height      *uint16 `json:"height"`
}

// RepeaterPrivacyKey is one Enhanced Privacy key of a repeater as the API
// exposes it. It never carries the key value: only the name, the key ID and
// whether a value is stored.
type RepeaterPrivacyKey struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	KeyID  uint8  `json:"key_id"`
	HasKey bool   `json:"has_key"`
}

// RepeaterPrivacyKeyPut is one entry of a replacement key list. An empty Key
// keeps the value already stored for that key ID, so that an operator can
// rename a key without re-entering the secret; Key is the only place a value
// is ever accepted.
type RepeaterPrivacyKeyPut struct {
	Name  string `json:"name"`
	KeyID uint8  `json:"key_id"`
	Key   string `json:"key,omitempty"`
}

// RepeaterPrivacyKeysPut replaces the whole key list of a repeater.
type RepeaterPrivacyKeysPut struct {
	Keys []RepeaterPrivacyKeyPut `json:"keys"`
}

// RepeaterRotatePasswordResponse is the answer to a rotation of the password
// of a repeater: the new password, or the new auth key of an IPSC
// repeater, and when the old one stopped working.
type RepeaterRotatePasswordResponse struct {
	Password  string    `json:"password"`
	RotatedAt time.Time `json:"rotated_at"`
}

// The talkgroup modes of RepeaterRules.
const (
	TalkgroupModeOff   = "off"
	TalkgroupModeBlock = "block"
	TalkgroupModeAllow = "allow"
)

// TalkgroupRef is a talkgroup inside another model: its ID and name only.
type TalkgroupRef struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// RepeaterRules are the routing rules of a repeater. TS1Users and TS2Users
// list the only users whose radios a locked slot carries; an empty list
// leaves the slot open. TalkgroupMode is off, block (the repeater carries
// no traffic of Talkgroups) or allow (it carries only Talkgroups).
type RepeaterRules struct {
	TS1Users      []models.UserRef `json:"ts1_users"`
	TS2Users      []models.UserRef `json:"ts2_users"`
	TalkgroupMode string           `json:"talkgroup_mode"`
	Talkgroups    []TalkgroupRef   `json:"talkgroups"`
}

// RepeaterRulesPatch changes the routing rules of a repeater. A field that
// is left out keeps its value. Talkgroups goes with TalkgroupMode.
type RepeaterRulesPatch struct {
	TS1Users      *[]uint `json:"ts1_users"`
	TS2Users      *[]uint `json:"ts2_users"`
	TalkgroupMode *string `json:"talkgroup_mode"`
	Talkgroups    *[]uint `json:"talkgroups"`
}
