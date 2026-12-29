package show

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"songarooni/config"
)

func TestHandleImagesServesFromParentDir(t *testing.T) {
	parentDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parentDir, "song-one"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parentDir, "song-one", "1.png"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{MediaDir: parentDir, ControlPanelPort: 8080}, nil)
	req := httptest.NewRequest("GET", "/images/song-one/1.png", nil)
	w := httptest.NewRecorder()
	s.handleImages(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if w.Body.String() != "fake" {
		t.Fatalf("expected the file's contents, got %q", w.Body.String())
	}
}

// mediamtx is never actually running in tests, so mediamtxPathReady can
// never confirm a camera is ready — cameraNeverReady must still signal once
// its grace window elapses, treating "can't tell" the same as "not ready".
// cameraNeverReadyGrace/cameraReadyPollInterval are overridden here (they're
// vars for exactly this reason) so the test doesn't have to wait out the
// real multi-second production grace window.
func TestCameraNeverReadySignalsAfterGraceWhenMediamtxUnreachable(t *testing.T) {
	origGrace, origPoll := cameraNeverReadyGrace, cameraReadyPollInterval
	cameraNeverReadyGrace = 50 * time.Millisecond
	cameraReadyPollInterval = 10 * time.Millisecond
	defer func() { cameraNeverReadyGrace, cameraReadyPollInterval = origGrace, origPoll }()

	ch := cameraNeverReady(context.Background(), "nonexistent-camera")
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("expected a signal once the grace window elapsed with mediamtx unreachable")
	}
}

// If ctx is canceled before the grace window elapses, cameraNeverReady must
// return without signaling — displayData's own ctx.Done() case already
// covers shutdown; a stray late send here would be a leak, not a feature.
//
// Deliberately does not override cameraNeverReadyGrace/cameraReadyPollInterval
// (unlike the test above): ctx.Done() wins cameraNeverReady's inner select
// immediately regardless of their value, since cancel() happens before the
// goroutine ever reaches it — so there's no need to touch those shared vars
// here, and nothing for this test to race against the goroutine's own reads
// of them.
func TestCameraNeverReadyStopsSilentlyWhenCtxCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := cameraNeverReady(ctx, "nonexistent-camera")
	cancel()

	select {
	case <-ch:
		t.Fatal("expected no signal when ctx is canceled before the grace window elapses")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestEmbeddedIndexPageServes(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(webAssets))

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("expected text/html, got %q", ct)
	}
}
