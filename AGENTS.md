# AGENTS.md — Mandatory instructions for every AI coding agent

**Read this file before modifying any source file.** Then read `PROJECT_STATUS.md` and the
relevant task entries in `IMPLEMENTATION_PLAN.md`. Append to `CHANGELOG_DEV.md` after you finish.

This repository is the ONPC private fork of DMRHub. It is a customization, not a rewrite.

---

## 1. Project identity and baseline

| Item | Value |
| --- | --- |
| Fork repository | https://github.com/mr-wolf-gb/DMRHub |
| Canonical upstream | https://github.com/USA-RedDragon/DMRHub (branch `main`) |
| Upstream placeholder | https://github.com/DMRHub/DMRHub contains only a README; **not** the code |
| Baseline commit | `5e4578724dc797eec1f3a6cea9c991e46173b9fd` |
| Baseline date | 2026-12-01 23:00:15 +0000 |
| Baseline retrieved | 2026-12-07 |
| Fork branch | `main` |
| License | AGPL-3.0-or-later (`sdk/` and `proto/` are MIT) |

Preserve the SPDX header and copyright block at the top of every source file you touch, and
preserve upstream attribution in documentation. Do not relicense anything.

The remote `upstream` must point at `USA-RedDragon/DMRHub`. If it does not, stop and report it
rather than guessing which repository is authoritative.

---

## 2. Non-negotiable constraints

- Target: Ubuntu Server 24.04 LTS, linux/amd64, **native systemd deployment**. Do not add Docker,
  Compose, or Kubernetes as a deployment dependency. Docker may be used only by existing test
  infrastructure, never required by the product.
- Protocols in scope: Motorola IPSC and MMDVM (plus existing OpenBridge support, which must not
  regress).
- Do not weaken authentication, authorization, protocol validation, rate limiting, or trusted-proxy
  handling.
- Never log, return, or commit authentication keys, passwords, tokens, or other secrets.
- Do not deploy to production. Do not modify live Motorola repeaters or CPS codeplugs.
- Do not hardcode ONPC test IDs such as `13230034`, `13230035`, or `13000201` in product code.
- Do not remove or disable existing features, APIs, plugins, or tests to make a change easier.
- Do not invent monitoring events, rejection reasons, statistics, or map coordinates.

---

## 3. Architecture map (verified at the baseline commit)

| Area | Location | Notes |
| --- | --- | --- |
| Entrypoint / wiring | `main.go`, `cmd/root.go` | Single binary; servers, DB, scheduler, retention wired here |
| HTTP API | `internal/http/api` | Gin; controllers in `internal/http/api/controllers/v1` |
| WebSocket API | `internal/http/api/websocket`, `internal/http/websocket` | Authenticated live feeds (calls, repeaters, messages, peers, nets) |
| Frontend | `internal/http/frontend` | Vue 3.5 + TypeScript 6 + Vite 8 + Pinia + vue-router 5 + Tailwind 4 + reka-ui; embedded into the Go binary from `frontend/dist` |
| Mapping | `src/components/map`, `src/lib/map` | MapLibre GL + PMTiles, light/dark styles; default viewport is currently `[-96, 38]`, zoom 3 |
| Database models | `internal/db/models` | GORM models; `Repeater.Password` holds the MMDVM password or IPSC auth key |
| Migrations | `internal/db/migration` | `gormigrate`; register new migrations in `migrations.go` / `schemaMigrations` |
| Protocol servers | `internal/dmr/servers/{ipsc,mmdvm,openbridge}` | Protocol parsing comes from `github.com/USA-RedDragon/dmrgo/v2` |
| Hub / routing | `internal/dmr/hub`, `internal/dmr/rules` | Talkgroups, calls, forwarding, access rules |
| Connection log | `internal/connlog` | Async, folded per-repeater events in `repeater_events`; bounded queue (1024) |
| Retention | `internal/retention` | Hourly purge, KV lock across replicas |
| Pub/Sub | `internal/pubsub` | In-memory or Redis; used by WebSocket feeds |
| Config | `internal/config` | `configulator` v2; flags, env, YAML; defaults in `config_configulator.go` |
| Metrics | `internal/metrics` | Prometheus |
| Logging | stdlib `log/slog` | Structured key/value logging |
| Tests | `*_test.go`, `internal/http/frontend/src/**/*.test.ts`, Cypress | 597 Go test files, 6 Vitest files at baseline |

Generated artifacts are **not** checked in: `internal/http/frontend/dist` and
`internal/plugins/builtin/builtin.wasm.zst`. A bare `go build ./...` fails until they are generated;
use the build commands below.

---

## 4. Build and test commands

Run from the repository root.

```bash
# Full build (npm ci, frontend build, go generate, go build)
make build

# Backend only, after the frontend and generated plugin exist
CGO_ENABLED=0 go build ./...

# Backend tests (long; use a focused package while iterating)
CGO_ENABLED=0 go test -timeout 30m ./...
CGO_ENABLED=0 go test -tags tinygo ./sdk/plugin/v1/

# Static checks
go vet ./...
golangci-lint run
git diff --check

# Frontend
cd internal/http/frontend
npm ci
npm run build        # vue-tsc + sitemap + vite build
npm run test:unit    # Vitest
npm run lint         # ESLint
```

