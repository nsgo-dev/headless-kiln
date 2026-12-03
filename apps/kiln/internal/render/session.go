// Package render turns a built scene into pixels on the NSGo software GPU: one Session per scene renders frames one after another, with integer supersampling, a guard against frames where nothing was drawn, and periodic recycling of the GPU device to bound its memory.
package render

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// DefaultRecycleEvery is how many frames one software device renders before the Session replaces it, when Options.RecycleEvery is not positive.
	DefaultRecycleEvery = 16
	// MaxSS is the largest supersampling factor.
	MaxSS = 3
	// MaxInternalEdge is the largest internal (supersampled) width or height in pixels.
	MaxInternalEdge = 8192
)

// ClearColor is the color the frame is cleared to before the sky and the scene draw; a scene with a solid-color sky clears to that color instead.
var ClearColor = core.RGB(0x10141c)

// ErrEmptyRender means a frame drew nothing: no drawable survived culling, or every pixel still holds the clear color because the GPU dropped the draws (nsgo gpu/device.go:2952-2956 drops them without an error, https://github.com/nsgo-dev/nsgo/issues/3086; scenemodel.Renderer has no sample count, https://github.com/nsgo-dev/nsgo-game/issues/3083).
var ErrEmptyRender = errors.New("render: nothing was drawn")

// Options configures a Session.
type Options struct {
	// W and H are the output size in pixels.
	W, H int
	// SS is the supersampling factor 1..MaxSS: the frame is rendered at W·SS x H·SS and box-averaged down to W x H. Zero means 1.
	SS int
	// RecycleEvery is how many frames a software device renders before the Session closes it and creates a new one; not positive means DefaultRecycleEvery. The software device keeps every submitted frame (nsgo internal/driver/gpu_software.go:417, https://github.com/nsgo-dev/nsgo/issues/3084), so this bounds memory over long sequences.
	RecycleEvery int
}

func (o Options) normalized() (Options, error) {
	if o.SS == 0 {
		o.SS = 1
	}
	if o.RecycleEvery <= 0 {
		o.RecycleEvery = DefaultRecycleEvery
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
	// Width and Height are the output size; SS is the supersampling factor it was rendered with.
	Width, Height, SS int
	// TotalItems, VisibleItems and CulledItems count draw items before and after culling.
	TotalItems, VisibleItems, CulledItems int
	// DrawCalls is the number of draw calls of the main pass plan.
	DrawCalls int
	// Triangles is the number of triangles submitted by the visible items.
	Triangles uint64
	// Elapsed is the wall time of the frame, from prepare to the downsampled image.
	Elapsed time.Duration
}

// Session renders frames of one built scene. It keeps the Built and replaces its software device and scene renderer every RecycleEvery frames. A Session is not safe for concurrent use.
type Session struct {
	built  *scenemodel.Built
	opts   Options
	sr     *gpu.SoftwareRenderer
	r      *scenemodel.Renderer
	frames int // frames rendered by the current device
	closed bool
}

// NewSession validates o and creates the software device and scene renderer for b.
func NewSession(b *scenemodel.Built, o Options) (*Session, error) {
	if b == nil {
		return nil, errors.New("render: nil scene")
	}
	o, err := o.normalized()
	if err != nil {
		return nil, err
	}
	s := &Session{built: b, opts: o}
	if err := s.open(); err != nil {
		return nil, err
	}
	return s, nil
}

// Options returns the session's options with defaults applied.
func (s *Session) Options() Options { return s.opts }

func (s *Session) open() error {
	sr := gpu.NewSoftwareRenderer(s.opts.W*s.opts.SS, s.opts.H*s.opts.SS, gpu.FormatDepth24Plus)
	r, err := scenemodel.NewRenderer(nil, sr.Device(), s.built, scenemodel.RendererOptions{Label: "kiln"})
	if err != nil {
		sr.Close()
		return fmt.Errorf("render: %w", err)
	}
	s.sr, s.r, s.frames = sr, r, 0
	return nil
}

func (s *Session) release() error {
	var err error
	if s.r != nil {
		err = s.r.Close()
	}
	if s.sr != nil {
		s.sr.Close()
	}
	s.r, s.sr = nil, nil
	return err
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
	if s.r == nil || s.frames >= s.opts.RecycleEvery {
		if err := s.release(); err != nil {
			return nil, Stats{}, fmt.Errorf("render: recycle: %w", err)
		}
		if err := s.open(); err != nil {
			return nil, Stats{}, err
		}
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
	s.frames++
	if err := s.sr.LastError(); err != nil {
		return nil, Stats{}, fmt.Errorf("render: software gpu: %w", err)
	}
	raw := s.sr.Image()
	empty := ps.VisibleItems == 0 || uniform(raw, rgba8(bg))
	img := downsample(raw, s.opts.SS)
	st := Stats{
		Width: s.opts.W, Height: s.opts.H, SS: s.opts.SS,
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
	return s.release()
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
