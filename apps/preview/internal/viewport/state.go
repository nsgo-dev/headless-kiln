package viewport

import (
	"sync"
	"time"

	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/preview/internal/camera"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/loader"
)

// ShadingMode selects how geometry is shaded in the preview viewport.
type ShadingMode uint8

const (
	ShadingLit ShadingMode = iota
	ShadingClay
	ShadingWireframe
	ShadingNormal
)

// AllShadingModes lists every shading mode in toolbar order.
var AllShadingModes = []ShadingMode{
	ShadingLit,
	ShadingClay,
	ShadingWireframe,
	ShadingNormal,
}

// Label returns the concise button label for m.
func (m ShadingMode) Label() string {
	switch m {
	case ShadingLit:
		return "Lit"
	case ShadingClay:
		return "Clay"
	case ShadingWireframe:
		return "Wireframe"
	case ShadingNormal:
		return "Normal"
	default:
		return "Lit"
	}
}

// RenderOptions is an atomic snapshot of rendering flags consumed by GPU and software renderers.
type RenderOptions struct {
	Shading        ShadingMode
	ShowGrid       bool
	StudioLighting bool
	LightingRev    uint64
	AnimRev        uint64
}

// PlaybackSnapshot is an atomic snapshot of animation playback state for the UI.
type PlaybackSnapshot struct {
	Available bool
	Playing   bool
	Time      time.Duration
	Duration  time.Duration
}

// State holds the interactive preview state for a single loaded asset.
type State struct {
	mu               sync.Mutex
	Asset            *loader.Asset
	Camera           camera.OrbitCamera
	Home             camera.OrbitCamera
	ActivePreset     camera.Preset
	Shading          ShadingMode
	ShowGrid         bool
	StudioLighting   bool
	LightingRev      uint64
	AnimRev          uint64
	AnimPlaying      bool
	AnimTime         time.Duration
	AnimDuration     time.Duration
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
	var studio bool
	var animDur time.Duration
	if asset != nil {
		studio = asset.StudioLighting
		if asset.Animation != nil {
			animDur = asset.Animation.Duration()
		}
	}
	return &State{
		Asset:          asset,
		Camera:         home,
		Home:           home,
		ActivePreset:   camera.PresetThreeQuarter,
		Shading:        ShadingLit,
		ShowGrid:       true,
		StudioLighting: studio,
		LightingRev:    1,
		AnimRev:        1,
		AnimDuration:   animDur,
		Revision:       1,
		Width:          960,
		Height:         640,
	}
}

// SetUpdateHook registers a callback invoked when state changes.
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

// RenderSnapshot returns the current camera, revision, and render options atomically.
func (s *State) RenderSnapshot(w, h float32) (*scene3d.Camera, uint64, RenderOptions) {
	s.mu.Lock()
	cam := s.Camera
	rev := s.Revision
	opts := RenderOptions{
		Shading:        s.Shading,
		ShowGrid:       s.ShowGrid,
		StudioLighting: s.StudioLighting,
		LightingRev:    s.LightingRev,
		AnimRev:        s.AnimRev,
	}
	s.mu.Unlock()
	return cam.SceneCamera(w, h), rev, opts
}

// SceneCamera builds a scene3d.Camera for the given viewport dimensions.
func (s *State) SceneCamera(w, h float32) (*scene3d.Camera, uint64) {
	s.mu.Lock()
	cam := s.Camera
	rev := s.Revision
	s.mu.Unlock()
	return cam.SceneCamera(w, h), rev
}

// UISnapshot returns the current toolbar and playback state atomically.
func (s *State) UISnapshot() (preset camera.Preset, ortho bool, opts RenderOptions, play PlaybackSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	opts = RenderOptions{
		Shading:        s.Shading,
		ShowGrid:       s.ShowGrid,
		StudioLighting: s.StudioLighting,
		LightingRev:    s.LightingRev,
		AnimRev:        s.AnimRev,
	}
	play = PlaybackSnapshot{
		Available: s.Asset != nil && s.Asset.Animation != nil,
		Playing:   s.AnimPlaying,
		Time:      s.AnimTime,
		Duration:  s.AnimDuration,
	}
	return s.ActivePreset, s.Camera.Orthographic, opts, play
}

