<!--
  SPDX-License-Identifier: AGPL-3.0-or-later
  DMRHub - Run a DMR network server in a single binary
  Copyright (C) 2023-2026 Jacob McSwain

  This program is free software: you can redistribute it and/or modify
  it under the terms of the GNU Affero General Public License as published by
  the Free Software Foundation, either version 3 of the License, or
  (at your option) any later version.

  This program is distributed in the hope that it will be useful,
  but WITHOUT ANY WARRANTY; without even the implied warranty of
  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
  GNU Affero General Public License for more details.

  You should have received a copy of the GNU Affero General Public License
  along with this program.  If not, see <https://www.gnu.org/licenses/>.

  The source code is available at <https://github.com/USA-RedDragon/DMRHub>
-->

<template>
  <select
    :value="locale"
    class="language-select"
    :aria-label="t('app.language.label')"
    data-test="language-select"
    @change="change"
  >
    <option v-for="option in options" :key="option.value" :value="option.value">
      {{ option.label }}
    </option>
  </select>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';

import { isLocale } from '@/lib/i18n/locale';
import { localeOptions, setLocale } from '@/lib/i18n';

const options = localeOptions();
const { locale, t } = useI18n();

const change = (event: Event): void => {
  const value = (event.target as HTMLSelectElement).value;
  if (isLocale(value)) {
    setLocale(value);
  }
};
</script>

<style scoped>
.language-select {
  height: 2rem;
  max-width: 9rem;
  border: 1px solid var(--border);
  border-radius: 0.375rem;
  background: var(--background);
  color: var(--foreground);
  padding: 0 0.5rem;
  font-size: 0.875rem;
}

.language-select:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}
</style>
