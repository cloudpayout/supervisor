/**
 * Configure the first Aviator bet pane stake amount (.spinner.big .input input).
 * Runs inside the Spribe game frame. Returns a Promise (Go: chromedp.EvalAwaitPromise).
 */
(() => {
  const DOM_WAIT_MS =
    typeof BET_AMOUNT_DOM_WAIT_MS !== "undefined"
      ? BET_AMOUNT_DOM_WAIT_MS
      : 55000;

  const betAmount =
    typeof BET_AMOUNT !== "undefined" ? BET_AMOUNT : NaN;

  function fail(step) {
    return JSON.stringify({ ok: false, step });
  }

  function parseNumericAmount(raw, wantNum) {
    let s = String(raw || "").replace(/\s+/g, "");
    if (!s) return NaN;
    const lastComma = s.lastIndexOf(",");
    const lastDot = s.lastIndexOf(".");
    if (lastComma !== -1 && lastDot !== -1) {
      if (lastComma > lastDot) {
        s = s.replace(/\./g, "").replace(",", ".");
      } else {
        s = s.replace(/,/g, "");
      }
    } else if (lastComma !== -1) {
      const firstComma = s.indexOf(",");
      const decimals = s.length - lastComma - 1;
      if (firstComma !== lastComma || (decimals === 3 && wantNum >= 1000)) {
        s = s.replace(/,/g, "");
      } else {
        s = s.replace(/,/g, ".");
      }
    } else if (lastDot !== -1) {
      const firstDot = s.indexOf(".");
      const decimals = s.length - lastDot - 1;
      if (firstDot !== lastDot || (decimals === 3 && wantNum >= 1000)) {
        s = s.replace(/\./g, "");
      }
    }
    return parseFloat(s);
  }

  function setStakeInputValue(input, want) {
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
    const wantNum = Number(betAmount);
    if (!Number.isFinite(wantNum) || wantNum <= 0) {
      return fail("invalid_bet_amount");
    }

    const paneReady = await observeUntil(
      () => document.querySelectorAll(".controls app-bet-control").length > 0,
      DOM_WAIT_MS,
    );
    const controls = document.querySelectorAll(".controls app-bet-control");
    if (!paneReady || !controls.length) {
      return fail("no_pane");
    }

    const mainControl = controls[0];

    const spinner = await waitForQuery(
      mainControl,
      ".spinner.big",
      DOM_WAIT_MS,
    );
    if (!spinner) {
      return fail("no_bet_amount_spinner");
    }
    const spinnerEnabled = await observeUntil(
      () => !spinner.classList.contains("disabled"),
      DOM_WAIT_MS,
    );
    if (!spinnerEnabled) {
      return fail("bet_amount_spinner_disabled");
    }

    const input = await waitForQuery(spinner, ".input input", DOM_WAIT_MS);
    if (!input) {
      return fail("no_bet_amount_input");
    }
    const inputEnabled = await observeUntil(() => !input.disabled, DOM_WAIT_MS);
    if (!inputEnabled) {
      return fail("bet_amount_input_disabled");
    }

    const want =
      Math.abs(wantNum * 100 - Math.round(wantNum * 100)) < 1e-9
        ? wantNum.toFixed(2)
        : String(wantNum);

    setStakeInputValue(input, want);

    await new Promise((r) => setTimeout(r, 150));

    const verifyWait = Math.min(DOM_WAIT_MS, 2000);
    const valueOK = await observeUntil(() => {
      const gotNum = parseNumericAmount(input.value, wantNum);
      return Number.isFinite(gotNum) && Math.abs(gotNum - wantNum) <= 1e-6;
    }, verifyWait);
    if (!valueOK) {
      return fail("bet_amount_mismatch");
    }

    return JSON.stringify({
      ok: true,
      bet_amount: String(input.value).trim(),
    });
  })();
})();
