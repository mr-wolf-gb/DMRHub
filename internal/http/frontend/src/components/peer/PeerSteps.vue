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
    <template v-if="tab === 'freedmr'">
      <TestedPill tested text="FreeDMR 546165e" />
      <h3>{{ t('text.1AddTheLinkToFreedmrCfg') }}</h3>
      <CodeBlock :title="t('text.freedmrCfg')" :segments="freeDMRCfg" />
      <h3>{{ t('text.2RestartFreedmr') }}</h3>
      <CodeBlock :title="t('text.shell')" :segments="freeDMRShell" />
    </template>

    <template v-else-if="tab === 'hblink3'">
      <TestedPill tested text="HBlink3 1db2730" />
      <h3>{{ t('text.1AddTheLinkToHblinkCfg') }}</h3>
      <CodeBlock :title="t('text.hblinkCfg')" :segments="hblinkCfg" />
      <h3>{{ t('text.2BridgeItInRulesPy') }}</h3>
      <p>{{ t('text.thisBridgesTg3100ToTimeslot1Of') }} <code>MASTER</code> {{ t('text.systemHere') }} <code>LOCAL</code>.</p>
      <CodeBlock :title="t('text.rulesPy')" :segments="hblinkRules" />
      <h3>{{ t('text.3RestartHblink3') }}</h3>
      <CodeBlock :title="t('text.shell')" :segments="hblinkShell" />
    </template>

    <template v-else-if="tab === 'other'">
      <StepTable
        :head="[t('text.tableSetting'), t('text.tableValue')]"
        :rows="[
          [t('text.protocol'), t('text.openbridgeVersion1')],
          [t('text.bothSlots'), t('text.on')],
          [t('text.networkId'), val(values.id)],
          [t('text.passphrase'), val(values.password)],
          [t('text.targetAddress'), val(values.host)],
          [t('text.targetPort'), val(values.port)],
          [t('text.listenAddress'), val(values.ip)],
          [t('text.listenPort'), val(values.peerPort)],
        ]"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { computed } from 'vue';
import { snippet, val } from '@/lib/enroll';
import type { PeerTab, PeerValues } from '@/lib/peer';
import CodeBlock from '@/components/enroll/CodeBlock.vue';
import StepTable from '@/components/enroll/StepTable.vue';
import TestedPill from '@/components/enroll/TestedPill.vue';

const { t } = useI18n();

const props = defineProps<{ tab: PeerTab; values: PeerValues }>();

const freeDMRCfg = computed(() => {
  const v = props.values;
  return snippet`[GLOBAL]
SERVER_ID: ${v.id}
VALIDATE_SERVER_IDS: False

[OBP-DMRHUB]
MODE: OPENBRIDGE
ENABLED: True
IP: ${v.ip}
PORT: ${v.peerPort}
NETWORK_ID: ${v.id}
PASSPHRASE: ${v.password}
TARGET_IP: ${v.host}
TARGET_PORT: ${v.port}
USE_ACL: False
SUB_ACL: PERMIT:ALL
TGID_ACL: PERMIT:ALL
RELAX_CHECKS: True
ENHANCED_OBP: True
PROTO_VER: 5`;
});

const freeDMRShell = computed(() => snippet`python bridge_master.py -c freedmr.cfg`);

const hblinkCfg = computed(() => {
  const v = props.values;
  return snippet`[OBP-DMRHUB]
MODE: OPENBRIDGE
ENABLED: True
IP: ${v.ip}
PORT: ${v.peerPort}
NETWORK_ID: ${v.id}
PASSPHRASE: ${v.password}
TARGET_IP: ${v.host}
TARGET_PORT: ${v.port}
BOTH_SLOTS: True
USE_ACL: False
SUB_ACL: PERMIT:ALL
TGID_ACL: PERMIT:ALL`;
});

const hblinkRules = computed(() => snippet`BRIDGES = {
    'TG3100': [
        {'SYSTEM': 'OBP-DMRHUB', 'TS': 1, 'TGID': 3100, 'ACTIVE': True, 'TIMEOUT': 2, 'TO_TYPE': 'NONE', 'ON': [], 'OFF': [], 'RESET': []},
        {'SYSTEM': '${'LOCAL'}',      'TS': 1, 'TGID': 3100, 'ACTIVE': True, 'TIMEOUT': 2, 'TO_TYPE': 'NONE', 'ON': [], 'OFF': [], 'RESET': []},
    ],
}
UNIT = ['OBP-DMRHUB', '${'LOCAL'}']`);

const hblinkShell = computed(() => snippet`python bridge.py -c hblink.cfg -r rules.py`);

</script>
