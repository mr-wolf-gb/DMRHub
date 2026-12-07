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
  <div class="enroll-panel">
    <TestedPill tested text="DroidStar becf1de (Android)" />
    <h3>{{ t('text.1AddDmrhubOnTheHostsTab') }}</h3>
    <p>{{ t('text.openThe') }} <b>{{ t('text.hosts') }}</b> {{ t('text.tabAndTypeThisLineInTheText') }}</p>
    <CodeBlock :title="t('text.hostsTab')" :segments="hostLine" />
    <h3>{{ t('text.2SetTheDmrFields') }}</h3>
    <StepTable
      :head="['Tab', 'Field', 'Value']"
      :rows="[
        ['Settings', 'Callsign', val(values.callsign)],
        ['Settings', 'DMRID', val(values.ownerId)],
        ['Settings', 'ESSID', val(values.essid)],
        ['Settings', 'DMR+ Opts', val('TS1=91;TS2=3100;')],
        ['Main', 'Mode', 'DMR'],
        ['Main', 'Host', val('DMRHub')],
        ['Main', 'TGID', val('3100')],
      ]"
    />
    <h3>{{ t('text.3Connect') }}</h3>
    <p>
      {{ t('text.onThe') }} <b>{{ t('text.main') }}</b> {{ t('text.tabTap') }} <b>Connect</b>. To test, set <b>{{ t('text.tgid') }}</b> to <code>9990</code>, tap <b>TX</b>, talk,
      and tap <b>TX</b> {{ t('text.againTheParrotPlaysYourCallBack') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { computed } from 'vue';
import { snippet, val, type ConnectValues } from '@/lib/enroll';
import CodeBlock from './CodeBlock.vue';
import StepTable from './StepTable.vue';
import TestedPill from './TestedPill.vue';

const { t } = useI18n();

const props = defineProps<{ values: ConnectValues }>();

const hostLine = computed(() => {
  const v = props.values;
  return snippet`DMR ${'DMRHub'} ${v.host} ${v.port} ${v.password}`;
});
</script>
