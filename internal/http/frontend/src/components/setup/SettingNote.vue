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
  <div v-if="setting" class="flex flex-col gap-1" data-test="setting-note">
    <small v-for="(line, i) in lines" :key="i" class="text-muted-foreground">{{ line }}</small>
    <small v-if="defaultText !== undefined" class="text-muted-foreground" data-test="setting-default">
      {{ t('text.savedInSetupTheDefaultIsDefaulttext', { p1: defaultText }) }}
      <button
        type="button"
        class="cursor-pointer text-[oklch(0.7_0.15_210)] underline underline-offset-[0.2rem]"
        data-test="use-default"
        @click="$emit('use-default')"
      >{{ t('text.useTheDefault') }}</button>
    </small>
    <ul
      v-if="setting.disagree && setting.replicas && setting.replicas.length > 0"
      class="mt-1 flex flex-col gap-0.5 rounded-md bg-amber-500/10 px-3 py-2 text-xs"
      :aria-label="t('text.labelOnEachReplica', { p1: label })"
      data-test="setting-replicas"
    >
      <li v-for="r in setting.replicas" :key="r.replica" class="flex flex-wrap items-center gap-3">
        <span class="font-mono">{{ name(r.replica) }}</span>
        <span class="font-mono tabular-nums">{{ value(r.value) }}</span>
        <span>{{ source(r.source) }}<template v-if="r.self"> {{ t('text.thisReplica') }}</template></span>
        <SettingBadge v-if="notInEffect(r)" />
      </li>
    </ul>
  </div>
</template>

<script lang="ts">
import { translate as tr } from '@/lib/i18n';
import { defineComponent, h, inject } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  formatValue, replicaName, replicaNotInEffect, setupStateKey, settingLabel, sourceText,
  type ReplicaValue, type Setting,
} from '@/lib/setupState';

const SettingBadge = () => h('span', {
  class: 'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border border-destructive/50 px-2 text-xs font-medium leading-5 text-destructive',
}, [h('span', { class: 'size-1.5 shrink-0 rounded-full bg-destructive' }), tr('text.notInEffect')]);

export default defineComponent({
  components: { SettingBadge },
  props: {
    path: { type: String, required: true },
    menu: { type: Boolean, default: false },
    defaultText: { type: String, default: undefined },
  },
  emits: ['use-default'],
  setup() {
    return { state: inject(setupStateKey, null), t: useI18n().t };
  },
  computed: {
    setting(): Setting | undefined {
      return this.state?.settings[this.path];
    },
    label(): string {
      return settingLabel(this.path);
    },
    lines(): string[] {
      const s = this.setting;
      if (!s) {
        return [];
      }
      const out: string[] = [];
      if (s.source === 'generated') {
        out.push(tr('text.dmrhubMadeARandomValueAtItsFirst'));
      } else if (s.source === 'wizard') {
        out.push(tr('text.theSetupWizardSetThisChangeItIn'));
      } else if (s.locked) {
        const keys: Record<string, string> = {
          file: 'text.theConfigFileOfTheDeploymentSetsThis',
          env: 'text.theEnvironmentOfTheDeploymentSetsThis',
          flag: 'text.theCommandLineOfTheDeploymentSetsThis',
        };
        let line = tr(keys[s.source] ?? 'text.theDeploymentSetsThis');
        if (s.saved !== undefined) {
          line += ` ${tr('text.aValueSavedInSetupComesBack', { p1: formatValue(s.saved) })}`;
        }
        out.push(line);
      } else if (s.start_only && !s.editable) {
        out.push(tr('text.dmrhubReadsThisAtStartSetItIn'));
      } else if (s.source === 'setup' && s.default !== undefined && !this.menu) {
        out.push(tr('text.savedInSetupSetItBackToTheDefault', { p1: formatValue(s.default) }));
      }
      if (s.not_in_effect) {
        out.push(tr('text.thisReplicaCouldNotPutThisValueInto'));
      }
      return out;
    },
  },
  methods: {
    name: replicaName,
    value: formatValue,
    source: sourceText,
    notInEffect(r: ReplicaValue): boolean {
      return this.setting ? replicaNotInEffect(this.setting, r) : false;
    },
  },
});
</script>
