/**
 * Click the first Lucky Jet bet button (div[data-slot-id="0"] -> button[data-bet-button]).
 * Lucky Jet's bet button is never disabled; single-click-per-round is enforced by the Go strategy runner.
 * Runs inside the single Lucky Jet game frame (1play.gamedev-tech.cc).
 * Returns a Promise (Go: chromedp.EvalAwaitPromise).
 */
(async () => {
  const WAIT_MS = 800;

  function fail(step) {
    return JSON.stringify({ ok: false, step });
  }

  function observeUntil(predicate, timeoutMs) {
    return new Promise((resolve) => {
      if (predicate()) {
        resolve(true);
        return;
      }
      const root = document.documentElement || document;
      if (!root) {
        resolve(false);
        return;
      }
      let done = false;
      const finish = (ok) => {
        if (done) return;
        done = true;
        obs.disconnect();
        clearTimeout(timer);
        resolve(ok);
      };
      const obs = new MutationObserver(() => {
        if (predicate()) finish(true);
      });
      obs.observe(root, { childList: true, subtree: true, attributes: true });
      const timer = setTimeout(() => finish(predicate()), timeoutMs);
    });
  }

  const control = document.querySelector('div[data-slot-id="0"]');
  if (!control) {
    return fail("no_pane");
  }
  const findBtn = () => control.querySelector("button[data-bet-button]");
  const ready = await observeUntil(() => !!findBtn(), WAIT_MS);
  const button = findBtn();
  if (!ready || !button) {
    return fail("no_bet_button");
  }
  try {
    button.click();
  } catch (e) {
    return fail("click_failed");
  }
  return JSON.stringify({ ok: true });
})();
