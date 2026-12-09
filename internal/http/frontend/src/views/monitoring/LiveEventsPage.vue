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
  <div class="flex flex-col gap-6" data-test="live-events">
    <div class="flex flex-col gap-1.5">
      <div class="flex flex-wrap items-center gap-3">
        <h1 class="text-2xl font-semibold">{{ t('text.liveEvents') }}</h1>
        <span v-if="paused" class="rounded-md border px-2 py-0.5 text-xs font-medium text-muted-foreground" data-test="paused-badge">
          {{ t('text.paused') }}
        </span>
      </div>
      <p class="max-w-3xl text-sm text-muted-foreground">{{ t('text.liveEventsDescription') }}</p>
    </div>

    <Card v-if="state === 'denied'" data-test="events-denied">
      <CardHeader>
        <CardTitle>{{ t('text.monitoring') }}</CardTitle>
      </CardHeader>
      <CardContent>
        <p class="text-sm text-destructive">{{ t('text.youNeedAdminAccessToSeeEvents') }}</p>
      </CardContent>
    </Card>

    <Card v-else-if="state === 'loading'" data-test="events-loading">
      <CardHeader>
        <CardTitle>{{ t('text.liveEvents') }}</CardTitle>
      </CardHeader>
      <CardContent>
        <p class="text-sm text-muted-foreground">{{ t('text.loading') }}</p>
      </CardContent>
    </Card>

    <Card v-else-if="state === 'error'" data-test="events-error">
      <CardHeader>
        <CardTitle>{{ t('text.liveEvents') }}</CardTitle>
      </CardHeader>
      <CardContent class="flex flex-col gap-4">
        <p class="text-sm text-destructive">{{ error || t('text.couldNotLoadEvents') }}</p>
        <div>
          <ShadButton size="sm" @click="retry">{{ t('text.tryAgain') }}</ShadButton>
        </div>
      </CardContent>
    </Card>

    <template v-else>
      <Card>
        <CardContent class="flex flex-col gap-4 pt-6">
          <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
            <label class="flex flex-col gap-1.5 text-sm">
              <span class="font-medium">{{ t('text.minimumSeverity') }}</span>
              <select v-model="filters.severity" class="h-10 rounded-md border bg-background px-3 text-sm" data-test="filter-severity">
                <option value="">{{ t('text.all') }}</option>
                <option v-for="s in SEVERITIES" :key="s" :value="s">{{ s }}</option>
              </select>
            </label>
            <label class="flex flex-col gap-1.5 text-sm">
              <span class="font-medium">{{ t('text.category') }}</span>
              <select v-model="filters.category" class="h-10 rounded-md border bg-background px-3 text-sm" data-test="filter-category">
                <option value="">{{ t('text.all') }}</option>
                <option v-for="c in CATEGORIES" :key="c" :value="c">{{ c }}</option>
              </select>
            </label>
            <label class="flex flex-col gap-1.5 text-sm">
              <span class="font-medium">{{ t('text.protocol') }}</span>
              <select v-model="filters.protocol" class="h-10 rounded-md border bg-background px-3 text-sm" data-test="filter-protocol">
                <option value="">{{ t('text.all') }}</option>
                <option v-for="p in PROTOCOLS" :key="p" :value="p">{{ p }}</option>
              </select>
            </label>
            <label class="flex flex-col gap-1.5 text-sm">
              <span class="font-medium">{{ t('text.result') }}</span>
              <select v-model="filters.result" class="h-10 rounded-md border bg-background px-3 text-sm" data-test="filter-result">
                <option value="">{{ t('text.all') }}</option>
                <option v-for="r in RESULTS" :key="r" :value="r">{{ r }}</option>
              </select>
            </label>
          </div>
          <div class="flex flex-wrap items-end gap-3">
            <label class="flex min-w-56 grow flex-col gap-1.5 text-sm">
              <span class="font-medium">{{ t('text.search') }}</span>
              <input
                v-model="filters.q"
                type="search"
                class="h-10 rounded-md border bg-background px-3 text-sm"
                :placeholder="t('text.search')"
                data-test="filter-search"
              />
            </label>
            <ShadButton variant="secondary" size="sm" data-test="pause" @click="togglePause">
              {{ paused ? t('text.resume') : t('text.pause') }}
            </ShadButton>
            <ShadButton variant="secondary" size="sm" data-test="clear" @click="clearStream">
              {{ t('text.clearStream') }}
            </ShadButton>
            <ShadButton variant="secondary" size="sm" data-test="export-csv" @click="download('csv')">
              {{ t('text.exportCsv') }}
            </ShadButton>
            <ShadButton variant="secondary" size="sm" data-test="export-json" @click="download('json')">
              {{ t('text.exportJson') }}
            </ShadButton>
          </div>

          <div class="flex flex-wrap items-center gap-2 text-xs" data-test="severity-counts">
            <span
              v-for="s in SEVERITIES"
              :key="s"
              class="rounded-md border px-2 py-1 font-medium"
              :class="severityClass(s)"
              :data-test="`count-${s}`"
            >
              {{ s }} {{ counts[s] ?? 0 }}
            </span>
            <span class="text-muted-foreground">{{ t('text.showingEvents', { p1: events.length, p2: matched }) }}</span>
            <span v-if="evicted > 0" class="text-muted-foreground">{{ t('text.olderEventsLeftTheBuffer', { p1: evicted }) }}</span>
          </div>

          <p v-if="paused" class="text-sm text-muted-foreground" data-test="paused-hint">{{ t('text.pausedHint') }}</p>
          <p v-if="error" class="text-sm text-destructive" data-test="events-inline-error">{{ error }}</p>
        </CardContent>
      </Card>

      <Card>
        <CardContent class="p-0">
          <div v-if="events.length === 0" class="p-6 text-sm text-muted-foreground" data-test="events-empty">
            {{ emptyText }}
          </div>
          <div v-else class="overflow-x-auto">
            <table class="w-full text-left text-sm">
              <thead class="border-b text-xs uppercase text-muted-foreground">
                <tr>
                  <th class="whitespace-nowrap px-3 py-2 font-medium">{{ t('text.time') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.severity') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.category') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.protocol') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.eventType') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.device') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.result') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.detail') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('text.source') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="ev in events" :key="ev.id" class="border-b align-top last:border-b-0" data-test="event-row">
                  <td class="whitespace-nowrap px-3 py-2 text-muted-foreground">
                    <RelativeTimestamp :time="ev.timestamp" />
                  </td>
                  <td class="px-3 py-2">
                    <span class="rounded-md border px-1.5 py-0.5 text-xs font-medium" :class="severityClass(ev.severity)">
                      {{ ev.severity }}
                    </span>
                  </td>
                  <td class="px-3 py-2">{{ ev.category }}</td>
                  <td class="px-3 py-2">{{ ev.protocol }}</td>
                  <td class="px-3 py-2 font-mono text-xs">{{ ev.type }}</td>
                  <td class="whitespace-nowrap px-3 py-2">{{ deviceOf(ev) }}</td>
                  <td class="px-3 py-2">{{ ev.result ?? '' }}</td>
                  <td class="px-3 py-2">{{ summaryOf(ev) }}</td>
                  <td class="whitespace-nowrap px-3 py-2 text-muted-foreground">{{ ev.source_ip ?? '' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </template>
  </div>
</template>

<script setup lang="ts">
import { translate as tr } from '@/lib/i18n';
import { useI18n } from 'vue-i18n';
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useHead } from '@unhead/vue';

import RelativeTimestamp from '@/components/RelativeTimestamp.vue';
import { Button as ShadButton } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import {
  CATEGORIES,
  PROTOCOLS,
  RESULTS,
  SEVERITIES,
  deviceOf,
  emptyFilters,
  exportMonitoringEvents,
  getMonitoringEvents,
  mergeEvents,
  summaryOf,
  type EventFilters,
  type ExportFormat,
  type MonitorEvent,
} from '@/services/monitoring';
import { errorStatus, errorText } from '@/services/settings';

const { t } = useI18n();

useHead({
  title: tr('text.liveEvents'),
  titleTemplate: 'Admin | %s | ' + (localStorage.getItem('title') || 'DMRHub'),
});

const POLL_MS = 2000;
const FILTER_DEBOUNCE_MS = 250;

const state = ref<'loading' | 'ready' | 'denied' | 'error'>('loading');
const filters = reactive<EventFilters>(emptyFilters());
const events = ref<MonitorEvent[]>([]);
const counts = ref<Record<string, number>>({});
const matched = ref(0);
const evicted = ref(0);
const paused = ref(false);
const cleared = ref(false);
const error = ref('');
// since hides the events by which a cleared stream was cleared, so polling
// shows only what happens after. Filters reset it to see their older matches.
const since = ref('');

let alive = true;
let request = 0;
let timer: ReturnType<typeof setTimeout> | null = null;
let debounce: ReturnType<typeof setTimeout> | null = null;

const hasFilters = computed(() => Object.values(filters).some((v) => v !== ''));

const emptyText = computed(() => {
  if (cleared.value) {
    return tr('text.clearedHint');
  }
  return hasFilters.value ? tr('text.noEventsMatchTheseFilters') : tr('text.noEventsYet');
});

const severityClass = (severity: string) => {
  switch (severity) {
    case 'CRITICAL':
    case 'ERROR':
      return 'border-destructive/40 bg-destructive/10 text-destructive';
    case 'WARNING':
      return 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400';
    case 'NOTICE':
      return 'border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-400';
    case 'DEBUG':
      return 'text-muted-foreground';
    default:
      return 'border-border';
  }
};

async function fetchEvents(replace = false) {
  const mine = ++request;
  try {
    const list = await getMonitoringEvents({ ...filters }, 200, since.value);
    if (!alive || mine !== request || paused.value) {
      return;
    }
    events.value = replace ? mergeEvents([], list.events) : mergeEvents(events.value, list.events);
    counts.value = list.counts;
    matched.value = list.matched;
    evicted.value = list.evicted;
    error.value = '';
    state.value = 'ready';
    if (list.events.length > 0) {
      cleared.value = false;
    }
  } catch (err) {
    if (!alive || mine !== request) {
      return;
    }
    if (errorStatus(err) === 403) {
      state.value = 'denied';
      stopTimer();
      return;
    }
    error.value = errorText(err, tr('text.couldNotLoadEvents'));
    if (state.value === 'loading') {
      state.value = 'error';
    }
  }
}

function stopTimer() {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
}

function schedule() {
  stopTimer();
  if (!alive || paused.value) {
    return;
  }
  timer = setTimeout(async () => {
    await fetchEvents();
    schedule();
  }, POLL_MS);
}

async function pollNow(replace = false) {
  await fetchEvents(replace);
  schedule();
}

function togglePause() {
  paused.value = !paused.value;
  if (paused.value) {
    stopTimer();
    return;
  }
  void pollNow();
}

function clearStream() {
  events.value = [];
  cleared.value = true;
  since.value = new Date().toISOString();
}

function retry() {
  state.value = 'loading';
  error.value = '';
  void pollNow(true);
}

async function download(format: ExportFormat) {
  try {
    const blob = await exportMonitoringEvents({ ...filters }, format, since.value);
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `dmrhub-monitoring.${format}`;
    link.click();
    URL.revokeObjectURL(url);
    error.value = '';
  } catch (err) {
    error.value = errorText(err, tr('text.couldNotLoadEvents'));
  }
}

watch(filters, () => {
  if (debounce !== null) {
    clearTimeout(debounce);
  }
  debounce = setTimeout(() => {
    since.value = '';
    void pollNow(true);
  }, FILTER_DEBOUNCE_MS);
});

onMounted(() => {
  void pollNow(true);
});

onUnmounted(() => {
  alive = false;
  stopTimer();
  if (debounce !== null) {
    clearTimeout(debounce);
  }
});
</script>
