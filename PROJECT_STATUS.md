# PROJECT_STATUS.md — Authoritative project state

> This file is the single source of truth for progress. It must reflect the repository, not an
> optimistic estimate. Update it in the same commit as the work it describes.

## Progress summary

| Metric | Value |
| --- | --- |
| Total tasks | 59 |
| `VERIFIED` | 8 |
| `TESTED` | 13 |
| `IMPLEMENTED` | 2 |
| `IN_PROGRESS` | 0 |
| `PARTIALLY_IMPLEMENTED` | 7 |
| `BLOCKED` | 0 |
| `NOT_STARTED` | 30 |
| Last successful full build | 2026-12-08: frontend production build, `go generate ./internal/plugins/builtin` with TinyGo 0.43.0 (downloaded to `/tmp`, not installed system-wide), and `CGO_ENABLED=0 go build` produced a 117 MB binary that serves the embedded SPA and API. `make build` itself was not run (it also runs `npm ci`). |
| Last successful test run | 2026-12-08: frontend Vitest 774/774 (92 files, run sequentially to avoid intermittent jsdom worker SIGSEGV), lint, typecheck and production build, plus a full Go binary build with the generated built-in plugin. Backend 2026-12-08: `go test` on apimodels and the repeaters controller (auth-key and enrollment code tests), users (skipping the pre-existing `TestRegistrationModes` and `TestRadioIDChecksTurnOnAndOffOneByOne` failures) and auth (`-parallel 1`, skipping the pre-existing `TestLoginBackoffRefusesAnAccountAfterTenFailures` and `TestExpiredLinkDoesNotVerify` failures), plus `go vet` on the four packages. Browser 2026-12-08: Chrome against the local binary checked the first-admin setup, French English switch and reload, login failure toast, Last Heard, repeater list/new, admin nets/messages, the approval table, the new dashboard in French and English, the French positions page including map-load and viewport persistence, and the French repeater list and Last Heard titles with `il y a 2 heures` ages. Backend 2026-12-08: `go test ./internal/monitoring` (emitter/recorder, also with `-race`) and the full `internal/dmr/servers/ipsc` package pass, including the new connection/auth event tests; `go vet` is clean on both. `TestAuthKeyFromEndpointLogsInIPSCSession` (HTTP auth-key endpoint to a real IPSC UDP login) passes in the repeaters package; the rest of that package is flaky in this environment under load (login 401s), and repeated baseline runs without the new test fail more often than with it. |
| Upstream baseline commit | `5e4578724dc797eec1f3a6cea9c991e46173b9fd` |
| Current phase | Phase 3: Parts A/B tested; Tunisia default and monitoring model added; the shell, auth, settings, dashboards/admin, tables, enroll prose, repeater pages and setup menus are translated to French. I18N-006 has started: API error responses carry stable codes that the frontend localizes, covering login, repeater auth-key/rotation/enrollment and radio IDs; the other controllers still return English-only messages. A local binary run and Chrome review closed the table/filter/pagination localization gaps and verified the French UI end to end. The new dashboard (`/`) is the landing page, fed only by existing APIs with French and English strings. The positions page keeps the operator's map viewport, shows a loading state and localizes its labels and popovers. Operator upgrade and rollback instructions now ship in `doc/onpc/`. The monitoring pipeline now has an emitter and a bounded process-wide recorder, and IPSC records structured connection and authentication events (accepted, rejected/unknown peer, timeout, closed, auth succeeded/failed) with tests. |

## Project information

| Field | Value |
| --- | --- |
| Fork repository | https://github.com/mr-wolf-gb/DMRHub |
| Upstream repository | https://github.com/USA-RedDragon/DMRHub (the `DMRHub/DMRHub` org repo is an empty placeholder) |
| Upstream branch | `main` |
| Baseline commit | `5e4578724dc797eec1f3a6cea9c991e46173b9fd` |
| Baseline commit date | 2026-12-01 23:00:15 +0000 |
| Baseline retrieved | 2026-12-07 |
| Current fork branch | `main` |
| Current development version | 0.2.0-onpc.0 (Radio IDs, manual auth key, map default, monitoring model) |
| Go / Node at baseline | Go 1.27.4 / Node 26.14.0 |
| Last updated | 2026-12-08 19:20 UTC |

## Feature tracking

