package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/cloudpayout/supervisor/internal/casino"
	"github.com/cloudpayout/supervisor/internal/session"
)

const (
	aviatorPollInterval = 100 * time.Millisecond
	aviatorEntryBudget  = 60 * time.Second
)

// EnterAviatorForCasino dispatches Aviator entry per casino capabilities (030 FR-005).
// Casinos with a currency/play modal (onewin) run EnterAviator; direct-launch casinos
// (brazino) wait directly for the Spribe game iframe without modal interaction.
func EnterAviatorForCasino(ctx context.Context, casinoID string, prefs session.PlayPreferences) error {
	c, err := casino.Lookup(casinoID)
	if err != nil {
		return err
	}
	if c.SupportsCurrencyModal {
		return EnterAviator(ctx, prefs)
	}
	return EnterAviatorDirect(ctx)
}

// EnterAviatorDirect waits directly for the Spribe Aviator game iframe to become
// ready without interacting with any outer-page currency or play/demo modal (030 FR-005).
func EnterAviatorDirect(ctx context.Context) error {
	readyDeadline := time.Now().Add(aviatorEntryBudget)
	if err := waitReadyDirect(ctx, readyDeadline); err != nil {
		return err
	}
	if failed, err := aviatorGameConfigFailedAny(ctx); err != nil {
		return err
	} else if failed {
		return fmt.Errorf("game_config")
	}
	return nil
}

// EnterAviator completes the outer-page currency modal and waits until the
// game iframe shows a registered ready marker (legacy or live Aviaport shell).
// Errors name a cause, never a cookie.
func EnterAviator(ctx context.Context, prefs session.PlayPreferences) error {
	entryDeadline := time.Now().Add(aviatorEntryBudget)
	skipCurrency := false
	if prefs.Currency != "" {
		skipProbe := time.Now().Add(5 * time.Second)
		if skipProbe.After(entryDeadline) {
			skipProbe = entryDeadline
		}
		match, err := playCardShowsCurrency(ctx, prefs.Currency, skipProbe)
		if err != nil {
			return err
		}
		skipCurrency = match
	}
	if !skipCurrency {
		if err := openCurrency(ctx, entryDeadline); err != nil {
			return err
		}
		if err := chooseCurrency(ctx, prefs.Currency, entryDeadline); err != nil {
			return err
		}
	}
	if err := activatePlay(ctx, prefs.Demo, entryDeadline); err != nil {
		return err
	}
	_, _ = chromedp.Run(ctx, chromedp.Sleep(750*time.Millisecond))
	readyDeadline := time.Now().Add(aviatorEntryBudget)
	if err := waitReady(ctx, readyDeadline); err != nil {
		return err
	}
	if failed, err := aviatorGameConfigFailedAny(ctx); err != nil {
		return err
	} else if failed {
		return fmt.Errorf("game_config")
	}
	return nil
}

func playCardShowsCurrency(ctx context.Context, code string, deadline time.Time) (bool, error) {
	script := fmt.Sprintf(`(() => {
		const want = %q;
		const btn = document.querySelector('[data-testid="game-play-card-currency-button"]');
		if (!btn) return 'wait';
		const codeEl = btn.querySelector('[class*="currencyCode"]');
		const visible = (codeEl ? codeEl.textContent : btn.textContent) || '';
		return visible.includes(want) ? 'match' : 'change';
	})()`, code)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return false, fmt.Errorf("timeout")
		}
		result, err := chromedp.Run(ctx, chromedp.Evaluate[string](script))
		if err != nil {
			return false, fmt.Errorf("controls")
		}
		switch result {
		case "match":
			return true, nil
		case "change":
			return false, nil
		case "wait":
		default:
			return false, fmt.Errorf("controls")
		}
		select {
		case <-ctx.Done():
			return false, fmt.Errorf("timeout")
		case <-time.After(aviatorPollInterval):
		}
	}
	return false, nil
}

func openCurrency(ctx context.Context, deadline time.Time) error {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	sel := chromedp.CSS(`[data-supervisor-currency-open]`)
	err := chromedp.Do(probe,
		chromedp.WaitVisible(sel),
		chromedp.Click(sel),
	)
	cancel()
	if err == nil {
		return nil
	}
	const openScript = `(() => {
		const standin = document.querySelector('[data-supervisor-currency-open]');
		if (standin) {
			standin.click();
			return 'ok';
		}
		let el = document.querySelector('[data-testid="game-play-card-currency-button"]');
		if (!el) {
			el = document.querySelector('[class*="currencyButton"]');
		}
		if (!el) return 'missing';
		if (el.getAttribute('data-testid') === 'game-play-card-currency-button') {
			el.click();
			return 'ok';
		}
		(el.closest('button') || el).click();
		return 'ok';
	})()`
	return pollScript(ctx, deadline, openScript, func(result string) bool {
		return result == "ok"
	}, nil)
}

