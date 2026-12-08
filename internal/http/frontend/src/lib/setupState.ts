// SPDX-License-Identifier: AGPL-3.0-or-later
// DMRHub - Run a DMR network server in a single binary
// Copyright (C) 2023-2026 Jacob McSwain
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

import type { InjectionKey } from 'vue';

import { translate as tr } from '@/lib/i18n';

export type SettingSource = 'default' | 'setup' | 'file' | 'env' | 'flag' | 'generated' | 'wizard';

export type ReplicaValue = {
  replica: string;
  self: boolean;
  value: unknown;
  source: SettingSource;
};

export type Setting = {
  editable: boolean;
  locked: boolean;
  start_only: boolean;
  source: SettingSource;
  origin?: string;
  saved?: unknown;
  default?: unknown;
  not_in_effect: boolean;
  disagree: boolean;
  replicas?: ReplicaValue[];
};

export type ApplyError = { server: string; running: boolean; error: string };
export type FieldError = { field: string; error: string };

export type ReplicaStatus = {
  id: string;
  self: boolean;
  revision: number;
  current: boolean;
  at: string;
  apply_errors: ApplyError[] | null;
  invalid: FieldError[] | null;
};

export type WizardStatus = {
  phase: 'database' | 'setup' | 'done';
  database_error?: string;
  database_locked?: boolean;
  database_saved?: boolean;
  database_file?: string;
  store_error?: string;
};

export type SetupState = {
  loaded: boolean;
  settings: Record<string, Setting>;
  replicas: ReplicaStatus[];
  disagree: boolean;
  revision: number;
  wizard: WizardStatus | null;
};

export const setupStateKey: InjectionKey<SetupState> = Symbol('setupState');

export const emptySetupState = (): SetupState => ({
  loaded: false,
  settings: {},
  replicas: [],
  disagree: false,
  revision: 0,
  wizard: null,
});

/** The keys of a config response that describe the settings, not the config. */
export const stateKeys = ['settings', 'replicas', 'disagree', 'revision', 'wizard', 'secrets'];

const asRecord = (v: unknown): Record<string, unknown> | undefined =>
  typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : undefined;

/** Reads the setting state out of a config response. */
export const setupStateOf = (data: unknown): SetupState => {
  const d = asRecord(data) ?? {};
  return {
    loaded: true,
    settings: (asRecord(d.settings) as Record<string, Setting> | undefined) ?? {},
    replicas: Array.isArray(d.replicas) ? (d.replicas as ReplicaStatus[]) : [],
    disagree: d.disagree === true,
    revision: typeof d.revision === 'number' ? d.revision : 0,
    wizard: (asRecord(d.wizard) as WizardStatus | undefined) ?? null,
  };
};

/** The short name of a replica, as Setup shows it. */
export const replicaName = (id: string): string => id.slice(0, 4);

const servers: Record<string, string> = { mmdvm: 'MMDVM', ipsc: 'IPSC', openbridge: 'OpenBridge', modem: 'modem' };

/** The name of a DMR server, as Setup shows it. */
export const serverName = (server: string): string => servers[server] ?? 'DMR';

