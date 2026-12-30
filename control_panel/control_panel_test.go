package control_panel

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"songarooni/config"
	"songarooni/state"
)

// fakeDisplay satisfies show.Display structurally (Controller takes it as
// show.Display) and records the last channel it was asked to show or queue,
// so tests can assert Select/Queue actually drove the display.
type fakeDisplay struct {
	mu          sync.Mutex
	shown       *config.Channel
	queued      *config.Channel
	dequeueFunc func(channel *config.Channel)
}

func (f *fakeDisplay) Show(channel *config.Channel) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = channel
}

func (f *fakeDisplay) Queue(channel *config.Channel, dequeueFunc func(channel *config.Channel)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queued = channel
	f.dequeueFunc = dequeueFunc
}

// Dequeue mirrors Slideshow.Dequeue's atomic take-and-clear behavior, so
// tests exercising Controller.Select's "clear any pending queue" side
// effect see the same before/after state a real Slideshow would produce.
func (f *fakeDisplay) Dequeue() (*config.Channel, func(channel *config.Channel)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	channel, fn := f.queued, f.dequeueFunc
	f.queued, f.dequeueFunc = nil, nil
	return channel, fn
}

func (f *fakeDisplay) lastShown() *config.Channel {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.shown
}

func (f *fakeDisplay) lastQueued() *config.Channel {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queued
}

func testHandler() http.Handler {
	return testHandlerWithConfig(config.Config{})
}

func testHandlerWithConfig(cfg config.Config) http.Handler {
	controller := state.NewController(&fakeDisplay{}, cfg, func() {})
	s := NewControlPanelServer(0, cfg.MediaDir)
	return s.apiHandler(controller)
}

// pngSignature is enough for http.DetectContentType to recognize
// image/png — it only matches the leading magic bytes, not a fully valid
// file, so this is all a sniffing test needs.
var pngSignature = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

