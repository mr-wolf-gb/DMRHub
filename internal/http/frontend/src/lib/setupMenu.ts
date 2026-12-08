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

import { ambeServersPayload, type AmbeServerRow } from '@/lib/codec';
import { ipListCount, ipListError } from '@/lib/ipList';
import { PROMPT_VOICES } from '@/lib/prompts';
import { translate as tr } from '@/lib/i18n';
import { formatValue, type Setting, type SetupState } from '@/lib/setupState';

export type Values = Record<string, unknown>;

/** Reads the value of the setting at path from the values on the page. */
export type Read = (path: string) => unknown;

export type FieldKind =
  | 'text'
  | 'number'
  | 'bool'
  | 'select'
  | 'choice'
  | 'list'
  | 'textarea'
  | 'secret'
  | 'seconds'
  | 'minutes'
  | 'hours'
  | 'mhz'
  | 'mode'
  | 'port'
  | 'segment'
  | 'duration';

export type Option = { value: string | number; label: string; description?: string };

/** One setting on a tab of the Setup page. */
export type FieldDef = {
  path: string;
  label: string;
  kind: FieldKind;
  help?: string | ((read: Read) => string);
  /** Links shown after the help, each one a sentence. */
  links?: { text: string; href: string }[];
  options?: Option[];
  show?: (read: Read) => boolean;
  off?: (read: Read) => boolean;
  also?: (value: unknown, read: Read) => [string, unknown][];
  placeholder?: string;
  step?: string;
  uppercase?: boolean;
  required?: boolean;
  /** Lines of a list or a textarea. */
  rows?: number;
  /** Makes a list a list of whole numbers. */
  numbers?: boolean;
  /** Shows the number of entries of a list next to its label. */
  count?: boolean;
  /** Why the value cannot be saved, checked while it is typed. */
  check?: (value: unknown) => string | undefined;
  /** A warning about a value that can be saved. */
  warn?: (read: Read) => string | undefined;
  /** Shows a bool setting on when it is false, for a setting that turns a feature off. */
  invert?: boolean;
  /**
   * A switch in front of a number setting whose 0 is off: off saves 0 and
   * hides the input, on saves value.
   */
  toggle?: { label: string; value: number };
};

export type GridRow = { grid: FieldDef[] };
export type DetailsRow = { details: string; rows: Row[] };
export type TextRow = { text: string | ((read: Read) => string) };
export type Row = FieldDef | GridRow | DetailsRow | TextRow;

export type CardDef = {
  title: string;
  rows: Row[];
  cards?: CardDef[];
  showCards?: (read: Read) => boolean;
  pill?: 'modem';
  custom?: 'modem-test' | 'prompts';
};

export type IntroPart = string | { text: string; to: string };

export type TabGroup = 'Server' | 'Users' | 'DMR' | 'Features';

/** One tab of the Setup page, at /admin/setup#id. */
export type TabDef = {
  id: string;
  group: TabGroup;
  name: string;
  intro: IntroPart[];
  cards: CardDef[];
  custom?: 'transcoding';
  saveNote?: string;
  optional?: boolean;
};

/** A dot on a tab of the Setup menu: unsaved changes, or a setting to fix. */
export type TabMark = 'dirty' | 'error';

export const isGrid = (r: Row): r is GridRow => 'grid' in r;
export const isDetails = (r: Row): r is DetailsRow => 'details' in r;
export const isText = (r: Row): r is TextRow => 'text' in r;
export const isField = (r: Row): r is FieldDef => 'path' in r;

const on = (path: string) => (read: Read) => read(path) === true;

/** Why a list of local talkgroups cannot be saved, or undefined. */
export const localTalkgroupsError = (v: unknown): string | undefined => {
  const lines = (Array.isArray(v) ? v : []).map((e) => String(e).trim()).filter((e) => e !== '');
  const seen = new Set<string>();
  for (const line of lines) {
    const n = Number(line);
    if (!/^\d+$/.test(line) || n < 1 || n > 16777215 || n === 4000) {
      return tr('text.notATalkgroupNumber', { p1: line });
    }
    if (seen.has(line)) {
      return tr('text.inTheListTwice', { p1: line });
    }
    seen.add(line);
  }
  return undefined;
};

const hangHelp = (kind: 'voice' | 'data') =>
  tr('text.hangHelp', { p1: tr(kind === 'voice' ? 'text.voice' : 'text.data') });

const reach: Option[] = [
  {
    value: 'hybrid',
    label: tr("text.hybrid"),
    description:
      tr("text.anyRadioHeardOnARepeaterOfThisNetworkARadioIdThatAUserOwnsCountsOnlyOnTheRepeatersOfThatUserOrTheOnesThatAnAdminTrusts"),
  },
  {
    value: 'members',
    label: tr("text.membersOnly"),
    description: tr("text.onlyTheRadioIdsThatUsersOwnOnTheRepeatersOfTheirOwnerOrTheOnesThatAnAdminTrusts"),
  },
  { value: 'anyone', label: tr("text.anyone"), description: tr("text.anyRadioWhereverDmrhubLastHeardItWithNoOwnerCheck") },
];

const unknown: Option[] = [
  { value: 'drop', label: tr("text.dropTheCallAndLogIt"), description: tr("text.dmrhubLogsTheCallAndSendsItNowhere") },
  { value: 'flood', label: tr("text.sendItToEveryRepeater"), description: tr("text.everyRepeaterAndHotspotOfTheNetworkGetsTheCall") },
];

const sameAsVoice: Option = { value: '', label: tr("text.theSameAsVoiceCalls") };

const transmit: Option[] = [
  { value: 'any', label: tr("text.anyRadio") },
  { value: 'radioid', label: tr("text.radioIdsOnRadioid") },
  { value: 'members', label: tr("text.accountsAndTheirRadioIds") },
];

const contention: Option[] = [
  { value: 'mix', label: tr("text.sendBoth") },
  { value: 'first', label: tr("text.firstTalkerHoldsIt") },
];

const ipModes: Option[] = [
  { value: 'off', label: tr("text.offMode") },
  { value: 'block', label: tr("text.blockListed") },
  { value: 'allow', label: tr("text.allowOnlyListed") },
];

const ipListCard = (key: string, title: string, refused: string): CardDef => {
  const base = `dmr.ip-lists.${key}`;
  const mode = (read: Read) => read(`${base}.mode`);
  return {
    title,
    rows: [
      { path: `${base}.mode`, label: tr('text.mode'), kind: 'segment', options: ipModes },
      {
        path: `${base}.block`, label: tr("text.blockedAddresses"), kind: 'list', rows: 6, count: true, placeholder: '203.0.113.7',
        show: (read) => mode(read) === 'block', check: ipListError,
      },
      {
        path: `${base}.allow`, label: tr("text.allowedAddresses"), kind: 'list', rows: 6, count: true, placeholder: '192.0.2.0/24',
        show: (read) => mode(read) === 'allow', check: ipListError,
        warn: (read) => (ipListCount(read(`${base}.allow`)) === 0 ? tr('text.withNoAddressListedEveryIsRefused', { p1: refused }) : undefined),
      },
    ],
  };
};

