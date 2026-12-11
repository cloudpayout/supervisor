package worker

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
)

func TestPickPreferredGameFrameSkipsAviaportWhenNextPresent(t *testing.T) {
	frames := []*cdp.Frame{
		{ID: "port", URL: "https://aviaport.spribegaming.com/aviator"},
		{ID: "shell", URL: "https://1win.com/es-MX/casino/play/v_spribe:aviator"},
		{ID: "next", URL: "https://aviator-next.spribegaming114.click/?currency=MXN"},
	}
	got := pickPreferredGameFrame(frames, autocashoutGameFrameURL)
	if got == nil || got.ID != "next" {
		t.Fatalf("pick=%v", got)
	}
}

func TestPickPreferredGameFrameKeepsAviaportAlone(t *testing.T) {
	frames := []*cdp.Frame{
		{ID: "port", URL: "https://aviaport.spribegaming.com/aviator"},
		nil,
	}
	got := pickPreferredGameFrame(frames, aviatorTargetURL)
	if got == nil || got.ID != "port" {
		t.Fatalf("pick=%v", got)
	}
}

func TestPickPreferredGameFrameStandInMarker(t *testing.T) {
	frames := []*cdp.Frame{
		{ID: "live", URL: "http://127.0.0.1:9/frame?frame=live"},
	}
	if got := pickPreferredGameFrame(frames, aviatorTargetURL); got != nil {
		t.Fatalf("scores filter should ignore stand-in marker, got %s", got.URL)
	}
	got := pickPreferredGameFrame(frames, autocashoutGameFrameURL)
	if got == nil || got.ID != "live" {
		t.Fatalf("pick=%v", got)
	}
}

func TestSortTargetsByAviatorPriority(t *testing.T) {
	infos := []*target.Info{
		{URL: "https://aviaport.spribegaming.com/aviator"},
		nil,
		{URL: "https://aviator-next.example/"},
		{URL: "https://other.spribegaming.com/aviator"},
	}
	sortTargetsByAviatorPriority(infos)
	if infos[0] == nil || !strings.Contains(infos[0].URL, "aviator-next") {
		t.Fatalf("first=%v", infos[0])
	}
	if infos[1] == nil || !strings.Contains(infos[1].URL, "aviaport.") {
		t.Fatalf("second=%v", infos[1])
	}
	if infos[2] == nil || !strings.Contains(infos[2].URL, "other.spribegaming") {
		t.Fatalf("third=%v", infos[2])
	}
	if infos[3] != nil {
		t.Fatalf("nil should sort last, got %v", infos[3])
	}
}

func TestMatchTargetForFrameURL(t *testing.T) {
	infos := []*target.Info{
		{TargetID: "abc", URL: "https://Aviator-Next.Example/path"},
		nil,
	}
	id, ok := matchTargetForFrameURL(infos, "https://aviator-next.example/path?x=1")
	if !ok || id != "abc" {
		t.Fatalf("id=%q ok=%v", id, ok)
	}
	if _, ok := matchTargetForFrameURL(infos, ""); ok {
		t.Fatal("empty url matched")
	}
}

func TestAviatorNextCDPTargetURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", false},
		{"https://aviaport.spribegaming.com/aviator", false},
		{"https://aviator-next.spribegaming.com/", true},
		{"https://aviator-next.spribegaming114.click/", true},
		{"https://aviator-next.spribegaming115.click/?currency=MXN", true},
		{"https://aviator-next.example/", false},
	}
	for _, tc := range cases {
		if got := aviatorNextCDPTargetURL(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestPickFirstAviatorNextCDPTarget(t *testing.T) {
	infos := []*target.Info{
		{TargetID: "port", Type: "page", URL: "https://aviaport.spribegaming.com/aviator"},
		{TargetID: "next115", Type: "page", URL: "https://aviator-next.spribegaming115.click/"},
		{TargetID: "next114", Type: "page", URL: "https://aviator-next.spribegaming114.click/"},
		{TargetID: "sw", Type: "service_worker", URL: "https://aviator-next.spribegaming114.click/sw.js"},
	}
	got := pickFirstAviatorNextCDPTarget(infos)
	if got == nil || got.TargetID != "next115" {
		t.Fatalf("pick=%v", got)
	}
	if pickFirstAviatorNextCDPTarget(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestDecodeEvaluateValue(t *testing.T) {
	if got := decodeEvaluateValue([]byte(`"1.21x"`)); got != "1.21x" {
		t.Fatalf("quoted=%q", got)
	}
	if got := decodeEvaluateValue([]byte(`["1.21x"]`)); got != `["1.21x"]` {
		t.Fatalf("array=%q", got)
	}
}
