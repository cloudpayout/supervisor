# Research: Lightweight Browser Instances (013)

**Date**: 2026-11-23  
**Spec**: [spec.md](./spec.md)  
**Input**: Operator-recommended Chrome flags (plan message) + existing `internal/browser/chromedp.go` / `headless-chrome-flags.txt`

## R1: Baseline measurement procedure (FR-007, SC-001)

**Decision**: Capture **median aggregated RSS (MiB)** from `metrics.Aggregate` for one headless instance on `about:blank`, `running` ≥ 60s, sample every 2s for 5 minutes (150 samples), discard first 30s after `running`. Record **pre-change** on current `main`/parent commit **before** allocator edits; **post-change** on same host, same `CHROME_PATH`, single instance.

**Rationale**: Matches `status` MEMORY basis (owner + Chrome tree RSS / 1024²). Idle blank page isolates launcher overhead from casino variance.

**Alternatives**: `ps` manual sampling (rejected: diverges from product metric); multi-instance baseline (rejected: confounds fleet effects).

## R2: Lightweight Chrome flags — adopt / reject matrix

Operator suggested flags evaluated against **Spribe iframe / WebGL / canvas / fonts** guardrails (spec 012, 007, `headlessUnset*` arrays).

| Flag | Verdict | Notes |
|------|---------|-------|
| `--force-device-scale-factor=1` | **Adopt** (headless default profile) | Stabilizes layout vs DPR; aligns with fixed 1280×720. |
| `--disable-gpu` | **Reject** | Conflicts with `--enable-webgl` + `--use-angle=swiftshader` (FR-003). Breaks or degrades game canvas paths. |
| `--disable-software-rasterizer` | **Reject** | SwiftShader is the software rasterizer path for headless WebGL. |
| `--renderer-process-limit=1` | **Adopt** (headless) | Caps renderer processes; acceptable for single-tab automation; monitor iframe regressions in tests. |
| `--process-per-site` | **Adopt** (headless) | Reduces process fan-out; casino still uses cross-site iframes with site isolation already relaxed. |
| `--disk-cache-size=5242880` | **Adopt** (headless) | 5 MiB cap; low risk for session-driven runs. |
| `--media-cache-size=1` | **Adopt** (headless) | Minimal media cache. |
| `--disable-application-cache` | **Adopt** (headless) | Legacy appcache; harmless for current sites. |
| `--js-flags=--max-old-space-size=250 …` | **Defer / soften** | `250` MiB V8 heap is aggressive for embedded games; **start with `--js-flags=--max-old-space-size=384`** only (drop `--expose-gc --optimize-for-size --flush-bytecode --gc-global` in v1 — brittle across Chrome versions). Revisit if stand-in entry passes and baseline still misses SC-001. |
| `--v8-cache-options=none` | **Adopt** (headless) | Trades cold-start CPU for lower idle memory; acceptable for long-lived instances. |
| `--disable-plugins` | **Adopt** (headless) | NPAPI removed; no-op safety. |
| `--disable-notifications` | **Adopt** (headless) | No casino dependency. |
| `--disable-permissions-api` | **Adopt** (headless) | Automation does not drive permission prompts. |
| `--disable-speech-api` | **Adopt** (headless) | — |
| `--disable-webrtc` | **Adopt** (headless) | Aviator does not require WebRTC. |
| `--disable-logging` | **Adopt** (headless) | Minor; worker logs remain on disk. |
| `--disable-crash-reporter` | **Adopt** (headless) | — |
| `--disable-in-process-stack-traces` | **Adopt** (headless) | — |
| `--disable-component-extensions-with-background-pages` | **Adopt** (headless) | Fewer background extension processes. |
| `--disable-translate` | **Skip** | `chromedp.DefaultExecAllocatorOptions` already sets `disable-features=Translate,…`. |

**Rationale**: Maximize **memory** wins on headless fleet without reversing explicit Spribe/casino overrides (`headlessUnset*`, WebGL, site-isolation flags).

**Alternatives**: Apply full operator bundle verbatim (rejected: GPU/software-rasterizer flags contradict existing game profile); no new flags (rejected: fails SC-001 intent).

## R3: Lightweight tiers — headed, headless, opt-out (FR-001, FR-002, FR-018)

**Decision**: Three allocator behaviors driven by registry **`lightweight`** (from `start`; default lightweight **on** unless `--no-lightweight`):

| Tier | When | Options appended |
|------|------|------------------|
| **Full headless** | `headless && lightweight` | Full table in [browser-allocator.md](./contracts/browser-allocator.md) *Adopted flags (headless full)* |
| **Headed-safe** | `!headless && lightweight` | **`force-device-scale-factor=1` only** — no `renderer-process-limit`, no V8/cache/cache-size bundle |
| **None** | `!lightweight` | **No** 013 lightweight slices; keep existing Spribe/WebGL/012 headless headed paths only |

**Rationale**: Clarification session 2026-11-23 (option C): same `--no-lightweight` flag for headed and headless; SC-001 and FR-008 regression use default headless **with** lightweight, not `--no-lightweight`.

**Alternatives**: Headless-only opt-out flag (rejected: user chose C); always apply full bundle on headed (rejected: FR-002 / US4).

## R3b: Registry `lightweight` field (FR-018)

**Decision**: Persist **`lightweight: bool`** on each instance at `start`. Worker passes it into `AllocatorOptions`. `false` when `--no-lightweight`; `true` when headed-safe or full headless tier applies. Independent of `--memory-limit`.

**Rationale**: CLI process exits after `start`; worker must not guess profile from flags not on disk.

## R4: `--memory-limit` parsing (FR-011, MiB)

**Decision**: New `internal/memlimit` package: parse suffixes `M`/`MiB` (×1024² bytes), `G`/`GiB` (×1024³); reject `MB`/`GB`, bare numbers, ≤0. Store **`MemoryLimitBytes`** on registry row (integer bytes) for exact comparisons; display in MiB with one decimal.

**Rationale**: Binary mebibytes end-to-end; avoids float drift in warning line (`threshold% × limit`).

**Alternatives**: Store MiB float (rejected: rounding in warnings); decimal MB (rejected: spec).

## R5: Registry persistence (FR-014, FR-018)

**Decision**: Add optional JSON fields on `registry.Instance`:

- `memory_limit_bytes` (uint64, omitempty)
- `memory_threshold_percent` (int, omitempty, 1–100; default 100 when limit set and flag omitted)
- `lightweight` (bool, omitempty in JSON; **write explicit** `true`/`false` on 013 `start` rows)

Bump **`schema_version` to 2** when any 013 field is first written on a document (memory policy and/or new instances with explicit `lightweight`); readers accept version 1 rows (implicit: no memory fields; treat missing `lightweight` as legacy pre-013 behavior until stop).

**Rationale**: `status` must evaluate warnings across refreshes; worker must honor opt-out without re-parsing CLI.

## R6: Status NOTE message (FR-015)

**Decision**: Constant string **`threshold exceeded`** in NOTE column (ASCII, no punctuation required in v1). Empty string when no message.

**Rationale**: Fixed text per spec; plan leaves copy tweak to help text only.

## R7: MEMORY column formatting (FR-005)

**Decision**:

| Condition | MEMORY |
|-----------|--------|
| No limit | `{current} MiB` (unchanged, e.g. `245.3 MiB`) |
| Limit, `starting` | `unavailable/{limit} MiB` |
| Limit, `running` | `{current} MiB/{limit} MiB` |

Limit side formatted from stored bytes via same `formatMiBOneDecimal`.

**Rationale**: Clarifications require MiB on both sides; space before `MiB` matches existing current column.

## R8: Testing memory warning without live casino

**Decision**: Integration test `TestNoteThresholdExceeded` starts with `--memory-limit 1M` and `--threshold 50` (warning line 0.5 MiB) on blank headless; poll `status` output for up to **120s** until NOTE contains `threshold exceeded`. Test **MUST NOT** skip in default CI; fail if timeout.

**Rationale**: FR-008 without mocking casino; blank headless RSS typically exceeds 0.5 MiB quickly.

**Alternatives**: RSS injection hook (rejected unless timeout failures exceed 10% on CI hosts).

## R10: Baseline Record vs CI (SC-001, FR-008)

**Decision**: **Baseline Record** subsection in this file holds pre/post median MiB (T009/T014). **SC-001** percent improvement is validated there or in PR notes, not in `go test ./...`. Default CI uses **`TestHeadlessLightweightAllocatorFlags`** plus a contrasting test that **`--no-lightweight` headless** omits the headless bundle (FR-008, FR-018) in `internal/browser/chromedp_test.go` (task T006+).

**Rationale**: Host-specific RSS; CI still proves flags landed and opt-out works.

## R9: `disable-features` merging

**Decision**: Supervisor already appends `disable-features=IsolateOrigins,site-per-process`. Lightweight profile **must not** add a second conflicting `disable-features` flag; extend existing merge in code (single flag string) if Translate must remain from defaults.

**Rationale**: Chrome last-wins behavior is error-prone.

## Quickstart validation (T029, T045)

Recorded 2026-11-23 on this host:

- §1 post-change idle median: **1120.0 MiB** (see Baseline Record). Pre-change median was not captured.
- §2–§3, §6–§7: covered by `go test ./...` and `go test ./tests/integration/ -run 'OneWin|Aviator'` (both passed earlier this session).
- §4–§5: `--threshold` without `--memory-limit` exited 2; `--memory-limit 512MB` exited 2. Limit formatting and NOTE are covered by integration tests.
- §8: after `stop`, the sampled instance id was absent from the next `status`.

## SC-004 stand-in run (T042)

`go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'` passed on 2026-11-23 (stand-in pages, no live casino). No allocator guardrail change required.

## Baseline Record

*(Populate at implementation: T009 pre-change, T014 post-change.)*

| Field | Value |
|-------|-------|
| host | Linux Cedano 6.18.58.1-microsoft-standard-WSL2 x86_64 |
| chrome_binary | /usr/bin/google-chrome |
| procedure | idle headless `about:blank`, sample every 2s × 5m after 30s warmup (quickstart §1) |
| pre_median_mib | unavailable — lightweight allocator was already on this tree, so a pre-change sample cannot be taken here (T009) |
| post_median_mib | 1120.0 (149 samples, 2026-11-23, default `start --headless`) |
| sc001_pass | not evaluated — no pre-change median to compare |

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

### Research: Further Chrome RAM Reduction (014)

