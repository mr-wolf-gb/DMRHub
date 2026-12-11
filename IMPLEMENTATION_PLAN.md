# IMPLEMENTATION_PLAN.md — Task breakdown

Statuses follow `PROJECT_STATUS.md`. A dependent task may start only when its dependencies are
`IMPLEMENTED` or `VERIFIED`, or when this file records a frozen interface contract that removes the
dependency. Do not rewrite a task's acceptance criteria to match a weaker implementation; change the
plan explicitly and record why.

- Baseline: `5e4578724dc797eec1f3a6cea9c991e46173b9fd` (2026-12-01)
- Total tasks: 59
- Audit: `doc/onpc/technical-audit.md`

## 1. Interface contracts (freeze before dependent work)

These contracts are proposals at baseline. The owning task must finalize them, record the decision
here, and only then may parallel frontend/backend work begin.

### 1.1 Radio ID contract (owner: DMR-002)

- Protocol range: `1..16777215` inclusive (`models.MaxDMRID`).
- Roles: `subscriber`, `repeater`, `hotspot`.
- Accepted digit lengths by role:
  - subscriber: 7 or 8
  - repeater: 6, 7 or 8
  - hotspot: 7 or 9 (9 = existing proxy/ESSID form)
- Subscriber and repeater addresses must be `<= 16777215`. The 9-digit hotspot proxy form is an
  internal connection identifier (subscriber ID + 2-digit ESSID), not an on-air address, and is
  exempt from the 24-bit cap.
- Classification is by explicit role at the call site, never by digit count alone.
- Canonical string: unpadded decimal. No leading-zero preservation in numeric storage.
- Error codes (stable, for localization): `invalid_range`, `invalid_length`, `role_mismatch`,
  `not_permitted`, `already_owned`, `external_directory_rejected`.

### 1.2 Auth-key contract (owner: IPSC-002)

- `PUT /api/v1/repeaters/:id/auth-key`, signed-in owner or admin, never app-token-only.
- Request:
  ```json
  { "mode": "keep" }
  { "mode": "manual", "key": "<40 hex chars>" }
  { "mode": "generate" }
  ```
- `keep` is a no-op and the default for edits.
- `manual`: exactly 40 hex chars, case-insensitive input, stored as normalized lowercase hex without
  changing key bytes.
- `generate`: server generates 40 hex chars with the existing generator.
- Response: `{ "changed": true, "rotated_at": "...", "key": "..." }`; `key` is present **only**
  when DMRHub generated it, so the operator can program the repeater once. A manual key is never
  echoed back, and a stored key is never returned by a read.
- After a change: `hub.ReloadRepeater` + `hub.RepeaterSecretChanged(id)`.
- No key material in logs, audit rows, or error messages.

### 1.3 Monitoring event contract (owner: MON-001)

Proposed persisted/streamed event:

```json
{
  "id": "uuid-or-monotonic-id",
  "timestamp": "2026-12-07T16:27:00.000Z",
  "severity": "INFO",
  "category": "connection|authentication|identity|call|packet|routing|system",
  "protocol": "ipsc|mmdvm|openbridge|internal",
  "type": "ipsc.connection.accepted",
  "correlation_id": "optional string",
  "source_ip": "203.0.113.10",
  "source_port": 62031,
  "destination_ip": "198.51.100.5",
  "destination_port": 62031,
  "repeater_id": 13000201,
  "radio_id": 13230034,
  "source_radio_id": 13230034,
  "destination_radio_id": 13230035,
  "talkgroup_id": 1,
  "timeslot": 2,
  "call_type": "group|private",
  "result": "accepted|rejected|unknown|info",
  "reason_code": "auth_response_mismatch",
  "explanation": "human-readable, derived only from known facts",
  "metadata": {}
}
```

Rules:

- Missing values are `null`/omitted, never invented.
- Severity: `DEBUG`, `INFO`, `NOTICE`, `WARNING`, `ERROR`, `CRITICAL`.
- Reason codes are stable identifiers; explanations are localized on the client where practical.
- No voice payloads, no auth keys, no secrets.
- Normal mode excludes per-packet/keepalive noise; diagnostic mode adds packet metadata and is
  time-limited and configurable.
- Bounded queue; dropped events are counted and surfaced, not silently lost.

### 1.4 Localization contract (owner: I18N-002)

