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
    <template v-if="tab === 'pistar'">
      <TestedPill tested text="Pi-Star 4.3.7" />
      <h3>{{ t('text.1AddDmrhubToTheHostList') }}</h3>
      <p>
        {{ t('text.inTheDashboardOpen') }} <b>{{ t('text.configuration') }}</b>, then <b>{{ t('text.expert') }}</b>, then <b>{{ t('text.sshAccess') }}</b>, and log in as
        <code>{{ t('text.piStar') }}</code>. Then run:
      </p>
      <CodeBlock :title="t('text.shell')" :segments="piStarShell" />
      <h3>{{ t('text.2TurnOnDmr') }}</h3>
      <p>
        {{ t('text.skipThisStepIfThe') }} <b>{{ t('text.dmrConfiguration') }}</b> section is already on the <b>{{ t('text.configuration') }}</b> page. On a new
        Pi-Star, open <b>{{ t('text.configuration') }}</b>. In <b>{{ t('text.mmdvmhostConfiguration') }}</b>, turn on <b>{{ t('text.dmrMode') }}</b>. In
        <b>{{ t('text.generalConfiguration') }}</b>, set <b>{{ t('text.radioModemType') }}</b> {{ t('text.toYourModemClick') }} <b>{{ t('text.applyChanges') }}</b>.
      </p>
      <h3>{{ t('text.3SetTheDmrFields') }}</h3>
      <StepTable
        :head="['Section', 'Field', 'Value']"
        :rows="[
          ['General Configuration', 'Node Callsign', val(values.callsign)],
          ['General Configuration', 'CCS7/DMR ID', val(values.ownerId)],
          ['DMR Configuration', 'DMR Master', val('HB_DMRHub')],
          ['DMR Configuration', 'DMR ESSID', val(values.essid)],
          ['DMR Configuration', 'DMR Colour Code', 'The color code of your radio'],
        ]"
      />
      <p>Click <b>{{ t('text.applyChanges') }}</b>.</p>
      <p>
        <b>{{ t('text.optional') }}</b> after that Apply, a <b>{{ t('text.dmrOptions') }}</b> row appears. Type <FilledValue>{{ t('text.ts23100') }}</FilledValue> after
        <code>Options=</code> {{ t('text.andApplyAgain') }}
      </p>
      <h3>{{ t('text.4PutThePasswordInMmdvmhost') }}</h3>
      <p>
        {{ t('text.open') }} <b>{{ t('text.configuration') }}</b>, <b>{{ t('text.expert') }}</b>, <b>{{ t('text.mmdvmhost') }}</b>. In <b>{{ t('text.dmrNetwork') }}</b>, set <b>{{ t('text.password') }}</b> to
        <FilledValue>{{ values.password }}</FilledValue> {{ t('text.andClick') }} <b>{{ t('text.applyChanges') }}</b>. Pi-Star does not take the password from the
        host list.
      </p>
    </template>

    <template v-else-if="tab === 'wpsd'">
      <TestedPill tested text="WPSD Trixie, 2026-10-26" />
      <h3>{{ t('text.1TurnOnDmr') }}</h3>
      <p>
        {{ t('text.skipThisStepIfThe') }} <b>{{ t('text.dmrConfiguration') }}</b> section is already on the <b>{{ t('text.configuration') }}</b> page. On a new
        WPSD, open <b>{{ t('text.configuration') }}</b>. In <b>{{ t('text.generalConfiguration') }}</b>, set <b>{{ t('text.nodeCallsign') }}</b> to
        <FilledValue>{{ values.callsign }}</FilledValue>, <b>{{ t('text.dmrCcs7Id') }}</b> to <FilledValue>{{ values.ownerId }}</FilledValue>, and
        <b>{{ t('text.radioModemType') }}</b> {{ t('text.toYourModemIn') }} <b>{{ t('text.radioMmdvmhostModemConfiguration') }}</b>, turn on <b>{{ t('text.dmrMode') }}</b>.
        Click <b>{{ t('text.applyChanges') }}</b>.
      </p>
      <h3>{{ t('text.2AddDmrhubAsTheCustomNetwork') }}</h3>
      <p>In <b>{{ t('text.dmrConfiguration') }}</b>, go to <b>{{ t('text.customDmrNetworkSettings') }}</b>:</p>
      <StepTable
        :head="['Field', 'Value']"
        :rows="[
          ['Custom DMR Network Enable', 'On'],
          ['Server Name', val('DMRHub')],
          ['Server Address', val(values.host)],
          ['Port', val(values.port)],
          ['ESSID', val(values.essid)],
          ['Password', val(values.password)],
          ['Network Options', val('TS2=3100;')],
          ['TG List File', 'Leave empty'],
          ['Automatic Rewrite Rules', 'On'],
        ]"
      />
      <p>Click <b>{{ t('text.applyChanges') }}</b>.</p>
      <h3>{{ t('text.3PickHowYouDialDmrhubTalkgroups') }}</h3>
      <p><b>{{ t('text.primaryDmrNetwork') }}</b>, next to <b>{{ t('text.dmrMode') }}</b>, decides the prefix:</p>
      <StepTable
        :head="['Primary DMR Network', 'WPSD shows', 'To reach TG 3100', 'To reach the parrot']"
        :rows="[
          ['Custom DMR Network', 'Primary Network - No talkgroup prefix', val('3100'), val('9990')],
          ['Any other network', 'Uses &quot;9&quot; talkgroup prefix', val('9003100'), val('9009990')],
        ]"
      />
    </template>

    <template v-else-if="tab === 'mmdvmhost'">
      <TestedPill tested text="MMDVMHost 9384d68" />
      <p>
        {{ t('text.theCurrentMmdvmhostConnectsOnlyToDmrgatewayOn') }} <code>{{ t('text.mmdvmHostIni') }}</code> (older builds: <code>{{ t('text.mmdvmIni') }}</code>), and then set up the
        <a href="#" data-goto="dmrgateway" @click.prevent="emit('goto', 'dmrgateway')">{{ t('text.dmrgateway') }}</a> tab.
      </p>
      <CodeBlock :title="t('text.mmdvmHostIni')" :segments="mmdvmHostIni" />
      <h3>{{ t('text.olderMmdvmhostBuildsThatConnectDirectly') }}</h3>
      <TestedPill tested text="MMDVMHost 0ecf2de" />
      <CodeBlock :title="t('text.mmdvmIniDmrNetwork')" :segments="mmdvmDirect" />
    </template>

    <template v-else-if="tab === 'dmrgateway'">
      <TestedPill tested text="DMRGateway 20260713" />
      <p>
        {{ t('text.addThisSectionTo') }} <code>{{ t('text.dmrgatewayIni') }}</code>. Use a network number that is free in your file:
        <select
          v-model="network"
          :aria-label="t('text.networkNumber')"
          class="rounded-md border bg-background px-1 py-px text-xs text-foreground"
          data-test="dg-network"
        >
          <option v-for="n in 5" :key="n" :value="String(n)">{{ n }}</option>
        </select>
      </p>
      <CodeBlock :title="t('text.dmrgatewayIni')" :segments="dmrGatewayIni" />
    </template>

    <DroidStarSteps v-else-if="tab === 'droidstar'" :values="values" />

    <template v-else-if="tab === 'hblink3'">
      <TestedPill tested text="HBlink3 1db2730" />
      <p>
        {{ t('text.hblink3LogsInToDmrhubAsARepeater') }} <code>PEER</code> system. Add this system to
        <code>{{ t('text.hblinkCfg') }}</code>, and bridge it to your <code>MASTER</code> {{ t('text.systemIn') }} <code>{{ t('text.rulesPy') }}</code>.
      </p>
      <CodeBlock :title="t('text.hblinkCfg')" :segments="hblinkCfg" />
    </template>

    <template v-else-if="tab === 'other'">
      <p>{{ t('text.anyProgramThatSpeaksTheMmdvmNetworkProtocol') }}</p>
      <StepTable
        :head="['Setting', 'Value']"
        :rows="[
          ['Server address', val(values.host)],
          ['Port', val(values.port)],
          ['ID', val(values.id)],
          ['Password', val(values.password)],
          ['Options text', val('TS1=91;TS2=3100;')],
        ]"
      />
    </template>

    <template v-else-if="tab === 'cps'">
      <TestedPill :tested="false" />
      <p>
        {{ t('text.inTheCpsOfTheRepeaterOpen') }} <b>{{ t('text.network') }}</b> {{ t('text.andSetUpAnIpscLinkWithThese') }}
      </p>
      <StepTable
        :head="['Field', 'Value']"
        :rows="[
          ['Radio ID', val(values.id)],
          ['Link Type', 'Peer'],
          ['Master IP', val(values.host)],
          ['Master UDP Port', val(values.port)],
          ['Authentication Key', val(values.password)],
        ]"
      />
    </template>

    <template v-else-if="tab === 'ipsc-other'">
      <p>{{ t('text.anyProgramThatSpeaksMotorolaIpscWorksGive') }}</p>
      <StepTable
        :head="['Setting', 'Value']"
        :rows="[
          ['Server address', val(values.host)],
          ['Port', val(values.port)],
          ['ID', val(values.id)],
          ['Auth key', val(values.password)],
        ]"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { computed, ref } from 'vue';
