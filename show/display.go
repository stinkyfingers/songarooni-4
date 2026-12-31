package show

import (
	"context"
	"log"
	"strings"
	"time"

	"songarooni/config"
	"songarooni/data"
)

type Display interface {
	Show(channel *config.Channel)
	Queue(channel *config.Channel, dequeueFunc func(channel *config.Channel))
	Dequeue() (*config.Channel, func(channel *config.Channel))
}

// noopDequeue is Dequeue's zero-value callback — it lets Show's wrapper
// goroutine call whatever Dequeue returns unconditionally, without a nil
// check, when nothing was ever queued.
var noopDequeue = func(*config.Channel) {}

// crossfadePadding is added to every slide's dwell time, matching the
// client's own crossfade transition length — without it the next slide
// would start loading/revealing before the current one finishes fading
// out.
const crossfadePadding = 1 * time.Second

const videoFadePadding = 1 * time.Second

// maxRevealWait caps how long displayData waits for the browser's
// POST /advance before giving up and moving on anyway.
const maxRevealWait = 10 * time.Second

// liveVideoPathPrefix prefixes the sentinel FeatureItem.Path for every
// live camera feed — data.Feature's "live_video" category builds one
// "live_video:<camera-name>" item per configured camera (see
// data/data.go's GetFeatureItems), and show/web/app.js's own
// LIVE_VIDEO_PATH_PREFIX parses the same convention. Kept in sync across
// both by convention.
const liveVideoPathPrefix = "live_video:"

// Show implements state.Display: it looks up id's already-resolved slide
// deck (see LoadJSON/GetFeatureItems) and starts cycling it, pushing each
// slide's URL to every connected SSE client.
func (s *Slideshow) Show(channel *config.Channel) {
	features, err := s.data.GetFeatures(channel)
	if err != nil {
		log.Printf("display: error resolving channel %s: %v", channel.Name, err)
		return
	}
	// set channel fields on feature items
	for i := range features {
		for j := range features[i].FeatureItems {
			features[i].FeatureItems[j].Unmuted = channel.Unmuted
			features[i].FeatureItems[j].Overlay = channel.Overlay
		}
	}

	s.showMu.Lock()
	if s.cancelShow != nil {
		s.cancelShow()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancelShow = cancel
	s.showMu.Unlock()

	go func() {
		stoppedAtEnd := s.cycle(ctx, features)
		if !stoppedAtEnd {
			return // superseded by a newer Show() call — nothing to resume
		}
		if queue, onDequeue := s.Dequeue(); queue != nil {
			log.Printf("display: dequeued channel %s, starting its show", queue.Name)
			s.Show(queue)
			onDequeue(queue) // the exact callback captured alongside this exact channel
		}
	}()

}

// cycle pushes deck's slides to featureItemChan one at a time, holding each on
// screen for its own dwell duration (see dwell) before moving to the next,
// until ctx is done. It reports whether it stopped because a NoAdvance
// ("stop") feature was reached — the only case that should resume a queued
// channel — as opposed to ctx being canceled by a newer Show() call
// superseding it, in which case there's nothing to resume.
func (s *Slideshow) cycle(ctx context.Context, features []data.Feature) bool {
	if len(features) == 0 {
		return false
	}
	featureIndex := 0
	advanceFeatureIndex := func() {
		featureIndex = (featureIndex + 1) % len(features)
	}

	for {
		if len(features) <= featureIndex {
			featureIndex = 0
		}
		feature := features[featureIndex]
		select {
		case s.featureChan <- feature:
		default:
			// Drop the stale value so the channel always holds the latest
			// feature rather than piling up blocked senders if no SSE
			// client is currently reading it.
			select {
			case <-s.featureChan:
			default:
			}
			s.featureChan <- feature
		}
		if len(feature.FeatureItems) == 0 {
			log.Printf("display: feature %s has no slides, skipping", feature.Name)
			advanceFeatureIndex()
			time.Sleep(time.Millisecond * 500) // a slight breather for the case of a runaway loop
			continue
		}
		if len(feature.FeatureItems) <= feature.FeatureItemIndex {
			feature.FeatureItemIndex = 0
		}
		featureItem := features[featureIndex].FeatureItems[feature.FeatureItemIndex]

		if !s.displayData(ctx, featureItem) {
			return false // ctx was canceled (or the path was unjoinable) — stop the goroutine, same as the old inline return did
		}
		// Pause on featureItem
		if feature.NoAdvance() {
			log.Println("display: stop feature reached, stopping channel cycle")
			return true
		}

		feature.AdvanceFeatureItemIndex()
		features[featureIndex] = feature
		advanceFeatureIndex()
	}
}

// displayData pushes data featureItem's URL, waits for the browser to actually reveal
// it (POST /advance — see app.js's reveal() and its load-error path,
// which both call it), and only then dwells for data's own duration.
func (s *Slideshow) displayData(ctx context.Context, featureItem data.FeatureItem) bool {
	fadePadding := crossfadePadding
	if featureItem.IsVideo() {
		fadePadding = videoFadePadding
	}
	select {
	case s.featureItemChan <- featureItem:
	case <-ctx.Done():
		return false
	}

	// Discard any stale signal left over from a previous slide (e.g. a
	// late POST that arrived after we'd already given up waiting for it)
	// so it can't short-circuit this slide's own wait below.
	select {
	case <-s.advanceChan:
	default:
	}

	var cameraFailed <-chan struct{}
	if cameraName, ok := strings.CutPrefix(featureItem.Path, liveVideoPathPrefix); ok {
		cameraFailed = cameraNeverReady(ctx, cameraName)
	}

	select {
	case <-s.advanceChan:
	case <-cameraFailed:
		// Unlike the ctx.Done() cases below, this does NOT return false:
		// a dead camera should still count as its turn in the round-robin
		// (see data.Feature's "live_video" category) so the next camera
		// gets a chance next time, rather than this same dead one being
		// retried forever. Falling through still skips the dwell-wait
		// below (no point waiting out HoldDuration on nothing), but the
		// caller's normal success path — including
		// IncrementFeatureItemIndex — still runs.
		log.Printf("display: %s never became available on mediamtx; advancing early", featureItem.Path)
		return true
	case <-time.After(maxRevealWait):
		log.Printf("display: %s never acknowledged within %s; advancing anyway", featureItem.Path, maxRevealWait)
	case <-ctx.Done():
		return false
	}

	select {
	case <-time.After(featureItem.Length + fadePadding):
	case <-ctx.Done():
		return false
	}

	return true
}

func (s *Slideshow) Queue(channel *config.Channel, dequeueFunc func(channel *config.Channel)) {
	s.showMu.Lock()
	defer s.showMu.Unlock()
	s.queue = channel
	s.dequeueFunc = dequeueFunc
}

// Dequeue atomically takes whatever is queued (if anything) together with
// its paired callback, clearing both under the same lock — a Queue() call
// racing with this can never split a channel from the callback it was
// queued with.
func (s *Slideshow) Dequeue() (*config.Channel, func(channel *config.Channel)) {
	s.showMu.Lock()
	defer s.showMu.Unlock()
	channel, dequeueFunc := s.queue, s.dequeueFunc
	s.queue, s.dequeueFunc = nil, noopDequeue
	return channel, dequeueFunc
}