func chooseCurrency(ctx context.Context, code string, deadline time.Time) error {
	script := fmt.Sprintf(`(() => {
		const code = %q;
		const currencies = document.getElementById('currencies');
		let buttons = [...document.querySelectorAll('[data-supervisor-currency]')];
		if (currencies && !currencies.hidden && buttons.length > 0) {
			if (!code) { buttons[0].click(); return 'ok'; }
			const hit = buttons.find((b) => (b.textContent || '').includes(code));
			if (!hit) return 'missing';
			hit.click();
			return 'ok';
		}
		const modal = document.querySelector('[data-testid="game-currency-modal"]');
		if (!modal) return 'wait';
		if (code) {
			const pick = document.querySelector('[data-testid="game-currency-modal-currency-' + code + '"]');
			if (!pick) return 'missing';
			pick.click();
			return 'ok';
		}
		const rows = [...document.querySelectorAll('button[data-testid^="game-currency-modal-currency-"]')];
		const target = rows[0];
		if (!target) return 'none';
		target.click();
		return 'ok';
	})()`, code)
	return pollScript(ctx, deadline, script, func(result string) bool {
		return result == "ok"
	}, func(result string) error {
		if result == "missing" {
			return fmt.Errorf("currency")
		}
		return nil
	})
}

func activatePlay(ctx context.Context, demo bool, deadline time.Time) error {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	sel := chromedp.CSS(`[data-supervisor-play]`)
	if demo {
		sel = chromedp.CSS(`[data-supervisor-demo]`)
	}
	err := chromedp.Do(probe,
		chromedp.WaitVisible(sel),
		chromedp.Click(sel),
	)
	cancel()
	if err == nil {
		return nil
	}
	labels := []string{"Play", "Jugar"}
	testid := "game-play-card-play-button"
	if demo {
		labels = []string{"Modo demo", "Demo"}
		testid = "game-play-card-demo-button"
	}
	script := fmt.Sprintf(`(() => {
		const testid = %q;
		const labels = %s;
		let hit = document.querySelector('[data-testid="' + testid + '"]');
		if (hit) { hit.click(); return 'ok'; }
		hit = document.querySelector(%q);
		if (hit) { hit.click(); return 'ok'; }
		const buttons = [...document.querySelectorAll('button')];
		hit = buttons.find((b) => labels.some((label) => (b.textContent || '').trim() === label));
		if (!hit) return 'missing';
		hit.click();
		return 'ok';
	})()`, testid, jsStringArray(labels), supervisorPlaySel(demo))
	return pollScript(ctx, deadline, script, func(result string) bool {
		return result == "ok"
	}, nil)
}

const installDemoModeDismissScript = `(() => {
	if (window.__supervisorDemoDismiss) return 'ok';
	window.__supervisorDemoDismiss = true;
	function dismiss() {
		const modal = document.querySelector('[data-testid="game-demo-mode-modal"]');
		if (!modal) return;
		const st = getComputedStyle(modal);
		if (modal.hidden || st.display === 'none' || st.visibility === 'hidden') return;
		let btn = modal.querySelector('[data-testid="game-demo-mode-modal-stay-in-demo-button"]');
		if (!btn) btn = modal.querySelector('[data-testid="modal-header-button-close"]');
		if (!btn) {
			const labels = ['Seguir en demo', 'Stay in demo'];
			btn = [...modal.querySelectorAll('button')].find((b) => labels.some((label) => (b.textContent || '').trim() === label));
		}
		if (btn) btn.click();
	}
	const obs = new MutationObserver(() => dismiss());
	obs.observe(document.documentElement, {childList: true, subtree: true, attributes: true, attributeFilter: ['hidden', 'class', 'style']});
	setInterval(dismiss, 500);
	dismiss();
	return 'ok';
})()`

// InstallDemoModeDismiss arms a page-local watcher that clicks stay-in-demo whenever
// the confirmation modal is visible, including appearances after ready. It does not
// poll from Go and does not change Aviator ready.
func InstallDemoModeDismiss(ctx context.Context) error {
	result, err := chromedp.Run(ctx, chromedp.Evaluate[string](installDemoModeDismissScript))
	if err != nil || result != "ok" {
		return fmt.Errorf("controls")
	}
	return nil
}

