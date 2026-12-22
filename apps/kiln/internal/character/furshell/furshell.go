// Package furshell grooms game fur over a mesh, kiln fur's engine: shell layers pushed out along the normals, each alpha-tested with a strand mask, as Viva Piñata, Ghost of Tsushima and the Unity and Unreal shell fur assets draw fur and grass, and the NSGo Game strand fur (sceneformat.FurDoc) the same grooming describes.
package furshell

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
)

// Limits and defaults of the grooming options.
const (
	MinShells       = 1
	MaxShells       = 64
	DefaultShells   = 16
	DefaultLength   = 0.03
	DefaultDensity  = 5
	DefaultTexSize  = 256
	MinTexSize      = 64
	MaxTexSize      = 1024
	DefaultLenVar   = 0.2
	DefaultSeed     = 1
	MaxComb         = 2
	texelsPerStrand = 8
)

// Cutoffs are the glTF alphaCutoff of the shell materials: Cutoff for plain masks, whose strands are opaque, and RankCutoff for masks with Surface.Density, whose strands carry their rank in alpha.
const (
	Cutoff     = 0.5
	RankCutoff = 0.1
)

// Surface is the mesh fur grows on, in one space: indexed triangles with optional UVs and optional per-vertex grooming masks.
type Surface struct {
	Positions [][3]float64
	// Normals shade the layers; nil uses the welded smooth normals the shells are pushed along.
	Normals [][3]float64
	// UVs map the strand masks; nil projects them spherically about the bounds' centre, which seams where U wraps.
	UVs     [][2]float64
	Indices []uint32
	// Density, from 0 to 1 per vertex, keeps that share of the strands; nil keeps all of them.
	Density []float64
	// Length, from 0 to 1 per vertex, scales the fur's length; nil keeps it whole.
	Length []float64
}

// Options are the grooming inputs.
type Options struct {
	// Shells is how many shell layers grow over the base, from MinShells to MaxShells.
	Shells int
	// Length is the fur's length in metres.
	Length float64
	// Density is the strands per square centimetre of surface.
	Density float64
	// Width is a strand's root width in metres; 0 makes it 0.8 of the distance between strands.
	Width float64
	// TipWidth is a strand's tip width in metres, 0 for a pointed tip.
	TipWidth float64
	// LengthVariation, from 0 to 1, is the largest share by which a strand is randomly shortened.
	LengthVariation float64
	// Comb is the direction the fur is combed in, in the surface's space; its length, up to MaxComb, is how far the tips lean as a share of Length. Only its part along the surface counts.
	Comb [3]float64
	// Gravity, from 0 to 1, bends the fur down -Y as a share of Length at the tip.
	Gravity float64
	// Seed seeds the strands; the same seed gives the same masks.
	Seed int64
	// TexSize is the mask textures' width and height in pixels, a power of two from MinTexSize to MaxTexSize, with a strand every 8 pixels.
	TexSize int
}

// DefaultOptions returns the defaults kiln fur starts from.
func DefaultOptions() Options {
	return Options{Shells: DefaultShells, Length: DefaultLength, Density: DefaultDensity, LengthVariation: DefaultLenVar, Seed: DefaultSeed, TexSize: DefaultTexSize}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Shells < MinShells || o.Shells > MaxShells:
		return fmt.Errorf("shells must be from %d to %d, got %d", MinShells, MaxShells, o.Shells)
	case !finite(o.Length) || o.Length <= 0:
		return fmt.Errorf("length must be above 0 metres, got %v", o.Length)
	case !finite(o.Density) || o.Density <= 0:
		return fmt.Errorf("density must be above 0 strands per cm², got %v", o.Density)
	case !finite(o.Width) || o.Width < 0:
		return fmt.Errorf("width must be 0 or more metres, got %v", o.Width)
	case !finite(o.TipWidth) || o.TipWidth < 0:
		return fmt.Errorf("tip width must be 0 or more metres, got %v", o.TipWidth)
	case !finite(o.LengthVariation) || o.LengthVariation < 0 || o.LengthVariation > 1:
		return fmt.Errorf("length variation must be from 0 to 1, got %v", o.LengthVariation)
	case !finite(o.Comb[0]) || !finite(o.Comb[1]) || !finite(o.Comb[2]) || length(o.Comb) > MaxComb:
		return fmt.Errorf("comb must be a finite direction no longer than %d, got %v", MaxComb, o.Comb)
	case !finite(o.Gravity) || o.Gravity < 0 || o.Gravity > 1:
		return fmt.Errorf("gravity must be from 0 to 1, got %v", o.Gravity)
	case o.TexSize < MinTexSize || o.TexSize > MaxTexSize || o.TexSize&(o.TexSize-1) != 0:
		return fmt.Errorf("texture size must be a power of two from %d to %d, got %d", MinTexSize, MaxTexSize, o.TexSize)
	}
	return nil
}