- One framework for the SPA, initialized before mount; locale from `localStorage` key `locale`,
  defaulting to the browser language when supported, else `en`.
- Catalog files under `src/lib/i18n/locales/<lang>.json`; namespace by page/feature.
- Key naming: `feature.component.element` in lowerCamel segments, e.g.
  `repeaters.form.authKeyManual`.
- No user-facing literal in a component after that component is migrated.
- Missing-key check fails CI/tests; `fr` must have no missing keys and no accidental English
  fallback (except approved technical identifiers).
- Dates/numbers use the locale-aware formatter, not hardcoded formats.

---

## 2. Core architecture

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| CORE-001 | Audit latest upstream `main` | — | `doc/onpc/technical-audit.md` | Baseline commit, branch, date and canonical repository recorded; placeholder repo discrepancy documented | Remote comparison; inspection notes | A0 | `VERIFIED` |
| CORE-002 | Document current architecture | CORE-001 | `AGENTS.md`, audit doc | Backend, frontend, DB, protocols, real-time, config, tests mapped | Documentation review | A0 | `VERIFIED` |
| CORE-003 | Identify database migration strategy | CORE-001 | audit doc | `gormigrate` strategy, registration points, fresh/upgrade requirements and no-migration assessment for Parts A/B recorded | Migration tests inventory | A0 | `VERIFIED` |

## 3. Radio IDs

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| DMR-001 | Audit all Radio ID validation paths | CORE-002 | audit doc | Every validation/format path listed with evidence; user/repeater/hotspot audited separately | Inspection | A1 | `VERIFIED` |
| DMR-002 | Create central Radio ID helper and freeze contract | DMR-001 | `internal/dmrid`, tests | Single source for range, role lengths, classification, canonical string, error codes; section 1.1 finalized | Unit tests for all roles, boundaries, malformed input | A1 | `TESTED` |
| DMR-003 | Accept 8-digit subscriber IDs end to end | DMR-002 | `internal/userdb`, users controller, frontend settings | 7- and 8-digit IDs accepted; 5/10-digit and >24-bit rejected; leading-zero behavior documented; account/radio association works | API tests + frontend unit; end-to-end add/display | A1 | `TESTED` |
| DMR-004 | Accept 8-digit repeater IDs without hotspot misclassification | DMR-002 | `controllers/v1/repeaters`, enrollment UI | 6/7/8-digit repeaters accepted by explicit role; `13000201` never takes hotspot path; RadioID.net checks optional/overridable | Table tests incl. 6/7/8-digit repeaters and 7/9-digit hotspots | A1 | `TESTED` |
| DMR-005 | Preserve hotspot compatibility | DMR-002 | enrollment backend/frontend, `lib/enroll.ts` | 7-digit and 9-digit proxy hotspots unchanged; ESSID behavior intact | Regression tests | A1 | `TESTED` |
| DMR-006 | End-to-end Radio ID regression tests | DMR-003..005 | integration tests | All acceptance cases from the specification's table pass, including private/group calls, Last Heard, existing 7-digit records | Full listed matrix | A1/A8 | `PARTIALLY_IMPLEMENTED` |

