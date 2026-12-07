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
    <h1>{{ t('settings.title') }}</h1>

    <Card v-if="state === 'anon'" data-test="settings-anon">
      <CardHeader>
        <CardTitle>{{ t('settings.anonTitle') }}</CardTitle>
      </CardHeader>
    </Card>

    <template v-else-if="state === 'ready'">
      <PasswordCard :user-id="userID" :must-change="mustChange" @changed="onPasswordChanged" />

      <AccountCard
        v-if="!mustChange"
        :id="userID"
        :username="username"
        :callsign="callsign"
        @saved="onAccountSaved"
      />

      <Card v-if="!mustChange" data-test="sms-storage-card">
        <CardHeader>
          <CardTitle>{{ t('settings.sms.storageTitle') }}</CardTitle>
          <CardDescription>{{ t('settings.sms.storageDescription') }}</CardDescription>
        </CardHeader>
        <CardContent class="flex flex-col gap-4">
          <div class="flex items-start justify-between gap-4">
            <div class="flex flex-col gap-1">
              <span id="sms-storage-label" class="font-medium">{{ t('settings.sms.label') }}</span>
              <p class="text-sm" :class="smsStorage ? '' : 'text-muted-foreground'" data-test="sms-status">
                {{ smsStorage ? t('settings.sms.on') : t('settings.sms.off') }}
              </p>
            </div>
            <Switch
              id="sms-storage"
              aria-labelledby="sms-storage-label"
              :model-value="smsStorage"
              :disabled="saving"
              @update:model-value="onSwitch"
            />
          </div>
          <div
            v-if="confirmOff"
            role="alert"
            class="flex flex-col gap-2 rounded-lg border border-yellow-500/50 bg-yellow-500/10 px-4 py-3 text-sm"
            data-test="sms-confirm-off"
          >
            <b class="font-semibold">{{ t('settings.sms.confirmTitle') }}</b>
            <p>{{ t('settings.sms.confirmBody') }}</p>
            <div class="flex flex-wrap gap-2">
              <ShadButton variant="destructive" size="sm" type="button" :disabled="saving" @click="turnOff">
                {{ t('settings.sms.turnOff') }}
              </ShadButton>
              <ShadButton variant="outline" size="sm" type="button" @click="confirmOff = false">{{ t('common.cancel') }}</ShadButton>
            </div>
          </div>
          <p v-if="justEnabled" class="text-sm text-green-600 dark:text-green-500">{{ t('settings.sms.justEnabled') }}</p>
          <p v-if="smsError" class="text-sm text-destructive">{{ smsError }}</p>
          <p class="max-w-[70ch] border-l-[3px] border-border py-1 pl-3.5 text-sm" data-test="sms-privacy">
            {{ t('settings.sms.privacy') }}
          </p>
        </CardContent>
      </Card>

      <StoreForwardCard v-if="!mustChange" :enabled="storeForward" :hold-days="holdDays" />
      <PromptVoiceCard v-if="!mustChange && spokenPrompts" :voice="promptVoice" :default-voice="promptDefault" />

      <Card v-if="!mustChange" data-test="radio-ids-card">
        <CardHeader>
          <CardTitle>{{ t('settings.radioIds.title') }}</CardTitle>
          <CardDescription>
            {{ t('settings.radioIds.description') }}
          </CardDescription>
        </CardHeader>
        <CardContent class="flex flex-col gap-4">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{{ t('settings.radioIds.id') }}</TableHead>
                <TableHead>{{ t('settings.radioIds.callsign') }}</TableHead>
                <TableHead>{{ t('settings.radioIds.status') }}</TableHead>
                <TableHead><span class="sr-only">{{ t('settings.radioIds.actions') }}</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="rid in radioIDs" :key="rid.id" :data-test="`radio-id-${rid.id}`">
                <TableCell class="font-bold tabular-nums">{{ rid.id }}</TableCell>
                <TableCell>{{ rid.callsign }}</TableCell>
                <TableCell>
                  <span v-if="rid.account" :class="badgeClass('info')">{{ t('settings.radioIds.accountId') }}</span>
                  <template v-else>
                    <span :class="badgeClass('ok')">{{ t('settings.radioIds.verified') }}</span>
                    <span v-if="rid.verified_at" class="ml-1 text-xs text-muted-foreground">
                      {{ shortDate(rid.verified_at) }}
                    </span>
                  </template>
                </TableCell>
                <TableCell>
                  <span v-if="rid.account" class="text-xs text-muted-foreground">{{ t('settings.radioIds.cannotRemove') }}</span>
                  <ShadButton
                    v-else
                    variant="outline"
                    size="sm"
                    type="button"
                    :disabled="saving"
                    @click="remove(rid.id)"
                  >
                    {{ t('settings.radioIds.remove') }}
                  </ShadButton>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
          <form class="flex flex-wrap items-end gap-2" data-test="add-radio-id" @submit.prevent="add">
            <div class="flex min-w-0 flex-[1_1_12rem] flex-col gap-1">
              <label for="add-radio-id" class="text-sm">{{ t('settings.radioIds.addLabel') }}</label>
              <ShadInput
                id="add-radio-id"
                v-model="newID"
                inputmode="numeric"
                autocomplete="off"
                :placeholder="t('settings.radioIds.addPlaceholder')"
              />
            </div>
            <ShadButton type="submit" :disabled="saving">{{ t('settings.radioIds.add') }}</ShadButton>
          </form>
          <p v-if="idError" class="text-sm text-destructive" data-test="radio-id-error">{{ idError }}</p>
          <p v-if="idOK" class="text-sm text-green-600 dark:text-green-500" data-test="radio-id-ok">{{ idOK }}</p>
        </CardContent>
      </Card>

      <PluginSwitchesCard v-if="!mustChange" />

      <OnAirCodeCard v-if="!mustChange" />

      <EmailCard v-if="!mustChange" :current="email" :verified="emailVerified" />

      <AppsCard v-if="!mustChange" />

      <TokensCard v-if="!mustChange" />
    </template>

    <Card v-else-if="state === 'error'">
      <CardHeader>
        <CardTitle>{{ t('common.error') }}</CardTitle>
      </CardHeader>
      <CardContent>
        <p class="text-destructive">{{ t('settings.loadError') }}</p>
      </CardContent>
    </Card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useHead } from '@unhead/vue';
