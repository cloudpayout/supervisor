package worker

import (
	"testing"
	"time"
)

func TestSnapshotJSONDoesNotDeadlockWithDebug(t *testing.T) {
	b := &ScoresBinding{}
	ch := make(chan error, 1)
	go func() {
		_, err := b.SnapshotJSON()
		ch <- err
	}()
	select {
	case err := <-ch:
		if err == nil || err.Error() != "aviator not ready" {
			t.Fatalf("err %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SnapshotJSON deadlocked")
	}
}