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
  <div class="flex flex-col gap-6">
    <div>
      <h1>{{ t('text.dashboard') }}</h1>
      <p class="text-sm text-muted-foreground">{{ t('text.dashboardLead') }}</p>
    </div>

    <p v-if="loadError" class="text-sm text-destructive" data-test="dashboard-error">
      {{ loadError }}
    </p>

    <p
      v-if="loading && stats.length === 0"
      class="text-sm text-muted-foreground"
      data-test="dashboard-loading"
    >
      {{ t('text.loading') }}
    </p>

    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <Card v-for="stat in stats" :key="stat.key" :data-test="`dashboard-stat-${stat.key}`">
        <CardHeader class="pb-2">
          <CardDescription>{{ stat.label }}</CardDescription>
          <CardTitle class="text-3xl tabular-nums" data-test="dashboard-stat-value">
            {{ stat.value }}
          </CardTitle>
        </CardHeader>
        <CardContent>
          <router-link :to="stat.to" class="text-sm underline-offset-4 hover:underline">
            {{ t('text.dashboardSeeAll') }}
          </router-link>
        </CardContent>
      </Card>
    </div>

    <Card>
      <CardHeader class="flex flex-row items-center justify-between gap-2">
        <CardTitle>{{ t('text.dashboardRecentCalls') }}</CardTitle>
        <router-link to="/lastheard" class="text-sm underline-offset-4 hover:underline">
          {{ t('text.dashboardSeeAll') }}
        </router-link>
      </CardHeader>
      <CardContent>
        <p v-if="callsLoading" class="text-sm text-muted-foreground">{{ t('text.loading') }}</p>
        <p v-else-if="callsError" class="text-sm text-destructive" data-test="dashboard-calls-error">
          {{ callsError }}
        </p>
        <p
          v-else-if="calls.length === 0"
          class="text-sm text-muted-foreground"
          data-test="dashboard-calls-empty"
        >
          {{ t('text.dashboardNoCalls') }}
        </p>
        <ul v-else class="divide-y divide-border">
          <li
            v-for="call in calls"
            :key="call.id"
            class="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 text-sm"
            data-test="dashboard-call"
          >
            <RelativeTimestamp :time="call.start_time" :active="call.active" />
            <TransmissionType :call="call" />
            <User :user="call.user" />
            <span class="text-muted-foreground" aria-hidden="true">→</span>
            <span>{{ destinationOf(call) }}</span>
          </li>
        </ul>
      </CardContent>
    </Card>
  </div>
</template>

<script lang="ts">
import { useI18n } from 'vue-i18n';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import RelativeTimestamp from '@/components/RelativeTimestamp.vue';
import TransmissionType from '@/components/TransmissionType.vue';
import User from '@/components/User.vue';
import API from '@/services/API';
import { errorText } from '@/services/settings';
import {
  cleanCalls,
  defaultFilter,
  filterQuery,
  type CallRow,
} from '@/lib/transmissions';
import { useSettingsStore, useUserStore } from '@/store';

type Counts = {
  repeaters: number | null;
  connected: number | null;
  users: number | null;
  talkgroups: number | null;
  peers: number | null;
};

type Stat = { key: string; label: string; value: string; to: string };

/** isConnected reads the connection window that the API sends for a repeater. */
function isConnected(repeater: { connected_time?: string; disconnected_time?: string | null }): boolean {
  const connected = repeater.connected_time;
  if (!connected || new Date(connected).getUTCFullYear() < 2000) {
    return false;
  }
  if (!repeater.disconnected_time) {
    return true;
  }
  return new Date(connected) > new Date(repeater.disconnected_time);
}

