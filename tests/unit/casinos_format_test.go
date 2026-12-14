package unit

import (
	"strings"
	"testing"

	"github.com/cloudpayout/supervisor/internal/casino"
	"github.com/cloudpayout/supervisor/internal/cli"
)

func TestFormatCasinosCurrentCatalog(t *testing.T) {
	got := cli.FormatCasinos(casino.List())
	want := "brazino\n - aviator\nonewin\n - aviator\n - luckyjet\n"
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
	if strings.Contains(got, "\x1b") {
		t.Fatalf("unexpected ANSI escape sequence in %q", got)
	}
}

func TestFormatCasinosMultiGameAndSorting(t *testing.T) {
	input := []casino.Casino{
		{ID: "zeta", Games: []string{"spaceman", "aviator", "crash"}},
		{ID: "alpha"},
		{ID: "mid", Game: "dino", Games: []string{"aviator", "dino"}},
	}
	got := cli.FormatCasinos(input)
	want := strings.Join([]string{
		"alpha",
		"mid",
		" - aviator",
		" - dino",
		"zeta",
		" - aviator",
		" - crash",
		" - spaceman",
	}, "\n") + "\n"
	if got != want {
		t.Fatalf("want:\n%s\ngot:\n%s", want, got)
	}
	if again := cli.FormatCasinos(input); again != got {
		t.Fatalf("non-deterministic output: %q != %q", again, got)
	}
}

func TestFormatCasinosEmptyCatalog(t *testing.T) {
	got := cli.FormatCasinos(nil)
	want := "No casinos are supported.\n"
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
}
