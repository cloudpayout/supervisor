package unit

import (
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/cli"
	"github.com/cloudpayout/supervisor/internal/registry"
)

func TestFormatSessionInfoBlank(t *testing.T) {
	got := cli.FormatSessionInfo(registry.Instance{
		CreatedAt: time.Date(2026, 11, 26, 9, 15, 45, 0, time.UTC),
	}, "")
	want := "casino: null\ngame: null\nstrategy: null\ndate: 2026-11-26 09:15\nstate: null\nbalance: null\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatSessionInfoOnewin(t *testing.T) {
	for _, st := range []string{"waiting", "careful", "betting"} {
		got := cli.FormatSessionInfo(registry.Instance{
			Casino:        "onewin",
			Strategy:      "fivelow",
			ActivityState: st,
			CreatedAt:     time.Date(2026, 11, 26, 16, 5, 59, 0, time.FixedZone("X", -7*3600)),
		}, "  150.25 \n USD ")
		if !strings.Contains(got, "casino: onewin\n") || !strings.Contains(got, "game: aviator\n") || !strings.Contains(got, "strategy: fivelow\n") {
			t.Fatalf("fields: %q", got)
		}
		// 16:05 UTC-7 is 23:05 UTC.
		if !strings.Contains(got, "date: 2026-11-26 23:05\n") {
			t.Fatalf("date: %q", got)
		}
		if !strings.Contains(got, "state: "+st+"\n") {
			t.Fatalf("state %s: %q", st, got)
		}
		if !strings.HasSuffix(got, "balance: 150.25 USD\n") {
			t.Fatalf("balance %s: %q", st, got)
		}
	}
}

func TestFormatSessionInfoZeroBalance(t *testing.T) {
	got := cli.FormatSessionInfo(registry.Instance{
		Casino:    "onewin",
		Strategy:  "threelow",
		CreatedAt: time.Date(2026, 12, 12, 18, 30, 0, 0, time.UTC),
	}, "0.00 USD")
	want := "casino: onewin\ngame: aviator\nstrategy: threelow\ndate: 2026-12-12 18:30\nstate: null\nbalance: 0.00 USD\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatSessionInfoLuckyJet(t *testing.T) {
	got := cli.FormatSessionInfo(registry.Instance{
		Casino:        "onewin",
		Game:          "luckyjet",
		Strategy:      "threelow",
		ActivityState: "careful",
		CreatedAt:     time.Date(2026, 12, 13, 23, 15, 0, 0, time.UTC),
	}, "32.02")
	want := "casino: onewin\ngame: luckyjet\nstrategy: threelow\ndate: 2026-12-13 23:15\nstate: careful\nbalance: 32.02\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
