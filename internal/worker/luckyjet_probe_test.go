package worker

import (
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
)

func TestLuckyJetCDPTargetURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", false},
		{"about:blank", false},
		{"https://1play.gamedev-tech.cc/", true},
		{"https://1play.gamedev-tech.cc/luckyjet?token=abc", true},
		{"HTTPS://1PLAY.GAMEDEV-TECH.CC/game", true},
		{"https://1win.com/casino/play/v_1wingames:luckyjet", false},
		{"https://1win.com/es-MX/casino/play/v_1wingames:luckyjet", false},
		{"https://1play.gamedev-tech.cc.evil.com/", false},
		{"https://aviator-next.spribegaming.com/", false},
		{"http://127.0.0.1:8080/?frame=luckyjet", false},
	}
	for _, tc := range cases {
		if got := luckyJetCDPTargetURL(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestLuckyJetGameFrameURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://1play.gamedev-tech.cc/", true},
		{"https://1win.com/casino/play/v_1wingames:luckyjet", false},
		{"http://127.0.0.1:12345/?frame=luckyjet", true},
		{"http://localhost:12345/?frame=live", true},
		{"http://127.0.0.1:12345/?frame=1", true},
		{"http://127.0.0.1:12345/?frame=aviaport", false},
		{"http://127.0.0.1:12345/", false},
	}
	for _, tc := range cases {
		if got := luckyJetGameFrameURL(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestPickFirstLuckyJetCDPTarget(t *testing.T) {
	infos := []*target.Info{
		{TargetID: "outer", Type: "page", URL: "https://1win.com/es-MX/casino/play/v_1wingames:luckyjet"},
		{TargetID: "sw", Type: "service_worker", URL: "https://1play.gamedev-tech.cc/sw.js"},
		{TargetID: "lj", Type: "iframe", URL: "https://1play.gamedev-tech.cc/?currency=MXN"},
	}
	got := pickFirstLuckyJetCDPTarget(infos)
	if got == nil || got.TargetID != "lj" {
		t.Fatalf("pick=%v", got)
	}
	if pickFirstLuckyJetCDPTarget(nil) != nil {
		t.Fatal("expected nil for empty targets")
	}
}

func TestPickPreferredLuckyJetFrame(t *testing.T) {
	frames := []*cdp.Frame{
		nil,
		{ID: "outer", URL: "https://1win.com/casino/play/v_1wingames:luckyjet"},
		{ID: "standin", URL: "http://127.0.0.1:9999/?frame=luckyjet"},
		{ID: "live", URL: "https://1play.gamedev-tech.cc/"},
	}
	got := pickPreferredLuckyJetFrame(frames)
	if got == nil || got.ID != "live" {
		t.Fatalf("pick=%v", got)
	}

	standinOnly := []*cdp.Frame{
		{ID: "outer", URL: "http://127.0.0.1:9999/"},
		{ID: "standin", URL: "http://127.0.0.1:9999/?frame=luckyjet"},
	}
	got = pickPreferredLuckyJetFrame(standinOnly)
	if got == nil || got.ID != "standin" {
		t.Fatalf("standin pick=%v", got)
	}
}