## 4. IPSC authentication

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| IPSC-001 | Audit key generation, storage, retrieval, verification | CORE-002 | audit doc | 40-hex/20-byte format confirmed; storage column and verification path documented; secret exposure points identified | Inspection | A2 | `VERIFIED` |
| IPSC-002 | Freeze auth-key contract and implement manual write path | IPSC-001, DMR-002 | `apimodels/repeater.go`, `authkey.go`, routes | `keep`/`manual`/`generate` modes; owner/admin only; 40-hex validation; no manual key in responses/logs; generated key shown once; restart-preserving; `RepeaterSecretChanged` fired | Unit + API tests; DB persistence; secret-absence assertions | A2 | `TESTED` |
| IPSC-003 | Implement safe add/edit key UI | IPSC-002 | `RepeaterDetailsPage.vue` | Edit defaults to keep; masked manual field; explicit confirmation; generated key shown once with copy action | Vitest for form states | A2/A5 | `TESTED` |
| IPSC-004 | Verify preservation through upgrades and restarts | IPSC-002 | migration/docs | Existing keys survive unrelated edits, restart, upgrade; no schema churn unless justified; rollback notes. SQLite restart + re-migration test and the audit's upgrade/rollback note cover this | Migration/upgrade test; restart test | A2/A8 | `TESTED` |
| IPSC-006 | Edit the color code, timeslots and radio details of a repeater | IPSC-002 | `apimodels/repeater.go`, `repeaters.go`, `radio_test.go`, `RepeaterDetailsPage.vue`, catalogs, `servers/ipsc/server.go`, `hub/repeater_cache.go` | `PATCH /repeaters/:id` takes `color_code` (0–15), `slots` (0–4), `rx_frequency` and `tx_frequency` (Hz), `tx_power` (0–99 W) and `height` (0–999 m) from the owner or an admin; the Radio Configuration card edits all of them and says that IPSC does not report them. Outbound IPSC voice stamps the stored color code on the EMB of voice bursts B–F, so a repeater whose channel differs from the source hotspot's color code sends the call on its own code | Go tests for owner/admin/other-user, out-of-range values and the EMB stamp; i18n test; typecheck, builds; live capture outstanding | A3/A5 | `TESTED` |
| IPSC-007 | Enhanced Privacy (RC4, DMRA 0x21) for calls that stay encrypted | IPSC-006 | `internal/dmr/privacy`, repeater key model + migration, `apimodels/repeater.go`, `repeaters.go`, `servers/ipsc`, `transcode`, `RepeaterDetailsPage.vue`, catalogs | Keys live on the **repeater's key list**, not on a talkgroup: in CPS the privacy key is a property of the channel, and a private call has no talkgroup. Each entry has a name, a key ID (1–255) and a 40-bit key. Ingress: a call whose LC asks for privacy and whose PI header names a configured key ID is decrypted before transcoding (`RC4(key‖MI)`, drop 256, 7 octets per 49-bit frame, 18 frames per superframe, MI advanced through x^32+x^4+x^2+1, silence vector in clear). Egress: a call to a repeater with a key is encrypted, the PI header is sent after the Voice LC Header, the LC privacy bit is set and the next superframe's MI is embedded. A key value is never returned by any API, never logged, and only an owner or an admin may set it. Calls with no matching key stay ciphertext as today. **On-air proof 2026-12-10:** the cipher decrypts the live capture of `13000003` (key ID 35) to speech, pitch continuity 0.72–0.89 against 0.18–0.19 for a wrong key | Unit tests pinned to the three captured PI headers and to independent RC4/LFSR vectors; round-trip encrypt/decrypt; silence pass-through; ingress→egress integration; secret-absence tests on the API, logs and JSON | A3/A5 | `PARTIALLY_IMPLEMENTED` |
| IPSC-008 | Write the embedded next-superframe MI in encrypted voice | IPSC-007 | `internal/dmr/privacy`, `servers/ipsc/privacy.go` | Every superframe of an encrypted outbound call embeds the NEXT superframe's MI as 18 nibbles at on-air bits 71/67/63/59, forming three Golay(24,12) codewords plus a CRC-4, so a radio that joins mid-call decrypts without waiting for the header. Needed only if the DP4401 will not decode hub-encrypted audio. **Implemented** for both directions in `internal/dmr/privacy/iv.go`: `IVNibbles`/`EmbedIV` on egress, `ExtractEmbeddedIV` + `Tracker` on ingress, with the LFSR as fallback when the codewords do not verify | Unit tests for nibble round-trip, rewind, tracker cases and a verified-MI override of a wrong header MI — pass. **On-air check still outstanding**: no radio keyup against the deployed build yet | A3 | `IMPLEMENTED` |
| IPSC-005 | IPSC authentication integration tests | IPSC-002 | `internal/dmr/servers/ipsc` tests, `testutils`, `repeaters/authkey_session_test.go` | Manual key authenticates a real IPSC session; wrong key rejected; rotation ends sessions; 7/8-digit peer IDs work. Server-level tests exist for all four, and `TestAuthKeyFromEndpointLogsInIPSCSession` proves the manual key written through the HTTP endpoint logs a real UDP IPSC session in; the rotation test needs the Docker-backed integration backends | Integration tests | A2 | `IMPLEMENTED` |

