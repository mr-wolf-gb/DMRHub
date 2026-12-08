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

package apimodels

// Error codes let a client render a localized message. A code is a stable
// contract: rewording the English message never changes it. The frontend
// looks a code up under `apiErrors.<code>` in its catalogs and only falls
// back to the message when the code is unknown.
const (
	CodeInvalidJSON = "common.invalidJson"

	CodeRepeaterNotFound         = "repeaters.notFound"
	CodeRepeaterInvalidID        = "repeaters.invalidID"
	CodeRepeaterInvalidType      = "repeaters.invalidType"
	CodeRepeaterIPSCDisabled     = "repeaters.ipscDisabled"
	CodeRepeaterAuthKeySignIn    = "repeaters.authKey.signIn"
	CodeRepeaterAuthKeyNotIPSC   = "repeaters.authKey.notIPSC"
	CodeRepeaterAuthKeyBadMode   = "repeaters.authKey.badMode"
	CodeRepeaterAuthKeyInvalid   = "repeaters.authKey.invalid"
	CodeRepeaterRotateSignIn     = "repeaters.rotate.signIn"
	CodeRepeaterRotateNoPassword = "repeaters.rotate.noPassword"

	CodeRepeaterEnrollOtherUser = "repeaters.enroll.otherUser"
	CodeRepeaterEnrollQuota     = "repeaters.enroll.quota"
	CodeRepeaterEnrollInvalidID = "repeaters.enroll.invalidID"
	CodeRepeaterEnrollHotspotID = "repeaters.enroll.hotspotID"
	CodeRepeaterEnrollCallsign  = "repeaters.enroll.callsign"
	CodeRepeaterEnrollColorCode = "repeaters.enroll.colorCode"

	CodeLoginIdentifierRequired = "auth.login.identifierRequired"
	CodeLoginBlankPassword      = "auth.login.blankPassword"
	CodeLoginBlocked            = "auth.login.blocked"
	CodeLoginSuspended          = "auth.login.suspended"
	CodeLoginNotApproved        = "auth.login.notApproved"
	CodeLoginFailed             = "auth.login.failed"

	CodeRadioIDInvalid       = "radioIDs.invalid"
	CodeRadioIDAlreadyListed = "radioIDs.alreadyListed"
	CodeRadioIDOtherUser     = "radioIDs.otherUser"
	CodeRadioIDNotUnderUser  = "radioIDs.notUnderCallsign"
	CodeRadioIDAccountID     = "radioIDs.accountID"
	CodeRadioIDNotFound      = "radioIDs.notFound"
)

// Error is the body of an API error response. Code and Params are omitted for
// errors that have no client-facing localization yet, so existing clients
// keep working with Error alone.
type Error struct {
	Error  string            `json:"error"`
	Code   string            `json:"code,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

// NewError builds an error body with a stable code. params may be nil.
func NewError(code, message string, params map[string]string) Error {
	return Error{Error: message, Code: code, Params: params}
}
