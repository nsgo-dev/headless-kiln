package viewport

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/camera"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
)

const (
	maxErrorOverlayLines = 4
	// DefaultAnimFPS is the frame rate used for frame-stepping and HUD frame counts.
	DefaultAnimFPS = 30
	// DefaultTurntableSpeed is the turntable auto-spin angular velocity in radians per second (30 deg/s).
	DefaultTurntableSpeed float32 = float32(math.Pi / 6)
)

// PlaybackSpeeds lists the supported animation playback speed multipliers in cycle order.
var PlaybackSpeeds = []float64{0.25, 0.5, 1, 2}

// ShadingMode selects how geometry is shaded in the preview viewport.
type ShadingMode uint8

const (
	ShadingLit ShadingMode = iota
	ShadingClay
	ShadingMatCap
	ShadingWireframe
	ShadingNormal
	ShadingUnlit
	ShadingUV
	ShadingFaceOrientation
	ShadingAO
	ShadingWeights
)

// AllShadingModes lists every shading mode in toolbar order.
var AllShadingModes = []ShadingMode{
	ShadingLit,
	ShadingClay,
	ShadingMatCap,
	ShadingWireframe,
	ShadingNormal,
	ShadingUnlit,
	ShadingUV,
	ShadingFaceOrientation,
	ShadingAO,
	ShadingWeights,
}

// Label returns the concise button label for m.
func (m ShadingMode) Label() string {
	switch m {
	case ShadingLit:
		return "Lit"
	case ShadingClay:
		return "Clay"
	case ShadingMatCap:
		return "MatCap"
	case ShadingWireframe:
		return "Wireframe"
	case ShadingNormal:
		return "Normal"
	case ShadingUnlit:
		return "Unlit"
	case ShadingUV:
		return "UV"
	case ShadingFaceOrientation:
		return "Face"
	case ShadingAO:
		return "AO"
	case ShadingWeights:
		return "Weights"
	default:
		return "Lit"
	}
}

// MatCapPreset selects the spherical MatCap look when Shading is ShadingMatCap.
type MatCapPreset string

const (
	MatCapClay   MatCapPreset = kiln.MatcapClay
	MatCapPearl  MatCapPreset = kiln.MatcapPearl
	MatCapChrome MatCapPreset = kiln.MatcapChrome
	MatCapNormal MatCapPreset = kiln.MatcapNormal
)

// AllMatCapPresets lists the MatCap presets in cycle order.
var AllMatCapPresets = []MatCapPreset{
	MatCapClay,
	MatCapPearl,
	MatCapChrome,
	MatCapNormal,
}

// Label returns the concise display name for p.
func (p MatCapPreset) Label() string {
	switch p {
	case MatCapPearl:
		return "Pearl"
	case MatCapChrome:
		return "Chrome"
	case MatCapNormal:
		return "Normal"
	default:
		return "Clay"
	}
}

func normalizeMatCapPreset(p MatCapPreset) MatCapPreset {
	switch p {
	case MatCapClay, MatCapPearl, MatCapChrome, MatCapNormal:
		return p
	default:
		return MatCapClay
	}
}

// RenderOptions is an atomic snapshot of rendering flags consumed by GPU and software renderers.
type RenderOptions struct {
	Scene          *kiln.Scene
	SceneRev       uint64
	Shading        ShadingMode
	MatCap         MatCapPreset
	ShowGrid       bool
	ShowWireframe  bool
	ShowBounds     bool
	ShowSkeleton   bool
	ShowColliders  bool
	ShowStats      bool
	Turntable      bool
	StudioLighting bool
	LightingRev    uint64
	AnimRev        uint64
}

// PlaybackSnapshot is an atomic snapshot of animation playback state for the UI.
type PlaybackSnapshot struct {
	Available   bool
	Playing     bool
	Time        time.Duration
	Duration    time.Duration
	Speed       float64
	FPS         int
	Frame       int
	TotalFrames int
	ClipName    string
	ClipIndex   int
	ClipCount   int
}