## 5. Frontend

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| UI-001 | Audit frontend architecture | CORE-002 | audit doc | Framework, design system, routes, theme, map, services, tests documented | Inspection | A5 | `VERIFIED` |
| UI-002 | Establish modern design system and navigation shell | UI-001 | `src/components/ui`, layout/nav, tokens | Consistent spacing/typography/cards/tables/icons; Monitoring section added; no second component library; light/dark parity | Visual review; lint/build | A5 | `NOT_STARTED` |
| UI-003 | Redesign dashboard | UI-002; MON-001 for live metrics | `src/views/DashboardPage.vue`, router, `AppHeader.vue`, catalogs | New dashboard at `/`: real totals only for connected/total repeaters, users, talkgroups and OpenBridge peers (own totals for members, public talkgroups for visitors), five recent calls, loading/empty/error states, nav entries in both headers, no fabricated data. Events, IPSC/MMDVM status and auth failures still need the MON contracts | Component tests (6 page tests) and Chrome review as admin and visitor; data-mapping tests | A5 | `PARTIALLY_IMPLEMENTED` |
| UI-004 | Redesign repeater management | UI-002, IPSC-003 | repeater list/details/new/connect, talkgroup/timeslot/access forms | Search/sort/filter/pagination/status visibility; logical form grouping; key workflow integrated; destructive confirmations | Vitest + e2e | A5 | `NOT_STARTED` |
| UI-005 | Redesign user and radio management | UI-002, DMR-003 | user list/details/settings | Radio associations, permissions, activity, search/filter; 8-digit IDs displayed correctly | Vitest + e2e | A5 | `NOT_STARTED` |
| UI-006 | Modernize remaining pages | UI-002 | talkgroups, Last Heard, On-Air/positions, events/monitoring, plugins, settings, access control, API admin, system config | Existing functionality and routes preserved; consistent components; responsive tables | Smoke tests per page | A5 | `NOT_STARTED` |
| UI-007 | Complete light/dark and responsive layouts | UI-002 | all views, `useColorMode` | Persisted preference; correct contrast; desktop/tablet/mobile layouts; tables usable on small screens | Visual checks at breakpoints | A5 | `PARTIALLY_IMPLEMENTED` |
| UI-008 | Accessibility and interaction polish | UI-002 | forms, dialogs, tables | Keyboard access, focus management, validation messages, toasts, loading/empty states, tooltips | A11y lint/manual checks | A5 | `NOT_STARTED` |

## 6. Localization

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| I18N-001 | Audit existing localization | CORE-002 | audit doc | Confirmed no i18n layer; theme-only `localStorage` preference documented; all string sources identified | Inspection | A6 | `VERIFIED` |
| I18N-002 | Introduce localization layer and freeze key contract | UI-002 | `src/lib/i18n`, `main.ts`, `package.json` | Framework initialized before mount; locale persistence; fallback policy; section 1.4 finalized; no runtime dependency bloat | Unit tests for init/fallback/persistence | A6 | `TESTED` |
| I18N-003 | Translate the entire interface to French | I18N-002 | locale catalogs, shared shell, auth flow, settings, dashboards, admin, tables, enroll steps, repeater pages, setup menus/state/modem helpers, setup wizard/admin pages | Complete `fr` coverage for every migrated view; setup menus, enroll prose/step tables and repeater pages are keyed | Completeness test; spot review | A6 | `TESTED` |
| I18N-004 | Language selector and preference persistence | I18N-002 | header selector, `src/lib/i18n` | Selector lists `fr` + all existing languages; preference persists across sessions; no language removed | Component test; reload test | A6 | `TESTED` |
| I18N-005 | Localization verification | I18N-003, I18N-004 | test suite, `src/lib/i18n/format.ts` | No missing `fr` keys or placeholders in migrated catalogs; locale-aware date/time/number helpers covered by tests | Automated completeness + formatting tests | A6/A8 | `TESTED` |
| I18N-006 | Localize backend-facing validation messages | I18N-002; DMR-002; IPSC-002 | controllers/apimodels, frontend mapping | Stable error codes or keys; frontend renders localized text; no raw English fallback for mapped errors. `apimodels.Error` carries `code`+`params`; login, repeater auth-key/rotation/enrollment and radio-ID errors are coded and translated; other controllers still answer with English text only | API tests; frontend mapping tests. Covered for the coded endpoints; remaining controllers need the same treatment | A6 | `PARTIALLY_IMPLEMENTED` |

