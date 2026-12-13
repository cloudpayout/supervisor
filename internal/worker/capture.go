package worker

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const maxPNG = 32 << 20
const maxBundle = 64 << 20
const maxSessionConfig = 4 << 20
const SessionConfigSocketBudget = 5 * time.Second

var pngMagic = []byte{0x89, 'P', 'N', 'G'}

// CaptureHandlers serves CAPTURE, SCORES, BALANCE, HTML_SAVE, SESSION_CONFIG, and optional WATCH on one unix socket (003, 018, 022, 023, 028, 031).
type CaptureHandlers struct {
	Capture       func(context.Context) ([]byte, error)
	Scores        func() ([]byte, error)
	Balance       func(context.Context) ([]byte, error)
	HTMLSave      func(context.Context) ([]byte, error)
	SessionConfig func() ([]byte, error)
	Watch         func(conn net.Conn, fps int)
	Gate          *WatchGate
}

// ServeCapture listens on a Unix socket and serves CAPTURE and WATCH requests.
// The socket directory is 0700 and the socket is 0600. Captures of one instance
// are serialized. A payload over 32 MiB is refused. The socket file is removed
// when ctx is cancelled or the listener stops.
func ServeCapture(ctx context.Context, socketPath string, h CaptureHandlers) error {
	capture := h.Capture
	if err := os.MkdirAll(dirOf(socketPath), 0o700); err != nil {
		return err
	}
	if err := os.Remove(socketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		ln.Close()
		os.Remove(socketPath)
		return err
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	defer os.Remove(socketPath)

	var mu sync.Mutex
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go serveSocketConn(conn, &mu, capture, h.Scores, h.Balance, h.HTMLSave, h.SessionConfig, h.Watch, h.Gate) // mu: CAPTURE, HTML_SAVE
	}
}

func serveSocketConn(conn net.Conn, mu *sync.Mutex, capture func(context.Context) ([]byte, error), scores func() ([]byte, error), balance func(context.Context) ([]byte, error), htmlSave func(context.Context) ([]byte, error), sessionConfig func() ([]byte, error), watch func(net.Conn, int), gate *WatchGate) {
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		conn.Close()
		return
	}
	trim := strings.TrimRight(line, "\r\n")
	if trim == "CAPTURE" {
		serveCaptureConn(conn, mu, capture)
		return
	}
	if trim == "SCORES" {
		serveScoresConn(conn, scores)
		return
	}
	if trim == "BALANCE" {
		serveBalanceConn(conn, balance)
		return
	}
	if trim == "HTML_SAVE" {
		serveHTMLSaveConn(conn, mu, htmlSave)
		return
	}
	if trim == "SESSION_CONFIG" {
		serveSessionConfigConn(conn, sessionConfig)
		return
	}
	if trim == "WATCH_STATUS" {
		ServeWatchStatus(conn, gate)
		return
	}
	if trim == "WATCH_STOP" {
		ServeWatchStop(conn, gate)
		return
	}
	if fps, ok := ParseWatchFPS(line); ok {
		if watch == nil {
			fmt.Fprintf(conn, "ERR watch unavailable\n")
			conn.Close()
			return
		}
		watch(conn, fps)
		return
	}
	fmt.Fprintf(conn, "ERR bad request\n")
	conn.Close()
}

func serveCaptureConn(conn net.Conn, mu *sync.Mutex, capture func(context.Context) ([]byte, error)) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	mu.Lock()
	png, err := capture(context.Background())
	mu.Unlock()
	if err != nil {
		fmt.Fprintf(conn, "ERR %s\n", oneLine(err.Error()))
		return
	}
	if len(png) == 0 || len(png) > maxPNG || !bytes.HasPrefix(png, pngMagic) {
		fmt.Fprintf(conn, "ERR invalid png\n")
		return
	}
	if _, err := fmt.Fprintf(conn, "OK %d\n", len(png)); err != nil {
		return
	}
	_, _ = conn.Write(png)
}

func serveScoresConn(conn net.Conn, scores func() ([]byte, error)) {
	defer conn.Close()
	if scores == nil {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintf(conn, "ERR scores unavailable\n")
		return
	}
	_ = conn.SetDeadline(time.Now().Add(ScoresSocketBudget))
	body, err := scores()
	if err != nil {
		fmt.Fprintf(conn, "ERR %s\n", oneLine(err.Error()))
		return
	}
	if len(body) == 0 {
		fmt.Fprintf(conn, "ERR scores unavailable\n")
		return
	}
	if _, err := fmt.Fprintf(conn, "OK %d\n", len(body)); err != nil {
		return
	}
	_, _ = conn.Write(body)
}

