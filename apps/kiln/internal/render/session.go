// Package render turns a built scene into pixels on the NSGo software GPU: one Session per scene renders frames one after another on one device, with MSAA, integer supersampling and a guard against frames where nothing was drawn.
package render

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// MaxSS is the largest supersampling factor.
	MaxSS = 3
	// MaxInternalEdge is the largest internal (supersampled) width or height in pixels.
	MaxInternalEdge = 8192
)

// ClearColor is the color the frame is cleared to before the sky and the scene draw; a scene with a solid-color sky clears to that color instead.
var ClearColor = core.RGB(0x10141c)

// ErrEmptyRender means a frame drew nothing: no drawable survived culling, or every pixel still holds the clear color. A draw the GPU drops, such as a pipeline that does not fit the pass, is reported by the device's LastError instead, so the clear-color check is a last guard for a blank frame with another cause.
var ErrEmptyRender = errors.New("render: nothing was drawn")

// Options configures a Session.
type Options struct {
	// W and H are the output size in pixels.
	W, H int
	// SS is the supersampling factor 1..MaxSS: the frame is rendered at W·SS x H·SS and box-averaged down to W x H. Zero means 1.
	SS int
	// MSAA is the multisample count, 1 or 4, the software GPU's only counts. Zero means the scene's environment.antialiasing: 4 for msaa2x and msaa4x (the software GPU has no 2x), otherwise 1; when that 4 meets a scene with local fog volumes, which need a single-sampled renderer, it falls back to 1.
	MSAA int
	// ShadowRes is the width and height in texels of the directional and spot shadow maps, a power of two in [render3d.MinShadowResolution, render3d.MaxShadowResolution]. Zero means scenemodel.DefaultShadowResolution.
	ShadowRes int
}

// ValidShadowRes reports whether res is 0 or a shadow-map resolution scenemodel.Renderer accepts: a power of two in [render3d.MinShadowResolution, render3d.MaxShadowResolution].
func ValidShadowRes(res int) bool {
	return res == 0 || (res >= int(render3d.MinShadowResolution) && res <= int(render3d.MaxShadowResolution) && res&(res-1) == 0)
}

func (o Options) normalized() (Options, error) {
	if o.SS == 0 {
		o.SS = 1
	}
	if o.MSAA != 0 && o.MSAA != 1 && o.MSAA != 4 {
		return o, fmt.Errorf("render: msaa %d is not 1 or 4", o.MSAA)
	}
	if !ValidShadowRes(o.ShadowRes) {
		return o, fmt.Errorf("render: shadow resolution %d is not a power of two in [%d, %d]", o.ShadowRes, render3d.MinShadowResolution, render3d.MaxShadowResolution)
	}
	if o.W <= 0 || o.H <= 0 {
		return o, fmt.Errorf("render: size %dx%d must be positive", o.W, o.H)
	}
	if o.SS < 1 || o.SS > MaxSS {
		return o, fmt.Errorf("render: supersampling %d is outside 1..%d", o.SS, MaxSS)
	}
	if o.W*o.SS > MaxInternalEdge || o.H*o.SS > MaxInternalEdge {
		return o, fmt.Errorf("render: internal size %dx%d exceeds %d pixels per edge", o.W*o.SS, o.H*o.SS, MaxInternalEdge)
	}
	return o, nil
}

// Stats describes one rendered frame.
type Stats struct {
	// Width and Height are the output size; SS and MSAA are the supersampling factor and multisample count it was rendered with.
	Width, Height, SS, MSAA int
	// TotalItems, VisibleItems and CulledItems count draw items before and after culling.
	TotalItems, VisibleItems, CulledItems int
	// DrawCalls is the number of draw calls of the main pass plan.
	DrawCalls int
	// Triangles is the number of triangles submitted by the visible items.
	Triangles uint64
	// Elapsed is the wall time of the frame, from prepare to the downsampled image.
	Elapsed time.Duration
}

// Session renders frames of one built scene on one software device and scene renderer. A Session is not safe for concurrent use.
type Session struct {
	built  *scenemodel.Built
	opts   Options
	sr     *gpu.SoftwareRenderer
	r      *scenemodel.Renderer
	closed bool
}

// NewSession validates o and creates the software device and scene renderer for b. The returned Session's Options carry the resolved MSAA.
func NewSession(b *scenemodel.Built, o Options) (*Session, error) {
	if b == nil {
		return nil, errors.New("render: nil scene")
	}
	o, err := o.normalized()
	if err != nil {
		return nil, err
	}
	s := &Session{built: b, opts: o}
	msaa, fromScene := o.MSAA, o.MSAA == 0
	if fromScene {
		msaa = 1
		if b.Environment.Antialiasing.IsMSAA() {
			msaa = 4
		}
	}
	err = s.open(msaa)
	if err != nil && fromScene && msaa > 1 && len(b.FogVolumes) > 0 {
		msaa = 1
		err = s.open(msaa)
	}
	if err != nil {
		return nil, err
	}
	s.opts.MSAA = msaa
	return s, nil
}

