// Package session makes kiln-preview a single instance: it claims the per-user preview endpoint of previewipc, or hands its asset to the window that holds it, and switches or reloads the asset the window shows when `kiln preview` asks.
package session

import (
	"path/filepath"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/viewport"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/watcher"
)

// target is an asset and its optional cutscene, as absolute paths.
type target struct{ asset, anim string }

// Session owns what the window shows: the viewport state, and the reloader that watches the asset's files. Requests that arrive before the window's first asset has loaded wait, and the last of them is opened once it has.
type Session struct {
	opts watcher.ReloaderOptions

	mu       sync.Mutex
	state    *viewport.State
	current  target
	reloader *watcher.Reloader
	// gen counts reloaders, so a result from one that was replaced is dropped.
	gen uint64
	// fresh means the next successful load is a newly opened asset, to frame from scratch, rather than a reload that keeps the camera.
	fresh   bool
	pending *target
	front   func()
	closed  bool
}

// New returns a session whose reloaders use opts; it shows nothing until Attach.
func New(opts watcher.ReloaderOptions) *Session {
	return &Session{opts: opts}
}

// Attach hands the session the window's state, showing the asset at assetPath (with animPath, when not empty) that the caller loaded, and starts watching it. A request that arrived earlier is opened now.
func (s *Session) Attach(state *viewport.State, assetPath, animPath string) {
	s.mu.Lock()
	s.state = state
	s.current = target{clean(assetPath), clean(animPath)}
	s.gen++
	s.reloader = s.newReloader(s.gen)
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	if pending != nil {
		s.Open(pending.asset, pending.anim)
	}
}

// SetFront sets what brings the window to the front, which Open calls after every request; nil does nothing.
func (s *Session) SetFront(fn func()) {
	s.mu.Lock()
	s.front = fn
	s.mu.Unlock()
}

// Handle is the previewipc handler: it opens what req names and returns at once, the asset loading in the background. A load that fails shows in the window's error banner over the last asset that loaded.
func (s *Session) Handle(req previewipc.Request) error {
	s.Open(req.Path, req.Anim)
	return nil
}

// Open shows the asset at assetPath, animated by animPath when it is not empty, and brings the window to the front. The asset already shown is reloaded in place, keeping the camera; another replaces it, framed from scratch.
func (s *Session) Open(assetPath, animPath string) {
	want := target{clean(assetPath), clean(animPath)}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.state == nil {
		s.pending = &want
		s.mu.Unlock()
		return
	}
	front := s.front
	r := s.reloader
	var old *watcher.Reloader
	if want != s.current {
		old = r
		s.current = want
		s.fresh = true
		s.gen++
		s.reloader = s.newReloader(s.gen)
		r = s.reloader
	}
	s.mu.Unlock()
	if old != nil {
		// Close waits for a load in flight, which must not hold up the request; its result is dropped by gen.
		go old.Close()
	}
	r.Trigger()
	if front != nil {
		front()
	}
}

// Current returns the absolute paths of the asset the window shows, or is loading, and of its cutscene.
func (s *Session) Current() (assetPath, animPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current.asset, s.current.anim
}

// Close stops watching; later requests do nothing.
func (s *Session) Close() {
	s.mu.Lock()
	r := s.reloader
	s.reloader = nil
	s.closed = true
	s.gen++
	s.mu.Unlock()
	r.Close()
}

// newReloader starts a reloader for s.current that reports to s under generation gen; s.mu is held.
func (s *Session) newReloader(gen uint64) *watcher.Reloader {
	return watcher.NewReloader(s.current.asset, s.current.anim, s.opts, func(res watcher.ReloadResult) {
		s.apply(gen, res)
	})
}

// apply shows a load's result unless a newer reloader has replaced the one it came from.
func (s *Session) apply(gen uint64, res watcher.ReloadResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen || s.state == nil {
		return
	}
	if res.Err != nil {
		s.state.SetReloadError(res.Err, res.Diagnostics)
		return
	}
	if s.fresh {
		if s.state.Open(res.Asset) {
			s.fresh = false
		}
		return
	}
	s.state.ApplyReload(res.Asset)
}

func clean(p string) string {
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}