func serveBalanceConn(conn net.Conn, balance func(context.Context) ([]byte, error)) {
	defer conn.Close()
	if balance == nil {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintf(conn, "ERR balance unavailable\n")
		return
	}
	_ = conn.SetDeadline(time.Now().Add(BalanceSocketBudget))
	body, err := balance(context.Background())
	if err != nil {
		fmt.Fprintf(conn, "ERR %s\n", oneLine(err.Error()))
		return
	}
	if len(body) == 0 || len(body) > maxBalancePayload {
		fmt.Fprintf(conn, "ERR balance unavailable\n")
		return
	}
	if _, err := fmt.Fprintf(conn, "OK %d\n", len(body)); err != nil {
		return
	}
	_, _ = conn.Write(body)
}

func serveHTMLSaveConn(conn net.Conn, mu *sync.Mutex, htmlSave func(context.Context) ([]byte, error)) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(14 * time.Second))
	if htmlSave == nil {
		fmt.Fprintf(conn, "ERR html unavailable\n")
		return
	}
	mu.Lock()
	payload, err := htmlSave(context.Background())
	mu.Unlock()
	if err != nil {
		fmt.Fprintf(conn, "ERR %s\n", oneLine(err.Error()))
		return
	}
	if len(payload) == 0 || len(payload) > maxBundle {
		fmt.Fprintf(conn, "ERR bundle too large\n")
		return
	}
	if _, err := fmt.Fprintf(conn, "OK %d\n", len(payload)); err != nil {
		return
	}
	_, _ = conn.Write(payload)
}

func serveSessionConfigConn(conn net.Conn, sessionConfig func() ([]byte, error)) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(SessionConfigSocketBudget))
	if sessionConfig == nil {
		fmt.Fprintf(conn, "ERR session config unavailable\n")
		return
	}
	body, err := sessionConfig()
	if err != nil {
		fmt.Fprintf(conn, "ERR %s\n", oneLine(err.Error()))
		return
	}
	if len(body) == 0 || len(body) > maxSessionConfig {
		fmt.Fprintf(conn, "ERR session config failed\n")
		return
	}
	if _, err := fmt.Fprintf(conn, "OK %d\n", len(body)); err != nil {
		return
	}
	_, _ = conn.Write(body)
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

func dirOf(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "."
	}
	return path[:i]
}

// ReadCaptureResponse reads an OK payload or an ERR line from r.
func ReadCaptureResponse(r io.Reader) ([]byte, error) {
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		reason := strings.TrimPrefix(line, "ERR")
		return nil, fmt.Errorf("%s", strings.TrimSpace(reason))
	}
	if !strings.HasPrefix(line, "OK ") {
		return nil, fmt.Errorf("bad response")
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n < 0 || n > maxPNG {
		return nil, fmt.Errorf("bad response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(buf, pngMagic) {
		return nil, fmt.Errorf("payload is not a PNG")
	}
	return buf, nil
}

// ReadBundleResponse reads an HTML_SAVE OK payload or an ERR line (022).
func ReadBundleResponse(r io.Reader) ([]byte, error) {
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		reason := strings.TrimPrefix(line, "ERR")
		return nil, fmt.Errorf("%s", strings.TrimSpace(reason))
	}
	if !strings.HasPrefix(line, "OK ") {
		return nil, fmt.Errorf("bad response")
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n < 0 || n > maxBundle {
		return nil, fmt.Errorf("bad response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// ReadSessionConfigResponse reads a SESSION_CONFIG OK payload or an ERR line (031).
func ReadSessionConfigResponse(r io.Reader) ([]byte, error) {
	br := bufio.NewReader(r)
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "ERR ") || line == "ERR" {
		reason := strings.TrimPrefix(line, "ERR")
		return nil, fmt.Errorf("%s", strings.TrimSpace(reason))
	}
	if !strings.HasPrefix(line, "OK ") {
		return nil, fmt.Errorf("bad response")
	}
	var n int
	if _, err := fmt.Sscanf(line, "OK %d", &n); err != nil || n <= 0 || n > maxSessionConfig {
		return nil, fmt.Errorf("bad response")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