import { plain, snippet, val, type ClientTab, type ConnectValues } from '@/lib/enroll';
import CodeBlock from './CodeBlock.vue';
import DroidStarSteps from './DroidStarSteps.vue';
import StepTable from './StepTable.vue';
import TestedPill from './TestedPill.vue';
import FilledValue from './FilledValue.vue';

const { t } = useI18n();

const props = defineProps<{ tab: ClientTab; values: ConnectValues }>();
const emit = defineEmits<{ goto: [tab: ClientTab] }>();

const network = ref('1');

const piStarShell = computed(() => {
  const v = props.values;
  return snippet`rpi-rw
echo -e "${'HB_DMRHub'}\\t0000\\t${v.host}\\t${v.password}\\t${v.port}" | sudo tee -a /root/DMR_Hosts.txt
sudo HostFilesUpdate.sh`;
});

const mmdvmHostIni = computed(() => {
  const v = props.values;
  return snippet`[General]
Callsign=${v.callsign}
Id=${v.id}
Duplex=0

[DMR]
Enable=1
ColorCode=1

[DMR Network]
Enable=1
LocalAddress=127.0.0.1
LocalPort=62032
GatewayAddress=127.0.0.1
GatewayPort=62037
Jitter=360
Slot1=1
Slot2=1
Debug=0`;
});

