# Quickstart: Watch List and Stop (021)

Validates [spec.md](./spec.md) user stories using [contracts/cli.md](./contracts/cli.md). Requires built `./supervisor`, headless Chrome, and isolated `XDG` env (same as 018 quickstart).

## Prerequisites

1. Build: `go build -o supervisor ./cmd/supervisor`
2. Export test env (pattern from `tests/integration` helpers).
3. Start a stand-in instance: capture `INSTANCE_ID`.

## Scenario 1 — List while watching (US1)

1. Terminal A: `./supervisor watch "$INSTANCE_ID"` → note printed URL `WATCH_URL`.
2. Terminal B: `./supervisor watch ls`
3. **Expect**: stdout one line `INSTANCE_ID<TAB>WATCH_URL`; exit `0`.
4. Interrupt Terminal A; run `watch ls` again.
5. **Expect**: stderr contains `No active watch streams.`; stdout empty; exit `0`.

## Scenario 2 — Remote stop one (US2)

1. Terminal A: start `watch "$INSTANCE_ID"`; leave running.
2. Terminal B: `./supervisor watch stop "$INSTANCE_ID"`
3. **Expect**: stderr `stopped watch: …`; exit `0` within **5** s.
4. Terminal A watch process exits **0** within **5** s.
5. `curl -s -o /dev/null -w "%{http_code}" "$WATCH_URL"` → fails or non-streaming (connection refused).
6. `./supervisor status` → instance still **running**.

## Scenario 3 — Stop when not watching (US2 edge)

1. Ensure no watch on `INSTANCE_ID`.
2. `./supervisor watch stop "$INSTANCE_ID"`
3. **Expect**: stderr `watch not active: …`; exit `0`.

## Scenario 4 — Stop all (US3)

1. Start two instances `ID1`, `ID2`.
2. Terminal A: `watch "$ID1"`; Terminal B: `watch "$ID2"`.
3. `./supervisor watch stop all`
4. **Expect**: stderr summary `watch stop all: stopped 2, skipped 0 …`; exit `0`.
5. Both watch terminals exit **0**; `watch ls` shows empty inventory.
6. `status` still lists both instances running (until explicit `stop`).

## Scenario 5 — Stop all with no watches (US3)

1. Two running instances, no watch sessions.
2. `./supervisor watch stop all`
3. **Expect**: summary `stopped 0, skipped 2 …`; exit `0`; instances still running.

## Scenario 6 — Unknown ID (US2)

1. `./supervisor watch stop missing-id`
2. **Expect**: stderr `instance not found: missing-id`; stdout empty; exit `1`.

## Scenario 7 — Help (US4)

1. `./supervisor watch --help` → documents `ls`, `stop`, live view, `stop all`.
2. `./supervisor help` → `watch` short text mentions list/stop.

## Automated check

```text
go test ./tests/integration/ -run 'WatchLs|WatchStop|WatchHelp' -v
```

Chrome-less environments skip watch-dependent cases via `requireChrome`.