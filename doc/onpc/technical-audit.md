# ONPC DMRHub Fork — Baseline Technical Audit

- **Audit date:** 2026-12-07
- **Auditor:** lead architect (AI agent)
- **Baseline commit:** `5e4578724dc797eec1f3a6cea9c991e46173b9fd`
- **Baseline subject:** `chore: update coverage badge and baseline [skip ci]`
- **Baseline commit date:** 2026-12-01 23:00:15 +0000
- **Fork:** https://github.com/mr-wolf-gb/DMRHub (branch `main`)
- **Canonical upstream:** https://github.com/USA-RedDragon/DMRHub (branch `main`)

## 1. Baseline determination

The specification names `https://github.com/DMRHub/DMRHub` as upstream. That repository's `main`
branch contains a single commit (`dac3d7bd`, "Create README.md") and no source code. The module
path in `go.mod` is `github.com/USA-RedDragon/DMRHub`, the README badges and license point there,
and `git ls-remote https://github.com/USA-RedDragon/DMRHub.git refs/heads/main` returns exactly the
fork's current HEAD (`5e45787…`). The fork is therefore at the latest canonical upstream `main`.
This discrepancy is recorded so no agent later "syncs" to the empty placeholder repository.

The fork's history is 4,290 commits deep and is not a shallow clone of the canonical upstream at
audit time.

## 2. Verified environment

| Tool | Version |
| --- | --- |
| Go | 1.27.4 |
| Node | 26.14.0 |
| npm | 11.21.3 |

`CGO_ENABLED=0 go build ./...` fails at baseline because two embedded artifacts are generated, not
committed:

- `internal/http/server.go:179` → `all:frontend/dist` missing.
- `internal/plugins/builtin/builtin.go:46` → `builtin.wasm.zst` missing.

`make build` produces both (npm build + `go generate ./...`) before compiling. This is a build
prerequisite, not a repository defect.

## 3. Architecture summary

- **Single Go binary.** `main.go` and `cmd/root.go` wire config, database, HTTP server, protocol
  servers, scheduler, retention, and metrics. Deployment is native systemd-friendly; Docker exists
  only as an optional packaging path and is not required.
- **HTTP:** Gin. Public/auth/API routes under `internal/http`; versioned controllers under
  `internal/http/api/controllers/v1`. Existing WebSocket feeds under `internal/http/websocket` and
  `internal/http/api/websocket`, backed by `internal/pubsub` (memory or Redis).
- **Frontend:** Vue 3.5 SPA in `internal/http/frontend`, built with Vite 8, TypeScript 6, Pinia,
  vue-router 5, Tailwind 4, reka-ui, lucide icons, `@tanstack/vue-table`, axios, MapLibre GL 6 with
  PMTiles. The build output is embedded into the Go binary.
- **Database:** GORM over SQLite, PostgreSQL, or MySQL. Schema is maintained by `AutoMigrate` plus
  `gormigrate` migrations in `internal/db/migration` (96 files at baseline, including migration
  tests). `internal/db/migration/migrations.go` is the registration point.
- **Protocols:** `internal/dmr/servers/{ipsc,mmdvm,openbridge}`. Packet parsing and codec work come
  from `github.com/USA-RedDragon/dmrgo/v2`.
- **Existing observability:** structured `log/slog`; Prometheus metrics; `internal/connlog` writes
  per-repeater connection events asynchronously into `repeater_events` with a bounded queue (1024),
  repeat folding, and a `DEBUG` drop message; `internal/retention` purges old records hourly under a
  KV lock.
- **Tests:** 597 Go `_test.go` files, 6 Vitest files, Cypress e2e suites, database-backend tests via
  `dockertest`.

## 4. Requirement-by-requirement findings

### Part A — 7- and 8-digit Radio IDs

