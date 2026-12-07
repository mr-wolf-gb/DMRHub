# CHANGELOG_DEV.md — Development history

Append-only. Never delete or rewrite earlier entries. Newest entries at the top.

Entry format: date/time (UTC), agent, task ID, summary, files, tests executed, results, known
limitations, remaining work, commit hash.

---

## 2026-12-07 16:27 UTC — A0 lead architect — CORE-001 / CORE-002 / CORE-003 + coordination bootstrap

**Summary**

Completed Phase 1 (baseline audit) and Phase 2 (multi-agent coordination system) of the ONPC
specification. No product source code was modified.

Key findings:

1. The specification's upstream `DMRHub/DMRHub` is a placeholder repository with one README
   commit. The canonical source is `USA-RedDragon/DMRHub`, and the fork HEAD
   (`5e4578724dc797eec1f3a6cea9c991e46173b9fd`) is exactly that repository's `main` tip. The
   `upstream` remote was corrected to `USA-RedDragon/DMRHub`.
2. Part A is genuinely required: user IDs are limited to 7 digits
   (`internal/userdb/userdb.go:69`), repeater enrollment to 6 digits and hotspots to 7/9 digits
   (`internal/http/api/controllers/v1/repeaters/repeaters.go:68,71`). Eight-digit IDs are rejected
   today. The 24-bit protocol range is already enforced separately.
3. Part B reuses existing storage: IPSC keys are 40 hex chars in `repeaters.password`, written only
   by `models.SetRepeaterPassword`, with live-session invalidation through
   `hub.RepeaterSecretChanged`. No migration is expected.
4. Part C: a design system and light/dark themes already exist; there is no dashboard and no
   monitoring UI.
5. Part D: there is no i18n framework or catalog at all; every string is hardcoded English.
6. Part E: the map defaults to the continental US (`[-96, 38]`, zoom 3) and must use MapLibre's
   `[lng, lat]` order for Tunisia.
7. Part F: `connlog`, authenticated WebSockets, pub/sub, and retention already exist, but there is
   no unified event model, monitoring persistence, monitoring API, or Live Events page.

**Files**

- Added `AGENTS.md`
- Added `PROJECT_STATUS.md`
- Added `IMPLEMENTATION_PLAN.md`
- Added `CHANGELOG_DEV.md`
- Added `doc/onpc/technical-audit.md`
- Changed git remote `upstream` (local configuration only, not committed)

**Tests executed**

- `git ls-remote` against `DMRHub/DMRHub` and `USA-RedDragon/DMRHub`
- Repository inspection (`git log`, `git status`, `git remote -v`)
- `CGO_ENABLED=0 go build ./...` (probe only)
- `go version`, `node --version`, `npm --version`

**Results**

- Baseline commit confirmed at canonical upstream `main`; fork is not behind.
- The Go build probe failed on two missing generated embeds: `internal/http/frontend/dist` and
  `internal/plugins/builtin/builtin.wasm.zst`. This is expected before `make build`; it is **not** a
  passing build and must not be reported as one.
- No unit, integration, frontend, or migration test was run in this entry.

**Known limitations**

- No functional implementation started.
- Frontend dependencies were not installed and the SPA was not built.
- Docker-backed database integration tests were not attempted.
- Build and test baselines remain unestablished until `make build` and the suites are run.

**Remaining work**

- Begin `DMR-002` (central Radio ID contract), `MON-001` (event model), `MAP-002` (Tunisia default),
  and `UI-002` (design system/nav) per `IMPLEMENTATION_PLAN.md`.
- `A2` and `A4` wait for their frozen contracts; `A6` waits for the UI shell.

**Commit hash**

See the commit containing this entry (tracking bootstrap). Hash is recorded by `git log`.

---