## 7. Map

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| MAP-001 | Audit map implementation | CORE-002 | audit doc | MapLibre/PMTiles, defaults, coordinate order, styling, persistence documented | Inspection | A7 | `VERIFIED` |
| MAP-002 | Tunisia default viewport | MAP-001 | `lib/map/defaults.ts`, `BaseMap.vue` | Default `center: [9.5375, 33.8869]`, `zoom: 6`; no bounds clamp; stored repeater coordinates untouched | Unit test on defaults; visual check | A7 | `TESTED` |
| MAP-003 | Preserve worldwide navigation and saved preferences | MAP-002 | `lib/map/viewport.ts`, `BaseMap.vue`, `PositionsMap.vue` | Pan/zoom worldwide (no bounds clamp); the last viewport is saved in `localStorage` and restored on return, with the data fit skipped so the restored view is not undone; a fresh install still shows Tunisia; a corrupt or out-of-range saved value is discarded. Location search does not exist yet | `viewport` unit tests (round trip, fresh install, malformed, out-of-range, clamping); Chrome check of save on zoom; visual check | A7 | `PARTIALLY_IMPLEMENTED` |
| MAP-004 | Improve repeater markers and status UX | MAP-002 | map components, `PositionsPage.vue`, catalogs | Markers with halo and white stroke for repeaters, radio tracks and latest points; the positions API only returns connected repeaters, so the popover shows the connection time, coordinates, place and talkgroups instead of an invented status; loading card added beside the existing error and anon states; map stacks above the radio list on small screens; popover and window labels localized | PositionsPage tests (18 incl. loading); visual check; viewport persistence check in Chrome | A7 | `IMPLEMENTED` |
| MAP-005 | Map tests | MAP-002..004 | map test suite | Default viewport, no restriction, coordinates unchanged, preference behavior | Vitest | A7 | `PARTIALLY_IMPLEMENTED` |

## 8. Monitoring backend

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| MON-001 | Design and freeze structured event model | CORE-002 | `internal/monitoring`, contract section 1.3 | Typed event, severity/category/protocol/reason enums, correlation field, validation, no secrets; contract finalized. `emitter.go` adds the `Emitter` (identity, timestamp, validation, nil-safe), the `Sink` interface, and the process-wide bounded `Recorder` with non-blocking subscribers that the API and Live Events page will read | Unit tests for validation/serialization, emitter identity/validation, recorder ring and slow subscriber | A3 | `TESTED` |
| MON-002 | Instrument IPSC connection events | MON-001 | `internal/dmr/servers/ipsc` | `ipsc.connection.accepted` on registration, `ipsc.connection.rejected` with `unknown_peer`/`invalid_auth_key` when the key lookup fails, `ipsc.connection.timeout` (`peer_timeout`, WARNING) and `ipsc.connection.closed` (`peer_closed`), all with repeater ID and source address in the process-wide recorder. No separate incoming event, no reconnect event, and the existing `connlog`/slog lines remain | Integration tests register a peer, reject an unknown one and time one out; source address and reason asserted | A3 | `PARTIALLY_IMPLEMENTED` |
| MON-003 | Instrument IPSC authentication events | MON-001, IPSC-002 | IPSC server | `ipsc.auth.succeeded` for a keyed registration and `ipsc.auth.failed` (`auth_response_mismatch`, WARNING) when the signature does not match the key; the tests assert no key material reaches the event or its metadata. No auth-start or auth-timeout event yet | Integration tests with a real signed registration and a wrong key | A3 | `PARTIALLY_IMPLEMENTED` |
| MON-004 | Instrument MMDVM events | MON-001 | `internal/dmr/servers/mmdvm` | `mmdvm.connection.accepted` on session up, `mmdvm.connection.rejected` (`unknown_repeater`/`invalid_auth_key`) before the login, `mmdvm.auth.succeeded/failed` (`auth_response_mismatch`) and `mmdvm.config.accepted/rejected` (`unknown_repeater`/`malformed_packet`), `mmdvm.connection.timeout/closed` and `mmdvm.packet.rejected` for undecodable DMRD/DMRA/DMRG; repeater ID and source address, never a password or token. Call/identity events stay with MON-005/MON-006 | Unit + integration tests | A3 | `TESTED` |
| MON-005 | Instrument Radio ID identity events | MON-001, DMR-002 | protocol servers/hub | Known/unknown/invalid radio; associated/unassociated user; 8-digit safe; source/destination | Integration tests | A3 | `NOT_STARTED` |
| MON-006 | Instrument DMR call events | MON-001 | hub/routing | Group/private received, voice start/end, rejected/dropped/unsupported, unknown talkgroup; no voice payloads | Integration tests | A3 | `NOT_STARTED` |
| MON-007 | Instrument routing and forwarding | MON-001 | hub/rules/storeforward | Decisions, destination repeaters, restrictions (routing/timeslot/access), forwarding, reason codes | Integration tests | A3 | `NOT_STARTED` |
| MON-008 | Persistence, retention, and bounded queue | MON-001 | new model + migration, `internal/retention`, config | Indexed table; configurable retention; automatic cleanup; bounded non-blocking queue; dropped-event counter; exports queryable; critical events preserved | Migration tests; retention tests; backpressure test | A3 | `NOT_STARTED` |
| MON-009 | Event correlation | MON-002..007 | monitoring package, hub metadata | Follow source radio → source repeater → hub → destinations where metadata allows; no invented IDs | Correlation tests | A3 | `NOT_STARTED` |
| MON-010 | Authenticated real-time transport | MON-001, MON-008 | `internal/http/api/websocket`, server routes | Admin-only authenticated WS; filter validation; reconnect/session expiry; no secret exposure. A REST poll (`GET /api/v1/monitoring/events`) now serves the recorder with admin-only auth and validated filters; the WS transport is still missing | Authz tests; reconnect test. Admin/non-admin tests and filter validation tests exist for the REST poll | A3/A4 | `PARTIALLY_IMPLEMENTED` |
| MON-011 | Diagnostic mode and severity control | MON-008 | config, monitoring | Configurable minimum severity; time-limited diagnostic packet metadata; normal mode quiet | Config/unit tests | A3 | `NOT_STARTED` |
| MON-012 | Monitoring backend tests | MON-002..011 | test suite | All listed monitoring test cases for backend behavior | Integration + unit | A3/A8 | `NOT_STARTED` |