const labels: Record<string, string> = {
  'log-level': 'text.settingLogLevel',
  'network-name': 'text.settingNetworkName',
  'auto-approve-users': 'text.settingApproveNewUsersAutomatically',
  'secret': 'text.secret',
  'password-salt': 'text.settingPasswordSalt',
  'hibp-api-key': 'text.settingHaveIBeenPwnedAPIKey',
  'http.bind': 'text.settingBindAddressHTTP',
  'http.port': 'text.settingPortHTTP',
  'http.trusted-proxies': 'text.settingTrustedProxiesHTTP',
  'http.canonical-host': 'text.settingCanonicalHost',
  'http.cors.enabled': 'text.settingCORS',
  'http.cors.extra-hosts': 'text.settingCORSHosts',
  'http.robots-txt.mode': 'text.settingRobotsTxtMode',
  'http.robots-txt.content': 'text.settingRobotsTxtContent',
  'database.driver': 'text.settingDatabaseDriver',
  'database.database': 'text.database',
  'database.host': 'text.settingDatabaseHost',
  'database.port': 'text.settingDatabasePort',
  'database.username': 'text.settingDatabaseUsername',
  'database.password': 'text.settingDatabasePassword',
  'database.extra-parameters': 'text.settingDatabaseParameters',
  'redis.enabled': 'text.redis',
  'redis.host': 'text.settingRedisHost',
  'redis.port': 'text.settingRedisPort',
  'redis.password': 'text.settingRedisPassword',
  'smtp.enabled': 'text.email',
  'smtp.host': 'text.settingSMTPHost',
  'smtp.port': 'text.settingSMTPPort',
  'smtp.tls': 'text.settingSMTPTLS',
  'smtp.username': 'text.settingSMTPUsername',
  'smtp.password': 'text.settingSMTPPassword',
  'smtp.from': 'text.settingFromAddress',
  'smtp.auth-method': 'text.settingSMTPAuthentication',
  'metrics.enabled': 'text.metrics',
  'metrics.bind': 'text.settingBindAddressMetrics',
  'metrics.port': 'text.settingPortMetrics',
  'metrics.trusted-proxies': 'text.settingTrustedProxiesMetrics',
  'metrics.otlp-endpoint': 'text.settingOTLPEndpoint',
  'pprof.enabled': 'text.pprof',
  'pprof.bind': 'text.settingBindAddressPProf',
  'pprof.port': 'text.settingPortPProf',
  'pprof.trusted-proxies': 'text.settingTrustedProxiesPProf',
  'dmr.mmdvm.bind': 'text.settingBindAddressMMDVM',
  'dmr.mmdvm.port': 'text.settingPortMMDVM',
  'dmr.mmdvm.webtransport.enabled': 'text.browserRadios',
  'dmr.mmdvm.webtransport.port': 'text.settingPortBrowserRadios',
  'dmr.mmdvm.webtransport.cert-file': 'text.settingCertificateFileBrowserRadios',
  'dmr.mmdvm.webtransport.key-file': 'text.settingKeyFileBrowserRadios',
  'dmr.ipsc.enabled': 'text.ipsc',
  'dmr.ipsc.bind': 'text.settingBindAddressIPSC',
  'dmr.ipsc.port': 'text.settingPortIPSC',
  'dmr.ipsc.network-id': 'text.settingNetworkIDIPSC',
  'dmr.ipsc.call-hang-hold': 'text.settingHangTimeAfterVoiceIPSC',
  'dmr.ipsc.data-hang-hold': 'text.settingHangTimeAfterDataIPSC',
  'dmr.modem.enabled': 'text.modem',
  'dmr.modem.port': 'text.settingSerialPortModem',
  'dmr.modem.baud': 'text.settingSpeedModem',
  'dmr.modem.repeater-id': 'text.settingRepeaterIDModem',
  'dmr.modem.duplex': 'text.settingDuplexModem',
  'dmr.modem.color-code': 'text.settingColorCodeModem',
  'dmr.modem.rx-frequency': 'text.settingReceiveFrequencyModem',
  'dmr.modem.tx-frequency': 'text.settingTransmitFrequencyModem',
  'dmr.modem.rx-offset': 'text.settingReceiveOffsetModem',
  'dmr.modem.tx-offset': 'text.settingTransmitOffsetModem',
  'dmr.modem.rf-level': 'text.settingRFLevelModem',
  'dmr.modem.rx-level': 'text.settingReceiveLevelModem',
  'dmr.modem.tx-level': 'text.settingTransmitLevelModem',
  'dmr.modem.rx-dc-offset': 'text.settingReceiveDCOffsetModem',
  'dmr.modem.tx-dc-offset': 'text.settingTransmitDCOffsetModem',
  'dmr.modem.rx-invert': 'text.settingInvertReceiveModem',
  'dmr.modem.tx-invert': 'text.settingInvertTransmitModem',
  'dmr.modem.ptt-invert': 'text.settingInvertPTTModem',
  'dmr.modem.tx-delay': 'text.settingTransmitDelayModem',
  'dmr.modem.dmr-delay': 'text.settingDMRDelayModem',
  'dmr.modem.debug': 'text.settingDebugMessagesModem',
  'dmr.openbridge.enabled': 'text.openbridge',
  'dmr.openbridge.bind': 'text.settingBindAddressOpenBridge',
  'dmr.openbridge.port': 'text.settingPortOpenBridge',
  'dmr.openbridge.server-id': 'text.settingServerIDOpenBridge',
  'dmr.disable-radio-id-validation': 'text.settingTurnOffAllRadioIDChecks',
  'dmr.radio-id-checks.user-id': 'text.dmrIdHas7Digits',
  'dmr.radio-id-checks.callsign': 'text.callsignMatchesDmrId',
  'dmr.radio-id-checks.radio-ids': 'text.addedRadioIds',
  'dmr.radio-id-checks.repeater-ids': 'text.repeaterIds',
  'dmr.radio-id-checks.hotspot-ids': 'text.hotspotIdsStartWithOwnerId',
  'registration': 'text.whoCanRegister',
  'login-backoff': 'text.pauseAnAccountAfter10FailedLogins',
  'http.session-length': 'text.loginLasts',
  'visibility': 'text.visitorsWhoAreNotLoggedInSee',
  'dmr.radio-id-url': 'text.settingRadioIDURL',
  'dmr.repeater-id-url': 'text.settingRepeaterIDURL',
  'dmr.public-address': 'text.publicServerAddress',
  'dmr.retention.messages': 'text.settingKeepMessages',
  'dmr.messages.hold-days': 'text.settingHoldMessagesFor',
  'dmr.messages.hold-max': 'text.mostMessagesHeldForOneUser',
  'dmr.retention.transmissions': 'text.settingKeepLastHeard',
  'dmr.retention.bursts': 'text.settingKeepRawBursts',
  'dmr.positions.min-interval': 'text.shortestReportInterval',
  'dmr.positions.max-retention': 'text.settingLongestPositionRetention',
  'dmr.positions.aprs-is.callsign': 'text.settingAPRSISCallsign',
  'dmr.positions.aprs-is.server': 'text.settingAPRSISServer',
  'dmr.plugins.in-process': 'text.settingPluginsInsideDMRHub',
  'dmr.plugins.enabled': 'text.settingPluginsAsTheirOwnPrograms',
  'dmr.plugins.bind': 'text.settingBindAddressPlugins',
  'dmr.plugins.port': 'text.settingPortPlugins',
  'dmr.plugins.cert-file': 'text.settingCertificateFilePlugins',
  'dmr.plugins.key-file': 'text.settingKeyFilePlugins',
  'dmr.transcoding.ambe-servers': 'text.ambeServers',
  'dmr.drain-timeout': 'text.settingDrainTimeout',
};

