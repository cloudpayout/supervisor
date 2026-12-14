/**
 * Configure the first Lucky Jet bet panel (div[data-slot-id="0"]):
 * enable autoCashOut toggle (idempotently) and set the multiplier input.
 * Runs inside the single Lucky Jet game frame (1play.gamedev-tech.cc).
 * Returns a Promise (Go: chromedp.EvalAwaitPromise).
 */
(() => {
  const DOM_WAIT_MS =
    typeof AUTO_CASHOUT_DOM_WAIT_MS !== "undefined"
      ? AUTO_CASHOUT_DOM_WAIT_MS
      : 55000;

  const multiplier =
    typeof AUTO_CASHOUT_MULTIPLIER !== "undefined"
      ? AUTO_CASHOUT_MULTIPLIER
      : 1.05;

  function fail(step) {
    return JSON.stringify({ ok: false, step });
  }

  function setInputWithEvents(input, want) {
    const firstDigit = (want.match(/\d/) || ["5"])[0];
    const keyOpts = {
      key: firstDigit,
      code: "Digit" + firstDigit,
      bubbles: true,
      cancelable: true,
    };
    input.focus();
    const desc = Object.getOwnPropertyDescriptor(
      window.HTMLInputElement.prototype,
      "value",
    );
    if (desc && desc.set) {
      desc.set.call(input, want);
    } else {
      input.value = want;
    }
    input.dispatchEvent(new KeyboardEvent("keydown", keyOpts));
    input.dispatchEvent(new KeyboardEvent("keypress", keyOpts));
    input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    input.dispatchEvent(new KeyboardEvent("keyup", keyOpts));
    input.dispatchEvent(new Event("blur", { bubbles: true }));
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

  function waitForQuery(root, selector, timeoutMs) {
    return new Promise((resolve) => {
      const hit = () => (root || document).querySelector(selector);
      const existing = hit();
      if (existing) {
        resolve(existing);
        return;
      }
      const base =
        root && root.nodeType === 1 ? root : document.documentElement;
      if (!base) {
        resolve(null);
        return;
      }
      let done = false;
      const finish = (el) => {
        if (done) return;
        done = true;
        obs.disconnect();
        clearTimeout(timer);
        resolve(el);
      };
      const obs = new MutationObserver(() => {
        const el = hit();
        if (el) finish(el);
      });
      obs.observe(base, { childList: true, subtree: true, attributes: true });
      const timer = setTimeout(() => finish(hit()), timeoutMs);
    });
  }

  return (async () => {
    const wantNum = Number(multiplier);
    if (!Number.isFinite(wantNum) || wantNum < 0) {
      return fail("invalid_multiplier");
    }

    const control = await waitForQuery(
      document,
      'div[data-slot-id="0"]',
      DOM_WAIT_MS,
    );
    if (!control) {
      return fail("no_pane");
    }

    const autoCashoutCheckbox = await waitForQuery(
      control,
      'label[data-bet-toggle="autoCashOut"] input',
      DOM_WAIT_MS,
    );
    if (!autoCashoutCheckbox) {
      return fail("no_cashout_switch");
    }

    if (!autoCashoutCheckbox.checked) {
      autoCashoutCheckbox.click();
    }
    const switchOn = await observeUntil(
      () => !!autoCashoutCheckbox.checked,
      Math.min(DOM_WAIT_MS, 5000),
    );
    if (!switchOn) {
      return fail("switch_still_off");
    }

    const autoCashoutInput = await waitForQuery(
      control,
      "div[data-bet-auto-cash-out] input",
      DOM_WAIT_MS,
    );
    if (!autoCashoutInput) {
      return fail("no_input");
    }
    const inputEnabled = await observeUntil(
      () => !autoCashoutInput.disabled,
      DOM_WAIT_MS,
    );
    if (!inputEnabled) {
      return fail("input_disabled");
    }

    const want =
      Math.abs(wantNum * 100 - Math.round(wantNum * 100)) < 1e-9
        ? wantNum.toFixed(2)
        : String(wantNum);

    setInputWithEvents(autoCashoutInput, want);

    await new Promise((r) => setTimeout(r, 150));

    const verifyWait = Math.min(DOM_WAIT_MS, 2000);
    const valueOK = await observeUntil(() => {
      if (!autoCashoutCheckbox.checked) return false;
      const normalized = String(autoCashoutInput.value || "")
        .trim()
        .replace(",", ".");
      const gotNum = parseFloat(normalized);
      return Number.isFinite(gotNum) && Math.abs(gotNum - wantNum) <= 0.011;
    }, verifyWait);
    if (!valueOK) {
      if (!autoCashoutCheckbox.checked) {
        return fail("switch_still_off");
      }
      return fail("value_mismatch");
    }

    return JSON.stringify({
      ok: true,
      multiplier: String(autoCashoutInput.value).trim(),
    });
  })();
})();