func multipartRequest(t *testing.T, field string, files map[string][]byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for name, content := range files {
		part, err := w.CreateFormFile(field, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/candid/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

// The slideshow kiosk page polls these two endpoints cross-origin (it runs
// on its own port), which needs this header or the browser blocks the
// response from JS entirely.
func TestStateAndDataAllowCrossOrigin(t *testing.T) {
	h := testHandler()

	for _, path := range []string{"/api/state", "/api/data"} {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("%s: expected Access-Control-Allow-Origin: *, got %q", path, got)
		}
	}
}

func TestDataReturnsConfiguredChannels(t *testing.T) {
	cfg := config.Config{Channels: []config.Channel{
		{Name: "song-one", Title: "Song One", Data: []string{"song-one"}},
	}}
	h := testHandlerWithConfig(cfg)

	req := httptest.NewRequest("GET", "/api/data", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	var got []config.Channel
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(got) != 1 || got[0].Name != "song-one" {
		t.Fatalf("expected the configured channels back, got %+v", got)
	}
}

func TestSelectInvokesDisplayWithResolvedChannel(t *testing.T) {
	cfg := config.Config{Channels: []config.Channel{
		{Name: "song-one", Title: "Song One", Data: []string{"song-one"}},
	}}
	display := &fakeDisplay{}
	controller := state.NewController(display, cfg, func() {})
	s := NewControlPanelServer(0, cfg.MediaDir)
	h := s.apiHandler(controller)

	body, _ := json.Marshal(map[string]string{"name": "song-one"})
	req := httptest.NewRequest("POST", "/api/select", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := display.lastShown(); got == nil || got.Name != "song-one" {
		t.Fatalf("expected display.Show called with channel %q, got %+v", "song-one", got)
	}
}

func TestSelectUnknownChannelReturnsBadRequest(t *testing.T) {
	h := testHandlerWithConfig(config.Config{})

	body, _ := json.Marshal(map[string]string{"name": "no-such-channel"})
	req := httptest.NewRequest("POST", "/api/select", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unknown channel name, got %d: %s", w.Code, w.Body.String())
	}
}

func TestSelectRequiresNameInBody(t *testing.T) {
	h := testHandlerWithConfig(config.Config{})

	req := httptest.NewRequest("POST", "/api/select", bytes.NewReader([]byte(`{}`)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when name is missing, got %d: %s", w.Code, w.Body.String())
	}
}

func TestQueueInvokesDisplayQueueWithResolvedChannel(t *testing.T) {
	cfg := config.Config{Channels: []config.Channel{
		{Name: "song-one", Title: "Song One", Data: []string{"song-one"}},
	}}
	display := &fakeDisplay{}
	controller := state.NewController(display, cfg, func() {})
	s := NewControlPanelServer(0, cfg.MediaDir)
	h := s.apiHandler(controller)

	body, _ := json.Marshal(map[string]string{"name": "song-one"})
	req := httptest.NewRequest("POST", "/api/queue", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := display.lastQueued(); got == nil || got.Name != "song-one" {
		t.Fatalf("expected display.Queue called with channel %q, got %+v", "song-one", got)
	}

	var got struct {
		Queued config.Channel `json:"queued"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.Queued.Name != "song-one" {
		t.Fatalf("expected the response state to reflect the queued channel, got %+v", got)
	}
}

func TestQueueUnknownChannelReturnsBadRequest(t *testing.T) {
	h := testHandlerWithConfig(config.Config{})

	body, _ := json.Marshal(map[string]string{"name": "no-such-channel"})
	req := httptest.NewRequest("POST", "/api/queue", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unknown channel name, got %d: %s", w.Code, w.Body.String())
	}
}

func TestQueueRequiresNameInBody(t *testing.T) {
	h := testHandlerWithConfig(config.Config{})

	req := httptest.NewRequest("POST", "/api/queue", bytes.NewReader([]byte(`{}`)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when name is missing, got %d: %s", w.Code, w.Body.String())
	}
}

// Select's own doc comment says it clears any queued channel when a new
// selection is made — confirm that actually reaches the display (not just
// the controller's own state), matching Slideshow.Dequeue being invoked.
func TestSelectDequeuesPendingQueue(t *testing.T) {
	cfg := config.Config{Channels: []config.Channel{
		{Name: "song-one", Data: []string{"song-one"}},
		{Name: "song-two", Data: []string{"song-two"}},
	}}
	display := &fakeDisplay{}
	controller := state.NewController(display, cfg, func() {})
	s := NewControlPanelServer(0, cfg.MediaDir)
	h := s.apiHandler(controller)

	queueBody, _ := json.Marshal(map[string]string{"name": "song-two"})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/queue", bytes.NewReader(queueBody)))
	if display.lastQueued() == nil {
		t.Fatal("setup: expected song-two queued before selecting")
	}

	selectBody, _ := json.Marshal(map[string]string{"name": "song-one"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/select", bytes.NewReader(selectBody)))

	if got := display.lastQueued(); got != nil {
		t.Fatalf("expected Select to have dequeued the pending channel from the display, got %+v", got)
	}
	var got struct {
		Queued config.Channel `json:"queued"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.Queued.Name != "" {
		t.Fatalf("expected the response state to show nothing queued, got %+v", got)
	}
}

func TestShutdownCallsConfiguredShutdownFunc(t *testing.T) {
	called := make(chan struct{}, 1)
	controller := state.NewController(&fakeDisplay{}, config.Config{}, func() { called <- struct{}{} })
	s := NewControlPanelServer(0, "")
	h := s.apiHandler(controller)

	req := httptest.NewRequest("DELETE", "/api/shutdown", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	select {
	case <-called:
	default:
		t.Fatal("expected the configured shutdown func to be invoked")
	}
}

func TestCandidUploadSavesValidImage(t *testing.T) {
	mediaDir := t.TempDir()
	h := testHandlerWithConfig(config.Config{MediaDir: mediaDir})

	req := multipartRequest(t, "photos", map[string][]byte{"photo.jpg": pngSignature})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		Saved  int      `json:"saved"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.Saved != 1 || len(got.Errors) != 0 {
		t.Fatalf("expected 1 saved, 0 errors, got %+v", got)
	}

	entries, err := os.ReadDir(filepath.Join(mediaDir, "candids"))
	if err != nil {
		t.Fatalf("reading candid dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 file written to media_dir/candids, got %d", len(entries))
	}
	if filepath.Ext(entries[0].Name()) != ".png" {
		t.Fatalf("expected the sniffed .png extension (not the client's claimed .jpg), got %q", entries[0].Name())
	}
}

func TestCandidUploadRejectsUnsupportedFileType(t *testing.T) {
	mediaDir := t.TempDir()
	h := testHandlerWithConfig(config.Config{MediaDir: mediaDir})

	req := multipartRequest(t, "photos", map[string][]byte{"notes.txt": []byte("just some text, not an image")})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when nothing in the batch is a supported image, got %d: %s", w.Code, w.Body.String())
	}

	entries, _ := os.ReadDir(filepath.Join(mediaDir, "candids"))
	if len(entries) != 0 {
		t.Fatalf("expected nothing written for an unsupported file type, got %d entries", len(entries))
	}
}

func TestCandidUploadRequiresAtLeastOneFile(t *testing.T) {
	h := testHandlerWithConfig(config.Config{MediaDir: t.TempDir()})

	req := multipartRequest(t, "photos", map[string][]byte{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a request with no files, got %d", w.Code)
	}
}

// One bad file in a multi-file batch shouldn't sink the good ones — a real
// scenario here, since a single picker trip can hand over several files at
// once.
func TestCandidUploadSavesGoodFilesDespiteOneBadOne(t *testing.T) {
	mediaDir := t.TempDir()
	h := testHandlerWithConfig(config.Config{MediaDir: mediaDir})

	req := multipartRequest(t, "photos", map[string][]byte{
		"good.jpg": pngSignature,
		"bad.txt":  []byte("not an image"),
	})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 since at least one file saved, got %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		Saved  int      `json:"saved"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.Saved != 1 || len(got.Errors) != 1 {
		t.Fatalf("expected 1 saved and 1 reported error, got %+v", got)
	}
}