## 9. Monitoring frontend

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| MON-013 | Implement Live Events page | MON-010, UI-002 | `src/views/monitoring`, router, nav | Monitoring → Live Events; live updates without refresh; summary indicators from real events; pause/resume; clear visible stream without deleting records. `LiveEventsPage.vue` polls every 2 s, shows real severity counts, pauses/resumes and clears only the page's copy | Component + e2e tests. 7 Vitest tests; no e2e | A4 | `IMPLEMENTED` |
| MON-014 | Implement filters, search, and pagination | MON-013 | monitoring view/service | Severity/category/protocol/result plus repeater/radio/talkgroup ID filters and text search, all server-side and shared with the export; `offset`/`limit` pagination over the newest matches, page-size selector (50/100/200/500) and previous/next in the page. Page 1 keeps streaming and merging; older pages are fixed snapshots of the recorder | Vitest filter and pagination tests | A4 | `TESTED` |
| MON-015 | Event detail inspection and correlation view | MON-013, MON-009 | monitoring view | Inspect full event and related events for one call/session; unavailable fields shown as unavailable | Component tests | A4 | `NOT_STARTED` |
| MON-016 | CSV and JSON export | MON-013 | monitoring service/backend endpoint | Export current filtered set; valid formats; no secrets. `GET /api/v1/monitoring/events/export?format=csv|json` is admin-only, applies the same severity/category/protocol/result/since/q filters over the recorder and answers an attachment; CSV has one column per event field and JSON an array of events; two buttons on the Live Events page download the current filters | Unit tests; format validation. Go tests cover admin auth, filters, CSV escaping, JSON order, bad formats and that no secret columns appear; Vitest covers the service call and both buttons | A4 | `TESTED` |
| MON-017 | Monitoring frontend tests | MON-013..016 | Vitest/Cypress | Live delivery, reconnect, filters, pause/clear, export, authorization error states. Polling delivery, filters, pause/resume, clear, empty, error, 403 and CSV/JSON export are covered by Vitest; reconnect and e2e are missing | Vitest + e2e | A4/A8 | `PARTIALLY_IMPLEMENTED` |

## 10. Testing and release

