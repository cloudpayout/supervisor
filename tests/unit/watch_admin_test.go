package unit

import (
	"bufio"
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestWatchAdminGateStatusAndStop(t *testing.T) {
	gate := &worker.WatchGate{}
	if !gate.TryBegin() {
		t.Fatal("TryBegin")
	}
	gate.BindSession("http://127.0.0.1:8080/", func() {})

	url, ok := gate.Status()
	if !ok || url != "http://127.0.0.1:8080/" {
		t.Fatalf("status %q %v", url, ok)
	}
	if !gate.RemoteStop() {
		t.Fatal("RemoteStop")
	}
	if gate.RemoteStop() {
		t.Fatal("second RemoteStop")
	}
	gate.End()
}

func TestWatchAdminSocketDispatch(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "admin.sock")
	gate := &worker.WatchGate{}

	errCh := make(chan error, 1)
	go func() {
		errCh <- worker.ServeCapture(t.Context(), sock, worker.CaptureHandlers{
			Gate: gate,
			Capture: func(context.Context) ([]byte, error) {
				return nil, fmt.Errorf("n/a")
			},
		})
	}()

	statusConn := dialSocket(t, sock)
	if _, err := statusConn.Write([]byte("WATCH_STATUS\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(statusConn)
	reply, err := worker.ReadWatchAdminLine(br)
	statusConn.Close()
	if err != nil || !reply.None {
		t.Fatalf("idle status: %+v %v", reply, err)
	}

	stopConn := dialSocket(t, sock)
	if _, err := stopConn.Write([]byte("WATCH_STOP\n")); err != nil {
		t.Fatal(err)
	}
	reply, err = worker.ReadWatchAdminLine(bufio.NewReader(stopConn))
	stopConn.Close()
	if err != nil || !reply.None {
		t.Fatalf("idle stop: %+v %v", reply, err)
	}

	gate.TryBegin()
	gate.BindSession("http://127.0.0.1:9090/", func() {})

	statusConn = dialSocket(t, sock)
	_, _ = statusConn.Write([]byte("WATCH_STATUS\n"))
	reply, err = worker.ReadWatchAdminLine(bufio.NewReader(statusConn))
	statusConn.Close()
	if err != nil || reply.URL != "http://127.0.0.1:9090/" {
		t.Fatalf("active status: %+v %v", reply, err)
	}

}

func TestParseWatchFPSNotAdminLine(t *testing.T) {
	if fps, ok := worker.ParseWatchFPS("WATCH_STATUS\n"); ok || fps != 0 {
		t.Fatalf("WATCH_STATUS parsed as fps %d %v", fps, ok)
	}
	if fps, ok := worker.ParseWatchFPS("WATCH 1\n"); !ok || fps != 1 {
		t.Fatalf("WATCH 1: %d %v", fps, ok)
	}
}