func supervisorPlaySel(demo bool) string {
	if demo {
		return `[data-supervisor-demo]`
	}
	return `[data-supervisor-play]`
}

func pollScript(ctx context.Context, deadline time.Time, script string, done func(string) bool, onResult func(string) error) error {
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("timeout")
		}
		result, err := chromedp.Run(ctx, chromedp.Evaluate[string](script))
		if err != nil {
			return fmt.Errorf("controls")
		}
		if onResult != nil {
			if err := onResult(result); err != nil {
				return err
			}
		}
		if done(result) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout")
		case <-time.After(aviatorPollInterval):
		}
	}
	return fmt.Errorf("controls")
}

func jsStringArray(values []string) string {
	out := "["
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += fmt.Sprintf("%q", value)
	}
	return out + "]"
}

const aviatorConfigErrorScript = `(() => {
	const re = /retry limit of (app|client) config exceeded/i;
	function checkDoc(doc) {
		if (!doc || !doc.body) return false;
		return re.test(doc.body.innerText || '');
	}
	if (checkDoc(document)) return true;
	for (const f of document.querySelectorAll('iframe')) {
		try {
			if (checkDoc(f.contentDocument)) return true;
		} catch (_) {}
	}
	return false;
})()`

const aviatorReadyEvaluate = `(() => {
	function configError(doc) {
		if (!doc || !doc.body) return false;
		return /retry limit of (app|client) config exceeded/i.test(doc.body.innerText || '');
	}
	function hasConfigError() {
		if (configError(document)) return true;
		for (const f of document.querySelectorAll('iframe')) {
			try { if (configError(f.contentDocument)) return true; } catch (_) {}
		}
		return false;
	}
	if (hasConfigError()) return false;
	function visible(el) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return r.width > 8 && r.height > 8;
	}
	function srcLooksLikeGame(src) {
		const s = decodeURIComponent(src || '').toLowerCase();
		if (!s || s === 'about:blank') return false;
		if (s.includes('spribelaunch.com/aviator')) return true;
		if (s.includes('aviaport.spribegaming.com')) return true;
		if (s.includes('spribegaming.com')) return true;
		if (/\/aviator(\.html)?([?#/]|$)/.test(s)) return true;
		return false;
	}
	function innerReady(doc) {
		if (!doc) return false;
		const selectors = [
			'div.game-logo', '.header__game-logo', 'app-game', 'app-header',
			'.main-loading', '.main-loading-logo', 'img.header__game-logo', '.lobby-button',
		];
		for (const sel of selectors) {
			if (visible(doc.querySelector(sel))) return true;
		}
		const nested = doc.querySelector('iframe[title="gameIFrame"], iframe[src*="aviator"]');
		if (nested) {
			try {
				const inner = nested.contentDocument;
				if (inner && (inner.querySelector('canvas') || inner.querySelector('app-root'))) return true;
			} catch (_) {}
		}
		return false;
	}
	function trackingFrame(f) {
		const id = (f.id || '').toLowerCase();
		const title = (f.getAttribute('title') || '').toLowerCase();
		if (id.includes('hj') || title.includes('hj')) return true;
		const st = getComputedStyle(f);
		if (st.display === 'none' || st.visibility === 'hidden') return true;
		const r = f.getBoundingClientRect();
		if (r.width < 4 && r.height < 4) return true;
		return false;
	}
	const frames = [...document.querySelectorAll('iframe')].filter((f) => !trackingFrame(f));
	const ranked = frames.filter((f) => srcLooksLikeGame(f.getAttribute('src') || ''));
	for (const f of ranked.length ? ranked : frames) {
		try {
			if (innerReady(f.contentDocument)) return true;
		} catch (_) {}
	}
	let best = null;
	let area = 0;
	for (const f of frames) {
		const r = f.getBoundingClientRect();
		const a = r.width * r.height;
		if (a > area) {
			area = a;
			best = f;
		}
	}
	if (best && area >= 4000) {
		try {
			if (innerReady(best.contentDocument)) return true;
		} catch (_) {}
	}
	const onGameSurface = !document.querySelector('[data-testid="game-play-card-play-button"]') &&
		!document.querySelector('[data-testid="game-play-card-demo-button"]');
	if (onGameSurface) {
		if (hasConfigError()) return false;
		const loader = document.querySelector('.main-loading, [class*="spribe"], [class*="aviator"]');
		if (loader && visible(loader)) return true;
	}
	return false;
})()`

