# Research: HTML Page Save CLI (022)

**Date**: 2026-11-29

## R1 — Collect HTML on the worker tab (same as screenshot)

**Decision**: The detached worker runs bundle collection on its existing `taskCtx` tab. The `html` CLI does not allocate a second chromedp context or browser.

**Rationale**: chromedp v0.23 gives each context its own tab (`action.go`). A CLI-side context would violate FR-007. The worker already owns navigation and cookies for casino pages, so frames and assets visible to the operator session are readable from the worker.

**Alternatives considered**:

- CLI attaches over DevTools — rejected (003 R1): default pipe allocator, credential exposure.
- New tab for dump only — rejected: violates FR-007 and multi-tab scope.

## R2 — Extend the capture Unix socket with `HTML_SAVE`

**Decision**: Reuse `{XDG state}/supervisor/sockets/<id>.sock` (003, 018, 021). Add one request line `HTML_SAVE\n`. Success responds `OK <nbytes>\n` followed by exactly `<nbytes>` of **tar** archive bytes. Failure responds `ERR <reason>\n`. Same socket permissions, lifetime, and per-connection one-shot handling as `CAPTURE`.

**Rationale**: No registry schema change (constitution, 003 R2). Tar carries `index.html`, `frames/`, `assets/`, and `manifest.json` in one round trip. The CLI unpacks into a host-named directory under the parent output path.

**Alternatives considered**:

- New socket file — rejected: duplicates listener wiring and ID-derived paths.
- Multiple HTTP downloads from CLI — rejected: cookies and frame tree stay in the worker.
- JSON + base64 files inline — rejected: inflates size and complicates size caps.

**Payload cap**: 64 MiB total tar (above 003’s 32 MiB PNG cap; still bounded for operator disk and 15 s budget). Worker rejects larger bundles with `ERR bundle too large`.

## R3 — Worker collection algorithm (chromedp / cdproto)

**Decision**:

1. Read `page_url` from `runtime.Evaluate` (`location.href`) on the main target for folder naming (FR-006).
2. Main document: `dom.GetDocument` + `dom.GetOuterHTML` on the root node (same tab).
3. Frames: `page.GetFrameTree`; for each child frame (depth-first, stable order), switch target with `chromedp.Run` on a frame-scoped context when the content document is accessible; write `frames/NNN.html` (`NNN` zero-padded decimal in traversal order). Cross-origin frames that cannot expose a document are skipped without error (spec edge case).
4. Assets: From main and saved frame HTML, collect absolute URLs for `link[href]`, `script[src]`, `img[src]`, and `source[src]` (best-effort parse). For each URL, attempt retrieval with `network.LoadNetworkResource` or `fetch` in the page context within the worker budget. On success, store under `assets/` with a stable hashed file name derived from URL; on failure, omit silently (FR-005a). Rewrite references in saved HTML to relative `assets/<hash>.<ext>` only for files that landed in the bundle (FR-005).
5. Write `manifest.json` with `page_url`, `saved_at` (RFC3339 local), and `frame_files` list for tests.

**Rationale**: Matches clarified bundle layout (spec Clarifications 2026-11-29). Best-effort assets align with option C. Frame order is testable via stable `NNN` names.

**Alternatives considered**:

- Rewrite all URLs including failures — rejected: broken relative links are worse than leaving original URLs.
- Single combined HTML with iframes inlined — rejected: spec requires `frames/` directory.
- Full site crawl — rejected: scope explosion vs 15 s budget; only tags present in saved HTML.

## R4 — Deadlines and serialization

**Decision**: CLI command context: **15 s** (FR-012). Worker `HTML_SAVE` handler uses `context.WithTimeout(taskCtx, 12*time.Second)` for the full collect+tar step. Same mutex as `CAPTURE` on the socket handler so screenshot, watch, and html save do not interleave on one tab.

**Rationale**: 003 R4 pattern: child timeout must not cancel `taskCtx`. Twelve seconds leaves the CLI time to unpack and rename the directory within fifteen. Serialized access avoids concurrent `GetOuterHTML` vs screencast races.

**Alternatives considered**:

- Parallel socket ops — rejected: chromedp tab is single-threaded for these reads.
- No worker timeout — rejected: would pin the accept loop past operator deadline.

## R5 — Publish bundle directory without overwrite

**Decision**: CLI flow after receiving tar:

1. Resolve parent directory (`-o` or cwd). Fail if parent missing, not a directory, or not writable (FR-009).
2. Compute host-based directory name from `manifest.page_url` (FR-006). If `example.com` exists, try `example.com-YYYYMMDD-HHMMSS`, then `-2` suffix on timestamp collisions (FR-008).
3. Create bundle with `os.MkdirTemp(parent, ".html-save-*")`, unpack tar into it, verify required entries (`index.html`, directories `frames/`, `assets/`).
4. `os.Rename` temp dir to final host name. On any failure, `RemoveAll` temp dir (FR-011). Never rename onto an existing directory.

**Rationale**: Satisfies disambiguation and “no partial bundle presented as success.” Temp-then-rename mirrors 003 temp-then-link for atomic operator view.

**Alternatives considered**:

- Unpack directly into final name — rejected: crash mid-unpack leaves FR-011 violation.
- `os.Link` on directories — rejected: not portable; rename of completed temp dir is sufficient.

## R6 — Registry lookup (unchanged from screenshot)

**Decision**: `html` uses `store.View` only. Same messages and exit codes as `screenshot` for usage (2), not found / not running / operational failure (1). Prefix operational errors with `html failed: <id>:`.

**Rationale**: 003 R3; FR-010; scripts already distinguish exit 2 vs 1.

## R7 — Tests without live casinos

**Decision**:

- **Unit**: tar unpack, host/dir disambiguation, parent path validation, manifest URL → folder name, collision suffixes (mirror `screenshot_publish_test.go`).
- **Integration** (`requireChrome`): headless instance navigated via existing automation hook or `chromedp` evaluate to a `data:` or local fixture page with one iframe and one `img`/`link` the browser can load; assert bundle layout, exit 0, instance still running. No live casino site in default `go test ./...`.

**Rationale**: Constitution delivery workflow: default tests must not gate on external casino.

**Alternatives considered**:

- External tagged test only — rejected as sole coverage; need default integration for bundle command class.