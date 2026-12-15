package unit

import (
	"bytes"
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
		"game": "aviator",
		"disable_betting": false,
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
	if prefsFull.Game != "aviator" || prefsFull.DisableBetting || prefsFull.AutoCashout != 2.35 || prefsFull.Strategy != "fivelow" || prefsFull.BetAmount != 5 {
		t.Fatalf("prefs %+v", prefsFull)
	}

	// Valid disable_betting: true across onewin (aviator, luckyjet, demo) and brazino (aviator).
	for _, tc := range []struct {
		name   string
		body   string
		casino string
		game   string
		demo   bool
	}{
		{"onewin_aviator_true", `{"casino":"onewin","game":"aviator","disable_betting":true,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`, "onewin", "aviator", false},
		{"onewin_aviator_demo_true", `{"casino":"onewin","game":"aviator","disable_betting":true,"demo":true,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`, "onewin", "aviator", true},
		{"onewin_luckyjet_true", `{"casino":"onewin","game":"luckyjet","disable_betting":true,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`, "onewin", "luckyjet", false},
		{"brazino_aviator_true", `{"casino":"brazino","game":"aviator","disable_betting":true,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`, "brazino", "aviator", false},
	} {
		cid, _, p, err := session.Parse(write(tc.name+".json", tc.body), now)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if cid != tc.casino || p.Game != tc.game || !p.DisableBetting || p.Demo != tc.demo {
			t.Fatalf("%s: got casino=%q prefs=%+v", tc.name, cid, p)
		}
	}

	// Mandatory disable_betting parse failures (missing, null, non-boolean) with zero secret leakage.
	for _, tc := range []struct {
		name    string
		body    string
		wantErr string
	}{
		{"onewin_missing_disable_betting", `{"casino":"onewin","game":"aviator","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting is required"},
		{"brazino_missing_disable_betting", `{"casino":"brazino","game":"aviator","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting is required"},
		{"null_disable_betting", `{"casino":"onewin","game":"aviator","disable_betting":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting is required"},
		{"string_true_disable_betting", `{"casino":"onewin","game":"aviator","disable_betting":"true","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
		{"string_false_disable_betting", `{"casino":"onewin","game":"aviator","disable_betting":"false","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
		{"int_zero_disable_betting", `{"casino":"onewin","game":"aviator","disable_betting":0,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
		{"int_one_disable_betting", `{"casino":"onewin","game":"aviator","disable_betting":1,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
		{"array_disable_betting", `{"casino":"brazino","game":"aviator","disable_betting":[],"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
		{"object_disable_betting", `{"casino":"brazino","game":"aviator","disable_betting":{},"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`, "disable_betting must be a boolean"},
	} {
		_, _, _, err := session.Parse(write(tc.name+".json", tc.body), now)
		if err == nil {
			t.Fatalf("%s unexpectedly accepted", tc.name)
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: got %v, want %q", tc.name, err, tc.wantErr)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s leaked secret: %v", tc.name, err)
		}
	}

	_, aged, _, err := session.Parse(write("age.json", `{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":1.21,"strategy":"fivelow","bet_amount":10.5},"cookies":[{"name":"a","value":"b","maxAge":90}]}`), now)
	if err != nil {
		t.Fatal(err)
	}
	wantAge := now.Add(90 * time.Second)
	if aged[0].Expires == nil || !aged[0].Expires.Equal(wantAge) {
		t.Fatalf("maxAge expiry %+v", aged[0].Expires)
	}

	_, two, twoPrefs, err := session.Parse(write("two.json", `{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":10.25,"strategy":"fivelow","bet_amount":25.75},"cookies":[{"name":"a","value":"b"},{"name":"c","value":"d"}]}`), now)
	if err != nil || len(two) != 2 || twoPrefs.BetAmount != 25.75 {
		t.Fatalf("%v %+v %+v", err, two, twoPrefs)
	}

	brazinoID, _, brazinoPrefs, err := session.Parse(write("brazino.json", `{"casino":"brazino","game":"aviator","disable_betting":false,"data":{"auto_cashout":2.35,"strategy":"fivelow","bet_amount":12.5},"cookies":[{"name":"a","value":"b"}]}`), now)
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
		{"brazino demo true", `{"casino":"brazino","game":"aviator","disable_betting":false,"demo":true,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino demo false", `{"casino":"brazino","game":"aviator","disable_betting":false,"demo":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino demo null", `{"casino":"brazino","game":"aviator","disable_betting":false,"demo":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino locale", `{"casino":"brazino","game":"aviator","disable_betting":false,"locale":"es-MX","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino locale null", `{"casino":"brazino","game":"aviator","disable_betting":false,"locale":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino currency", `{"casino":"brazino","game":"aviator","disable_betting":false,"currency":"MXN","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
		{"brazino currency null", `{"casino":"brazino","game":"aviator","disable_betting":false,"currency":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"b"}]}`},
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
		"game":"aviator",
		"disable_betting":false,
		"currency":"MXN",
		"demo":true,
		"locale":"es-MX",
		"data":{"auto_cashout":1.21,"strategy":"fivelow","bet_amount":5},
		"cookies":[{"name":"a","value":"b"}]
	}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Game != "aviator" || prefs.Currency != "MXN" || !prefs.Demo || prefs.Locale != "es-MX" || prefs.AutoCashout != 1.21 || prefs.Strategy != "fivelow" || prefs.BetAmount != 5 {
		t.Fatalf("%+v", prefs)
	}
	_, _, defaults, err := session.Parse(write("defaults.json", `{"casino":"onewin","game":"aviator","disable_betting":false,"data":{"auto_cashout":0,"strategy":"fivelow","bet_amount":2},"cookies":[{"name":"a","value":"b"}]}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Currency != "" || defaults.Demo || defaults.Locale != "" || defaults.AutoCashout != 0 || defaults.BetAmount != 2 {
		t.Fatalf("defaults %+v", defaults)
	}

	// Lucky Jet valid parsing and game-selection validation (032).
	ljID, _, ljPrefs, err := session.Parse(write("luckyjet.json", `{
		"casino":"onewin",
		"game":"luckyjet",
		"disable_betting":false,
		"locale":"es-MX",
		"currency":"MXN",
		"demo":true,
		"data":{"auto_cashout":2.5,"strategy":"fivelow","bet_amount":10},
		"cookies":[{"name":"a","value":"b"}]
	}`), now)
	if err != nil {
		t.Fatalf("luckyjet parse: %v", err)
	}
	if ljID != "onewin" || ljPrefs.Game != "luckyjet" || ljPrefs.Locale != "es-MX" || ljPrefs.Currency != "MXN" || !ljPrefs.Demo || ljPrefs.AutoCashout != 2.5 || ljPrefs.Strategy != "fivelow" || ljPrefs.BetAmount != 10 {
		t.Fatalf("luckyjet prefs: %+v", ljPrefs)
	}

	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing game", `{"casino":"onewin","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"null game", `{"casino":"onewin","game":null,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"empty game", `{"casino":"onewin","game":"","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"mixed case game", `{"casino":"onewin","game":"LuckyJet","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"hyphen game", `{"casino":"onewin","game":"lucky-jet","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"underscore game", `{"casino":"onewin","game":"lucky_jet","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"digit game", `{"casino":"onewin","game":"luckyjet1","data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"brazino luckyjet", `{"casino":"brazino","game":"luckyjet","disable_betting":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"onewin unknown game", `{"casino":"onewin","game":"spaceman","disable_betting":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"luckyjet missing data", `{"casino":"onewin","game":"luckyjet","disable_betting":false,"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"luckyjet missing bet_amount", `{"casino":"onewin","game":"luckyjet","disable_betting":false,"data":{"auto_cashout":2,"strategy":"fivelow"},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
		{"luckyjet extra data key", `{"casino":"onewin","game":"luckyjet","disable_betting":false,"data":{"auto_cashout":2,"strategy":"fivelow","bet_amount":5,"pane":1},"cookies":[{"name":"a","value":"` + secret + `"}]}`},
	} {
		if _, _, _, err := session.Parse(write(tc.name+".json", tc.body), now); err == nil {
			t.Fatalf("%s unexpectedly accepted", tc.name)
		} else if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s leaked secret: %v", tc.name, err)
		}
	}
}

func TestSessionSnapshotRoundTripAndValidation(t *testing.T) {
	secret := "snapshot-secret-cookie-value"
	exp := time.Date(2027, 2, 3, 4, 5, 6, 0, time.UTC)
	snap := session.Snapshot{
		HasSession: true,
		Casino:     "onewin",
		Game:       "aviator",
		Cookies: []session.Cookie{
			{Name: "auth", Value: secret, Domain: "127.0.0.1", Path: "/", Expires: &exp, Secure: true, HTTPOnly: true, SameSite: "Lax"},
		},
		Prefs: session.PlayPreferences{
			Game:           "aviator",
			DisableBetting: true,
			Currency:       "USD",
			Demo:           true,
			Locale:         "en",
			AutoCashout:    2.15,
			Strategy:       "fivelow",
			BetAmount:      5,
		},
		PageOverride: "http://127.0.0.1:9999/",
	}

	raw, err := session.EncodeSnapshot(snap)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := session.DecodeSnapshot(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.HasSession || got.Casino != "onewin" || len(got.Cookies) != 1 || got.Cookies[0].Value != secret {
		t.Fatalf("unexpected decoded snapshot: %+v", got)
	}
	if !got.Prefs.DisableBetting || got.Prefs.Strategy != "fivelow" || got.Prefs.AutoCashout != 2.15 || got.PageOverride != "http://127.0.0.1:9999/" {
		t.Fatalf("unexpected prefs/override: %+v", got)
	}
	for _, tc := range []struct {
		casino         string
		game           string
		disableBetting bool
	}{
		{"onewin", "aviator", false},
		{"onewin", "aviator", true},
		{"onewin", "luckyjet", false},
		{"onewin", "luckyjet", true},
		{"brazino", "aviator", false},
		{"brazino", "aviator", true},
	} {
		s := session.Snapshot{
			HasSession: true,
			Casino:     tc.casino,
			Game:       tc.game,
			Cookies:    []session.Cookie{{Name: "auth", Value: secret, Domain: "127.0.0.1", Path: "/"}},
			Prefs: session.PlayPreferences{
				Game:           tc.game,
				DisableBetting: tc.disableBetting,
				AutoCashout:    2.0,
				Strategy:       "fivelow",
				BetAmount:      5,
			},
		}
		b, err := session.EncodeSnapshot(s)
		if err != nil {
			t.Fatalf("%s/%s disable=%v encode: %v", tc.casino, tc.game, tc.disableBetting, err)
		}
		dec, err := session.DecodeSnapshot(b)
		if err != nil {
			t.Fatalf("%s/%s disable=%v decode: %v", tc.casino, tc.game, tc.disableBetting, err)
		}
		if dec.Prefs.DisableBetting != tc.disableBetting || dec.Casino != tc.casino || dec.Game != tc.game {
			t.Fatalf("%s/%s disable=%v mismatch: %+v", tc.casino, tc.game, tc.disableBetting, dec)
		}
	}
	secrets := got.CookieSecrets()
	if len(secrets) != 1 || secrets[0] != secret {
		t.Fatalf("CookieSecrets: %v", secrets)
	}

	blankRaw, err := session.EncodeSnapshot(session.Snapshot{HasSession: false})
	if err != nil {
		t.Fatalf("encode blank: %v", err)
	}
	blank, err := session.DecodeSnapshot(blankRaw)
	if err != nil || blank.HasSession || len(blank.CookieSecrets()) != 0 {
		t.Fatalf("unexpected blank snapshot: %+v err=%v", blank, err)
	}

	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"empty", nil},
		{"missing casino", []byte(`{"has_session":true,"cookies":[{"Name":"a","Value":"b"}]}`)},
		{"unknown casino", []byte(`{"has_session":true,"casino":"unknown","cookies":[{"Name":"a","Value":"b"}]}`)},
		{"empty cookies", []byte(`{"has_session":true,"casino":"onewin","cookies":[]}`)},
		{"empty cookie name", []byte(`{"has_session":true,"casino":"onewin","cookies":[{"Name":"","Value":"` + secret + `"}]}`)},
		{"empty cookie value", []byte(`{"has_session":true,"casino":"onewin","cookies":[{"Name":"a","Value":""}]}`)},
		{"missing strategy", []byte(`{"has_session":true,"casino":"onewin","cookies":[{"Name":"a","Value":"b"}],"prefs":{"AutoCashout":2.0}}`)},
		{"unknown strategy", []byte(`{"has_session":true,"casino":"onewin","cookies":[{"Name":"a","Value":"b"}],"prefs":{"AutoCashout":2.0,"Strategy":"missing"}}`)},
		{"unknown field", []byte(`{"has_session":false,"extra":1}`)},
		{"oversize", bytes.Repeat([]byte{' '}, session.MaxSnapshotBytes+1)},
	} {
		if _, err := session.DecodeSnapshot(tc.raw); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		} else if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: error leaked cookie value: %v", tc.name, err)
		}
	}
}