const mmdvmDirect = computed(() => {
  const v = props.values;
  return snippet`[DMR Network]
Enable=1
Type=Direct
Address=${v.host}
Port=${v.port}
Password="${v.password}"
Options="${'TS2=3100;'}"
Jitter=360
Slot1=1
Slot2=1
Debug=0`;
});

const dmrGatewayIni = computed(() => {
  const v = props.values;
  return snippet`[General]
Id=${v.id}

[DMR Network ${plain(network.value)}]
Enabled=1
Name=DMRHub
Address=${v.host}
Port=${v.port}
Id=${v.id}
Password="${v.password}"
PassAllTG=1
PassAllTG=2
PassAllPC=1
PassAllPC=2
Options="${'TS1=91;TS2=3100;'}"
Location=1
Debug=0`;
});

const hblinkCfg = computed(() => {
  const v = props.values;
  return snippet`[DMRHUB]
MODE: PEER
ENABLED: True
LOOSE: False
EXPORT_AMBE: False
IP:
PORT: 62052
MASTER_IP: ${v.host}
MASTER_PORT: ${v.port}
PASSPHRASE: ${v.password}
CALLSIGN: ${v.callsign}
RADIO_ID: ${v.id}
RX_FREQ: 438800000
TX_FREQ: 438800000
TX_POWER: 1
COLORCODE: 1
SLOTS: 3
LATITUDE: 38.0000
LONGITUDE: -95.0000
HEIGHT: 0
LOCATION: Anytown
DESCRIPTION: HBlink3
URL:
SOFTWARE_ID: 20170620
PACKAGE_ID: MMDVM_HBlink
GROUP_HANGTIME: 5
OPTIONS: ${'TS1=91;TS2=3100;'}
USE_ACL: True
SUB_ACL: DENY:1
TGID_TS1_ACL: PERMIT:ALL
TGID_TS2_ACL: PERMIT:ALL`;
});
</script>

<style>
.enroll-panel h3 {
  font-size: 15px;
  font-weight: 700;
  margin: 18px 0 8px;
}

.enroll-panel h3:first-child {
  margin-top: 0;
}

.enroll-panel p {
  margin: 0 0 10px;
}

.enroll-panel code {
  font-family: var(--font-mono);
  font-size: 15px;
}
</style>