const aviatorShellVisibleScript = aviatorReadyEvaluate

// aviatorReadyDirectEvaluate checks only inside iframes for a registered ready marker.
// Unlike aviatorReadyEvaluate, it omits the outer-page onGameSurface fallback so an outer
// casino wrapper (e.g. brazino) cannot falsely satisfy readiness when no game iframe loaded.
const aviatorReadyDirectEvaluate = `(() => {
	function configError(doc) {
		if (!doc || !doc.body) return false;
		return /retry limit of (app|client) config exceeded/i.test(doc.body.innerText || '');
	}
	function hasConfigError() {
		if (configError(document)) return true;
		for (const f of document.querySelectorAll('iframe')) {
			try { if (configError(f.contentDocument)) return true; } catch (_) {}
		}
		return false;
	}
	if (hasConfigError()) return false;
	function visible(el) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return r.width > 8 && r.height > 8;
	}
	function srcLooksLikeGame(src) {
		const s = decodeURIComponent(src || '').toLowerCase();
		if (!s || s === 'about:blank') return false;
		if (s.includes('spribelaunch.com/aviator')) return true;
		if (s.includes('aviaport.spribegaming.com')) return true;
		if (s.includes('spribegaming.com')) return true;
		if (/\/aviator(\.html)?([?#/]|$)/.test(s)) return true;
		return false;
	}
	function innerReady(doc) {
		if (!doc) return false;
		const selectors = [
			'div.game-logo', '.header__game-logo', 'app-game', 'app-header',
			'.main-loading', '.main-loading-logo', 'img.header__game-logo', '.lobby-button',
		];
		for (const sel of selectors) {
			if (visible(doc.querySelector(sel))) return true;
		}
		const nested = doc.querySelector('iframe[title="gameIFrame"], iframe[src*="aviator"]');
		if (nested) {
			try {
				const inner = nested.contentDocument;
				if (inner && (inner.querySelector('canvas') || inner.querySelector('app-root'))) return true;
			} catch (_) {}
		}
		return false;
	}
	function trackingFrame(f) {
		const id = (f.id || '').toLowerCase();
		const title = (f.getAttribute('title') || '').toLowerCase();
		if (id.includes('hj') || title.includes('hj')) return true;
		const st = getComputedStyle(f);
		if (st.display === 'none' || st.visibility === 'hidden') return true;
		const r = f.getBoundingClientRect();
		if (r.width < 4 && r.height < 4) return true;
		return false;
	}
	const frames = [...document.querySelectorAll('iframe')].filter((f) => !trackingFrame(f));
	const ranked = frames.filter((f) => srcLooksLikeGame(f.getAttribute('src') || ''));
	for (const f of ranked.length ? ranked : frames) {
		try {
			if (innerReady(f.contentDocument)) return true;
		} catch (_) {}
	}
	let best = null;
	let area = 0;
	for (const f of frames) {
		const r = f.getBoundingClientRect();
		const a = r.width * r.height;
		if (a > area) {
			area = a;
			best = f;
		}
	}
	if (best && area >= 4000) {
		try {
			if (innerReady(best.contentDocument)) return true;
		} catch (_) {}
	}
	return false;
})()`

const aviatorFrameBodyReady = `(() => {
	function visible(el) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return r.width > 8 && r.height > 8;
	}
	const selectors = [
		'div.game-logo', '.header__game-logo', 'app-game', 'app-header',
		'.main-loading', '.main-loading-logo', 'img.header__game-logo', '.lobby-button',
	];
	for (const sel of selectors) {
		if (visible(document.querySelector(sel))) return true;
	}
	if (visible(document.querySelector('canvas'))) return true;
	if (visible(document.querySelector('app-root'))) return true;
	return false;
})()`

var aviatorFrameReadySelectors = []string{
	`div.game-logo`,
	`.header__game-logo`,
	`app-game`,
	`app-header`,
	`.main-loading`,
	`img.header__game-logo`,
	`.lobby-button`,
}

func aviatorGameShellVisible(ctx context.Context) (bool, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[bool](aviatorShellVisibleScript))
}

func aviatorGameConfigFailed(ctx context.Context) (bool, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[bool](aviatorConfigErrorScript))
}

