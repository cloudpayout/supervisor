package integration

import (
	"encoding/json"
	"fmt"
	"html"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/registry"
)

type standInHit struct {
	cookie string
	shown  bool
}

type standInEvent struct {
	kind  string
	value string
}

type standIn struct {
	url               string
	name              string
	value             string
	directLaunch      bool
	blockReady        bool
	slowEntry         bool
	delayCurrencyMS   int
	delayDemoModalMS  int
	repeatDemoModal   bool
	liveReadyShell    bool
	spribeConfigError bool
	delayHistory      time.Duration
	delayPills        time.Duration
	history           []string
	balance           string
	currency          string
	aviaportFrame     bool
	luckyJet          bool
	luckyJetChecked   bool
	breakPane         bool
	breakBetAmount    bool
	noBet             bool
	rejectAutoCashout bool
	rejectBetAmount   bool
	betDefault        string
	minBet            float64
	maxBet            float64
	betCommaDecimal   bool
	visibleCap        int
	mu                sync.Mutex
	hits              []standInHit
	paths             []string
	events            []standInEvent
	srv               *http.Server
}

func newStandIn(t *testing.T, name, value string) *standIn {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &standIn{name: name, value: value}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.serve)
	s.srv = &http.Server{Handler: mux}
	s.url = "http://" + ln.Addr().String() + "/"
	go func() { _ = s.srv.Serve(ln) }()
	t.Cleanup(func() { _ = s.srv.Close() })
	return s
}

func (s *standIn) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/supervisor-event" {
		s.mu.Lock()
		s.events = append(s.events, standInEvent{
			kind:  r.URL.Query().Get("kind"),
			value: r.URL.Query().Get("value"),
		})
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/supervisor-history" {
		s.mu.Lock()
		scores := append([]string(nil), s.history...)
		if s.visibleCap > 0 && len(scores) > s.visibleCap {
			scores = scores[len(scores)-s.visibleCap:]
		}
		s.mu.Unlock()
		if scores == nil {
			scores = []string{}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "%s", historyJSON(scores))
		return
	}
	if r.URL.Path == "/supervisor-pane-state" {
		s.mu.Lock()
		broken := s.breakPane
		breakBet := s.breakBetAmount
		s.mu.Unlock()
		if broken {
			fmt.Fprint(w, "break")
		} else if breakBet {
			fmt.Fprint(w, "break-bet")
		} else {
			fmt.Fprint(w, "ok")
		}
		return
	}
	if r.URL.Path == "/supervisor-break-pane" {
		s.mu.Lock()
		s.breakPane = true
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/supervisor-balance" {
		s.mu.Lock()
		bal := s.balance
		cur := s.currency
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"balance": bal, "currency": cur})
		return
	}
	if r.URL.Path == "/supervisor-balance-set" {
		s.mu.Lock()
		if r.URL.Query().Has("balance") {
			s.balance = r.URL.Query().Get("balance")
		}
		if r.URL.Query().Has("currency") {
			s.currency = r.URL.Query().Get("currency")
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/supervisor-history-append" {
		s.mu.Lock()
		s.history = append(s.history, r.URL.Query().Get("value"))
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mu.Lock()
	s.paths = append(s.paths, r.URL.Path)
	history := append([]string(nil), s.history...)
	noBet := s.noBet
	rejectAC := s.rejectAutoCashout
	paneCfg := standInBetPaneConfig{
		noBet:             noBet,
		rejectAutoCashout: rejectAC,
		rejectBetAmount:   s.rejectBetAmount,
		betDefault:        s.betDefault,
		minBet:            s.minBet,
		maxBet:            s.maxBet,
		betCommaDecimal:   s.betCommaDecimal,
	}
	bal := s.balance
	cur := s.currency
	aviaportFrame := s.aviaportFrame
	if s.visibleCap > 0 && len(history) > s.visibleCap {
		history = history[len(history)-s.visibleCap:]
	}
	delayMS := int(s.delayHistory / time.Millisecond)
	pillMS := int(s.delayPills / time.Millisecond)
	s.mu.Unlock()
	if r.URL.Query().Get("frame") == "luckyjet" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, luckyJetFrameHTML(bal, cur, history, delayMS, pillMS, paneCfg, s.luckyJetChecked))
		return
	}
	if r.URL.Query().Get("frame") == "aviaport" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body>
