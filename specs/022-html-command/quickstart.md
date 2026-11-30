# Quickstart: Validate HTML Page Save CLI (022)

Runnable checks after implementation. See [cli contract](./contracts/cli.md), [capture socket](./contracts/capture-socket.md), and [data model](./data-model.md). Build and isolated `XDG` env match [001 quickstart](../001-supervisor-cli/quickstart.md).

## Prerequisites

- Built binary: `go build -o supervisor ./cmd/supervisor`
- Chrome or Chromium on `PATH`, or `CHROME_PATH`
- Isolated state (recommended): `XDG_STATE_HOME` and `XDG_DATA_HOME` pointing at empty directories
- Instance started by this binary (worker must understand `HTML_SAVE`)

## Scenario 1 — Bundle from a running instance (P1, SC-001, SC-003)

1. `./supervisor start --headless`. Note the ID on stdout.
2. Poll `./supervisor status` until that ID is `running`.
3. `./supervisor html "$id"`.
4. **Expect**: Exit `0` within 15 seconds. Stdout is one directory path.
5. **Expect**: That directory exists and contains `index.html`, `frames/`, `assets/`, and `manifest.json`.
6. **Expect**: `index.html` is non-empty UTF-8 text.
7. `./supervisor status` — same ID still `running` with unchanged processes.

**Spec refs**: FR-001, FR-005, FR-007, FR-012; User Story 1.

## Scenario 2 — Parent directory and disambiguation (P2, SC-005, SC-006)

1. With a running instance: `mkdir -p captures && ./supervisor html "$id" -o captures`.
2. **Expect**: Exit `0`. Bundle only under `captures/`. No extra folder in cwd.
3. Run the same command again immediately.
4. **Expect**: Exit `0`. Second folder with disambiguated name (timestamp suffix). First folder unchanged.

**Spec refs**: FR-003, FR-008; User Story 3.

## Scenario 3 — Refusals (P1, SC-002, SC-004)

1. `./supervisor html` and `./supervisor html id extra` → exit `2`, no bundle.
2. `./supervisor html missing` → `instance not found`, exit `1`.
3. Screenshot an ID while `starting` or after stop → `instance not running` or `not found`, exit `1`.

**Spec refs**: FR-004, FR-010; User Story 2.

## Scenario 4 — Frames and assets (SC-007, SC-008) — integration

Requires a fixture page (navigate instance to a local `file://` or test HTTP page with one same-origin iframe and one loadable asset). Implementation notes belong in `tasks.md`.

1. Navigate the instance to the fixture (via supported automation or test helper).
2. `./supervisor html "$id"`.
3. **Expect**: Exit `0`. At least one file under `frames/` when the iframe is readable.
4. **Expect**: Command still exits `0` if a deliberately broken asset URL is present; `assets/` may omit that file.

**Spec refs**: Clarifications (bundle layout, best-effort assets).

## Scenario 5 — Help

1. `./supervisor html --help`.
2. **Expect**: Documents ID, `-o` / `--output`, bundle layout, disambiguation, best-effort assets.

**Spec refs**: FR-013.

## Automated tests

- `go test ./...` includes unit tests for naming, unpack, and collision without Chrome.
- Integration tests under `tests/integration/html_*_test.go` use `requireChrome` and mirror scenarios 1–3 at minimum.