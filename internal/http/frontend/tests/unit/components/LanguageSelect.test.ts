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

import { describe, it, expect, beforeEach } from 'vitest';
import { mount } from '@vue/test-utils';

import LanguageSelect from '@/components/LanguageSelect.vue';
import { i18n, setLocale } from '@/lib/i18n';

describe('LanguageSelect', () => {
  beforeEach(() => {
    setLocale('en');
    localStorage.clear();
    document.documentElement.lang = 'en';
  });

  it('lists English and French by their own names', () => {
    const wrapper = mount(LanguageSelect);
    expect(wrapper.findAll('option').map((option) => option.text())).toEqual(['English', 'Français']);
  });

  it('switches the interface and persists the choice', async () => {
    const wrapper = mount(LanguageSelect);
    await wrapper.get('select').setValue('fr');

    expect(i18n.global.locale.value).toBe('fr');
    expect(localStorage.getItem('locale')).toBe('fr');
    expect(document.documentElement.lang).toBe('fr');
    expect(wrapper.get('select').attributes('aria-label')).toBe('Langue');
  });
});