<div class="header"><div class="header__game-logo" style="width:32px;height:16px">aviator</div><div class="header__balance"><span id="bal">%s</span><span id="cur">%s</span></div></div>
<iframe id="aviator-next" title="gameIFrame" src="/?frame=live" style="width:600px;height:400px;border:0"></iframe>
<script>
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-balance');
    const d = await r.json();
    document.getElementById('bal').textContent = d.balance || '';
    document.getElementById('cur').textContent = d.currency || '';
  } catch (e) {}
}, 150);
</script>
</body></html>`, html.EscapeString(bal), html.EscapeString(cur))
		return
	}
	if r.URL.Query().Get("frame") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body><div class="game-logo">aviator</div>%s%s</body></html>`, payoutsHTML(history, delayMS, pillMS), betControlHTMLWithConfig(paneCfg))
		return
	}
	if r.URL.Query().Get("frame") == "live" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		balHeader := ""
		if !aviaportFrame && (bal != "" || cur != "") {
			balHeader = fmt.Sprintf(`<app-header><div class="balance"><span class="amount" id="live-bal">%s</span><span class="currency" id="live-cur">%s</span></div></app-header>
<script>
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-balance');
    const d = await r.json();
    document.getElementById('live-bal').textContent = d.balance || '';
    document.getElementById('live-cur').textContent = d.currency || '';
  } catch (e) {}
}, 150);
</script>`, html.EscapeString(bal), html.EscapeString(cur))
		}
		fmt.Fprintf(w, `<!doctype html><html><body>%s<app-game><header class="header__game-logo">aviator</header></app-game>%s%s</body></html>`, balHeader, payoutsHTML(history, delayMS, pillMS), betControlHTMLWithConfig(paneCfg))
		return
	}
	if r.URL.Query().Get("frame") == "configerr" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><body class="spribe-aviator"><div>Retry limit of app config exceeded!</div></body></html>`)
		return
	}
	header := r.Header.Get("Cookie")
	shown := cookiePresent(header, s.name, s.value)
	s.mu.Lock()
	s.hits = append(s.hits, standInHit{cookie: header, shown: shown})
	s.mu.Unlock()
	color := "#0000ff"
	body := ""
	if shown {
		color = "#ff0000"
		body = "balance"
	}
	block := "false"
	if s.blockReady {
		block = "true"
	}
	delay := 0
	if s.slowEntry {
		delay = 2500
	}
	currencyDelay := 0
	if s.delayCurrencyMS > 0 {
		currencyDelay = s.delayCurrencyMS
	}
	demoModalDelay := 500
	if s.delayDemoModalMS > 0 {
		demoModalDelay = s.delayDemoModalMS
	}
	repeatDemo := "false"
	if s.repeatDemoModal {
		repeatDemo = "true"
	}
	liveShell := "false"
	if s.liveReadyShell {
		liveShell = "true"
	}
	configErr := "false"
	if s.spribeConfigError {
		configErr = "true"
	}
	aviaportStr := "false"
	if aviaportFrame {
		aviaportStr = "true"
	}
	luckyJetStr := "false"
	if s.luckyJet {
		luckyJetStr = "true"
	}
	if s.directLaunch {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><head><style>html,body{margin:0;width:100%%;height:100%%;background:%s}</style></head><body>
%s
<div class="aviator-shell" style="width:120px;height:40px">wrapper</div>
<iframe data-supervisor-game-frame id="game" style="width:20px;height:20px;border:0" src="about:blank"></iframe>
<script>
const block = %s;
const delay = %d;
const liveShell = %s;
const configErr = %s;
const aviaportFrame = %s;
function reveal() {
  if (block) return;
  const frame = document.getElementById('game');
  const src = new URL(location.href);
  frame.style.width = '640px';
  frame.style.height = '480px';
  if (configErr) {
    src.searchParams.set('frame', 'configerr');
    src.searchParams.set('marker', 'spribelaunch.com/aviator');
  } else if (luckyJetMode) {
    src.searchParams.set('frame', 'luckyjet');
  } else if (aviaportFrame) {
    src.searchParams.set('frame', 'aviaport');
  } else if (liveShell) {
    src.searchParams.set('frame', 'live');
  } else {
    src.searchParams.set('frame', '1');
    src.searchParams.set('marker', 'spribelaunch.com/aviator');
  }
  setTimeout(() => { frame.src = src.toString(); }, delay);
}
reveal();
</script>
</body></html>`, color, body, block, delay, liveShell, configErr, aviaportStr)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html><head><style>html,body{margin:0;width:100%%;height:100%%;background:%s}</style></head><body>
%s
<div id="currency-slot"></div>
<div id="currencies" hidden>
<button data-supervisor-currency type="button">USD</button>
<button data-supervisor-currency type="button">MXN</button>
</div>
<button data-supervisor-play type="button">Play</button>
<button data-supervisor-demo type="button">Modo demo</button>
<div id="demo-modal" data-testid="game-demo-mode-modal" hidden>
<button data-testid="game-demo-mode-modal-stay-in-demo-button" type="button">Seguir en demo</button>
</div>
<iframe data-supervisor-game-frame id="game" style="width:20px;height:20px;border:0" src="about:blank"></iframe>
<script>
function ping(kind, value) {
  fetch('/supervisor-event?kind=' + encodeURIComponent(kind) + '&value=' + encodeURIComponent(value || ''));
}
function mountCurrencyOpen() {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.setAttribute('data-supervisor-currency-open', '');
  btn.textContent = 'currency';
  btn.onclick = () => { document.getElementById('currencies').hidden = false; };
  document.getElementById('currency-slot').appendChild(btn);
}
const currencyDelay = %d;
if (currencyDelay > 0) {
  setTimeout(mountCurrencyOpen, currencyDelay);
} else {
  mountCurrencyOpen();
}
document.querySelectorAll('[data-supervisor-currency]').forEach((b) => {
  b.addEventListener('click', () => ping('currency', (b.textContent || '').trim()));
});
const block = %s;
const delay = %d;
const liveShell = %s;
const configErr = %s;
const aviaportFrame = %s;
const luckyJetMode = %s;
const demoModalDelay = %d;
const repeatDemoModal = %s;
let demoModalShows = 0;
function showDemoModal() {
  document.getElementById('demo-modal').hidden = false;
  demoModalShows++;
}
function reveal() {
  if (block) return;
  const frame = document.getElementById('game');
  const src = new URL(location.href);
  frame.style.width = '640px';
  frame.style.height = '480px';
  if (configErr) {
    src.searchParams.set('frame', 'configerr');
    src.searchParams.set('marker', 'spribelaunch.com/aviator');
  } else if (luckyJetMode) {
    src.searchParams.set('frame', 'luckyjet');
  } else if (aviaportFrame) {
    src.searchParams.set('frame', 'aviaport');
  } else if (liveShell) {
    src.searchParams.set('frame', 'live');
  } else {
    src.searchParams.set('frame', '1');
    src.searchParams.set('marker', 'spribelaunch.com/aviator');
  }
  setTimeout(() => { frame.src = src.toString(); }, delay);
}
document.querySelector('[data-supervisor-play]').onclick = () => { ping('play', ''); reveal(); };
document.querySelector('[data-supervisor-demo]').onclick = () => {
  ping('demo', '');
  reveal();
  setTimeout(showDemoModal, demoModalDelay);
};
document.querySelector('[data-testid="game-demo-mode-modal-stay-in-demo-button"]').onclick = () => {
  document.getElementById('demo-modal').hidden = true;
  ping('demo-stay', '');
  if (repeatDemoModal && demoModalShows < 2) {
    setTimeout(showDemoModal, demoModalDelay);
  }
};
</script>
</body></html>`, color, body, currencyDelay, block, delay, liveShell, configErr, aviaportStr, luckyJetStr, demoModalDelay, repeatDemo)
}

func (s *standIn) hitsCopy() []standInHit {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]standInHit, len(s.hits))
	copy(out, s.hits)
	return out
}

func (s *standIn) pathsCopy() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.paths))
	copy(out, s.paths)
	return out
}

func (s *standIn) eventsCopy() []standInEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]standInEvent, len(s.events))
	copy(out, s.events)
	return out
}

func cookiePresent(header, name, value string) bool {
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == name+"="+value {
			return true
		}
	}
	return false
}

type standInBetPaneConfig struct {
	noBet             bool
	rejectAutoCashout bool
	rejectBetAmount   bool
	betDefault        string
	minBet            float64
	maxBet            float64
	betCommaDecimal   bool
}

// betControlHTML matches internal/worker/scripts/setting-autocashout.js and setting-bet-amount.js selectors.
func betControlHTML(noBet, breakPane bool) string {
	return betControlHTMLWithReject(noBet, breakPane, false)
}

func betControlHTMLWithReject(noBet, _ bool, rejectAutoCashout bool) string {
	return betControlHTMLWithConfig(standInBetPaneConfig{
		noBet:             noBet,
		rejectAutoCashout: rejectAutoCashout,
	})
}

func betControlHTMLWithConfig(cfg standInBetPaneConfig) string {
	disabled := ""
	if cfg.noBet {
		disabled = " disabled"
	}
	rejectJS := ""
	if cfg.rejectAutoCashout {
		rejectJS = "this.value = '';"
	}
	betDefault := cfg.betDefault
	if betDefault == "" {
		betDefault = "1.00"
	}
	rejectBetJS := "false"
	if cfg.rejectBetAmount {
		rejectBetJS = "true"
	}
	commaJS := "false"
	if cfg.betCommaDecimal {
		commaJS = "true"
	}
	return fmt.Sprintf(`<div class="controls"><app-bet-control>
<div class="navigation-switcher"><button type="button">Manual</button><button type="button" id="auto-tab">Auto</button></div>
<div class="second-row d-none" id="auto-row"></div>
<div class="cashout-block"><div class="cash-out-switcher"><app-ui-switcher><div class="off" id="cash-sw"></div></app-ui-switcher></div></div>
<div class="cashout-spinner"><app-spinner><div class="input"><input id="cash-in" /></div></app-spinner></div>
<div class="spinner big"><app-spinner><div class="input"><input id="bet-in" value="%s" /></div></app-spinner></div>
<button class="btn btn-success bet" type="button"%s>Bet</button>
</app-bet-control></div>
<script>
function ping(kind, value) {
  fetch('/supervisor-event?kind=' + encodeURIComponent(kind) + '&value=' + encodeURIComponent(value || ''));
}
document.getElementById('auto-tab').addEventListener('click', () => {
  document.getElementById('auto-row').classList.remove('d-none');
});
document.getElementById('cash-sw').addEventListener('click', function () {
  this.classList.remove('off');
});
document.getElementById('cash-in').addEventListener('input', function () {
  %s
  const row = document.getElementById('auto-row');
  const sw = document.getElementById('cash-sw');
  const automatic = row && !row.classList.contains('d-none') ? '1' : '0';
  const swState = sw && !sw.classList.contains('off') ? 'on' : 'off';
  ping('autocashout-pane', 'automatic=' + automatic + ';switch=' + swState + ';multiplier=' + (this.value || ''));
  ping('autocashout', this.value);
});
(function () {
  const betIn = document.getElementById('bet-in');
  const rejectBet = %s;
  const minBet = %g;
  const maxBet = %g;
  const useComma = %s;
  function settleBet() {
    if (rejectBet) {
      betIn.value = '';
      ping('bet-amount', betIn.value);
      return;
    }
    let v = parseFloat(String(betIn.value || '').trim().replace(',', '.'));
    if (!Number.isFinite(v)) {
      ping('bet-amount', betIn.value);
      return;
    }
    if (minBet > 0 && v < minBet) v = minBet;
    if (maxBet > 0 && v > maxBet) v = maxBet;
    let out = v.toFixed(2);
    if (useComma) out = out.replace('.', ',');
    betIn.value = out;
    ping('bet-amount', betIn.value);
  }
  betIn.addEventListener('blur', settleBet);
})();
document.querySelector('.btn.btn-success.bet').addEventListener('click', () => ping('bet-placed', '1'));
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-pane-state');
    const st = await r.text();
    if (st === 'break') {
      document.getElementById('cash-sw').classList.add('off');
      document.getElementById('cash-in').value = '';
    } else if (st === 'break-bet') {
      document.getElementById('bet-in').value = '999.00';
    }
  } catch (e) {}
}, 300);
</script>`, html.EscapeString(betDefault), disabled, rejectJS, rejectBetJS, cfg.minBet, cfg.maxBet, commaJS)
}

func writeSession(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitEntry(t *testing.T, regPath, id, want string) registry.Instance {
	t.Helper()
	deadline := time.Now().Add(70 * time.Second)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		found := false
		for _, inst := range doc.Instances {
			if inst.ID != id {
				continue
			}
			found = true
			if inst.Entry == want {
				return inst
			}
		}
		if !found && want != "" {
			t.Fatalf("instance %s left the registry before entry %s\nlog:\n%s", id, want, debugLog(t, regPath, id))
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s did not reach entry %s", id, want)
	return registry.Instance{}
}

func debugLog(t *testing.T, regPath, id string) string {
	t.Helper()
	// Registry lives at <state>/supervisor/instances.json.
	logPath := filepath.Join(filepath.Dir(regPath), "logs", id+".log")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return err.Error()
	}
	return string(raw)
}

func waitGone(t *testing.T, regPath, id string) {
	t.Helper()
	waitGoneWithin(t, regPath, id, 70*time.Second)
}

func waitGoneWithin(t *testing.T, regPath, id string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		doc := readDoc(t, regPath)
		present := false
		for _, inst := range doc.Instances {
			if inst.ID == id {
				present = true
			}
		}
		if !present {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("instance %s still in registry", id)
}

func assertStatusRunning(t *testing.T, bin string, env []string, id string) {
	t.Helper()
	out := runStatusOnce(t, bin, env)
	if !strings.Contains(out, id) || !strings.Contains(out, "running") {
		t.Fatalf("status missing running %s: %s", id, out)
	}
}

func assertStatusGone(t *testing.T, bin string, env []string, id string) {
	t.Helper()
	out := runStatusOnce(t, bin, env)
	if strings.Contains(out, id) {
		t.Fatalf("status still lists %s: %s", id, out)
	}
}

func profilesDir(env []string) string {
	for _, item := range env {
		if strings.HasPrefix(item, "XDG_DATA_HOME=") {
			return filepath.Join(strings.TrimPrefix(item, "XDG_DATA_HOME="), "supervisor", "profiles")
		}
	}
	return ""
}

func payoutsHTML(scores []string, blockDelayMS, pillDelayMS int) string {
	var b strings.Builder
	switch {
	case blockDelayMS <= 0 && pillDelayMS <= 0:
		b.WriteString(`<div class="payouts-block">`)
		for _, score := range scores {
			b.WriteString(`<div class="payout">`)
			b.WriteString(html.EscapeString(score))
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div>`)
	case pillDelayMS <= 0:
		raw, _ := json.Marshal(scores)
		fmt.Fprintf(&b, `<script>
setTimeout(function() {
  const scores = %s;
  const block = document.createElement('div');
  block.className = 'payouts-block';
  for (const s of scores) {
    const d = document.createElement('div');
    d.className = 'payout';
    d.textContent = s;
    block.appendChild(d);
  }
  document.body.appendChild(block);
}, %d);
</script>`, raw, blockDelayMS)
	default:
		raw, _ := json.Marshal(scores)
		fmt.Fprintf(&b, `<script>
window.__supervisorHydrated = false;
setTimeout(function() {
  const block = document.createElement('div');
  block.className = 'payouts-block';
  document.body.appendChild(block);
}, %d);
setTimeout(function() {
  const scores = %s;
  const block = document.querySelector('.payouts-block');
  if (!block) return;
  block.replaceChildren(...scores.map((s) => {
    const d = document.createElement('div');
    d.className = 'payout';
    d.textContent = s;
    return d;
  }));
  window.__supervisorHydrated = true;
}, %d);
</script>`, blockDelayMS, raw, blockDelayMS+pillDelayMS)
	}
	b.WriteString(`<script>
async function supervisorSyncHistory(){
  if (window.__supervisorHydrated === false) return;
  try {
    const r = await fetch('/supervisor-history');
    const scores = await r.json();
    const block = document.querySelector('.payouts-block');
    if (!block || !Array.isArray(scores)) return;
    const cur = [...block.querySelectorAll('.payout')].map((e) => (e.textContent || '').trim());
    if (cur.join('\n') === scores.join('\n')) return;
    block.replaceChildren(...scores.map((s) => {
      const d = document.createElement('div');
      d.className = 'payout';
      d.textContent = s;
      return d;
    }));
  } catch (e) {}
}
setInterval(supervisorSyncHistory, 300);
</script>`)
	return b.String()
}

