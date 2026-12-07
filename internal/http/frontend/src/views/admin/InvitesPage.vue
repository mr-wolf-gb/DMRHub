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
    <div class="flex flex-wrap items-end justify-between gap-2">
      <h1>{{ t('text.invites') }}</h1>
      <ShadButton type="button" :disabled="busy" data-test="invite-new" @click="make">{{ t('text.newInvite') }}</ShadButton>
    </div>
    <p v-if="error" class="text-sm text-destructive" data-test="invite-error">{{ error }}</p>
    <div
      v-if="made"
      class="grid gap-2 rounded-lg border border-primary bg-primary/5 px-3.5 py-3"
      data-test="invite-once"
    >
      <b>{{ t('text.inviteLink') }}</b>
      <div class="flex flex-wrap items-center gap-2">
        <ShadInput :model-value="made.link" readonly class="min-w-[220px] flex-1 font-mono" :aria-label="t('text.inviteLink')" />
        <CopyButton :text="made.link" />
      </div>
      <span class="text-xs text-muted-foreground">{{ t('text.shownOnceWorksOnceFor7Days') }}</span>
    </div>
    <p v-if="loadError" class="text-sm text-destructive">{{ loadError }}</p>
    <Card v-else-if="loaded" class="py-2">
      <p v-if="invites.length === 0" class="px-6 py-5 text-center text-muted-foreground" data-test="invite-empty">{{ t('text.noInvites') }}</p>
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead>{{ t('text.made') }}</TableHead>
            <TableHead>{{ t("text.by") }}</TableHead>
            <TableHead>{{ t('text.expires') }}</TableHead>
            <TableHead>{{ t('text.usedBy') }}</TableHead>
            <TableHead><span class="sr-only">{{ t('text.actions') }}</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="i in invites" :key="i.id" data-test="invite-row">
            <TableCell>{{ when(i.created_at) }}</TableCell>
            <TableCell class="font-mono">{{ i.created_by_callsign }}</TableCell>
            <TableCell>
              <span v-if="i.used_at" class="text-muted-foreground">{{ t('text.used') }}</span>
              <span v-else-if="expired(i)" class="text-muted-foreground">{{ t('text.expired') }}</span>
              <span v-else>{{ when(i.expires_at) }}</span>
            </TableCell>
            <TableCell>
              <template v-if="i.used_at">
                <span class="font-mono">{{ i.used_by_callsign || i.used_by }}</span>
                <span class="ml-1.5 text-xs text-muted-foreground">{{ when(i.used_at) }}</span>
              </template>
            </TableCell>
            <TableCell class="text-right">
              <ShadButton
                v-if="!i.used_at"
                variant="outline"
                size="sm"
                type="button"
                :disabled="busy"
                data-test="invite-delete"
                @click="remove(i)"
              >
                {{ t('text.delete') }}
              </ShadButton>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Card>
  </div>
</template>

<script setup lang="ts">
import { translate as tr } from '@/lib/i18n';
import { useI18n } from 'vue-i18n';
import { onMounted, ref } from 'vue';
import { useHead } from '@unhead/vue';
import { format } from 'date-fns';
import CopyButton from '@/components/enroll/CopyButton.vue';
import { Button as ShadButton } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input as ShadInput } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { createInvite, deleteInvite, getInvites, type Invite, type NewInvite } from '@/services/accounts';
import { errorText } from '@/services/settings';

const { t } = useI18n();

useHead({ title: 'Invites' });

const invites = ref<Invite[]>([]);
const loaded = ref(false);
const loadError = ref('');
const error = ref('');
const busy = ref(false);
const made = ref<NewInvite | null>(null);

const when = (value: string) => format(new Date(value), 'MMM d, HH:mm');
const expired = (i: Invite) => new Date(i.expires_at).getTime() <= Date.now();

const load = async () => {
  try {
    invites.value = await getInvites();
    loadError.value = '';
  } catch (err) {
    loadError.value = errorText(err, tr('text.couldNotLoadTheInvites'));
  } finally {
    loaded.value = true;
  }
};

const make = async () => {
  busy.value = true;
  error.value = '';
  try {
    made.value = await createInvite();
    await load();
  } catch (err) {
    error.value = errorText(err, tr('text.couldNotMakeAnInvite'));
  } finally {
    busy.value = false;
  }
};

const remove = async (i: Invite) => {
  busy.value = true;
  error.value = '';
  try {
    await deleteInvite(i.id);
    await load();
  } catch (err) {
    error.value = errorText(err, tr('text.couldNotDeleteTheInvite'));
  } finally {
    busy.value = false;
  }
};

onMounted(load);
</script>
