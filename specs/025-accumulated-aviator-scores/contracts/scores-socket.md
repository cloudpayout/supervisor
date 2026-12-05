# Internal Contract: Scores on the Capture Socket (025 amendment)

Amends [023 scores-socket](../../023-historical-scores-for-aviator/contracts/scores-socket.md). Transport, request line, mutex, and budgets are **unchanged**.

## Semantic change (025)

| Topic | **023** | **025** |
|-------|---------|---------|
| Meaning of `scores` array | Multipliers currently visible in `.payouts-block` | **Session log**: every multiplier recorded for this instance since Aviator ready on this worker run, oldest → newest |
| UI strip shorter than `scores` | Not possible | Allowed: dropped pills remain in `scores` |

Wire format unchanged:

```json
{"scores":["1.63x","1.37x","2.10x"]}
```

- Empty session after ready: `{"scores":[]}`.
- **No maximum JSON size** for session responses (**025**). `ERR payload too large` MUST NOT be used to reject a valid session log because of length. (Per-binding event validation from **023** may still ignore malformed giant page payloads; that MUST NOT cap the returned session snapshot.)

## Worker rules (additions)

- Build `scores` from in-memory **session log** (see [aviator-scores-session.md](./aviator-scores-session.md)), not from a single DOM read alone.
- `RequestSnapshot` / `Refresh` still runs before respond. `Refresh` reads the aviator-next game document (same contexts as auto-cashout), picks the strip that adds pills over the previous one, merges once, then marshal returns the session.
- On worker start, session log is empty until merges occur after Aviator ready.

## Client rules

Unchanged: CLI prints each `scores[i]` as one line. Scripts that assumed line count equals visible pill count must be updated to expect **cumulative** lines (**025** help documents this).