| Finding | Evidence |
| --- | --- |
| User IDs are hard-limited to 7 digits (1,000,000–9,999,999). 8-digit IDs are rejected. | `internal/userdb/userdb.go:69` `IsValidUserID`; message "Enter a 7-digit DMR ID" at `internal/http/api/controllers/v1/users/settings.go:292-293` |
| Repeater enrollment accepts only 6-digit IDs. | `internal/http/api/controllers/v1/repeaters/repeaters.go:68` `repeaterIDRegex = ^[0-9]{6}$`, switch at `:451` |
| Hotspot enrollment accepts 7- or 9-digit IDs. | same file `:71` `hotspotRegex = ^([0-9]{7}|[0-9]{9})$`, switch at `:513` |
| An 8-digit repeater ID matches neither branch today and is rejected with "RadioID is invalid". | same file, `default` branch after `:513` |
| RadioID.net repeater validation assumes 6 digits. | `internal/repeaterdb/repeaterdb.go` `IsValidRepeaterID` (100000–999999); config help text at `internal/config/config.go:156` |
| The protocol layer already enforces the true 24-bit range. | `internal/dmr/dmrconst/const.go:105` `MaxDMRAddress = 0xFFFFFF`; `internal/db/models/plugin.go:42-43` `MaxDMRID = 1<<24 - 1`; also enforced in `storeforward`, plugin SDK, and burst validation |
| Frontend repeats the 7-digit assumption. | `internal/http/frontend/src/views/users/SettingsPage.vue:145,310` |
| 9-digit hotspot proxy/ESSID handling is deliberate and must be preserved. | `internal/http/frontend/src/lib/enroll.ts:68` |

**Principal design risk:** classification currently relies on digit count. Simply widening
`hotspotRegex` to 8 digits would make an 8-digit repeater ID (`13000201`) eligible for the hotspot
path, and the hotspot path additionally requires the ID to start with the owner's user ID. Role
must be explicit (repeater vs hotspot vs subscriber) and validation centralized. Do not
blind-replace digit counts.

**Secondary risk:** ONPC IDs are internally allocated and will often not exist in RadioID.net.
`DMR.RadioIDChecks.RepeaterIDs` / `RadioIDs` can reject or demand callsign matches. An external
directory lookup must not be the sole gate for a valid 24-bit ID; ONPC policy needs an explicit,
documented configuration.

**Leading zeros:** IDs are stored as `uint`. DMR IDs are numeric; canonical form is unpadded
decimal. Padding can only be preserved at an external text boundary, and must be documented.

### Part B — Manual IPSC auth key

| Finding | Evidence |
| --- | --- |
| The key is stored in the existing `repeaters.password` column. | `internal/db/models/repeater.go:112` `Password string json:"-" gorm:"<-:create"` |
| Format is 40 hex characters (20 bytes), confirmed. | `internal/http/api/controllers/v1/repeaters/repeaters.go:559` `newSecret` → `utils.RandomHexString(40)`; test asserts length 40 at `repeaters_test.go:163`; parser `ipscauth.ParseKey` at `internal/dmr/servers/ipsc/server.go:243` |
| IPSC authentication uses that key directly. | `internal/dmr/servers/ipsc/server.go:220-247` (`loadPeerAuthKey`, `peerAuthKey{key: [20]byte}`) |
| Key is returned only on creation and explicit rotation. | create response `repeaters.go:537`; rotate response `:632` |
| Ordinary edits cannot overwrite the key. | `gorm:"<-:create"`; `RepeaterPatch` has no password field; `SetRepeaterPassword` uses a targeted `UPDATE` (`internal/db/models/repeater.go:221`); regression test `TestPATCHRepeaterPreservesPassword` exists |
| Rotation ends live sessions across replicas. | `dmrHub.RepeaterSecretChanged(repeaterID)` at `repeaters.go` rotate handler; MMDVM subscription at `internal/dmr/servers/mmdvm/server.go:343` |
| There is no endpoint or UI to enter an existing key. | Repeater create accepts only ID/type/simplex/owner (`internal/http/api/apimodels/repeater.go:26-33`); rotate always generates |
| No duplicate schema is needed for manual keys. | Reuse `password`; `SetRepeaterPassword` already provides the write path |
| Rotation logging does not include the secret. | rotate handler logs `repeaterID` and actor only |

