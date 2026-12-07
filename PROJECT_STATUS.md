# PROJECT_STATUS.md — Authoritative project state

> This file is the single source of truth for progress. It must reflect the repository, not an
> optimistic estimate. Update it in the same commit as the work it describes.

## Progress summary

| Metric | Value |
| --- | --- |
| Total tasks | 59 |
| `VERIFIED` | 8 |
| `TESTED` | 0 |
| `IMPLEMENTED` | 0 |
| `IN_PROGRESS` | 0 |
| `PARTIALLY_IMPLEMENTED` | 1 |
| `BLOCKED` | 0 |
| `NOT_STARTED` | 50 |
| Last successful full build | None recorded. Baseline requires generated `frontend/dist` and `builtin.wasm.zst`; `make build` not yet run. |
| Last successful test run | None recorded |
| Upstream baseline commit | `5e4578724dc797eec1f3a6cea9c991e46173b9fd` |
| Current phase | Phase 1–2 complete (audit + coordination files). Implementation not started. |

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
| Current development version | 0.1.0-onpc.0 (coordination baseline, no functional changes) |
| Go / Node at baseline | Go 1.27.4 / Node 26.14.0 |
| Last updated | 2026-12-07 16:27 UTC |

## Feature tracking

Statuses: `NOT_STARTED`, `IN_PROGRESS`, `PARTIALLY_IMPLEMENTED`, `IMPLEMENTED`, `TESTED`,
`VERIFIED`, `BLOCKED`. `VERIFIED` requires recorded end-to-end evidence, never code alone.

