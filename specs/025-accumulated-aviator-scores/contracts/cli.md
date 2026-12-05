# Operator Contract: game scores (025 amendment)

Amends [023 cli](../../023-historical-scores-for-aviator/contracts/cli.md). Command name, args, eligibility, exit codes, and stderr patterns are **unchanged**.

## Output semantics (025)

| Topic | Rule |
|-------|------|
| Lines printed | One per entry in session score log at invocation time |
| Order | Oldest → newest |
| vs UI | May be **more** lines than visible `.payout` pills |
| Empty | No rounds recorded since Aviator ready → success, empty stdout |

## Help text (required)

`supervisor game scores --help` MUST state that output is **cumulative for the current instance run since Aviator ready**, including multipliers no longer shown in the on-screen history strip.

`supervisor game --help` MAY mention scores subcommand cumulative behavior in one line.

## Success stdout example

After three rounds where the UI shows only the last two multipliers:

```text
1.10x
2.50x
4.00x
```

(stderr empty on success.)

## Non-goals

- No new flags (`--visible-only`, `--since`, etc.) in v1.
- No change to refusal messages documented in **023**.