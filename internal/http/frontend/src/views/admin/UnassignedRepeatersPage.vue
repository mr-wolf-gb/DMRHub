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
  <div class="flex flex-col gap-4">
    <h1>{{ t('text.unassignedRepeaters') }}</h1>
    <p v-if="message" class="text-sm text-green-600 dark:text-green-500" data-test="unassigned-ok">{{ message }}</p>
    <p v-if="error" class="text-sm text-destructive" data-test="unassigned-error">{{ error }}</p>
    <p v-if="loadError" class="text-sm text-destructive">{{ loadError }}</p>
    <Card v-else-if="loaded" class="py-2">
      <p v-if="repeaters.length === 0" class="px-6 py-5 text-center text-muted-foreground" data-test="unassigned-empty">
        {{ t('text.noUnassignedRepeaters') }}
      </p>
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead>ID</TableHead>
            <TableHead class="hidden sm:table-cell">{{ t('text.kind') }}</TableHead>
            <TableHead>{{ t('text.callsign') }}</TableHead>
            <TableHead class="hidden md:table-cell">{{ t('text.frequencies') }}</TableHead>
            <TableHead class="hidden md:table-cell">{{ t('text.colorCode2') }}</TableHead>
            <TableHead class="hidden sm:table-cell">{{ t('text.connected2') }}</TableHead>
            <TableHead class="hidden lg:table-cell">{{ t('text.made') }}</TableHead>
            <TableHead><span class="sr-only">{{ t('text.actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="r in repeaters" :key="r.id" data-test="unassigned-row">
            <TableCell class="font-mono tabular-nums">{{ r.id }}</TableCell>
            <TableCell class="hidden sm:table-cell">{{ kindLabel(r) }}</TableCell>
            <TableCell>
              <span v-if="r.callsign" class="font-mono">{{ r.callsign }}</span>
              <span v-else class="text-muted-foreground">{{ t('text.none') }}</span>
            </TableCell>
            <TableCell class="hidden font-mono tabular-nums md:table-cell">{{ frequencyLabel(r) }}</TableCell>
            <TableCell class="hidden font-mono tabular-nums md:table-cell">{{ r.color_code }}</TableCell>
            <TableCell class="hidden text-muted-foreground sm:table-cell">
              <RelativeTimestamp v-if="seen(r.connected_time)" :time="r.connected_time" />
              <span v-else>{{ t('text.never') }}</span>
            </TableCell>
            <TableCell class="hidden text-muted-foreground lg:table-cell">{{ shortDate(r.created_at) }}</TableCell>
            <TableCell class="text-right">
              <ShadButton size="sm" type="button" data-test="unassigned-assign" @click="ask(r)">{{ t('text.assignOwner') }}</ShadButton>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Card>
    <div v-if="total > pageSize" class="flex justify-end gap-2">
      <ShadButton variant="outline" size="sm" type="button" :disabled="page <= 1" @click="load(page - 1)">
        {{ t('text.previous') }}
      </ShadButton>
      <ShadButton variant="outline" size="sm" type="button" :disabled="page * pageSize >= total" @click="load(page + 1)">
        {{ t('text.next') }}
      </ShadButton>
    </div>

    <Dialog :open="assigning !== null" @update:open="(open: boolean) => { if (!open) assigning = null; }">
      <DialogContent v-if="assigning" data-test="unassigned-dialog">
        <DialogTitle>{{ t('text.assignAnOwnerToRepeaterAssigningId', { p1: assigning.id }) }}</DialogTitle>
        <DialogDescription class="sr-only">{{ t('text.pickTheOwner') }}</DialogDescription>
        <UserPicker v-model="picked" :users="users" :label="t('text.owner')" test-prefix="unassigned" />
        <div class="flex flex-wrap justify-end gap-2">
          <ShadButton variant="outline" type="button" @click="assigning = null">{{ t('text.cancel') }}</ShadButton>
          <ShadButton type="button" :disabled="busy || picked === null" data-test="unassigned-confirm" @click="assign">
            {{ t('text.assignOwner') }}
          </ShadButton>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>

<script setup lang="ts">
import { translate as tr } from '@/lib/i18n';
import { useI18n } from 'vue-i18n';
import { onMounted, ref } from 'vue';
import { useHead } from '@unhead/vue';
import { format } from 'date-fns';
import RelativeTimestamp from '@/components/RelativeTimestamp.vue';
import UserPicker from '@/components/users/UserPicker.vue';
import { Button as ShadButton } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { getAssignableUsers, type PickableUser } from '@/services/accounts';
import {
  assignRepeaterOwner,
  frequencyLabel,
  getUnassignedRepeaters,
  kindLabel,
  type UnassignedRepeater,
} from '@/services/repeater';
import { errorText } from '@/services/settings';
import { useAdminStore } from '@/store';

const { t } = useI18n();

useHead({ title: tr('text.unassignedRepeaters') });

const adminStore = useAdminStore();
const pageSize = 100;
const repeaters = ref<UnassignedRepeater[]>([]);
const total = ref(0);
const page = ref(1);
const loaded = ref(false);
const loadError = ref('');
const users = ref<PickableUser[]>([]);
const assigning = ref<UnassignedRepeater | null>(null);
const picked = ref<number | null>(null);
const busy = ref(false);
const message = ref('');
const error = ref('');

const shortDate = (value: string) => format(new Date(value), 'MMM d, yyyy');
const seen = (value: string) => !!value && new Date(value).getUTCFullYear() > 1;

const load = async (to = 1) => {
  try {
    const list = await getUnassignedRepeaters(to, pageSize);
    repeaters.value = list.repeaters;
    total.value = list.total;
    page.value = to;
    adminStore.unassignedRepeaters = list.total;
    loadError.value = '';
  } catch (err) {
    loadError.value = errorText(err, tr('text.couldNotLoadTheUnassignedRepeaters'));
  } finally {
    loaded.value = true;
  }
};

const loadUsers = async () => {
  try {
    users.value = await getAssignableUsers();
  } catch (err) {
    error.value = errorText(err, tr('text.couldNotLoadTheUsers'));
  }
};

const ask = (r: UnassignedRepeater) => {
  message.value = '';
  error.value = '';
  picked.value = null;
  assigning.value = r;
  if (users.value.length === 0) {
    void loadUsers();
  }
};

const assign = async () => {
  const r = assigning.value;
  const owner = users.value.find((u) => u.id === picked.value);
  if (!r || !owner) {
    return;
  }
  busy.value = true;
  try {
    await assignRepeaterOwner(r.id, owner.id);
    message.value = `${owner.callsign} now owns repeater ${r.id}.`;
  } catch (err) {
    error.value = errorText(err, `Could not assign the owner of ${r.id}.`);
  } finally {
    assigning.value = null;
    busy.value = false;
    await load(page.value);
  }
};

onMounted(() => load());
</script>
