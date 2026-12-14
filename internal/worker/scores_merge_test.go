package worker

import (
	"fmt"
	"strings"
	"testing"
)

func TestBaselineExcludesInitialStripAndRepeatedReads(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"1.63x", "1.37x", "3.15x"})
	b.mergeVisibleIntoSession([]string{"1.63x", "1.37x", "3.15x"})
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"scores":[]}` {
		t.Fatalf("expected empty session after initial baseline, got %s", body)
	}
	if !slicesEqual(b.lastVisible, []string{"1.63x", "1.37x", "3.15x"}) {
		t.Fatalf("lastVisible %v", b.lastVisible)
	}
}

func TestLiveRoundMatchingNewestBaselineRecorded(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"1.63x", "1.20x"})
	b.mergeVisibleIntoSession([]string{"1.63x", "1.20x", "1.20x"})
	if !slicesEqual(b.session, []string{"1.20x"}) {
		t.Fatalf("expected live duplicate of baseline to be recorded, got %v", b.session)
	}
}

func TestConsecutiveIdenticalLiveRoundsRecorded(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "1.20x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "1.20x", "1.20x"})
	if !slicesEqual(b.session, []string{"1.20x", "1.20x"}) {
		t.Fatalf("expected consecutive identical live rounds, got %v", b.session)
	}
}

func TestEmptyInitialStripCapturesFirstLiveRound(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{})
	body, err := b.SnapshotJSON()
	if err != nil || string(body) != `{"scores":[]}` {
		t.Fatalf("empty initial body=%s err=%v", body, err)
	}
	b.mergeVisibleIntoSession([]string{"1.75x"})
	if !slicesEqual(b.session, []string{"1.75x"}) {
		t.Fatalf("expected first live round after empty strip, got %v", b.session)
	}
}

func TestDelayedInitialBatchExcludedAsBaseline(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{})
	b.mergeVisibleIntoSession([]string{"2.50x", "4.00x"})
	if len(b.session) != 0 {
		t.Fatalf("delayed initial batch leaked into session: %v", b.session)
	}
	b.mergeVisibleIntoSession([]string{"2.50x", "4.00x", "6.00x"})
	if !slicesEqual(b.session, []string{"6.00x"}) {
		t.Fatalf("expected only post-batch live round, got %v", b.session)
	}
}

func TestMergeVisibleIntoSessionRolling(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.50x"})
	b.mergeVisibleIntoSession([]string{"0.50x", "1x", "2x", "3x"})
	b.mergeVisibleIntoSession([]string{"2x", "3x", "4x"})
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	for _, want := range []string{"1x", "2x", "3x", "4x"} {
		if !strings.Contains(got, `"`+want+`"`) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "0.50x") {
		t.Fatalf("baseline leaked into %s", got)
	}
	if strings.Count(got, "2x") != 1 || strings.Count(got, "3x") != 1 {
		t.Fatalf("duplicates in %s", got)
	}
}

func TestMergeVisibleDuplicateNoGrowth(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.90x"})
	b.mergeVisibleIntoSession([]string{"0.90x", "1.63x", "1.37x"})
	b.mergeVisibleIntoSession([]string{"0.90x", "1.63x", "1.37x"})
	if len(b.session) != 2 {
		t.Fatalf("session %v", b.session)
	}
}

func TestMergeVisibleEmptyPreservesSession(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.90x"})
	b.mergeVisibleIntoSession([]string{"0.90x", "1.63x"})
	b.mergeVisibleIntoSession(nil)
	body, err := b.SnapshotJSON()
	if err != nil || !strings.Contains(string(body), "1.63x") {
		t.Fatalf("body %s err %v", body, err)
	}
	if len(b.session) != 1 {
		t.Fatalf("session %v", b.session)
	}
}

func TestBeginSessionRecordingClearsPreReady(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.50x"})
	b.mergeVisibleIntoSession([]string{"0.50x", "0.75x"})
	b.BeginSessionRecording()
	if _, err := b.SnapshotJSON(); err == nil || err.Error() != "aviator not ready" {
		t.Fatalf("after reset err %v", err)
	}
	b.mergeVisibleIntoSession([]string{"1.00x"})
	b.mergeVisibleIntoSession([]string{"1.00x", "1.10x"})
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"scores":["1.10x"]}` {
		t.Fatalf("body %s", body)
	}
}

