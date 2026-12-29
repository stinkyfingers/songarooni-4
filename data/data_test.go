package data

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"songarooni/config"
)

func writeFile(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDataLoadsOneFeaturePerMediaDirEntry(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "fake")
	writeFile(t, filepath.Join(mediaDir, "song-two", "b.png"), "fake")

	d, err := LoadData(config.Config{MediaDir: mediaDir})
	if err != nil {
		t.Fatalf("LoadData: %v", err)
	}

	names := map[string]bool{}
	for _, f := range d.Features {
		names[f.Name] = true
	}
	if !names["song-one"] || !names["song-two"] {
		t.Fatalf("expected a feature for each media dir entry, got %+v", d.Features)
	}
}

func TestLoadDataErrorsWhenMediaDirMissing(t *testing.T) {
	_, err := LoadData(config.Config{MediaDir: filepath.Join(t.TempDir(), "does-not-exist")})
	if err == nil {
		t.Fatal("expected an error when MediaDir does not exist")
	}
}

func TestLoadDataPurgesCandidContents(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "candids", "old-photo.jpg"), "stale")

	if _, err := LoadData(config.Config{MediaDir: mediaDir}); err != nil {
		t.Fatalf("LoadData: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(mediaDir, "candids"))
	if err != nil {
		t.Fatalf("reading candids dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected candids' contents purged on load, got %d entries", len(entries))
	}
}

func TestLoadDataAddsLiveVideoFeatureWithOneItemPerCamera(t *testing.T) {
	mediaDir := t.TempDir()
	cfg := config.Config{
		MediaDir:                 mediaDir,
		LiveVideoIntervalSeconds: 20 * time.Second,
		Cameras: []config.CameraConfig{
			{Name: "front"},
			{Name: "back"},
		},
	}

	d, err := LoadData(cfg)
	if err != nil {
		t.Fatalf("LoadData: %v", err)
	}

	live, err := d.FindFeature("live_video")
	if err != nil {
		t.Fatalf("FindFeature(live_video): %v", err)
	}
	if len(live.FeatureItems) != 2 {
		t.Fatalf("expected one feature item per camera, got %+v", live.FeatureItems)
	}
	want := map[string]bool{"live_video:front": true, "live_video:back": true}
	for _, item := range live.FeatureItems {
		if !want[item.Path] {
			t.Fatalf("unexpected live_video item path %q", item.Path)
		}
		if item.Length != cfg.LiveVideoIntervalSeconds {
			t.Fatalf("expected length %v, got %v", cfg.LiveVideoIntervalSeconds, item.Length)
		}
	}
}

func TestLoadDataAddsLiveVideoFeatureEvenWithNoCameras(t *testing.T) {
	mediaDir := t.TempDir()
	d, err := LoadData(config.Config{MediaDir: mediaDir})
	if err != nil {
		t.Fatalf("LoadData: %v", err)
	}
	live, err := d.FindFeature("live_video")
	if err != nil {
		t.Fatalf("FindFeature(live_video): %v", err)
	}
	if len(live.FeatureItems) != 0 {
		t.Fatalf("expected no live_video items with no cameras configured, got %+v", live.FeatureItems)
	}
}

func TestPurgeCategoryNoopWhenDirMissing(t *testing.T) {
	d := &Data{}
	if err := d.PurgeCategory(t.TempDir(), "does-not-exist"); err != nil {
		t.Fatalf("expected no error for a missing category dir, got %v", err)
	}
}

func TestPurgeCategoryRemovesFilesButKeepsDir(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "candid", "a.jpg"), "")
	writeFile(t, filepath.Join(mediaDir, "candid", "b.jpg"), "")

	d := &Data{}
	if err := d.PurgeCategory(mediaDir, "candid"); err != nil {
		t.Fatalf("PurgeCategory: %v", err)
	}

	info, err := os.Stat(filepath.Join(mediaDir, "candid"))
	if err != nil || !info.IsDir() {
		t.Fatalf("expected the candid dir itself to remain, got err=%v info=%v", err, info)
	}
	entries, err := os.ReadDir(filepath.Join(mediaDir, "candid"))
	if err != nil {
		t.Fatalf("reading candid dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected all files purged, got %d entries", len(entries))
	}
}

func TestFindFeatureReturnsMatchByName(t *testing.T) {
	d := &Data{Features: []Feature{{Name: "song-one"}, {Name: "song-two"}}}
	f, err := d.FindFeature("song-two")
	if err != nil {
		t.Fatalf("FindFeature: %v", err)
	}
	if f.Name != "song-two" {
		t.Fatalf("expected song-two, got %+v", f)
	}
}

func TestFindFeatureErrorsWhenNotFound(t *testing.T) {
	d := &Data{Features: []Feature{{Name: "song-one"}}}
	if _, err := d.FindFeature("no-such-feature"); err == nil {
		t.Fatal("expected an error for an unknown feature name")
	}
}

