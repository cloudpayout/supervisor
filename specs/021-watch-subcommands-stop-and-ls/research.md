# Research: Watch List and Stop Subcommands (021)

## R1 — Operator surface (subcommands vs keywords)

**Decision**: Register Cobra subcommands `ls` and `stop` on the existing `watch` parent. Keep `supervisor watch <instance-id>` as the parent `RunE` with `--fps`, following the `logs` + `logs clear` pattern (parent default action, children for management).

**Rationale**: Spec FR-008 requires coexistence with the blocking live view. Cobra dispatches subcommand names before the parent `RunE`, so `watch ls` and `watch stop` do not collide with instance IDs named `ls` or `stop` (instance IDs are opaque path segments; reserved words are documented in help).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Top-level `watch-ls` commands | Breaks command grouping; not in spec |
| `watch list` spelling | User/spec say `ls` |
| Keyword `watch stop` on parent like `stop all` on `stop` | `watch` already needs a positional ID on the parent; nesting `stop` under `watch` matches FR-006 wording |

## R2 — Source of truth for inventory and remote stop

**Decision**: Extend the per-instance capture Unix socket with two short-lived request lines: `WATCH_STATUS\n` and `WATCH_STOP\n`. The worker answers from in-memory session state for the active `RunWatchSession` (URL + holder connection). No registry fields, no state files.

**Rationale**: Spec assumption: list/stop use the worker’s truth. Only the worker knows the bound loopback URL and which Unix client holds the session open. Remote stop is implemented by closing that holder connection, which reuses the existing 018 teardown path (HTTP + screencast stop, `WatchGate.End`, blocking CLI exits 0).

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Scan loopback ports 8080–8143 from CLI | Racey, misses URL, cross-instance ambiguity |
| Persist watch URL in registry | Schema change; stale rows on crash |
| Signal the blocking `watch` PID from CLI | No PID tracking; not cross-terminal reliable |

## R3 — `WATCH_STATUS` and `WATCH_STOP` responses

**Decision**:

| Request | Active watch | Response | Connection |
|---------|----------------|----------|------------|
| `WATCH_STATUS` | yes | `OK <url>\n` | close after line |
| `WATCH_STATUS` | no | `OK none\n` | close after line |
| `WATCH_STOP` | yes | `OK stopped\n` | close after line (holder closed first) |
| `WATCH_STOP` | no | `OK none\n` | close after line |
| either | bad worker / parse | `ERR <reason>\n` | close |

URLs match the 018 `OK` line format (`http://127.0.0.1:<port>/`). `none` is a literal token, not a URL.

**Rationale**: Mirrors `OK`/`ERR` grammar from 018 and 003. Scripts can grep `OK http` vs `OK none`. Stop-without-watch is success at CLI layer (FR-004), not an `ERR`.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| `ERR not watching` on status | Forces exit 1 in scripts for empty inventory per instance |
| Reuse `CAPTURE` with side channel | Overloads screenshot path |

## R4 — `watch ls` scan scope

**Decision**: `store.View` (no reconcile) collect instance IDs where `State == running`, sorted lexicographically. For each ID, dial capture socket with a **3-second** budget (class of screenshot dial). Emit stdout lines only when status returns `OK <url>`. Skip instances whose socket is missing or returns `ERR` (treat as no watch; do not fail the whole command).

**Rationale**: Only running workers serve watches today (018 refuses non-running). Skipping unreachable sockets keeps list useful during partial fleet state. No reconcile avoids lifecycle side effects on a read-only command.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Reconcile then all lifecycle states | Stopped rows never host workers |
| Fail ls if any dial fails | One stale row blocks entire inventory |

## R5 — List line format and empty output

**Decision**: One stdout line per active watch: `<instance-id>\t<url>` (single tab). Empty inventory: stderr `No active watch streams.` exit `0`. Success stdout empty.

**Rationale**: Tab-separated fields satisfy SC-004 parseability. Empty wording parallels `stop all` empty messaging style but watch-specific (FR-002).

## R6 — `watch stop` registry lookup

**Decision**: `watch stop <id>`: `View` registry row. Missing row → stderr `instance not found: <id>`, exit `1`, empty stdout (FR-005, screenshot class). Present row → dial socket, send `WATCH_STOP`. `OK stopped` → stderr `stopped watch: <id>` exit `0`. `OK none` → stderr `watch not active: <id>` exit `0`. Dial/`ERR` after row exists → stderr `watch stop failed: <id>: <reason>` exit `1`.

**Rationale**: Unknown ID is operator error before worker contact. Not-running rows may still dial if socket exists transiently; worker `none` is still success.

## R7 — `watch stop all` bulk loop

**Decision**: Same keyword token as `stop all`: literal `all` on the `watch stop` subcommand (`Args: ExactArgs(1)`). Snapshot running instance IDs from one `View` (sorted). If snapshot length **0**, stderr `No instances are running.` exit `0` (reuse 011 empty-registry wording for consistency when nothing is running). Otherwise loop IDs: registry row must exist (running snapshot guarantees); call per-ID stop logic; count `stopped` vs `skipped` (`OK none` or dial failure counted per data-model). Summary stderr: `watch stop all: stopped N, skipped M (no active watch or unreachable)`. If every instance had no watch (`stopped==0`), still exit `0`. Exit `1` only if any attempted stop returned operational error (`watch stop failed` class).

**Rationale**: Aligns with 011 counter pattern while watch-specific summary text (FR-006). Instances keep running.

**Alternatives considered**:

| Alternative | Rejected because |
|-------------|------------------|
| Only visit instances with active watches (pre-scan ls) | Extra round trip; loop all running is simpler and cheap |
| `No active watch streams.` when snapshot non-empty but none watching | Summary already reports skipped count |

## R8 — Worker session registry for holder close

**Decision**: Replace bare `WatchGate.active bool` with a struct holding `active`, `url string`, and `cancelHolder func()` (closes the Unix conn blocked in `holdConnUntilDone`). `TryBegin` unchanged semantics. `RunWatchSession` registers cancel on success after `OK` is sent. `WATCH_STOP` and normal holder disconnect both call the same teardown path (idempotent).

**Rationale**: Thread-safe remote stop without cancelling browser context. CAPTURE and new verbs run on separate socket connections; stop/status do not take `captureMu`.

## R9 — Compatibility with pre-021 workers

**Decision**: CLI treats missing handlers like 018: `ERR bad request` or `ERR watch unavailable` → `watch stop failed` / skip in ls. Operators restart instances after upgrade (same class as missing `WATCH` in 018 contract).

**Rationale**: No version negotiation on socket.

## R10 — Testing layout

**Decision**: Unit tests for response parsing (`ReadWatchStatus`, `ParseWatchAdminLine`) and admin-line dispatch in `capture.go`. Integration tests: `watch_ls_test.go`, `watch_stop_test.go`, extend `watch_help_test.go`; reuse `requireChrome` and existing watch harness.

**Rationale**: Constitution requires CLI test coverage; socket behavior is unit-testable without Chrome for parser/dispatch.