/**
 * Click the first Aviator bet button once it is in the betting phase.
 * Runs inside the Spribe game frame. Returns a Promise (Go: chromedp.EvalAwaitPromise).
 */
(async () => {
  const WAIT_MS = 800;
  const BET_SEL = ".btn.btn-success.bet";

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

  const pane = document.querySelector(".controls app-bet-control");
  if (!pane) {
    return fail("no_pane");
  }
  const findBtn = () => pane.querySelector(BET_SEL);
  const btnReady = await observeUntil(() => !!findBtn(), WAIT_MS);
  const btn = findBtn();
  if (!btnReady || !btn) {
    return fail("no_bet_button");
  }
  if (
    btn.disabled ||
    btn.getAttribute("aria-disabled") === "true" ||
    btn.classList.contains("disabled")
  ) {
    return fail("bet_disabled");
  }
  try {
    btn.click();
  } catch (e) {
    return fail("click_failed");
  }
  return JSON.stringify({ ok: true });
})();