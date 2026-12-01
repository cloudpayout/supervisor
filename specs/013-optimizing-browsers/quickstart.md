# Quickstart: validate 013 optimizing browsers

**Branch**: `013-optimizing-browsers`  
**Spec**: [spec.md](./spec.md)

## Prerequisites

- Linux or WSL2, Chrome/Chromium on `PATH` or `CHROME_PATH`
- Built `supervisor` from this branch (`go build -o supervisor ./cmd/supervisor`)

## 1. Baseline memory (pre or post comparison)

```bash
./supervisor start --headless
# wait until status shows running
./supervisor status
# record MEMORY (MiB) every 2s for 5m; compute median
./supervisor stop <id>
```

Use **default** headless (lightweight **on**). Do **not** pass `--no-lightweight` for SC-001. Document median in PR notes; post-change median should be ≥20% lower vs pre-change on same host ([SC-001](./spec.md#success-criteria-mandatory)).

## 2. Lightweight headless starts (regression)

```bash
go test ./tests/integration/... -run 'Headless|Start|Status|Lightweight' -count=1
go test ./internal/browser/... -run 'Lightweight' -count=1
```

Expect pass with no live casino. Contrast:

```bash
./supervisor start --headless --no-lightweight
# worker must omit headless lightweight bundle; lifecycle still succeeds
./supervisor stop <id>
```

## 3. Headed lightweight vs opt-out

```bash
./supervisor start
# headed-safe tier only (visible window)

./supervisor start --no-lightweight
# no 013 lightweight extras; visible window
```

Compare allocator tests or flag introspection per [browser-allocator.md](./contracts/browser-allocator.md).

## 4. Memory limit + NOTE column

```bash
./supervisor start --headless --memory-limit 512MiB --threshold 80
./supervisor status
```

Expect header includes **NOTE**; MEMORY like `NNN.N MiB/512.0 MiB` (space before each `MiB`); NOTE empty while below 80% of limit.

Combine with opt-out (independent flags):

```bash
./supervisor start --headless --no-lightweight --memory-limit 512MiB
```

Low-limit smoke (integration test pattern):

```bash
./supervisor start --headless --memory-limit 1M --threshold 50
./supervisor status
# NOTE may show "threshold exceeded" once RSS > 0.5 MiB
```

## 5. Invalid flags

```bash
./supervisor start --headless --threshold 90
# expect usage error, no ID

./supervisor start --headless --memory-limit 512MB
# expect rejection of decimal MB
```

## 6. Mixed fleet

Start one default headless, one `--no-lightweight` headless, and one headed; confirm each row keeps its profile until `stop` (no cross-instance leakage).

## 7. Stand-in game entry (if available)

Re-run existing OneWin Aviator stand-in / integration checks from spec 007 after allocator change ([SC-004](./spec.md)).

## 8. Status refresh and SC-006 (manual)

Verifies [SC-006](./spec.md#success-criteria-mandatory): stopped rows vanish after one `status`; running row MEMORY aligns with baseline story.

```bash
./supervisor start --headless
ID=<id from output>
./supervisor status
# note MEMORY for running row (MiB)
./supervisor stop "$ID"
./supervisor status
# expect stopped instance absent from table within one refresh
```

Compare running MEMORY from the first `status` to **Baseline Record** `pre_median_mib` in [research.md](./research.md): post-change idle SHOULD be lower when measured per §1 (T009/T014). Record pass/fail in PR notes (task T029).

## Contracts

- CLI: [contracts/cli.md](./contracts/cli.md)
- Allocator: [contracts/browser-allocator.md](./contracts/browser-allocator.md)
- Registry: [contracts/registry-schema.json](./contracts/registry-schema.json)

## Amendment — formerly `specs/014-optimizing-browsers-2`

- **Formerly**: `specs/014-optimizing-browsers-2`
- **Folded**: 2026-12-01

### Quickstart: validate 014 optimizing browsers-2

**Branch**: `013-optimizing-browsers`  
**Spec**: [spec.md](./spec.md)  
**Prerequisite**: Spec **013** implemented on this branch.

#### Prerequisites

- Linux or WSL2, Chrome on `PATH` or `CHROME_PATH`
- `go build -o supervisor ./cmd/supervisor`

#### 1. Compare 013 vs 014 idle MEMORY (SC-001 manual)

Measure **013-only** (disable phase-2 slice temporarily or use pre-014 commit) and **default** headless on the same host, same procedure as [013 quickstart §1](./quickstart.md).

Record both medians in [research.md](./research.md) Baseline Record (014). Target: **014 median ≥15% lower** than 013 median.

#### 2. Unit allocator regression

```bash
go test ./internal/browser/... -run 'Phase2|Lightweight' -count=1
```

Expect phase-2 flags present; bug **-4** unset flags still honored (no `enable-features`, background flags unset).

#### 3. Stand-in reliability (SC-003)

```bash
go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'
```

Must pass before lowering `js-flags` to 320 if gated.

#### 4. Default suite

```bash
go test ./... -count=1
```

#### 5. Memory limit sanity (unchanged from 013)

```bash
./supervisor start --headless --memory-limit 600MiB
./supervisor status
```

Expect `… MiB/600.0 MiB`; NOTE may show `threshold exceeded` while instance stays `running` — **not** capped at 600 MiB. See [operator-memory-limits.md](./contracts/operator-memory-limits.md).

#### 6. Opt-out

```bash
./supervisor start --headless --no-lightweight
```

Neither 013 nor 014 lightweight slices apply.

#### SC-001 outcome

On the reference host (2026-11-23), the full idle window did **not** meet the 15% bar. A same-day 013-only control median was **1125.3 MiB**. The 014 profile with a 250 MiB V8 heap and shared workers disabled was **1122.1 MiB** (about **0.3%** lower). Heap 320 alone was **1121.2 MiB**. Details are in [research.md](./research.md) Baseline Record (014).

Phase-2 flags stay on the default headless lightweight profile because they are safe for the OneWin/Aviator stand-ins. They did not reduce idle `about:blank` RSS on this host. A live casino page may still differ. `--memory-limit` remains a `status` warning policy, not a cap on Chrome RSS.

#### Contracts

- Phase-2 allocator: [contracts/browser-allocator-phase2.md](./contracts/browser-allocator-phase2.md)
- Limits vs flags: [contracts/operator-memory-limits.md](./contracts/operator-memory-limits.md)

## Amendment — formerly `specs/015-optimizing-browsers-3`

- **Formerly**: `specs/015-optimizing-browsers-3`
- **Folded**: 2026-12-01

### Quickstart: validate 015 optimizing browsers-3

**Branch**: `013-optimizing-browsers`  
**Spec**: [spec.md](./spec.md)  
**Prerequisite**: Spec **014** implemented.

#### Prerequisites

- Linux or WSL2, Chrome on `PATH` or `CHROME_PATH`
- `go build -o supervisor ./cmd/supervisor`

#### 1. Compare 014 vs 015 idle MEMORY (SC-001 manual)

Same procedure as [014 quickstart §1](./quickstart.md) (150 samples, 30s warmup). Record medians in [research.md](./research.md) Baseline Record (015). Reference **014** median from [014 research](./research.md).

#### 2. Review operator matrix

Read [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md) — most aggressive proposals should **not** appear on the command line.

#### 3. Unit allocator regression

```bash
go test ./internal/browser/... -run 'Phase3|Phase2|Lightweight' -count=1
```

Expect phase-3 adopt flag(s) if any; `enable-webgl` and `use-angle=swiftshader` still present; forbidden flags absent.

#### 4. Stand-in reliability (SC-003)

```bash
go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'
```

#### 5. Default suite

```bash
go test ./... -count=1
```

#### 6. Opt-out

```bash
./supervisor start --headless --no-lightweight
```

No 013/014/015 lightweight slices.

#### SC-001 outcome

On the reference host (2026-11-23, Google Chrome 157.0.8103.78), the phase-3 profile did **not** meet the 15% bar. The documented **014** median is **1122.1 MiB**. The **015** window (150 samples after 30s) was **1126.2 MiB** (min 965.5, max 1127.0), about **0.4% higher**. Details are in [research.md](./research.md) Baseline Record (015).

The only adopted switch is `--memory-pressure-off`. GPU, WebGL, 3D, background-networking, single-process, and the aggressive `js-flags` bundle stay rejected. `--memory-limit` remains a `status` warning policy, not a cap on Chrome RSS.

#### Contracts

- Phase-3 allocator: [contracts/browser-allocator-phase3.md](./contracts/browser-allocator-phase3.md)
- Operator matrix: [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md)

## Amendment — formerly `specs/016-optimizing-browsers-experimental`

- **Formerly**: `specs/016-optimizing-browsers-experimental`
- **Folded**: 2026-12-01

### Quickstart: validate 016 optimizing browsers-experimental

**Branch**: `013-optimizing-browsers`  
**Spec**: [spec.md](./spec.md)  
**Prerequisite**: Spec **015** implemented on tree.

#### Prerequisites

- Linux or WSL2, Chrome on `PATH` or `CHROME_PATH`
- `go build -o supervisor ./cmd/supervisor`

#### 1. Compare 015 vs 016 default idle MEMORY (SC-003)

Same procedure as [015 quickstart §1](./quickstart.md) (150 samples, 30s warmup).

| Arm | Command |
|-----|---------|
| Reference 015 | Pre-016 binary or documented **median_015_mib** in [015 research](./research.md) |
| 016 default | `./supervisor start --headless` |
| Control (optional) | `./supervisor start --headless --no-lightweight` |

Record in [research.md](./research.md) Baseline Record (016).

#### 2. Allocator regression

```bash
go test ./internal/browser/... -run 'Experimental|NoLightweight|Phase3|Lightweight' -count=1
```

Expect the five shipped experiment switches on default headless lightweight (`disable-gpu`, `disable-webgl`, `disable-3d-apis`, `disable-software-rasterizer`, experimental `js-flags`); **no** `single-process` on Chrome 157; **no** experiment flags on `--no-lightweight`.

#### 3. Stand-in reliability (SC-004, FR-007)

```bash
go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'
```

Run against **default** `start --headless` (integration helpers use default lightweight). Record pass/fail in Baseline Record (016).

#### 4. Default non-game suite

```bash
go test ./... -count=1
```

#### 5. Help text (SC-006)

```bash
./supervisor start --help
```

Expect: default headless uses aggressive RAM switches; `--no-lightweight` skips all RAM tuning.

#### 6. Opt-out control

```bash
./supervisor start --headless --no-lightweight
```

Must omit 013/014/015/016 performance flags ([no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md)).

#### SC-003 outcome

On the reference host (2026-11-24, Google Chrome 157.0.8103.78), default headless did **not** meet the 10% bar versus **015**. The documented **015** median is **1126.2 MiB**. The **016** default window (150 samples after 30s) was **1158.4 MiB** (min 989.5, max 1162.0), about **2.9% higher**. The control arm `start --headless --no-lightweight` (`performance_flags=none`) measured **1123.9 MiB** (min 963.7, max 1146.4) on the same procedure.

Shipped default argv uses the five switches that start on this Chrome: GPU, WebGL, 3D APIs, and software rasterizer disabled, plus one `js-flags` bundle at old-space 128. `--single-process` stays off (startup segfault). Stand-in tests including OneWin and Aviator passed. Because idle RAM did not improve, a follow-up to restore the **015-only** default is planned in research §R5 and is not executed in this feature. Details are in [research.md](./research.md) Baseline Record (016).

#### Contracts

- Experimental allocator: [contracts/browser-allocator-experimental.md](./contracts/browser-allocator-experimental.md)
- No-lightweight: [contracts/no-lightweight-neutral.md](./contracts/no-lightweight-neutral.md)

## Amendment — formerly `specs/017-optimizing-browsers-4`

- **Formerly**: `specs/017-optimizing-browsers-4`
- **Folded**: 2026-12-01

### Quickstart: validate 017 optimizing browsers-4

**Branch**: `013-optimizing-browsers`  
**Spec**: [spec.md](./spec.md)  
**Prerequisite**: Spec **015** on tree; **016** experimental slice removed per plan.

#### Prerequisites

- Linux or WSL2  
- `go build -o supervisor ./cmd/supervisor`  
- **Required before headless `start` or headless integration tests** (see research R8): provision **chrome-headless-shell** pinned to **157.0.8103.78**:

```bash
./scripts/fetch-chrome-headless-shell.sh
test -x ./bin/chrome-headless-shell && ./bin/chrome-headless-shell --version
```

Without the bundled shell, headless `start` fails preflight. Headed tests and non-headless packages in `go test ./...` may still run; headless integration tests skip or fail fast per `tests/integration/headless_shell_require.go`.

#### 1. Headless uses bundled shell (SC-002, FR-007)

```bash
export CHROME_PATH=/usr/bin/google-chrome   # must NOT affect headless
./supervisor start --headless
### Confirm process argv uses .../bin/chrome-headless-shell (plan: ps or integration test)
./supervisor stop <id>
```

Headed control (still respects `CHROME_PATH`):

```bash
export CHROME_PATH=/usr/bin/google-chrome
./supervisor start
./supervisor stop <id>
```

#### 2. Compare 015 vs 017 idle MEMORY (SC-001)

Same procedure as [015 quickstart §1](./quickstart.md) (150 samples, 30s warmup).

| Arm | Command |
|-----|---------|
| Reference 015 | Documented **median_015_mib** in [015 research](./research.md) |
| 017 default | `./supervisor start --headless` |
| Control (optional) | `./supervisor start --headless --no-lightweight` |

Record in [research.md](./research.md) Baseline Record (017).

#### 3. Allocator regression

```bash
go test ./internal/browser/... -run 'Phase4|Lightweight|HeadlessShell' -count=1
```

Expect **013–015** + **017 phase-4** + **016 experimental** (incl. `single-process`, `no-sandbox`, `no-zygote`, `disable-breakpad`); **no** `disable-background-networking=true`. See [contracts/shipped-lightweight-argv-amendment.md](./contracts/shipped-lightweight-argv-amendment.md).

#### 4. Ephemeral profile (SC-006, SC-007)

```bash
go test ./tests/integration/ -count=1 -run 'ProfileEphemeral|ProfileRemoved' -timeout 10m
```

Manual spot-check:

```bash
### After stop, profile path for instance ID must be gone under XDG_DATA_HOME/.../profiles/
```

#### 5. Stand-in reliability (SC-003)

```bash
go test ./tests/integration/ -count=1 -timeout 30m -run 'OneWin|Aviator'
```

#### 6. Default suite

```bash
go test ./... -count=1
```

#### 7. Help text (SC-005)

```bash
./supervisor start --help
```

Expect: headless uses bundled **chrome-headless-shell**; `CHROME_PATH` does not select full Chrome for headless; ephemeral profiles.

#### SC-001 outcome

On the reference host (2026-11-24, chrome-headless-shell 157.0.8103.78), default headless idle MEMORY median was **604.6 MiB** (min 604.3, max 604.7) versus **015** **1126.2 MiB**, about **46% lower**, which meets the 10% bar. Details are in [research.md](./research.md) Baseline Record (017).

#### Contracts

- Phase-4 allocator: [contracts/browser-allocator-phase4.md](./contracts/browser-allocator-phase4.md)  
- Headless shell: [contracts/headless-shell-binary.md](./contracts/headless-shell-binary.md)  
- Ephemeral profile: [contracts/ephemeral-profile.md](./contracts/ephemeral-profile.md)  
- Flag matrix: [contracts/operator-flag-matrix.md](./contracts/operator-flag-matrix.md)