// CellSize returns the distance in metres between strands at o.Density.
func (o Options) CellSize() float64 { return 0.01 / math.Sqrt(o.Density) }

// RootWidth returns o.Width, or 0.8 of CellSize when it is 0.
func (o Options) RootWidth() float64 {
	if o.Width > 0 {
		return o.Width
	}
	return 0.8 * o.CellSize()
}

// Layer is the base skin (Height 0) or one shell.
type Layer struct {
	// Height is the layer's height as a share of the fur's length: 0 for the base, i/Shells for shell i.
	Height    float64
	Positions [][3]float64
	Normals   [][3]float64
	// UVs are the surface's UVs scaled by Result.Tile, so the mask repeats at the strand density.
	UVs [][2]float64
	// Mask is the shell's strand mask, white strands whose alpha passes Result.Cutoff on clear texels, tiling seamlessly; nil for the base.
	Mask *image.NRGBA
	// Coverage is the share of Mask's texels that pass the cutoff, 1 for the base.
	Coverage float64
}

// Stats summarises a groom.
type Stats struct {
	Shells          int     `json:"shells"`
	SourceVertices  int     `json:"sourceVertices"`
	SourceTriangles int     `json:"sourceTriangles"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Area            float64 `json:"area"`
	UVArea          float64 `json:"uvArea"`
	Strands         int     `json:"strands"`
	CellSize        float64 `json:"cellSize"`
	RootWidth       float64 `json:"rootWidth"`
	Tile            float64 `json:"tile"`
	TexSize         int     `json:"texSize"`
	Cutoff          float64 `json:"alphaCutoff"`
	// Coverage is each shell's mask coverage, innermost first.
	Coverage []float64 `json:"coverage"`
	// ProjectedUVs is set when the surface had no UVs and the masks are projected.
	ProjectedUVs bool `json:"projectedUVs,omitempty"`
}

// Result is a groomed surface: Layers[0] is the base and the rest are the shells, all sharing Indices.
type Result struct {
	Layers  []Layer
	Indices []uint32
	// Alpha is each vertex's alpha, the Density mask, when the surface has one; the shells' vertex colours carry it so the rank-coded strands thin out.
	Alpha  []float64
	Cutoff float64
	Stats  Stats
}

// strand is one strand of the mask tile: its centre in cells, its height as a share of the fur's length, its rank against the density mask and its brightness.
type strand struct {
	x, y, h, rank, bright float64
}

// Groom grows o's shells over s.
func Groom(s Surface, o Options) (Result, error) {
	if err := o.Validate(); err != nil {
		return Result{}, err
	}
	n := len(s.Positions)
	if n == 0 || len(s.Indices) < 3 || len(s.Indices)%3 != 0 {
		return Result{}, errors.New("furshell: the surface has no triangles")
	}
	for _, i := range s.Indices {
		if int(i) >= n {
			return Result{}, fmt.Errorf("furshell: index %d is past the %d vertices", i, n)
		}
	}
	for _, c := range []struct {
		name string
		n    int
	}{{"normals", len(s.Normals)}, {"UVs", len(s.UVs)}, {"density", len(s.Density)}, {"length", len(s.Length)}} {
		if c.n != 0 && c.n != n {
			return Result{}, fmt.Errorf("furshell: %d %s for %d vertices", c.n, c.name, n)
		}
	}
	uvs := s.UVs
	projected := uvs == nil
	if projected {
		uvs = sphericalUVs(s.Positions)
	}
	welded := smoothNormals(s.Positions, s.Indices)
	shade := s.Normals
	if shade == nil {
		shade = welded
	}
	area, uvArea := 0.0, 0.0
	for t := 0; t < len(s.Indices); t += 3 {
		a, b, c := s.Indices[t], s.Indices[t+1], s.Indices[t+2]
		area += 0.5 * length(cross(sub(s.Positions[b], s.Positions[a]), sub(s.Positions[c], s.Positions[a])))
		ua, ub, uc := uvs[a], uvs[b], uvs[c]
		uvArea += 0.5 * math.Abs((ub[0]-ua[0])*(uc[1]-ua[1])-(uc[0]-ua[0])*(ub[1]-ua[1]))
	}
	if area <= 0 {
		return Result{}, errors.New("furshell: the surface has no area")
	}
	if uvArea <= 1e-12 {
		return Result{}, errors.New("furshell: the surface's UVs cover no area; remove them to project UVs instead")
	}
	cells := o.TexSize / texelsPerStrand
	strandsPerM2 := o.Density * 1e4
	tile := math.Sqrt(strandsPerM2*area/uvArea) / float64(cells)

	cutoff := Cutoff
	if s.Density != nil {
		cutoff = RankCutoff
	}
	strands := tileStrands(cells, o)
	rootR := clamp(o.RootWidth()/(2*o.CellSize()), 0.05, 0.7)
	tipR := clamp(o.TipWidth/(2*o.CellSize()), 0, 0.7)

	res := Result{Indices: append([]uint32(nil), s.Indices...), Cutoff: cutoff}
	if s.Density != nil {
		res.Alpha = make([]float64, n)
		for i, d := range s.Density {
			res.Alpha[i] = clamp(d, 0, 1)
		}
	}
	scaled := make([][2]float64, n)
	for i, uv := range uvs {
		scaled[i] = [2]float64{uv[0] * tile, uv[1] * tile}
	}
	down := [3]float64{0, -1, 0}
	for li := 0; li <= o.Shells; li++ {
		h := float64(li) / float64(o.Shells)
		l := Layer{Height: h, Positions: make([][3]float64, n), Normals: make([][3]float64, n), UVs: scaled, Coverage: 1}
		for i, p := range s.Positions {
			nv := welded[i]
			ln := o.Length
			if s.Length != nil {
				ln *= clamp(s.Length[i], 0, 1)
			}
			comb := sub(o.Comb, scale(nv, dot(o.Comb, nv)))
			bend := add(comb, scale(down, o.Gravity))
			l.Positions[i] = add(p, scale(add(scale(nv, h), scale(bend, h*h)), ln))
			l.Normals[i] = shade[i]
		}
		if li > 0 {
			l.Mask, l.Coverage = shellMask(strands, cells, o.TexSize, h, rootR, tipR, s.Density != nil, cutoff)
			res.Stats.Coverage = append(res.Stats.Coverage, l.Coverage)
		}
		res.Layers = append(res.Layers, l)
	}
	tris := len(s.Indices) / 3
	res.Stats = Stats{
		Shells:          o.Shells,
		SourceVertices:  n,
		SourceTriangles: tris,
		Vertices:        n * (o.Shells + 1),
		Triangles:       tris * (o.Shells + 1),
		Area:            area,
		UVArea:          uvArea,
		Strands:         int(math.Round(strandsPerM2 * area)),
		CellSize:        o.CellSize(),
		RootWidth:       o.RootWidth(),
		Tile:            tile,
		TexSize:         o.TexSize,
		Cutoff:          cutoff,
		Coverage:        res.Stats.Coverage,
		ProjectedUVs:    projected,
	}
	return res, nil
}

// tileStrands places one strand in each of the mask tile's cells, jittered and seeded by its cell so the tile repeats seamlessly.
func tileStrands(cells int, o Options) []strand {
	out := make([]strand, cells*cells)
	for cy := range cells {
		for cx := range cells {
			r := newRNG(uint64(o.Seed), uint64(cy*cells+cx))
			out[cy*cells+cx] = strand{
				x:      float64(cx) + 0.15 + 0.7*r.float(),
				y:      float64(cy) + 0.15 + 0.7*r.float(),
				h:      1 - o.LengthVariation*r.float(),
				rank:   RankCutoff + (1-RankCutoff)*r.float(),
				bright: 0.8 + 0.2*r.float(),
			}
		}
	}
	return out
}

// shellMask draws the strands that reach height h as discs tapering from rootR to tipR cells across their own length, and returns it with the share of texels at or above cutoff. A ranked mask writes each strand's alpha as cutoff/rank, so a vertex alpha below a strand's rank drops it under the cutoff.
func shellMask(strands []strand, cells, size int, h, rootR, tipR float64, ranked bool, cutoff float64) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	per := float64(size) / float64(cells)
	pass := uint8(math.Ceil(cutoff * 255))
	covered := 0
	for py := range size {
		for px := range size {
			x, y := (float64(px)+0.5)/per, (float64(py)+0.5)/per
			cx, cy := int(x), int(y)
			var best *strand
			bestD := math.Inf(1)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := cx+dx, cy+dy
					s := &strands[wrap(ny, cells)*cells+wrap(nx, cells)]
					if s.h < h {
						continue
					}
					t := h / s.h
					r := rootR + (tipR-rootR)*t
					sx, sy := s.x+float64(nx-wrap(nx, cells)), s.y+float64(ny-wrap(ny, cells))
					d := math.Hypot(x-sx, y-sy)
					if d < r && d < bestD {
						best, bestD = s, d
					}
				}
			}
			c := color.NRGBA{R: 230, G: 230, B: 230}
			if best != nil {
				v := uint8(math.Round(255 * best.bright))
				c = color.NRGBA{R: v, G: v, B: v, A: 255}
				if ranked {
					c.A = uint8(min(255, math.Ceil(255*cutoff/best.rank)))
				}
			}
			img.SetNRGBA(px, py, c)
			if c.A >= pass {
				covered++
			}
		}
	}
	return img, float64(covered) / float64(size*size)
}

func wrap(i, n int) int { return ((i % n) + n) % n }

// smoothNormals returns area-weighted vertex normals welded across vertices at the same position, so shells pushed along them do not crack at UV seams or hard edges.
func smoothNormals(pos [][3]float64, idx []uint32) [][3]float64 {
	type key [3]int64
	q := func(p [3]float64) key {
		return key{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
	}
	acc := map[key][3]float64{}
	for t := 0; t+2 < len(idx); t += 3 {
		a, b, c := pos[idx[t]], pos[idx[t+1]], pos[idx[t+2]]
		fn := cross(sub(b, a), sub(c, a))
		for _, p := range [3][3]float64{a, b, c} {
			k := q(p)
			acc[k] = add(acc[k], fn)
		}
	}
	out := make([][3]float64, len(pos))
	for i, p := range pos {
		v := acc[q(p)]
		if l := length(v); l > 1e-12 {
			out[i] = scale(v, 1/l)
		} else {
			out[i] = [3]float64{0, 1, 0}
		}
	}
	return out
}

// sphericalUVs projects pos onto a sphere about its bounds' centre.
func sphericalUVs(pos [][3]float64) [][2]float64 {
	lo, hi := pos[0], pos[0]
	for _, p := range pos {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	c := scale(add(lo, hi), 0.5)
	out := make([][2]float64, len(pos))
	for i, p := range pos {
		d := sub(p, c)
		l := length(d)
		if l < 1e-12 {
			d, l = [3]float64{0, 1, 0}, 1
		}
		out[i] = [2]float64{0.5 + math.Atan2(d[0], d[2])/(2*math.Pi), 0.5 - math.Asin(clamp(d[1]/l, -1, 1))/math.Pi}
	}
	return out
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }
func clamp(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

// rng is splitmix64 seeded by the groom's seed and a stream, so every cell draws its own numbers.
type rng struct{ s uint64 }

func newRNG(seed, stream uint64) *rng {
	r := &rng{s: seed*0x9e3779b97f4a7c15 ^ (stream+1)*0xbf58476d1ce4e5b9}
	r.next()
	return r
}

func (r *rng) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }
