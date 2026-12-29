package show

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"songarooni/config"
	"songarooni/data"
)

// writeSlideFile creates a real file under parentDir/subdir/name — GetFeatures
// resolves each feature's items from real disk, so these fixtures need to
// actually exist.
func writeSlideFile(t *testing.T, parentDir, subdir, name string) {
	t.Helper()
	dir := filepath.Join(parentDir, subdir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
}

func recvItemOrTimeout(t *testing.T, ch <-chan data.FeatureItem) data.FeatureItem {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for a push on featureItemChan")
		return data.FeatureItem{}
	}
}

func recvItemOrTimeoutAfter(t *testing.T, ch <-chan data.FeatureItem, within time.Duration) data.FeatureItem {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(within):
		t.Fatal("timed out waiting for a push on featureItemChan")
		return data.FeatureItem{}
	}
}

func expectNoItemPush(t *testing.T, ch <-chan data.FeatureItem, within time.Duration) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("expected no push, got %+v", got)
	case <-time.After(within):
	}
}

func TestShowPushesFirstFeatureAndFirstItem(t *testing.T) {
	parentDir := t.TempDir()
	writeSlideFile(t, parentDir, "song-one", "a.png")

	d := &data.Data{
		Dir:                  parentDir,
		SlideIntervalSeconds: 50 * time.Millisecond,
		Features:             []data.Feature{{Name: "song-one", Dir: "song-one"}},
	}
	s := New(config.Config{MediaDir: parentDir, SlideIntervalSeconds: 50 * time.Millisecond, ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"song-one"}})

	select {
	case f := <-s.featureChan:
		if f.Name != "song-one" {
			t.Fatalf("expected feature push for song-one, got %+v", f)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for a push on featureChan")
	}

	want := filepath.Join("song-one", "a.png")
	if got := recvItemOrTimeout(t, s.featureItemChan); got.Path != want {
		t.Fatalf("expected %q, got %q", want, got.Path)
	}
}

// A second Show call (a new channel) must cancel whatever deck was
// previously cycling rather than leaving it running alongside the new one.
func TestShowCancelsPreviousCycle(t *testing.T) {
	parentDir := t.TempDir()
	writeSlideFile(t, parentDir, "song-one", "a.png")
	writeSlideFile(t, parentDir, "song-two", "x.png")

	d := &data.Data{
		Dir:                  parentDir,
		SlideIntervalSeconds: time.Second,
		Features: []data.Feature{
			{Name: "song-one", Dir: "song-one"},
			{Name: "song-two", Dir: "song-two"},
		},
	}
	s := New(config.Config{MediaDir: parentDir, SlideIntervalSeconds: time.Second, ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"song-one"}})
	recvItemOrTimeout(t, s.featureItemChan) // consume song-one's first push

	s.Show(&config.Channel{Name: "ch2", Data: []string{"song-two"}})
	want := filepath.Join("song-two", "x.png")
	if got := recvItemOrTimeout(t, s.featureItemChan); got.Path != want {
		t.Fatalf("expected the new deck's slide %q, got %q", want, got.Path)
	}
}

// A channel whose Data entries don't resolve to any known feature must no-op
// safely — no push, no panic — rather than cycling a zero-length deck.
func TestShowHandlesUnknownFeatureNames(t *testing.T) {
	d := &data.Data{}
	s := New(config.Config{ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"no-such-feature"}}) // must not panic

	expectNoItemPush(t, s.featureItemChan, 200*time.Millisecond)
}

// A feature whose directory doesn't exist makes GetFeatures return an
// error; Show must log and return rather than starting cycle() on a
// half-resolved deck.
func TestShowDoesNotPanicWhenFeatureDirMissing(t *testing.T) {
	d := &data.Data{
		Dir:                  t.TempDir(),
		SlideIntervalSeconds: time.Second,
		Features:             []data.Feature{{Name: "song-one", Dir: "does-not-exist"}},
	}
	s := New(config.Config{ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"song-one"}}) // must not panic

	expectNoItemPush(t, s.featureItemChan, 200*time.Millisecond)
}

// Regression test for the panic this review caught: a feature whose
// directory exists but holds zero files resolves to an empty FeatureItems
// slice (not an error — only a missing directory errors). cycle() must skip
// it and move on to the next feature rather than indexing FeatureItems[0]
// on an empty slice.
func TestShowSkipsEmptyFeatureAndContinuesToNextFeature(t *testing.T) {
	parentDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parentDir, "empty-feature"), 0755); err != nil {
		t.Fatal(err)
	}
	writeSlideFile(t, parentDir, "song-one", "a.png")

	d := &data.Data{
		Dir:                  parentDir,
		SlideIntervalSeconds: 50 * time.Millisecond,
		Features: []data.Feature{
			{Name: "empty-feature", Dir: "empty-feature"},
			{Name: "song-one", Dir: "song-one"},
		},
	}
	s := New(config.Config{MediaDir: parentDir, SlideIntervalSeconds: 50 * time.Millisecond, ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"empty-feature", "song-one"}})

	want := filepath.Join("song-one", "a.png")
	if got := recvItemOrTimeout(t, s.featureItemChan); got.Path != want {
		t.Fatalf("expected the empty feature skipped and song-one's slide pushed, got %q", got.Path)
	}
}

// Regression test for the ordering fix: NoAdvance must be checked before
// AdvanceFeatureItemIndex/advanceFeatureIndex run, so reaching a "stop"
// feature actually halts the cycle at that feature instead of wrapping back
// around to the first one.
func TestNoAdvanceStopsCycleWithoutWrappingBack(t *testing.T) {
	parentDir := t.TempDir()
	writeSlideFile(t, parentDir, "song-one", "a.png")
	writeSlideFile(t, parentDir, "stop_signal", "b.png")

	d := &data.Data{
		Dir:                  parentDir,
		SlideIntervalSeconds: 10 * time.Millisecond,
		Features: []data.Feature{
			{Name: "song-one", Dir: "song-one"},
			{Name: "stop_signal", Dir: "stop_signal"},
		},
	}
	s := New(config.Config{MediaDir: parentDir, SlideIntervalSeconds: 10 * time.Millisecond, ControlPanelPort: 8080}, d)

	s.Show(&config.Channel{Name: "ch1", Data: []string{"song-one", "stop_signal"}})

	firstWant := filepath.Join("song-one", "a.png")
	if got := recvItemOrTimeout(t, s.featureItemChan); got.Path != firstWant {
		t.Fatalf("expected %q first, got %q", firstWant, got.Path)
	}
	s.advanceChan <- struct{}{} // simulate the browser's POST /advance ack

	// The dwell between acking and the next push is featureItem.Length
	// (10ms) plus crossfadePadding (1s) — give it generous margin beyond
	// the default 1s recvItemOrTimeout allows.
	secondWant := filepath.Join("stop_signal", "b.png")
	if got := recvItemOrTimeoutAfter(t, s.featureItemChan, crossfadePadding+2*time.Second); got.Path != secondWant {
		t.Fatalf("expected %q second, got %q", secondWant, got.Path)
	}
	s.advanceChan <- struct{}{}

	// If NoAdvance were checked too late (or not at all), cycle() would wrap
	// back around and push song-one's slide again.
	expectNoItemPush(t, s.featureItemChan, 300*time.Millisecond)
}
