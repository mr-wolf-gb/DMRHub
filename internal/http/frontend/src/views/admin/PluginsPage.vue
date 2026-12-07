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
  <div class="flex flex-col gap-6">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="flex flex-col gap-1.5">
        <h1 class="text-2xl font-semibold">{{ t('text.plugins') }}</h1>
        <p class="text-sm text-muted-foreground">
          {{ t('text.programsThatAnswerTheCallsToTheirOwn') }}
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        <ShadButton as-child>
          <RouterLink to="/admin/plugins/upload" data-test="upload-plugin">{{ t('text.uploadAPlugin') }}</RouterLink>
        </ShadButton>
        <ShadButton as-child variant="outline">
          <RouterLink to="/admin/plugins/new" data-test="add-plugin">{{ t('text.addAnExternalPlugin') }}</RouterLink>
        </ShadButton>
      </div>
    </div>

    <p v-if="state === 'error'" class="text-sm text-destructive">{{ t('text.couldNotLoadThePlugins') }}</p>

    <ul v-else-if="state === 'ready'" class="flex flex-col rounded-xl border sm:hidden" data-test="plugins-stacked">
      <li v-if="plugins.length === 0" class="px-4 py-6 text-sm text-muted-foreground">{{ t('text.noPluginsYet') }}</li>
      <li v-for="p in plugins" :key="p.id" class="flex items-start justify-between gap-3 border-b px-4 py-3 last:border-b-0">
        <div class="flex min-w-0 flex-col gap-0.5 text-sm">
          <b class="font-semibold">{{ p.name }}</b>
          <span><PluginBadge :kind="p.kind" /> <span v-if="p.version" class="font-mono">{{ p.version }}</span></span>
          <span>{{ formatRanges(p.ranges) }}</span>
          <span class="text-muted-foreground">{{ t('text.statusPNowPCallsTodayToday', { p1: status(p, now), p2: p.calls_today }) }}</span>
        </div>
        <RouterLink :to="`/admin/plugins/${p.id}`" class="text-sm text-primary underline-offset-4 hover:underline">{{ t('text.edit') }}</RouterLink>
      </li>
    </ul>

    <div v-if="state === 'ready'" class="hidden overflow-x-auto rounded-xl border sm:block">
      <table class="w-full border-collapse text-sm">
        <thead>
          <tr class="bg-muted/50 text-left text-muted-foreground">
            <th class="px-4 py-3 font-medium">{{ t('text.name') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('text.runs') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('text.version') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('text.ids') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('text.status') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('text.callsToday') }}</th>
            <th class="px-4 py-3 font-medium"><span class="sr-only">{{ t('text.actions') }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="plugins.length === 0">
            <td colspan="7" class="px-4 py-6 text-muted-foreground" data-test="no-plugins">{{ t('text.noPluginsYet') }}</td>
          </tr>
          <tr v-for="p in plugins" :key="p.id" class="border-t" :data-test="`plugin-${p.id}`">
            <td class="px-4 py-3.5 font-semibold">{{ p.name }}</td>
            <td class="px-4 py-3.5"><PluginBadge :kind="p.kind" /></td>
            <td class="px-4 py-3.5 font-mono">{{ p.version }}</td>
            <td class="px-4 py-3.5">{{ formatRanges(p.ranges) }}</td>
            <td class="px-4 py-3.5" :class="{ 'text-muted-foreground': !p.enabled }">
              <span class="inline-flex items-center gap-2" :data-test="`status-${p.id}`" :data-tone="statusTone(p, now)">
                <span v-if="p.enabled" aria-hidden="true" class="h-2 w-2 rounded-full" :class="dotClass(statusTone(p, now))" />
                {{ status(p, now) }}
              </span>
            </td>
            <td class="px-4 py-3.5 tabular-nums">{{ p.calls_today }}</td>
            <td class="px-4 py-3.5 text-right">
              <RouterLink :to="`/admin/plugins/${p.id}`" class="text-primary underline-offset-4 hover:underline">{{ t('text.edit') }}</RouterLink>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { onMounted, onUnmounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { useHead } from '@unhead/vue';

import { Button as ShadButton } from '@/components/ui/button';
import PluginBadge from '@/components/PluginBadge.vue';
import { formatRanges, listPlugins, status, statusTone, type AdminPlugin } from '@/services/plugins';

const { t } = useI18n();

useHead({ title: 'Plugins' });

const state = ref<'loading' | 'ready' | 'error'>('loading');
const plugins = ref<AdminPlugin[]>([]);
const now = ref(Date.now());
let timer: ReturnType<typeof setInterval> | null = null;
let clock: ReturnType<typeof setInterval> | null = null;

const dotClass = (tone: ReturnType<typeof statusTone>) => {
  switch (tone) {
    case 'ok':
      return 'bg-green-600';
    case 'info':
      return 'bg-blue-600';
    case 'bad':
      return 'bg-red-600';
    case 'warn':
      return 'bg-yellow-500';
    default:
      return 'border-2 border-zinc-400';
  }
};

const load = async () => {
  try {
    const list = await listPlugins();
    plugins.value = list.plugins;
    now.value = Date.now();
    state.value = 'ready';
  } catch {
    state.value = 'error';
  }
};

onMounted(() => {
  void load();
  timer = setInterval(() => void load(), 30000);
  clock = setInterval(() => {
    now.value = Date.now();
  }, 1000);
});

onUnmounted(() => {
  if (timer !== null) {
    clearInterval(timer);
  }
  if (clock !== null) {
    clearInterval(clock);
  }
});
</script>
