package kiln

import (
	"errors"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"image"
	"time"
)

// FXAAMode selects whether Session applies the CPU FXAA pass on the output image.
type FXAAMode int

const (
	// FXAAAuto follows the scene's environment.antialiasing setting.
	FXAAAuto FXAAMode = iota
	// FXAAOn forces the CPU FXAA pass on.
	FXAAOn
	// FXAAOff forces the CPU FXAA pass off.
	FXAAOff
)

func toInternalFXAA(m FXAAMode) rendercore.FXAAMode {
	switch m {
	case FXAAAuto:
		return rendercore.FXAAAuto
	case FXAAOn:
		return rendercore.FXAAOn
	case FXAAOff:
		return rendercore.FXAAOff
	default:
		return rendercore.FXAAMode(m)
	}
}

func fromInternalFXAA(m rendercore.FXAAMode) FXAAMode {
	switch m {
	case rendercore.FXAAAuto:
		return FXAAAuto
	case rendercore.FXAAOn:
		return FXAAOn
	case rendercore.FXAAOff:
		return FXAAOff
	default:
		return FXAAMode(m)
	}
}

// Shading modes accepted by SessionOptions.Shading.
const (
	ShadingLit             = rendercore.ShadingLit
	ShadingAnime           = rendercore.ShadingAnime
	ShadingClay            = rendercore.ShadingClay
	ShadingUnlit           = rendercore.ShadingUnlit
	ShadingDepth           = rendercore.ShadingDepth
	ShadingNormal          = rendercore.ShadingNormal
	ShadingID              = rendercore.ShadingID
	ShadingFaceOrientation = rendercore.ShadingFaceOrientation
	ShadingUV              = rendercore.ShadingUV
	ShadingMatcap          = rendercore.ShadingMatcap
	ShadingAO              = rendercore.ShadingAO
	ShadingWeights         = rendercore.ShadingWeights
)

// MatCap presets accepted by SessionOptions.Matcap when Shading is ShadingMatcap.
const (
	MatcapClay   = renderlookdev.MatcapClay
	MatcapPearl  = renderlookdev.MatcapPearl
	MatcapChrome = renderlookdev.MatcapChrome
	MatcapNormal = renderlookdev.MatcapNormal
)

// Tone mapping operators accepted by SessionOptions.ToneMap.
const (
	ToneMapNone       = "none"
	ToneMapReinhard   = "reinhard"
	ToneMapACES       = "aces"
	ToneMapNeutral    = "neutral"
	ToneMapAgX        = "agx"
	ToneMapFalseColor = rendercore.ToneMapFalseColor
)

// Render devices for SessionOptions.Device.
const (
	// DeviceAuto, the default, renders on the hardware GPU when the program imports pkg/kiln/gpu (or is an NSGo app) and the machine has one, and on the CPU otherwise; Session.Device says which and why.
	DeviceAuto = rendercore.DeviceAuto
	// DeviceGPU renders on the hardware GPU, which needs the pkg/kiln/gpu import outside NSGo apps, and NewSession fails with ErrNoHardwareGPU where there is none.
	DeviceGPU = rendercore.DeviceGPU
	// DeviceCPU renders on NSGo's software GPU, the only device whose pixels are bit-exact within one GOARCH.
	DeviceCPU = rendercore.DeviceCPU
)

// ErrNoHardwareGPU means SessionOptions.Device was DeviceGPU and the program has no hardware GPU renderer.
var ErrNoHardwareGPU = rendercore.ErrNoHardwareGPU

// DeviceInfo records which device renders a Session's frames.
type DeviceInfo struct {
	// Device is DeviceCPU or DeviceGPU; it never changes during a session.
	Device string
	// Backend is the graphics API behind Device: software, or the hardware GPU's (metal, direct3d11, opengl, ...).
	Backend string
	// Adapter describes the hardware GPU, when its backend reports one.
	Adapter string
	// Fallback says why a DeviceAuto or DeviceGPU session renders on the CPU; empty otherwise.
	Fallback string
}