func aviatorGameConfigFailedInTargets(ctx context.Context) (bool, error) {
	infos, err := chromedp.Targets(ctx)
	if err != nil {
		return false, err
	}
	info := pickFirstAviatorNextCDPTarget(infos)
	if info == nil {
		return false, nil
	}
	frameCtx, cancel := chromedp.NewContext(ctx, chromedp.WithTargetID(info.TargetID))
	defer cancel()
	probe, probeCancel := context.WithTimeout(frameCtx, 500*time.Millisecond)
	failed, err := chromedp.Run(probe, chromedp.Evaluate[bool](aviatorConfigErrorScript))
	probeCancel()
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	}
	return failed, nil
}

func aviatorGameConfigFailedAny(ctx context.Context) (bool, error) {
	failed, err := aviatorGameConfigFailed(ctx)
	if err != nil || failed {
		return failed, err
	}
	return aviatorGameConfigFailedInTargets(ctx)
}

func rejectIfGameConfigFailed(ctx context.Context) error {
	failed, err := aviatorGameConfigFailedAny(ctx)
	if err != nil {
		return err
	}
	if failed {
		return fmt.Errorf("game_config")
	}
	return nil
}

func waitReady(ctx context.Context, deadline time.Time) error {
	var lastTargetProbe time.Time
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("timeout")
		}
		if failed, err := aviatorGameConfigFailedAny(ctx); err != nil {
			return err
		} else if failed {
			return fmt.Errorf("game_config")
		}
		if ready, err := chromedp.Run(ctx, chromedp.Evaluate[bool](aviatorReadyEvaluate)); err == nil && ready {
			if err := rejectIfGameConfigFailed(ctx); err != nil {
				return err
			}
			return nil
		}
		if ready, err := gameReadyInChildFrames(ctx); err == nil && ready {
			if err := rejectIfGameConfigFailed(ctx); err != nil {
				return err
			}
			return nil
		}
		if time.Since(lastTargetProbe) >= 2*time.Second {
			lastTargetProbe = time.Now()
			ready, err := gameReadyInAviatorTargets(ctx)
			if err != nil {
				if err.Error() == "game_config" {
					return err
				}
			}
			if err == nil && ready {
				if err := rejectIfGameConfigFailed(ctx); err != nil {
					return err
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout")
		case <-time.After(aviatorPollInterval):
		}
	}
	return fmt.Errorf("timeout")
}

func waitReadyDirect(ctx context.Context, deadline time.Time) error {
	var lastTargetProbe time.Time
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("timeout")
		}
		if failed, err := aviatorGameConfigFailedAny(ctx); err != nil {
			return err
		} else if failed {
			return fmt.Errorf("game_config")
		}
		if ready, err := chromedp.Run(ctx, chromedp.Evaluate[bool](aviatorReadyDirectEvaluate)); err == nil && ready {
			if err := rejectIfGameConfigFailed(ctx); err != nil {
				return err
			}
			return nil
		}
		if ready, err := gameReadyInChildFrames(ctx); err == nil && ready {
			if err := rejectIfGameConfigFailed(ctx); err != nil {
				return err
			}
			return nil
		}
		if ready, err := gameReadyInFrameTree(ctx); err != nil {
			if err.Error() == "game_config" {
				return err
			}
		} else if ready {
			if err := rejectIfGameConfigFailed(ctx); err != nil {
				return err
			}
			return nil
		}
		if time.Since(lastTargetProbe) >= 2*time.Second {
			lastTargetProbe = time.Now()
			ready, err := gameReadyInAviatorTargets(ctx)
			if err != nil {
				if err.Error() == "game_config" {
					return err
				}
			}
			if err == nil && ready {
				if err := rejectIfGameConfigFailed(ctx); err != nil {
					return err
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout")
		case <-time.After(aviatorPollInterval):
		}
	}
	return fmt.Errorf("timeout")
}

func gameReadyInFrameTree(ctx context.Context) (bool, error) {
	listCtx, listCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	frames, err := listPageFrames(listCtx)
	listCancel()
	if err != nil || len(frames) == 0 {
		return false, nil
	}
	fr := pickPreferredGameFrame(frames, aviatorTargetURL)
	if fr == nil {
		return false, nil
	}
	cfgCtx, cfgCancel := context.WithTimeout(ctx, 400*time.Millisecond)
	cfgRaw, cfgErr := evaluateInIsolatedWorld(cfgCtx, fr.ID, aviatorConfigErrorScript, isolatedWorldEval{
		WorldName: "supervisorAviatorReady",
	})
	cfgCancel()
	if cfgErr == nil && cfgRaw == "true" {
		return false, fmt.Errorf("game_config")
	}
	probe, probeCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, aviatorFrameBodyReady, isolatedWorldEval{
		WorldName: "supervisorAviatorReady",
	})
	probeCancel()
	if evalErr != nil {
		return false, nil
	}
	return raw == "true", nil
}