// HasAnimation reports whether an animation (cutscene or embedded glTF) is loaded.
func (s *State) HasAnimation() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Asset != nil && s.Asset.Animation != nil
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
	s.mu.Unlock()
	if changed && cb != nil {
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
	s.ActivePreset = 0
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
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
	s.ActivePreset = 0
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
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
	s.mu.Unlock()
	if cb != nil {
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
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ResetCamera restores the auto-framed home camera while keeping the projection mode.
func (s *State) ResetCamera() {
	s.mu.Lock()
	s.Camera = s.Home
	s.ActivePreset = camera.PresetThreeQuarter
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ApplyPreset snaps the camera to one of the 6 standard inspection viewpoints.
func (s *State) ApplyPreset(p camera.Preset) {
	s.mu.Lock()
	s.Camera.ApplyPreset(p, s.Home)
	s.ActivePreset = p
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleOrthographic switches between perspective and orthographic projection.
func (s *State) ToggleOrthographic() bool {
	s.mu.Lock()
	ortho := s.Camera.ToggleOrthographic()
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return ortho
}

// SetOrthographic explicitly sets orthographic (true) or perspective (false) projection.
func (s *State) SetOrthographic(ortho bool) {
	s.mu.Lock()
	if s.Camera.Orthographic == ortho {
		s.mu.Unlock()
		return
	}
	s.Camera.Orthographic = ortho
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetShading selects the active viewport shading mode.
func (s *State) SetShading(mode ShadingMode) {
	s.mu.Lock()
	if s.Shading == mode {
		s.mu.Unlock()
		return
	}
	s.Shading = mode
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleGrid toggles the ground reference grid.
func (s *State) ToggleGrid() bool {
	s.mu.Lock()
	s.ShowGrid = !s.ShowGrid
	on := s.ShowGrid
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowGrid explicitly shows or hides the ground reference grid.
func (s *State) SetShowGrid(on bool) {
	s.mu.Lock()
	if s.ShowGrid == on {
		s.mu.Unlock()
		return
	}
	s.ShowGrid = on
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleStudioLighting toggles Kiln's 3-point studio lookdev lighting rig.
func (s *State) ToggleStudioLighting() bool {
	s.mu.Lock()
	want := !s.StudioLighting
	changed := false
	if s.Asset != nil {
		changed = s.Asset.SetStudioLighting(want)
		s.StudioLighting = s.Asset.StudioLighting
	} else {
		s.StudioLighting = want
		changed = true
	}
	if changed {
		s.LightingRev++
		s.Revision++
	}
	on := s.StudioLighting
	cb := s.onUpdate
	s.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
	return on
}

// SetStudioLighting explicitly enables or disables Kiln's studio lighting rig.
func (s *State) SetStudioLighting(on bool) {
	s.mu.Lock()
	changed := false
	if s.Asset != nil {
		changed = s.Asset.SetStudioLighting(on)
		s.StudioLighting = s.Asset.StudioLighting
	} else if s.StudioLighting != on {
		s.StudioLighting = on
		changed = true
	}
	if changed {
		s.LightingRev++
		s.Revision++
	}
	cb := s.onUpdate
	s.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
}

// TogglePlayback toggles play/pause when an animation is loaded.
func (s *State) TogglePlayback() bool {
	s.mu.Lock()
	if s.Asset == nil || s.Asset.Animation == nil {
		s.mu.Unlock()
		return false
	}
	s.AnimPlaying = !s.AnimPlaying
	playing := s.AnimPlaying
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return playing
}

// SetPlaying sets playback state when an animation is loaded.
func (s *State) SetPlaying(playing bool) {
	s.mu.Lock()
	if s.Asset == nil || s.Asset.Animation == nil || s.AnimPlaying == playing {
		s.mu.Unlock()
		return
	}
	s.AnimPlaying = playing
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SeekAnimation seeks the loaded animation to t (clamped to [0, Duration]).
func (s *State) SeekAnimation(t time.Duration) {
	s.mu.Lock()
	if s.Asset == nil || s.Asset.Animation == nil {
		s.mu.Unlock()
		return
	}
	if t < 0 {
		t = 0
	}
	if s.AnimDuration > 0 && t > s.AnimDuration {
		t = s.AnimDuration
	}
	s.Asset.Animation.Seek(t)
	s.AnimTime = t
	s.AnimRev++
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// StepAnimation advances animation time by dt when playing (looping at Duration).
// Returns true if the scene pose advanced.
func (s *State) StepAnimation(dt time.Duration) bool {
	if dt <= 0 {
		return false
	}
	s.mu.Lock()
	if s.Asset == nil || s.Asset.Animation == nil || !s.AnimPlaying {
		s.mu.Unlock()
		return false
	}
	next := s.AnimTime + dt
	if s.AnimDuration > 0 {
		next = next % s.AnimDuration
	} else {
		next = 0
	}
	s.Asset.Animation.Seek(next)
	s.AnimTime = next
	s.AnimRev++
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return true
}
