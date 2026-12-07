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
  along with this program. If not, see <https://www.gnu.org/licenses/>.

  The source code is available at <https://github.com/USA-RedDragon/DMRHub>
-->

<template>
  <div class="footer">
    <I18nT keypath="app.footer.openSource" tag="p">
      <template #source>
        <a href="https://github.com/USA-RedDragon/DMRHub" target="_blank">{{ t('app.footer.source') }}</a>
      </template>
    </I18nT>
    <p>{{ t('app.footer.copyright', { year }) }}</p>
    <p id="version">{{ t('app.footer.version', { version }) }}</p>
    <ModeToggle compact />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { I18nT, useI18n } from 'vue-i18n';
import API from '@/services/API';
import ModeToggle from './ModeToggle.vue';

const year = new Date().getFullYear();
const version = ref('');
const { t } = useI18n();

onMounted(() => {
  API.get('/version')
    .then((response) => {
      version.value = response.data;
    })
    .catch((error) => {
      console.log(error);
    });
});
</script>

<style scoped>
.footer {
  text-align: center;
  display: block;
  padding: 1em;
  padding-bottom: 1.5em;
  margin-bottom: 0;
  font-size: 0.8em;
}

.footer p#version {
  font-size: 0.8em;
  margin-top: 0;
  color: #666;
}
</style>