// Options returns the session's options with defaults applied.
func (s *Session) Options() Options { return s.opts }

func (s *Session) open(msaa int) error {
	sr := gpu.NewSoftwareRendererWithConfig(s.opts.W*s.opts.SS, s.opts.H*s.opts.SS, gpu.FormatUndefined, gpu.FormatDepth24Plus, msaa)
	r, err := scenemodel.NewRenderer(nil, sr.Device(), s.built, scenemodel.RendererOptions{Label: "kiln", SampleCount: msaa, ShadowResolution: uint32(s.opts.ShadowRes)})
	if err != nil {
		sr.Close()
		return fmt.Errorf("render: %w", err)
	}
	if got := r.SampleCount(); got != msaa {
		_ = r.Close()
		sr.Close()
		return fmt.Errorf("render: the scene renderer resolved msaa %d to %d", msaa, got)
	}
	s.sr, s.r = sr, r
	return nil
}

// Camera returns the scene's active camera with the session's aspect ratio. Call it after posing the scene, so an animated camera node is read at its current transform.
func (s *Session) Camera() (*scene3d.Camera, bool) {
	return s.built.ActiveCamera(float32(s.opts.W) / float32(s.opts.H))
}

// Frame renders the scene's current pose from cam and returns the W x H image. It returns ErrEmptyRender, together with the image and stats, when nothing was drawn.
func (s *Session) Frame(cam *scene3d.Camera) (*image.RGBA, Stats, error) {
	if s.closed {
		return nil, Stats{}, errors.New("render: Frame on a closed session")
	}
	if cam == nil {
		return nil, Stats{}, errors.New("render: nil camera")
	}
	start := time.Now()
	ps, err := s.r.PrepareScene(cam)
	if err != nil {
		return nil, Stats{}, fmt.Errorf("render: %w", err)
	}
	bg := s.r.ClearColor(ClearColor)
	dev := s.sr.Device()
	enc := dev.BeginEncoder()
	s.r.RecordScene(enc, gpu.RenderPassDesc{
		Label:            "kiln",
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: bg}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	dev.Submit(enc.Finish())
	s.sr.WaitIdle()
	if err := s.sr.LastError(); err != nil {
		return nil, Stats{}, fmt.Errorf("render: software gpu: %w", err)
	}
	raw := s.sr.Image()
	empty := ps.VisibleItems == 0 || uniform(raw, rgba8(bg))
	img := downsample(raw, s.opts.SS)
	st := Stats{
		Width: s.opts.W, Height: s.opts.H, SS: s.opts.SS, MSAA: s.opts.MSAA,
		TotalItems: ps.TotalItems, VisibleItems: ps.VisibleItems, CulledItems: ps.CulledItems,
		DrawCalls: ps.TotalDrawCalls, Triangles: ps.Triangles,
		Elapsed: time.Since(start),
	}
	if empty {
		return img, st, ErrEmptyRender
	}
	return img, st, nil
}

// Visible reports whether any part of the scene object objectID survived culling in the most recent frame.
func (s *Session) Visible(objectID string) bool {
	return s.r != nil && s.r.Visible(objectID)
}

// Close releases the scene renderer, then the software device. It is safe to call more than once.
func (s *Session) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	err := s.r.Close()
	s.sr.Close()
	s.r, s.sr = nil, nil
	return err
}

// rgba8 converts c (0xRRGGBBAA) to the 8-bit pixel the software device stores when it clears an RGBA8 target with c (nsgo internal/driver/gpu_software.go clearColorBuffer).
func rgba8(c core.Color) color.RGBA {
	return color.RGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// uniform reports whether every pixel of img equals c.
func uniform(img *image.RGBA, c color.RGBA) bool {
	b := img.Bounds()
	want := [4]uint8{c.R, c.G, c.B, c.A}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		for i := 0; i < len(row); i += 4 {
			if [4]uint8(row[i:i+4]) != want {
				return false
			}
		}
	}
	return true
}

// downsample box-averages each n x n block of src into one pixel, rounding to nearest, so the result is exact integer arithmetic on every architecture. With n == 1 it returns src.
func downsample(src *image.RGBA, n int) *image.RGBA {
	if n == 1 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx()/n, b.Dy()/n
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	area := uint32(n * n)
	for y := range h {
		for x := range w {
			var sum [4]uint32
			for sy := range n {
				off := src.PixOffset(b.Min.X+x*n, b.Min.Y+y*n+sy)
				for sx := range n {
					p := src.Pix[off+sx*4 : off+sx*4+4]
					sum[0] += uint32(p[0])
					sum[1] += uint32(p[1])
					sum[2] += uint32(p[2])
					sum[3] += uint32(p[3])
				}
			}
			d := dst.Pix[dst.PixOffset(x, y):]
			for c := range 4 {
				d[c] = uint8((sum[c] + area/2) / area)
			}
		}
	}
	return dst
}