/** The tabs of the Setup page, in the order of the menu. */
const registration: Option[] = [
  { value: 'open', label: tr("text.anyone") },
  { value: 'invite', label: tr("text.inviteOnly") },
  { value: 'closed', label: tr("text.nobody") },
];

const visibility: Option[] = [
  { value: 'public', label: tr("text.everything") },
  { value: 'hide-names', label: tr("text.noNamesOrPositions") },
  { value: 'login', label: tr("text.nothing") },
];

const serverDatabase = (read: Read) => read('database.driver') !== 'sqlite';

const checksOn = (read: Read) => read('dmr.disable-radio-id-validation') !== true;

/** Nanoseconds in an hour and in a day, the units of a duration field. */
export const HOUR = 3.6e12;
export const DAY = 24 * HOUR;

/** The unit that shows a duration of n nanoseconds as a whole number. */
export const durationUnit = (n: number): number => (n !== 0 && n % DAY === 0 ? DAY : HOUR);

export const TABS: TabDef[] = [
  {
    id: 'general',
    group: 'Server',
    name: tr("text.general"),
    intro: [tr("text.theNameOfTheNetworkTheLogNewUsersAndTheSecrets")],
    cards: [
      {
        title: tr("text.general"),
        rows: [
          { path: 'network-name', label: tr("text.networkName"), kind: 'text', help: tr("text.theNameOfTheNetworkShownAtTheTopOfEveryPage") },
          {
            path: 'log-level', label: tr("text.logLevel"), kind: 'select', help: tr("text.howMuchDmrhubWritesToItsLog"),
            options: ['debug', 'info', 'warn', 'error'].map((v) => ({ value: v, label: v })),
          },
          {
            path: 'auto-approve-users', label: tr("text.approveNewUsersAtOnce"), kind: 'bool',
            help: tr("text.newUsersCanLogInAsSoonAsTheyRegisterWithNoWaitForAnAdmin"),
          },
        ],
      },
      {
        title: tr("text.secrets"),
        rows: [
          { path: 'secret', label: tr("text.secret"), kind: 'secret', help: tr("text.atLeast15RandomCharacters") },
          { path: 'password-salt', label: tr("text.passwordSalt"), kind: 'secret', help: tr("text.saltForThePasswordHashesOfTheUsersDifferentFromTheSecret") },
          { path: 'hibp-api-key', label: tr("text.haveIBeenPwnedApiKey"), kind: 'secret', help: tr("text.checksNewPasswordsAgainstKnownLeaksEmptyTurnsTheCheckOff") },
        ],
      },
    ],
  },
  {
    id: 'accounts',
    group: 'Users',
    name: tr("text.accounts"),
    intro: [],
    cards: [
      {
        title: tr("text.registration"),
        rows: [{ path: 'registration', label: tr("text.whoCanRegister"), kind: 'segment', options: registration }],
      },
      {
        title: tr("text.radioidChecks"),
        rows: [
          { path: 'dmr.disable-radio-id-validation', label: tr("text.turnOffAllChecks"), kind: 'bool' },
          {
            grid: [
              { path: 'dmr.radio-id-checks.user-id', label: tr("text.dmrIdHas7Digits"), kind: 'bool', show: checksOn },
              { path: 'dmr.radio-id-checks.callsign', label: tr("text.callsignMatchesDmrId"), kind: 'bool', show: checksOn },
              { path: 'dmr.radio-id-checks.radio-ids', label: tr("text.addedRadioIds"), kind: 'bool', show: checksOn },
              { path: 'dmr.radio-id-checks.repeater-ids', label: tr("text.repeaterIds"), kind: 'bool', show: checksOn },
              { path: 'dmr.radio-id-checks.hotspot-ids', label: tr("text.hotspotIdsStartWithOwnerId"), kind: 'bool', show: checksOn },
            ],
          },
        ],
      },
      {
        title: tr("text.logins"),
        rows: [
          { path: 'login-backoff', label: tr("text.pauseAnAccountAfter10FailedLogins"), kind: 'bool' },
          { path: 'http.session-length', label: tr("text.loginLasts"), kind: 'duration' },
        ],
      },
      {
        title: tr("text.visibility"),
        rows: [{ path: 'visibility', label: tr("text.visitorsWhoAreNotLoggedInSee"), kind: 'segment', options: visibility }],
      },
      {
        title: tr('text.listenOnlyMonitor'),
        rows: [
          {
            path: 'listen.listeners', label: tr("text.listenersAtOnce"), kind: 'number',
            toggle: { label: tr("text.letVisitorsListenInDmrhubRadio"), value: 200 },
            help: tr("text.visitorsWithNoAccountHearOneTalkgroupAtATimeAndCannotTalkTheLimitIsForEachServer"),
            warn: (read) => (read('visibility') === 'login' && Number(read('listen.listeners')) > 0
              ? tr("text.visitorsSeeNothingSoNobodyCanListen")
              : undefined),
          },
          {
            path: 'listen.per-address', label: tr("text.listenersFromOneAddress"), kind: 'number', show: (read) => Number(read('listen.listeners')) > 0,
            help: tr("text.forEachServer0IsNoLimit"),
          },
        ],
      },
    ],
  },
  {
    id: 'http',
    group: 'Server',
    name: tr("text.http"),
    intro: [tr("text.theUrlOfTheSiteRobotsTxtAndTheWebServer")],
    cards: [
      {
        title: tr("text.site"),
        rows: [
          {
            path: 'http.canonical-host', label: tr("text.siteUrl"), kind: 'text', placeholder: 'https://dmrhub.example.org',
            help: tr("text.theUrlThatPeopleUseToReachThisSite"),
            check: (v) => (String(v ?? '').trim() === '' ? 'Required.' : undefined),
          },
          {
            path: 'http.robots-txt.mode', label: tr("text.robotsTxt"), kind: 'select',
            options: [
              { value: 'disabled', label: tr("text.askSearchEnginesNotToIndexTheSite") },
              { value: 'allow', label: tr("text.letSearchEnginesIndexTheSite") },
              { value: 'custom', label: tr("text.useMyOwnRobotsTxt") },
            ],
          },
          { path: 'http.robots-txt.content', label: tr("text.robotsTxtContent"), kind: 'textarea', show: (read) => read('http.robots-txt.mode') === 'custom' },
        ],
      },
      {
        title: tr("text.webServer"),
        rows: [
          { path: 'http.bind', label: tr("text.bindAddress"), kind: 'text', help: tr("text.theAddressThatTheWebServerListensOn") },
          { path: 'http.port', label: tr('text.port'), kind: 'number', help: tr("text.theTcpPortOfTheWebServer") },
          { path: 'http.trusted-proxies', label: tr("text.trustedProxies"), kind: 'list', help: tr("text.addressesOfTheReverseProxiesInFrontOfDmrhubOneForEachLine") },
          { path: 'http.cors.enabled', label: tr("text.allowOtherSitesToCallTheApiCors"), kind: 'bool' },
          {
            path: 'http.cors.extra-hosts', label: tr("text.otherAllowedOrigins"), kind: 'list',
            help: tr("text.oneForEachLineSuchAsHttpsRadioExampleOrg"), show: on('http.cors.enabled'),
          },
        ],
      },
    ],
  },
  {
    id: 'database',
    group: 'Server',
    name: tr("text.database"),
    intro: [tr("text.whereDmrhubKeepsItsDataTheSetupSettingsAmongThem")],
    cards: [
      {
        title: tr("text.database"),
        rows: [
          {
            path: 'database.driver', label: tr("text.driver"), kind: 'select',
            help: tr("text.sqliteForSmallNetworksAndTestsPostgresqlOrMysqlForMoreThanOneReplica"),
            options: [
              { value: 'sqlite', label: tr("text.sqlite") },
              { value: 'postgres', label: tr("text.postgresql") },
              { value: 'mysql', label: tr("text.mysqlOrMariadb") },
            ],
          },
          { path: 'database.database', label: tr("text.database"), kind: 'text', help: tr("text.theNameOfTheDatabaseOrThePathOfTheSqliteFile") },
          {
            grid: [
              { path: 'database.host', label: tr('text.host'), kind: 'text', show: serverDatabase },
              { path: 'database.port', label: tr('text.port'), kind: 'number', show: serverDatabase },
              { path: 'database.username', label: tr('text.username'), kind: 'text', show: serverDatabase },
              { path: 'database.password', label: tr('text.password'), kind: 'secret', show: serverDatabase },
            ],
          },
          { path: 'database.extra-parameters', label: tr("text.extraParameters"), kind: 'list', help: tr("text.addedToTheConnectionOneForEachLine") },
        ],
      },
    ],
  },
  {
    id: 'redis',
    group: 'Server',
    name: tr("text.redis"),
    intro: [tr("text.redisSharesCallsAndStateBetweenReplicas")],
    cards: [
      {
        title: tr("text.redis"),
        rows: [
          { path: 'redis.enabled', label: tr("text.useRedis"), kind: 'bool', help: tr("text.redisIsNeededForMoreThanOneReplica") },
          { path: 'redis.host', label: tr('text.host'), kind: 'text' },
          { path: 'redis.port', label: tr('text.port'), kind: 'number' },
          { path: 'redis.password', label: tr('text.password'), kind: 'secret' },
        ],
      },
    ],
  },
  {
    id: 'smtp',
    group: 'Server',
    name: tr("text.smtp"),
    intro: [tr("text.theMailServerThatDmrhubSendsEmailThrough")],
    cards: [
      {
        title: tr('text.email'),
        rows: [
          { path: 'smtp.enabled', label: tr("text.sendEmail"), kind: 'bool', help: tr("text.forPasswordResetsAndNoticesToUsers") },
          { path: 'smtp.host', label: tr("text.smtpHost"), kind: 'text' },
          { path: 'smtp.port', label: tr("text.smtpPort"), kind: 'number' },
          {
            path: 'smtp.tls', label: tr("text.tls"), kind: 'select',
            options: [
              { value: 'none', label: tr('text.none') },
              { value: 'starttls', label: tr("text.starttls") },
              { value: 'implicit', label: tr("text.implicitTls") },
            ],
          },
          {
            path: 'smtp.auth-method', label: tr("text.authentication"), kind: 'select',
            options: [
              { value: 'none', label: tr('text.none') },
              { value: 'plain', label: tr("text.plain") },
              { value: 'login', label: tr('text.login') },
            ],
          },
          { path: 'smtp.username', label: tr('text.username'), kind: 'text' },
          { path: 'smtp.password', label: tr('text.password'), kind: 'secret' },
          { path: 'smtp.from', label: tr("text.fromAddress"), kind: 'text' },
        ],
      },
    ],
  },
  {
    id: 'metrics',
    group: 'Server',
    name: tr("text.metricsAndPprof"),
    intro: [tr("text.monitoringAndDebuggingListeners")],
    cards: [
      {
        title: tr("text.metrics"),
        rows: [
          { path: 'metrics.enabled', label: tr("text.serveMetrics"), kind: 'bool', help: tr("text.prometheusMetricsOnTheirOwnPort") },
          { path: 'metrics.bind', label: tr("text.bindAddress"), kind: 'text' },
          { path: 'metrics.port', label: tr('text.port'), kind: 'number' },
          { path: 'metrics.trusted-proxies', label: tr("text.trustedProxies"), kind: 'list' },
          { path: 'metrics.otlp-endpoint', label: tr("text.otlpEndpoint"), kind: 'text', help: tr("text.whereDmrhubSendsItsTracesEmptySendsNone") },
        ],
      },
      {
        title: tr("text.pprof"),
        rows: [
          { path: 'pprof.enabled', label: tr("text.servePprof"), kind: 'bool', help: tr("text.profilesForDebuggingLeaveOffUnlessADmrhubDeveloperAsksForThem") },
          { path: 'pprof.bind', label: tr("text.bindAddress"), kind: 'text', show: on('pprof.enabled') },
          { path: 'pprof.port', label: tr('text.port'), kind: 'number', show: on('pprof.enabled') },
          { path: 'pprof.trusted-proxies', label: tr("text.trustedProxies"), kind: 'list', show: on('pprof.enabled') },
        ],
      },
    ],
  },
  {
    id: 'dmr',
    group: 'DMR',
    name: tr("text.dmrAndMmdvm"),
    intro: [tr("text.hotspotsMmdvmhostDmrgatewayDroidstarAndHblinkConnectToTheMmdvmServer")],
    cards: [
      {
        title: tr("text.mmdvmServer"),
        rows: [
          { path: 'dmr.mmdvm.bind', label: tr("text.bindAddress"), kind: 'text', help: tr("text.theAddressThatTheMmdvmServerListensOn") },
          { path: 'dmr.mmdvm.port', label: tr('text.port'), kind: 'number', help: tr("text.theUdpPortThatHotspotsConnectTo") },
          {
            path: 'dmr.public-address', label: tr("text.publicServerAddress"), kind: 'text', placeholder: 'dmr.example.org',
            help: tr("text.theHostNameOrIpAddressThatHotspotsAndRepeatersConnectToEmptyUsesTheHostNameOfTheSiteUrl"),
          },
        ],
      },
      {
        title: tr('text.radioIds'),
        rows: [
          { path: 'dmr.radio-id-url', label: tr("text.radioIdList"), kind: 'text', help: tr("text.inTheFormatOfRadioidNet") },
          { path: 'dmr.repeater-id-url', label: tr("text.repeaterIdList"), kind: 'text', help: tr("text.inTheFormatOfRadioidNet") },
        ],
      },
      {
        title: tr("text.records"),
        rows: [
          { path: 'dmr.retention.transmissions', label: tr("text.keepLastHeardDays"), kind: 'number', help: tr("text.0KeepsThemForever") },
          { path: 'dmr.retention.bursts', label: tr("text.keepRawBurstsDays"), kind: 'number', help: tr("text.0KeepsThemForever") },
        ],
      },
      {
        title: tr("text.replicas"),
        rows: [
          {
            path: 'dmr.drain-timeout', label: tr("text.handOverTimeSeconds"), kind: 'number',
            help: tr("text.howLongAReplicaThatStopsKeepsServingWhileOtherReplicasTakeOverShorterThanTheStopTimeOfTheOrchestrator0StopsAtOnce"),
          },
        ],
      },
    ],
  },
  {
    id: 'ipsc',
    group: 'DMR',
    name: tr("text.ipsc"),
    intro: [tr("text.motorolaRepeatersSuchAsTheXpr8400AndSlr5500ConnectOverIpscUsersEnrollThemAsMotorolaIpsc")],
    cards: [
      {
        title: tr("text.ipscServer"),
        rows: [
          { path: 'dmr.ipsc.enabled', label: tr("text.acceptMotorolaRepeatersIpsc"), kind: 'bool' },
          { path: 'dmr.ipsc.bind', label: tr("text.bindAddress"), kind: 'text', show: on('dmr.ipsc.enabled') },
          { path: 'dmr.ipsc.port', label: tr('text.port'), kind: 'number', help: tr("text.theUdpPortThatMotorolaRepeatersConnectTo"), show: on('dmr.ipsc.enabled') },
          {
            path: 'dmr.ipsc.network-id', label: tr('text.networkId'), kind: 'number', required: true,
            help: tr("text.theDmrIdThatThisServerUsesTowardIpscRepeatersRequired"), show: on('dmr.ipsc.enabled'),
          },
          { path: 'dmr.ipsc.call-hang-hold', label: tr("text.hangTimeAfterVoiceSeconds"), kind: 'seconds', step: '0.1', help: hangHelp('voice'), show: on('dmr.ipsc.enabled') },
          { path: 'dmr.ipsc.data-hang-hold', label: tr("text.hangTimeAfterDataSeconds"), kind: 'seconds', step: '0.1', help: hangHelp('data'), show: on('dmr.ipsc.enabled') },
        ],
      },
    ],
  },
  {
    id: 'openbridge',
    group: 'DMR',
    name: tr("text.openbridge"),
    intro: [
      tr("text.otherServersSuchAsFreedmrAndHblinkLinkWithOpenbridgeAddEachOneOnThe"),
      { text: tr('text.peers'), to: '/admin/peers' },
      tr("text.pageWithItsRules"),
    ],
    cards: [
      {
        title: tr("text.openbridgeServer"),
        rows: [
          { path: 'dmr.openbridge.enabled', label: tr("text.acceptOpenbridgePeers"), kind: 'bool' },
          { path: 'dmr.openbridge.bind', label: tr("text.bindAddress"), kind: 'text', show: on('dmr.openbridge.enabled') },
          { path: 'dmr.openbridge.port', label: tr('text.port'), kind: 'number', help: tr("text.theUdpPortOfOpenbridgeLinks"), show: on('dmr.openbridge.enabled') },
          {
            path: 'dmr.openbridge.server-id', label: tr("text.serverId"), kind: 'number', show: on('dmr.openbridge.enabled'),
            help: tr("text.theServerIdOf4To7DigitsThatDmrhubSendsToFreedmrPeers0SendsTheNetworkIdOfEachPeer"),
          },
        ],
      },
    ],
  },
  {
    id: 'webtransport',
    group: 'DMR',
    name: tr("text.webtransport"),
    intro: [tr("text.hotspotsAndRadiosThatRunInAWebBrowserConnectOverWebtransportItUsesTheBindAddressOfTheMmdvmServer")],
    cards: [
      {
        title: tr("text.browserRadios"),
        rows: [
          {
            path: 'dmr.mmdvm.webtransport.enabled', label: tr("text.acceptBrowserHotspotsAndRadios"), kind: 'bool',
            help: tr("text.suchAsDmrhubRadioTheyLogInWithAHotspotIdAndPasswordLikeAnyOtherHotspot"),
            links: [{ text: tr("text.openDmrhubRadio"), href: 'https://radio.dmrhub.net' }],
          },
          {
            path: 'dmr.mmdvm.webtransport.port', label: tr('text.port'), kind: 'number', show: on('dmr.mmdvm.webtransport.enabled'),
            help: tr("text.theUdpPortThatBrowsersConnectToItMustDifferFromTheMmdvmPort"),
          },
          {
            path: 'dmr.mmdvm.webtransport.cert-file', label: tr("text.certificateFile"), kind: 'text', placeholder: '/tls/tls.crt',
            show: on('dmr.mmdvm.webtransport.enabled'),
            help: tr("text.emptyMakesDmrhubUseShortLivedCertificatesOfItsOwnWhichBrowsersAcceptWithNoSetup"),
          },
          {
            path: 'dmr.mmdvm.webtransport.key-file', label: tr("text.keyFile"), kind: 'text', placeholder: '/tls/tls.key',
            show: on('dmr.mmdvm.webtransport.enabled'), help: tr("text.theKeyOfTheCertificateFile"),
          },
          {
            path: 'dmr.mmdvm.webtransport.allowed-origins', label: tr("text.allowedWebPages"), kind: 'list', show: on('dmr.mmdvm.webtransport.enabled'),
            help: tr("text.originsOfThePagesThatMayConnectOneForEachLineSuchAsHttpsRadioExampleOrgEmptyAllowsEveryPage"),
          },
        ],
      },
    ],
  },
  {
    id: 'modem',
    group: 'DMR',
    name: tr("text.modem"),
    intro: [
      tr("text.dmrhubCanDriveAnMmdvmModemBoardSuchAsAnMmdvmHsHatAnMmdvmRepeaterBoardOrADvmegaOnASerialPort"),
    ],
    saveNote: tr("text.savingRestartsTheModemCallsOnItStopForAFewSeconds"),
    cards: [
      {
        title: tr("text.modem"),
        pill: 'modem',
        rows: [
          { path: 'dmr.modem.enabled', label: tr('text.enabled'), kind: 'bool', help: tr("text.turnThisOnInOneServerOnlyTheOneThatTheBoardIsPluggedInto") },
        ],
        showCards: on('dmr.modem.enabled'),
        cards: [
          {
            title: tr('text.connection'),
            rows: [
              {
                grid: [
                  { path: 'dmr.modem.port', label: tr("text.serialPort"), kind: 'port', placeholder: '/dev/ttyAMA0' },
                  {
                    path: 'dmr.modem.baud', label: tr("text.portSpeed"), kind: 'select', help: tr("text.115200ForAlmostEveryBoard"),
                    options: [9600, 19200, 38400, 57600, 115200, 230400, 460800, 921600].map((b) => ({ value: b, label: String(b) })),
                  },
                ],
              },
              {
                path: 'dmr.modem.repeater-id', label: tr('text.repeaterId'), kind: 'number', required: true,
                help: tr("text.theIdOfThisHotspotOrRepeaterOnTheNetworkIfNoRepeaterHasThisIdDmrhubMakesOneAndAnAdminAssignsItsOwner"),
              },
              {
                path: 'dmr.modem.duplex', label: tr('text.mode'), kind: 'mode',
                also: (v, read) => (v === true ? [] : [
                  ['dmr.modem.tx-frequency', read('dmr.modem.rx-frequency')],
                  ['dmr.modem.beacons.enabled', false],
                ]),
              },
            ],
          },
          {
            title: tr("text.radio"),
            rows: [
              {
                grid: [
                  {
                    path: 'dmr.modem.rx-frequency', label: tr("text.receiveFrequencyMhz"), kind: 'mhz', required: true,
                    also: (v, read) => (read('dmr.modem.duplex') === true ? [] : [['dmr.modem.tx-frequency', v]]),
                  },
                  { path: 'dmr.modem.tx-frequency', label: tr("text.transmitFrequencyMhz"), kind: 'mhz', required: true, show: on('dmr.modem.duplex') },
                ],
              },
              {
                grid: [
                  {
                    path: 'dmr.modem.color-code', label: tr('text.colorCode2'), kind: 'select', help: tr("text.radiosMustUseTheSameColorCode"),
                    options: Array.from({ length: 16 }, (_, i) => ({ value: i, label: String(i) })),
                  },
                  { path: 'dmr.modem.rf-level', label: tr("text.transmitPower"), kind: 'number', step: 'any', help: tr("text.onBoardsThatSetTheirPowerSuchAsMmdvmHsHats") },
                ],
              },
              {
                grid: [
                  { path: 'dmr.modem.rx-offset', label: tr("text.receiveOffsetHz"), kind: 'number', help: tr("text.correctionForTheFrequencyErrorOfTheBoard") },
                  { path: 'dmr.modem.tx-offset', label: tr("text.transmitOffsetHz"), kind: 'number', help: tr("text.correctionForTheFrequencyErrorOfTheBoard") },
                ],
              },
              {
                details: tr("text.advancedRadioSettings"),
                rows: [
                  {
                    grid: [
                      { path: 'dmr.modem.rx-level', label: tr("text.receiveLevel"), kind: 'number', step: 'any' },
                      { path: 'dmr.modem.tx-level', label: tr("text.transmitLevel"), kind: 'number', step: 'any' },
                      { path: 'dmr.modem.rx-dc-offset', label: tr("text.receiveDcOffset"), kind: 'number' },
                      { path: 'dmr.modem.tx-dc-offset', label: tr("text.transmitDcOffset"), kind: 'number' },
                      { path: 'dmr.modem.tx-delay', label: tr("text.transmitDelayMs"), kind: 'number' },
                      { path: 'dmr.modem.dmr-delay', label: tr("text.receiveDelayOfARepeaterSymbols"), kind: 'number', show: on('dmr.modem.duplex') },
                    ],
                  },
                  { path: 'dmr.modem.rx-invert', label: tr("text.invertTheReceiveAudio"), kind: 'bool' },
                  { path: 'dmr.modem.tx-invert', label: tr("text.invertTheTransmitAudioMostBoardsNeedThis"), kind: 'bool' },
                  { path: 'dmr.modem.ptt-invert', label: tr("text.invertThePttOutput"), kind: 'bool' },
                  {
                    path: 'dmr.modem.rssi-mapping-file', label: tr("text.rssiMappingFile"), kind: 'text', placeholder: '/etc/dmrhub/RSSI.dat',
                    help: tr("text.anRssiDatFileInTheMmdvmhostFormatWhichTurnsTheSignalReadingOfTheBoardIntoDbmWithoutItTheSignalStrengthOfCallsIsNotShown"),
                    links: [
                      { text: tr("text.getTheRssiDatOfMmdvmhost"), href: 'https://github.com/g4klx/MMDVM-Host/blob/master/RSSI.dat' },
                      { text: tr("text.howToFillItIn"), href: 'https://github.com/USA-RedDragon/DMRHub/blob/main/doc/admin/modem.md#signal-strength-rssi' },
                    ],
                  },
                  { path: 'dmr.modem.debug', label: tr("text.logTheDebugMessagesOfTheBoard"), kind: 'bool' },
                ],
              },
            ],
          },
          {
            title: tr("text.stationId"),
            rows: [
              {
                path: 'dmr.modem.cw-id.enabled', label: tr("text.sendAMorseStationId"), kind: 'bool',
                help: tr("text.theIdGoesOutOnlyWhileTheChannelIsIdleTheFirstGoesOutAQuarterOfTheTimeAfterTheBoardConnectsOrACallEnds"),
              },
              {
                grid: [
                  {
                    path: 'dmr.modem.cw-id.callsign', label: tr('text.callsign'), kind: 'text', uppercase: true, required: true,
                    help: tr("text.lettersDigitsSpacesAnd"), show: on('dmr.modem.cw-id.enabled'),
                  },
                  { path: 'dmr.modem.cw-id.time', label: tr("text.minutesBetweenIds"), kind: 'number', help: tr("text.1To1440"), show: on('dmr.modem.cw-id.enabled') },
                ],
              },
            ],
          },
          {
            title: tr("text.beacons"),
            rows: [
              {
                path: 'dmr.modem.beacons.enabled', label: tr("text.keyUpTheTransmitterAtIntervalsWhileTheChannelIsIdle"), kind: 'bool',
                off: (read) => read('dmr.modem.duplex') !== true,
                help: (read) => (read('dmr.modem.duplex') === true
                  ? tr("text.beaconsLetRadiosThatRoamFindTheRepeater")
                  : tr("text.beaconsLetRadiosThatRoamFindTheRepeaterOnlyARepeaterSendsThemChooseRepeaterModeToTurnThemOn")),
              },
              {
                grid: [
                  {
                    path: 'dmr.modem.beacons.interval', label: tr("text.secondsBetweenBeacons"), kind: 'number',
                    show: (read) => read('dmr.modem.duplex') === true && read('dmr.modem.beacons.enabled') === true,
                  },
                  {
                    path: 'dmr.modem.beacons.duration', label: tr("text.secondsPerBeacon"), kind: 'number',
                    show: (read) => read('dmr.modem.duplex') === true && read('dmr.modem.beacons.enabled') === true,
                  },
                ],
              },
            ],
          },
          { title: tr("text.testTheModem"), rows: [], custom: 'modem-test' },
        ],
      },
    ],
  },
  {
    id: 'transcoding',
    group: 'DMR',
    name: tr("text.transcoding"),
    intro: [tr("text.ambeServersConvertCallsBetweenCodec2AndAmbeWithNoServerCallsPassThroughInTheirOwnCodec")],
    custom: 'transcoding',
    cards: [],
  },
  {
    id: 'iplists',
    group: 'DMR',
    name: tr("text.ipLists"),
    intro: [],
    cards: [
      ipListCard('mmdvm', tr("text.mmdvmHotspotsAndRepeaters"), tr("text.hotspotAndRepeater")),
      ipListCard('webtransport', tr("text.browserRadios"), tr("text.browserRadio")),
      ipListCard('ipsc', tr("text.motorolaIpscRepeaters"), tr("text.ipscRepeater")),
      ipListCard('openbridge', tr("text.openbridgePeersTitle"), tr("text.peerSingular")),
    ],
  },
  {
    id: 'routing',
    group: 'DMR',
    name: tr("text.routing"),
    intro: [],
    cards: [
      {
        title: tr("text.dynamicTalkgroups"),
        rows: [
          { path: 'dmr.routing.disable-dynamic-links', label: tr("text.dynamicLinks"), kind: 'bool', invert: true },
          {
            path: 'dmr.routing.dynamic-timeout', label: tr("text.timeoutMinutes"), kind: 'minutes', help: tr("text.0Never"),
            show: (read) => read('dmr.routing.disable-dynamic-links') !== true,
          },
        ],
      },
      {
        title: tr("text.transmissions"),
        rows: [
          { path: 'dmr.routing.transmit', label: tr("text.whoMayTransmit"), kind: 'segment', options: transmit },
          {
            path: 'dmr.routing.max-transmission', label: tr("text.longestTransmissionSeconds"), kind: 'seconds',
            toggle: { label: tr("text.limitTransmissionLength"), value: 180e9 },
          },
          { path: 'dmr.routing.contention', label: tr("text.twoTalkersAtOnce"), kind: 'segment', options: contention },
          {
            path: 'dmr.routing.on-air-unlock', label: tr("text.onAirUnlockHours"), kind: 'hours', step: 'any',
            help: tr("text.howLongARightCodeUnlocksARadioIdOnItsTimeslot"),
          },
        ],
      },
      {
        title: tr("text.spokenRefusals"),
        custom: 'prompts',
        rows: [
          { path: 'dmr.routing.spoken-refusals', label: tr("text.tellTheRadioWhyItsCallWasRefused"), kind: 'bool' },
          {
            path: 'dmr.routing.prompt-voice', label: tr('text.voice'), kind: 'select', options: PROMPT_VOICES,
            help: tr("text.usersCanPickTheirOwnVoiceInSettings"), show: on('dmr.routing.spoken-refusals'),
          },
          {
            path: 'dmr.routing.prompt-service-id', label: tr("text.serviceId"), kind: 'number',
            help: tr("text.theIdThatThePromptsComeFromAsAPrivateCall"), show: on('dmr.routing.spoken-refusals'),
          },
        ],
      },
      {
        title: tr('text.talkgroups'),
        rows: [
          { path: 'dmr.routing.auto-create-talkgroups', label: tr("text.createUnknownTalkgroups"), kind: 'bool' },
          { path: 'dmr.routing.ephemeral-talkgroups', label: tr("text.ephemeral"), kind: 'bool', show: on('dmr.routing.auto-create-talkgroups') },
          {
            path: 'dmr.routing.ephemeral-ttl', label: tr("text.lifetimeHoursAfterTheLastCall"), kind: 'hours', step: 'any',
            show: (read) => read('dmr.routing.auto-create-talkgroups') === true && read('dmr.routing.ephemeral-talkgroups') === true,
          },
          {
            path: 'dmr.routing.local-talkgroups', label: tr("text.localTalkgroups"), kind: 'list', numbers: true, rows: 3, count: true,
            placeholder: '9',
            help: tr("text.oneForEachLineACallToOneOfThemStaysInTheLocalGroupOfItsRepeater"),
            check: localTalkgroupsError,
          },
        ],
      },
      {
        title: tr('text.repeaters'),
        rows: [{ path: 'dmr.repeater-quota', label: tr("text.repeatersForEachUser"), kind: 'number', help: tr("text.0NoLimit") }],
      },
    ],
  },
  {
    id: 'positions',
    group: 'Features',
    name: tr("text.positionsAndAprs"),
    intro: [tr("text.ownersTurnOnPositionTrackingForEachRadioTheseAreTheLimitsAndTheAprsIsLoginThatSendsThePositionsOn")],
    cards: [
      {
        title: tr("text.limitsForOwners"),
        rows: [
          {
            path: 'dmr.positions.min-interval', label: tr("text.shortestReportInterval"), kind: 'select',
            help: tr("text.theShortestIntervalThatAnOwnerCanPickForARadio"),
            options: [5, 10, 15, 30, 60].map((m) => ({ value: m, label: tr('text.nMinutes', { p1: m }) })),
          },
          {
            path: 'dmr.positions.max-retention', label: tr("text.longestRetentionDays"), kind: 'number',
            help: tr("text.theLongestTimeThatAnOwnerCanKeepThePositionsOfARadio1To365"),
          },
        ],
      },
      {
        title: tr("text.aprsIs"),
        rows: [
          {
            path: 'dmr.positions.aprs-is.callsign', label: tr("text.aprsIsCallsign"), kind: 'text',
            help: tr("text.theCallsignWithSsidThatTheHubLogsInToAprsIsAsEmptySendsNothingToAprsIs"),
          },
          { path: 'dmr.positions.aprs-is.server', label: tr("text.aprsIsServer"), kind: 'text', help: tr("text.asHostPort") },
        ],
      },
    ],
  },
  {
    id: 'messages',
    group: 'Features',
    name: tr("text.messages"),
    intro: [tr("text.textAndDataMessagesBetweenRadios")],
    cards: [
      {
        title: tr("text.messages"),
        rows: [
          {
            path: 'dmr.retention.messages', label: tr("text.keepMessagesDays"), kind: 'number',
            help: tr("text.textAndDataMessagesWithTheirRawBytes0KeepsThemForever"),
          },
        ],
      },
      {
        title: tr('text.storeAndForward'),
        rows: [
          {
            path: 'dmr.messages.hold-days', label: tr("text.holdMessagesForDays"), kind: 'number',
            help: tr("text.howLongDmrhubKeepsATextForARadioThatIsOffTheAir1To365"),
          },
          {
            path: 'dmr.messages.hold-max', label: tr("text.mostMessagesHeldForOneUser"), kind: 'number',
            help: tr("text.dmrhubHoldsNoMoreTextsForAUserWhoHasThisManyWaiting1To1000"),
          },
        ],
      },
    ],
  },
  {
    id: 'plugins',
    group: 'Features',
    name: tr('text.plugins'),
    intro: [
      tr("text.pluginsAnswerTheCallsToTheIdsThatAnAdminGivesThemAddAndAssignThemOnThe"),
      { text: tr('text.plugins'), to: '/admin/plugins' },
      tr("text.page"),
    ],
    cards: [
      {
        title: tr("text.wherePluginsRun"),
        rows: [
          {
            path: 'dmr.plugins.in-process', label: tr("text.runPluginsInsideDmrhub"), kind: 'bool',
            help: tr("text.theParrotTheLocationServerAndTheUploadedPluginsTurnItOffOnlyWhenEveryPluginRunsAsItsOwnProgram"),
          },
        ],
      },
      {
        title: tr("text.pluginListener"),
        rows: [
          { path: 'dmr.plugins.enabled', label: tr("text.acceptPluginsThatRunAsTheirOwnPrograms"), kind: 'bool' },
          { path: 'dmr.plugins.bind', label: tr("text.bindAddress"), kind: 'text' },
          { path: 'dmr.plugins.port', label: tr('text.port'), kind: 'number', help: tr("text.theTcpPortThatPluginsConnectTo") },
          {
            path: 'dmr.plugins.cert-file', label: tr("text.certificateFile"), kind: 'text',
            help: tr("text.emptyUsesACertificateThatDmrhubMakesPluginsCheckItByItsFingerprint"),
          },
          { path: 'dmr.plugins.key-file', label: tr("text.keyFile"), kind: 'text' },
        ],
      },
    ],
  },
  {
    id: 'pcroute',
    group: 'Features',
    name: tr("text.privateCallRouting"),
    optional: true,
    intro: [tr("text.whereDmrhubSendsACallOrMessageToOneRadioItGoesToTheRepeaterOrHotspotWhereDmrhubLastHeardThatRadio")],
    cards: [
      {
        title: tr("text.voiceCalls"),
        rows: [
          { path: 'dmr.private-calls.voice.reach', label: tr("text.whoAPrivateCallCanReach"), kind: 'choice', options: reach },
          { path: 'dmr.private-calls.voice.unknown', label: tr("text.whenDmrhubDoesNotKnowWhereTheRadioIs"), kind: 'choice', options: unknown },
          {
            path: 'dmr.private-calls.voice.max-age', label: tr("text.lastHeardAgeLimitMinutes"), kind: 'minutes',
            help: tr("text.callsGoToWhereDmrhubLastHeardTheRadioWithALimitARadioNotHeardForLongerCountsAsUnknown0IsNoLimit"),
          },
        ],
      },
      {
        title: tr("text.textMessagesAndData"),
        rows: [
          { path: 'dmr.private-calls.data.reach', label: tr("text.whoATextMessageCanReach"), kind: 'choice', options: [sameAsVoice, ...reach] },
          { path: 'dmr.private-calls.data.unknown', label: tr("text.whenDmrhubDoesNotKnowWhereTheRadioIs"), kind: 'choice', options: [sameAsVoice, ...unknown] },
          {
            path: 'dmr.private-calls.data.max-age', label: tr("text.lastHeardAgeLimitMinutes"), kind: 'minutes',
            help: tr("text.0UsesTheLimitOfVoiceCallsANegativeNumberIsNoLimit"),
          },
        ],
      },
    ],
  },
];