// SessionOptions configures a headless rendering Session.
type SessionOptions struct {
	// Width and Height are the output frame dimensions in pixels (must be positive).
	Width, Height int
	// Transparent leaves background pixels (sky and clear color) at alpha 0 while preserving sky IBL lighting on surfaces.
	Transparent bool
	// MSAA is the multisample count: 0 follows the scene's environment.antialiasing, or takes 4 for a model file on its own (falling back to 1 when required by SSR/DOF/volumes), or explicitly 1 or 4.
	MSAA int
	// SS is the integer supersampling factor in 1..3 (0 means 1).
	SS int
	// FXAA controls the CPU FXAA post pass (FXAAAuto, FXAAOn, or FXAAOff).
	FXAA FXAAMode
	// ShadowRes overrides the directional/spot shadow map resolution (power of two; 0 uses default).
	ShadowRes int
	// FogShadowSamples sets light-shaft shadow samples per local fog volume ray (0..8).
	FogShadowSamples int
	// Shading selects the shading mode (default ShadingLit).
	Shading string
	// Matcap selects the MatCap preset when Shading is ShadingMatcap.
	Matcap string
	// Region optionally crops rendering to a sub-rectangle of Width x Height while preserving full-frame projection, LOD, and shadows.
	Region image.Rectangle
	// DepthNear and DepthFar optionally override the linear depth range for ShadingDepth.
	DepthNear, DepthFar float32
	// ExposureSet enables ExposureEV as a color-management override.
	ExposureSet bool
	// ExposureEV overrides scene exposure in EV when ExposureSet is true.
	ExposureEV float32
	// ToneMap overrides scene tone mapping ("none", "reinhard", "aces", "neutral", "agx", or "falsecolor").
	ToneMap string
	// Gamma overrides output display gamma when > 0.
	Gamma float32
	// Device selects the render device: DeviceAuto (when empty), DeviceGPU or DeviceCPU. The hardware GPU needs an NSGo GPU backend linked into the program: NSGo apps link one, other programs import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu".
	Device string
}

// FrameStats reports metrics for a single rendered frame.
type FrameStats struct {
	Width, Height, SS, MSAA int
	FXAA                    bool
	FogShadowSamples        int
	TotalItems              int
	VisibleItems            int
	CulledItems             int
	DrawCalls               int
	Triangles               uint64
	Elapsed                 time.Duration
}

// Session is a reusable headless renderer bound to one Scene.
// A Session is not safe for concurrent use; call Close when finished.
type Session struct {
	sc    *Scene
	inner *renderanime.Session
}

// NewSession validates opts and opens a reusable headless rendering session for sc.
func NewSession(sc *Scene, opts SessionOptions) (*Session, error) {
	if sc == nil || sc.inner == nil || sc.inner.Built == nil {
		return nil, ErrNotBuilt
	}
	if opts.Shading == ShadingMatcap {
		if err := renderlookdev.ValidateMatcap(opts.Matcap); err != nil {
			return nil, err
		}
	}
	rOpts := rendercore.Options{
		W:                opts.Width,
		H:                opts.Height,
		SS:               opts.SS,
		MSAA:             opts.MSAA,
		FXAA:             toInternalFXAA(opts.FXAA),
		ShadowRes:        opts.ShadowRes,
		FogShadowSamples: opts.FogShadowSamples,
		Transparent:      opts.Transparent,
		Format:           rendercore.FormatPNG,
		Shading:          opts.Shading,
		Matcap:           opts.Matcap,
		Region:           opts.Region,
		DepthNear:        opts.DepthNear,
		DepthFar:         opts.DepthFar,
		ExposureSet:      opts.ExposureSet,
		ExposureEV:       opts.ExposureEV,
		ToneMap:          opts.ToneMap,
		Gamma:            opts.Gamma,
		Device:           opts.Device,
	}
	if rOpts.Device == "" {
		rOpts.Device = DeviceAuto
	}
	rs, err := renderanime.NewSession(sc.inner.Built, rOpts)
	if err != nil {
		return nil, err
	}
	return &Session{sc: sc, inner: rs}, nil
}

