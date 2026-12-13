# Bug Assessment: Auto-cashout times out in demo mode (`aviator-demo.spribegaming.com` not matched)

- **Slug**: autocashout-form-error-is-not-working-in-demo-mode
- **Created**: 2026-12-12T21:44:18-06:00
- **Status**: open
- **Source**: pasted text
- **Verdict**: valid
- **Severity**: high

## Report (verbatim or summarized)

> when demo mode is activated, the instance crashes with the error: `autocashout_timeout`. It seems the JS scripts are executing on the wrong context, because the demo mode places the iframe in the following context: `aviator-demo.spribegaming.com`

## Symptom

When a `onewin` Aviator session is started with demo mode enabled (`"demo": true`), the worker exits during startup with `autocashout_timeout` instead of configuring auto-cashout and transitioning the instance to `entry=ready`. In live demo mode, Spribe mounts the game iframe on `aviator-demo.spribegaming.com`, which Supervisor's Spribe game-host matcher rejects, causing auto-cashout (and downstream shared-probe scripts) never to execute in the demo game context.

## Reproduction

1. Prepare a valid `onewin` session file with `"demo": true` and a valid `data.auto_cashout` value (and `data.strategy`).
2. Start a supervised instance against live 1win (`supervisor start ...`), optionally with `SUPERVISOR_AUTOCASHOUT_DEBUG=1`.
3. Wait for `EnterAviator` to click demo play and complete `waitReady`, followed by `InstallDemoModeDismiss` and `SetAutoCashout`.
4. Observe that 1win/Spribe loads the game iframe at `https://aviator-demo.spribegaming.com/...` rather than `aviator-next.spribegaming...`.
5. After the 90-second `autocashoutBudget` expires without matching a game target or frame, the worker logs `autocashout_timeout` and terminates the instance.

**Stand-in note**: Existing demo integration tests (`tests/integration/onewin_aviator_prefs_test.go`, `tests/integration/strategy_threelow_test.go`, `tests/integration/game_scores_test.go`) serve the iframe from loopback with `frame=1` / `frame=live`, which bypasses `aviatorNextCDPTargetURL` in `autocashoutGameFrameURL` and therefore did not catch this defect.

**Operator confirmations**:
- `aviator-demo.spribegaming.com` appears in live demo runs.
- Only `aviator-demo.spribegaming.com` has been observed for demo mode (keeping `(?:\d+\.click|\.com)` in the regex remains harmlessly defensive).
- The DOM inside `aviator-demo.spribegaming.com` uses the same selectors as `aviator-next` (`.controls app-bet-control`, `.navigation-switcher button:nth-child(2)`, `.cashout-block`, `.cashout-spinner`, `.payouts-block`).

## Suspected Code Paths

- `internal/worker/spribe_probe.go:19-36` — `aviatorNextCDPTargetRE` (`(?i)^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)`), `aviatorNextCDPTargetURL`, and `pickFirstAviatorNextCDPTarget` only match `aviator-next.*` hosts. `https://aviator-demo.spribegaming.com/...` returns `false`, so the CDP target pass finds nothing.
- `internal/worker/spribe_probe.go:103-128` — `pickPreferredGameFrame` checks `strings.Contains(strings.ToLower(fr.URL), "aviator-next")` (line 110) to set `hasNext` and skip `aviaport.` loader frames (line 122). It does not recognize `aviator-demo`.
- `internal/worker/autocashout.go:50-86` — `SetAutoCashout` initializes `last = "no_pane"`, polls `evalAutoCashout` for up to 90s (`autocashoutBudget`), and returns `fmt.Errorf("autocashout_timeout")` (lines 59, 80) when every poll returns `step == ""`.
- `internal/worker/autocashout.go:185-203`, `227-259`, `272-278` — `evalAutoCashout` probes `pickFirstAviatorNextCDPTarget(infos)` and `evalAutoCashoutFrameTree` → `pickPreferredGameFrame(frames, autocashoutGameFrameURL)`. For live URLs, `autocashoutGameFrameURL` delegates directly to `aviatorNextCDPTargetURL`, so `setting-autocashout.js` is never evaluated on `aviator-demo.spribegaming.com`.
- `internal/worker/aviator.go:579-591` — `aviatorTargetPriority` gives priority `0` only to `aviator-next`. `aviator-demo.spribegaming.com` falls through to the `spribegaming` case (priority `1`), tying with `aviaport.spribegaming.com` (which also matches `spribegaming` before `aviaport.`).
- `internal/worker/aviator.go:422-443`, `593-620` — `aviatorGameConfigFailedInTargets` (line 427) and `gameReadyInAviatorTargets` (line 598) also rely on `pickFirstAviatorNextCDPTarget`, so CDP target ready/config-error checks also ignore `aviator-demo.spribegaming.com`.
- `internal/worker/scores.go:517-527`, `726-773`, `890-910` — `noteTarget` (line 518), `pullPreferredVisible` (lines 734, 748), and `installScoresInTargets` (line 895) reuse `aviatorNextCDPTargetURL`, `pickFirstAviatorNextCDPTarget`, and `autocashoutGameFrameURL`. Fixing only `autocashout.go` would leave demo-mode scores broken immediately after `entry=ready`.
- `internal/worker/placebet.go:16-43` & `internal/worker/strategy.go:114-140` — `PlaceBet` (line 24) and `VerifyAutoCashout` (line 130) run through `evalAutoCashout` and share the same host-matching dependency.
- `internal/worker/run.go:203-207` — `Run` treats any `SetAutoCashout` error as fatal, logging `autocashout_timeout`, closing the capture socket, and tearing down the instance.