Statuses: `NOT_STARTED`, `IN_PROGRESS`, `PARTIALLY_IMPLEMENTED`, `IMPLEMENTED`, `TESTED`,
`VERIFIED`, `BLOCKED`. `VERIFIED` requires recorded end-to-end evidence, never code alone.

| # | Feature | Status | Assigned agent | Files modified | Completed work | Missing work | Tests | Blockers | Last updated |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | Upstream source audit | `VERIFIED` | A0 lead | `doc/onpc/technical-audit.md` | Baseline resolved to canonical upstream; architecture and code paths audited with file evidence | None for baseline scope | `git ls-remote` comparison; repository inspection | None; placeholder-rel repo documented | 2026-12-07 |
| 2 | Seven-digit compatibility | `TESTED` | A1 | `internal/dmrid`, `internal/userdb` | Shared validator accepts 7-digit subscribers, repeaters and hotspots | PostgreSQL/MySQL runs | `go test ./internal/userdb ./internal/dmrid` | None | 2026-12-07 |
| 3 | Eight-digit user Radio IDs | `TESTED` | A1 | `internal/dmrid`, `internal/userdb`, users controller/UI | 8-digit subscribers accepted through registration/add-radio paths; frontend accepts and displays them | Browser e2e and non-SQLite backends | unit + API + Vitest | None | 2026-12-07 |
| 4 | Eight-digit repeater IDs | `TESTED` | A1 | `internal/dmrid`, repeater controller, `NewRepeaterPage` | 6/7/8-digit repeaters accepted by role; explicit kind supported; 8-digit never hotspots | Browser e2e | enrollment table tests | None | 2026-12-07 |
| 5 | Hotspot compatibility | `TESTED` | A1 | `internal/dmrid`, repeater controller, `lib/enroll.ts` | 9-digit proxy and 7-digit hotspot forms preserved; ESSID behavior untouched | 7-digit-prefix-specific e2e | regression table + Vitest | None | 2026-12-07 |
| 6 | Manual IPSC Auth Key registration | `TESTED` | A2 | `authkey.go`, authkey UI, apimodels, routes, IPSC server tests, `authkey_session_test.go` | keep/manual/generate endpoint, owner/admin authz, 40-hex validation, masked UI, no key in responses/logs; 7/8-digit IPSC peers authenticate with the stored key and reject a wrong key; a key written through `PUT /repeaters/:id/auth-key` now logs a real IPSC session in over UDP (`TestAuthKeyFromEndpointLogsInIPSCSession`) | Browser e2e of the key card; full integration run with PostgreSQL | API tests + Vitest + IPSC server key tests + endpoint-to-session login | Postgres/Docker integration backend unavailable locally | 2026-12-08 |
| 7 | Auth Key preservation during edits | `TESTED` | A2 | `authkey.go`, `repeaters.go`, `repeater_password_test.go` | Keep mode is default; unrelated edits cannot touch the key; explicit replace/generate only; SQLite restart/re-migration test keeps the key | Postgres/MySQL restart evidence | API preservation tests + restart/migration test | Non-SQLite backends unavailable locally | 2026-12-07 |
| 8 | Database compatibility | `PARTIALLY_IMPLEMENTED` | A1/A2 | none (no migration) | Parts A/B reuse existing columns; no schema change needed | PostgreSQL/MySQL verification; upgrade/restart evidence | SQLite-backed API tests | Non-SQLite backends not run | 2026-12-07 |
| 9 | UI modernization | `PARTIALLY_IMPLEMENTED` | A5 | `DashboardPage.vue`, `AppHeader.vue`, `PositionsPage.vue`, `components/map/*`, `lib/map/viewport.ts`, catalogs | Dashboard as the landing page with nav entries in both headers; positions page now has a saved viewport preference (MAP-003 slice), a loading state, localized window labels/status and map popovers with connection time and talkgroups | Design-system consolidation, the remaining page batches, location search on the map | Vitest (dashboard 6, positions 18 incl. loading, viewport 7); typecheck, lint, production build; Chrome check of the French positions page and viewport save | Depends on UI-002 | 2026-12-08 |
| 10 | Dashboard redesign | `PARTIALLY_IMPLEMENTED` | A5 | `DashboardPage.vue`, `router/routes.ts`, `AppHeader.vue`, `store/index.ts`, `en.json`, `fr.json`, `tests/unit/views/DashboardPage.test.ts` | New dashboard at `/` built only from existing APIs: admin cards for connected/total repeaters, users, talkgroups and OpenBridge peers, own repeater/talkgroup cards for members and public talkgroup totals for visitors; five most recent calls with time/type/user/destination; loading, empty and error states; nav entry in both desktop and mobile headers; waits for the shell to resolve the session before calling private endpoints; all strings keyed in English and French | Live metrics/events, auth failures, IPSC/MMDVM status come from the MON contracts; a per-repeater breakdown and charts | Vitest 6/6 for the page (admin totals, connected counting, member and visitor modes, error, empty); typecheck, lint, production build; Chrome review in French and English as an admin and as a visitor | Depends on MON contracts for live metrics | 2026-12-08 |
| 11 | Repeater management redesign | `PARTIALLY_IMPLEMENTED` | A5/A2 | `RepeaterDetailsPage.vue`, `NewRepeaterPage.vue` | Auth-key management card and device-kind selector added | Full list/details/form redesign, responsive work | Vitest (20 page tests, 6 enroll tests) | Depends on UI-002 | 2026-12-07 |
| 12 | User and radio management redesign | `PARTIALLY_IMPLEMENTED` | A5 | `SettingsPage.vue` | Add-radio form accepts 8-digit IDs with 24-bit validation | Full user/radio redesign, filters, responsive tables | Vitest | Depends on UI-002 | 2026-12-07 |
| 13 | French localization | `TESTED` | A6 | `src/lib/i18n/*`, shared shell, auth flow, `SettingsPage`, admin/dashboards, tables, cards, enroll helpers, repeater pages, setup menu/state/modem helpers, setup wizard/admin pages, `apimodels/errors.go`, `auth/login`, repeater auth-key/rotate/enroll, radio-ID endpoints, data-table pagination, table headers/filters | Framework, catalogs, French for the shell, auth pages, settings, and locale-aware date/number helpers; relative ages follow the interface language (`RelativeTimestamp` uses the date-fns French locale, `formatAgo`/`formatAge` use catalog keys, so repeaters show `il y a 2 heures`); page headings, tables, cards, admin views, enroll prose/step tables, repeater pages and setup menus use keys; `apiErrors.*` catalogs render stable backend error codes (login, auth key, rotation, enrollment, radio IDs); table headers, type filters, pagination and empty states are keyed | I18N-006 codes for the remaining controllers (users, auth registration, peers, nets, talkgroups, plugins, settings, TOTP, positions); the fine-grained transmission detail lines in `lib/transmissions.ts` (`Confirmed`, `SAP`, undeliverable prose) are still English | Catalog completeness (1621 keys per locale) + formatting + API-error mapping and Go code tests; Vitest 774/774; lint, typecheck and build pass; Chrome review of setup, login, Last Heard (French title and relative ages), repeaters, admin nets/messages and approval | Transmission detail prose not translated | 2026-12-08 |
| 14 | Language preference persistence | `TESTED` | A6 | `src/lib/i18n/*`, `LanguageSelect.vue`, `main.ts` | Selector in desktop/mobile header; saved under `locale`; reload/browser fallback; `<html lang>` updated | E2E reload check | Vitest persistence + selector tests | No upstream languages existed to retain | 2026-12-07 |
| 15 | Light and dark themes | `IMPLEMENTED` | A5 | none (upstream code) | Theme toggle, `dark` class, persisted `color-mode`, light/dark map styles | UI audit across all pages; contrast/responsive verification | None recorded | None | 2026-12-07 |
| 16 | Tunisia default map viewport | `TESTED` | A7 | `lib/map/defaults.ts`, `BaseMap.vue` | Default `[9.5375, 33.8869]` / zoom 6 in MapLibre order | Visual check in a browser | Vitest defaults test; frontend build | Not visually inspected | 2026-12-07 |
| 17 | Worldwide map navigation | `IMPLEMENTED` | A7 | none (upstream code) | MapLibre has no geographic restriction | Regression test that defaults do not clamp bounds | None recorded | None | 2026-12-07 |
| 18 | Structured backend event logging | `PARTIALLY_IMPLEMENTED` | A3 | `internal/monitoring/event.go` | Typed event model with severity/category/protocol/result/reason codes, validation, secret-free shape | Wire protocol servers to emit events; persistence/transport | `go test ./internal/monitoring` | Not integrated yet | 2026-12-07 |
| 19 | IPSC connection instrumentation | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Connect/reject/timeout/key-change notes via `connlog`; structured `ipsc.connection.accepted/rejected/timeout/closed` events with repeater ID, source address and reason codes in the bounded process-wide recorder | Incoming and reconnect events; correlation ids; remove the duplicate ad-hoc lines | New integration tests for accepted, unknown-peer rejection and timeout + full IPSC package pass | Depends on MON-001 | 2026-12-07 |
| 20 | MMDVM event instrumentation | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Connection-level notes; secret-change session end | Structured parse/auth/packet/call events | Upstream MMDVM tests exist | Depends on MON-001 | 2026-12-07 |
| 21 | Authentication monitoring | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | `wrong_password` per-repeater events; `ipsc.auth.succeeded/failed` events with reason codes and no key material | Auth start/timeout events; MMDVM auth events | New wrong-key integration test asserts no secret in the event | Depends on MON-001 | 2026-12-07 |
| 22 | Unknown device monitoring | `NOT_STARTED` | A3 | — | — | Unknown repeater/hotspot/peer events with reason codes | — | Depends on MON-001 | 2026-12-07 |
| 23 | Unknown Radio ID monitoring | `NOT_STARTED` | A3 | — | — | Known/unknown/invalid radio events; 8-digit safe | — | Depends on DMR-002, MON-001 | 2026-12-07 |
| 24 | Packet acceptance/rejection monitoring | `NOT_STARTED` | A3 | — | — | Structured packet outcomes where the parser can establish them | — | Depends on MON-001 | 2026-12-07 |
| 25 | DMR call monitoring | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Calls persisted; live call WebSocket feed exists | Structured group/private/start/end/forward/reject events | Upstream integration tests exist | Depends on MON-001 | 2026-12-07 |
| 26 | Routing and forwarding monitoring | `NOT_STARTED` | A3 | — | — | Routing decision, forward target, restriction reason | — | Depends on MON-001 | 2026-12-07 |
| 27 | Real-time event transport | `IMPLEMENTED` | A3/A4 | none (upstream code) | Authenticated WebSocket + pub/sub infrastructure exists | Dedicated monitoring channel and authorization | Upstream WebSocket tests exist | Contract not frozen | 2026-12-07 |
| 28 | Live monitoring frontend | `NOT_STARTED` | A4 | — | — | Live Events page, summary indicators, table, pause/clear | — | Depends on MON-010 | 2026-12-07 |
| 29 | Event filtering and searching | `NOT_STARTED` | A4 | — | — | Severity/category/protocol/device/radio/talkgroup/result filters + search | — | Depends on MON-011 | 2026-12-07 |
| 30 | Event persistence and retention | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Repeater connection log has bounded retention via `internal/retention` | General monitoring event store, indexes, cleanup, bounded queue, exports | Upstream retention tests exist | Depends on MON-008 | 2026-12-07 |
| 31 | Monitoring security | `NOT_STARTED` | A3/A8 | — | — | Admin-only auth for REST/WS; filter validation; no secret exposure | — | Depends on MON-010 | 2026-12-07 |
| 32 | Event correlation | `NOT_STARTED` | A3 | — | — | Session/call correlation using best available metadata | — | Depends on MON-001..007 | 2026-12-07 |
| 33 | Backend unit tests | `PARTIALLY_IMPLEMENTED` | A8 | new dmrid/monitoring/authkey/radioid tests | New behavior covered; 8 packages tested green | Full `go test ./...`; PostgreSQL/MySQL; remaining features | `go test` focused suites | Docker backends not run; one pre-existing test failure | 2026-12-07 |
| 34 | Frontend tests | `PARTIALLY_IMPLEMENTED` | A8 | map/enroll/settings/repeater/i18n/setup tests | Vitest 748/748 passing across 88 files; setup menus, enroll prose/step tables and repeater pages keyed in both catalogs (1389 keys each); map, auth-key, 8-digit, locale, catalog and formatting tests; lint, typecheck and production build pass | Cypress e2e | `npm run test:unit`; `npx vitest run --no-file-parallelism` | Cypress binary not installed; parallel jsdom workers intermittently SIGSEGV | 2026-12-08 |
| 35 | Database migration tests | `IMPLEMENTED` | A8 | none (upstream code) | 96 migration files including tests, fresh + upgrade patterns | Tests for the new monitoring table if added | Upstream patterns exist | None | 2026-12-07 |
| 36 | Integration tests | `IMPLEMENTED` | A8 | none (upstream code) | Extensive IPSC/MMDVM/OpenBridge integration suites | ONPC-specific end-to-end cases | Upstream suites exist | May need Docker | 2026-12-07 |
| 37 | Full production build | `IMPLEMENTED` | A8 | `internal/plugins/builtin/builtin.wasm.zst` (generated, gitignored) | TinyGo 0.43.0 built the plugin module, the frontend production build was embedded, and `go build` produced a working binary that served the SPA and API locally | Run the exact `make build` target in CI where TinyGo is installed | Frontend build + `go generate` + `go build`; local run verified over HTTP | TinyGo not installed system-wide (used from `/tmp`) | 2026-12-08 |
| 38 | Final security review | `NOT_STARTED` | A8 | — | — | Secret hygiene, authz, migrations, dependencies, monitoring | — | Blocked until implementation | 2026-12-07 |
| 39 | Documentation | `PARTIALLY_IMPLEMENTED` | A8 | `AGENTS.md`, `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`, `CHANGELOG_DEV.md`, audit | Baseline audit and coordination docs; implementation recorded | Install/upgrade, French, monitoring, operator docs | — | In progress at release | 2026-12-07 |
| 40 | Upgrade and rollback instructions | `IMPLEMENTED` | A8 | `doc/onpc/upgrade.md`, `doc/onpc/rollback.md` | Fresh install, in-place upgrade with the automatic migration and the verification order, backup commands for SQLite/PostgreSQL/MySQL, Docker build-and-replace, rollback with the database restore (and the stale WAL warning), what a restore loses, and why there are no down-migrations | Link the pages from the operator docs index; exercise an upgrade on PostgreSQL/MySQL | Doc review plus a local SQLite backup/restore drill: the restored database kept the admin login and the 1 repeater / 1 user / 1 talkgroup totals | Non-SQLite backends unavailable locally | 2026-12-08 |

