package unit

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/cli"
	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestHTMLSocketSave(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "cap.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	payload := sampleTar(t, "about:blank", "<html></html>")
	go func() {
		_ = worker.ServeCapture(ctx, sock, worker.CaptureHandlers{
			HTMLSave: func(context.Context) ([]byte, error) { return payload, nil },
		})
	}()
	conn := dialSocket(t, sock)
	if _, err := io.WriteString(conn, "HTML_SAVE\n"); err != nil {
		t.Fatal(err)
	}
	got, err := worker.ReadBundleResponse(conn)
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("len got %d want %d", len(got), len(payload))
	}

	conn = dialSocket(t, sock)
	if _, err := io.WriteString(conn, "NOPE\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.ReadBundleResponse(conn); err == nil {
		t.Fatal("expected error")
	}
	conn.Close()
}

func TestHTMLSocketTooLarge(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "cap.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = worker.ServeCapture(ctx, sock, worker.CaptureHandlers{
			HTMLSave: func(context.Context) ([]byte, error) {
				return make([]byte, 64<<20+1), nil
			},
		})
	}()
	conn := dialSocket(t, sock)
	defer conn.Close()
	if _, err := io.WriteString(conn, "HTML_SAVE\n"); err != nil {
		t.Fatal(err)
	}
	_, err := worker.ReadBundleResponse(conn)
	if err == nil || err.Error() == "" {
		t.Fatal(err)
	}
}

func TestHostDirFromURL(t *testing.T) {
	cases := map[string]string{
		"about:blank":                "document",
		"https://Example.COM/x":      "example.com",
		"https://example.com:8443/a": "example.com-8443",
		"http://example.com:80/":     "example.com",
	}
	for in, want := range cases {
		if got := cli.HostDirFromURL(in); got != want {
			t.Fatalf("%s -> %s want %s", in, got, want)
		}
	}
}

func TestPublishHTMLBundleDisambiguates(t *testing.T) {
	parent := t.TempDir()
	now := time.Date(2026, 11, 29, 18, 0, 0, 0, time.Local)
	payload := sampleTar(t, "about:blank", "<html>a</html>")
	first, err := cli.PublishHTMLBundle(parent, "", payload, now)
	if err != nil {
		t.Fatal(err)
	}
	if first != "document" {
		t.Fatalf("first %s", first)
	}
	second, err := cli.PublishHTMLBundle(parent, "", payload, now)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatalf("did not disambiguate: %s", second)
	}
	if _, err := os.Stat(filepath.Join(parent, first, "index.html")); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(filepath.Join(parent, first, "index.html"))
	again, _ := os.ReadFile(filepath.Join(parent, first, "index.html"))
	if !bytes.Equal(orig, again) {
		t.Fatal("first bundle changed")
	}
}

func TestPublishHTMLBundleInvalidRemovesTemp(t *testing.T) {
	parent := t.TempDir()
	before := dirNames(t, parent)
	if _, err := cli.PublishHTMLBundle(parent, "", []byte("not a tar"), time.Now()); err == nil {
		t.Fatal("expected error")
	}
	after := dirNames(t, parent)
	if len(after) != len(before) {
		t.Fatalf("left entries %v", after)
	}
}

func TestResolveHTMLParent(t *testing.T) {
	cwd := t.TempDir()
	parent, prefix, err := cli.ResolveHTMLParent(cwd, false, "")
	if err != nil || parent != cwd || prefix != "" {
		t.Fatalf("%s %s %v", parent, prefix, err)
	}
	sub := filepath.Join(cwd, "captures")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	parent, prefix, err = cli.ResolveHTMLParent(cwd, true, "captures")
	if err != nil || parent != sub || prefix != "captures" {
		t.Fatalf("%s %s %v", parent, prefix, err)
	}
	if _, _, err := cli.ResolveHTMLParent(cwd, true, "missing"); err == nil {
		t.Fatal("missing parent")
	}
	if _, _, err := cli.ResolveHTMLParent(cwd, true, "   "); err == nil {
		t.Fatal("blank output")
	}
}

func sampleTar(t *testing.T, pageURL, html string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	write := func(name string, body []byte, dir bool) {
		t.Helper()
		hdr := &tar.Header{Name: name, Mode: 0o644}
		if dir {
			hdr.Typeflag = tar.TypeDir
			hdr.Mode = 0o755
		} else {
			hdr.Size = int64(len(body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if !dir {
			if _, err := tw.Write(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("frames/", nil, true)
	write("assets/", nil, true)
	write("index.html", []byte(html), false)
	write("manifest.json", []byte(`{"page_url":"`+pageURL+`","frame_files":[]}`), false)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
