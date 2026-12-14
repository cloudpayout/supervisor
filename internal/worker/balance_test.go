package worker

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
)

func TestAviaportCDPTargetURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://aviaport.spribegaming.com/aviator?token=abc", true},
		{"https://AVIAPORT.SpribeGaming.com/", true},
		{"http://aviaport.spribegaming.com:8080/loader", true},
		{"https://aviator-next.spribegaming.com/", false},
		{"https://aviator-next.spribegaming114.click/", false},
		{"https://1win.com/casino/play/v_spribe:aviator", false},
		{"https://www.brazino777.mx/game/aviator", false},
		{"https://aviaport.spribegaming.com.evil.example/", false},
		{"about:blank", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := aviaportCDPTargetURL(tc.url); got != tc.want {
			t.Errorf("aviaportCDPTargetURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestPickFirstAviaportCDPTarget(t *testing.T) {
	infos := []*target.Info{
		nil,
		{TargetID: "sw", Type: "service_worker", URL: "https://aviaport.spribegaming.com/sw.js"},
		{TargetID: "next", Type: "page", URL: "https://aviator-next.spribegaming114.click/"},
		{TargetID: "port-iframe", Type: "iframe", URL: "https://aviaport.spribegaming.com/aviator"},
		{TargetID: "port-page", Type: "page", URL: "https://aviaport.spribegaming.com/aviator2"},
	}
	got := pickFirstAviaportCDPTarget(infos)
	if got == nil || got.TargetID != "port-iframe" {
		t.Fatalf("got %+v, want port-iframe", got)
	}
}

func TestBalanceFrameURLAndPriority(t *testing.T) {
	if balanceFrameURL("https://aviator-next.spribegaming114.click/") {
		t.Fatal("must reject aviator-next")
	}
	if balanceFrameURL("https://1win.com/casino/play/v_spribe:aviator") {
		t.Fatal("must reject 1win play shell")
	}
	if balanceFrameURL("https://www.brazino777.mx/game/aviator") {
		t.Fatal("must reject brazino play shell")
	}
	if balanceFrameURL("https://evil.example/?frame=aviaport") {
		t.Fatal("must reject non-loopback frame=aviaport")
	}
	if !balanceFrameURL("http://127.0.0.1:1234/?frame=aviaport") {
		t.Fatal("must accept loopback frame=aviaport")
	}
	if !balanceFrameURL("http://localhost:8080/?frame=1") {
		t.Fatal("must accept loopback frame=1")
	}

	frames := []*cdp.Frame{
		{ID: "shell", URL: "https://1win.com/casino/play/v_spribe:aviator"},
		{ID: "next", URL: "https://aviator-next.spribegaming114.click/"},
		{ID: "live", URL: "http://127.0.0.1:9000/?frame=live"},
		{ID: "loop-port", URL: "http://127.0.0.1:9000/?frame=aviaport"},
		{ID: "prod-port", URL: "https://aviaport.spribegaming.com/aviator"},
	}
	if got := pickPreferredBalanceFrame(frames); got == nil || got.ID != "prod-port" {
		t.Fatalf("got %+v, want prod-port", got)
	}
	if got := pickPreferredBalanceFrame(frames[:4]); got == nil || got.ID != "loop-port" {
		t.Fatalf("got %+v, want loop-port", got)
	}
}

func TestNormalizeBalance(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  150.25 \n\t USD  ", "150.25 USD"},
		{"0.00 USD", "0.00 USD"},
		{"0 MXN", "0 MXN"},
		{"1,250.00 EUR", "1,250.00 EUR"},
		{"", ""},
		{"   \n\t ", ""},
		{"null", ""},
		{"NULL", ""},
	}
	for _, tc := range cases {
		if got := NormalizeBalance(tc.in); got != tc.want {
			t.Errorf("NormalizeBalance(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestReadBalanceResponse(t *testing.T) {
	got, err := ReadBalanceResponse(strings.NewReader("OK 22\n{\"balance\":\"0.00 USD\"}"))
	if err != nil || got != "0.00 USD" {
		t.Fatalf("got %q err %v, want 0.00 USD", got, err)
	}
	if _, err := ReadBalanceResponse(strings.NewReader("ERR aviator not ready\n")); err == nil || !strings.Contains(err.Error(), "aviator not ready") {
		t.Fatalf("expected aviator not ready error, got %v", err)
	}
	if _, err := ReadBalanceResponse(strings.NewReader("OK 14\n{\"balance\":\"\"}")); err == nil {
		t.Fatal("expected error for empty balance")
	}
	if _, err := ReadBalanceResponse(strings.NewReader("OK 999999\n{}")); err == nil {
		t.Fatal("expected error for oversized payload")
	}
}

func TestServeCaptureBalance(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "cap.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	captureStarted := make(chan struct{})
	releaseCapture := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- ServeCapture(ctx, sock, CaptureHandlers{
			Capture: func(context.Context) ([]byte, error) {
				close(captureStarted)
				<-releaseCapture
				return nil, fmt.Errorf("aborted")
			},
			Balance: func(context.Context) ([]byte, error) {
				return encodeBalancePayload("150.25 USD")
			},
		})
	}()

	// Wait for socket.
	var capConn net.Conn
	for i := 0; i < 50; i++ {
		c, err := net.Dial("unix", sock)
		if err == nil {
			capConn = c
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if capConn == nil {
		t.Fatal("socket did not listen")
	}
	defer capConn.Close()
	_, _ = capConn.Write([]byte("CAPTURE\n"))
	<-captureStarted

	// BALANCE must not block behind CAPTURE's mutex.
	balConn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer balConn.Close()
	_ = balConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := balConn.Write([]byte("BALANCE\n")); err != nil {
		t.Fatal(err)
	}
	bal, err := ReadBalanceResponse(bufio.NewReader(balConn))
	if err != nil || bal != "150.25 USD" {
		t.Fatalf("got %q err %v", bal, err)
	}

	close(releaseCapture)
	cancel()
	<-done
}

func TestServeCaptureBalanceErrors(t *testing.T) {
	cases := []struct {
		name    string
		handler func(context.Context) ([]byte, error)
		wantErr string
	}{
		{
			name:    "nil_handler",
			handler: nil,
			wantErr: "balance unavailable",
		},
		{
			name: "handler_err",
			handler: func(context.Context) ([]byte, error) {
				return nil, fmt.Errorf("aviator not ready")
			},
			wantErr: "aviator not ready",
		},
		{
			name: "oversized_payload",
			handler: func(context.Context) ([]byte, error) {
				return []byte(`{"balance":"` + strings.Repeat("9", maxBalancePayload+16) + `"}`), nil
			},
			wantErr: "balance unavailable",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sock := filepath.Join(t.TempDir(), "cap.sock")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- ServeCapture(ctx, sock, CaptureHandlers{Balance: tc.handler})
			}()

			var conn net.Conn
			for i := 0; i < 50; i++ {
				c, err := net.Dial("unix", sock)
				if err == nil {
					conn = c
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if conn == nil {
				t.Fatal("socket did not listen")
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			if _, err := conn.Write([]byte("BALANCE\n")); err != nil {
				t.Fatal(err)
			}
			_, err := ReadBalanceResponse(bufio.NewReader(conn))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got err=%v, want %q", err, tc.wantErr)
			}
			cancel()
			<-done
		})
	}
}

func TestDirectAviatorNextBalanceFallbackFrameSelection(t *testing.T) {
	frames := []*cdp.Frame{
		{ID: "brazino-shell", URL: "https://www.brazino777.mx/game/aviator"},
		{ID: "next", URL: "https://aviator-next.spribegaming114.click/?lang=es"},
	}
	if got := pickPreferredBalanceFrame(frames); got != nil {
		t.Fatalf("expected nil aviaport frame, got %+v", got)
	}
	got := pickPreferredGameFrame(frames, aviatorNextCDPTargetURL)
	if got == nil || got.ID != "next" {
		t.Fatalf("expected aviator-next fallback frame, got %+v", got)
	}
	if hasAviaportContext(nil, frames) {
		t.Fatal("expected hasAviaportContext false when only brazino-shell and aviator-next exist")
	}
	withAviaport := append(frames, &cdp.Frame{ID: "port", URL: "https://aviaport.spribegaming.com/aviator"})
	if !hasAviaportContext(nil, withAviaport) {
		t.Fatal("expected hasAviaportContext true when aviaport frame is present")
	}
	if !hasAviaportContext([]*target.Info{{TargetID: "p1", Type: "iframe", URL: "https://aviaport.spribegaming.com/aviator"}}, nil) {
		t.Fatal("expected hasAviaportContext true when aviaport CDP target is present")
	}
}

func TestLuckyJetBalanceNormalizationAndTargetSelection(t *testing.T) {
	if got := NormalizeBalance("32.02"); got != "32.02" {
		t.Fatalf("32.02 -> %q", got)
	}
	if got := NormalizeBalance("0.00"); got != "0.00" {
		t.Fatalf("0.00 -> %q", got)
	}
	if got := NormalizeBalance("null"); got != "" {
		t.Fatalf("null -> %q", got)
	}
	if !strings.Contains(readLuckyJetBalanceJS, `span[data-balance]`) {
		t.Fatalf("readLuckyJetBalanceJS missing span[data-balance]")
	}
	frames := []*cdp.Frame{
		{ID: "outer", URL: "https://1win.com/casino/play/v_1wingames:luckyjet"},
		{ID: "lj", URL: "https://1play.gamedev-tech.cc/"},
	}
	got := pickPreferredLuckyJetFrame(frames)
	if got == nil || got.ID != "lj" {
		t.Fatalf("expected 1play.gamedev-tech.cc frame, got %+v", got)
	}
}