Rules:

- Run the narrowest check that covers your change while iterating, then the full relevant suite
  before handover.
- Do not claim a test passed if it was skipped, could not run, or was filtered. Record the exact
  limitation in `CHANGELOG_DEV.md`.
- Do not weaken assertions, add lint suppressions, or delete tests to get green output.
- If a change touches shared API shapes, run both the backend package tests and the frontend unit
  tests.
- `go test ./...` may require Docker for the database-backend integration tests. If Docker is
  unavailable, run the SQLite-backed tests and record the environmental limitation.

---

## 5. Coding conventions

### Go

- `gofmt` formatting; match surrounding style.
- Wrap errors with context: `fmt.Errorf("doing X: %w", err)`.
- Use `log/slog` with structured key/value pairs. Never interpolate secrets into messages.
- Keep protocol processing free of blocking I/O. Monitoring/storage must not run on the packet path.
- Centralize validation. Do not add new ad-hoc Radio ID, auth-key, or digit-count checks in
  controllers; use the shared helpers described in section 6.
- Add table-driven tests beside the code (`*_test.go`), following existing `testify` usage.

### TypeScript / Vue

- `<script setup lang="ts">`, Composition API, existing `src/components/ui` primitives.
- Reuse the existing design tokens and Tailwind theme; do not introduce a second component library.
- No new runtime dependency without a clear justification recorded in `CHANGELOG_DEV.md`.
- Every new user-facing string must go through the localization layer once it exists. Until then,
  add strings to the central catalog in the same change as the component; do not scatter literals.
- Keep API calls in `src/services`; keep shared state in Pinia stores.
- Do not break deep links or existing route paths without a documented migration.

### Shared contracts

Backend and frontend must agree on:

- Radio ID classification and validation.
- Auth-key request/response shapes, which must never include an existing key.
- Monitoring event JSON (field names, severities, categories, reason codes).
- Pagination and filter parameter names.

Define or update the contract in `IMPLEMENTATION_PLAN.md` **before** parallel agents implement two
sides of it.

---

## 6. Radio ID rules (project-wide)

DMR over-the-air addresses are a 24-bit protocol field. The absolute valid range is
`1..16777215` (`0xFFFFFF`). `internal/db/models/plugin.go` already defines `MaxDMRID`; reuse it.
The 9-digit hotspot form is an internal connection identifier (subscriber ID plus a 2-digit
ESSID) and is exempt from the 24-bit cap; it is not an on-air address.

| Role | Accepted | Current upstream behavior |
| --- | --- | --- |
| User / subscriber | 7 or 8 decimal digits within `1..16777215` | `userdb.IsValidUserID` accepts only 1,000,000–9,999,999 → 8-digit rejected |
| Repeater | 6, 7, or 8 decimal digits within range; ONPC uses 8 | enrollment regex accepts only 6 digits |
| Hotspot / personal | existing 7-digit IDs and 9-digit proxy IDs | enrollment regex accepts 7 or 9 digits |

Hard rules:

- Distinguish role by explicit type/role, not by digit count alone. An 8-digit repeater ID such as
  `13000201` must never be classified as a hotspot.
- The 24-bit cap applies to subscriber and repeater addresses, not to the 9-digit hotspot proxy
  identifier.
- Do not preserve leading zeros by padding a numeric ID in storage. DMR IDs are numeric; canonical
  display is unpadded decimal. If an external format needs zero-padding, handle it at that boundary
  and document it.
- RadioID.net lookups are optional checks (`DMR.RadioIDChecks`). ONPC IDs are internally allocated
  and may not exist in RadioID.net; an external lookup must never be the only reason a valid 24-bit
  ID is rejected.
- Keep hotspot 9-digit proxy/ESSID behavior intact (`src/lib/enroll.ts`).
- Add regression tests for every accepted and rejected case listed in `PROJECT_STATUS.md`
  feature group 2–5 before marking them `TESTED`.

The shared helper package (`internal/dmrid` or equivalent) is task `DMR-002`. Until it exists, do
not create a competing validator.

---

## 7. IPSC authentication-key rules

- The IPSC auth key is stored in the existing `repeaters.password` column. Do **not** add a
  duplicate column.
- Current format is exactly 40 hexadecimal characters (20 bytes, HMAC-SHA1), generated by
  `utils.RandomHexString(40)` and parsed by `ipscauth.ParseKey`.
- Accept uppercase and lowercase input; normalize consistently without changing key bytes.
- A manual key is written only through `models.SetRepeaterPassword` (raw UPDATE, because
  `Repeater.Password` is `gorm:"<-:create"`), followed by
  `dmrHub.ReloadRepeater(...)` and `dmrHub.RepeaterSecretChanged(id)` so live sessions end.
- The default for any edit is **keep the existing key**. Only an explicit administrator action may
  replace or generate one.
