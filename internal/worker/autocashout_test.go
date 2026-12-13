package worker

import "testing"

func TestAutocashoutExecURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://aviator-next.spribegaming.com/", true},
		{"https://aviator-next.spribegaming114.click/", true},
		{"https://aviator-next.spribegaming115.click/?currency=MXN", true},
		{"https://aviator-demo.spribegaming.com/", true},
		{"https://aviator-demo.spribegaming114.click/?currency=MXN", true},
		{"https://aviator-demo.spribegaming.com.evil/", false},
		{"https://launch.spribelaunch.com/aviator/foo", false},
		{"https://aviaport.spribegaming.com/aviator", false},
		{"http://127.0.0.1/?frame=1", true},
		{"https://1win.com/resources/game/aviator.html", false},
		{"https://1win.com/es-MX/casino/", false},
	}
	for _, tc := range cases {
		if got := autocashoutExecURL(tc.url); got != tc.want {
			t.Fatalf("exec %q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestAutocashoutCasinoPlayURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://1win.com/es-MX/casino/play/v_spribe:aviator", true},
		{"https://1win.com/sw.kp0hz82z.js", false},
	}
	for _, tc := range cases {
		if got := autocashoutCasinoPlayURL(tc.url); got != tc.want {
			t.Fatalf("play %q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestAutoCashoutStepRetryable(t *testing.T) {
	for _, step := range []string{"no_pane", "no_spinner", "no_input"} {
		if !autoCashoutStepRetryable(step) {
			t.Fatalf("%q should retry", step)
		}
	}
	for _, step := range []string{"invalid_multiplier", "value_mismatch", "input_disabled"} {
		if autoCashoutStepRetryable(step) {
			t.Fatalf("%q should not retry", step)
		}
	}
}
