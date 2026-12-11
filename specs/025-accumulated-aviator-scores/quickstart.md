# Quickstart: Accumulated Aviator Scores (025)

Validates **025** on the loopback Aviator stand-in after implementation. Live onewin is optional manual smoke (same as **023**).

## Prerequisites

- Built `./supervisor` from this branch
- `bin/chrome-headless-shell` for headless integration tests (see `specs/013-optimizing-browsers/quickstart.md`)
- Familiarity with **023** [quickstart](../023-historical-scores-for-aviator/quickstart.md)

## Automated (target)

```bash
go test ./internal/worker/ -run 'Merge|Session|Scores' -count=1
go test ./tests/integration/ -run 'TestGameScoresAccumulated|TestGameScores' -count=1
```

**Expect**: Unit merge tests pass (rolling strip, full-strip republish dedup, insert-before-suffix, `pickScoreWindow`); `TestGameScoresAccumulatedRollingStrip` stdout has more lines than visible pills; existing `TestGameScores*` still pass.

Live smoke (optional): after rebuild + worker restart, `game scores` grows monotonically without repeating the same visible window block; new rounds appear as inserts before a stable tail in DOM.

## Manual: rolling visible strip (post-implement)

1. Start headless Aviator stand-in with rolling history enabled (per tasks / `onewin_helpers` query for visible cap):

   ```bash
   ./supervisor start <casino> --headless   # use test session; note <id>
   ```

2. Wait until `status` shows `running` and `entry=ready`.

3. Allow several stand-in rounds to complete (or drive `/supervisor-history` if exposed).

4. Run:

   ```bash
   ./supervisor game scores <id>
   ```

5. **Expect**: Line count equals rounds since ready; includes multipliers no longer in the DOM strip if the stand-in caps visible pills.

6. `status` still `running` with same `<id>`.

## Manual: regression

```bash
./supervisor game scores --help
```

**Expect**: Help mentions cumulative session history since Aviator ready.

Repeat one **023** refusal case (e.g. `entering`) — no stdout lines, exit 1.

## Contracts

- [scores-socket.md](./contracts/scores-socket.md) — `scores` = session log
- [aviator-scores-session.md](./contracts/aviator-scores-session.md) — merge rules
- [cli.md](./contracts/cli.md) — help and stdout semantics