func historyJSON(scores []string) string {
	if scores == nil {
		scores = []string{}
	}
	raw, err := json.Marshal(scores)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func (s *standIn) setHistory(scores []string) {
	s.mu.Lock()
	s.history = append([]string(nil), scores...)
	s.mu.Unlock()
}

func (s *standIn) setVisibleCap(n int) {
	s.mu.Lock()
	s.visibleCap = n
	s.mu.Unlock()
}

func (s *standIn) appendHistory(score string) {
	s.mu.Lock()
	s.history = append(s.history, score)
	s.mu.Unlock()
}

// advanceStandInRounds appends n completed multipliers below 2.00x.
func advanceStandInRounds(t *testing.T, page *standIn, n int) {
	t.Helper()
	if n < 1 {
		t.Fatalf("advanceStandInRounds: n=%d", n)
	}
	for i := 0; i < n; i++ {
		page.appendHistory(fmt.Sprintf("1.%02dx", i+1))
	}
}

func splitBalanceParts(bal string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(bal), ".", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	if parts[0] != "" {
		return parts[0], "00"
	}
	return "0", "00"
}

func luckyJetFrameHTML(bal, cur string, history []string, delayMS, pillMS int, cfg standInBetPaneConfig, initialChecked bool) string {
	betDefault := cfg.betDefault
	if betDefault == "" {
		betDefault = "1"
	}
	checkedAttr := ""
	if initialChecked {
		checkedAttr = " checked"
	}
	rejectJS := "false"
	if cfg.rejectAutoCashout {
		rejectJS = "true"
	}
	rejectBetJS := "false"
	if cfg.rejectBetAmount {
		rejectBetJS = "true"
	}
	commaJS := "false"
	if cfg.betCommaDecimal {
		commaJS = "true"
	}
	balBlock := ""
	if bal != "" || cur != "" {
		intPart, decPart := splitBalanceParts(bal)
		curSpan := ""
		if cur != "" {
			curSpan = fmt.Sprintf(`<span id="lj-bal-cur">%s</span>`, html.EscapeString(cur))
		}
		balBlock = fmt.Sprintf(`<div class="lj-header"><span data-balance><span id="lj-bal-int">%s</span><span>.</span><span id="lj-bal-dec">%s</span>%s</span></div>
<script>
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-balance');
    const d = await r.json();
    const raw = String(d.balance || '').trim();
    const intEl = document.getElementById('lj-bal-int');
    const decEl = document.getElementById('lj-bal-dec');
    const curEl = document.getElementById('lj-bal-cur');
    if (!raw) {
      if (intEl) intEl.textContent = '';
      if (decEl) decEl.textContent = '';
    } else {
      const parts = raw.split('.');
      if (intEl) intEl.textContent = parts[0] || '0';
      if (decEl) decEl.textContent = parts[1] || '00';
    }
    if (curEl) curEl.textContent = d.currency || '';
  } catch (e) {}
}, 150);
</script>`, html.EscapeString(intPart), html.EscapeString(decPart), curSpan)
	}

	var b strings.Builder
	b.WriteString("<!doctype html><html><body>")
	b.WriteString(balBlock)
	b.WriteString(`<div data-history-strip id="lj-history">`)
	if delayMS <= 0 && pillMS <= 0 {
		for _, s := range history {
			b.WriteString(`<div>`)
			b.WriteString(html.EscapeString(s))
			b.WriteString(`</div>`)
		}
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `
<div data-slot-id="0" style="width:240px;height:120px">
  <label data-bet-toggle="autoCashOut"><input id="lj-ac-check" type="checkbox"%s></label>
  <div data-bet-auto-cash-out><input id="lj-ac-in" type="text" value=""></div>
  <div data-bet-amount-controller><div data-bet-amount><input id="lj-bet-in" type="text" value="%s"></div></div>
  <button data-bet-button id="lj-bet-btn" type="button">BET</button>
</div>
<div data-slot-id="1" style="width:240px;height:120px">
  <label data-bet-toggle="autoCashOut"><input id="lj-ac-check-2" type="checkbox"></label>
  <div data-bet-auto-cash-out><input id="lj-ac-in-2" type="text" value=""></div>
  <div data-bet-amount-controller><div data-bet-amount><input id="lj-bet-in-2" type="text" value="1"></div></div>
  <button data-bet-button id="lj-bet-btn-2" type="button">BET</button>
</div>
<script>
const ljHistoryEl = document.getElementById('lj-history');
const ljInitial = %s;
let ljLastJSON = JSON.stringify(ljHistoryEl.children.length ? ljInitial : []);
function ljRenderHistory(list) {
  const nextJSON = JSON.stringify(list);
  if (nextJSON === ljLastJSON) return;
  ljLastJSON = nextJSON;
  ljHistoryEl.innerHTML = '';
  for (const s of list) {
    const d = document.createElement('div');
    d.textContent = s;
    ljHistoryEl.appendChild(d);
  }
}
if (%d > 0) {
  setTimeout(() => ljRenderHistory(ljInitial), %d);
}
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-history');
    const list = await r.json();
    if (Array.isArray(list) && list.length > 0) ljRenderHistory(list);
  } catch (e) {}
}, 150);

const ljRejectAC = %s;
const ljRejectBet = %s;
const ljMinBet = %v;
const ljMaxBet = %v;
const ljComma = %s;
const ljAcCheck = document.getElementById('lj-ac-check');
const ljAcIn = document.getElementById('lj-ac-in');
const ljBetIn = document.getElementById('lj-bet-in');
const ljBetBtn = document.getElementById('lj-bet-btn');
function ljPing(kind, value) {
  fetch('/supervisor-event?kind=' + encodeURIComponent(kind) + '&value=' + encodeURIComponent(value || ''));
}
function ljReportPane() {
  const sw = ljAcCheck.checked ? 'on' : 'off';
  ljPing('autocashout-pane', 'automatic=1;switch=' + sw + ';multiplier=' + (ljAcIn.value || ''));
}
ljAcCheck.addEventListener('change', ljReportPane);
ljAcIn.addEventListener('change', () => {
  if (ljRejectAC) { ljAcIn.value = '1.01'; }
  ljReportPane();
});
ljBetIn.addEventListener('change', () => {
  if (ljRejectBet) {
    ljBetIn.value = '1.00';
  } else {
    const parsed = parseFloat(String(ljBetIn.value || '').replace(',', '.'));
    if (Number.isFinite(parsed)) {
      if (ljMinBet > 0 && parsed < ljMinBet) {
        ljBetIn.value = ljMinBet.toFixed(2);
      } else if (ljMaxBet > 0 && parsed > ljMaxBet) {
        ljBetIn.value = ljMaxBet.toFixed(2);
      } else if (ljComma) {
        ljBetIn.value = parsed.toFixed(2).replace('.', ',');
      }
    }
  }
  ljPing('bet-amount', ljBetIn.value || '');
});
ljBetBtn.addEventListener('click', () => {
  ljPing('bet', '1');
});
for (const [el, ev] of [
  [document.getElementById('lj-ac-check-2'), 'change'],
  [document.getElementById('lj-ac-in-2'), 'input'],
  [document.getElementById('lj-bet-in-2'), 'input'],
  [document.getElementById('lj-bet-btn-2'), 'click'],
]) {
  if (el) el.addEventListener(ev, () => ljPing('slot1-touched', '1'));
}
setInterval(async () => {
  try {
    const r = await fetch('/supervisor-pane-state');
    const st = (await r.text()).trim();
    if (st === 'break') {
      ljAcCheck.checked = false;
    } else if (st === 'break-bet') {
      ljBetIn.value = '999.00';
    }
  } catch (e) {}
}, 300);
</script></body></html>`, checkedAttr, html.EscapeString(betDefault), historyJSON(history), delayMS+pillMS, delayMS+pillMS, rejectJS, rejectBetJS, cfg.minBet, cfg.maxBet, commaJS)
	return b.String()
}
