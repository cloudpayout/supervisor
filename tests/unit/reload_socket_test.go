package unit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/session"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestSessionConfigSocketFraming(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "cap.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	exp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	snap := session.Snapshot{
		HasSession: true,
		Casino:     "onewin",
		Game:       "aviator",
		Cookies: []session.Cookie{
			{Name: "sid", Value: "super-secret-cookie", Domain: "127.0.0.1", Path: "/", Expires: &exp, Secure: true, HTTPOnly: true, SameSite: "Lax"},
		},
		Prefs: session.PlayPreferences{
			Game:           "aviator",
			DisableBetting: true,
			Currency:       "USD",
			Demo:           true,
			Locale:         "en",
			AutoCashout:    2.0,
			Strategy:       "fivelow",
			BetAmount:      5,
		},
	}
	encoded, err := session.EncodeSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}

	var returnMode string
	errCh := make(chan error, 1)
	go func() {
		errCh <- worker.ServeCapture(ctx, sock, worker.CaptureHandlers{
			SessionConfig: func() ([]byte, error) {
				switch returnMode {
				case "blank":
					return session.EncodeSnapshot(session.Snapshot{HasSession: false})
				case "err":
					return nil, errors.New("boom\nnewline")
				case "oversize":
					return bytes.Repeat([]byte{'a'}, session.MaxSnapshotBytes+1), nil
				default:
					return encoded, nil
				}
			},
		})
	}()

	// 1. Valid session snapshot
	conn := dialSocket(t, sock)
	if _, err := io.WriteString(conn, "SESSION_CONFIG\n"); err != nil {
		t.Fatal(err)
	}
	raw, err := worker.ReadSessionConfigResponse(conn)
	conn.Close()
	if err != nil {
		t.Fatalf("read session config: %v", err)
	}
	got, err := session.DecodeSnapshot(raw)
	if err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if !got.HasSession || got.Casino != "onewin" || len(got.Cookies) != 1 || got.Cookies[0].Value != "super-secret-cookie" || !got.Prefs.DisableBetting {
		t.Fatalf("unexpected snapshot: %+v", got)
	}

	// 2. Blank snapshot
	returnMode = "blank"
	conn = dialSocket(t, sock)
	_, _ = io.WriteString(conn, "SESSION_CONFIG\n")
	raw, err = worker.ReadSessionConfigResponse(conn)
	conn.Close()
	if err != nil {
		t.Fatalf("blank snapshot: %v", err)
	}
	got, err = session.DecodeSnapshot(raw)
	if err != nil || got.HasSession {
		t.Fatalf("expected blank snapshot, got %+v err=%v", got, err)
	}

	// 3. Handler error sanitization
	returnMode = "err"
	conn = dialSocket(t, sock)
	_, _ = io.WriteString(conn, "SESSION_CONFIG\n")
	_, err = worker.ReadSessionConfigResponse(conn)
	conn.Close()
	if err == nil || err.Error() != "boom newline" {
		t.Fatalf("expected sanitized single-line error, got %v", err)
	}

	// 4. Oversize refusal
	returnMode = "oversize"
	conn = dialSocket(t, sock)
	_, _ = io.WriteString(conn, "SESSION_CONFIG\n")
	_, err = worker.ReadSessionConfigResponse(conn)
	conn.Close()
	if err == nil || !strings.Contains(err.Error(), "session config failed") {
		t.Fatalf("expected oversize error, got %v", err)
	}

	cancel()
	<-errCh
}

func TestSessionConfigUnavailableHandler(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "cap.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- worker.ServeCapture(ctx, sock, worker.CaptureHandlers{})
	}()

	conn := dialSocket(t, sock)
	_, _ = io.WriteString(conn, "SESSION_CONFIG\n")
	_, err := worker.ReadSessionConfigResponse(conn)
	conn.Close()
	if err == nil || err.Error() != "session config unavailable" {
		t.Fatalf("expected session config unavailable, got %v", err)
	}

	cancel()
	<-errCh
}