/** The paths under obj, read one part of path at a time. */
export const getAt = (obj: unknown, path: string): unknown => {
  let cur: unknown = obj;
  for (const part of path.split('.')) {
    if (typeof cur !== 'object' || cur === null || Array.isArray(cur)) {
      return undefined;
    }
    cur = (cur as Record<string, unknown>)[part];
  }
  return cur;
};

/** Sets the value at path in obj, with the objects on the way. */
export const setAt = (obj: Values, path: string, value: unknown): void => {
  const parts = path.split('.');
  let cur: Values = obj;
  for (const part of parts.slice(0, -1)) {
    const next = cur[part];
    if (typeof next !== 'object' || next === null || Array.isArray(next)) {
      cur[part] = {};
    }
    cur = cur[part] as Values;
  }
  cur[parts[parts.length - 1] as string] = value;
};

export const clone = <T>(v: T): T => (v === undefined ? v : JSON.parse(JSON.stringify(v)) as T);

const rowFields = (rows: Row[]): FieldDef[] => rows.flatMap((r) => {
  if (isGrid(r)) {
    return r.grid;
  }
  if (isDetails(r)) {
    return rowFields(r.rows);
  }
  if (isField(r)) {
    return [r];
  }
  return [];
});

const cardFields = (cards: CardDef[]): FieldDef[] =>
  cards.flatMap((c) => [...rowFields(c.rows), ...cardFields(c.cards ?? [])]);

