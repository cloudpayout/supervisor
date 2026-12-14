package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/cloudpayout/supervisor/internal/casino"
	"github.com/cloudpayout/supervisor/internal/strategy"
)

// MaxSnapshotBytes caps in-memory session snapshot transfers over socket/pipe.
const MaxSnapshotBytes = 4 << 20

// Snapshot holds the active runtime session configuration held by a running worker
// so reload can recreate the session without re-reading the original session file.
// It is transferred strictly in-memory over Unix socket and stdin pipe, never persisted to disk.
type Snapshot struct {
	HasSession   bool            `json:"has_session"`
	Casino       string          `json:"casino,omitempty"`
	Game         string          `json:"game,omitempty"`
	Cookies      []Cookie        `json:"cookies,omitempty"`
	Prefs        PlayPreferences `json:"prefs,omitempty"`
	PageOverride string          `json:"page_override,omitempty"`
}

// Validate checks structural and casino constraints without leaking cookie values in errors.
func (s Snapshot) Validate() error {
	if !s.HasSession {
		if s.Casino != "" || s.Game != "" || len(s.Cookies) > 0 {
			return fmt.Errorf("session snapshot: blank snapshot must not carry casino, game, or cookies")
		}
		return nil
	}
	if s.Casino == "" {
		return fmt.Errorf("session snapshot: casino is required")
	}
	found, err := casino.Lookup(s.Casino)
	if err != nil {
		return fmt.Errorf("session snapshot: %w", err)
	}
	gameID := s.Game
	if gameID == "" {
		gameID = s.Prefs.Game
	}
	if gameID == "" {
		return fmt.Errorf("session snapshot: game is required")
	}
	if !found.SupportsGame(gameID) {
		return fmt.Errorf("session snapshot: game %q is not supported for %s", gameID, found.ID)
	}
	if s.Prefs.Game != "" && s.Prefs.Game != gameID {
		return fmt.Errorf("session snapshot: prefs.game %q does not match game %q", s.Prefs.Game, gameID)
	}
	if len(s.Cookies) < 1 {
		return fmt.Errorf("session snapshot: cookies must contain at least one cookie")
	}
	for i, c := range s.Cookies {
		if c.Name == "" {
			return fmt.Errorf("session snapshot: cookie %d: name is empty", i)
		}
		if c.Value == "" {
			return fmt.Errorf("session snapshot: cookie %d: value is empty", i)
		}
	}
	if gameID == "aviator" || gameID == "luckyjet" {
		if math.IsNaN(s.Prefs.AutoCashout) || math.IsInf(s.Prefs.AutoCashout, 0) || s.Prefs.AutoCashout < 0 {
			return fmt.Errorf("session snapshot: auto_cashout must be a non-negative number")
		}
		if s.Prefs.Strategy == "" {
			return fmt.Errorf("session snapshot: strategy is required")
		}
		if _, err := strategy.Load(s.Prefs.Strategy); err != nil {
			return fmt.Errorf("session snapshot: %w", err)
		}
		if math.IsNaN(s.Prefs.BetAmount) || math.IsInf(s.Prefs.BetAmount, 0) || s.Prefs.BetAmount <= 0 {
			return fmt.Errorf("session snapshot: bet_amount must be a positive number")
		}
	}
	return nil
}

// CookieSecrets returns all non-empty cookie values for log redaction.
func (s Snapshot) CookieSecrets() []string {
	if len(s.Cookies) == 0 {
		return nil
	}
	out := make([]string, 0, len(s.Cookies))
	for _, c := range s.Cookies {
		if c.Value != "" {
			out = append(out, c.Value)
		}
	}
	return out
}

// EncodeSnapshot validates and marshals s to JSON, enforcing MaxSnapshotBytes.
func EncodeSnapshot(s Snapshot) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encode session snapshot: %w", err)
	}
	if len(raw) > MaxSnapshotBytes {
		return nil, fmt.Errorf("session snapshot exceeds %d bytes", MaxSnapshotBytes)
	}
	return raw, nil
}

// DecodeSnapshot decodes and validates a JSON snapshot, rejecting oversized payloads and unknown fields.
func DecodeSnapshot(raw []byte) (Snapshot, error) {
	if len(raw) == 0 {
		return Snapshot{}, fmt.Errorf("session snapshot: empty payload")
	}
	if len(raw) > MaxSnapshotBytes {
		return Snapshot{}, fmt.Errorf("session snapshot exceeds %d bytes", MaxSnapshotBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s Snapshot
	if err := dec.Decode(&s); err != nil {
		return Snapshot{}, fmt.Errorf("decode session snapshot: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Snapshot{}, fmt.Errorf("session snapshot: extra data")
	}
	if err := s.Validate(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}