func TestMergeVisibleNewRoundAfterRolledStrip(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.90x"})
	b.mergeVisibleIntoSession([]string{"0.90x", "1.10x", "2.50x", "4.00x"})
	b.mergeVisibleIntoSession([]string{"2.50x", "4.00x"})
	b.mergeVisibleIntoSession([]string{"2.50x", "4.00x", "6.00x"})
	body, err := b.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, "6.00x") || !strings.Contains(got, "1.10x") {
		t.Fatalf("session missing rounds: %s", got)
	}
}

func TestMergeVisibleFullStripRepublishNoDuplicate(t *testing.T) {
	block := []string{
		"3.18x", "1.04x", "1.01x", "1.56x", "77.84x",
	}
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.90x"})
	withLive := append([]string{"0.90x"}, block...)
	b.mergeVisibleIntoSession(withLive)
	b.mergeVisibleIntoSession(append([]string(nil), withLive...))
	if len(b.session) != len(block) {
		t.Fatalf("session len %d want %d: %v", len(b.session), len(block), b.session)
	}
}

func TestMergeVisibleSlideWindowHeadDrop(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"1.00x", "2.00x", "3.00x", "4.00x", "5.00x", "6.00x"})
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "4.00x", "5.00x", "9.99x", "6.00x"})
	if !slicesEqual(b.session, []string{"9.99x"}) {
		t.Fatalf("session %v", b.session)
	}
}

func TestMergeVisibleStaleReadDoesNotPoisonLastVisible(t *testing.T) {
	b := &ScoresBinding{}
	fresh := []string{"1.00x", "2.00x", "3.00x", "4.00x", "5.00x", "6.00x", "7.00x", "8.00x", "9.00x"}
	b.mergeVisibleIntoSession(fresh)
	stale := []string{"9.90x", "8.80x", "7.70x", "6.60x", "5.50x", "4.40x", "3.30x", "2.20x", "1.10x"}
	b.mergeVisibleIntoSession(stale)
	if !slicesEqual(b.lastVisible, fresh) {
		t.Fatalf("lastVisible poisoned: %v", b.lastVisible)
	}
	if len(b.session) != 0 {
		t.Fatalf("session %v", b.session)
	}
}

func TestMergeVisibleLargeWindowShift(t *testing.T) {
	b := &ScoresBinding{}
	prev := []string{"1.00x", "1.10x", "1.20x", "1.30x", "1.40x", "1.50x", "1.60x", "1.70x", "1.80x", "1.90x", "2.00x", "2.10x"}
	b.mergeVisibleIntoSession(prev)
	next := append(append([]string{}, prev[6:11]...), "9.99x", "8.88x", "7.77x", "6.66x", "5.55x", "4.44x")
	b.mergeVisibleIntoSession(next)
	if len(b.session) != 6 || b.session[len(b.session)-1] != "4.44x" {
		t.Fatalf("len %d session %v", len(b.session), b.session)
	}
}

func TestMergeVisibleNewestFirstSlide(t *testing.T) {
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"5.00x", "4.00x", "3.00x", "2.00x", "1.00x"})
	b.mergeVisibleIntoSession([]string{"6.00x", "5.00x", "4.00x", "3.00x", "2.00x"})
	if !slicesEqual(b.session, []string{"6.00x"}) {
		t.Fatalf("session %v", b.session)
	}
}

func TestMergeVisibleInsertBeforeStableSuffix(t *testing.T) {
	b := &ScoresBinding{}
	first := []string{"3.18x", "1.04x", "1.26x", "1.16x", "3.24x", "77.84x"}
	b.mergeVisibleIntoSession(first)
	b.mergeVisibleIntoSession([]string{"3.18x", "1.04x", "1.26x", "4.66x", "1.16x", "3.24x", "77.84x"})
	b.mergeVisibleIntoSession([]string{"3.18x", "1.04x", "1.26x", "1.00x", "1.55x", "4.66x", "1.16x", "3.24x", "77.84x"})
	b.mergeVisibleIntoSession([]string{"3.18x", "1.04x", "1.26x", "1.00x", "1.55x", "4.66x", "1.16x", "3.24x", "77.84x"})
	want := []string{"4.66x", "1.55x", "1.00x"}
	if !slicesEqual(b.session, want) {
		t.Fatalf("session %v", b.session)
	}
}