## Root Cause Hypothesis

Supervisor intentionally narrowed Spribe CDP targeting in `internal/worker/spribe_probe.go` to match only the real-money game host pattern `^https?://aviator-next\.spribegaming(?:\d+\.click|\.com)` so that the `aviaport.` loader iframe and 1win shell document are skipped. In demo mode, however, Spribe serves the live game document on `aviator-demo.spribegaming.com`. Because `aviatorNextCDPTargetRE`, `pickPreferredGameFrame`, and `aviatorTargetPriority` hardcode `aviator-next` only, both the CDP target pass and the `Page.getFrameTree` pass in `evalAutoCashout` return `nil` on every poll, `setting-autocashout.js` never executes in the demo iframe, and `SetAutoCashout` exhausts its 90s budget and fails with `autocashout_timeout`. The exact same shared matcher also gates `scores.go` (`Refresh` / observer), `aviator.go` (target ready / config error), `placebet.go`, and `strategy.go` (`VerifyAutoCashout`). Confidence: **high**.

## Proposed Remediation

**Preferred**: Extend the shared Spribe game-host matching in `internal/worker/spribe_probe.go` and priority ranking in `internal/worker/aviator.go` so `aviator-demo` is treated as a first-class Spribe game host alongside `aviator-next`:

1. Update `aviatorNextCDPTargetRE` in `internal/worker/spribe_probe.go` to match both `aviator-next` and `aviator-demo` on `.spribegaming.com` and rotating `.spribegamingNNN.click` hosts (with a host delimiter guard so lookalike suffixes cannot match):
   `(?i)^https?://aviator-(?:next|demo)\.spribegaming(?:\d+\.click|\.com)(?:[:/?#]|$)`
   (Consider renaming the internal helper or keeping `aviatorNextCDPTargetURL` / `pickFirstAviatorNextCDPTarget` comments clear that they match both real `aviator-next` and demo `aviator-demo` game hosts.)
2. Update `pickPreferredGameFrame` in `internal/worker/spribe_probe.go` so either `aviator-next` or `aviator-demo` marks a primary game frame present and causes `aviaport.` loader frames to be skipped.
3. Update `aviatorTargetPriority` in `internal/worker/aviator.go` so `aviator-demo` ranks at priority `0` alongside `aviator-next`, strictly ahead of `aviaport.` and other `spribegaming` URLs.
4. Keep `autocashoutGameFrameURL`, `scores.go`, `aviator.go`, `placebet.go`, and `strategy.go` sharing the same probe helper so entry checks, auto-cashout, scores, drift verification, and bet placement all work consistently in demo mode.
5. Update contract/skill docs (`specs/024-cashout-for-aviator/contracts/aviator-autocashout.md`, `.agents/skills/aviator-oopif/SKILL.md`) to reflect `aviator-next` and `aviator-demo` hosts.

**Alternatives**:
- Pass `prefs.Demo` down into `SetAutoCashout`, `ScoresBinding`, `EnterAviator`, `PlaceBet`, and `VerifyAutoCashout` to match `aviator-demo` only when `demo: true` and `aviator-next` only when `demo: false`. Trade-off: tighter separation if both frames could ever coexist in one tab, but adds threading of a boolean across 5+ call sites and fails if 1win ever serves demo on `aviator-next` or vice versa. Only worth doing if live runs show a stale `aviator-next` and `aviator-demo` target coexisting simultaneously.
- Relax the matcher to any `*.spribegaming.*` host except `aviaport.`. Trade-off: broader future-proofing against new Spribe subdomains, but risks accidentally evaluating on auxiliary Spribe iframes (lobby/bridge/analytics) with frozen or missing bet panes.

**Files likely to change**:
- `internal/worker/spribe_probe.go`
- `internal/worker/aviator.go`
- `internal/worker/spribe_probe_test.go`
- `internal/worker/autocashout_test.go`
- `internal/worker/aviator_target_test.go`
- `specs/024-cashout-for-aviator/contracts/aviator-autocashout.md` (doc alignment)
- `.agents/skills/aviator-oopif/SKILL.md` (skill doc alignment)

**Tests to add or update**:
- `internal/worker/spribe_probe_test.go`: add `https://aviator-demo.spribegaming.com/` and `https://aviator-demo.spribegaming114.click/?currency=MXN` (plus negative cases like `https://aviator-demo.example/` and `https://aviator-demo.spribegaming.com.evil/`) to `TestAviatorNextCDPTargetURL`, `TestPickFirstAviatorNextCDPTarget`, `TestPickPreferredGameFrameSkipsAviaportWhenNextPresent` (demo variant skipping `aviaport.`), and `TestSortTargetsByAviatorPriority`.
- `internal/worker/autocashout_test.go`: add `https://aviator-demo.spribegaming.com/` and rotating `.click` demo URL to `TestAutocashoutExecURL`.
- `internal/worker/aviator_target_test.go`: verify `aviatorTargetURL` accepts `https://aviator-demo.spribegaming.com/` and `aviatorTargetPriority` ranks `aviator-demo.spribegaming.com` ahead of `aviaport.spribegaming.com`.

## Risks & Considerations

- **Demo DOM parity**: Fixing frame/target selection ensures `setting-autocashout.js`, `readScoresJS`, `VerifyAutoCashout`, and `place-bet.js` run inside `aviator-demo.spribegaming.com`, but live verification is still needed to confirm the demo iframe's bet-pane DOM selectors match `aviator-next` (no unexpected `step=...` failures or demo overlay blocking clicks).
- **OOPIF target `Type`**: `pickFirstAviatorNextCDPTarget` only matches `info.Type == "page"`. If Chromium reports `aviator-demo.spribegaming.com` only in `Page.getFrameTree` (or with `type=iframe`), `evalAutoCashoutFrameTree` will pick it via `pickPreferredGameFrame` + `matchTargetForFrameURL` / `evaluateInIsolatedWorld`; live `SUPERVISOR_AUTOCASHOUT_DEBUG=1` logs should confirm `frame_tree pick=` or `cdp target` succeeds cleanly.
- **No live-host CI coverage**: Default `go test ./...` and stand-in integration tests use loopback `frame=1` markers, so live verification against 1win in demo mode is required during `/speckit-bug-test` to prove end-to-end resolution.

## Open Questions

None — operator confirmed `aviator-demo.spribegaming.com` appears on live demo runs and exposes the same bet-pane and scores selectors as `aviator-next`.


## Loop 1 — 2026-12-12T21:54:00-06:00

- **Trigger**: test inconclusive (live reproduction skipped in sandbox)
- **Source**: `/speckit-bug-test`

### Evidence

- `go test -v ./internal/worker/...` (47/47 passed), `go test ./...` (all fast packages passed), and `go vet ./...` (exit 0) all succeeded.
- Live `onewin` demo reproduction against `aviator-demo.spribegaming.com` was skipped because it requires a live casino session and network access.

### Updated Root Cause Hypothesis

Unchanged (`aviator-demo.spribegaming.com` host matching in `spribe_probe.go` and `aviator.go`). Confidence: **high**.

### Updated Remediation

**Preferred**: Pending live `onewin` demo run with `SUPERVISOR_AUTOCASHOUT_DEBUG=1` to confirm `entry=ready`.

**Files likely to change**:
- None unless live run surfaces a new issue.

**Tests to add or update**:
- Live `onewin` demo verification.
