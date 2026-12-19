// Package spritestack slices a model into the horizontal layers of a stacked sprite, the pseudo-3D technique where a game draws a model's top-down cross-sections bottom to top, each turned by the object's angle and a pixel or so above the one below.
package spritestack

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultWidth is the layer width in pixels along a mesh's longer horizontal side when Options sets neither Width nor PPM.
	DefaultWidth = 32
	// MaxSide bounds a layer's width and height in pixels.
	MaxSide = 1024
	// MaxLayers bounds the number of layers.
	MaxLayers = 1024
	// MaxVoxels bounds width × height × layers, which the slicer allocates densely.
	MaxVoxels = 1 << 24
)

// Options sets a mesh's slicing resolution and the drawables it slices; a .vox file slices voxel by voxel at FromVox's scale.
type Options struct {
	// PPM is pixels per metre; when 0, Width sets the scale.
	PPM float64
	// Width is the layer width in pixels along the longer horizontal side (DefaultWidth when 0 and PPM is 0).
	Width int
	// Layers is the number of layers the model's height is cut into; when 0, LayerHeight or else one pixel's size sets it.
	Layers int
	// LayerHeight is the height of a layer in metres.
	LayerHeight float64
	// Select, when set, slices only the drawables it accepts.
	Select func(*scenemodel.Drawable) bool
}

// Stack is a model's layers, bottom first, each a top-down cross-section: image x runs along +X and image y along +Z, the model's front at the bottom of the image.
type Stack struct {
	Layers []*image.NRGBA
	// W and H are each layer's size in pixels.
	W, H int
	// PPM is the layers' pixels per metre and SliceHeight a layer's height in metres.
	PPM, SliceHeight float64
	// Voxels counts the filled cells across every layer.
	Voxels int
	// Source is "mesh" or "vox".
	Source string
}

// UsageError is an option that cannot slice the model, reported to the caller as a usage error.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, a ...any) error { return &UsageError{Msg: fmt.Sprintf(format, a...)} }

// FromVox slices a MagicaVoxel .vox file: each voxel layer, bottom first, becomes one layer with every voxel one pixel in its palette colour. With up above 1 every voxel becomes up×up×up voxels; with down above 1 every down×down×down block becomes one voxel, the one nearest the block's centre (the upper middle voxel for an even size), so every pixel keeps an exact palette colour. At most one of up and down may exceed 1.
func FromVox(data []byte, up, down int) (*Stack, error) {
	if up < 1 || down < 1 || (up > 1 && down > 1) {
		return nil, usagef("the .vox scale must be a whole number or one over a whole number, got %d/%d", up, down)
	}
	g, err := sceneboids.ReadVoxGrid(data)
	if err != nil {
		return nil, err
	}
	// Source voxel s of output voxel o along an axis.
	src := func(o, size int) int { return min(size-1, (o*down+down/2)/up) }
	scaled := func(size int) int { return (size*up + down - 1) / down }
	w, h, n := scaled(g.Size[0]), scaled(g.Size[2]), scaled(g.Size[1])
	if w > MaxSide || h > MaxSide || n > MaxLayers || w*h*n > MaxVoxels {
		return nil, usagef("the .vox file's voxels scale to %dx%dx%d, beyond %d pixels a side, %d layers or %d voxels", w, n, h, MaxSide, MaxLayers, MaxVoxels)
	}
	scale := float64(up) / float64(down)
	st := &Stack{W: w, H: h, PPM: scale / sceneboids.DefaultVoxelSize, SliceHeight: sceneboids.DefaultVoxelSize / scale, Source: "vox"}
	for y := range n {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		sy := src(y, g.Size[1])
		for z := range h {
			sz := src(z, g.Size[2])
			for x := range w {
				idx := g.At(src(x, g.Size[0]), sy, sz)
				if idx == 0 {
					continue
				}
				c := g.Palette[idx]
				img.SetNRGBA(x, z, color.NRGBA{R: c[0], G: c[1], B: c[2], A: 255})
				st.Voxels++
			}
		}
		st.Layers = append(st.Layers, img)
	}
	return st, nil
}

// grid is the slicing lattice: column (i, k) of layer j is the cell with its centre at origin + ((i+0.5)·px, (j+0.5)·lh, (k+0.5)·px).
type grid struct {
	w, h, n int
	px, lh  float64
	origin  [3]float64
}

func (g *grid) index(i, j, k int) int { return (j*g.h+k)*g.w + i }