// Options returns the session's resolved options with defaults applied.
func (s *Session) Options() SessionOptions {
	if s == nil || s.inner == nil {
		return SessionOptions{}
	}
	o := s.inner.Options()
	return SessionOptions{
		Width:            o.W,
		Height:           o.H,
		Transparent:      o.Transparent,
		MSAA:             o.MSAA,
		SS:               o.SS,
		FXAA:             fromInternalFXAA(o.FXAA),
		ShadowRes:        o.ShadowRes,
		FogShadowSamples: o.FogShadowSamples,
		Shading:          o.Shading,
		Matcap:           o.Matcap,
		Region:           o.Region,
		DepthNear:        o.DepthNear,
		DepthFar:         o.DepthFar,
		ExposureSet:      o.ExposureSet,
		ExposureEV:       o.ExposureEV,
		ToneMap:          o.ToneMap,
		Gamma:            o.Gamma,
		Device:           o.Device,
	}
}

// Device reports the device that renders the session's frames.
func (s *Session) Device() DeviceInfo {
	if s == nil || s.inner == nil {
		return DeviceInfo{}
	}
	d := s.inner.DeviceInfo()
	return DeviceInfo{Device: d.Device, Backend: d.Backend, Adapter: d.Adapter, Fallback: d.Fallback}
}

// Camera returns the scene's active camera configured for the session's aspect ratio.
func (s *Session) Camera() (*Camera, bool) {
	if s == nil || s.inner == nil {
		return nil, false
	}
	return s.inner.Camera()
}

// Render draws the scene's current pose from cam and returns an owned,
// alpha-premultiplied *image.RGBA (safe to retain across subsequent Render calls).
// When nothing was drawn, Render returns the rendered image, stats, and ErrEmptyRender.
func (s *Session) Render(cam *Camera) (*image.RGBA, FrameStats, error) {
	if s == nil || s.inner == nil {
		return nil, FrameStats{}, errors.New("kiln: nil session")
	}
	img, st, err := s.inner.Frame(cam)
	if img != nil {
		// Always return an owned copy so callers can keep frames across subsequent Render calls without aliasing the renderer's framebuffer.
		cp := image.NewRGBA(img.Bounds())
		copy(cp.Pix, img.Pix)
		img = cp
	}
	return img, fromRenderStats(st), err
}

// RenderActive renders the scene's current pose through its active camera.
func (s *Session) RenderActive() (*image.RGBA, FrameStats, error) {
	cam, ok := s.Camera()
	if !ok {
		return nil, FrameStats{}, errors.New("kiln: scene has no active camera")
	}
	return s.Render(cam)
}

// RenderCutscene seeks cs to time t and renders through the cutscene camera (when active at t) or the scene's active camera otherwise.
func (s *Session) RenderCutscene(cs *Cutscene, t time.Duration) (*image.RGBA, FrameStats, error) {
	if cs == nil {
		return nil, FrameStats{}, errors.New("kiln: nil cutscene")
	}
	cs.Seek(t)
	if cam, ok := cs.Camera(t); ok {
		return s.Render(cam)
	}
	return s.RenderActive()
}

// Visible reports whether any part of objectID survived culling in the most recent rendered frame.
func (s *Session) Visible(objectID string) bool {
	if s == nil || s.inner == nil {
		return false
	}
	return s.inner.Visible(objectID)
}

// Close releases the underlying render device and renderer resources. Safe to call multiple times.
func (s *Session) Close() error {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.Close()
}

func fromRenderStats(st renderlookdev.Stats) FrameStats {
	return FrameStats{
		Width:            st.Width,
		Height:           st.Height,
		SS:               st.SS,
		MSAA:             st.MSAA,
		FXAA:             st.FXAA,
		FogShadowSamples: st.FogShadowSamples,
		TotalItems:       st.TotalItems,
		VisibleItems:     st.VisibleItems,
		CulledItems:      st.CulledItems,
		DrawCalls:        st.DrawCalls,
		Triangles:        st.Triangles,
		Elapsed:          st.Elapsed,
	}
}
