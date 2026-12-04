//go:build slow

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/cloudpayout/supervisor/internal/browser"
	"github.com/cloudpayout/supervisor/internal/cli"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestHTMLFramesAndAssets(t *testing.T) {
	requireChrome(t)
	requireHeadlessShell(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><iframe src="/frame.html"></iframe><img src="/ok.png"><img src="/missing.png"></body></html>`))
	})
	mux.HandleFunc("/frame.html", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><html><body>frame-body</body></html>`))
	})
	mux.HandleFunc("/ok.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 1, 2, 3, 4})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), browser.AllocatorOptions(t.TempDir(), true, true)...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
		t.Fatal(err)
	}
	payload, err := worker.CollectHTMLBundle(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	printed, err := cli.PublishHTMLBundle(dir, "", payload, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, printed)
	frames, err := os.ReadDir(filepath.Join(root, "frames"))
	if err != nil || len(frames) == 0 {
		t.Fatalf("frames: %v %d", err, len(frames))
	}
	body, err := os.ReadFile(filepath.Join(root, "frames", frames[0].Name()))
	if err != nil || !strings.Contains(string(body), "frame-body") {
		t.Fatalf("frame body %s %v", body, err)
	}
	assets, err := os.ReadDir(filepath.Join(root, "assets"))
	if err != nil || len(assets) == 0 {
		t.Fatalf("assets: %v", err)
	}
	index, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil || !strings.Contains(string(index), "iframe") {
		t.Fatal("index missing")
	}
}