**Date**: 2026-11-23  
**Spec**: [spec.md](./spec.md)  
**Depends on**: [013 research](./research.md), [013 Baseline Record](./research.md#baseline-record)  
**Plan filters**: Skip flags already in 013 or chromedp defaults; never add flags undone by [bug `try-limit-of-app-config-exceeded`](../../../.specify/bugs/try-limit-of-app-config-exceeded/fix.md).

#### R1: Baseline procedure (FR-006, SC-001)

**Decision**: Same as 013 R1 (idle headless `about:blank`, 30s warmup, 2s × 150 samples, `status` MEMORY MiB). Record two medians on one host: **profile 013-only** (git parent before 014 merge or temporary disable phase-2 slice) and **profile 013+014** (default `start --headless`, no `--no-lightweight`).

**Rationale**: SC-001 compares 013 vs 014, not pre-013 main.

#### R2: 013 already present — do not add again (operator list filter)

These are **already** in `headlessLightweightOptions()`; phase-2 MUST NOT duplicate:

| Flag | 013 value |
|------|-----------|
| `force-device-scale-factor` | `1` |
| `renderer-process-limit` | `1` |
| `process-per-site` | true |
| `disk-cache-size` | `5242880` (014 **replaces** value, see R3) |
| `media-cache-size` | `1` |
| `disable-application-cache` | true |
| `js-flags` | `--max-old-space-size=384` (014 **replaces**, see R4) |
| `v8-cache-options` | `none` |
| `disable-plugins` | true |
| `disable-notifications` | true |
| `disable-permissions-api` | true |
| `disable-speech-api` | true |
| `disable-webrtc` | true |
| `disable-logging` | true |
| `disable-crash-reporter` | true |
| `disable-in-process-stack-traces` | true |
| `disable-component-extensions-with-background-pages` | true |

**Skip — chromedp defaults already on** (no second `Flag` needed): `disable-extensions`, `disable-sync`, `disable-breakpad`, `disable-default-apps`, `disable-dev-shm-usage`, `disable-hang-monitor`, `disable-ipc-flooding-protection`, `disable-popup-blocking`, `disable-prompt-on-repost`, `disable-client-side-phishing-detection`, `metrics-recording-only`, `disable-features=Translate,BlinkGenPropertyTrees` (from defaults; casino `IsolateOrigins` remains separate Supervisor flag).

#### R3: Phase-2 adopt matrix (net-new or replaced)

| Flag / change | Verdict | Notes |
|---------------|---------|-------|
| `disk-cache-size=1048576` | **Adopt (replace)** | 1 MiB cap vs 5 MiB (013); single `disk-cache-size` on command line |
| `aggressive-cache-discard` | **Adopt** | Evict cache under pressure; low game risk on session-driven runs |
| `disable-back-forward-cache` | **Adopt** | Reduces BFCache RAM |
| `disable-domain-reliability` | **Adopt** | Telemetry; not needed for automation |
| `disable-features` += `BackForwardCache,MediaRouter,AudioServiceOutOfProcess` | **Adopt (merge)** | One `disable-features` string; MUST retain `IsolateOrigins,site-per-process` from Supervisor; MUST NOT add `enable-features` |
| `js-flags=--max-old-space-size=320` | **Adopt (replace)** | Shipped value. Full-window median 1121.2 MiB |
| `js-flags` with `expose-gc,optimize-for-size,...` | **Reject** | 013 R2 brittle across Chrome versions |
| `js-flags=--max-old-space-size=250` | **Reject (measured)** | Stand-ins passed. Full-window median 1121.9 MiB, no idle win vs 320. Reverted (T030) |
| `disable-gpu` | **Reject** | 013 WebGL guardrail |
| `disable-software-rasterizer` | **Reject** | SwiftShader |
| `disable-translate` | **Skip** | Already in chromedp default `disable-features` |
| `no-zygote` / `single-process` | **Reject** | Stability / iframe risk on WSL2 |
| `disable-shared-workers` | **Reject (measured)** | Stand-ins passed. With heap 250, median 1122.1 MiB. No idle win. Reverted (T030) |

#### R4: Bug `try-limit-of-app-config-exceeded` / Spribe — NEVER add (forbidden list)

From [assessment](../../../.specify/bugs/try-limit-of-app-config-exceeded/assessment.md) and `headlessUnset*` arrays — phase-2 MUST **not** pass these switches as enabled disables:

| Flag | Required state on headless |
|------|----------------------------|
| `disable-background-networking` | **Unset** (`false` override) |
| `disable-background-timer-throttling` | **Unset** |
| `disable-backgrounding-occluded-windows` | **Unset** |
| `disable-renderer-backgrounding` | **Unset** |
| `disable-remote-fonts` | **Unset** |
| `disable-reading-from-canvas` | **Unset** |
| `safebrowsing-disable-auto-update` | **Unset** |
| `enable-features=NetworkService,NetworkServiceInProcess` | **Unset** |
| Headless desktop `user-agent` | **Must remain** (do not remove -4 fix) |

**Rationale**: Re-adding Puppeteer-style background suppression or removing UA breaks Spribe config bootstrap (live and stand-in).

#### R5: Operator confusion — limits vs flags (FR-007)

**Decision**: Document in [contracts/operator-memory-limits.md](./contracts/operator-memory-limits.md): `--memory-limit` only affects `status` WARNING columns; phase-2 flags reduce typical RSS.

#### R6: CI vs baseline (SC-001)

**Decision**: Unit test `TestHeadlessPhase2AllocatorFlags` gates regressions; SC-001 percent improvement recorded in **Baseline Record (014)** below, not default CI.

#### Baseline Record (014)

| Field | Value |
|-------|-------|
| host | WSL2 (reference; same as 013 Baseline Record) |
| chrome_binary | CHROME_PATH / PATH (same host as 013) |
| procedure | 013 R1 / spec 014 — idle headless `about:blank`, 30s discard, 2s × 150 samples |
| median_013_mib | 1125.3 same-day control (150 samples × 2s after 30s, 2026-11-23, 013 bundle only: `disk-cache-size=5242880`, `js-flags=384`, no phase-2 slice; min 964.3, max 1126.5). Imported earlier figure 1120.0 is superseded for this comparison. |
| median_014_mib | 1122.1 with heap 250 + `disable-shared-workers` (min 961.1, max 1134.1). Heap 320 alone was 1121.2. Shipped profile is heap 320 without `disable-shared-workers`. |
| sc001_pass | no — (1125.3−1122.1)/1125.3 = 0.3%, under 15%. Idle blank-page RSS on this host does not move with these flags. |
| js_flags_final | `320` |

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

### Research: Aggressive Chrome RAM Reduction (015 / Phase 3)

**Date**: 2026-11-23  
**Spec**: [spec.md](./spec.md)  
**Depends on**: [014 research](./research.md) Baseline Record (014)  
**Operator input**: Flag list from spec Input line

#### R1: Baseline procedure (FR-006, SC-001)

**Decision**: Same as 013/014: idle headless `about:blank`, 30s warmup discard, 2s × 150 samples, `status` MEMORY MiB median. Compare **phase-3 (015)** default profile vs **014** median on same host (**use 1122.1 MiB shipped 014 reference** or re-measure 014 same day before 015 lands).

**Rationale**: SC-001 is vs 014, not 013.

#### R2: Operator list — adopt / reject / skip

| Flag / proposal | Verdict | Notes |
|-----------------|---------|-------|
| `process-per-site` | **Skip (013)** | Already in `headlessLightweightOptions()` |
| `disable-application-cache` | **Skip (013)** | Already present |
| `v8-cache-options=none` | **Skip (013)** | Already present |
| `disable-gpu` | **Reject** | Conflicts with headless `enable-webgl` + ANGLE SwiftShader path (013/014 guardrail) |
| `disable-webgl` | **Reject** | Contradicts `chromedp.Flag("enable-webgl", true)`; breaks canvas games (FR-004) |
| `disable-3d-apis` | **Reject** | Same as WebGL policy for supported games |
| `disable-background-networking` | **Reject** | Bug **-4** / Spribe; must keep unset on headless |
| `single-process` | **Reject** | Stability, iframe, WSL2 (013/014 research) |
| `js-flags=--max-old-space-size=128 --expose-gc --optimize-for-size --flush-bytecode --gc-global` | **Reject (default profile)** | FR-005; brittle; 014 showed heap steps did not move idle RSS; stand-in risk |
| `memory-pressure-off` | **Adopt (phase-3 slice)** | Only net-new operator flag not in 013/014; low game risk; verify Chrome accepts switch |

**Rationale**: Spec FR-003–FR-005; 014 idle baseline showed safe flags barely move RSS — phase 3 must not trade game entry for unproven switches.

**Alternatives**: Ship full operator bundle verbatim (rejected: violates FR-004/FR-005); experimental opt-in CLI (out of scope for 015).

#### R3: Interaction with 014 shipped profile

**Decision**: Phase-3 **appends** after phase-2; do **not** remove `enable-webgl` / `use-angle=swiftshader`. Do **not** add flags that duplicate 013/014 keys.

**Rationale**: Operator list would disable GPU stack that product explicitly enables.

#### R4: Bug **-4** blocklist (unchanged)

Phase-3 MUST NOT pass as enabled disables: `disable-background-networking`, background throttling quartet, `disable-remote-fonts`, `disable-reading-from-canvas`, `safebrowsing-disable-auto-update`, `enable-features=NetworkService,...`.

#### R5: SC-001 when all proposals reject except one small adopt

**Decision**: If after 015 ship median idle MiB is still within noise of 014 (**&lt;15%** improvement), set `sc001_pass=no` and satisfy alternate SC-001 wording: matrix documents compatibility-driven rejects + measured outcome ([spec SC-001](./spec.md)).

**Outcome (2026-11-23)**: `sc001_pass=no`. Median **1126.2 MiB** vs 014 **1122.1 MiB**. Rejected proposals stay off the default profile (FR-003–FR-005). `memory-pressure-off` remains the only adopt because Chrome accepts it and it does not touch the WebGL or Spribe networking path; it did not cut idle `about:blank` RSS on this host.

#### R6: CI vs baseline

**Decision**: `TestHeadlessPhase3AllocatorFlags` (or extend Phase2 test) in default `go test`; SC-001 percent in Baseline Record (015), not CI gate.

#### Baseline Record (015)

*(Fill during implementation.)*

| Field | Value |
|-------|-------|
| host | WSL2 linux (same reference host as 014, 2026-11-23) |
| chrome_binary | Google Chrome 157.0.8103.78 (`/usr/bin/google-chrome`); `--memory-pressure-off` accepted (`dump-dom about:blank` exit 0, no unrecognized-switch error) |
| procedure | 014 R1 |
| median_014_mib | 1122.1 (from [014 Baseline](./research.md), shipped heap 320) |
| median_015_mib | 1126.2 (150 samples × 2s after 30s warmup, 2026-11-23, instance `x6qejddpf73ta`; min 965.5, max 1127.0). About **0.4% higher** than 1122.1, not ≥15% lower. |
| sc001_pass | no |
| phase3_adopted | `memory-pressure-off` |
| validation | `go test ./... -count=1` passed 2026-11-23 (integration 162.7s), including OneWin/Aviator stand-ins. Opt-out covered by `TestHeadlessPhase3AllocatorFlags` / lightweight tier tests. |

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

### Research: Aggressive RAM Experiment (016)

**Date**: 2026-11-24  
**Spec**: [spec.md](./spec.md)  
**Before profile**: [015 research](./research.md) Baseline Record (015) — **median_015_mib** ~1126.2 (reference) / shipped 015 path

#### R1: Merge 013/014/015 + experiment (FR-003)

**Decision**: **Retain** 013, 014, and 015 lightweight slices on default headless. **Append** `headlessExperimentalLightweightOptions()` **last** when `headless && lightweight`.

**Rationale**: Spec requires experiment set **with** merge, not a wholesale replacement of prior tiers.

**Override rules**:

| Conflict | Resolution |
|----------|------------|
| `enable-webgl` + `use-angle=swiftshader` (headless base) vs experiment GPU/WebGL/3D disables | Do **not** pass `enable-webgl` / `use-angle` when `headless && lightweight` (**016** path only). |
| Phase-2 `js-flags=--max-old-space-size=320` vs experiment **128** bundle | Emit **one** `js-flags`: experimental value only (skip phase-2 `js-flags` when experimental slice is applied). |
| `disable-software-rasterizer` | Allowed on experiment path (explicit in spec Input); was forbidden on **015** default — **016** supersedes for default headless only. |
| `disable-background-networking` | **Not** in experiment; headless unset policy unchanged. |

**Alternatives considered**: Replace 013–015 with experiment-only (rejected: spec merge language); stack experiment on top while keeping WebGL enable (rejected: contradicts Input).

#### R2: `--no-lightweight` performance-neutral profile (FR-001, FR-002)

**Decision**: When `!lightweight`, allocator appends **none** of: `headlessLightweightOptions`, phase 2, phase 3, experimental. Headless still applies: viewport, user-agent, unset blocks (bug **-4**), casino `disable-features` (without phase-2 extra features merge when `!lightweight` — existing **013** behavior).

**Rationale**: Operator requested no RAM/performance flags on `--no-lightweight`; use as measurement control.

**Alternatives**: Aggressive on `--no-lightweight` (rejected in spec edits).

#### R3: Chrome smoke (six switches)

**Decision**: Smoke on Google Chrome 157.0.8103.78. The full set including `--single-process` makes the browser process **segmentation fault** during chromedp `Log.enable` (`browser process exited: signal: segmentation fault`). Without `--single-process`, default headless reaches `running`. **Shipped argv omits `--single-process`** so Supervisor can open pages. The other five experiment switches stay on default headless lightweight.

**Rationale**: Shipping the segfaulting switch makes every headless start fail (stand-ins and blank pages). Research R3 allowed recording a switch the reference Chrome cannot run; stand-ins cannot be authoritative if the browser never starts.

**Alternatives considered**: Keep `--single-process` and fail all headless tests (rejected: product cannot start).

#### R4: Baseline procedure (FR-006, SC-003)

**Decision**: Same as 013–015: idle headless `about:blank`, 30s warmup, 2s × 150 samples, `status` MEMORY median.

| Arm | Command |
|-----|---------|
| Before (015) | Pre-016 binary or documented **median_015_mib** |
| After (016 default) | `supervisor start --headless` |
| Control (optional) | `supervisor start --headless --no-lightweight` — label `performance_flags=none` |

**Success bar**: **≥10%** lower median than 015 on same host (spec US2); document shortfall if not met.

#### R5: Stand-ins and rollback (FR-007, SC-004)

**Decision**: Run `go test ./tests/integration/ -run 'OneWin|Aviator'` on default headless **after** 016 lands. If failures attribute to experiment flags, document **rollback plan**: revert experimental slice and restore headless `enable-webgl` + **015** profile on default path (follow-up task or hotfix branch).

**US2 AC2 follow-up (2026-11-24)**: **median_016_default_mib** is not at least 10% below **median_015_mib** (about 2.9% higher). Stand-ins passed, so this feature does **not** revert the allocator. Planned follow-up (separate spec, not executed here): remove `headlessExperimentalLightweightOptions` from the default headless path and restore the **015** profile (`enable-webgl`, `use-angle=swiftshader`, phase-2 `js-flags` at 320, no GPU/WebGL/3D/software-rasterizer disables). Until that follow-up ships, the tree keeps the five switches Chrome 157 can run, with `--single-process` omitted per R3.

**Rationale**: Spec US2 and US3; Constitution principle **V** conditional in plan.

**Alternatives**: Automatic revert inside 016 when RAM misses the bar (rejected: stand-ins pass and the feature’s job is to record the experiment). Ship with no follow-up plan (rejected: US2 AC2 requires a planned 015-only rollback when RAM does not improve).

#### R6: CI vs baseline

**Decision**: Allocator unit tests (`TestHeadlessExperimental*`, `TestNoLightweightNeutral`) in default `go test`; RAM percent and stand-in pass/fail in **Baseline Record (016)**, not CI hard gate unless team adds later.

#### Baseline Record (016)

*(Fill during implementation.)*

| Field | Value |
|-------|-------|
| host | WSL2 (same reference host as 015, 2026-11-24) |
| chrome_binary | Google Chrome 157.0.8103.78 (`/usr/bin/google-chrome`) |
| procedure | R4 |
| median_015_mib | 1126.2 (imported from [015 Baseline](./research.md)) |
| median_016_default_mib | 1158.4 (150 samples × 2s after 30s, instance `bngjpzehytd7q`; min 989.5, max 1162.0) |
| median_016_no_lightweight_control_mib | 1123.9 (`performance_flags=none`; 150 samples × 2s after 30s, instance `5bba6xomdu5l4`; min 963.7, max 1146.4) |
| ram_improvement_pct | about **-2.9%** (higher than 015, not ≥10% lower) |
| standins_pass | yes (`go test ./tests/integration` passed 2026-11-24, including OneWin/Aviator, after omitting `single-process`) |
| rollback_recommended | no for the five shipped switches (stand-ins pass). `--single-process` must stay omitted on this Chrome (segfault). |
| experiment_argv_notes | one `js-flags` (128 bundle); no `enable-webgl` / `use-angle` on default headless lightweight; no `single-process` |

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

### Research: Headless Shell and Performance Flags (017 / Phase 4)

**Date**: 2026-11-24  
**Spec**: [spec.md](./spec.md)  
**Before profile**: [015 research](./research.md) — **median_015_mib** ~1126.2 MiB; shipped **015** path (no 016 experiment)  
**Operator input**: [chrome-performance-flags.txt](../../chrome-performance-flags.txt)

#### R1: Baseline procedure (FR-008, SC-001)

**Decision**: Same as 013–016: idle headless `about:blank`, 30s warmup, 2s × 150 samples, `status` MEMORY median. Compare **017** default vs **015** median on same host. Optional control: `start --headless --no-lightweight` labeled `performance_flags=none`.

**Success bar**: **≥10%** lower than **015** median, or document reject/ineffective outcome per **SC-001**.

#### R2: Operator list — adopt / reject / skip (pre-smoke lock; implement may adjust after stand-ins)

| Flag / proposal | Verdict | Notes |
|-----------------|---------|-------|
| `disable-crash-reporter` | **Skip (013)** | Already in lightweight tier |
| `disable-breakpad` | **Adopt (amendment)** | Explicit in 013 bundle |
| `media-cache-size=1` | **Skip (013/014)** | Duplicate in operator file |
| `disable-application-cache` | **Skip (013)** | Already present |
| `renderer-process-limit=1`, `process-per-site` | **Skip (013)** | Already present |
| `disable-background-networking` | **Reject** | FR-003; bug **-4** |
| `no-sandbox` | **Adopt (amendment)** | Shipped with 016 slice; see R3b |
| `single-process` | **Adopt (amendment)** | Shipped on headless shell per operator request |
| `no-zygote` | **Adopt (amendment)** | Pairs with single-process |
| `disable-gpu-compositing` | **Adopt candidate** | Does not remove `enable-webgl`; GPU stack partial disable |
| `disable-gpu-rasterization` | **Adopt candidate** | Same |
| `disable-accelerated-2d-canvas` | **Adopt candidate** | Canvas game risk — stand-in gate |
| `disable-accelerated-video-decode` | **Adopt candidate** | Low game risk for Aviator path |
| `disable-component-update` | **Adopt candidate** | Reduces background work |
| `disable-features` += `OnDeviceModel`, `PaintHolding`, `AudioServiceOutOfProcess` | **Adopt candidate** | Merge into `casinoDisableFeatures` / phase-4 slice without dropping IsolateOrigins merge |

**Rationale (initial)**: **015** kept WebGL + SwiftShader; phase-4 targets compositor/raster/video paths. **Final (R3b)**: 016 wholesale GPU/WebGL off and process-model flags adopted per operator amendment; **`disable-background-networking=true`** still rejected.

**Alternatives**: Ship full `chrome-performance-flags.txt` verbatim (rejected: includes forbidden `disable-background-networking` and high-risk process flags).

#### R3: Revert spec 016 experimental (FR-011) — original 017 plan

**Decision (initial implement)**: Delete use of `headlessExperimentalLightweightOptions()` on default headless lightweight. Restore headless base **with** `enable-webgl` + `use-angle=swiftshader` when `lightweight`. Restore phase-2 **`js-flags=--max-old-space-size=320`** (single bundle, no 128 experiment).

**Rationale**: Operator declared **015** successful; **016** raised idle RAM and disabled WebGL on default path.

#### R3b: Operator amendment — 016 + process flags on lightweight (2026-11-24)

**Decision**: Re-append **`headlessExperimentalLightweightOptions()`** after phase-4 on `headless && lightweight`, including **`single-process`**, **`no-zygote`**, **`no-sandbox`**, and 128 **`js-flags`**; omit **`enable-webgl`** / **`use-angle`** on lightweight; omit phase-2 **320** `js-flags` when experimental is active. Add explicit **`disable-breakpad`** to 013 bundle. **`disable-background-networking=true`** remains **reject** (unset block keeps `=false`).

**Rationale**: Operator requested full `chrome-performance-flags.txt` coverage except background networking; supersedes R3 shipped argv on branch **013-optimizing-browsers** / PR #16.

**Contract**: [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md)

#### R4: chrome-headless-shell provisioning (FR-005, FR-006)

**Decision**: Add `scripts/fetch-chrome-headless-shell.sh` downloading **Chrome for Testing** `chrome-headless-shell-linux64.zip` pinned to **157.0.8103.78** (same major as reference host full Chrome **157.0.8103.78** used in 015/016 baselines). Extract to repo-root `bin/chrome-headless-shell` (mode `755`). Add `bin/chrome-headless-shell` to `.gitignore`. Record exact CfT build string in Baseline Record **headless_shell_version**.

**Runtime**: `browser.HeadlessShellPath()` in **`internal/browser/executable.go`** returns absolute path; `AllocatorOptions` uses `chromedp.ExecPath` from that function when `headless`, never headed `Executable()` that reads `CHROME_PATH`.

**Headed**: Unchanged `Executable()` (`CHROME_PATH` then PATH).

**Missing bundle**: `start --headless` fails preflight with message naming `scripts/fetch-chrome-headless-shell.sh` — **no** fallback to full Chrome.

**Rationale**: Spec FR-006/007; smaller headless footprint; reproducible CI path once script runs in setup.

**Alternatives**: Commit binary to repo (rejected: constitution secrets/size); use system `google-chrome --headless` only (rejected: spec requires shell artifact).

#### R5: CHROME_PATH on headless (FR-007)

**Decision**: **Ignore** `CHROME_PATH` when resolving headless binary. If `CHROME_PATH` is set at headless `start`, emit one-line stderr notice: headless uses bundled shell only (plan UX; not a failure).

**Rationale**: Spec forbids selecting full Chrome via env on headless; operators commonly export `CHROME_PATH` for headed debugging.

#### R6: Ephemeral profiles (FR-012, FR-013)

**Decision**: Keep current layout `profiles/<instanceID>` per start. **Verify** (do not reimplement) `RemoveProfile` on: worker defer, `stop`, failed start rollback, `reconcile` dead instance. Add integration test: start headless → assert profile dir exists while `running` → `stop` → assert dir absent; repeat **N=10** cycles for **SC-007**.

**Rationale**: Spec operator constraint; code path largely exists per worker `run.go` and `cli/stop.go`.

**In-run growth (FR-014)**: Rely on existing 013/014 cache limits (`disk-cache-size`, `disable-application-cache`, `aggressive-cache-discard`, etc.) plus phase-4 adopt candidates that reduce GPU/compositor work. Document in operator-flag matrix which adopts address FR-014; no mid-run profile wipe (out of scope).

**FR-012 verification**: Integration test asserts two sequential headless starts receive **different** `profile_dir` values in registry while each is active; paths must not be reused after stop.

#### R7: Stand-ins and rollback (FR-009, SC-003)

**Decision**: Run `go test ./tests/integration/ -run 'OneWin|Aviator'` after shell switch + phase-4 adopts. If fail: drop last adopt batch or reject failing flags in matrix; do not ship headless shell default if stand-ins fail entirely (blocker).

#### R8: CI vs baseline

**Decision**: Unit + integration in default `go test`; RAM median and stand-ins in **Baseline Record (017)**. **Mandatory local/CI prerequisite**: run `scripts/fetch-chrome-headless-shell.sh` before any headless `start` or headless integration test. Integration helpers **skip** with a clear message when `bin/chrome-headless-shell` is absent so `go test ./...` on headed-only subsets still works; headless-specific tests fail closed when shell required. Document in [quickstart.md](./quickstart.md) and root `README.md` Development section.

#### Baseline Record (017)

*(Fill during implementation.)*

| Field | Value |
|-------|-------|
| host | WSL2 (same reference host as 015, 2026-11-24) |
| headless_shell_version | Google Chrome for Testing 157.0.8103.78 |
| headless_shell_path | `bin/chrome-headless-shell` (symlink to `bin/chrome-headless-shell-linux64/chrome-headless-shell` with ICU data) |
| procedure | R1 |
| median_015_mib | 1126.2 (import from 015) |
| median_017_mib | 604.6 (150 samples × 2s after 30s, instance `rckjzblycj7a4`; min 604.3, max 604.7) |
| median_017_no_lightweight_control_mib | 600.2 (150 samples × 2s after 30s, instance `5pj4ywrjoq32o`; min 600.0, max 601.2; `performance_flags=none`) |
| ram_improvement_pct | about **46%** lower than 015 (1126.2 → 604.6); meets the 10% bar |
| standins_pass | yes (`go test ./tests/integration -run 'OneWin|Aviator'` passed 2026-11-24 on chrome-headless-shell 157) |
| phase4_adopted_flags | disable-gpu-compositing, disable-gpu-rasterization, disable-accelerated-2d-canvas, disable-accelerated-video-decode, disable-component-update, disable-features += OnDeviceModel,PaintHolding (AudioServiceOutOfProcess already in 014). FR-014: those plus existing 013/014 cache limits. |
| operator_amendment_2026_11_24 | 016 slice re-shipped; `disable-breakpad`; `single-process`, `no-zygote`, `no-sandbox`; 128 js-flags; no WebGL on lightweight; see R3b and shipped-lightweight-argv-amendment.md |
| sc006_sc007_pass | yes (`TestProfileRemovedAfterStop`, `TestProfileUniquePerInstance`, `TestProfileTenCycles` passed 2026-11-24) |
