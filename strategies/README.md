# Bundled Aviator strategies

Maintainer-shipped rule sets for supervised onewin Aviator runs (`specs/025-strategies-for-aviator`).

Session files set `data.strategy` to a lowercase name. The matching file is `strategies/<name>.strategy` and is embedded in the supervisor binary.

Operators are responsible for complying with the casino’s terms when automated bet placement is enabled. Supervisor does not add an extra legal consent gate.

See `specs/025-strategies-for-aviator/contracts/strategy-dsl.md` for the v1 grammar.