| # | Feature | Status | Assigned agent | Files modified | Completed work | Missing work | Tests | Blockers | Last updated |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | Upstream source audit | `VERIFIED` | A0 lead | `doc/onpc/technical-audit.md` | Baseline resolved to canonical upstream; architecture and code paths audited with file evidence | None for baseline scope | `git ls-remote` comparison; repository inspection | None; placeholder-rel repo documented | 2026-12-07 |
| 2 | Seven-digit compatibility | `IMPLEMENTED` | A1 | none (upstream code) | Upstream accepts 7-digit user IDs and 7-digit hotspots | ONPC regression coverage; re-run against fork | Upstream tests exist; not yet run for this project | None | 2026-12-07 |
| 3 | Eight-digit user Radio IDs | `NOT_STARTED` | A1 | — | — | Central validation, backend acceptance, frontend messages, tests | — | Depends on DMR-002 | 2026-12-07 |
| 4 | Eight-digit repeater IDs | `NOT_STARTED` | A1 | — | — | Role-explicit enrollment class, RadioID.net policy, tests | — | Depends on DMR-002 | 2026-12-07 |
| 5 | Hotspot compatibility | `IMPLEMENTED` | A1 | none (upstream code) | 7-digit and 9-digit proxy hotspot behavior exists; ESSID handling in frontend | Regression tests proving no misclassification after DMR changes | Upstream behavior only | Must not widen by digit count | 2026-12-07 |
| 6 | Manual IPSC Auth Key registration | `NOT_STARTED` | A2 | — | — | Write endpoint, authorization, validation, UI mode, IPSC use | — | Depends on IPSC-002 contract | 2026-12-07 |
| 7 | Auth Key preservation during edits | `IMPLEMENTED` | A2 | none (upstream code) | `gorm:"<-:create"` + targeted `SetRepeaterPassword`; PATCH cannot change key | Confirm under new manual-key UI; add explicit regression tests | `TestPATCHRepeaterPreservesPassword` exists upstream | None | 2026-12-07 |
| 8 | Database compatibility | `NOT_STARTED` | A1/A2 | — | Audit assessed no migration expected for Parts A/B | Verify SQLite/PostgreSQL/MySQL; monitoring migration separate | — | Awaiting implementation | 2026-12-07 |
| 9 | UI modernization | `NOT_STARTED` | A5 | — | — | Design-system consolidation, navigation, page batches | — | Depends on UI-002 | 2026-12-07 |
| 10 | Dashboard redesign | `NOT_STARTED` | A5 | — | — | New operational dashboard from real data only | — | Depends on MON contracts for live metrics | 2026-12-07 |
| 11 | Repeater management redesign | `NOT_STARTED` | A5/A2 | — | — | List/details/forms modernization + auth-key workflow | — | Depends on IPSC-003 | 2026-12-07 |
| 12 | User and radio management redesign | `NOT_STARTED` | A5 | — | — | List/details/radio associations, 8-digit display | — | Depends on DMR-002 | 2026-12-07 |
| 13 | French localization | `NOT_STARTED` | A6 | — | — | Framework, catalog, complete `fr` translations | — | Depends on I18N-002 | 2026-12-07 |
| 14 | Language preference persistence | `NOT_STARTED` | A6 | — | — | Selector + persistence; all upstream languages retained | — | Depends on I18N-002 | 2026-12-07 |
| 15 | Light and dark themes | `IMPLEMENTED` | A5 | none (upstream code) | Theme toggle, `dark` class, persisted `color-mode`, light/dark map styles | UI audit across all pages; contrast/responsive verification | None recorded | None | 2026-12-07 |
| 16 | Tunisia default map viewport | `NOT_STARTED` | A7 | — | — | Default `[9.5375, 33.8869]` / zoom 6 | — | None | 2026-12-07 |
| 17 | Worldwide map navigation | `IMPLEMENTED` | A7 | none (upstream code) | MapLibre has no geographic restriction | Regression test that defaults do not clamp bounds | None recorded | None | 2026-12-07 |
| 18 | Structured backend event logging | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | `connlog` writes folded per-repeater events; `slog` structured logging | Unified typed event model, severity/category/protocol/reason codes | `connlog` tests exist upstream | Contract not yet frozen | 2026-12-07 |
| 19 | IPSC connection instrumentation | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Connect/reject/timeout/key-change notes via `connlog` | Structured accept/reject/unknown-peer events with reasons and correlation | Upstream IPSC tests exist | Depends on MON-001 | 2026-12-07 |
| 20 | MMDVM event instrumentation | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | Connection-level notes; secret-change session end | Structured parse/auth/packet/call events | Upstream MMDVM tests exist | Depends on MON-001 | 2026-12-07 |
| 21 | Authentication monitoring | `PARTIALLY_IMPLEMENTED` | A3 | none (upstream code) | `wrong_password` per-repeater events | Authentication start/success/failure/timeout events, never secrets | — | Depends on MON-001 | 2026-12-07 |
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
| 33 | Backend unit tests | `PARTIALLY_IMPLEMENTED` | A8 | none (upstream code) | 597 Go test files at baseline | Tests for every new ONPC behavior; full suite run | Baseline suite not yet run | Docker may be unavailable for DB backends | 2026-12-07 |
| 34 | Frontend tests | `PARTIALLY_IMPLEMENTED` | A8 | none (upstream code) | 6 Vitest files + Cypress e2e suites | Tests for new pages, i18n completeness, monitoring UI | Baseline suite not yet run | None | 2026-12-07 |
| 35 | Database migration tests | `IMPLEMENTED` | A8 | none (upstream code) | 96 migration files including tests, fresh + upgrade patterns | Tests for the new monitoring table if added | Upstream patterns exist | None | 2026-12-07 |
| 36 | Integration tests | `IMPLEMENTED` | A8 | none (upstream code) | Extensive IPSC/MMDVM/OpenBridge integration suites | ONPC-specific end-to-end cases | Upstream suites exist | May need Docker | 2026-12-07 |
| 37 | Full production build | `NOT_STARTED` | A8 | — | — | `make build` with frontend + generated plugin | — | Not run | 2026-12-07 |
| 38 | Final security review | `NOT_STARTED` | A8 | — | — | Secret hygiene, authz, migrations, dependencies, monitoring | — | Blocked until implementation | 2026-12-07 |
| 39 | Documentation | `NOT_STARTED` | A8 | `doc/onpc/technical-audit.md` (partial) | Baseline audit documented | Install/upgrade, French, monitoring, operator docs | — | In progress at release | 2026-12-07 |
| 40 | Upgrade and rollback instructions | `NOT_STARTED` | A8 | — | — | Fresh install, in-place upgrade, backup/rollback | — | Depends on schema decisions | 2026-12-07 |

## Active file ownership

| Agent | Current task | Owned files | Notes |
| --- | --- | --- | --- |
| A0 lead | Coordination baseline | `AGENTS.md`, `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`, `CHANGELOG_DEV.md`, `doc/onpc/*` | Released after commit; implementation agents may edit tracking files only to append/update their rows |

No implementation task is active. Claim files here before starting.

## Blockers and decisions log

| Date | Item | Decision / status |
| --- | --- | --- |
| 2026-12-07 | Which repository is upstream? | Canonical code is `USA-RedDragon/DMRHub`; `DMRHub/DMRHub` is a README-only placeholder |
| 2026-12-07 | Eight-digit classification | Role must be explicit; digit count alone is insufficient. See audit risk 1 |
| 2026-12-07 | Auth-key storage | Reuse `repeaters.password`; no duplicate column; no migration expected |
| 2026-12-07 | Monitoring transport | Reuse existing authenticated WebSocket + pub/sub; no broker |
| 2026-12-07 | Localization framework | To be chosen in I18N-002; no current i18n layer |
