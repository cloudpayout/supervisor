# Quickstart: Validate Supervisor CLI (001-supervisor-cli)

End-to-end validation scenarios for operators and implementers. See [cli contract](./contracts/cli.md) and [data model](./data-model.md).

## Prerequisites

- Go 1.27.1+
- Chrome or Chromium available on `PATH` (chromedp default discovery)
- Linux or WSL2
- Build: `go build -o supervisor ./cmd/supervisor` (after implementation)

Optional: `export XDG_STATE_HOME=/tmp/supervisor-test-state` and `export XDG_DATA_HOME=/tmp/supervisor-test-data` for isolated runs.

## Scenario A — Start and background ownership (P1, SC-001)

1. Run `./supervisor start` (default headed) or `./supervisor start --headless`.
2. **Expect**: Shell prompt returns quickly; stdout prints a new instance `id`.
3. Run `./supervisor status` in another terminal (briefly).
4. **Expect**: Listed `id`; may show `starting` with CPU/RAM `unavailable`, then `running` with numeric metrics (FR-004b).
5. **Expect**: Chrome window (headed) or headless process with blank page (profile under data dir).
6. Run `./supervisor start --headed --headless`.
7. **Expect**: Usage error, exit `2`, no new registry row (FR-001d).

**Spec refs**: User Story 1; FR-001, FR-001a, FR-001b, FR-001d.

## Scenario B — Concurrent instances (SC-006, SC-007)

1. Run `./supervisor start` three times in one terminal without waiting.
2. **Expect**: Three distinct IDs printed.
3. Run `./supervisor status`.
4. **Expect**: Three rows within ~10s; metrics scoped per row (Story 2 scenario 1).
5. (Optional) Run two `start` commands in parallel from separate shells.
6. **Expect**: Both succeed with different IDs (FR-012).

**Spec refs**: FR-001c, FR-011, FR-012; clarifications session 2026-11-07.

## Scenario B2 — Start failure without phantom ID (FR-011, User Story 1 scenario 3)

1. Run with invalid Chrome: `CHROME_PATH=/nonexistent ./supervisor start --headless`.
2. **Expect**: Non-zero exit; clear error; **no** instance ID on stdout; `instances.json` unchanged (or no new row).
3. Run `./supervisor status`.
4. **Expect**: No new instance from the failed attempt.

**Spec refs**: FR-011; plan “start failure vs starting”.

## Scenario C — Live status refresh (SC-002)

1. With at least one instance running, run `./supervisor status`.
2. **Expect**: Table updates about every 2 seconds until Ctrl+C.
3. With multiple instances, confirm each row updates independently.
4. **(SC-002 load, optional)** Start ten headless instances; run `./supervisor status` for ~10s.
5. **Expect**: All ten IDs listed with CPU/RAM columns; each row refreshes at least once within a 2s window (or run `go test -tags=slow ./tests/integration/... -run TenInstances`).

**Spec refs**: FR-004, FR-004a, FR-005; SC-002.

## Scenario D — Stop by prompt (P3, SC-003)

1. Note an instance `id` from `start`.
2. Run `./supervisor stop`; enter `id` at prompt.
3. **Expect**: Success message; instance absent from `status` within ~5s; Chrome no longer running for that profile.
4. Run `./supervisor stop` with unknown ID.
5. **Expect**: Clear not-found message; exit `0`; other instances unaffected (FR-007b).
6. Stop the same ID again (or after manual kill).
7. **Expect**: Already-stopped message; exit `0`; stale row pruned (FR-007a).
8. Run `./supervisor stop` and submit empty input.
9. **Expect**: No termination; exit `0` (FR-006a).

**Spec refs**: FR-006, FR-006a, FR-007, FR-007a, FR-007b, FR-008.

## Scenario E — Empty status (SC-005)

1. Ensure no instances (`./supervisor stop all` or a fresh state dir).
2. Run `./supervisor status`.
3. **Expect**: Plain-language empty message, not an error exit.

## Scenario G — Failed start timeout (FR-013, SC-008)

1. (Test harness) Register a `starting` instance with an old `created_at` or block worker launch.
2. Run `./supervisor status` once after 60s+.
3. **Expect**: Instance removed from list; not shown as healthy `running`.

## Scenario H — Split-brain cleanup (FR-009a/b)

1. With a running instance, simulate owner crash with Chrome still running (or the reverse).
2. Run `./supervisor status`.
3. **Expect**: Row removed within one refresh; orphan Chrome or owner terminated.

## Scenario F — Registry concurrency (implementation)

1. Run integration test `TestParallelStartRegistry` (or manual parallel starts).
2. **Expect**: `instances.json` valid JSON; unique IDs; no torn writes under parallel `start`.

**Spec refs**: FR-012; [registry-schema.json](./contracts/registry-schema.json).

## Automated tests (constitution)

```bash
go test ./...
```

- Default tests: headless or mocked Chrome; no live casino.
- Tag external game tests with `//go:build external` if added later.