## Active file ownership

| Agent | Current task | Owned files | Notes |
| --- | --- | --- | --- |
| A0/A1/A2/A7/A3 (this session) | DMR-002..006, IPSC-002/003, MAP-002, MON-001 | `internal/dmrid/*`, `internal/monitoring/*`, `internal/userdb`, repeater/users controllers, `authkey.go`, `RepeaterDetailsPage.vue`, `NewRepeaterPage.vue`, `SettingsPage.vue`, map defaults | Completed and released; next agents continue at DMR-006, IPSC-004/005, MON-002 |

No implementation task is active. Claim files here before starting.

## Blockers and decisions log

| Date | Item | Decision / status |
| --- | --- | --- |
| 2026-12-07 | Which repository is upstream? | Canonical code is `USA-RedDragon/DMRHub`; `DMRHub/DMRHub` is a README-only placeholder |
| 2026-12-07 | Eight-digit classification | Role must be explicit; digit count alone is insufficient. See audit risk 1 |
| 2026-12-07 | Auth-key storage | Reuse `repeaters.password`; no duplicate column; no migration expected |
| 2026-12-07 | Monitoring transport | Reuse existing authenticated WebSocket + pub/sub; no broker |
| 2026-12-07 | Localization framework | To be chosen in I18N-002; no current i18n layer |
| 2026-12-07 | Auth-key API shape | `PUT /repeaters/:id/auth-key` with `keep`, `manual`, `generate`; response is `{changed, rotated_at}` and never the key |
| 2026-12-07 | Pre-existing test failure | `TestRegistrationModes` (expired invite) fails identically on the untouched baseline; recorded, not fixed in this change |
| 2026-12-07 | Full binary build | Blocked by missing TinyGo, which generates `builtin.wasm.zst`; frontend build and package tests pass |
| 2026-12-08 | Localization scope | `vue-i18n` framework; shell, auth, settings, dashboards/admin, tables, enroll, repeaters and setup menus translated. Backend-facing validation messages remain I18N-006 |
| 2026-12-08 | Backend error contract | API errors may carry `code` (stable, namespaced) and `params` (string map) beside `error`; the frontend resolves `apiErrors.<code>` in the active locale and falls back to `error` only when the code is unknown. Codes never change when English copy is reworded |
| 2026-12-08 | Login error body | A malformed login body used to write a 400 error and then a second 401 body; the handler now returns after the 400 |
