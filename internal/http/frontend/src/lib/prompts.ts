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

import type { Option, Read } from '@/lib/setupMenu';
import { translate as tr } from '@/lib/i18n';

/** The voice sets that DMRHub embeds, as internal/prompts/voices holds them. */
export const PROMPT_VOICES: Option[] = [
  { value: 'kitten-mini-luna', label: 'Luna' },
  { value: 'kitten-mini-bruno', label: 'Bruno' },
  { value: 'kitten-mini-hugo', label: 'Hugo' },
  { value: 'kokoro-bm-lewis', label: 'Lewis' },
];

/** A refusal or on-air code reply that the hub speaks, with when it plays. */
export interface SpokenRefusal {
  clip: string;
  when: string;
  text: string;
  /** Reports whether the settings that read gives make the hub play it, when not always. */
  applies?: (read: Read) => boolean;
}

/** The refusals and on-air code replies that the hub speaks, with when each plays. */
export const SPOKEN_REFUSALS: SpokenRefusal[] = [
  { clip: 'talkgroup-not-found', when: tr('text.theTalkgroupDoesNotExist'), text: tr('text.talkgroupNotFound') },
  { clip: 'talkgroup-restricted', when: tr('text.theTalkgroupIsNotOpenToTheRepeater'), text: tr('text.talkgroupRestricted') },
  { clip: 'talkgroup-blocked', when: tr('text.theRepeaterBlocksTheTalkgroup'), text: tr('text.talkgroupBlockedHere') },
  { clip: 'timeslot-reserved', when: tr('text.theTimeslotIsLockedToOtherUsers'), text: tr('text.timeslotReserved') },
  { clip: 'radio-id-not-registered', when: tr('text.theRadioMayNotTransmitOnThisNetwork'), text: tr('text.radioIdNotRegistered') },
  { clip: 'time-out', when: tr('text.theTransmissionRanPastTheLongestOne'), text: tr('text.timeOut') },
  {
    clip: 'channel-busy',
    when: tr('text.anotherCallHeldTheTimeslotWhenTheRadio'),
    text: tr('text.channelBusy'),
    applies: (read) => read('dmr.routing.contention') === 'first',
  },
  { clip: 'code-needed', when: tr('text.theRadioNeedsItsOnAirCode'), text: tr('text.codeNeeded') },
  { clip: 'unlocked', when: tr('text.theOnAirCodeWasRight'), text: tr('text.unlockedPrompt') },
  { clip: 'wrong-code', when: tr('text.theOnAirCodeWasWrong'), text: tr('text.wrongCode') },
];

let playing: HTMLAudioElement | null = null;

/** Plays the WAV file at url, after it stops any prompt that plays. */
export function playPrompt(url: string): Promise<void> {
  playing?.pause();
  playing = new Audio(url);
  return playing.play();
}