// FormatPlaybackSpeed formats a playback speed multiplier concisely (e.g. "0.25x", "0.5x", "1x", "2x").
func FormatPlaybackSpeed(speed float64) string {
	switch speed {
	case 0.25:
		return "0.25x"
	case 0.5:
		return "0.5x"
	case 1:
		return "1x"
	case 2:
		return "2x"
	default:
		return fmt.Sprintf("%gx", speed)
	}
}

// Render devices kiln-preview takes with -device.
const (
	// DeviceAuto renders on the hardware GPU view and falls back to the software renderer, saying why in kiln-preview's log.
	DeviceAuto = "auto"
	// DeviceGPU renders only on the hardware GPU view and shows an error instead of falling back.
	DeviceGPU = "gpu"
	// DeviceCPU renders only on the software renderer.
	DeviceCPU = "cpu"
)

// State holds the interactive preview state for a single loaded asset.
type State struct {
	mu               sync.Mutex
	Asset            *loader.Asset
	SceneRev         uint64
	Camera           camera.OrbitCamera
	Home             camera.OrbitCamera
	ActivePreset     camera.Preset
	Shading          ShadingMode
	MatCap           MatCapPreset
	ShowGrid         bool
	ShowWireframe    bool
	ShowBounds       bool
	ShowSkeleton     bool
	ShowColliders    bool
	ShowStats        bool
	Turntable        bool
	StudioLighting   bool
	LightingRev      uint64
	AnimRev          uint64
	AnimPlaying      bool
	AnimTime         time.Duration
	AnimDuration     time.Duration
	AnimSpeed        float64
	AnimFPS          int
	ActiveClip       int
	Revision         uint64
	Width            float32
	Height           float32
	SoftwareFallback bool
	// Device is -device: DeviceAuto (when empty), DeviceGPU or DeviceCPU. View reads it once, when it mounts.
	Device         string
	ReloadErrors   []string
	ErrorDismissed bool
	StatusMessage  string
	onUpdate       func()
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
		SceneRev:       1,
		Camera:         home,
		Home:           home,
		ActivePreset:   camera.PresetThreeQuarter,
		Shading:        ShadingLit,
		MatCap:         MatCapClay,
		ShowGrid:       true,
		StudioLighting: studio,
		LightingRev:    1,
		AnimRev:        1,
		AnimDuration:   animDur,
		AnimSpeed:      1,
		AnimFPS:        DefaultAnimFPS,
		Revision:       1,
		Width:          960,
		Height:         640,
	}
}

