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
        {{ t('text.inTheDashboardOpen') }} <b>{{ t('text.configuration') }}</b>, {{ t('text.then') }} <b>{{ t('text.expert') }}</b>, {{ t('text.then') }} <b>{{ t('text.sshAccess') }}</b>, {{ t('text.andLogInAs') }}
        <code>{{ t('text.piStar') }}</code>. {{ t('text.thenRun') }}
      </p>
      <CodeBlock :title="t('text.shell')" :segments="piStarShell" />
      <h3>{{ t('text.2TurnOnDmr') }}</h3>
      <p>
        {{ t('text.skipThisStepIfThe') }} <b>{{ t('text.dmrConfiguration') }}</b> {{ t('text.sectionIsAlreadyOnThe') }} <b>{{ t('text.configuration') }}</b> {{ t('text.pageOnANewPiStarOpen') }}
        <b>{{ t('text.configuration') }}</b>. {{ t('text.in') }} <b>{{ t('text.mmdvmhostConfiguration') }}</b>, {{ t('text.turnOnLower') }} <b>{{ t('text.dmrMode') }}</b>. {{ t('text.in') }}
        <b>{{ t('text.generalConfiguration') }}</b>, {{ t('text.setLower') }} <b>{{ t('text.radioModemType') }}</b> {{ t('text.toYourModemClick') }} <b>{{ t('text.applyChanges') }}</b>.
      </p>
      <h3>{{ t('text.3SetTheDmrFields') }}</h3>
      <StepTable
        :head="[t('text.tableSection'), t('text.tableField'), t('text.tableValue')]"
        :rows="[
          [t('text.generalConfiguration'), t('text.nodeCallsign'), val(values.callsign)],
          [t('text.generalConfiguration'), t('text.ccs7DmrId'), val(values.ownerId)],
          [t('text.dmrConfiguration'), t('text.dmrMaster'), val('HB_DMRHub')],
          [t('text.dmrConfiguration'), t('text.dmrEssid'), val(values.essid)],
          [t('text.dmrConfiguration'), t('text.dmrColourCode'), t('text.theColorCodeOfYourRadio')],
        ]"
      />
      <p>{{ t('text.click') }} <b>{{ t('text.applyChanges') }}</b>.</p>
      <p>
        <b>{{ t('text.optional') }}</b> {{ t('text.afterThatApplyA') }} <b>{{ t('text.dmrOptions') }}</b> {{ t('text.rowAppearsType') }} <FilledValue>{{ t('text.ts23100') }}</FilledValue> {{ t('text.afterLower') }}
        <code>Options=</code> {{ t('text.andApplyAgain') }}
      </p>
      <h3>{{ t('text.4PutThePasswordInMmdvmhost') }}</h3>
      <p>
        {{ t('text.open') }} <b>{{ t('text.configuration') }}</b>, <b>{{ t('text.expert') }}</b>, <b>{{ t('text.mmdvmhost') }}</b>. {{ t('text.in') }} <b>{{ t('text.dmrNetwork') }}</b>, {{ t('text.setLower') }} <b>{{ t('text.password') }}</b> {{ t('text.toLower') }}
        <FilledValue>{{ values.password }}</FilledValue> {{ t('text.andClick') }} <b>{{ t('text.applyChanges') }}</b>. {{ t('text.piStarDoesNotTakeThePasswordFromTheHostList') }}
      </p>
    </template>

    <template v-else-if="tab === 'wpsd'">
      <TestedPill tested text="WPSD Trixie, 2026-10-26" />
      <h3>{{ t('text.1TurnOnDmr') }}</h3>
      <p>
        {{ t('text.skipThisStepIfThe') }} <b>{{ t('text.dmrConfiguration') }}</b> {{ t('text.sectionIsAlreadyOnThe') }} <b>{{ t('text.configuration') }}</b> {{ t('text.pageOnANewWpsdOpen') }}
        <b>{{ t('text.configuration') }}</b>. {{ t('text.in') }} <b>{{ t('text.generalConfiguration') }}</b>, {{ t('text.setLower') }} <b>{{ t('text.nodeCallsign') }}</b> {{ t('text.toLower') }}
        <FilledValue>{{ values.callsign }}</FilledValue>, <b>{{ t('text.dmrCcs7Id') }}</b> {{ t('text.toLower') }} <FilledValue>{{ values.ownerId }}</FilledValue>{{ t('text.andLower') }}
        <b>{{ t('text.radioModemType') }}</b> {{ t('text.toYourModemIn') }} <b>{{ t('text.radioMmdvmhostModemConfiguration') }}</b>{{ t('text.commaTurnOn') }} <b>{{ t('text.dmrMode') }}</b>.
        {{ t('text.click') }} <b>{{ t('text.applyChanges') }}</b>.
      </p>
      <h3>{{ t('text.2AddDmrhubAsTheCustomNetwork') }}</h3>
      <p>{{ t('text.in') }} <b>{{ t('text.dmrConfiguration') }}</b>, {{ t('text.goTo') }} <b>{{ t('text.customDmrNetworkSettings') }}</b>:</p>
      <StepTable
        :head="[t('text.tableField'), t('text.tableValue')]"
        :rows="[
          [t('text.customDmrNetworkEnable'), t('text.on')],
          [t('text.serverName'), val('DMRHub')],
          [t('text.serverAddress'), val(values.host)],
          [t('text.port'), val(values.port)],
          [t('text.essid'), val(values.essid)],
          [t('text.password'), val(values.password)],
          [t('text.networkOptions'), val('TS2=3100;')],
          [t('text.tgListFile'), t('text.leaveEmpty')],
          [t('text.automaticRewriteRules'), t('text.on')],
        ]"
      />
      <p>{{ t('text.click') }} <b>{{ t('text.applyChanges') }}</b>.</p>
      <h3>{{ t('text.3PickHowYouDialDmrhubTalkgroups') }}</h3>
      <p><b>{{ t('text.primaryDmrNetwork') }}</b>, next to <b>{{ t('text.dmrMode') }}</b>, decides the prefix:</p>
      <StepTable
        :head="[t('text.primaryDmrNetwork'), t('text.wpsdShows'), t('text.toReachTg3100'), t('text.toReachTheParrot')]"
        :rows="[
          [t('text.customDmrNetwork'), t('text.primaryNetworkNoTalkgroupPrefix'), val('3100'), val('9990')],
          [t('text.anyOtherNetwork'), t('text.uses9TalkgroupPrefix'), val('9003100'), val('9009990')],
        ]"
      />
    </template>

    <template v-else-if="tab === 'mmdvmhost'">
      <TestedPill tested text="MMDVMHost 9384d68" />
      <p>
        {{ t('text.theCurrentMmdvmhostConnectsOnlyToDmrgatewayOn') }} <code>{{ t('text.mmdvmHostIni') }}</code> {{ t('text.olderBuilds') }} <code>{{ t('text.mmdvmIni') }}</code>), {{ t('text.andThenSetUpThe') }}
        <a href="#" data-goto="dmrgateway" @click.prevent="emit('goto', 'dmrgateway')">{{ t('text.dmrgateway') }}</a>{{ t('text.tabPeriod') }}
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
        :head="[t('text.tableSetting'), t('text.tableValue')]"
        :rows="[
          [t('text.serverAddress'), val(values.host)],
          [t('text.port'), val(values.port)],
          [t('text.id'), val(values.id)],
          [t('text.password'), val(values.password)],
          [t('text.optionsText'), val('TS1=91;TS2=3100;')],
        ]"
      />
    </template>

    <template v-else-if="tab === 'cps'">
      <TestedPill :tested="false" />
      <p>
        {{ t('text.inTheCpsOfTheRepeaterOpen') }} <b>{{ t('text.network') }}</b> {{ t('text.andSetUpAnIpscLinkWithThese') }}
      </p>
      <StepTable
        :head="[t('text.tableField'), t('text.tableValue')]"
        :rows="[
          [t('text.radioId'), val(values.id)],
          [t('text.linkType'), t('text.peer')],
          [t('text.masterIp'), val(values.host)],
          [t('text.masterUdpPort'), val(values.port)],
          [t('text.authenticationKey'), val(values.password)],
        ]"
      />
    </template>

    <template v-else-if="tab === 'ipsc-other'">
      <p>{{ t('text.anyProgramThatSpeaksMotorolaIpscWorksGive') }}</p>
      <StepTable
        :head="[t('text.tableSetting'), t('text.tableValue')]"
        :rows="[
          [t('text.serverAddress'), val(values.host)],
          [t('text.port'), val(values.port)],
          [t('text.id'), val(values.id)],
          [t('text.authKey'), val(values.password)],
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
