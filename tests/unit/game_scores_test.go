package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudpayout/supervisor/internal/worker"
)

func TestScoresBindingApply(t *testing.T) {
	b := &worker.ScoresBinding{}
	b.Apply(`{"v":1,"kind":"snapshot","scores":["1.63x","1.37x"]}`)
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"scores":[]}` {
		t.Fatalf("expected empty session after initial baseline, got %s", body)
	}
	b.Apply(`{"v":1,"kind":"snapshot","scores":["1.63x","1.37x","2.50x"]}`)
	body, err = b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"scores":["2.50x"]}` {
		t.Fatalf("body %s", body)
	}
	b.Apply(`{"v":2,"kind":"snapshot","scores":["9x"]}`)
	body, err = b.SnapshotJSON()
	if err != nil || strings.Contains(string(body), "9x") {
		t.Fatalf("rejected version still stored: %s %v", body, err)
	}
	b.Apply(`not-json`)
	if _, err := b.SnapshotJSON(); err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("1", 70<<10)
	b.Apply(`{"v":1,"kind":"snapshot","scores":["1.63x","1.37x","2.50x","` + huge + `"]}`)
	after, err := b.SnapshotJSON()
	if err != nil || !strings.Contains(string(after), huge) {
		t.Fatalf("large visible score not merged: err %v len %d", err, len(after))
	}
	if !strings.Contains(string(after), "2.50x") {
		t.Fatalf("prior session dropped: %d bytes", len(after))
	}
}

func TestSnapshotJSONNoByteCap(t *testing.T) {
	b := &worker.ScoresBinding{}
	b.Apply(`{"v":1,"kind":"snapshot","scores":["1.00x"]}`)
	scores := make([]string, 12001)
	scores[0] = "1.00x"
	for i := 1; i < len(scores); i++ {
		scores[i] = "1.23x"
	}
	b.Apply(`{"v":1,"kind":"snapshot","scores":` + mustScores(t, scores) + `}`)
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= 64<<10 {
		t.Fatalf("expected body over 64 KiB, got %d", len(body))
	}
}

func mustScores(t *testing.T, scores []string) string {
	t.Helper()
	raw, err := json.Marshal(scores)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestReadScoresResponse(t *testing.T) {
	payload := `{"scores":["1.63x"]}`
	raw := fmt.Sprintf("OK %d\n%s", len(payload), payload)
	scores, err := worker.ReadScoresResponse(bytes.NewBufferString(raw))
	if err != nil || len(scores) != 1 || scores[0] != "1.63x" {
		t.Fatalf("scores %v err %v", scores, err)
	}
	if _, err := worker.ReadScoresResponse(bytes.NewBufferString("ERR aviator not ready\n")); err == nil || !strings.Contains(err.Error(), "aviator not ready") {
		t.Fatalf("err %v", err)
	}
	if _, err := worker.ReadScoresResponse(bytes.NewBufferString("ERR luckyjet not ready\n")); err == nil || !strings.Contains(err.Error(), "luckyjet not ready") {
		t.Fatalf("err %v", err)
	}
	if _, err := worker.ReadScoresResponse(bytes.NewBufferString("OK 4\nnope")); err == nil {
		t.Fatal("expected bad json")
	}
	large := `{"scores":["` + strings.Repeat("9", 70<<10) + `"]}`
	raw = fmt.Sprintf("OK %d\n%s", len(large), large)
	got, err := worker.ReadScoresResponse(bytes.NewBufferString(raw))
	if err != nil || len(got) != 1 || len(got[0]) != 70<<10 {
		t.Fatalf("large read len %d err %v", len(got), err)
	}
}

func TestScoresBindingApplyCDPArgs(t *testing.T) {
	baseline, err := json.Marshal([]string{`{"v":1,"kind":"snapshot","scores":["0.90x"]}`})
	if err != nil {
		t.Fatal(err)
	}
	inner := `{"v":1,"kind":"snapshot","scores":["0.90x","1.63x"]}`
	raw, err := json.Marshal([]string{inner})
	if err != nil {
		t.Fatal(err)
	}
	b := &worker.ScoresBinding{}
	b.Apply(string(baseline))
	b.Apply(string(raw))
	body, err := b.SnapshotJSON()
	if err != nil || string(body) != `{"scores":["1.63x"]}` {
		t.Fatalf("body %s err %v", body, err)
	}
}

func TestServeScoresSocket(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "scores.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = worker.ServeCapture(ctx, sock, worker.CaptureHandlers{
			Scores: func() ([]byte, error) {
				return []byte(`{"scores":["1.63x"]}`), nil
			},
		})
	}()

	conn := dialSocket(t, sock)
	if _, err := conn.Write([]byte("SCORES\n")); err != nil {
		t.Fatal(err)
	}
	scores, err := worker.ReadScoresResponse(conn)
	conn.Close()
	if err != nil || len(scores) != 1 || scores[0] != "1.63x" {
		t.Fatalf("scores %v err %v", scores, err)
	}

	cancel()
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	sock2 := filepath.Join(dir, "scores-err.sock")
	go func() {
		_ = worker.ServeCapture(ctx2, sock2, worker.CaptureHandlers{
			Scores: func() ([]byte, error) {
				return nil, fmt.Errorf("aviator not ready")
			},
		})
	}()
	conn = dialSocket(t, sock2)
	if _, err := conn.Write([]byte("SCORES\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.ReadScoresResponse(conn); err == nil || !strings.Contains(err.Error(), "aviator not ready") {
		t.Fatalf("err %v", err)
	}
	conn.Close()
}

func TestServeScoresSocketNoSnapshot(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "scores-no-snapshot.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		b := &worker.ScoresBinding{}
		_ = worker.ServeCapture(ctx, sock, worker.CaptureHandlers{
			Scores: func() ([]byte, error) {
				return b.RequestSnapshot(context.Background())
			},
		})
	}()
	conn := dialSocket(t, sock)
	if _, err := conn.Write([]byte("SCORES\n")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := worker.ReadScoresResponse(conn); err == nil || !strings.Contains(err.Error(), "aviator not ready") {
		t.Fatalf("err %v", err)
	}
	conn.Close()
	if time.Since(start) > 5*time.Second {
		t.Fatalf("slow response %s", time.Since(start))
	}
}
