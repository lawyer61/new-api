# Implementation Notes

## 2026-12-02 upstream sync and plugin/fallback integration

### Design decisions
- Fast-forwarded local `main` to the existing remote fork `5720a98e3bb1a23e894e62de4c1f946cbb43c751`, then merged canonical upstream `16369071a17e9a34615d5fb6068a215ef25bd6c6` (64 upstream commits). No history rewrite or blanket ours/theirs resolution.
- Scheduled run [46745265182](https://github.com/lawyer61/new-api/actions/runs/46745265182) failed on four source conflicts, not token permissions: `main.go`, `relay/common/relay_info.go`, `router/api-router.go`, `service/relay_error.go`. The large upstream plugin expansion changed startup, channel metadata, route registration and error-log ownership at existing fork seams.
- Follow upstream's new synchronous initial plugin load, removing the fork's duplicate load and obsolete automatic-balance call. Extend existing `IDLE_DB_MODE` guards to node-sync polling and plugin credential refresh. Keep startup loads, authentication cleanup and pending billing flushes.
- Keep one fallback route registration beside the existing registrar calls. Put the public-model error-log adjustment into upstream's new shared `RecordRelayErrorLog`, rather than maintaining the old copied logging body.
- Reuse upstream channel filters, normalized Playground paths and reply/report wrapper for fallback attempts. Match channel routes against the concrete fallback target while retaining the public alias for pricing, request-plugin scope and logs. No separate scheduler, plugin pipeline or merge-policy abstraction.
- Keep the previous isolated fallback translation resource. All seven base locale files remain byte-identical to this upstream; no new translation edits or UI components.

### Modules
- `main.go`: retains one initial plugin load and guards the new background database work in idle mode.
- `router/api-router.go`, `service/relay_error.go`: minimal fallback registration/public-name integration with the new upstream structure.
- `controller/fallback_relay.go`, `service/fallback_model.go`: reuse upstream reply checks and channel route/provider filters, including disabled provider routes and `/pg/` normalization.
- `relay/common/relay_info.go`, `relay/channel/{advancedcustom,providerplugin}/adaptor.go`: separate public model identity from per-attempt route matching.
- `controller/fallback_relay_test.go`: extend the existing real-HTTP regression into four cases (ordinary, Advanced Custom, Playground and provider Playground), including model mapping, channel-bound reply masking and skipping a disabled provider route. No new test file.
- `controller/model_list_test.go`: disable metric recording only in the existing relay fixture and restore its setting afterward; prevents process-global fallback samples contaminating upstream model-square assertions. Production metric behavior is unchanged.
- New upstream `pluginkit/` remains independently buildable alongside `relaykit/` and `tokenkit/`; plugin contract documents moved there upstream.

### How to run
```bash
# Root/tokenkit: Go 1.26.10 selected by go.mod; relaykit/pluginkit: Go 1.25.1.
env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off make test
for mod in relaykit tokenkit pluginkit; do
  (cd "$mod" && env -u GOROOT GOWORK=off go vet ./... && env -u GOROOT GOWORK=off go build ./...)
done
# Bun 1.4.4; compatible Node 24.23.0 on PATH for jsdom 30 / undici 8.
(cd web && bun install --frozen-lockfile && bun check -b && bun run test -- --maxWorkers=3 && bun run build && bun run i18n:sync)
env -u GOROOT GOWORK=off CGO_ENABLED=0 GOEXPERIMENT=greenteagc go build -pgo="$(env -u GOROOT GOWORK=off go list -m -f '{{.Dir}}' github.com/MoeForge/moejs)/default.pgo" -ldflags '-s -w' -o /tmp/new-api-sync-20261202/current-with-web .
/root/.local/bin/actionlint .github/workflows/upstream-sync-and-ghcr.yml
# Isolated local databases; no deployment data.
source /tmp/new-api-sync-20261202/env.sh
TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" AUDIT_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" AUDIT_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller
# Disposable probes and logs are outside Git under /tmp/new-api-sync-20261202.
# verify_startup.py: fresh + rc.52 + prior remote fork, each started repeatedly.
# verify_idle.py: actual startup/plugin loading/chat relay/billing flush and 65s idle windows.
```

### Implemented
- Resolved all four source conflicts while retaining upstream provider/request plugins, security fixes, fallback APIs and idle-mode behavior.
- Fixed semantic merge gaps not detected by textual merge: fallback replies now run the upstream plugin wrapper; Advanced Custom/provider route matching uses the fallback target; Playground filtering and disabled provider routes follow upstream rules.
- Kept the existing PAT-backed automatic sync and single push-triggered GHCR publication workflow unchanged. Genuine future source conflicts still stop for review.

### Not implemented / known limitations
- This reduces repeated divergence; it cannot guarantee conflict-free future source updates. No automatic conflict swallowing or unrelated redesign.
- Authentication review covers the upstream increment, not a full-project ASVS certification; existing registration-email verification mechanisms were not redesigned. Preserved reset-token single consumption, exact account lookup, deleted-user token rejection and plugin-flow replay/expiry protections. References: [OWASP ASVS 5.0.0](https://asvs.owasp.org/), [Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), [Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).
- Database runs use the versions below, not every minimum supported engine version. Upstream's new task-query code avoids MySQL grouped/limited `IN` subqueries; no new minimum-version-specific SQL or driver upgrade was introduced by the fork integration.

### Observed results
- Final root vet, all four module test suites, standalone module vet/build and CI-equivalent CGO-disabled/PGO production build passed. Full controller suite with real three-database fixtures passed (66.462s); full model matrix passed (11.967s).
- Frontend frozen install, native typecheck (1,508 files), all 239 test files / 2,936 tests and production build passed. The original Node 22.13.1 could not load current jsdom/undici; installing Node 24.23.0 outside the repository fixed the test environment without changing dependency metadata.
- Four focused fallback integration cases passed after the fixes; before the integration, ordinary fallback bypassed reply masking and route-filtered cases failed. The full-suite model-square failure was reproduced as shared metric-state contamination, not changed group permissions; fixture isolation restored the full suite.
- Actual engines: SQLite 3.50.4 through the application driver (CLI 3.41.2), MySQL 8.0.46-0ubuntu0.24.04.4, PostgreSQL 16.15-0ubuntu0.24.04.1. Fresh, latest release `v1.0.0-rc.52` and prior remote fork `5720a98e3` startup/upgrade scenarios passed on all three; each baseline and merged version started at least twice. Preserved main/log markers, token defaults, >64 KiB plugin source, existing indexes/constraints and audit index order. Verified the new `(type,id)` system-task index and one-time sensitive-word migration without duplication. Separate MySQL/PostgreSQL log databases were included.
- Initial MySQL startup exceeded the init script's wait, but the server became ready; verified readiness rather than starting another server. The disposable SQL CLI probe required `--raw` to read JSON backslashes correctly; corrected only that off-repo harness and reran affected MySQL/PostgreSQL cases.
- All nine actual-process idle scenarios passed. During 65-second windows, SQL counts for true/false/unset were SQLite `0/371/371`, MySQL `0/374/374`, PostgreSQL `0/374/375`. Initial options/channels/persisted plugins, real chat relay and queued billing flush passed; observations are bounded, not an indefinite zero-SQL guarantee.
- The final CGO-disabled/PGO binary with rebuilt frontend also passed startup, persisted-plugin loading, chat relay, queued billing flush and a 65-second zero-idle-SQL window on all three engines.
- Seven base locale blobs match upstream, 154 fork translations remain unchanged, i18n has zero missing/extra keys. Existing untranslated warnings remain unchanged (Japanese 4, Russian 5, simplified Chinese 3). Actionlint and Git whitespace/conflict checks passed.

### Other things that user need to note
- `.github.env`, `task_mitigate_db_access.md`, pre-existing root npm artifacts and the core dump remain outside Git; `.gitignore` is unchanged. No credential or local test artifact is staged. No Git configuration was changed.
- The repository's existing Actions push job builds/publishes the image; the remote run and published image revision are verified separately at delivery.
- Local ctx history search is unavailable (no verified/importable index); supplied context, Git history and existing implementation notes provided prior decisions. No disk cleanup was needed this time.

## 2026-11-06 upstream sync and conflict reduction

### Design decisions
- Fast-forwarded local `main` to the existing automatic-sync commit `3ac0d3ab4` before merging canonical `QuantumNous/new-api` at `e03439033238722c0b8d4437a052445f3aeeed83`. Preserve history and existing fallback/idle-mode behavior; do not replace conflicts with a blanket ours/theirs strategy.
- The failed scheduled run [42206220705](https://github.com/lawyer61/new-api/actions/runs/42206220705) reports eight source conflicts: seven locale files and `model/audit_log_test.go`. The sync token now works; this is not the previous workflow-permission failure.
- Move the 22 existing fork-only translations per language into one separate resource, loaded at the existing i18n initialization point. Keep all seven upstream locale files byte-identical to upstream, including ordering. Existing values are copied, not retranslated; upstream translations take precedence if keys overlap in the future. No new UI components or interaction implementations.
- Adopt upstream's ordered PostgreSQL query for the audit ordering index. Retain the existing fork's ordered before/after snapshots for the other composite indexes; GORM metadata order cannot prove their column order. Do not change production indexes, migrations or drivers to make tests pass.

### Modules
- `web/src/i18n/fallback-models.json`: existing seven-language fallback-model copy, isolated from upstream language-file churn.
- `web/src/i18n/config.ts`: combines fork copy with upstream translations at initialization, using existing interface language codes.
- `web/src/i18n/__tests__/fallback-models.test.ts`: seven-language loading without English fallback and interface-language switching; allows upstream translations to take precedence.
- `model/audit_log_test.go`: preserves both upstream's index fix and existing ordered-index preservation coverage.
- Existing fallback route registration, scope checks, public/target model separation and `IDLE_DB_MODE` guards remain at their existing seams; no workflow or business-logic redesign.

### How to run
```bash
# Toolchain baseline: root/tokenkit Go 1.26.10; relaykit Go 1.25.1; Bun 1.4.4.
env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off go build ./...
env -u GOROOT GOWORK=off make test
(cd relaykit && env -u GOROOT GOWORK=off go vet ./... && env -u GOROOT GOWORK=off go build ./...)
(cd tokenkit && env -u GOROOT GOWORK=off go vet ./... && env -u GOROOT GOWORK=off go build ./...)
(cd web && bun install --frozen-lockfile && bun check -b && bun run test -- --maxWorkers=3 && bun run build && bun run i18n:sync)
/root/.local/bin/actionlint .github/workflows/upstream-sync-and-ghcr.yml
# Private isolated local test databases, not deployment data.
source /tmp/new-api-sync-20261106/env.sh
TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" AUDIT_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" AUDIT_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller -run '(DatabaseMatrix|Migration)'
python3 /tmp/new-api-sync-20261106/verify_idle.py
```

### Implemented
- Resolved all eight conflicted files without dropping upstream updates or fork fallback settings/routing.
- Removed all fork translation edits from the seven upstream locale files; the temporary `add-missing-keys.mjs` migration script was removed after normalization through `bun run i18n:sync`.
- Reused the existing PAT-backed sync and single push-triggered image publication path. No credentials or local test artifacts are added to Git or `.gitignore`.

### Not implemented / known limitations
- Future genuine source conflicts still require review. Translation isolation reduces recurring conflicts; it does not promise conflict-free merges.
- Relative to the current remote fork baseline `3ac0d3ab4`, this update adds no relational schema, migration or GORM/driver changes. Database behavior changes are exercised on all three engines; no new release-upgrade migration was introduced to validate.
- No new authentication mechanism or full-project ASVS compliance claim. Preserve server-side scope, role, expiry/revocation/session controls, including upstream's new cache-integrity checks. References: [OWASP ASVS 5.0.0](https://asvs.owasp.org/), [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).

### Observed results
- Root vet/build and all three modules' test suites passed; independent module vet/build passed, including relaykit on its declared Go 1.25.1 baseline. Final audit test and model vet passed after the conflict resolution.
- Bun frozen install, native typecheck (1,415 files), targeted lint/format and production build passed. All 204 frontend test files / 2,498 tests passed. The new translation regression first failed all eight cases without resource wiring, then passed after wiring.
- SQLite 3.50.4, MySQL 8.0.46-0ubuntu0.24.04.4 and PostgreSQL 16.15-0ubuntu0.24.04.1: full model matrix passed (26.390s), controller database/migration matrices passed (53.775s), and final audit fresh/upgrade cases passed on each engine, preserving data, uniqueness and ordered indexes.
- All seven base locale files are byte-identical to the pinned upstream; all 154 fork translation values match the previous fork exactly. i18n sync has no missing/extra keys; workflow actionlint and Git whitespace checks passed.
- All nine actual-process idle-mode scenarios passed: persisted options/plugins/channels loaded, chat relay succeeded and queued billing reached the database. During each 65-second idle window, SQL counts for true/false/unset were SQLite `0/337/342`, MySQL `0/337/342`, PostgreSQL `0/342/342`; these are bounded observations, not an indefinite zero-SQL guarantee. Separate MySQL/PostgreSQL log databases were included. Private traces are under `/tmp/new-api-sync-20261106`.

### Other things that user need to note
- Bun 1.4.4 (matching upstream Docker) was installed outside the repository because the previous Bun 1.4.0 lacks `bun check`; no package-manager migration or dependency metadata rewrite.
- Local ctx history search remains unavailable (no verified index/importable source); Git history and existing notes supplied the prior decisions.
- `.github.env`, `task_mitigate_db_access.md`, the pre-existing root npm files/directory and core dump remain untracked and uncommitted. `.github.env` and the analysis file were not added to `.gitignore`.

## 2026-10-18 upstream sync and automation repair

### Design decisions
- Merged canonical `upstream/main` at `058c8231b68c51ee02abee15befcd720fee9f4a2` into fork `main` without rewriting history. Git merged all source files cleanly; the existing fallback-routing seams and `IDLE_DB_MODE` startup guards remain intact.
- The latest failed scheduled run, [39109958950](https://github.com/lawyer61/new-api/actions/runs/39109958950), completed its merge but GitHub rejected the push because `GITHUB_TOKEN` cannot update `.github/workflows/ci.yml`. This was a credential-permission failure, not a textual merge conflict.
- With explicit user approval, stored the supplied workflow-capable token as repository Actions Secret `UPSTREAM_SYNC_TOKEN`, encrypted with GitHub's public key using the installed libsodium. Only the sync checkout uses that secret; GHCR publishing still uses the job's `GITHUB_TOKEN`.
- A PAT push triggers the existing push image job. Removed the duplicate after-sync image job and its unused output rather than adding another trigger or build abstraction.
- Kept upstream production code unchanged. The only integration test correction reads PostgreSQL's physical index columns in order: the pinned GORM PostgreSQL driver's `GetIndexes()` query has no ordering guarantee. Do not reorder the correctly migrated production index to satisfy unordered metadata.

### Modules
- `.github/workflows/upstream-sync-and-ghcr.yml`: workflow-capable sync credentials and one push-triggered image build path.
- `model/audit_log_test.go`: checks actual PostgreSQL index order while retaining the existing SQLite/MySQL assertions and uniqueness/data-preservation checks.
- Upstream updates include the independent `tokenkit/` module, the root/tokenkit Go 1.26 baseline, a token quota-query flag and the audit ordering index. No fork-only dependency, schema, UI or authentication-flow redesign was added.

### How to run
```bash
env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off go build ./...
env -u GOROOT GOWORK=off make test
(cd relaykit && env -u GOROOT GOWORK=off GOTOOLCHAIN=go1.26.0 go vet ./... && env -u GOROOT GOWORK=off GOTOOLCHAIN=go1.26.0 go build ./...)
(cd tokenkit && env -u GOROOT GOWORK=off go vet ./... && env -u GOROOT GOWORK=off go build ./...)
(cd web && bun install --frozen-lockfile && bun run typecheck && bun run test && bun run build && bun run i18n:sync)
/root/.local/bin/actionlint .github/workflows/upstream-sync-and-ghcr.yml
# Private local test DSNs; all databases are isolated, not deployment data.
source /tmp/new-api-sync-20261018/env.sh
TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" AUDIT_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" AUDIT_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller -run '(DatabaseMatrix|Migration|TokenAllowUserQuotaQuery)'
python3 /tmp/new-api-sync-20261018/verify_startup.py
python3 /tmp/new-api-sync-20261018/verify_idle.py
```

### Implemented
- Incorporated 101 upstream commits while retaining the existing fork extension points and all 22 fallback locale keys in each of seven languages, without overriding upstream translations.
- Repaired automatic sync's workflow-write permission boundary and removed duplicate image publication.

### Not implemented / known limitations
- Actual future source conflicts still stop automatic sync for review; no blanket `ours`/`theirs` resolver or generated-file merge override was added.
- The sync secret must remain valid with repository/workflow write access. No credential file is committed or added to `.gitignore`.
- i18n has zero missing/extra keys. The unchanged upstream report still flags 4 Japanese, 5 Russian and 3 simplified-Chinese entries as untranslated; no unrelated translation rewrites were added.
- A seam check also identified an existing fork limitation in AdvancedCustom per-model passthrough matching of fallback targets. It is present before this sync and has no triggering change in this upstream update; no unrelated production patch was included.

### Observed results
- Root vet/build and `make test` passed, including independent relaykit/tokenkit tests; independent module vet/build passed. Frontend dependency installation, typecheck and targeted lint of the four fork-owned settings files passed.
- `actionlint` v1.7.7, YAML parsing and shell syntax validation passed for the fork workflow.
- Actual runtime database versions: SQLite 3.50.4, MySQL 8.0.46-0ubuntu0.24.04.4 and PostgreSQL 16.15-0ubuntu0.24.04.1. The complete model matrix and controller database/migration matrices passed; task settlement and >64 KiB plugin persistence passed on MySQL/PostgreSQL. The audit migration regression failed with unordered GORM metadata before the correction and passed on all three engines afterward; model vet passed again.
- All nine real-process fresh/latest-release (`v1.0.0-rc.45`)/previous-deployment (`9ce7d3f69`) startup scenarios passed on SQLite, MySQL and PostgreSQL. Each baseline and merged version starts at least twice. Main/log markers, existing indexes/constraints, 70,004-byte plugin source and the new audit index column order survived; legacy token quota-query access remains false. Separate MySQL/PostgreSQL log databases were included.
- Frontend typecheck/build passed; all 199 test files and 2,368 tests passed. All seven locale files retain the 22 fork keys and every upstream key/value unchanged.
- Reused the real idle-runtime probe across all nine engine/mode combinations: initial options/channel/plugin loading, chat relay and queued billing flush passed. Each 65-second idle observation recorded `true/false/unset` SQL counts: SQLite `0/340/342`, MySQL `0/332/342`, PostgreSQL `0/332/340`. These are bounded observations, not an indefinite zero-SQL guarantee.
- The disposable idle probe initially sent SIGTERM immediately upon seeing the SQLite startup log, before the unchanged startup signal handler was registered. Requiring a successful HTTP readiness probe, as in the existing startup matrix, fixed that harness race; all three SQLite modes passed on rerun. No production shutdown change or arbitrary timing workaround was added.

### Other things that user need to note
- The user-authorized disk cleanup used official Go/pip/npm cache commands only under `/root`; available space rose from approximately 3.5 GiB to 5.5 GiB before subsequent builds. Source, credentials, configuration and history were not removed. No cleanup outside the home directory was performed.
- The existing `.github.env`, `task_mitigate_db_access.md` and other untracked workspace files remain outside this commit. Test scripts, scratch databases and private logs are under `/tmp/new-api-sync-20261018`, not the repository or Docker context.
- Security regression coverage retains the existing scope/role/expiry/revocation/session checks. References: [OWASP ASVS 5.0.0](https://owasp.org/www-project-application-security-verification-standard/), [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html). No new authentication flow or full-project ASVS compliance claim is made.
- Local ctx history search remains unavailable; supplied context, Git history and existing implementation notes were used.

## 2026-10-07 idle database mode

### Design decisions
- Added the opt-in startup environment switch `IDLE_DB_MODE`, default `false`. Read it after `InitResources()` so `.env` loading still works. Changing it requires a process restart; this is not a dashboard option.
- Kept the change in existing startup call sites instead of adding a scheduler abstraction or changing individual services. Unset/false retains the upstream startup behavior.
- Intended deployment: one master instance serving ordinary API relay, with management changes made through that instance. Do not use when subscription maintenance, Codex OAuth renewal, background system tasks, asynchronous task polling, or cross-node configuration/authorization propagation is required.
- Retained initial DB/migration, option, authorization, channel-cache and OAuth loading. In idle mode, load persisted task plugins once synchronously before serving requests, without their 30-second reload loop.
- Retained security cleanup and request-driven persistence. Batch billing and quota-dashboard flush loops return without SQL when their queues are empty; disabling those loops could discard pending accounting data. Performance-metric flushes also remain enabled.

### Modules
- `main.go`: guards channel/config/plugin/policy polling, automatic channel-balance updates, Codex refresh, subscription maintenance, instance reporting, scheduled-task registration and the system-task runner.
- `.env.example`: documents the switch, restart requirement, supported deployment and background features it pauses.
- No frontend, database schema/driver, billing calculation, plugin metadata or workflow changes.

### How to run
```bash
env -u GOROOT GOWORK=off go build -o /tmp/new-api-idle-20261007/new-api .
# Native deployment; for Docker/Compose add the same variables to the service environment.
IDLE_DB_MODE=true MEMORY_CACHE_ENABLED=true /tmp/new-api-idle-20261007/new-api
# Remove IDLE_DB_MODE or set it to false and restart to restore ordinary background work.

env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off make test
source /tmp/new-api-sync-20261007/env.sh
TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" AUDIT_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" AUDIT_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller -run '(DatabaseMatrix|Migration)'
python3 /tmp/new-api-idle-20261007/verify_idle.py
```

### Implemented
- One reversible switch pauses the analyzed routine DB pollers while preserving startup state and the existing local management refresh paths.
- Kept task adaptor wiring, Redis subscriber, monitoring, authentication checks, audit/persistence, batch billing and quota-dashboard persistence unchanged.

### Not implemented / known limitations
- Not a zero-SQL or automatic sleep/wake mode. The current fork's master-only authentication cleanup performs SQL at startup and hourly. Requests, management/monitoring clients, queued data flushes, and performance-metric retention cleanup (`retention_days > 0`) can still access DB.
- External DB writes and changes from other nodes are not periodically propagated while idle mode is enabled; restart or use the existing explicit local reload path. Direct database edits are not the supported management path for this mode.
- System tasks remain durable but do not execute until ordinary mode is restored. This includes manual log cleanup jobs and asynchronous task completion/refund polling. No on-demand scheduler or alternate settlement path was added.
- No schema changes, so a new fresh/latest-release migration matrix is not required for this switch; real SQLite/MySQL/PostgreSQL runtime and existing database matrices are required and recorded below.

### Observed results
- Root vet/build, independent relaykit vet/build and `make test` passed. `make test` excludes the embedded-web main package; the real-binary runtime probe below covers the changed startup behavior instead of adding a layout/assertion-only test.
- Fresh, non-cached auth-policy, expired/revoked credential, auth-cleanup, local plugin refresh and external fallback regression tests passed: `env -u GOROOT GOWORK=off go test -count=1 ./service/authz ./service ./middleware ./controller -run 'Test(SetUserPermissions|.*Expired.*|.*Revok.*|.*AuthArtifacts.*|UploadTaskPluginRefreshesRuntimeSyncState|ActivateTaskPluginRefreshesRuntimeSyncState|SyncTaskPluginsPublishesOneGenerationForWholeBatch|RelayUsesFallbackModelSelectedByDistributor)'`.
- Real database versions: SQLite 3.41.2, MySQL 8.0.46-0ubuntu0.24.04.4, PostgreSQL 16.15-0ubuntu0.24.04.1. Complete model matrix passed (11.465s); controller database/migration matrix passed (6.387s), using the commands above.
- All nine real-process scenarios passed: each engine with true, false and unset. Every scenario loads a stored SystemName, a channel and a stored native task plugin; the plugin query returns persisted data, a chat request reaches a local HTTP upstream, and pending batch billing is flushed to the user row. Separate MySQL/PostgreSQL log databases are configured.
- The probe uses `MEMORY_CACHE_ENABLED=true`, `SYNC_FREQUENCY=1`, `BATCH_UPDATE_ENABLED=true`, empty queues after the request flush, and no HTTP requests during each 65-second observation. Counts are executed ORM SQL statements from DEBUG traces, not a claim about all deployments or indefinite idle operation:

  | Engine | `true` | `false` | Unset |
  | --- | ---: | ---: | ---: |
  | SQLite | 0 | 340 | 341 |
  | MySQL | 0 | 342 | 342 |
  | PostgreSQL | 0 | 340 | 342 |

- Ordinary modes show option/channel/policy/plugin/instance/system-task SQL; idle mode shows none in those windows. The hourly security cleanup and non-default performance retention remain documented exceptions. Results: `/tmp/new-api-idle-20261007/idle-results.json`; full private traces are in the same off-repo directory.

### Other things that user need to note
- Security references: [OWASP ASVS 5.0.0](https://owasp.org/www-project-application-security-verification-standard/), [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html). The change retains server-side initialization, authorization, expiry/revocation checks and credential/session cleanup. Local permission management commits then reloads policy; multi-node/out-of-band revocation is explicitly outside this mode. This is not a full-project ASVS audit.
- The idle-runtime probe and its temporary databases/logs are outside the repository. Local ctx search remains unavailable; current code and existing records were used instead.
- `.github.env` and the user-provided `task_mitigate_db_access.md` must remain untracked and absent from `.gitignore`; neither is part of this commit or the remote Docker context.

## 2026-10-07 upstream sync

### Design decisions
- Fast-forwarded to the existing fork `origin/main` at `c64642f10`, then merged canonical upstream `78bd5b1cbf7bffc462a515a6c6e27567ace7a4d8` without rewriting history.
- Kept upstream's permission-route registration and reattached the fallback route with one registration call. Preserved the distributor-to-relay fallback handoff, public/attempt model separation, model mapping, retries, and audit metadata.
- Used upstream locale files as the base, restored exactly the 22 existing fallback keys through the project translation script, and ran i18n sync. No upstream translation value was overridden.
- Reused the existing system-settings token scopes for fallback administration: `option:read` for GET, `option:write` for PUT and POST test. The existing RootAuth requirement remains unchanged; no new scope, authentication mechanism, or generic extension framework was introduced.

### Modules
- `router/api-router.go`: retains the fork route alongside upstream's scoped permission registration.
- `middleware/access_token_routes.go`: declares the three fallback administration routes in upstream's new access-token rule table.
- `middleware/auth_test.go`: verifies successful scoped Root requests and denial for read-only writes, unrelated scopes, non-Root roles, expired tokens, and revoked tokens.
- `web/src/i18n/locales/*.json`: preserves all seven languages and their existing fallback translations.

### How to run
```bash
env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off go build ./...
(cd relaykit && env -u GOROOT GOWORK=off go vet ./... && env -u GOROOT GOWORK=off go build ./...)
env -u GOROOT GOWORK=off make test
TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" AUDIT_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" AUDIT_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller -run '(DatabaseMatrix|Migration)'
(cd web && bun install --frozen-lockfile && bun run i18n:sync && bun run typecheck && bun run test && bun run build)
```

### Implemented
- Resolved the router and seven locale conflicts while preserving fork functionality at narrow seams.
- Fixed the semantic integration gap detected by upstream's route-coverage test: fallback routes otherwise had no access-token declaration and would reject valid scoped requests.
- Kept the existing GitHub upstream-sync/GHCR workflow and its push-triggered image build.

### Not implemented / known limitations
- Repository-wide frontend lint and format checks still report upstream-only files; all reported paths were compared with `upstream/main` and none contain fork differences. No unrelated mass cleanup was added. The four fork-owned settings TypeScript files pass their targeted checks.
- Local ctx history search is unavailable because no verified index/importable source is configured; integration used the supplied conversation context, Git history, and existing implementation notes.

### Observed results
- The external fallback relay/model-mapping regressions passed, as did complete middleware/router tests and the new scope/role/expiry/revocation test.
- Root and independent relaykit vet/build checks and the final `env -u GOROOT GOWORK=off make test` passed. A first controller suite exceeded its default ten-minute timeout during local SQLite filesystem sync under concurrent load; the active test passed alone in 1.902s, and the complete controller suite passed on rerun in 37.150s. No permanent timeout or production behavior workaround was added.
- Frontend typecheck/build passed; all 173 test files and 2,161 tests passed. i18n has zero missing/extra keys; remaining untranslated entries are upstream provider/product names and `Responses WebSocket`.
- Real database versions: SQLite 3.41.2, MySQL 8.0.46-0ubuntu0.24.04.4, PostgreSQL 16.15-0ubuntu0.24.04.1. Model and controller three-database matrices passed; task-plugin/settlement paths also passed with `TEST_TASK_DB_DIALECT=mysql` and `postgres`.
- All six fresh/latest-release (`v1.0.0-rc.41`) upgrade startup scenarios passed. Each version started at least twice; main/log markers, indexes/constraints and a 70,004-byte plugin source survived. Separate MySQL/PostgreSQL log databases were included. Schema snapshots were stable; MySQL's mutable next-ID counters were excluded after confirming that only conflict-safe role seeding changed them. Fresh MySQL/PostgreSQL had 37 main tables and 2 log tables; SQLite had 38 combined tables.
- Startup matrix command: `source /tmp/new-api-sync-20261007/env.sh && SYNC_DB_PREFIX="${SYNC_DB_USER}_v2" python3 /tmp/new-api-sync-20261007/verify_startup.py`; result log: `/tmp/new-api-sync-20261007/startup-matrix-final.log`. All validation scripts and credentials stay outside the repository.

### Other things that user need to note
- Security references: [OWASP ASVS 5.0.0](https://owasp.org/www-project-application-security-verification-standard/), [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), and [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html). This scoped integration preserves server-side role/scope enforcement, fail-closed rules, upstream credential hashing/audit behavior, and existing session handling; it is not a claim of a full-project ASVS audit.
- `.github.env` remains untracked, absent from `.gitignore`, and excluded from the Docker build context by existing env-file patterns.

## 2026-09-18 fallback relay regression fix

### Design decisions
- Restored the fallback handoff only in `controller.Relay`, immediately after shared request billing and before the ordinary random-channel retry loop.
- Reused the existing `runFallbackRelay` path instead of duplicating channel selection or changing upstream's shared retry selector. This keeps the fork-specific seam small for future upstream merges.
- Kept upstream's centralized billing refund and performance-result defers; the obsolete pre-merge fallback metrics special case was not restored.

### Modules
- `controller/relay.go`: consumes the fallback model selected by `middleware.Distribute` and runs its configured attempts.
- `controller/fallback_relay_test.go`: covers the external chat-completions path from distributor selection through a real fallback upstream request.

### How to run
```bash
env -u GOROOT GOWORK=off go test ./controller -run '^TestRelayUsesFallbackModelSelectedByDistributor$' -count=2
env -u GOROOT GOWORK=off go vet ./...
env -u GOROOT GOWORK=off go build ./...
env -u GOROOT GOWORK=off make test
```

### Implemented
- Fixed the post-merge regression where the distributor recognized a fallback model, but `controller.Relay` ignored that context and entered ordinary channel selection for the public fallback name.
- Added a regression test that previously reproduced `分组 default 下模型 auto 的可用渠道不存在（retry）` and now verifies the configured fallback channel receives the mapped upstream model.

### Not implemented / known limitations
- No database, frontend, fallback configuration format, or provider-specific behavior changed.

### Observed results
- The regression test failed deterministically twice before the fix with the reported no-channel retry error, then passed twice after the fix.
- Controller and middleware package tests passed.
- Root `go vet`, `go build ./...`, and `make test` passed; `make test` also passed the independent `relaykit` test suite.

### Other things that user need to note
- `.github.env` remains untracked and is not ignored.

## 2026-09-18 upstream sync

### Integration decisions
- Fast-forwarded local `main` to the newer `origin/main`, then merged `upstream/main` at `3524fe0b15794d8d19378827d36a7edc0b0e91ea`.
- Resolved conflicts by taking the upstream routing, audit, relay-error, and locale structures, then restoring fallback-model behavior only at narrow seams.
- Kept fallback selection as a small pre-selection branch in `middleware/distributor.go`; normal and pinned requests continue through upstream's shared `SelectChannelForRequest` path.
- Switched fallback attempts to upstream's shared `AppendUsedChannel`, retry-policy, failure-audit, and channel-error helpers instead of retaining copied controller logic.
- Preserved exactly the 22 fallback-model UI translation keys. Two stale, unused fork-only locale keys remain dropped.

### Verification
- Backend CI-equivalent checks passed:
  ```bash
  env -u GOROOT GOWORK=off go vet ./...
  (cd relaykit && env -u GOROOT GOWORK=off go vet ./...)
  env -u GOROOT GOWORK=off go build ./...
  (cd relaykit && env -u GOROOT GOWORK=off go build ./...)
  env -u GOROOT GOWORK=off make test
  ```
- Frontend dependency install, typecheck, production build, and lint/format checks for the four fork-owned TypeScript files passed.
- Full frontend test result: 149 files and 1,907 tests passed; one upstream test failed: `src/features/usage-logs/components/__tests__/group-filter.test.tsx` expects a sensitive dropdown to remain inside its masked field, while upstream commit `0cde9d94f6` now portals that dropdown to `document.body`. The production and test files match `upstream/main`; no unrelated fork patch was added.
- Repository-wide frontend lint and format checks still fail on upstream files. The failures are outside the fallback-model integration, so they were not mass-fixed.
- `bun run i18n:sync` reported zero missing and extra keys. Its remaining untranslated entries are upstream product names/terms (`SGLang`, `Zhipu GLM`, and `Responses WebSocket`).

### Database verification
- Engines: SQLite `3.41.2`, MySQL `8.0.46-0ubuntu0.24.04.4`, PostgreSQL `16.15-0ubuntu0.24.04.1`.
- Real-database model and controller matrix tests passed with `TEST_MYSQL_DSN` and `TEST_POSTGRES_DSN`, including the controller's isolated-database matrix.
- Fresh startup/migration was repeated until schema snapshots were stable on all three engines. Results: SQLite 37 combined tables; MySQL and PostgreSQL 36 main tables plus 2 tables in their separately configured log databases.
- Upgrade verification used release tag `v1.0.0-rc.37` (`385d2dfd10d821b25c8a6766bd16eea248cb1652`). The release binary was started twice, marker rows were inserted into `options` and the separate `logs` database, then the merged binary was started twice. All markers, indexes, constraints, and schema snapshots were preserved and stable on SQLite, MySQL, and PostgreSQL.

### Remote status
- Merge commit `e4591ecaaeab7317d991cf2520659e58cf976bad` was pushed to `origin/main`.
- GitHub Actions run `35343155980` completed successfully. Its `Build Docker image` job built and pushed the `main`, commit-SHA, and `latest` GHCR tags: <https://github.com/lawyer61/new-api/actions/runs/35343155980>.

## Design decisions
- Merge `upstream/main` instead of rewriting fork history.
- Prefer upstream implementations in conflicts, then reattach fallback-model behavior at narrow extension points.
- Keep fallback route registration and relay helper methods in dedicated files to reduce future overlap with upstream edits.

## Modules
- `controller/fallback_relay.go`: runs configured fallback attempts against current relay handlers.
- `relay/common/fallback_routing.go`: exposes fallback public and per-attempt model identities.
- `router/fallback-model-router.go`: registers fallback-model administration routes outside the upstream API router body.
- `service/log_info_generate.go`: records fallback attempt metadata through upstream's scoped log metadata API.
- `web/src/i18n/locales/*.json`: retains the 22 fallback-model UI keys across all supported locales.

## How to run
```bash
env -u GOROOT GOWORK=off go vet ./...
(cd relaykit && env -u GOROOT GOWORK=off go vet ./...)
env -u GOROOT GOWORK=off go build ./...
(cd relaykit && env -u GOROOT GOWORK=off go build ./...)
env -u GOROOT GOWORK=off make test
cd web
bun install --frozen-lockfile
bun run i18n:sync
bun run typecheck
bun run test
bun run build
```

## Implemented
- Added and fetched the canonical `upstream` remote.
- Merged the latest upstream `main` and resolved all conflicts.
- Preserved fallback-model routing, billing identity, error logging, API routes, and translations.
- Kept `.github.env` untracked and intentionally absent from `.gitignore`.

## Not implemented / known limitations
- The repository-wide frontend lint command currently reports pre-existing upstream lint errors outside the fallback-model changes; they were not mass-fixed to avoid unrelated fork drift.

## Observed results
- Root and independent `relaykit` vet/build checks passed.
- Root and `relaykit` test suites passed.
- Frontend typecheck passed; 60 test files and 408 tests passed.
- Frontend production build passed.
- Frontend i18n report shows zero missing, extra, or untranslated keys in all seven locales.

## Database verification
- Engines: SQLite `3.41.2`, MySQL `8.0.46-0ubuntu0.24.04.4`, PostgreSQL `16.15-0ubuntu0.24.04.1`.
- Real-database migration tests passed:
  ```bash
  TEST_MYSQL_DSN="$MYSQL_MODEL_DSN" TEST_POSTGRES_DSN="$POSTGRES_MODEL_DSN" env -u GOROOT GOWORK=off go test -count=1 ./model
  TEST_MYSQL_DSN="$MYSQL_CONTROLLER_DSN" TEST_POSTGRES_DSN="$POSTGRES_CONTROLLER_DSN" env -u GOROOT GOWORK=off go test -count=1 ./controller
  ```
- Fresh databases: the current binary completed startup, migration, `/api/status`, and graceful shutdown repeatedly on all three engines. MySQL and PostgreSQL used separate main and log databases. Their schema snapshots were unchanged on the second current-version run. SQLite needed a third run because the second run canonicalized quoting in several `CREATE TABLE` definitions; the second and third schema snapshots were identical.
- Upgrade databases: built tag `v1.0.0-rc.31`, started it twice, inserted marker rows in `options` and `logs`, then started the merged binary twice. All three engines preserved both markers, and schema snapshots were unchanged between the two merged-version runs. MySQL/PostgreSQL separate log databases were included.
- Fresh and upgraded databases contained 36 main tables; separately configured MySQL/PostgreSQL log databases contained one log table.

## Remote verification
- Merge commit `f7f394c8833b353de83c84395baac548acfbc1a5` was pushed to `origin/main`.
- GitHub Actions run `33851312554` (`Sync upstream and build Docker image`) completed successfully: <https://github.com/lawyer61/new-api/actions/runs/33851312554>.
- A manual upstream-sync verification also passed: run `33855656442` completed its `Merge upstream` step successfully and correctly skipped image builds because upstream had no newer commit: <https://github.com/lawyer61/new-api/actions/runs/33855656442>.
- `.github/workflows/ci.yml` only runs for pull requests, so the direct push did not create a separate CI run; its vet/build/test commands were run locally and passed.

## Other things that user need to note
- Local Go commands need `GOROOT` unset in this environment because the inherited value points to an older standard library.