func (g *grid) center(v int) [3]float64 {
	i := v % g.w
	k := (v / g.w) % g.h
	j := v / (g.w * g.h)
	return [3]float64{g.origin[0] + (float64(i)+0.5)*g.px, g.origin[1] + (float64(j)+0.5)*g.lh, g.origin[2] + (float64(k)+0.5)*g.px}
}

// FromBuilt slices every visible triangle of b that opts.Select accepts. A part (one material primitive of a drawable) whose crossings close in every column is closed, and solid between them; a column whose crossings close across every part is solid between them too, so open parts that together close a mesh fill; every crossing also fills the cell on the model's side of its face, so open surfaces and shells thinner than a layer still show.
//
// A cell whose centre lies inside closed parts belongs to the one among them whose surface is nearest, and takes its colour from that part's surface or an open part's, never another closed part's, so where parts meet or overlap no pixel takes the colour of a part it is not inside. Each solid cell next to empty space or a cell of another part takes the colour of the nearest such surface point, preferring at equal distance its own part and then a face it lies behind, and cells inside take the colour of the nearest of those of their own part.
func FromBuilt(b *scenemodel.Built, opts Options) (*Stack, error) {
	if b == nil {
		return nil, errors.New("spritestack: no built geometry")
	}
	tris, parts, lo, hi := extractTriangles(b, opts.Select)
	if len(tris) == 0 {
		return nil, errors.New("spritestack: the model has no visible triangles")
	}
	g, err := newGrid(lo, hi, opts)
	if err != nil {
		return nil, err
	}
	f := fillColumns(g, tris, parts)
	colors := colorCells(g, tris, f)
	solid := f.solid
	st := &Stack{W: g.w, H: g.h, PPM: 1 / g.px, SliceHeight: g.lh, Source: "mesh"}
	for j := range g.n {
		img := image.NewNRGBA(image.Rect(0, 0, g.w, g.h))
		for k := range g.h {
			for i := range g.w {
				v := g.index(i, j, k)
				if solid[v] {
					img.SetNRGBA(i, k, colors[v])
					st.Voxels++
				}
			}
		}
		st.Layers = append(st.Layers, img)
	}
	return st, nil
}

func newGrid(lo, hi [3]float64, opts Options) (*grid, error) {
	ext := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	horiz := max(ext[0], ext[2])
	ppm := opts.PPM
	switch {
	case ppm < 0 || math.IsNaN(ppm) || math.IsInf(ppm, 0):
		return nil, usagef("pixels per metre must be positive, got %v", ppm)
	case ppm == 0:
		w := opts.Width
		if w == 0 {
			w = DefaultWidth
		}
		if w < 1 || w > MaxSide {
			return nil, usagef("layer width must be from 1 to %d pixels, got %d", MaxSide, w)
		}
		if !(horiz > 1e-12) {
			return nil, errors.New("spritestack: the model has no horizontal extent to fit a width to; set pixels per metre")
		}
		ppm = float64(w) / horiz
	}
	g := &grid{px: 1 / ppm}
	// The 1e-6 keeps a side that is a whole number of pixels from rounding up to one more.
	g.w = max(1, int(math.Ceil(ext[0]*ppm-1e-6)))
	g.h = max(1, int(math.Ceil(ext[2]*ppm-1e-6)))
	switch {
	case opts.Layers < 0 || opts.Layers > MaxLayers:
		return nil, usagef("layers must be from 1 to %d, got %d", MaxLayers, opts.Layers)
	case opts.LayerHeight < 0 || math.IsNaN(opts.LayerHeight) || math.IsInf(opts.LayerHeight, 0):
		return nil, usagef("layer height must be positive metres, got %v", opts.LayerHeight)
	case opts.Layers > 0:
		g.n = opts.Layers
		g.lh = ext[1] / float64(g.n)
		if !(g.lh > 1e-12) {
			g.lh = g.px
		}
	default:
		g.lh = opts.LayerHeight
		if g.lh == 0 {
			g.lh = g.px
		}
		g.n = max(1, int(math.Ceil(ext[1]/g.lh-1e-6)))
	}
	if g.w > MaxSide || g.h > MaxSide || g.n > MaxLayers || g.w*g.h*g.n > MaxVoxels {
		return nil, usagef("the model slices into %dx%d pixels by %d layers, beyond %d pixels a side, %d layers or %d cells; lower the resolution", g.w, g.h, g.n, MaxSide, MaxLayers, MaxVoxels)
	}
	g.origin = [3]float64{(lo[0] + hi[0] - float64(g.w)*g.px) / 2, lo[1], (lo[2] + hi[2] - float64(g.h)*g.px) / 2}
	return g, nil
}
