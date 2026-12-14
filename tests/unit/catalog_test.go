package unit

import (
	"testing"

	"github.com/cloudpayout/supervisor/internal/casino"
)

func TestCatalogOneWin(t *testing.T) {
	got, err := casino.Lookup("onewin")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "onewin" || got.Page != "https://1win.com/" || got.Game != "aviator" {
		t.Fatalf("%+v", got)
	}
	if !got.SupportsLocale || !got.SupportsDemo || !got.SupportsCurrencyModal {
		t.Fatalf("onewin capabilities %+v", got)
	}
	if casino.PlayURL("") != "https://1win.com/casino/play/v_spribe:aviator" {
		t.Fatalf("default play url %s", casino.PlayURL(""))
	}
	if casino.PlayURL("es-MX") != "https://1win.com/es-MX/casino/play/v_spribe:aviator" {
		t.Fatalf("locale play url %s", casino.PlayURL("es-MX"))
	}
	if !got.SupportsGame("aviator") || !got.SupportsGame("luckyjet") || got.SupportsGame("spaceman") {
		t.Fatalf("onewin SupportsGame mismatch: %+v", got.AvailableGames())
	}
	ljDefault, err := casino.StartURLForGame("onewin", "luckyjet", "")
	if err != nil || ljDefault != "https://1win.com/casino/play/v_1wingames:luckyjet" {
		t.Fatalf("luckyjet default url %q err=%v", ljDefault, err)
	}
	ljLocale, err := casino.StartURLForGame("onewin", "luckyjet", "es-MX")
	if err != nil || ljLocale != "https://1win.com/es-MX/casino/play/v_1wingames:luckyjet" {
		t.Fatalf("luckyjet locale url %q err=%v", ljLocale, err)
	}
}

func TestCatalogBrazino(t *testing.T) {
	got, err := casino.Lookup("brazino")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "brazino" || got.Page != "https://www.brazino777.mx/" || got.PlayPage != "https://www.brazino777.mx/game/aviator" || got.Game != "aviator" {
		t.Fatalf("%+v", got)
	}
	if got.SupportsLocale || got.SupportsDemo || got.SupportsCurrencyModal {
		t.Fatalf("brazino must not support locale/demo/currency modal: %+v", got)
	}
	url, err := casino.StartURL("brazino", "")
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://www.brazino777.mx/game/aviator" {
		t.Fatalf("brazino start url %s", url)
	}
}

func TestCatalogRejectsNonIdentifiers(t *testing.T) {
	for _, id := range []string{"Onewin", "1win.com", "one-win", "one1", "Brazino", "brazino777", "www.brazino777.mx", "brazino777.bet.br"} {
		if _, err := casino.Lookup(id); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
}

func isLowerASCII(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

func TestCatalogListMatchesLookupAndIdentifiers(t *testing.T) {
	list := casino.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 casinos, got %d: %+v", len(list), list)
	}
	if list[0].ID != "brazino" || list[1].ID != "onewin" {
		t.Fatalf("expected sorted [brazino, onewin], got [%s, %s]", list[0].ID, list[1].ID)
	}
	for _, c := range list {
		if !isLowerASCII(c.ID) {
			t.Fatalf("casino ID %q violates lowercase ASCII rule", c.ID)
		}
		for _, g := range c.AvailableGames() {
			if !isLowerASCII(g) {
				t.Fatalf("game ID %q on casino %q violates lowercase ASCII rule", g, c.ID)
			}
		}
		lookedUp, err := casino.Lookup(c.ID)
		if err != nil {
			t.Fatalf("Lookup(%q): %v", c.ID, err)
		}
		if lookedUp.ID != c.ID || lookedUp.Page != c.Page || lookedUp.Game != c.Game {
			t.Fatalf("List entry %+v != Lookup %+v", c, lookedUp)
		}
	}
	// Mutating returned slice must not affect subsequent List() calls.
	list[0].ID = "tampered"
	again := casino.List()
	if again[0].ID != "brazino" {
		t.Fatalf("List() did not return defensive copy, got %q", again[0].ID)
	}
}

func TestCasinoAvailableGames(t *testing.T) {
	if got := (casino.Casino{ID: "empty"}).AvailableGames(); len(got) != 0 {
		t.Fatalf("expected no games, got %v", got)
	}
	if got := (casino.Casino{ID: "single", Game: "aviator"}).AvailableGames(); len(got) != 1 || got[0] != "aviator" {
		t.Fatalf("expected [aviator], got %v", got)
	}
	multi := casino.Casino{
		ID:    "multi",
		Game:  "spaceman",
		Games: []string{"crash", "aviator", "spaceman", "", "aviator"},
	}
	got := multi.AvailableGames()
	want := []string{"aviator", "crash", "spaceman"}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
}
