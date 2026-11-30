package worker

import (
	"context"
	"testing"
	"time"
)

func TestRequestSnapshotReturnsWithoutBrowser(t *testing.T) {
	b := &ScoresBinding{}
	parent := context.Background()
	ch := make(chan error, 1)
	go func() {
		_, err := b.RequestSnapshot(parent)
		ch <- err
	}()
	select {
	case err := <-ch:
		if err == nil || err.Error() != "aviator not ready" {
			t.Fatalf("err %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RequestSnapshot hung")
	}
}