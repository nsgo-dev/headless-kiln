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
	scene   *kiln.Scene
	session *kiln.Session
	sessW   int
	sessH   int

	img     *image.RGBA
	version uint64
	lastRev uint64
	lastW   int
	lastH   int
}

// NewSoftwareRenderer creates a CPU fallback renderer for sc.
func NewSoftwareRenderer(sc *kiln.Scene) *SoftwareRenderer {
	return &SoftwareRenderer{scene: sc}
}

// Render produces an RGBA frame for cam at the requested viewport dimensions,
// caching the result until rev or dimensions change.
func (r *SoftwareRenderer) Render(cam *scene3d.Camera, rev uint64, w, h int) (*image.RGBA, uint64, error) {
	if r == nil || r.scene == nil || cam == nil {
		return nil, 0, errors.New("viewport: software renderer not ready")
	}
	rw, rh := clampSoftwareSize(w, h)
	if r.img != nil && rev == r.lastRev && rw == r.lastW && rh == r.lastH {
		return r.img, r.version, nil
	}
	if r.session == nil || r.sessW != rw || r.sessH != rh {
		if r.session != nil {
			_ = r.session.Close()
			r.session = nil
		}
		sess, err := kiln.NewSession(r.scene, kiln.SessionOptions{
			Width:  rw,
			Height: rh,
			MSAA:   1,
			FXAA:   kiln.FXAAOff,
		})
		if err != nil {
			return nil, 0, err
		}
		r.session, r.sessW, r.sessH = sess, rw, rh
	}

	img, _, err := r.session.Render(cam)
	if err != nil && !errors.Is(err, kiln.ErrEmptyRender) {
		return nil, 0, err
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