func TestGetFeaturesResolvesNamedFeaturesInChannelOrder(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "fake")
	writeFile(t, filepath.Join(mediaDir, "song-two", "b.png"), "fake")

	d := &Data{
		Dir:                  mediaDir,
		SlideIntervalSeconds: time.Second,
		Features: []Feature{
			{Name: "song-one", Dir: "song-one"},
			{Name: "song-two", Dir: "song-two"},
		},
	}
	channel := &config.Channel{Name: "ch1", Data: []string{"song-two", "song-one"}}

	features, err := d.GetFeatures(channel)
	if err != nil {
		t.Fatalf("GetFeatures: %v", err)
	}
	if len(features) != 2 || features[0].Name != "song-two" || features[1].Name != "song-one" {
		t.Fatalf("expected [song-two song-one] in that order, got %+v", features)
	}
	if len(features[0].FeatureItems) != 1 || len(features[1].FeatureItems) != 1 {
		t.Fatalf("expected each resolved feature's items populated, got %+v", features)
	}
}

func TestGetFeaturesSkipsUnknownFeatureName(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "fake")

	d := &Data{
		Dir:                  mediaDir,
		SlideIntervalSeconds: time.Second,
		Features:             []Feature{{Name: "song-one", Dir: "song-one"}},
	}
	channel := &config.Channel{Name: "ch1", Data: []string{"no-such-feature", "song-one"}}

	features, err := d.GetFeatures(channel)
	if err != nil {
		t.Fatalf("GetFeatures: %v", err)
	}
	if len(features) != 1 || features[0].Name != "song-one" {
		t.Fatalf("expected the unknown name skipped and song-one kept, got %+v", features)
	}
}

func TestGetFeaturesErrorsWhenAFeatureDirIsMissing(t *testing.T) {
	mediaDir := t.TempDir()
	d := &Data{
		Dir:                  mediaDir,
		SlideIntervalSeconds: time.Second,
		Features:             []Feature{{Name: "song-one", Dir: "does-not-exist"}},
	}
	channel := &config.Channel{Name: "ch1", Data: []string{"song-one"}}

	if _, err := d.GetFeatures(channel); err == nil {
		t.Fatal("expected an error when a referenced feature's directory is missing")
	}
}

func TestFeatureGetFeatureItemsSkipsDiskForLiveVideo(t *testing.T) {
	f := &Feature{Name: "live_video", FeatureItems: []FeatureItem{{Path: "live_video:front"}}}
	// mediaDir deliberately doesn't exist — live_video must never touch disk.
	if err := f.GetFeatureItems(filepath.Join(t.TempDir(), "does-not-exist"), time.Second); err != nil {
		t.Fatalf("expected live_video to skip disk entirely, got %v", err)
	}
	if len(f.FeatureItems) != 1 {
		t.Fatalf("expected the existing synthetic items left untouched, got %+v", f.FeatureItems)
	}
}

func TestFeatureGetFeatureItemsBuildsRelativePathsWithDefaultLength(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "fake")
	writeFile(t, filepath.Join(mediaDir, "song-one", "b.jpg"), "fake")

	f := &Feature{Name: "song-one", Dir: "song-one"}
	if err := f.GetFeatureItems(mediaDir, 5*time.Second); err != nil {
		t.Fatalf("GetFeatureItems: %v", err)
	}
	if len(f.FeatureItems) != 2 {
		t.Fatalf("expected 2 feature items, got %+v", f.FeatureItems)
	}
	for _, item := range f.FeatureItems {
		if item.Length != 5*time.Second {
			t.Fatalf("expected the default length for a non-video file, got %v", item.Length)
		}
		dir, _ := filepath.Split(item.Path)
		if filepath.Clean(dir) != "song-one" {
			t.Fatalf("expected a path relative to mediaDir under song-one, got %q", item.Path)
		}
	}
}

// Reproduces the macOS AppleDouble sidecar files Finder writes alongside
// every real file (and folder) when copying to a non-HFS+/APFS filesystem
// (a FAT32/exFAT USB drive, which is how media actually gets onto the Pi)
// — "._1.jpg" alongside "1.jpg", plus the ever-present ".DS_Store". They
// keep a plausible-looking name but aren't real slides, so they must never
// be treated as one.
func TestFeatureGetFeatureItemsSkipsHiddenFiles(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "real image bytes")
	writeFile(t, filepath.Join(mediaDir, "song-one", "._a.png"), "AppleDouble metadata, not an image")
	writeFile(t, filepath.Join(mediaDir, "song-one", ".DS_Store"), "")

	f := &Feature{Name: "song-one", Dir: "song-one"}
	if err := f.GetFeatureItems(mediaDir, time.Second); err != nil {
		t.Fatalf("GetFeatureItems: %v", err)
	}
	if len(f.FeatureItems) != 1 || f.FeatureItems[0].Path != filepath.Join("song-one", "a.png") {
		t.Fatalf("expected only the real image, got %+v", f.FeatureItems)
	}
}

