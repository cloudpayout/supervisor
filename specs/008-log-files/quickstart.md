# Quickstart: Validate 008 Log Files

**Feature**: `008-log-files` | **Contract**: [contracts/cli.md](./contracts/cli.md)

## Prerequisites

- Linux or WSL2
- Go 1.27.1+
- Chrome available for headless `start`

## Build

```bash
go build -o supervisor ./cmd/supervisor
```

## 1. Structured log on start

```bash
export XDG_STATE_HOME="$(mktemp -d)"
./supervisor start --headless
# copy printed instance ID → $ID
./supervisor logs "$ID" | head
```

**Expect**: Lines match `TIMESTAMP ERROR|NOTICE|INFO message`; no usage error.

## 2. Level filter

```bash
./supervisor logs "$ID" --level error
```

**Expect**: Only `ERROR` structured lines; exit `0`.

## 3. Follow

```bash
./supervisor logs "$ID" --follow
# Ctrl+C after a few lines
```

**Expect**: Exit `0`; new worker lines appear within a few seconds.

## 4. Orphaned log after stop

```bash
./supervisor stop "$ID"
./supervisor logs "$ID" | head
```

**Expect**: Exit `0`; stderr mentions instance no longer tracked (if applicable).

```bash
./supervisor logs --recent
```

**Expect**: Row for `$ID` with UTC activity time and error summary or `no error recorded`.

## 5. Automated suite

```bash
go test ./...
```

**Expect**: New `logs_*` integration tests pass; existing start/status/stop tests unchanged.

## 6. Secrets (when using onewin session tests)

Re-run or extend `onewin_secrets_test` pattern: session cookie MUST NOT appear in `logs <id>` output.

## References

- Data layout: [data-model.md](./data-model.md)
- Research decisions: [research.md](./research.md)
- Spec: [spec.md](./spec.md)

## Amendment — formerly `specs/010-logs-clear`

- **Formerly**: `specs/010-logs-clear`
- **Folded**: 2026-12-01

### Quickstart: `logs clear`

Validation for [spec.md](./spec.md). Contract: [contracts/cli.md](./contracts/cli.md). Data: [data-model.md](./data-model.md).

#### Prerequisites

- Linux or WSL2
- Go 1.27.1 from `go.mod`
- Repository root

#### Build

```text
go build -o /tmp/supervisor ./cmd/supervisor
export XDG_STATE_HOME=$(mktemp -d)
export XDG_DATA_HOME=$(mktemp -d)
```

#### Help (User Story 2)

```text
/tmp/supervisor logs --help
```

**Expect**: Subcommand `clear` listed.

```text
/tmp/supervisor logs clear --help
```

**Expect**: Mentions eligible `*.log` deletion, skip for `starting`/`running`/`stopping`, `--yes`, registry unchanged.

```text
/tmp/supervisor help
```

**Expect**: No top-level `clear` command (009 retired).

#### Selective clear (User Story 1)

```text
mkdir -p "$XDG_STATE_HOME/supervisor/logs"
printf 'line\n' > "$XDG_STATE_HOME/supervisor/logs/orphan01.log"
printf 'line\n' > "$XDG_STATE_HOME/supervisor/logs/active01.log"
mkdir -p "$XDG_STATE_HOME/supervisor"
printf '%s\n' '{"schema_version":1,"instances":[{"id":"active01","state":"running","created_at":"2026-01-01T00:00:00Z","profile_dir":"/tmp/p"}]}' \
  > "$XDG_STATE_HOME/supervisor/instances.json"
```

```text
/tmp/supervisor logs clear --yes
ls "$XDG_STATE_HOME/supervisor/logs/"
```

**Expect**:

- Exit `0`
- `orphan01.log` absent
- `active01.log` still present
- `instances.json` still contains `active01`

#### Non-TTY guard (User Story 3)

Re-seed orphan log only, then:

```text
echo yes | /tmp/supervisor logs clear
```

**Expect**: Exit `2`, orphan file still present, stderr mentions `--yes` or non-terminal.

#### Decline (manual TTY)

On an interactive terminal, run `logs clear`, answer `n`.

**Expect**: Exit `0`, all log files unchanged.

#### Automated suite

```text
go test ./... -count=1
go test ./tests/integration/ -run LogsClear -v
```

**Expect**: Pass; no `TestClearYes` for root `clear`.
