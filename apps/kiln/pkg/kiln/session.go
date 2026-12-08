package kiln

import (
	"errors"
	"image"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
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

func toInternalFXAA(m FXAAMode) render.FXAAMode {
	switch m {
	case FXAAAuto:
		return render.FXAAAuto
	case FXAAOn:
		return render.FXAAOn
	case FXAAOff:
		return render.FXAAOff
	default:
		return render.FXAAMode(m)
	}
}

func fromInternalFXAA(m render.FXAAMode) FXAAMode {
	switch m {
	case render.FXAAAuto:
		return FXAAAuto
	case render.FXAAOn:
		return FXAAOn
	case render.FXAAOff:
		return FXAAOff
	default:
		return FXAAMode(m)
	}
}

// Shading modes accepted by SessionOptions.Shading.
const (
	ShadingLit             = render.ShadingLit
	ShadingClay            = render.ShadingClay
	ShadingUnlit           = render.ShadingUnlit
	ShadingDepth           = render.ShadingDepth
	ShadingNormal          = render.ShadingNormal
	ShadingID              = render.ShadingID
	ShadingFaceOrientation = render.ShadingFaceOrientation
	ShadingUV              = render.ShadingUV
	ShadingMatcap          = render.ShadingMatcap
	ShadingAO              = render.ShadingAO
)

// MatCap presets accepted by SessionOptions.Matcap when Shading is ShadingMatcap.
const (
	MatcapClay   = render.MatcapClay
	MatcapPearl  = render.MatcapPearl
	MatcapChrome = render.MatcapChrome
	MatcapNormal = render.MatcapNormal
)

// Tone mapping operators accepted by SessionOptions.ToneMap.
const (
	ToneMapNone       = "none"
	ToneMapReinhard   = "reinhard"
	ToneMapACES       = "aces"
	ToneMapNeutral    = "neutral"
	ToneMapAgX        = "agx"
	ToneMapFalseColor = render.ToneMapFalseColor
)

// SessionOptions configures a headless rendering Session.
type SessionOptions struct {
	// Width and Height are the output frame dimensions in pixels (must be positive).
	Width, Height int
	// Transparent leaves background pixels (sky and clear color) at alpha 0 while preserving sky IBL lighting on surfaces.
	Transparent bool
	// MSAA is the multisample count: 0 follows the scene's environment.antialiasing (falling back to 1 when required by SSR/DOF/volumes), or explicitly 1 or 4.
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

// Session is a reusable headless software-GPU renderer bound to one Scene.
// A Session is not safe for concurrent use; call Close when finished.
type Session struct {
	sc    *Scene
	inner *render.Session
}

// NewSession validates opts and opens a reusable headless rendering session for sc.
func NewSession(sc *Scene, opts SessionOptions) (*Session, error) {
	if sc == nil || sc.inner == nil || sc.inner.Built == nil {
		return nil, ErrNotBuilt
	}
	if opts.Shading == ShadingMatcap {
		if err := render.ValidateMatcap(opts.Matcap); err != nil {
			return nil, err
		}
	}
	rOpts := render.Options{
		W:                opts.Width,
		H:                opts.Height,
		SS:               opts.SS,
		MSAA:             opts.MSAA,
		FXAA:             toInternalFXAA(opts.FXAA),
		ShadowRes:        opts.ShadowRes,
		FogShadowSamples: opts.FogShadowSamples,
		Transparent:      opts.Transparent,
		Format:           render.FormatPNG,
		Shading:          opts.Shading,
		Matcap:           opts.Matcap,
		Region:           opts.Region,
		DepthNear:        opts.DepthNear,
		DepthFar:         opts.DepthFar,
		ExposureSet:      opts.ExposureSet,
		ExposureEV:       opts.ExposureEV,
		ToneMap:          opts.ToneMap,
		Gamma:            opts.Gamma,
	}
	rs, err := render.NewSession(sc.inner.Built, rOpts)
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
	}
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
		// Always return an owned copy so callers can keep frames across subsequent Render calls without aliasing the software GPU framebuffer.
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

// Close releases the underlying software GPU device and renderer resources. Safe to call multiple times.
func (s *Session) Close() error {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.Close()
}

func fromRenderStats(st render.Stats) FrameStats {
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
