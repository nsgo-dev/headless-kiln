package viewport

import (
	"errors"
	"image"

	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
)

const maxSoftwareDim = 1024

// SoftwareRenderer renders a kiln.Scene on the CPU via kiln.Session when
// hardware GPU rendering is unavailable.
type SoftwareRenderer struct {
	scene       *kiln.Scene
	session     *kiln.Session
	sessW       int
	sessH       int
	sessShading string
	sessLight   uint64
	gridLines   []lineVertex

	img     *image.RGBA
	version uint64
	lastRev uint64
	lastW   int
	lastH   int
}

// NewSoftwareRenderer creates a CPU fallback renderer for sc.
func NewSoftwareRenderer(sc *kiln.Scene) *SoftwareRenderer {
	var grid []lineVertex
	if sc != nil && sc.Built() != nil {
		bounds, hasBounds := sc.Built().WorldBounds()
		grid = buildGridVertices(bounds, hasBounds)
	}
	return &SoftwareRenderer{
		scene:     sc,
		gridLines: grid,
	}
}

// SetScene replaces the active kiln.Scene and rebuilds the software session on the next Render.
func (r *SoftwareRenderer) SetScene(sc *kiln.Scene) {
	if r == nil {
		return
	}
	if r.session != nil {
		_ = r.session.Close()
		r.session = nil
	}
	r.scene = sc
	r.gridLines = nil
	if sc != nil && sc.Built() != nil {
		bounds, hasBounds := sc.Built().WorldBounds()
		r.gridLines = buildGridVertices(bounds, hasBounds)
	}
	r.sessW, r.sessH = 0, 0
	r.sessShading = ""
	r.sessLight = 0
	r.lastRev = 0
}

func kilnShadingFor(m ShadingMode) string {
	switch m {
	case ShadingClay, ShadingWireframe:
		return kiln.ShadingClay
	case ShadingNormal:
		return kiln.ShadingNormal
	default:
		return kiln.ShadingLit
	}
}

// Render produces an RGBA frame for cam at the requested viewport dimensions,
// caching the result until rev or dimensions change.
func (r *SoftwareRenderer) Render(cam *scene3d.Camera, rev uint64, w, h int, opts RenderOptions) (*image.RGBA, uint64, error) {
	if r == nil || r.scene == nil || cam == nil {
		return nil, 0, errors.New("viewport: software renderer not ready")
	}
	rw, rh := clampSoftwareSize(w, h)
	if r.img != nil && rev == r.lastRev && rw == r.lastW && rh == r.lastH {
		return r.img, r.version, nil
	}
	wantShading := kilnShadingFor(opts.Shading)
	if r.session == nil || r.sessW != rw || r.sessH != rh || r.sessShading != wantShading || r.sessLight != opts.LightingRev {
		if r.session != nil {
			_ = r.session.Close()
			r.session = nil
		}
		sess, err := kiln.NewSession(r.scene, kiln.SessionOptions{
			Width:   rw,
			Height:  rh,
			MSAA:    1,
			FXAA:    kiln.FXAAOff,
			Shading: wantShading,
			Device:  kiln.DeviceCPU,
		})
		if err != nil {
			return nil, 0, err
		}
		r.session = sess
		r.sessW, r.sessH = rw, rh
		r.sessShading = wantShading
		r.sessLight = opts.LightingRev
	}

	img, _, err := r.session.Render(cam)
	if err != nil && !errors.Is(err, kiln.ErrEmptyRender) {
		return nil, 0, err
	}
	if img != nil {
		if opts.ShowGrid && len(r.gridLines) > 0 {
			drawLinesSoftware(img, r.gridLines, cam)
		}
		if opts.Shading == ShadingWireframe && r.scene.Built() != nil {
			drawWireframeSoftware(img, r.scene.Built(), cam)
		}
	}
	r.img = img
	r.version++
	r.lastRev, r.lastW, r.lastH = rev, rw, rh
	return r.img, r.version, nil
}

// Close releases the underlying kiln.Session.
func (r *SoftwareRenderer) Close() error {
	if r == nil || r.session == nil {
		return nil
	}
	err := r.session.Close()
	r.session = nil
	r.sessW, r.sessH = 0, 0
	r.sessShading = ""
	r.sessLight = 0
	return err
}

func clampSoftwareSize(w, h int) (int, int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w <= maxSoftwareDim && h <= maxSoftwareDim {
		return w, h
	}
	if w >= h {
		return maxSoftwareDim, max(1, h*maxSoftwareDim/w)
	}
	return max(1, w*maxSoftwareDim/h), maxSoftwareDim
}
