package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/cloudpayout/supervisor/internal/session"
)

const luckyJetEntryBudget = 60 * time.Second

// EnterLuckyJet completes onewin's outer-page currency modal and Play/Demo
// selection, then waits up to one minute for Lucky Jet's primary bet panel
// (div[data-slot-id="0"]) inside 1play.gamedev-tech.cc (or stand-in frame).
func EnterLuckyJet(ctx context.Context, prefs session.PlayPreferences) error {
	entryDeadline := time.Now().Add(luckyJetEntryBudget)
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
	readyDeadline := time.Now().Add(luckyJetEntryBudget)
	return waitLuckyJetReady(ctx, readyDeadline)
}

const luckyJetFrameBodyReady = `(() => {
	function visible(el) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return r.width > 8 && r.height > 8;
	}
	const slot = document.querySelector('div[data-slot-id="0"]');
	if (!visible(slot)) return false;
	return !!(
		document.querySelector('button[data-bet-button]') ||
		document.querySelector('div[data-history-strip]') ||
		document.querySelector('span[data-balance]')
	);
})()`

const luckyJetSameOriginReady = `(() => {
	function visible(el) {
		if (!el) return false;
		const r = el.getBoundingClientRect();
		return r.width > 8 && r.height > 8;
	}
	function readyInDoc(doc) {
		if (!doc) return false;
		const slot = doc.querySelector('div[data-slot-id="0"]');
		if (!visible(slot)) return false;
		return !!(
			doc.querySelector('button[data-bet-button]') ||
			doc.querySelector('div[data-history-strip]') ||
			doc.querySelector('span[data-balance]')
		);
	}
	for (const f of document.querySelectorAll('iframe')) {
		try {
			if (readyInDoc(f.contentDocument)) return true;
		} catch (_) {}
	}
	return false;
})()`

func waitLuckyJetReady(ctx context.Context, deadline time.Time) error {
	var lastTargetProbe time.Time
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return fmt.Errorf("timeout")
		}
		if ready, err := chromedp.Run(ctx, chromedp.Evaluate[bool](luckyJetSameOriginReady)); err == nil && ready {
			return nil
		}
		if ready, err := luckyJetReadyInFrameTree(ctx); err == nil && ready {
			return nil
		}
		if time.Since(lastTargetProbe) >= 2*time.Second {
			lastTargetProbe = time.Now()
			if ready, err := luckyJetReadyInTargets(ctx); err == nil && ready {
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

func luckyJetReadyInFrameTree(ctx context.Context) (bool, error) {
	listCtx, listCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	frames, err := listPageFrames(listCtx)
	listCancel()
	if err != nil || len(frames) == 0 {
		return false, nil
	}
	fr := pickPreferredLuckyJetFrame(frames)
	if fr == nil {
		return false, nil
	}
	probe, probeCancel := context.WithTimeout(ctx, 500*time.Millisecond)
	raw, evalErr := evaluateInIsolatedWorld(probe, fr.ID, luckyJetFrameBodyReady, isolatedWorldEval{
		WorldName: "supervisorLuckyJetReady",
	})
	probeCancel()
	if evalErr != nil {
		return false, nil
	}
	return raw == "true", nil
}

func luckyJetReadyInTargets(ctx context.Context) (bool, error) {
	infos, err := chromedp.Targets(ctx)
	if err != nil {
		return false, err
	}
	info := pickFirstLuckyJetCDPTarget(infos)
	if info == nil {
		return false, nil
	}
	frameCtx, cancel := chromedp.NewContext(ctx, chromedp.WithTargetID(info.TargetID), chromedp.WithDetachOnCancel())
	defer cancel()
	probe, probeCancel := context.WithTimeout(frameCtx, 500*time.Millisecond)
	ready, err := chromedp.Run(probe, chromedp.Evaluate[bool](luckyJetFrameBodyReady))
	probeCancel()
	if err != nil {
		return false, nil
	}
	return ready, nil
}