**Conclusion:** Part B is mostly a controlled write path plus UI and tests. Avoid a migration unless
a real requirement appears. Preserve the `RepeaterSecretChanged` signal so a replaced key takes
effect immediately and does not leave old sessions authenticated.

**Upgrade and rollback:** no migration changes `repeaters.password`, so an in-place upgrade keeps
every stored key, and rolling back the binary needs no database change and regenerates nothing.
`TestAnAuthKeySurvivesRestartAndMigration` writes a manual key, closes the pool, and reopens the
same file through `db.MakeDB`, which runs the migration set again as an upgrade would, then reads
the key back unchanged. For a rollback across a release that does add a migration, stop the
service and back up the database first (checkpoint the SQLite WAL and copy the file, or
`mysqldump`/`pg_dump`), restore it with the older binary stopped, and note that keys written after
that backup are lost with the rest of the rows. Never regenerate a key to make a rollback pass.

### Part C — Web UI modernization

| Finding | Evidence |
| --- | --- |
| A design system already exists. | `src/components/ui` (shadcn/reka-ui style), Tailwind 4 tokens, Nunito Sans / Inconsolata fonts, lucide icons |
| Light/dark themes already exist and persist in `localStorage` under `color-mode`. | `src/composables/useColorMode.ts`, `src/components/ModeToggle.vue`, separate map styles in `src/lib/map/styles/{light,dark}.json` |
| There is no dashboard page. | `/` redirects to `/lastheard` (`src/router/routes.ts:57-59`) |
| Page inventory is broad. | Last Heard, messages, positions, settings, repeaters (list/details/new/connect/local groups), users, talkgroups, nets, peers, admin (users, repeaters, talkgroups, nets, plugins, invites, message access, RadioID drift, setup), auth pages |
| Monitoring, events, and system-status pages do not exist. | no matching views; `repeater_events` is shown per repeater only |
| Styling is inconsistent in places. | many components carry large scoped CSS blocks; modernization should consolidate on tokens and `ui` primitives |
| Responsive behavior is not verified. | no baseline visual test evidence |

**Approach:** extend the existing system; do not replace Vue/Vite/Tailwind. Add a dashboard and a
Monitoring navigation section, then modernize pages in ownership-sized batches.

### Part D — French localization

| Finding | Evidence |
| --- | --- |
| There is no i18n framework and no translation catalog. | no `vue-i18n` dependency; no locale files; no `$t(` usage found |
| All user-facing text is hardcoded English across templates, scripts, and API error strings. | e.g. `SettingsPage.vue`, `ModeToggle.vue`, controller error responses |
| Existing preference mechanism is `localStorage` for theme only. | `useColorMode.ts` |

**Approach:** introduce one localization layer (Vue 3-compatible, lightweight), centralize keys,
and translate page-by-page. Backend validation messages are currently returned as English strings;
either localize them client-side by stable error codes or add a server-side message key. Do not
translate protocol identifiers, talkgroup names, callsigns, or technical values.

### Part E — Tunisia map default

| Finding | Evidence |
| --- | --- |
| MapLibre is used with PMTiles; provider is not a third-party keyed service. | `src/components/map/BaseMap.vue`, `src/lib/map/style.ts` |
| Default viewport is the continental US. | `BaseMap.vue:42-44` `center: [-96, 38]`, `zoom: 3` |
| MapLibre coordinate order is `[longitude, latitude]`. | must pass `[9.5375, 33.8869]` for the specified lat/long |
| No persisted user map viewport was found. | no `localStorage`/viewport persistence in map code |
| Repeater coordinates come from stored model fields. | `RepeaterConfiguration.Latitude/Longitude` |

**Approach:** change only the default initial viewport; never restrict panning or clamp bounds;
never rewrite stored coordinates.

### Part F — Real-time monitoring

