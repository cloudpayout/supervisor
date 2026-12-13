package worker

import "testing"

func TestAviatorTargetURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", false},
		{"about:blank", false},
		{"https://aviaport.spribegaming.com/aviator?currency=MXN", true},
		{"https://aviator-next.spribegaming114.click/?currency=MXN", true},
		{"https://aviator-demo.spribegaming.com/?currency=MXN", true},
		{"https://launch.spribelaunch.com/aviator/foo", true},
		{"https://1win.com/resources/game/aviator.html", true},
		{"https://1win.com/es-MX/casino/play/v_spribe:aviator", false},
		{"https://www.brazino777.mx/game/aviator", false},
		{"https://www.brazino777.mx/", false},
	}
	for _, tc := range cases {
		if got := aviatorTargetURL(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestAviatorTargetPriority(t *testing.T) {
	next := "https://aviator-next.spribegaming114.click/"
	demo := "https://aviator-demo.spribegaming.com/"
	port := "https://aviaport.spribegaming.com/aviator"
	if aviatorTargetPriority(port) <= aviatorTargetPriority(next) {
		t.Fatalf("aviaport %d should rank after aviator-next %d", aviatorTargetPriority(port), aviatorTargetPriority(next))
	}
	if aviatorTargetPriority(port) <= aviatorTargetPriority(demo) {
		t.Fatalf("aviaport %d should rank after aviator-demo %d", aviatorTargetPriority(port), aviatorTargetPriority(demo))
	}
}