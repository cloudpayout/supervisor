package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/cloudpayout/supervisor/internal/casino"
	"github.com/cloudpayout/supervisor/internal/strategy"
)

// PlayPreferences are crash-game entry choices from a session file.
// Game is the mandatory registered game identifier (032).
// Currency empty means the first modal option. Demo false means real play.
// AutoCashout is the required data.auto_cashout multiplier for crash games (024/032).
// BetAmount is the required data.bet_amount stake for crash games (031/032).
// DisableBetting is the mandatory top-level disable_betting flag (033).
type PlayPreferences struct {
	Game           string
	DisableBetting bool
	Currency       string
	Demo           bool
	Locale         string
	AutoCashout    float64
	Strategy       string
	BetAmount      float64
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// Cookie is one browser cookie from a session file. Value stays in this process.
// It is not written to the registry, the command line, the worker log, or an error (FR-005).
type Cookie struct {
	Name        string
	Value       string
	Domain      string
	Path        string
	Expires     *time.Time
	Secure      bool
	HTTPOnly    bool
	SameSite    string
	Partitioned bool
}

type rawCookie struct {
	Name        string  `json:"name"`
	Value       string  `json:"value"`
	Domain      *string `json:"domain"`
	Path        *string `json:"path"`
	Expires     *string `json:"expires"`
	MaxAge      *int    `json:"maxAge"`
	Secure      *bool   `json:"secure"`
	HTTPOnly    *bool   `json:"httpOnly"`
	SameSite    *string `json:"sameSite"`
	Partitioned *bool   `json:"partitioned"`
}

// Parse reads a session file for start (specs/001-supervisor-cli FR-003, FR-005).
// It returns the registered casino identifier and the cookies. The document is not copied
// into the project. expires wins over maxAge. maxAge is seconds added to now when expires
// is absent. Cookie values are not included in errors.
func Parse(path string, now time.Time) (string, []Cookie, PlayPreferences, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("read session file: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc struct {
		Casino         string            `json:"casino"`
		Game           json.RawMessage   `json:"game"`
		DisableBetting json.RawMessage   `json:"disable_betting"`
		Cookies        []json.RawMessage `json:"cookies"`
		Currency       json.RawMessage   `json:"currency"`
		Demo           json.RawMessage   `json:"demo"`
		Locale         json.RawMessage   `json:"locale"`
		Data           json.RawMessage   `json:"data"`
	}
	if err := dec.Decode(&doc); err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: extra data")
	}
	if doc.Casino == "" {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: casino is required")
	}
	found, err := casino.Lookup(doc.Casino)
	if err != nil {
		return "", nil, PlayPreferences{}, err
	}
	gameID, err := parseSessionGame(found, doc.Game)
	if err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: %w", err)
	}
	disableBetting, err := parseDisableBetting(doc.DisableBetting)
	if err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: %w", err)
	}
	prefs, err := preferences(found, doc.Currency, doc.Demo, doc.Locale)
	if err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: %w", err)
	}
	prefs.Game = gameID
	prefs.DisableBetting = disableBetting
	auto, strat, betAmount, err := sessionData(gameID, doc.Data)
	if err != nil {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: %w", err)
	}
	prefs.AutoCashout = auto
	prefs.Strategy = strat
	prefs.BetAmount = betAmount
	if len(doc.Cookies) < 1 {
		return "", nil, PlayPreferences{}, fmt.Errorf("session file: cookies must contain at least one cookie")
	}
	out := make([]Cookie, 0, len(doc.Cookies))
	for i, rawCookie := range doc.Cookies {
		c, err := decodeCookie(rawCookie, now)
		if err != nil {
			return "", nil, PlayPreferences{}, fmt.Errorf("session file: cookie %d: %w", i, err)
		}
		out = append(out, c)
	}
	return found.ID, out, prefs, nil
}

func rawFieldPresent(raw json.RawMessage) (bool, []byte) {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0, trimmed
}

func rawFieldNonNull(raw json.RawMessage) (bool, []byte) {
	present, trimmed := rawFieldPresent(raw)
	return present && !bytes.Equal(trimmed, []byte("null")), trimmed
}

func preferences(found casino.Casino, rawCurrency, rawDemo, rawLocale json.RawMessage) (PlayPreferences, error) {
	var prefs PlayPreferences
	if present, _ := rawFieldPresent(rawCurrency); present {
		if !found.SupportsCurrencyModal {
			return PlayPreferences{}, fmt.Errorf("currency is not supported for %s", found.ID)
		}
		if nonNull, trimmed := rawFieldNonNull(rawCurrency); nonNull {
			var currency string
			if err := json.Unmarshal(trimmed, &currency); err != nil {
				return PlayPreferences{}, err
			}
			if !currencyCode.MatchString(currency) {
				return PlayPreferences{}, fmt.Errorf("currency must be three uppercase letters")
			}
			prefs.Currency = currency
		}
	}
	if present, _ := rawFieldPresent(rawDemo); present {
		if !found.SupportsDemo {
			return PlayPreferences{}, fmt.Errorf("demo is not supported for %s", found.ID)
		}
		if nonNull, trimmed := rawFieldNonNull(rawDemo); nonNull {
			var demo bool
			if err := json.Unmarshal(trimmed, &demo); err != nil {
				return PlayPreferences{}, err
			}
			prefs.Demo = demo
		}
	}
	if present, _ := rawFieldPresent(rawLocale); present {
		if !found.SupportsLocale {
			return PlayPreferences{}, fmt.Errorf("locale is not supported for %s", found.ID)
		}
		if nonNull, trimmed := rawFieldNonNull(rawLocale); nonNull {
			var locale string
			if err := json.Unmarshal(trimmed, &locale); err != nil {
				return PlayPreferences{}, err
			}
			if locale == "" || strings.ContainsAny(locale, "/\\") {
				return PlayPreferences{}, fmt.Errorf("locale must be one path segment")
			}
			prefs.Locale = locale
		}
	}
	return prefs, nil
}