/** The settings of a tab. */
export const tabFields = (tab: TabDef): FieldDef[] => cardFields(tab.cards);

export const AMBE_SERVERS = 'dmr.transcoding.ambe-servers';

/** The paths of the settings that the Save of a tab saves. */
export const tabPaths = (tab: TabDef): string[] =>
  tab.custom === 'transcoding' ? [AMBE_SERVERS] : tabFields(tab).map((f) => f.path);

/**
 * The errors of the shown settings of tab that their checks find, by
 * path.
 */
export const tabCheckErrors = (tab: TabDef, read: Read): Record<string, string> => {
  const out: Record<string, string> = {};
  for (const f of tabFields(tab)) {
    if (!f.check || (f.show && !f.show(read))) {
      continue;
    }
    const e = f.check(normalize(f, read(f.path)));
    if (e) {
      out[f.path] = e;
    }
  }
  return out;
};

/** The tabs that the menu shows: an optional tab needs its settings. */
export const visibleTabs = (state: SetupState): TabDef[] =>
  TABS.filter((t) => !t.optional || tabPaths(t).some((p) => p in state.settings));

/** The tabs of the setup wizard: Database first, then the menu. */
export const wizardTabs = (state: SetupState): TabDef[] => {
  const tabs = visibleTabs(state);
  return [...tabs.filter((t) => t.id === 'database'), ...tabs.filter((t) => t.id !== 'database')];
};