import { useI18n } from 'vue-i18n';
import { format } from 'date-fns';
import { Button as ShadButton } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input as ShadInput } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AccountCard from '@/components/users/AccountCard.vue';
import AppsCard from '@/components/users/AppsCard.vue';
import EmailCard from '@/components/users/EmailCard.vue';
import OnAirCodeCard from '@/components/users/OnAirCodeCard.vue';
import PasswordCard from '@/components/users/PasswordCard.vue';
import PluginSwitchesCard from '@/components/users/PluginSwitchesCard.vue';
import StoreForwardCard from '@/components/users/StoreForwardCard.vue';
import PromptVoiceCard from '@/components/users/PromptVoiceCard.vue';
import TokensCard from '@/components/users/TokensCard.vue';
import { badgeClass } from '@/lib/badge';
import {
  addRadioID,
  errorStatus,
  errorText,
  getRadioIDs,
  getSettings,
  removeRadioID,
  setSMSStorage,
  type RadioID,
} from '@/services/settings';
import { getMe } from '@/services/password';
import { useUserStore } from '@/store';

const { t } = useI18n();

useHead({ title: t('settings.title') });

const state = ref<'loading' | 'anon' | 'ready' | 'error'>('loading');
const userID = ref(0);
const username = ref('');
const callsign = ref('');
const mustChange = ref(false);
const email = ref('');
const emailVerified = ref(false);
const userStore = useUserStore();
const smsStorage = ref(false);
const storeForward = ref(false);
const holdDays = ref(7);
const spokenPrompts = ref(false);
const promptVoice = ref('');
const promptDefault = ref('');
const confirmOff = ref(false);
const justEnabled = ref(false);
const smsError = ref('');
const saving = ref(false);
const radioIDs = ref<RadioID[]>([]);
const newID = ref('');
const idError = ref('');
const idOK = ref('');