export default {
  name: 'DashboardPage',
  components: {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    RelativeTimestamp,
    TransmissionType,
    User,
  },
  setup() {
    const { t } = useI18n();
    return { t };
  },
  head() {
    return { title: this.t('text.dashboard') };
  },
  data() {
    return {
      counts: {
        repeaters: null,
        connected: null,
        users: null,
        talkgroups: null,
        peers: null,
      } as Counts,
      calls: [] as CallRow[],
      started: false,
      loading: false,
      callsLoading: false,
      loadError: '',
      callsError: '',
    };
  },
  computed: {
    isAdmin(): boolean {
      return useUserStore().admin;
    },
    loggedIn(): boolean {
      return useUserStore().loggedIn;
    },
    openBridgeEnabled(): boolean {
      return useSettingsStore().openBridgeEnabled;
    },
    /** userLoaded is true once the shell knows who is asking. */
    userLoaded(): boolean {
      return useUserStore().loaded;
    },
    stats(): Stat[] {
      const stats: Stat[] = [];
      if (this.counts.repeaters !== null) {
        const label = this.isAdmin ? 'text.dashboardRepeaters' : 'text.dashboardMyRepeaters';
        const value =
          this.counts.connected !== null
            ? `${this.counts.connected} / ${this.counts.repeaters}`
            : String(this.counts.repeaters);
        stats.push({
          key: 'repeaters',
          label: this.t(label),
          value,
          to: this.isAdmin ? '/admin/repeaters' : '/repeaters',
        });
      }
      if (this.counts.users !== null) {
        stats.push({
          key: 'users',
          label: this.t('text.dashboardUsers'),
          value: String(this.counts.users),
          to: '/admin/users',
        });
      }
      if (this.counts.talkgroups !== null) {
        const own = this.loggedIn && !this.isAdmin;
        stats.push({
          key: 'talkgroups',
          label: this.t(own ? 'text.dashboardMyTalkgroups' : 'text.dashboardTalkgroups'),
          value: String(this.counts.talkgroups),
          to: this.isAdmin ? '/admin/talkgroups' : '/talkgroups',
        });
      }
      if (this.counts.peers !== null) {
        stats.push({
          key: 'peers',
          label: this.t('text.dashboardPeers'),
          value: String(this.counts.peers),
          to: '/peers',
        });
      }
      return stats;
    },
  },
  mounted() {
    if (this.userLoaded) {
      this.start();
    }
  },
  watch: {
    userLoaded(loaded: boolean) {
      if (loaded) {
        this.start();
      }
    },
    openBridgeEnabled() {
      // The peers card needs the feature flag, which the shell loads too.
      if (this.started) {
        this.load();
      }
    },
  },
  methods: {
    start() {
      if (this.started) {
        return;
      }
      this.started = true;
      this.load();
    },
    destinationOf(call: CallRow): string {
      if (call.is_to_local_group && call.to_local_group) {
        return call.to_local_group.name;
      }
      if (call.is_to_talkgroup) {
        return `TG ${call.destination_id}`;
      }
      if (call.is_to_repeater && call.to_repeater) {
        return call.to_repeater.callsign || String(call.to_repeater.id);
      }
      if (call.is_to_user && call.to_user) {
        return call.to_user.callsign || String(call.to_user.id);
      }
      return call.destination_id ? String(call.destination_id) : '—';
    },
    async load() {
      this.loading = true;
      this.loadError = '';
      const tasks: Promise<void>[] = [];
      const fail = (err: unknown) => {
        this.loadError = errorText(err, this.t('text.dashboardLoadFailed'));
      };

      if (this.isAdmin) {
        tasks.push(
          API.get('/repeaters?limit=none')
            .then((res) => {
              const list: { connected_time?: string; disconnected_time?: string | null }[] =
                res.data.repeaters ?? [];
              this.counts.repeaters = res.data.total ?? list.length;
              this.counts.connected = list.filter((r) => isConnected(r)).length;
            })
            .catch(fail),
        );
        tasks.push(
          API.get('/users?limit=none')
            .then((res) => {
              this.counts.users = res.data.total ?? (res.data.users ?? []).length;
            })
            .catch(fail),
        );
        if (this.openBridgeEnabled) {
          tasks.push(
            API.get('/peers?limit=none')
              .then((res) => {
                this.counts.peers = res.data.total ?? (res.data.peers ?? []).length;
              })
              .catch(fail),
          );
        }
      } else if (this.loggedIn) {
        tasks.push(
          API.get('/repeaters/my?limit=none')
            .then((res) => {
              const list: { connected_time?: string; disconnected_time?: string | null }[] =
                res.data.repeaters ?? [];
              this.counts.repeaters = res.data.total ?? list.length;
              this.counts.connected = list.filter((r) => isConnected(r)).length;
            })
            .catch(fail),
        );
      }

      const talkgroupsPath =
        this.loggedIn && !this.isAdmin ? '/talkgroups/my?limit=none' : '/talkgroups?limit=none';
      tasks.push(
        API.get(talkgroupsPath)
          .then((res) => {
            this.counts.talkgroups = res.data.total ?? (res.data.talkgroups ?? []).length;
          })
          .catch(fail),
      );
      await Promise.all(tasks);
      this.loading = false;
      this.loadCalls();
    },
    loadCalls() {
      this.callsLoading = true;
      this.callsError = '';
      const filter = defaultFilter();
      API.get(`/lastheard?page=1&limit=5&${filterQuery(filter)}`)
        .then((res) => {
          this.calls = cleanCalls(res.data.calls).slice(0, 5);
        })
        .catch((err) => {
          this.callsError = errorText(err, this.t('text.dashboardCallsFailed'));
        })
        .finally(() => {
          this.callsLoading = false;
        });
    },
  },
};
</script>
