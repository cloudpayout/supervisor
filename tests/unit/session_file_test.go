package unit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/session"
)

func TestSessionFileRules(t *testing.T) {
	now := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	secret := "runtime-secret-value"

	ok := filepath.Join(dir, "ok.json")
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	_ = ok

	casinoID, got, prefsFull, err := session.Parse(write("full.json", `{
		"casino": "onewin",
		"data": {"auto_cashout": 2.35, "strategy": "fivelow", "bet_amount": 5},
		"cookies": [{
			"name": "session-id",
			"value": "`+secret+`",
			"domain": "127.0.0.1",
			"path": "/",
			"expires": "2026-12-01T00:00:00Z",
			"maxAge": 10,
			"secure": true,
			"httpOnly": true,
			"sameSite": "Lax",
			"partitioned": true
		}]
	}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if casinoID != "onewin" || len(got) != 1 || got[0].Value != secret || got[0].Domain != "127.0.0.1" || got[0].Path != "/" {
		t.Fatalf("%+v", got)
	}
	if !got[0].Secure || !got[0].HTTPOnly || !got[0].Partitioned || got[0].SameSite != "Lax" {
		t.Fatalf("%+v", got[0])
	}
	if got[0].Expires == nil || !got[0].Expires.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expires %+v", got[0].Expires)
	}
	if prefsFull.AutoCashout != 2.35 || prefsFull.Strategy != "fivelow" || prefsFull.BetAmount != 5 {
		t.Fatalf("prefs %+v", prefsFull)
	}

	_, aged, _, err := session.Parse(write("age.json", `{"casino":"onewin","data":{"auto_cashout":1.21,"strategy":"fivelow","bet_amount":10.5},"cookies":[{"name":"a","value":"b","maxAge":90}]}`), now)
	if err != nil {
		t.Fatal(err)
	}
	wantAge := now.Add(90 * time.Second)
	if aged[0].Expires == nil || !aged[0].Expires.Equal(wantAge) {
		t.Fatalf("maxAge expiry %+v", aged[0].Expires)
	}

	_, two, twoPrefs, err := session.Parse(write("two.json", `{"casino":"onewin","data":{"auto_cashout":10.25,"strategy":"fivelow","bet_amount":25.75},"cookies":[{"name":"a","value":"b"},{"name":"c","value":"d"}]}`), now)
	if err != nil || len(two) != 2 || twoPrefs.BetAmount != 25.75 {
		t.Fatalf("%v %+v %+v", err, two, twoPrefs)
	}

	brazinoID, _, brazinoPrefs, err := session.Parse(write("brazino.json", `{"casino":"brazino","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":12.5},"cookies":[{"name":"a","value":"b"}]}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if brazinoID != "brazino" || brazinoPrefs.AutoCashout != 2.35 || brazinoPrefs.Strategy != "fivelow" || brazinoPrefs.BetAmount != 12.5 {
		t.Fatalf("casino %q prefs %+v", brazinoID, brazinoPrefs)
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty", `{"casino":"onewin","cookies":[]}`},
		{"missing casino", `{"cookies":[{"name":"a","value":"b"}]}`},
		{"empty casino", `{"casino":"","cookies":[{"name":"a","value":"b"}]}`},
		{"bad casino", `{"casino":"Onewin","cookies":[{"name":"a","value":"b"}]}`},
		{"url casino", `{"casino":"1win.com","cookies":[{"name":"a","value":"b"}]}`},
		{"unknown casino", `{"casino":"other","cookies":[{"name":"a","value":"b"}]}`},
		{"brazino777 casino", `{"casino":"brazino777","cookies":[{"name":"a","value":"b"}]}`},
		{"unknown field", `{"casino":"onewin","extra":true,"cookies":[{"name":"a","value":"b"}]}`},
		{"blank name", `{"casino":"onewin","cookies":[{"name":"","value":"b"}]}`},
		{"blank value", `{"casino":"onewin","cookies":[{"name":"a","value":""}]}`},
		{"bad expires", `{"casino":"onewin","cookies":[{"name":"a","value":"b","expires":"tomorrow"}]}`},
		{"fractional maxAge", `{"casino":"onewin","cookies":[{"name":"a","value":"b","maxAge":1.5}]}`},
		{"bad sameSite", `{"casino":"onewin","cookies":[{"name":"a","value":"b","sameSite":"Maybe"}]}`},
		{"unknown", `{"casino":"onewin","cookies":[{"name":"a","value":"` + secret + `","extra":true}]}`},
		{"bad currency", `{"casino":"onewin","currency":"mxn","cookies":[{"name":"a","value":"b"}]}`},
		{"bad locale", `{"casino":"onewin","locale":"es/MX","cookies":[{"name":"a","value":"b"}]}`},
		{"missing data", `{"casino":"onewin","data":{"auto_cashout":2},"cookies":[]}`},
		{"missing data object", `{"casino":"onewin","cookies":[{"name":"a","value":"b"}]}`},
		{"missing auto_cashout", `{"casino":"onewin","data":{},"cookies":[{"name":"a","value":"b"}]}`},
		{"negative auto_cashout", `{"casino":"onewin","data":{"auto_cashout":-1},"cookies":[{"name":"a","value":"b"}]}`},
		{"string auto_cashout", `{"casino":"onewin","data":{"auto_cashout":"2.35"},"cookies":[{"name":"a","value":"b"}]}`},
		{"extra data key", `{"casino":"onewin","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5,"pane":1},"cookies":[{"name":"a","value":"b"}]}`},
		{"missing strategy", `{"casino":"onewin","data":{"auto_cashout":2.35,"bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"bad strategy", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"Nope","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"unknown strategy", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"missing","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"onewin missing bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow"},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin null bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":null},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin zero bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":0},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin negative bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":-5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin string bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":"5"},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin bool bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":true},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin object bet_amount", `{"casino":"onewin","data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":{}},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino missing data", `{"casino":"brazino","cookies":[{"name":"a","value":"b"}]}`},
		{"brazino missing auto_cashout", `{"casino":"brazino","data":{"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino missing strategy", `{"casino":"brazino","data":{"auto_cashout":2,"bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino negative auto_cashout", `{"casino":"brazino","data":{"auto_cashout":-1,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino extra data key", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5,"pane":1},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino unknown strategy", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"missing","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino missing bet_amount", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow"},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino null bet_amount", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":null},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino zero bet_amount", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":0},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino negative bet_amount", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":-1.5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino string bet_amount", `{"casino":"brazino","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":"12.50"},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino demo true", `{"casino":"brazino","demo":true,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino demo false", `{"casino":"brazino","demo":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino demo null", `{"casino":"brazino","demo":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino locale", `{"casino":"brazino","locale":"es-MX","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino locale null", `{"casino":"brazino","locale":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino currency", `{"casino":"brazino","currency":"MXN","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino currency null", `{"casino":"brazino","currency":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
	} {
		_, _, _, err := session.Parse(write(tc.name+".json", tc.body), now)
		if err == nil {
			t.Fatalf("%s accepted", tc.name)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s error contains the cookie value: %v", tc.name, err)
		}
		if strings.HasPrefix(tc.name, "brazino demo") || strings.HasPrefix(tc.name, "brazino locale") || strings.HasPrefix(tc.name, "brazino currency") {
			if !strings.Contains(err.Error(), "is not supported for brazino") {
				t.Fatalf("%s expected 'is not supported for brazino', got: %v", tc.name, err)
			}
		}
	}

	_, _, prefs, err := session.Parse(write("prefs.json", `{
		"casino":"onewin",
		"currency":"MXN",
		"demo":true,
		"locale":"es-MX",
		"data":{"auto_cashout":1.21,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"a","value":"b"}]
	}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Currency != "MXN" || !prefs.Demo || prefs.Locale != "es-MX" || prefs.AutoCashout != 1.21 || prefs.Strategy != "fivelow" || prefs.BetAmount != 5 {
		t.Fatalf("%+v", prefs)
	}
	_, _, defaults, err := session.Parse(write("defaults.json", `{"casino":"onewin","data":{"auto_cashout":0,"strategy":"fivelow","bet_amount":2},"cookies":[{"name":"a","value":"b"}]}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Currency != "" || defaults.Demo || defaults.Locale != "" || defaults.AutoCashout != 0 || defaults.BetAmount != 2 {
		t.Fatalf("defaults %+v", defaults)
	}
}