## Troubleshooting

| Symptom | Check |
|---------|--------|
| `start` fails immediately | Chrome installed; disk space; logs under `$XDG_STATE_HOME/supervisor/logs/` |
| Instance stuck `starting` | Worker log; reconcile timeout in worker/registry |
| Metrics `unavailable` | PID dead — status should prune on next cycle |
| Stale instance after kill | Run `status` to reconcile; verify flock not held by crashed process |

## Amendment — formerly `specs/002-status-stop-cli`

- **Formerly**: `specs/002-status-stop-cli`
- **Folded**: 2026-12-01

### Quickstart: Validate Status and Stop CLI Changes (002)

Runnable checks after implementation. See [cli contract](./contracts/cli.md) and [data model](./data-model.md). Base flows (build, XDG env, Chrome) match [001 quickstart](./quickstart.md).

#### Prerequisites

- Built binary: `go build -o supervisor ./cmd/supervisor`
- Isolated state (recommended): `XDG_STATE_HOME` and `XDG_DATA_HOME` as in 001

#### Scenario 1 — One-shot status (P1, SC-001)

1. Start one instance: `./supervisor start --headless`; note `id`.
2. Run `./supervisor status`.
3. **Expect**: Table with `id` printed **once**; shell prompt returns immediately (no Ctrl+C).
4. **Expect**: Terminal screen **not** cleared (scrollback/history still visible on TTY).
5. Stop remaining instances with `./supervisor stop all` (or `./supervisor stop "$id"`), then run `./supervisor status` again; **expect** `No instances are running.` and immediate exit.

**Spec refs**: FR-001, FR-003; User Story 1.

#### Scenario 2 — Follow mode (P2, SC-002)

1. With at least one instance running, run `./supervisor status -f` (or `--follow`).
2. **Expect**: Table updates ~every 2s; on TTY, screen clears between refreshes.
3. Press Ctrl+C.
4. **Expect**: Exit `0`.

**Spec refs**: FR-002; User Story 2.

#### Scenario 3 — Stop with ID (P1, SC-003, SC-004)

1. Start instance; copy `id`.
2. Run `./supervisor stop "$id"`.
3. **Expect**: `stopped instance <id>` on stderr; exit `0`.
4. Run `./supervisor status`.
5. **Expect**: Instance absent.
6. Run `./supervisor stop` (no args).
7. **Expect**: Usage error; exit `2`; registry unchanged.
8. Run `./supervisor stop missing-id`.
9. **Expect**: `instance not found: missing-id`; exit `0`.

**Spec refs**: FR-004–FR-007; User Story 3.

#### Scenario 4 — Help text (SC-005)

1. `./supervisor status --help` — documents default snapshot and `--follow` / `-f`.
2. `./supervisor stop --help` — documents `<instance-id>` argument; **no** stdin prompt.

**Spec refs**: FR-008.

#### Automated regression

```bash
go test ./...
go test -tags=slow ./tests/integration/... -run 'StatusRefresh|StopLifecycle|StartRegisters'
```

**Expect**: Tests use `status -f` where loop behavior is asserted; `stop <id>` everywhere; no test relies on empty stdin stop abort.

**Spec refs**: FR-009.

## Amendment — formerly `specs/005-start-command-syntax`

- **Formerly**: `specs/005-start-command-syntax`
- **Folded**: 2026-12-01

### Quickstart: Start command syntax

Validation for `specs/001-supervisor-cli/spec.md`. Contracts: [cli.md](./contracts/cli.md), [session-file.md](./contracts/session-file.md). Fields: [data-model.md](./data-model.md).

#### Prerequisites

- Linux or WSL2
- Go 1.27.1 from `go.mod`
- Google Chrome on `PATH`
- Feature 004 stand-in tests updated for positional `start`

#### Ordinary confirmation

Run from the repository root:

```text
go test -json ./...
```

The onewin integration suite (from 004, updated for 005):

1. Stand-in on `127.0.0.1` with ephemeral port; marker `balance` when expected cookie present.
2. Temp session file with `"casino": "onewin"` and generated cookie for the stand-in domain.
3. `SUPERVISOR_PAGE_URL=http://127.0.0.1:<port>/`
4. `supervisor start <temp> --headless` → exit `0`, instance id; stand-in shows `balance`.
5. `status` → id running.
6. `screenshot <id>` → PNG within 15s; pixel matches shown color; id still running.
7. `stop <id>` → profile removed.
8. Repeat with file missing cookie → withheld color.
9. Secrets absent from worker log, registry, screenshot name; path may appear on `start` argv.
10. No request to `1win.com` in default run.

#### Usage failures (no Chrome)

| Command | Result |
|---------|--------|
| `start --session-file <file>` | Exit `2`, no id |
| `start --session-file=<file>` | Exit `2`, no id |
| `start --casino onewin <file>` | Exit `2`, no id |
| `start --headed <file>` | Exit `2`, no id |
| `start -h` | Exit `2`, no id, no page |
| `start <file> extra` | Exit `2`, no id |
| `start /no/such/file.json` | Non-zero, no id, no profile |
| `start <file with no casino or bad casino>` | Non-zero, no id, no profile |

