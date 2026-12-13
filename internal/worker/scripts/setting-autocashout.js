/**
 * Configure the first Aviator bet pane: automatic mode, auto-cashout on, multiplier set.
 * Runs inside the Spribe game frame. Returns a Promise (Go: chromedp.EvalAwaitPromise).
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

  function setNativeInputValue(input, value) {
    input.focus();
    const desc = Object.getOwnPropertyDescriptor(
      window.HTMLInputElement.prototype,
      "value",
    );
    if (desc && desc.set) {
      desc.set.call(input, value);
    } else {
      input.value = value;
    }
    input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    input.dispatchEvent(new Event("blur", { bubbles: true }));
  }

  function observeUntil(predicate, timeoutMs) {
    return new Promise((resolve) => {
      if (predicate()) {
        resolve(true);
        return;
      }
      const root = document.documentElement || document;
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

  function queryIn(root, selector) {
    return (root || document).querySelector(selector);
  }

  function waitForQuery(root, selector, timeoutMs) {
    return new Promise((resolve) => {
      const hit = () => queryIn(root, selector);
      const existing = hit();
      if (existing) {
        resolve(existing);
        return;
      }
      const base = root && root.nodeType === 1 ? root : document.documentElement;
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
    const paneReady = await observeUntil(
      () => document.querySelectorAll(".controls app-bet-control").length > 0,
      DOM_WAIT_MS,
    );
    const controls = document.querySelectorAll(".controls app-bet-control");
    if (!paneReady || !controls.length) {
      return fail("no_pane");
    }

    const mainControl = controls[0];

    const automaticTab = await waitForQuery(
      mainControl,
      ".navigation-switcher button:nth-child(2)",
      DOM_WAIT_MS,
    );
    if (!automaticTab) {
      return fail("no_auto_tab");
    }

    const automaticRowHidden = () =>
      !!mainControl.querySelector(".second-row.d-none");

    if (automaticRowHidden()) {
      automaticTab.click();
      const rowShown = await observeUntil(
        () => !automaticRowHidden(),
        DOM_WAIT_MS,
      );
      if (!rowShown) {
        return fail("automatic_row_hidden");
      }
    }

    const cashoutBlock = await waitForQuery(
      mainControl,
      ".cashout-block",
      DOM_WAIT_MS,
    );
    if (!cashoutBlock) {
      return fail("no_cashout_block");
    }

    const cashoutSwitch = await waitForQuery(
      cashoutBlock,
      ".cash-out-switcher app-ui-switcher div",
      DOM_WAIT_MS,
    );
    if (!cashoutSwitch) {
      return fail("no_cashout_switch");
    }

    if (cashoutSwitch.classList.contains("off")) {
      cashoutSwitch.click();
    }
    const switchOn = await observeUntil(
      () => !cashoutSwitch.classList.contains("off"),
      DOM_WAIT_MS,
    );
    if (!switchOn) {
      return fail("switch_still_off");
    }

    const cashoutSpinner = await waitForQuery(
      mainControl,
      ".cashout-spinner",
      DOM_WAIT_MS,
    );
    if (!cashoutSpinner) {
      return fail("no_spinner");
    }
    const spinnerEnabled = await observeUntil(
      () => !cashoutSpinner.classList.contains("disabled"),
      DOM_WAIT_MS,
    );
    if (!spinnerEnabled) {
      return fail("spinner_disabled");
    }

    const input = await waitForQuery(
      cashoutSpinner,
      "app-spinner .input input",
      DOM_WAIT_MS,
    );
    if (!input) {
      return fail("no_input");
    }
    const inputEnabled = await observeUntil(() => !input.disabled, DOM_WAIT_MS);
    if (!inputEnabled) {
      return fail("input_disabled");
    }

    const wantNum = Number(multiplier);
    if (!Number.isFinite(wantNum) || wantNum < 0) {
      return fail("invalid_multiplier");
    }

    const want = Number.isInteger(wantNum)
      ? String(wantNum)
      : wantNum.toFixed(2);

    setNativeInputValue(input, want);

    const valueOK = await observeUntil(() => {
      const normalized = String(input.value || "").trim().replace(",", ".");
      const gotNum = parseFloat(normalized);
      return Number.isFinite(gotNum) && Math.abs(gotNum - wantNum) <= 0.011;
    }, DOM_WAIT_MS);
    if (!valueOK) {
      return fail("value_mismatch");
    }

    return JSON.stringify({ ok: true, multiplier: String(input.value).trim() });
  })();
})();