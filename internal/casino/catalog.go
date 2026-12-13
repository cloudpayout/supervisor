package casino

import (
	"fmt"
	"slices"
	"sort"
)

// Casino is one registered casino. Identifiers are lowercase ASCII (constitution V).
// specs/030-enter-aviator-brazino: brazino registers aviator with direct launch
// at https://www.brazino777.mx/game/aviator (no locale, demo, or currency modal).
// onewin starts with a session and enters the registered game aviator (004/007).
type Casino struct {
	ID                    string
	Page                  string
	PlayPage              string
	Game                  string
	Games                 []string
	SupportsLocale        bool
	SupportsDemo          bool
	SupportsCurrencyModal bool
}

var catalog = []Casino{
	{
		ID:                    "onewin",
		Page:                  "https://1win.com/",
		Game:                  "aviator",
		SupportsLocale:        true,
		SupportsDemo:          true,
		SupportsCurrencyModal: true,
	},
	{
		ID:                    "brazino",
		Page:                  "https://www.brazino777.mx/",
		PlayPage:              "https://www.brazino777.mx/game/aviator",
		Game:                  "aviator",
		SupportsLocale:        false,
		SupportsDemo:          false,
		SupportsCurrencyModal: false,
	},
}

func cloneCasino(c Casino) Casino {
	if len(c.Games) > 0 {
		c.Games = slices.Clone(c.Games)
	}
	return c
}

// AvailableGames returns the sorted, deduplicated list of available game identifiers for c.
func (c Casino) AvailableGames() []string {
	seen := make(map[string]struct{}, 1+len(c.Games))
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
	sort.Strings(games)
	return games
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