#### Blank start

| Command | Result |
|---------|--------|
| `start` | Exit `0`, id, blank page headed |
| `start --headless` | Exit `0`, id, blank page headless |

#### Help

| Command | Result |
|---------|--------|
| `start --help` | Exit `0`, help text, no instance |
| `start <path> --help` | Exit `0`, help text, no instance |

Help text lists positional path, omit-path blank behavior, and `--headless`. It does not list `--session-file`, `--headed`, or `--casino`.

#### Headed default (manual, not in default `go test`)

Automated tests assert headed vs headless through the registry `headless` field on the instance row. This section is the check for a **visible window** (FR-006, SC-003).

1. Build or use a small valid session file with `"casino": "onewin"` and at least one cookie (or point `SUPERVISOR_PAGE_URL` at a local stand-in as in the ordinary confirmation).
2. Run `supervisor start <file>` with **no** `--headless`. Expect exit `0`, an instance id, and a **visible** Chrome window.
3. Run `supervisor stop <id>`.
4. Run `supervisor start <file> --headless`. Expect exit `0` and **no** visible window (or a window that does not appear for operator use—headless Chrome).

Do not add this to `go test ./...`.

#### Live page (manual, not in default `go test`)

```text
supervisor start <operator-file>
```

Visible window; page `https://1win.com/` when `SUPERVISOR_PAGE_URL` unset. Operator judgment only; not gated on CI.

## Amendment — formerly `specs/011-stop-all-command`

- **Formerly**: `specs/011-stop-all-command`
- **Folded**: 2026-12-01

### Quickstart: Validate Stop All (011)

Runnable checks after implementation. See [cli contract](./contracts/cli.md) and [data model](./data-model.md). Build and `XDG_*` setup match [001 quickstart](./quickstart.md).

#### Prerequisites

- Built binary: `go build -o supervisor ./cmd/supervisor`
- Isolated state: set `XDG_STATE_HOME` and `XDG_DATA_HOME` per 001

#### Scenario 1 — Bulk stop two instances (P1, SC-001)

1. `./supervisor start --headless` → note `id1`.
2. `./supervisor start --headless` → note `id2`.
3. `./supervisor status` → both IDs listed.
4. Run `./supervisor stop all`.
5. **Expect**: stderr contains `stopped instance <id1>` and `stopped instance <id2>` (order may match snapshot).
6. **Expect**: summary line `stop all: stopped 2, skipped 0 (already stopped or not found)`.
7. **Expect**: exit `0`.
8. `./supervisor status` → `No instances are running.` exit `0`.

**Spec refs**: FR-001, FR-004, FR-007; User Story 1.

#### Scenario 2 — Empty registry (P2, SC-002, SC-003)

1. Ensure no instances (`./supervisor stop all` or a fresh state dir).
2. Run `./supervisor stop all`.
3. **Expect**: stderr `No instances are running.`; exit `0`; completes within a few seconds.

**Spec refs**: FR-003; User Story 2.

#### Scenario 3 — Single-ID stop unchanged (P2, SC-005)

1. Start one instance; copy `id`.
2. `./supervisor stop "$id"` → same messages and exit as 002 quickstart Scenario 3.
3. `./supervisor stop --help` → documents `all` and `<instance-id>`; no stdin prompt.

**Spec refs**: FR-008, FR-010; User Story 3.

#### Scenario 4 — Usage errors

1. `./supervisor stop` (no args) → usage exit `2`.
2. `./supervisor stop id1 id2` (if shell allows) → usage exit `2`.

**Spec refs**: Edge cases.

#### Scenario 5 — Five instances (SC-001, manual or slow test)

1. Start five `--headless` instances.
2. Run `./supervisor stop all` once (no stdin).
3. **Expect**: All five absent from one-shot `status` within 60s; exit `0`.

Or: `go test ./tests/integration/... -tags=slow -run TestStopAllFiveInstances -v`.

#### Scenario 6 — Interrupt (supplements TestStopAllSIGINT)

1. Start two instances; run `./supervisor status -f` in another terminal optional.
2. Run `./supervisor stop all`; send Ctrl+C mid-run.
3. **Expect**: Non-zero exit; interrupted summary on stderr; registry matches fully stopped IDs only.

#### Automated regression

```bash
go test ./...
go test ./tests/integration/... -run 'StopAll'
```

**Expect**: New `stop_all` integration cases pass (including empty 10× loop and SIGINT); existing `StopLifecycle` unchanged.

#### Teardown note (replaces informal “stop all”)

Use **`./supervisor stop all`** instead of stopping each ID manually after multi-instance tests or quickstart flows (FR-011). See updated [001](./quickstart.md) and [002](./quickstart.md) quickstarts.