| Capability | Baseline state |
| --- | --- |
| Structured connection log | Present but per-repeater only: `internal/connlog`, `repeater_events`, kinds such as `connected`, `wrong_password`, `ip_blocked`, `timeout` |
| Async, bounded, folded writes | Present (queue 1024, drop counted only via `DEBUG` log) |
| Retention | Present for `repeater_events` via `internal/retention` |
| Live transport | Present: authenticated WebSockets + pub/sub for calls/repeaters/messages/peers/nets |
| Unified event model with severity/category/protocol/reason code/correlation | Absent |
| IPSC/MMDVM accept/reject/parse instrumentation at all decision points | Partial; connection-level notes exist, packet/call/routing decisions are logged ad hoc |
| Unknown device / unknown radio / invalid packet events | Partial or absent |
| Monitoring persistence with filters and export | Absent |
| Monitoring admin authorization and dedicated API | Absent |
| Live Events UI, filters, pause, export, diagnostic mode | Absent |

**Recommended architecture:** a new `internal/monitoring` package with a typed `Event`, a bounded
in-process broadcaster plus pub/sub fan-out for replicas, an asynchronous batched writer to a new
indexed table, and retention integration. Instrument protocol servers at existing decision points
(accept/reject/auth/packet validation/route/forward) rather than parsing log text. Reuse the
existing authenticated WebSocket stack instead of adding a broker. Keep all monitoring work off the
packet-processing goroutines; define and expose a dropped-event counter at `WARNING`.

**Explicit non-goals:** no raw voice payload persistence, no fabricated packet semantics, no
keepalive flood in normal mode.

### Part G — Coordination

No `AGENTS.md`, `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`, or `CHANGELOG_DEV.md` existed at
baseline. They are created by this audit and are now authoritative.

### Part H — Compatibility and security

- Existing protocols, plugins, OAuth/app tokens, reverse-proxy handling, rate limits, and retention
  must remain intact.
- Secrets currently never appear in `Repeater` JSON (`Password` is `json:"-"`) and are not logged
  by rotation. New key and monitoring code must preserve this.
- The frontend embeds into the binary; frontend build failures block release builds.

## 5. Compatibility and migration assessment

- **Radio IDs:** widening validation is backward compatible for existing 6/7/9-digit records. The
  database stores `uint`; no column widening is needed for 8-digit IDs (well within 32-bit). No
  migration expected for Part A.
- **Auth keys:** reuse `repeaters.password` (text). No migration expected. Confirm behavior on
  SQLite/PostgreSQL/MySQL before declaring no-migration.
- **Monitoring:** new table and indexes; requires a new `gormigrate` migration, retention window,
  and fresh-install support. This is the main schema change in the project.
- **Localization:** frontend-only; no schema change unless language preference is stored per user.
  Prefer `localStorage` first for parity with theme; a user-profile preference is a later option.
- **Map:** frontend-only default change.

## 6. Risks

1. **Misclassification of 8-digit repeater IDs as hotspots** if digit-count regexes are widened
   naively. Mitigation: centralized, role-explicit classification; tests for `13000201`.
2. **RadioID.net coupling** rejects valid ONPC IDs or demands callsign matches. Mitigation:
   documented ONPC configuration and policy; external checks remain optional.
3. **Auth-key leakage** through API responses, audit rows, or logs. Mitigation: write-only key
   endpoint, masked UI, response tests asserting absence.
4. **Session invalidation on key change** must be intentional and immediate. Mitigation: reuse
   `SetRepeaterPassword` + `RepeaterSecretChanged`.
5. **i18n retrofit touching nearly every component** creates merge conflicts between agents.
   Mitigation: page-batched ownership, shared catalog contract, extract-then-translate sequence.
6. **Monitoring load on the packet path.** Mitigation: bounded non-blocking queue, batching,
   aggregation, dropped-event counter, diagnostic mode time limit.
7. **Frontend embedded build** means a broken SPA blocks the Go build. Mitigation: run
   `npm run build` before release builds.
8. **Database integration tests need Docker**, which may be unavailable in agent environments.
   Record the limitation instead of claiming a pass.