func TestPickScoreWindowPrefersInsertedStrip(t *testing.T) {
	prev := []string{"3.18x", "1.26x", "1.16x", "77.84x"}
	stale := append([]string(nil), prev...)
	fresh := []string{"3.18x", "1.26x", "4.66x", "1.16x", "77.84x"}
	got := pickScoreWindow(prev, [][]string{stale, fresh})
	if !slicesEqual(got, fresh) {
		t.Fatalf("picked %v", got)
	}
}

func TestPickScoreWindowStaleEqualDoesNotBeatInsert(t *testing.T) {
	prev := make([]string, 0, 30)
	for i := 0; i < 28; i++ {
		prev = append(prev, "1.01x")
	}
	prev = append(prev, "3.24x", "77.84x")
	stale := append([]string(nil), prev...)
	fresh := append([]string(nil), prev...)
	fresh = append(fresh[:26], append([]string{"4.66x"}, fresh[26:]...)...)
	got := pickScoreWindow(prev, [][]string{stale, fresh})
	if !slicesEqual(got, fresh) {
		t.Fatalf("picked stale window: len %d vs %d", len(got), len(fresh))
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMergeVisibleZeroOverlapDoesNotAppendFullStrip(t *testing.T) {
	block := []string{"3.18x", "1.04x", "1.01x", "1.56x", "77.84x"}
	b := &ScoresBinding{}
	b.mergeVisibleIntoSession([]string{"0.90x"})
	withLive := append([]string{"0.90x"}, block...)
	b.mergeVisibleIntoSession(withLive)
	b.lastVisible = []string{"4.66x", "1.16x", "3.24x", "77.84x"}
	b.mergeVisibleIntoSession(append([]string(nil), block...))
	if len(b.session) != len(block) {
		t.Fatalf("session len %d want %d: %v", len(b.session), len(block), b.session)
	}
}

func TestMergeVisibleRepublishThenNewTailOnly(t *testing.T) {
	b := &ScoresBinding{}
	w := []string{"1.00x", "2.00x", "3.00x"}
	b.mergeVisibleIntoSession(w)
	b.mergeVisibleIntoSession(append([]string(nil), w...))
	b.mergeVisibleIntoSession([]string{"2.00x", "3.00x", "4.00x"})
	if len(b.session) != 1 || b.session[0] != "4.00x" {
		t.Fatalf("session %v", b.session)
	}
}

func TestMergeVisiblePast80PillRollingWindow(t *testing.T) {
	b := &ScoresBinding{}
	window := make([]string, 80)
	for i := 0; i < 80; i++ {
		window[i] = fmt.Sprintf("%.2fx", 1.01+float64(i)*0.01)
	}
	b.mergeVisibleIntoSession(window)
	if len(b.session) != 0 {
		t.Fatalf("baseline grew session to %d, want 0", len(b.session))
	}
	for round := 80; round < 120; round++ {
		nextPill := fmt.Sprintf("%.2fx", 1.01+float64(round)*0.01)
		window = append([]string{nextPill}, window[:79]...)
		b.mergeVisibleIntoSession(window)
	}
	if len(b.session) != 40 {
		t.Fatalf("session len %d want 40", len(b.session))
	}
	if b.session[39] != fmt.Sprintf("%.2fx", 1.01+119*0.01) {
		t.Fatalf("last score %q", b.session[39])
	}
}

func TestMergeVisibleResyncsAfterLargeGapWhenLiveAdvances(t *testing.T) {
	b := &ScoresBinding{}
	initial := make([]string, 80)
	for i := 0; i < 80; i++ {
		initial[i] = fmt.Sprintf("%.2fx", 1.01+float64(i)*0.01)
	}
	b.mergeVisibleIntoSession(initial)

	// Completely disjoint window after a long gap (e.g. >80 rounds elapsed).
	jumped := make([]string, 80)
	for i := 0; i < 80; i++ {
		jumped[i] = fmt.Sprintf("%.2fx", 10.01+float64(i)*0.01)
	}
	// First read of jumped window does not bulk-append or poison lastVisible.
	b.mergeVisibleIntoSession(jumped)
	if len(b.session) != 0 {
		t.Fatalf("first jumped read grew session to %d, want 0", len(b.session))
	}
	if !slicesEqual(b.lastVisible, initial) {
		t.Fatalf("first jumped read poisoned lastVisible")
	}

	// Second read with one new round confirms the jumped window is actively advancing.
	jumpedNext := append([]string{"25.50x"}, jumped[:79]...)
	b.mergeVisibleIntoSession(jumpedNext)
	if len(b.session) != 1 || b.session[0] != "25.50x" {
		t.Fatalf("resync failed: len %d session %v", len(b.session), b.session)
	}
	if !slicesEqual(b.lastVisible, jumpedNext) {
		t.Fatalf("lastVisible did not update after confirmed advance")
	}

	// Subsequent rounds now align normally against the resynced lastVisible.
	jumpedThird := append([]string{"30.00x"}, jumpedNext[:79]...)
	b.mergeVisibleIntoSession(jumpedThird)
	if len(b.session) != 2 || b.session[1] != "30.00x" {
		t.Fatalf("post-resync round failed: len %d session %v", len(b.session), b.session)
	}
}

func TestMergeVisibleRepeatedFrozenStaleDoesNotPoison(t *testing.T) {
	b := &ScoresBinding{}
	fresh := []string{"1.00x", "2.00x", "3.00x", "4.00x", "5.00x", "6.00x", "7.00x", "8.00x", "9.00x"}
	b.mergeVisibleIntoSession(fresh)
	stale := []string{"9.90x", "8.80x", "7.70x", "6.60x", "5.50x", "4.40x", "3.30x", "2.20x", "1.10x"}
	b.mergeVisibleIntoSession(stale)
	b.mergeVisibleIntoSession(stale)
	if !slicesEqual(b.lastVisible, fresh) {
		t.Fatalf("repeated frozen stale poisoned lastVisible: %v", b.lastVisible)
	}
	if len(b.session) != 0 {
		t.Fatalf("repeated frozen stale grew session: %v", b.session)
	}
}

func TestLuckyJetFiltersPlaceholdersAndDeduplicates(t *testing.T) {
	b := NewScoresBinding("luckyjet")
	if _, err := b.SnapshotJSON(); err == nil || !strings.Contains(err.Error(), "luckyjet not ready") {
		t.Fatalf("expected luckyjet not ready, got %v", err)
	}
	b.BeginSessionRecording()
	// Initial pre-load strip with an in-flight "?" placeholder.
	b.mergeVisibleIntoSession([]string{"?", "1.50x", "2.10x"})
	if len(b.session) != 0 {
		t.Fatalf("pre-load history leaked: %v", b.session)
	}
	// Another "?" appears without a completed round -> ignored.
	b.mergeVisibleIntoSession([]string{"?", "1.50x", "2.10x"})
	if len(b.session) != 0 {
		t.Fatalf("placeholder grew session: %v", b.session)
	}
	// New live round completed (prepended on left) + same snapshot pushed again (deduplicated).
	b.mergeVisibleIntoSession([]string{"?", "1.15x", "1.50x", "2.10x"})
	b.mergeVisibleIntoSession([]string{"?", "1.15x", "1.50x", "2.10x"})
	b.mergeVisibleIntoSession([]string{"1.25x", "1.15x", "1.50x", "2.10x"})
	if !slicesEqual(b.session, []string{"1.15x", "1.25x"}) {
		t.Fatalf("expected [1.15x 1.25x], got %v", b.session)
	}
	if !strings.Contains(readScoresJS, `if (!scores) return "";`) {
		t.Fatalf("readScoresJS missing valid JS guard: %s", readScoresJS)
	}
	if !strings.Contains(readLuckyJetScoresJS, `if (!scores) return "";`) {
		t.Fatalf("readLuckyJetScoresJS missing valid JS guard: %s", readLuckyJetScoresJS)
	}
}
