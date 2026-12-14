package casino

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// GameSpec describes one explicitly registered game for a casino.
type GameSpec struct {
	ID       string
	PlayPath string
	PlayPage string
}

// Casino is one registered casino. Identifiers are lowercase ASCII (constitution V).
// specs/030-enter-aviator-brazino: brazino registers aviator with direct launch
// at https://www.brazino777.mx/game/aviator (no locale, demo, or currency modal).
// specs/032-luckyjet-in-onewin: onewin registers aviator and luckyjet.
type Casino struct {
	ID                    string
	Page                  string
	PlayPage              string
	Game                  string
	Games                 []string
	GameSpecs             []GameSpec
	SupportsLocale        bool
	SupportsDemo          bool
	SupportsCurrencyModal bool
}

var catalog = []Casino{
	{
		ID:   "onewin",
		Page: "https://1win.com/",
		Game: "aviator",
		GameSpecs: []GameSpec{
			{ID: "aviator", PlayPath: "casino/play/v_spribe:aviator"},
			{ID: "luckyjet", PlayPath: "casino/play/v_1wingames:luckyjet"},
		},
		SupportsLocale:        true,
		SupportsDemo:          true,
		SupportsCurrencyModal: true,
	},
	{
		ID:       "brazino",
		Page:     "https://www.brazino777.mx/",
		PlayPage: "https://www.brazino777.mx/game/aviator",
		Game:     "aviator",
		GameSpecs: []GameSpec{
			{ID: "aviator", PlayPage: "https://www.brazino777.mx/game/aviator"},
		},
		SupportsLocale:        false,
		SupportsDemo:          false,
		SupportsCurrencyModal: false,
	},
}

// IsValidGameID reports whether id obeys Constitution Principle V (one or more lowercase ASCII letters).
func IsValidGameID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < 'a' || id[i] > 'z' {
			return false
		}
	}
	return true
}

func cloneCasino(c Casino) Casino {
	if len(c.Games) > 0 {
		c.Games = slices.Clone(c.Games)
	}
	if len(c.GameSpecs) > 0 {
		c.GameSpecs = slices.Clone(c.GameSpecs)
	}
	return c
}

// AvailableGames returns the sorted, deduplicated list of available game identifiers for c.
func (c Casino) AvailableGames() []string {
	seen := make(map[string]struct{}, 1+len(c.Games)+len(c.GameSpecs))
	var games []string
	add := func(g string) {
		if g == "" {
			return
		}
		if _, ok := seen[g]; ok {
			return
		}
		seen[g] = struct{}{}
		games = append(games, g)
	}
	add(c.Game)
	for _, g := range c.Games {
		add(g)
	}
	for _, spec := range c.GameSpecs {
		add(spec.ID)
	}
	sort.Strings(games)
	return games
}

// GameSpec returns the registered GameSpec for gameID on c, if supported.
func (c Casino) GameSpec(gameID string) (GameSpec, bool) {
	if !IsValidGameID(gameID) {
		return GameSpec{}, false
	}
	for _, spec := range c.GameSpecs {
		if spec.ID == gameID {
			return spec, true
		}
	}
	if c.Game == gameID || slices.Contains(c.Games, gameID) {
		return GameSpec{ID: gameID, PlayPage: c.PlayPage}, true
	}
	return GameSpec{}, false
}

// SupportsGame reports whether gameID is registered for c.
func (c Casino) SupportsGame(gameID string) bool {
	_, ok := c.GameSpec(gameID)
	return ok
}

// List returns all registered casinos sorted ascending by ID.
func List() []Casino {
	out := make([]Casino, len(catalog))
	for i, c := range catalog {
		out[i] = cloneCasino(c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// Lookup returns the casino for an identifier. Hosts and mixed-case names are refused.
func Lookup(id string) (Casino, error) {
	for _, c := range catalog {
		if c.ID == id {
			return cloneCasino(c), nil
		}
	}
	return Casino{}, fmt.Errorf("usage: casino %q is not supported", id)
}

// StartURL is the page the worker opens after cookies are set (020 FR-002, 004 play URL, 030 FR-002).
// When Game is empty, returns registered Page (home page). Otherwise returns the casino's play URL.
func StartURL(casinoID, locale string) (string, error) {
	c, err := Lookup(casinoID)
	if err != nil {
		return "", err
	}
	if c.Game == "" {
		return c.Page, nil
	}
	return StartURLForGame(casinoID, c.Game, locale)
}

// StartURLForGame returns the registered play URL for (casinoID, gameID, locale).
func StartURLForGame(casinoID, gameID, locale string) (string, error) {
	c, err := Lookup(casinoID)
	if err != nil {
		return "", err
	}
	spec, ok := c.GameSpec(gameID)
	if !ok {
		return "", fmt.Errorf("usage: game %q is not supported for casino %q", gameID, casinoID)
	}
	if spec.PlayPage != "" {
		return spec.PlayPage, nil
	}
	if spec.PlayPath != "" {
		base := strings.TrimRight(c.Page, "/")
		if locale == "" {
			return base + "/" + spec.PlayPath, nil
		}
		return base + "/" + locale + "/" + spec.PlayPath, nil
	}
	if c.PlayPage != "" {
		return c.PlayPage, nil
	}
	return PlayURL(locale), nil
}

// PlayURL is the Aviator play address for onewin.
// An empty locale uses the English unprefixed path.
// A non-empty locale is one path segment, for example es-MX.
func PlayURL(locale string) string {
	const game = "casino/play/v_spribe:aviator"
	if locale == "" {
		return "https://1win.com/" + game
	}
	return "https://1win.com/" + locale + "/" + game
}

// PlayURLForGame returns the onewin play address for gameID and optional locale.
func PlayURLForGame(gameID, locale string) (string, error) {
	return StartURLForGame("onewin", gameID, locale)
}