9. **Permission drift:** monitoring exposes network topology and identifiers; it must be admin-only
   and authenticated, including WebSocket upgrades.

## 7. Recommended implementation sequence

1. **Foundation:** shared Radio ID package and contract; auth-key write contract; monitoring event
   schema contract. These unlock parallel work.
2. **Part A (DMR IDs):** backend validation + enrollment classification, then frontend messages,
   then end-to-end tests.
3. **Part B (manual auth key):** backend endpoint + authorization + secret hygiene, then add/edit UI,
   then IPSC authentication integration tests.
4. **Part F backend (monitoring):** event model, instrumentation, persistence/retention, transport.
5. **Part C + D + E (UI, i18n, map):** design system/nav, dashboard, page modernization, French
   catalog, Tunisia default. I18N and UI page work can run in parallel only with disjoint file
   ownership.
6. **Monitoring frontend:** Live Events page against the frozen event contract.
7. **Test, security review, release documentation.**

## 8. Parallelization

Safe to run in parallel once contracts are frozen:

- Part A backend vs. Part B backend (different packages; both touch repeater controller → serialize
  the controller edits or split by file).
- Part F backend instrumentation vs. UI design system (disjoint trees).
- French catalog authoring vs. map default (disjoint files) once the i18n layer exists.
- Frontend page batches by route owner (repeaters, users, talkgroups/lastheard, admin).

Must be sequential:

- Shared Radio ID helper → any 8-digit validation change.
- Auth-key API contract → repeater form → end-to-end IPSC test.
- Monitoring event schema → instrumentation → persistence → transport → Live Events page.
- i18n framework and catalog format → page extraction → translation completeness check.

## 9. Proposed agent allocation

| Agent | Scope | Primary files |
| --- | --- | --- |
| A1 — Core/DMR | Shared ID package, user/repeater/hotspot validation, regression tests | `internal/userdb`, `internal/repeaterdb`, `internal/http/api/controllers/v1/repeaters`, `internal/http/api/controllers/v1/users`, new `internal/dmrid` |
| A2 — IPSC auth | Manual key endpoint, UI contract, secret hygiene, IPSC tests | repeater controller/apimodels, `internal/dmr/servers/ipsc`, repeater views |
| A3 — Monitoring backend | Event model, instrumentation IPSC/MMDVM, correlation, persistence/retention | new `internal/monitoring`, `internal/dmr/servers/*`, `internal/db/migration`, `internal/retention`, `cmd/root.go` |
| A4 — Monitoring frontend | Live Events page, filters, export, real-time client | `src/views/monitoring`, `src/services`, `src/router`, websocket API |
| A5 — UI system | Design tokens, navigation, dashboard, page modernization | `src/components`, `src/views`, `src/router` |
| A6 — i18n | Framework, catalog, French translations, selector, completeness test | `src/lib/i18n`, all views/components (string extraction), `package.json` |
| A7 — Map | Tunisia default, marker/status UX, map tests | `src/components/map`, `src/lib/map` |
| A8 — QA/Release | Test matrix, migration tests, security review, build, docs | tests, `doc/onpc`, release docs |

A5 and A6 both touch views; schedule A6's extraction per page after A5's page batch, or have A6 own
string extraction for a page and A5 style it in a follow-up. Record the ownership split in
`IMPLEMENTATION_PLAN.md` before starting.

## 10. Interfaces to freeze before implementation

1. **Radio ID contract:** role enum (subscriber/repeater/hotspot), accepted digit lengths, 24-bit
   cap, canonical string form, classification rule, error codes.
2. **Auth-key contract:** request modes (`keep`/`manual`/`generate`), response shape (never the
   stored key), validation errors, authorization rule.
3. **Monitoring event contract:** field names/types, severity enum, category enum, protocol enum,
   reason codes, correlation key, filter/query parameters, export format, retention config.
4. **Localization contract:** key naming scheme, catalog file format, fallback policy, locale
   persistence key.

These are specified in `IMPLEMENTATION_PLAN.md` under each foundation task.