const shortDate = (value: string) => format(new Date(value), 'MMM d, h:mm a');

const load = async () => {
  try {
    const me = await getMe();
    userID.value = me.id;
    username.value = me.username;
    callsign.value = me.callsign;
    mustChange.value = me.must_change_password === true;
    email.value = me.email ?? '';
    emailVerified.value = me.email_verified === true;
    userStore.mustChangePassword = mustChange.value;
    if (mustChange.value) {
      state.value = 'ready';
      return;
    }
    const [settings, ids] = await Promise.all([getSettings(), getRadioIDs()]);
    smsStorage.value = settings.sms_storage;
    storeForward.value = settings.store_forward === true;
    holdDays.value = settings.hold_days ?? 7;
    spokenPrompts.value = settings.spoken_prompts === true;
    promptVoice.value = settings.prompt_voice ?? '';
    promptDefault.value = settings.prompt_default ?? '';
    radioIDs.value = ids;
    state.value = 'ready';
  } catch (err) {
    state.value = errorStatus(err) === 401 ? 'anon' : 'error';
  }
};

const onSwitch = async (value: boolean) => {
  smsError.value = '';
  if (!value) {
    if (smsStorage.value) {
      confirmOff.value = true;
      justEnabled.value = false;
    }
    return;
  }
  saving.value = true;
  try {
    const res = await setSMSStorage(true);
    smsStorage.value = res.sms_storage;
    confirmOff.value = false;
    justEnabled.value = res.sms_storage;
  } catch (err) {
    smsError.value = errorText(err, t('settings.sms.errorOn'));
  } finally {
    saving.value = false;
  }
};

const turnOff = async () => {
  smsError.value = '';
  saving.value = true;
  try {
    const res = await setSMSStorage(false);
    smsStorage.value = res.sms_storage;
    confirmOff.value = false;
    justEnabled.value = false;
  } catch (err) {
    smsError.value = errorText(err, t('settings.sms.errorOff'));
  } finally {
    saving.value = false;
  }
};

const add = async () => {
  idError.value = '';
  idOK.value = '';
  const value = newID.value.trim();
  const id = Number(value);
  if (!/^\d{7,8}$/.test(value) || id < 1000000 || id > 16777215) {
    idError.value = t('settings.radioIds.invalid');
    return;
  }
  if (radioIDs.value.some((rid) => rid.id === id)) {
    idError.value = t('settings.radioIds.alreadyListed', { id });
    return;
  }
  saving.value = true;
  try {
    const rid = await addRadioID(id);
    radioIDs.value = [...radioIDs.value, rid];
    newID.value = '';
    idOK.value = t('settings.radioIds.added', { id });
  } catch (err) {
    idError.value = errorText(err, t('settings.radioIds.addError', { id }));
  } finally {
    saving.value = false;
  }
};

const remove = async (id: number) => {
  idError.value = '';
  idOK.value = '';
  saving.value = true;
  try {
    await removeRadioID(id);
    radioIDs.value = radioIDs.value.filter((rid) => rid.id !== id);
    idOK.value = t('settings.radioIds.removed', { id });
  } catch (err) {
    idError.value = errorText(err, t('settings.radioIds.removeError', { id }));
  } finally {
    saving.value = false;
  }
};

const onAccountSaved = (name: string, call: string) => {
  username.value = name;
  callsign.value = call;
  userStore.username = name;
  userStore.callsign = call;
};

const onPasswordChanged = () => {
  if (!mustChange.value) {
    return;
  }
  mustChange.value = false;
  userStore.mustChangePassword = false;
  load();
};

onMounted(load);
</script>
