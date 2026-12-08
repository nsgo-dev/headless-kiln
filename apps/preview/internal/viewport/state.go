package viewport

import (
	"sync"

	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/preview/internal/camera"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/loader"
)

// State holds the interactive preview state for a single loaded asset.
type State struct {
	mu               sync.Mutex
	Asset            *loader.Asset
	Camera           camera.OrbitCamera
	Home             camera.OrbitCamera
	Revision         uint64
	Width            float32
	Height           float32
	SoftwareFallback bool
	onUpdate         func()
}

// NewState initializes preview state with an auto-framed home camera for asset.
func NewState(asset *loader.Asset) *State {
	home := camera.Default()
	if asset != nil && asset.HasBounds {
		home = camera.FrameBounds(asset.Bounds)
	}
	return &State{
		Asset:    asset,
		Camera:   home,
		Home:     home,
		Revision: 1,
		Width:    960,
		Height:   640,
	}
}

// SetUpdateHook registers a callback invoked when state changes (used to redraw software fallback).
func (s *State) SetUpdateHook(fn func()) {
	s.mu.Lock()
	s.onUpdate = fn
	s.mu.Unlock()
}

// Snapshot returns the current camera, revision, and fallback flag.
func (s *State) Snapshot() (cam camera.OrbitCamera, rev uint64, software bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Camera, s.Revision, s.SoftwareFallback
}

// SceneCamera builds a scene3d.Camera for the given viewport dimensions.
func (s *State) SceneCamera(w, h float32) (*scene3d.Camera, uint64) {
	s.mu.Lock()
	cam := s.Camera
	rev := s.Revision
	s.mu.Unlock()
	return cam.SceneCamera(w, h), rev
}

// SetSize records the viewport layout dimensions in points.
func (s *State) SetSize(w, h float32) {
	if w <= 0 || h <= 0 {
		return
	}
	s.mu.Lock()
	changed := s.Width != w || s.Height != h
	s.Width, s.Height = w, h
	if changed {
		s.Revision++
	}
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if changed && soft && cb != nil {
		cb()
	}
}

// SetSoftwareFallback toggles software rendering fallback.
func (s *State) SetSoftwareFallback(on bool) {
	s.mu.Lock()
	changed := s.SoftwareFallback != on
	s.SoftwareFallback = on
	if changed {
		s.Revision++
	}
	cb := s.onUpdate
	s.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
}

// OrbitPixels orbits the camera by a pointer drag delta in points.
func (s *State) OrbitPixels(dx, dy float32) {
	if dx == 0 && dy == 0 {
		return
	}
	s.mu.Lock()
	s.Camera.OrbitPixels(dx, dy)
	s.Revision++
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if soft && cb != nil {
		cb()
	}
}

// PanPixels pans the camera by a pointer drag delta in points.
func (s *State) PanPixels(dx, dy float32) {
	if dx == 0 && dy == 0 {
		return
	}
	s.mu.Lock()
	h := s.Height
	if h <= 0 {
		h = 640
	}
	s.Camera.PanPixels(dx, dy, h)
	s.Revision++
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if soft && cb != nil {
		cb()
	}
}

// ZoomWheel zooms the camera from a scroll wheel deltaY.
func (s *State) ZoomWheel(deltaY float32) {
	if deltaY == 0 {
		return
	}
	s.mu.Lock()
	s.Camera.ZoomWheel(deltaY)
	s.Revision++
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if soft && cb != nil {
		cb()
	}
}

// ZoomBy scales camera distance by 1/factor.
func (s *State) ZoomBy(factor float32) {
	if factor <= 0 || factor == 1 {
		return
	}
	s.mu.Lock()
	s.Camera.ZoomBy(factor)
	s.Revision++
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if soft && cb != nil {
		cb()
	}
}

// ResetCamera restores the auto-framed home camera.
func (s *State) ResetCamera() {
	s.mu.Lock()
	s.Camera = s.Home
	s.Revision++
	cb := s.onUpdate
	soft := s.SoftwareFallback
	s.mu.Unlock()
	if soft && cb != nil {
		cb()
	}
}