func clickDemoModeStay(ctx context.Context) (bool, error) {
	script := `(() => {
		const modal = document.querySelector('[data-testid="game-demo-mode-modal"]');
		if (!modal) return 'absent';
		const st = getComputedStyle(modal);
		if (modal.hidden || st.display === 'none' || st.visibility === 'hidden') return 'absent';
		const btn = modal.querySelector('[data-testid="game-demo-mode-modal-stay-in-demo-button"]')
			|| modal.querySelector('[data-testid="modal-header-button-close"]');
		if (!btn) return 'missing';
		btn.click();
		return 'clicked';
	})()`
	result, err := chromedp.Run(ctx, chromedp.Evaluate[string](script))
	if err != nil {
		return false, fmt.Errorf("controls")
	}
	if result == "clicked" {
		return true, nil
	}
	if result == "absent" {
		return false, nil
	}
	return false, fmt.Errorf("controls")
}

func gameReadyInChildFrames(ctx context.Context) (bool, error) {
	probe, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	iframes, err := chromedp.Run(probe, chromedp.Nodes(chromedp.CSSAll(`iframe`)))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	}
	for _, frame := range iframes {
		if frame.ContentDocument == nil {
			continue
		}
		for _, sel := range aviatorFrameReadySelectors {
			selCtx, selCancel := context.WithTimeout(ctx, 300*time.Millisecond)
			found, err := chromedp.Run(selCtx, chromedp.Nodes(chromedp.CSSAll(sel), chromedp.FromNode(frame)))
			selCancel()
			if err == nil && len(found) > 0 {
				return true, nil
			}
		}
	}
	return false, nil
}

func aviatorTargetURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	if u == "" || strings.HasPrefix(u, "about:") {
		return false
	}
	if strings.Contains(u, "spribelaunch.com/aviator") ||
		strings.Contains(u, "spribegaming") ||
		strings.Contains(u, "aviaport.") {
		return true
	}
	if strings.Contains(u, "/aviator") && (strings.Contains(u, "1win.") || strings.Contains(u, "spribe")) {
		return true
	}
	return false
}

// aviatorTargetPriority orders CDP targets for a scores read (lower = try first).
func aviatorTargetPriority(raw string) int {
	u := strings.ToLower(raw)
	switch {
	case strings.Contains(u, "aviator-next"), strings.Contains(u, "aviator-demo"):
		return 0
	case strings.Contains(u, "spribegaming"):
		return 1
	case strings.Contains(u, "aviaport."):
		return 2
	default:
		return 3
	}
}

func gameReadyInAviatorTargets(ctx context.Context) (bool, error) {
	infos, err := chromedp.Targets(ctx)
	if err != nil {
		return false, err
	}
	info := pickFirstAviatorNextCDPTarget(infos)
	if info == nil {
		return false, nil
	}
	frameCtx, cancel := chromedp.NewContext(ctx, chromedp.WithTargetID(info.TargetID))
	defer cancel()
	if failed, err := probeFrameTargetConfigError(frameCtx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	} else if failed {
		return false, fmt.Errorf("game_config")
	}
	ready, err := probeFrameTargetReady(frameCtx)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	}
	return ready, nil
}

func probeFrameTargetConfigError(frameCtx context.Context) (bool, error) {
	probe, cancel := context.WithTimeout(frameCtx, 500*time.Millisecond)
	defer cancel()
	return chromedp.Run(probe, chromedp.Evaluate[bool](aviatorConfigErrorScript))
}

func probeFrameTargetReady(frameCtx context.Context) (bool, error) {
	probe, cancel := context.WithTimeout(frameCtx, 500*time.Millisecond)
	defer cancel()
	ready, err := chromedp.Run(probe, chromedp.Evaluate[bool](aviatorFrameBodyReady))
	if err == nil && ready {
		return true, nil
	}
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return false, err
	}
	for _, sel := range aviatorFrameReadySelectors {
		selCtx, selCancel := context.WithTimeout(frameCtx, 400*time.Millisecond)
		found, err := chromedp.Run(selCtx, chromedp.Nodes(chromedp.CSSAll(sel)))
		selCancel()
		if err == nil && len(found) > 0 {
			return true, nil
		}
	}
	return false, nil
}