| ID | Objective | Dependencies | Expected files/components | Acceptance criteria | Test requirements | Agent | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| TEST-001 | Backend regression suite | DMR-006, IPSC-005, MON-012 | Go tests | Full relevant suite passes; failures fixed or recorded as environmental limitations | `go test`, `go vet` | A8 | `NOT_STARTED` |
| TEST-002 | Frontend suite | UI, I18N, MAP, MON frontend | Vitest/Cypress | Typecheck, lint, unit, e2e pass; no weakened checks | `npm run build`, `test:unit`, `lint`, e2e | A8 | `NOT_STARTED` |
| TEST-003 | Database migration tests | MON-008, IPSC-004 | migration tests | Fresh install and upgrade preserve data; rollback documented; SQLite/PostgreSQL/MySQL as supported | Migration tests on available backends | A8 | `NOT_STARTED` |
| TEST-004 | Integration tests | TEST-001..003 | integration suite | IPSC/MMDVM connect, auth, calls, routing, monitoring end to end | Targeted integration runs | A8 | `NOT_STARTED` |
| TEST-005 | Security review | all implementation | audit notes | No secrets exposed; authz on monitoring/keys; no weakened validation; dependency review; migrations safe | Manual review + tests | A8 | `NOT_STARTED` |
| REL-001 | Full production build | TEST-001..005 | `make build` | Binary builds with embedded frontend and generated plugin | Build command output | A8 | `NOT_STARTED` |
| REL-002 | Upgrade documentation | TEST-003 | `doc/onpc/upgrade.md` | Fresh install (make build or local Docker build), in-place upgrade with automatic migration, SQLite/PostgreSQL/MySQL backups, verification order, secret/password-salt warnings | Doc review; SQLite backup/restore drill against the local binary | A8 | `IMPLEMENTED` |
| REL-003 | Rollback documentation | TEST-003 | `doc/onpc/rollback.md` | Database restore per backend (including removing a stale WAL), previous binary/image, what a restore loses, no down-migrations, key/session considerations | Doc review; restore drill restored login and 1/1/1 counts | A8 | `IMPLEMENTED` |
| REL-004 | Release evidence pack | REL-001..003 | `doc/onpc/release-notes.md` | Baseline, changed files, migrations, test/build results, localization coverage, monitoring examples, known limitations, screenshots | Evidence review | A8 | `NOT_STARTED` |
| REL-005 | Vendor the AMBE codec source | IPSC-007 | `third_party/opendmr/`, `tools/ambeserver/build.sh`, `tools/ambeserver/ambeserver.service`, `NOTICE` | Complete OpenDMR source at the deployed pin, including the ONPC codec fixes, lives in the repository; the build has no network or `/opt/opendmr` dependency; GPL-2.0 licence and credits ship with the daemon | Build from the vendored tree, compare the installed binary, run `ambe-server-test.py` | A8 | `VERIFIED` |

## 11. Agent allocation

| Agent | Tasks | Can start when | Notes |
| --- | --- | --- | --- |
| A1 Core/DMR | DMR-002..006 | Immediately (DMR-002) | Freeze section 1.1 first; owns `internal/userdb`, `internal/repeaterdb`, `internal/dmrid`, user/repeater controllers |
| A2 IPSC auth | IPSC-002..005 | DMR-002 contract frozen | Shares repeater controller with A1: sequence A1's controller changes before A2's endpoint, or split files |
| A3 Monitoring backend | MON-001..012 | Immediately (MON-001) | Owns new `internal/monitoring`, protocol servers, monitoring migration/retention |
| A4 Monitoring frontend | MON-013..017 | MON-010 contract + UI-002 shell | Do not start before event JSON is frozen |
| A5 UI system | UI-002..008 | UI-001 | Owns nav, dashboard, page layout; coordinate with A6 on views |
| A6 i18n | I18N-002..006 | UI-002 skeleton | Owns catalog and string extraction; A5 avoids editing strings in pages A6 is extracting |
| A7 Map | MAP-002..005 | Immediately | Disjoint from other work |
| A8 QA/Release | TEST-001..005, REL-001..004 | Feature tasks complete | Also maintains migration/security review |

Safe parallel start: A1 (DMR-002), A3 (MON-001), A7 (MAP-002), A5 (UI-002). A2 waits for the ID
contract; A4 waits for the monitoring contract; A6 waits for the UI shell.

## 12. Sequential gates

1. DMR-002 contract → all 8-digit work.
2. IPSC-002 contract → IPSC UI and integration tests.
3. MON-001 contract → all instrumentation → MON-008 persistence → MON-010 transport → A4 UI.
4. I18N-002 → string extraction → French translations → completeness test.
5. All features → TEST-001..005 → REL-001..004.