/** The tab that holds the setting at path. */
export const tabOfPath = (path: string): TabDef | undefined => TABS.find((t) => tabPaths(t).includes(path));

/** The tab of a URL hash, such as #ipsc; the first tab for any other. */
export const tabOfHash = (hash: string, tabs: TabDef[]): TabDef => {
  const id = hash.replace(/^#/, '');
  return tabs.find((t) => t.id === id) ?? (tabs[0] as TabDef);
};

const numeric = (f: FieldDef) => f.options !== undefined && typeof f.options[0]?.value === 'number';

const toNumber = (v: unknown): number => {
  const n = typeof v === 'number' ? v : Number(v);
  return Number.isFinite(n) ? n : 0;
};

/** The value of a field as the config API takes it. */
export const normalize = (f: FieldDef, v: unknown): unknown => {
  switch (f.kind) {
    case 'bool':
    case 'mode':
      return v === true;
    case 'number':
    case 'seconds':
    case 'minutes':
    case 'hours':
    case 'mhz':
    case 'duration':
      return toNumber(v);
    case 'list': {
      const lines = Array.isArray(v) ? v.map((e) => String(e).trim()).filter((e) => e !== '') : [];
      return f.numbers ? lines.map(Number) : lines;
    }
    case 'select':
    case 'choice':
      if (numeric(f)) {
        return toNumber(v);
      }
      return v === undefined || v === null ? '' : String(v);
    default:
      return v === undefined || v === null ? '' : String(v);
  }
};

type AmbeServerValue = { address: string; calls: number };

const ambeServersOf = (v: unknown): AmbeServerValue[] =>
  Array.isArray(v)
    ? ambeServersPayload(v.map((r) => {
      const row = (typeof r === 'object' && r !== null ? r : {}) as Partial<AmbeServerRow>;
      return { address: String(row.address ?? ''), calls: row.calls ?? 0 };
    }))
    : [];

const fieldOf = (tab: TabDef, path: string): FieldDef | undefined => tabFields(tab).find((f) => f.path === path);

const valueFor = (tab: TabDef, path: string, values: Values): unknown => {
  if (path === AMBE_SERVERS) {
    return ambeServersOf(getAt(values, path));
  }
  const f = fieldOf(tab, path);
  return f ? normalize(f, getAt(values, path)) : getAt(values, path);
};

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** Whether the page holds changes to the settings of tab that are not saved. */
export const tabDirty = (tab: TabDef, original: Values, edited: Values): boolean =>
  tabPaths(tab).some((p) => !same(valueFor(tab, p, original), valueFor(tab, p, edited)));

/**
 * The config to save for tab: the saved config, with the values of the page
 * for the settings of tab only. The hub never sends a secret, so a secret
 * goes out only when the page changed it: the hub keeps a secret that the
 * payload lacks, and clears one that it sets to empty.
 */
export const tabPayload = (tab: TabDef, original: Values, edited: Values): Values => {
  const out = clone(original);
  for (const p of tabPaths(tab)) {
    if (fieldOf(tab, p)?.kind === 'secret' && same(getAt(edited, p), getAt(original, p))) {
      continue;
    }
    setAt(out, p, valueFor(tab, p, edited));
  }
  return out;
};

/**
 * The config to save for every tab at once: the saved config, with the
 * values of the page for the settings of each tab that has changes.
 */
export const allPayload = (original: Values, edited: Values): Values => {
  let out = clone(original);
  for (const t of TABS) {
    if (tabDirty(t, original, edited)) {
      out = tabPayload(t, out, edited);
    }
  }
  return out;
};

/**
 * The values of fresh, with the values of edited for the settings of the
 * dirty tabs other than saved, so that a Save keeps the changes on the
 * other tabs.
 */
export const keepEdits = (fresh: Values, original: Values, edited: Values, saved: TabDef | null): Values => {
  const out = clone(fresh);
  for (const t of TABS) {
    if (t === saved || !tabDirty(t, original, edited)) {
      continue;
    }
    for (const p of tabPaths(t)) {
      setAt(out, p, clone(getAt(edited, p)));
    }
  }
  return out;
};

export type ChipKind = 'default' | 'setup' | 'lock' | 'boot' | 'generated' | 'wizard' | 'differ' | 'not-in-effect';
export type Chip = { kind: ChipKind; text: string; code?: string };

/** The chips that say where the value of a setting comes from. */
export const sourceChips = (s: Setting | undefined): Chip[] => {
  if (!s) {
    return [];
  }
  const out: Chip[] = [];
  switch (s.source) {
    case 'env':
      out.push({ kind: 'lock', text: tr("text.environment"), code: s.origin });
      break;
    case 'flag':
      out.push({ kind: 'lock', text: tr("text.commandLine"), code: s.origin });
      break;
    case 'file':
      out.push({ kind: 'lock', text: tr("text.configFile") });
      break;
    case 'setup':
      out.push({ kind: 'setup', text: tr('text.savedInSetup') });
      break;
    case 'generated':
      out.push({ kind: 'generated', text: tr("text.madeByDmrhub") });
      break;
    case 'wizard':
      out.push({ kind: 'wizard', text: tr("text.setByTheSetupWizard") });
      break;
    default:
      out.push({ kind: 'default', text: tr('text.default') });
  }
  if (s.start_only && !s.editable && !s.locked && s.source !== 'generated' && s.source !== 'wizard') {
    out.push({ kind: 'boot', text: tr('text.readAtStart') });
  }
  if (s.disagree) {
    out.push({ kind: 'differ', text: tr("text.replicasDiffer") });
  }
  if (s.not_in_effect) {
    out.push({ kind: 'not-in-effect', text: tr('text.notInEffect') });
  }
  return out;
};

/** Whether Setup cannot change the setting; one it does not know it can. */
export const fieldLocked = (s: Setting | undefined): boolean => s !== undefined && !s.editable;

/** Whether nothing on tab can change while DMRHub runs. */
export const tabReadOnly = (tab: TabDef, state: SetupState): boolean => {
  const paths = tabPaths(tab).filter((p) => p in state.settings);
  return paths.length > 0 && paths.every((p) => fieldLocked(state.settings[p]));
};

/** Whether every setting of tab takes effect at start only. */
export const tabStartOnly = (tab: TabDef, state: SetupState): boolean => {
  const paths = tabPaths(tab).filter((p) => p in state.settings);
  return paths.length > 0 && paths.every((p) => state.settings[p]?.start_only === true);
};

/** A value of a field, as the notes of the Setup page show it. */
export const shownValue = (f: FieldDef, v: unknown): string => {
  const n = normalize(f, v);
  switch (f.kind) {
    case 'seconds':
      return tr('text.nSeconds', { p1: (n as number) / 1e9 });
    case 'minutes':
      return tr('text.nMinutes', { p1: (n as number) / 6e10 });
    case 'hours':
      return tr('text.nHours', { p1: (n as number) / 3.6e12 });
    case 'mhz':
      return `${((n as number) / 1e6).toFixed(4)} MHz`;
    case 'duration': {
      const unit = durationUnit(n as number);
      const count = (n as number) / unit;
      return tr(unit === DAY ? 'text.nDays' : 'text.nHours', { p1: count });
    }
    case 'mode':
      return n ? tr('text.repeaterDuplex') : tr('text.hotspotSimplex');
    case 'select':
    case 'choice':
      return f.options?.find((o) => o.value === n)?.label ?? formatValue(n);
    default:
      return formatValue(n);
  }
};

/**
 * The default of a setting saved in Setup, as the "Use the default" note
 * shows it, while the value on the page differs from it; undefined when
 * the note does not show.
 */
export const defaultNote = (f: FieldDef, s: Setting | undefined, value: unknown): string | undefined => {
  if (f.required || !s || !s.editable || s.source !== 'setup' || s.default === undefined) {
    return undefined;
  }
  if (same(normalize(f, value), normalize(f, s.default))) {
    return undefined;
  }
  return shownValue(f, s.default);
};

/** The value of an input for the value of a field. */
export const inputValue = (f: FieldDef, v: unknown): string => {
  switch (f.kind) {
    case 'seconds':
      return String(toNumber(v) / 1e9);
    case 'minutes':
      return String(toNumber(v) / 6e10);
    case 'hours':
      return String(toNumber(v) / 3.6e12);
    case 'mhz':
      return toNumber(v) === 0 ? '' : (toNumber(v) / 1e6).toFixed(4);
    case 'list':
      return Array.isArray(v) ? v.join('\n') : '';
    case 'number':
      return v === undefined || v === null || v === '' ? '0' : String(v);
    default:
      return v === undefined || v === null ? '' : String(v);
  }
};

/** The value of a field for the text of its input. */
export const fromInput = (f: FieldDef, text: string): unknown => {
  switch (f.kind) {
    case 'seconds':
      return Math.round(Number(text) * 1e9) || 0;
    case 'minutes':
      return Math.round(Number(text) * 6e10) || 0;
    case 'hours':
      return Math.round(Number(text) * 3.6e12) || 0;
    case 'mhz':
      return Math.round(Number(text) * 1e6) || 0;
    case 'list':
      return text.split('\n');
    case 'number':
      return text === '' ? '' : Number(text);
    case 'select':
    case 'choice':
      return numeric(f) ? Number(text) : text;
    default:
      return f.uppercase ? text.toUpperCase() : text;
  }
};