// DisplayName returns the base filename of the active asset.
func (s *State) DisplayName() string {
	if s == nil {
		return "kiln-preview"
	}
	s.mu.Lock()
	asset := s.Asset
	s.mu.Unlock()
	return asset.DisplayName()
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
	var sc *kiln.Scene
	if s.Asset != nil {
		sc = s.Asset.Scene
	}
	opts := RenderOptions{
		Scene:          sc,
		SceneRev:       s.SceneRev,
		Shading:        s.Shading,
		MatCap:         normalizeMatCapPreset(s.MatCap),
		ShowGrid:       s.ShowGrid,
		ShowWireframe:  s.ShowWireframe,
		ShowBounds:     s.ShowBounds,
		ShowSkeleton:   s.ShowSkeleton,
		ShowColliders:  s.ShowColliders,
		ShowStats:      s.ShowStats,
		Turntable:      s.Turntable,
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
	var sc *kiln.Scene
	if s.Asset != nil {
		sc = s.Asset.Scene
	}
	opts = RenderOptions{
		Scene:          sc,
		SceneRev:       s.SceneRev,
		Shading:        s.Shading,
		MatCap:         normalizeMatCapPreset(s.MatCap),
		ShowGrid:       s.ShowGrid,
		ShowWireframe:  s.ShowWireframe,
		ShowBounds:     s.ShowBounds,
		ShowSkeleton:   s.ShowSkeleton,
		ShowColliders:  s.ShowColliders,
		ShowStats:      s.ShowStats,
		Turntable:      s.Turntable,
		StudioLighting: s.StudioLighting,
		LightingRev:    s.LightingRev,
		AnimRev:        s.AnimRev,
	}
	play = s.playbackSnapshotLocked()
	return s.ActivePreset, s.Camera.Orthographic, opts, play
}

func (s *State) effectiveFPSLocked() int {
	if s.AnimFPS > 0 {
		return s.AnimFPS
	}
	return DefaultAnimFPS
}

func (s *State) effectiveSpeedLocked() float64 {
	if s.AnimSpeed > 0 {
		return s.AnimSpeed
	}
	return 1
}

func (s *State) clipListLocked() []*loader.Animation {
	if s.Asset == nil {
		return nil
	}
	if len(s.Asset.Animations) > 0 {
		return s.Asset.Animations
	}
	if s.Asset.Animation != nil {
		return []*loader.Animation{s.Asset.Animation}
	}
	return nil
}

func (s *State) playbackSnapshotLocked() PlaybackSnapshot {
	clips := s.clipListLocked()
	fps := s.effectiveFPSLocked()
	frame := int(math.Round(s.AnimTime.Seconds() * float64(fps)))
	totalFrames := int(math.Round(s.AnimDuration.Seconds() * float64(fps)))
	if frame < 0 {
		frame = 0
	}
	if totalFrames > 0 && frame > totalFrames {
		frame = totalFrames
	}
	clipName := ""
	if s.Asset != nil && s.Asset.Animation != nil {
		clipName = s.Asset.Animation.Name()
	}
	clipIdx := s.ActiveClip
	if clipIdx < 0 || clipIdx >= len(clips) {
		clipIdx = 0
	}
	return PlaybackSnapshot{
		Available:   s.Asset != nil && s.Asset.Animation != nil,
		Playing:     s.AnimPlaying,
		Time:        s.AnimTime,
		Duration:    s.AnimDuration,
		Speed:       s.effectiveSpeedLocked(),
		FPS:         fps,
		Frame:       frame,
		TotalFrames: totalFrames,
		ClipName:    clipName,
		ClipIndex:   clipIdx,
		ClipCount:   len(clips),
	}
}

// ApplyReload swaps in a newly loaded asset while preserving the current orbit
// camera pose, target, zoom, projection mode, shading, grid, and lighting toggles.
// Any active reload error overlay is cleared automatically.
func (s *State) ApplyReload(asset *loader.Asset) bool {
	if s == nil || asset == nil || asset.Scene == nil {
		return false
	}
	s.mu.Lock()
	asset.SetStudioLighting(s.StudioLighting)
	if asset.HasBounds {
		s.Home = camera.FrameBounds(asset.Bounds)
	}
	prevClipName := ""
	if s.Asset != nil && s.Asset.Animation != nil {
		prevClipName = s.Asset.Animation.Name()
	}
	if len(asset.Animations) > 0 {
		idx := 0
		if prevClipName != "" {
			for i, cl := range asset.Animations {
				if cl != nil && cl.Name() == prevClipName {
					idx = i
					break
				}
			}
		} else if s.ActiveClip >= 0 && s.ActiveClip < len(asset.Animations) {
			idx = s.ActiveClip
		}
		s.ActiveClip = idx
		asset.Animation = asset.Animations[idx]
	} else {
		s.ActiveClip = 0
	}
	if asset.Animation != nil {
		s.AnimDuration = asset.Animation.Duration()
		if s.AnimTime < 0 {
			s.AnimTime = 0
		}
		if s.AnimDuration > 0 && s.AnimTime > s.AnimDuration {
			s.AnimTime = s.AnimDuration
		}
		asset.Animation.Seek(s.AnimTime)
		s.AnimRev++
	} else {
		s.AnimPlaying = false
		s.AnimTime = 0
		s.AnimDuration = 0
	}
	s.Asset = asset
	s.ReloadErrors = nil
	s.ErrorDismissed = false
	s.SceneRev++
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return true
}

// Open switches the viewport to a different asset as if the window had opened on it: the camera is framed on the new bounds from the 3/4 view, lighting follows the asset's default and playback starts paused at 0, while the projection mode, shading and grid the user chose stay. Any reload error overlay is cleared.
func (s *State) Open(asset *loader.Asset) bool {
	if s == nil || asset == nil || asset.Scene == nil {
		return false
	}
	home := camera.Default()
	if asset.HasBounds {
		home = camera.FrameBounds(asset.Bounds)
	}
	s.mu.Lock()
	ortho := s.Camera.Orthographic
	s.Home = home
	s.Camera = home
	s.Camera.Orthographic = ortho
	s.ActivePreset = camera.PresetThreeQuarter
	s.StudioLighting = asset.StudioLighting
	s.LightingRev++
	s.AnimPlaying = false
	s.AnimTime = 0
	s.AnimDuration = 0
	s.ActiveClip = 0
	s.Turntable = false
	if len(asset.Animations) > 0 {
		asset.Animation = asset.Animations[0]
	}
	if asset.Animation != nil {
		s.AnimDuration = asset.Animation.Duration()
		asset.Animation.Seek(0)
	}
	s.AnimRev++
	s.Asset = asset
	s.ReloadErrors = nil
	s.ErrorDismissed = false
	s.SceneRev++
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return true
}

// SetReloadError records concise diagnostic messages from a failed reload while
// keeping the last valid asset rendered in the viewport.
func (s *State) SetReloadError(err error, diags []kiln.Diagnostic) {
	if s == nil {
		return
	}
	lines := formatReloadError(err, diags)
	if len(lines) == 0 {
		return
	}
	s.mu.Lock()
	s.ReloadErrors = lines
	s.ErrorDismissed = false
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// DismissReloadError hides the active reload error overlay until another error occurs.
func (s *State) DismissReloadError() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if len(s.ReloadErrors) == 0 || s.ErrorDismissed {
		s.mu.Unlock()
		return
	}
	s.ErrorDismissed = true
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ReloadErrorSnapshot returns the current reload error lines and whether the
// overlay should be visible.
func (s *State) ReloadErrorSnapshot() (lines []string, visible bool) {
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.ReloadErrors) == 0 {
		return nil, false
	}
	cp := make([]string, len(s.ReloadErrors))
	copy(cp, s.ReloadErrors)
	return cp, !s.ErrorDismissed
}

func formatReloadError(err error, diags []kiln.Diagnostic) []string {
	var all []string
	seen := make(map[string]struct{})
	add := func(msg string) {
		msg = strings.TrimSpace(msg)
		if msg == "" {
			return
		}
		if _, ok := seen[msg]; ok {
			return
		}
		seen[msg] = struct{}{}
		all = append(all, msg)
	}

	for _, d := range diags {
		if d.Severity == kiln.SeverityError {
			add(d.String())
		}
	}
	if len(all) == 0 && err != nil {
		for _, line := range strings.Split(err.Error(), "\n") {
			add(line)
		}
	}
	if len(all) <= maxErrorOverlayLines {
		return all
	}
	extra := len(all) - maxErrorOverlayLines
	out := make([]string, 0, maxErrorOverlayLines+1)
	out = append(out, all[:maxErrorOverlayLines]...)
	out = append(out, fmt.Sprintf("… (+%d more)", extra))
	return out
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

// ToModelViewCamera converts s's current orbit camera to modelview.OrbitCamera (degrees).
func (s *State) ToModelViewCamera() modelview.OrbitCamera {
	s.mu.Lock()
	c := s.Camera
	s.mu.Unlock()
	return orbitToModelView(c)
}

// SyncFromModelViewCamera updates s's orbit camera from a modelview pointer gesture
// without clearing other viewport settings.
func (s *State) SyncFromModelViewCamera(mv modelview.OrbitCamera) {
	if s == nil {
		return
	}
	next := modelViewToOrbit(mv)
	s.mu.Lock()
	if s.Camera == next {
		s.mu.Unlock()
		return
	}
	s.Camera = next
	s.ActivePreset = 0
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func orbitToModelView(c camera.OrbitCamera) modelview.OrbitCamera {
	const radToDeg = float32(180.0 / math.Pi)
	return modelview.OrbitCamera{
		Target:       c.Target,
		Azimuth:      c.Yaw * radToDeg,
		Elevation:    c.Pitch * radToDeg,
		Distance:     c.Distance,
		FOV:          c.FOV * radToDeg,
		Near:         c.Near,
		Far:          c.Far,
		Orthographic: c.Orthographic,
	}
}

func modelViewToOrbit(c modelview.OrbitCamera) camera.OrbitCamera {
	const degToRad = float32(math.Pi / 180.0)
	fov := c.FOV
	if fov <= 0 {
		fov = modelview.DefaultFOV
	}
	return camera.OrbitCamera{
		Target:       c.Target,
		Yaw:          c.Azimuth * degToRad,
		Pitch:        c.Elevation * degToRad,
		Distance:     c.Distance,
		FOV:          fov * degToRad,
		Near:         c.Near,
		Far:          c.Far,
		Orthographic: c.Orthographic,
	}
}

func toModelViewShading(m ShadingMode) modelview.Shading {
	switch m {
	case ShadingClay:
		return modelview.ShadingClay
	case ShadingMatCap:
		return modelview.ShadingMatcap
	case ShadingWireframe:
		return modelview.ShadingWireframe
	case ShadingNormal:
		return modelview.ShadingNormal
	case ShadingUnlit:
		return modelview.ShadingUnlit
	case ShadingUV:
		return modelview.ShadingUV
	case ShadingFaceOrientation:
		return modelview.ShadingFaceOrientation
	case ShadingAO:
		return modelview.ShadingAO
	case ShadingWeights:
		return modelview.ShadingWeights
	default:
		return modelview.ShadingLit
	}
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

// CycleShading advances to the next shading mode in AllShadingModes order.
func (s *State) CycleShading() ShadingMode {
	s.mu.Lock()
	next := AllShadingModes[0]
	for i, m := range AllShadingModes {
		if m == s.Shading {
			next = AllShadingModes[(i+1)%len(AllShadingModes)]
			break
		}
	}
	s.Shading = next
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return next
}

// SetMatCap sets the MatCap preset used in ShadingMatCap mode.
func (s *State) SetMatCap(preset MatCapPreset) {
	preset = normalizeMatCapPreset(preset)
	s.mu.Lock()
	if s.MatCap == preset {
		s.mu.Unlock()
		return
	}
	s.MatCap = preset
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// CycleMatCap advances to the next MatCap preset (clay -> pearl -> chrome -> normal).
func (s *State) CycleMatCap() MatCapPreset {
	s.mu.Lock()
	cur := normalizeMatCapPreset(s.MatCap)
	next := AllMatCapPresets[0]
	for i, p := range AllMatCapPresets {
		if p == cur {
			next = AllMatCapPresets[(i+1)%len(AllMatCapPresets)]
			break
		}
	}
	s.MatCap = next
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return next
}

// SelectOrCycleMatCap switches to ShadingMatCap if another shading mode is active,
// or cycles to the next MatCap preset if ShadingMatCap is already active.
func (s *State) SelectOrCycleMatCap() MatCapPreset {
	s.mu.Lock()
	if s.Shading != ShadingMatCap {
		s.Shading = ShadingMatCap
		s.MatCap = normalizeMatCapPreset(s.MatCap)
		preset := s.MatCap
		s.Revision++
		cb := s.onUpdate
		s.mu.Unlock()
		if cb != nil {
			cb()
		}
		return preset
	}
	cur := normalizeMatCapPreset(s.MatCap)
	next := AllMatCapPresets[0]
	for i, p := range AllMatCapPresets {
		if p == cur {
			next = AllMatCapPresets[(i+1)%len(AllMatCapPresets)]
			break
		}
	}
	s.MatCap = next
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return next
}

// ToggleWireframe toggles the wireframe-on-shaded overlay.
func (s *State) ToggleWireframe() bool {
	s.mu.Lock()
	s.ShowWireframe = !s.ShowWireframe
	on := s.ShowWireframe
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowWireframe explicitly enables or disables the wireframe-on-shaded overlay.
func (s *State) SetShowWireframe(on bool) {
	s.mu.Lock()
	if s.ShowWireframe == on {
		s.mu.Unlock()
		return
	}
	s.ShowWireframe = on
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleBounds toggles the world-space AABB bounds overlay.
func (s *State) ToggleBounds() bool {
	s.mu.Lock()
	s.ShowBounds = !s.ShowBounds
	on := s.ShowBounds
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowBounds explicitly enables or disables the world-space AABB bounds overlay.
func (s *State) SetShowBounds(on bool) {
	s.mu.Lock()
	if s.ShowBounds == on {
		s.mu.Unlock()
		return
	}
	s.ShowBounds = on
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleSkeleton toggles the skeleton/bones overlay.
func (s *State) ToggleSkeleton() bool {
	s.mu.Lock()
	s.ShowSkeleton = !s.ShowSkeleton
	on := s.ShowSkeleton
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowSkeleton explicitly enables or disables the skeleton/bones overlay.
func (s *State) SetShowSkeleton(on bool) {
	s.mu.Lock()
	if s.ShowSkeleton == on {
		s.mu.Unlock()
		return
	}
	s.ShowSkeleton = on
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleColliders toggles the collision geometry wireframe overlay.
func (s *State) ToggleColliders() bool {
	s.mu.Lock()
	s.ShowColliders = !s.ShowColliders
	on := s.ShowColliders
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowColliders explicitly enables or disables the collision geometry wireframe overlay.
func (s *State) SetShowColliders(on bool) {
	s.mu.Lock()
	if s.ShowColliders == on {
		s.mu.Unlock()
		return
	}
	s.ShowColliders = on
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleStats toggles the viewport stats HUD overlay.
func (s *State) ToggleStats() bool {
	s.mu.Lock()
	s.ShowStats = !s.ShowStats
	on := s.ShowStats
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetShowStats explicitly shows or hides the viewport stats HUD overlay.
func (s *State) SetShowStats(on bool) {
	s.mu.Lock()
	if s.ShowStats == on {
		s.mu.Unlock()
		return
	}
	s.ShowStats = on
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleTurntable toggles continuous turntable auto-spin around the Y axis.
func (s *State) ToggleTurntable() bool {
	s.mu.Lock()
	s.Turntable = !s.Turntable
	on := s.Turntable
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SetTurntable explicitly enables or disables turntable auto-spin.
func (s *State) SetTurntable(on bool) {
	s.mu.Lock()
	if s.Turntable == on {
		s.mu.Unlock()
		return
	}
	s.Turntable = on
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// StepTurntable advances the orbit camera azimuth smoothly around Y while Turntable is enabled.
// Returns true when the camera angle advanced.
func (s *State) StepTurntable(dt time.Duration) bool {
	if dt <= 0 {
		return false
	}
	s.mu.Lock()
	if !s.Turntable {
		s.mu.Unlock()
		return false
	}
	dyaw := float32(dt.Seconds()) * DefaultTurntableSpeed
	s.Camera.Orbit(dyaw, 0)
	s.ActivePreset = 0
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return true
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

// StepAnimation advances animation time by dt*AnimSpeed when playing (looping at Duration).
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
	scaled := time.Duration(float64(dt) * s.effectiveSpeedLocked())
	if scaled <= 0 {
		scaled = 1
	}
	next := s.AnimTime + scaled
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

// StepFrame steps the loaded animation by delta frames at AnimFPS when paused.
// Returns true when the animation time moved.
func (s *State) StepFrame(delta int) bool {
	if delta == 0 {
		return false
	}
	s.mu.Lock()
	if s.Asset == nil || s.Asset.Animation == nil || s.AnimPlaying {
		s.mu.Unlock()
		return false
	}
	fps := s.effectiveFPSLocked()
	frameDur := time.Duration(math.Round(float64(time.Second) / float64(fps)))
	next := s.AnimTime + time.Duration(delta)*frameDur
	if next < 0 {
		next = 0
	}
	if s.AnimDuration > 0 && next > s.AnimDuration {
		next = s.AnimDuration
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

// PauseAndStepFrame pauses playback if running and steps by delta frames.
func (s *State) PauseAndStepFrame(delta int) bool {
	if delta == 0 {
		return false
	}
	s.SetPlaying(false)
	return s.StepFrame(delta)
}

// SetPlaybackSpeed sets the animation playback speed multiplier (clamped to positive values).
func (s *State) SetPlaybackSpeed(speed float64) {
	if speed <= 0 || math.IsNaN(speed) || math.IsInf(speed, 0) {
		return
	}
	s.mu.Lock()
	if s.AnimSpeed == speed {
		s.mu.Unlock()
		return
	}
	s.AnimSpeed = speed
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// CyclePlaybackSpeed cycles through PlaybackSpeeds (0.25x -> 0.5x -> 1x -> 2x).
func (s *State) CyclePlaybackSpeed() float64 {
	s.mu.Lock()
	cur := s.effectiveSpeedLocked()
	next := PlaybackSpeeds[0]
	for i, sp := range PlaybackSpeeds {
		if math.Abs(sp-cur) < 1e-6 {
			next = PlaybackSpeeds[(i+1)%len(PlaybackSpeeds)]
			break
		}
	}
	s.AnimSpeed = next
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return next
}

// ClipNames returns the names of all available animation clips on the active asset.
func (s *State) ClipNames() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	clips := s.clipListLocked()
	if len(clips) == 0 {
		return nil
	}
	names := make([]string, len(clips))
	for i, cl := range clips {
		if cl != nil {
			names[i] = cl.Name()
		}
	}
	return names
}

// SelectClip switches to the animation clip at index (resetting the previous clip
// to rest pose and seeking the new clip to 0).
func (s *State) SelectClip(index int) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	clips := s.clipListLocked()
	if len(clips) == 0 || index < 0 || index >= len(clips) {
		s.mu.Unlock()
		return false
	}
	if s.Asset.Animation == clips[index] && s.ActiveClip == index {
		s.mu.Unlock()
		return false
	}
	if s.Asset.Animation != nil {
		s.Asset.Animation.Reset()
	}
	s.ActiveClip = index
	s.Asset.Animation = clips[index]
	s.AnimTime = 0
	s.AnimDuration = clips[index].Duration()
	clips[index].Seek(0)
	s.AnimRev++
	s.Revision++
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return true
}

// NextClip advances to the next embedded animation clip, wrapping around.
func (s *State) NextClip() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	n := len(s.clipListLocked())
	cur := s.ActiveClip
	s.mu.Unlock()
	if n <= 1 {
		return false
	}
	return s.SelectClip((cur + 1) % n)
}

// PrevClip switches to the previous embedded animation clip, wrapping around.
func (s *State) PrevClip() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	n := len(s.clipListLocked())
	cur := s.ActiveClip
	s.mu.Unlock()
	if n <= 1 {
		return false
	}
	return s.SelectClip((cur - 1 + n) % n)
}

// SetStatus sets a transient status feedback message (for example, after saving a screenshot).
func (s *State) SetStatus(msg string) {
	if s == nil {
		return
	}
	msg = strings.TrimSpace(msg)
	s.mu.Lock()
	if s.StatusMessage == msg {
		s.mu.Unlock()
		return
	}
	s.StatusMessage = msg
	cb := s.onUpdate
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ClearStatus clears the transient status message.
func (s *State) ClearStatus() {
	s.SetStatus("")
}

// StatusSnapshot returns the current transient status message.
func (s *State) StatusSnapshot() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.StatusMessage
}