func parseDisableBetting(raw json.RawMessage) (bool, error) {
	nonNull, trimmed := rawFieldNonNull(raw)
	if !nonNull {
		return false, fmt.Errorf("disable_betting is required")
	}
	var v bool
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return false, fmt.Errorf("disable_betting must be a boolean")
	}
	return v, nil
}

func parseSessionGame(found casino.Casino, raw json.RawMessage) (string, error) {
	nonNull, trimmed := rawFieldNonNull(raw)
	if !nonNull {
		return "", fmt.Errorf("game is required")
	}
	var gameID string
	if err := json.Unmarshal(trimmed, &gameID); err != nil {
		return "", fmt.Errorf("game must be a string")
	}
	if gameID == "" {
		return "", fmt.Errorf("game is required")
	}
	if !casino.IsValidGameID(gameID) {
		return "", fmt.Errorf("game %q must be lowercase ASCII letters", gameID)
	}
	if !found.SupportsGame(gameID) {
		return "", fmt.Errorf("game %q is not supported for %s", gameID, found.ID)
	}
	return gameID, nil
}

// sessionData enforces data.auto_cashout (024), data.strategy (027), and data.bet_amount (031) for crash games.
func sessionData(gameID string, raw json.RawMessage) (float64, string, float64, error) {
	present, trimmed := rawFieldNonNull(raw)
	if gameID != "aviator" && gameID != "luckyjet" {
		if present {
			return 0, "", 0, fmt.Errorf("data is not supported")
		}
		return 0, "", 0, nil
	}
	if !present {
		return 0, "", 0, fmt.Errorf("data is required")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var data struct {
		AutoCashout *float64 `json:"auto_cashout"`
		Strategy    *string  `json:"strategy"`
		BetAmount   *float64 `json:"bet_amount"`
	}
	if err := dec.Decode(&data); err != nil {
		return 0, "", 0, err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return 0, "", 0, fmt.Errorf("data: extra data")
	}
	if data.AutoCashout == nil {
		return 0, "", 0, fmt.Errorf("auto_cashout is required")
	}
	v := *data.AutoCashout
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, "", 0, fmt.Errorf("auto_cashout must be a non-negative number")
	}
	if data.Strategy == nil || *data.Strategy == "" {
		return 0, "", 0, fmt.Errorf("strategy is required")
	}
	if _, err := strategy.Load(*data.Strategy); err != nil {
		return 0, "", 0, err
	}
	if data.BetAmount == nil {
		return 0, "", 0, fmt.Errorf("bet_amount is required")
	}
	b := *data.BetAmount
	if math.IsNaN(b) || math.IsInf(b, 0) || b <= 0 {
		return 0, "", 0, fmt.Errorf("bet_amount must be a positive number")
	}
	return v, *data.Strategy, b, nil
}

func decodeCookie(raw json.RawMessage, now time.Time) (Cookie, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var in rawCookie
	if err := dec.Decode(&in); err != nil {
		return Cookie{}, err
	}
	if in.Name == "" {
		return Cookie{}, fmt.Errorf("name is empty")
	}
	if in.Value == "" {
		return Cookie{}, fmt.Errorf("value is empty")
	}
	c := Cookie{Name: in.Name, Value: in.Value}
	if in.Domain != nil {
		c.Domain = *in.Domain
	}
	if in.Path != nil {
		c.Path = *in.Path
	}
	if in.Secure != nil {
		c.Secure = *in.Secure
	}
	if in.HTTPOnly != nil {
		c.HTTPOnly = *in.HTTPOnly
	}
	if in.Partitioned != nil {
		c.Partitioned = *in.Partitioned
	}
	if in.SameSite != nil {
		switch *in.SameSite {
		case "Strict", "Lax", "None":
			c.SameSite = *in.SameSite
		default:
			return Cookie{}, fmt.Errorf("sameSite must be Strict, Lax, or None")
		}
	}
	if in.Expires != nil {
		exp, err := time.Parse(time.RFC3339, *in.Expires)
		if err != nil {
			return Cookie{}, fmt.Errorf("expires must be RFC3339")
		}
		exp = exp.UTC()
		c.Expires = &exp
		return c, nil
	}
	if in.MaxAge != nil {
		exp := now.Add(time.Duration(*in.MaxAge) * time.Second).UTC()
		c.Expires = &exp
	}
	return c, nil
}