/** The name of the setting at path, as Setup shows it; never the path. */
export const settingLabel = (path: string): string => tr(labels[path] ?? 'text.aSetting');

/** A value of a setting, as Setup shows it. */
export const formatValue = (v: unknown): string => {
  if (v === null || v === undefined || v === '') {
    return tr('text.emptyValue');
  }
  if (typeof v === 'boolean') {
    return tr(v ? 'text.onValue' : 'text.offValue');
  }
  if (Array.isArray(v)) {
    if (v.length === 0) {
      return tr('text.noneValue');
    }
    return v.map((e) => {
      const r = asRecord(e);
      return r && typeof r.address === 'string' ? r.address : String(e);
    }).join(', ');
  }
  return String(v);
};

const sources: Record<SettingSource, string> = {
  default: 'text.sourceDefault',
  setup: 'text.sourceSetup',
  file: 'text.sourceFile',
  env: 'text.sourceEnv',
  flag: 'text.sourceFlag',
  generated: 'text.sourceGenerated',
  wizard: 'text.sourceWizard',
};

/** Where the value of a replica comes from, as Setup shows it. */
export const sourceText = (s: SettingSource): string => tr(sources[s] ?? 'text.sourceDefault');

const deployments: Partial<Record<SettingSource, string>> = {
  file: 'text.configFile',
  env: 'text.environment',
  flag: 'text.commandLine',
};

/** The part of the deployment that sets a locked setting. */
export const deploymentPart = (s: SettingSource): string => tr(deployments[s] ?? 'text.theDeployment');

/** Whether the value of a replica is not the one it should run with. */
export const replicaNotInEffect = (setting: Setting, r: ReplicaValue): boolean => {
  if (r.source !== 'setup' && r.source !== 'default') {
    return false;
  }
  const want = setting.saved !== undefined ? setting.saved : setting.default;
  return want !== undefined && JSON.stringify(want) !== JSON.stringify(r.value);
};