// A directory nested inside a feature's own dir (e.g. a leftover empty
// folder, or an editor's own metadata dir) must never be treated as a
// slide — only files are valid FeatureItems.
func TestFeatureGetFeatureItemsSkipsSubdirectories(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "a.png"), "real image bytes")
	if err := os.MkdirAll(filepath.Join(mediaDir, "song-one", "leftover-subdir"), 0755); err != nil {
		t.Fatal(err)
	}

	f := &Feature{Name: "song-one", Dir: "song-one"}
	if err := f.GetFeatureItems(mediaDir, time.Second); err != nil {
		t.Fatalf("GetFeatureItems: %v", err)
	}
	if len(f.FeatureItems) != 1 || f.FeatureItems[0].Path != filepath.Join("song-one", "a.png") {
		t.Fatalf("expected the subdirectory skipped, got %+v", f.FeatureItems)
	}
}

func TestFeatureGetFeatureItemsErrorsWhenDirMissing(t *testing.T) {
	f := &Feature{Name: "song-one", Dir: "does-not-exist"}
	if err := f.GetFeatureItems(t.TempDir(), time.Second); err == nil {
		t.Fatal("expected an error for a missing feature directory")
	}
}

// box/mvhdV0 are defined in mp4_test.go (same package) and build a minimal
// valid MP4 whose duration MP4Duration can actually parse.
func writeMinimalMP4(t *testing.T, path string, timescale, duration uint32) {
	t.Helper()
	ftyp := box("ftyp", []byte("isom"))
	moov := box("moov", box("mvhd", mvhdV0(timescale, duration)))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(ftyp, moov...), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestFeatureGetFeatureItemsUsesComputedDurationForMP4(t *testing.T) {
	mediaDir := t.TempDir()
	writeMinimalMP4(t, filepath.Join(mediaDir, "song-one", "clip.mp4"), 1000, 4000)

	f := &Feature{Name: "song-one", Dir: "song-one"}
	if err := f.GetFeatureItems(mediaDir, time.Hour); err != nil {
		t.Fatalf("GetFeatureItems: %v", err)
	}
	if len(f.FeatureItems) != 1 {
		t.Fatalf("expected 1 feature item, got %+v", f.FeatureItems)
	}
	if want := 4 * time.Second; f.FeatureItems[0].Length != want {
		t.Fatalf("expected the mp4's own computed duration %v (not the default), got %v", want, f.FeatureItems[0].Length)
	}
}

func TestFeatureGetFeatureItemsErrorsOnUnparseableMP4(t *testing.T) {
	mediaDir := t.TempDir()
	writeFile(t, filepath.Join(mediaDir, "song-one", "broken.mp4"), "not a real mp4")

	f := &Feature{Name: "song-one", Dir: "song-one"}
	if err := f.GetFeatureItems(mediaDir, time.Second); err == nil {
		t.Fatal("expected an error for an unparseable mp4")
	}
}

func TestFeatureItemIsVideo(t *testing.T) {
	cases := map[string]bool{
		"song-one/clip.mp4": true,
		"song-one/a.png":    false,
		"song-one/b.jpg":    false,
		"song-one/c.jpeg":   false,
		"song-one/d.gif":    false,
		"song-one/unknown":  false,
	}
	for path, want := range cases {
		item := FeatureItem{Path: path}
		if got := item.IsVideo(); got != want {
			t.Errorf("IsVideo(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestAdvanceFeatureItemIndexWraps(t *testing.T) {
	f := &Feature{FeatureItems: []FeatureItem{{}, {}, {}}}
	if f.FeatureItemIndex != 0 {
		t.Fatalf("expected a fresh Feature to start at index 0, got %d", f.FeatureItemIndex)
	}
	f.AdvanceFeatureItemIndex()
	if f.FeatureItemIndex != 1 {
		t.Fatalf("expected index 1, got %d", f.FeatureItemIndex)
	}
	f.AdvanceFeatureItemIndex()
	f.AdvanceFeatureItemIndex()
	if f.FeatureItemIndex != 0 {
		t.Fatalf("expected the index to wrap back to 0, got %d", f.FeatureItemIndex)
	}
}

func TestFeatureNoAdvance(t *testing.T) {
	cases := map[string]bool{
		"stop":        true,
		"stop_signal": true,
		"stopmotion":  true, // HasPrefix match is deliberate — "stop*" is treated as the keyword family
		"song-one":    false,
		"default":     false,
		"":            false,
	}
	for name, want := range cases {
		f := &Feature{Name: name}
		if got := f.NoAdvance(); got != want {
			t.Errorf("NoAdvance() for Name=%q = %v, want %v", name, got, want)
		}
	}
}