- Never return a stored key in a normal API response. Return a newly generated key once, at creation
  or explicit rotation, and never again.
- Never log a key, its hash, or an auth response that contains it. Do not put keys in audit records
  or error messages.
- Reuse the existing authorization model for repeaters: a signed-in owner or admin, never an app
  token for key changes.

---

## 8. Database and migration rules

- Inspect existing storage before proposing a migration. Prefer reusing existing columns/tables.
- New GORM model fields must also be reflected in migration tests where the project does so.
- Add migrations as new files in `internal/db/migration`, named
  `YYYYMMDDHHMM_description.go`, and register them in `migrations.go` (data migrations) or
  `schemaMigrations` (migrations that need AutoMigrate-created tables).
- Never edit an already released/applied migration. Never renumber.
- Every migration must work on a fresh database and on an upgraded database, preserve existing rows,
  and be safe to run with multiple replicas where the project supports that.
- Provide rollback/recovery notes for any migration that changes or removes data.
- Do not run destructive SQL against a developer database without a backup.

---

## 9. Git workflow and ownership

- One task per branch: `onpc/<TASK-ID>-<short-slug>`. Worktrees are encouraged for parallel agents.
- Never force-push a shared branch. Never reset, clean, or checkout over another agent's uncommitted
  work.
- Before editing, run `git status` and `git log --oneline -5`. If files you need are dirty, stop and
  coordinate.
- Commit in reviewable units. Update the tracking files in the same commit as the work they describe
  (or in an immediately following commit).
- Do not commit generated build artifacts, local databases, logs, or secrets.
- `PROJECT_STATUS.md` records file ownership. Claim files by updating the "Files modified" and
  "Assigned agent" fields before you start, not after.
- If two tasks need the same file, the dependent task waits, or the owners agree on the interface
  first and record it in `IMPLEMENTATION_PLAN.md`.

Task ownership for the current allocation is in `IMPLEMENTATION_PLAN.md` section "Agent allocation".
Do not start a task whose dependencies are not `IMPLEMENTED`/`VERIFIED`, unless you are explicitly
unblocking the interface it needs.

---

## 10. Mandatory workflow

### Before starting

1. Read `AGENTS.md`, `PROJECT_STATUS.md`, and the relevant tasks in `IMPLEMENTATION_PLAN.md`.
2. Inspect `git status` and recent commits.
3. Check the task's dependencies and any partial implementation; do not assume missing means absent.
4. Claim the task and its files in `PROJECT_STATUS.md`.
5. State the intended scope in `CHANGELOG_DEV.md` if the task will span more than one session.

### During

1. Stay inside the task scope. Do not mix unrelated refactors.
2. Inspect before adding; search for an existing implementation first.
3. Add or update tests with the code.
4. Record blockers immediately in `PROJECT_STATUS.md`.
5. Keep changes modular; keep protocol behavior unchanged by instrumentation.

### After

1. Run the relevant tests and static checks.
2. Review `git diff` for secrets, debug writes, and unrelated changes.
3. Update `PROJECT_STATUS.md` (status, files, completed/missing, tests, blockers, timestamp).
4. Update `IMPLEMENTATION_PLAN.md` statuses and any changed interface contracts.
5. Append a `CHANGELOG_DEV.md` entry.
6. Write the handover summary (section 12).

---

## 11. Status vocabulary

Use only: `NOT_STARTED`, `IN_PROGRESS`, `PARTIALLY_IMPLEMENTED`, `IMPLEMENTED`, `TESTED`,
`VERIFIED`, `BLOCKED`.

- `IMPLEMENTED`: code exists and compiles, but acceptance/regression evidence is incomplete.
- `TESTED`: the task's specified tests exist and pass.
- `VERIFIED`: `TESTED` **and** the acceptance criteria were checked end-to-end in the running
  application, with evidence recorded (command output, test name, or screenshot). Code alone is
  never `VERIFIED`.
- Never downgrade or upgrade a status without updating the evidence fields in the same edit.

---

## 12. Partial implementation and handover reporting

Never mark a feature complete when only part of it works. Use this template in
`PROJECT_STATUS.md` and `CHANGELOG_DEV.md`:

```text
Feature: Manual IPSC Auth Key
Status: PARTIALLY_IMPLEMENTED
Completed: frontend manual-key input; backend request validation
Missing: database persistence; IPSC authentication integration; edit-preservation tests
Tests: frontend unit tests passed; IPSC integration tests not yet written
Blockers: none
Next agent: continue at IPSC-002, do not redo the form work
```

Handover summary must include: task ID, branch/commit, files touched, what works, what is partial,
what is untested, exact commands that were run, known risks, and the next safe step.

---

## 13. Definition of done for any task

- Scope implemented; no unrelated changes.
- Tests added/updated and passing; static checks clean for touched packages.
- No secrets in code, logs, API responses, or commit history.
- Existing functionality and APIs preserved.
- Tracking files updated and accurate.
- Handover summary written.
- `git diff --check` clean.
