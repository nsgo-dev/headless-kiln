package sceneproject

import (
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// projectBaseDilation is how many texels a model's base colour texture is grown past its UV charts before a bake reads it, so a sample near a chart's edge never blends in the gutter, which a generator leaves black and which would draw a dark line along every seam.
const projectBaseDilation = 8

// projectBaseSource is one part's own base colour as it was before a projection bake: its material's base colour factor times its vertex colours and its base colour texture, read through the UVs and triangles the part had then. The model's own fills read it texel by texel, a cutout or blended material keeps the alpha its shape comes from, and mesh segmentation reads its colours.
type ProjectBaseSource struct {
	Tris   int `json:"-" yaml:"-" xml:"-"`
	idx    []uint32
	uvs    []math3d.Vec2
	uvT    render3d.UVTransform
	tex    *scenecore4.BakeTex // nil without a texture
	factor [3]float64
	vc     []math3d.Vec4 // linear vertex colours, or nil
	alpha  bool          // the material draws its base colour's alpha (a cutout or a blend)
}

// captureProjectBase keeps every part's base colour source, sharing one dilated copy of each texture among the parts that sample it, kept in cache for a later capture of the same parts split apart. A triplanar material or a part without UVs keeps only its factor and vertex colours.
func CaptureProjectBase(ctx context.Context, parts []ProjectPart, cache map[*scenemodel.Texture]*scenecore4.BakeTex) (map[*scenemodel.Part]*ProjectBaseSource, error) {
	out := map[*scenemodel.Part]*ProjectBaseSource{}
	users := map[*scenemodel.Texture][]int{}
	var order []*scenemodel.Texture
	for i, pp := range parts {
		p := pp.P
		m := &p.Mesh
		n := len(m.Positions)
		bc := p.Material.BaseColor
		s := &ProjectBaseSource{Tris: ProjectTriCount(m), idx: m.Indices, uvs: m.UVs, uvT: p.Material.UVTransform.Normalized(), factor: [3]float64{float64(bc.X), float64(bc.Y), float64(bc.Z)}, alpha: p.Material.AlphaMode != render3d.AlphaOpaque}
		switch {
		case len(p.VertexColors) == n:
			s.vc = p.VertexColors
		case len(m.Colors) == n:
			s.vc = make([]math3d.Vec4, n)
			for v, c := range m.Colors {
				u := uint32(c)
				s.vc[v] = math3d.Vec4{X: scenesculpt.SrgbByteToLinear(uint8(u >> 24)), Y: scenesculpt.SrgbByteToLinear(uint8(u >> 16)), Z: scenesculpt.SrgbByteToLinear(uint8(u >> 8)), W: float32(uint8(u)) / 255}
			}
		}
		if t := p.Material.BaseColorTexture; t != nil && len(m.UVs) == n && !p.Material.Triplanar {
			if _, seen := users[t]; !seen {
				order = append(order, t)
			}
			users[t] = append(users[t], i)
		}
		out[p] = s
	}
	for _, t := range order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var srcs []*ProjectBaseSource
		for _, i := range users[t] {
			srcs = append(srcs, out[parts[i].P])
		}
		dt, ok := cache[t]
		if !ok {
			bt, err := scenecore5.NewBakeTex(t)
			if err == nil && bt != nil {
				dt = dilateBaseTex(bt, srcs)
			}
			// An undecodable texture leaves its parts with their factor and vertex colours.
			cache[t] = dt
		}
		for _, s := range srcs {
			s.tex = dt
		}
	}
	return out, nil
}

// colour is the linear base colour at barycentric bw of triangle t.
func (s *ProjectBaseSource) Colour(t int, bw [3]float64) [3]float64 {
	c, _ := s.rgba(t, bw)
	return c
}

// rgba is the linear base colour and alpha at barycentric bw of triangle t. The alpha leaves out the factor's, which the material keeps; it is 1 for a material that draws no alpha.
func (s *ProjectBaseSource) rgba(t int, bw [3]float64) ([3]float64, float64) {
	c, a := s.factor, 1.0
	vi := CornerIdx(s.idx, t)
	if s.vc != nil {
		var v [4]float64
		for k := range 3 {
			x := s.vc[vi[k]]
			v[0] += bw[k] * float64(x.X)
			v[1] += bw[k] * float64(x.Y)
			v[2] += bw[k] * float64(x.Z)
			v[3] += bw[k] * float64(x.W)
		}
		c, a = [3]float64{c[0] * v[0], c[1] * v[1], c[2] * v[2]}, a*v[3]
	}
	if s.tex != nil {
		var u, v float64
		for k := range 3 {
			uv := s.uvs[vi[k]]
			u += bw[k] * float64(uv.X)
			v += bw[k] * float64(uv.Y)
		}
		u, v = u*float64(s.uvT.Scale[0])+float64(s.uvT.Offset[0]), v*float64(s.uvT.Scale[1])+float64(s.uvT.Offset[1])
		x := s.tex.SampleBilinear(u, v, true)
		c, a = [3]float64{c[0] * x[0], c[1] * x[1], c[2] * x[2]}, a*x[3]
	}
	if !s.alpha {
		a = 1
	}
	return c, min(max(a, 0), 1)
}

// dilateBaseTex is a copy of t whose texels outside every UV triangle of srcs take, over projectBaseDilation passes, the mean of their covered 8-neighbours, so bilinear samples inside a chart never reach the gutter. Triangles reaching outside the unit square, which a repeating sampler wraps, are left out of the coverage.
func dilateBaseTex(t *scenecore4.BakeTex, srcs []*ProjectBaseSource) *scenecore4.BakeTex {
	w, h := t.Width, t.Height
	cov := make([]bool, w*h)
	for _, s := range srcs {
		for tri := range s.Tris {
			vi := CornerIdx(s.idx, tri)
			var px, py [3]float64
			out := false
			for k := range 3 {
				uv := s.uvs[vi[k]]
				u, v := float64(uv.X)*float64(s.uvT.Scale[0])+float64(s.uvT.Offset[0]), float64(uv.Y)*float64(s.uvT.Scale[1])+float64(s.uvT.Offset[1])
				if u < 0 || v < 0 || u > 1 || v > 1 {
					out = true
				}
				px[k], py[k] = u*float64(w), v*float64(h)
			}
			if out {
				continue
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			// Conservative: every texel the triangle touches counts, so a thin sliver still keeps its texels.
			x0, x1 := max(int(math.Floor(min(px[0], px[1], px[2]))), 0), min(int(math.Floor(max(px[0], px[1], px[2]))), w-1)
			y0, y1 := max(int(math.Floor(min(py[0], py[1], py[2]))), 0), min(int(math.Floor(max(py[0], py[1], py[2]))), h-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					if math.Abs(area) < 1e-12 || texelTouchesTri(px, py, area, x, y) {
						cov[y*w+x] = true
					}
				}
			}
		}
	}
	pix := make([]uint8, len(t.Pixels))
	copy(pix, t.Pixels)
	next := make([]bool, len(cov))
	for range projectBaseDilation {
		copy(next, cov)
		scenesculpt.Parallel(h, func(y int) {
			for x := range w {
				o := y*w + x
				if cov[o] {
					continue
				}
				var sum [4]int
				n := 0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						xx, yy := x+dx, y+dy
						if xx < 0 || yy < 0 || xx >= w || yy >= h || !cov[yy*w+xx] {
							continue
						}
						q := 4 * (yy*w + xx)
						for k := range 4 {
							sum[k] += int(pix[q+k])
						}
						n++
					}
				}
				if n == 0 {
					continue
				}
				for k := range 4 {
					pix[4*o+k] = uint8((sum[k] + n/2) / n)
				}
				next[o] = true
			}
		})
		cov, next = next, cov
	}
	dt := *t
	dt.Pixels = pix
	return &dt
}

// texelTouchesTri reports whether texel (x, y), the unit square at (x, y), overlaps the triangle (px, py) of twice the signed area area: its centre or a corner lies inside, or a triangle corner lies in the texel.
func texelTouchesTri(px, py [3]float64, area float64, x, y int) bool {
	for k := range 3 {
		if px[k] >= float64(x) && px[k] <= float64(x+1) && py[k] >= float64(y) && py[k] <= float64(y+1) {
			return true
		}
	}
	for _, c := range [5][2]float64{{0.5, 0.5}, {0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		cx, cy := float64(x)+c[0], float64(y)+c[1]
		w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
		w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
		if w0 >= 0 && w1 >= 0 && 1-w0-w1 >= 0 {
			return true
		}
	}
	return false
}

// bakeProjectBase reads every surface texel's base colour from src, the parts' sources by mesh index (nil where a part has none), averaging four samples spread over the texel so a texture denser than the atlas does not alias. Triangle t of a part after an unwrap is triangle t before it, which the unwrap keeps. alpha, three equal values per texel, is nil unless a source draws its alpha; it stays 1 where a part has no source.
func BakeProjectBase(ctx context.Context, size int, uvMeshes []render3d.Mesh, tris []scenesculpt.AtlasTri, owner []int32, src []*ProjectBaseSource) (out, alpha []float32, err error) {
	n := size * size
	out = make([]float32, 3*n)
	if slices.ContainsFunc(src, func(s *ProjectBaseSource) bool { return s != nil && s.alpha }) {
		alpha = make([]float32, 3*n)
		for i := range alpha {
			alpha[i] = 1
		}
	}
	fs := float64(size)
	err = scenesculpt.ParallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			own := owner[o]
			if own == scenesculpt.AtlasUncovered {
				continue
			}
			var t scenesculpt.AtlasTri
			if own < 0 {
				t = tris[-own-2]
			} else {
				t = tris[own]
			}
			s := src[t.Mesh]
			if s == nil || t.Tri >= s.Tris {
				continue
			}
			var c [3]float64
			var a float64
			if own < 0 {
				c, a = s.rgba(t.Tri, [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3})
			} else {
				px, py, area := scenesculpt.AtlasTriUV(fs, &uvMeshes[t.Mesh], t)
				for _, d := range [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
					bw := sceneassembly.AtlasBaryClamped(px, py, area, float64(x)+d[0], float64(y)+d[1])
					sc, sa := s.rgba(t.Tri, bw)
					c, a = scenecore1.Add3(c, scenesculpt.Scale3(sc, 0.25)), a+sa/4
				}
			}
			out[3*o], out[3*o+1], out[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
			if alpha != nil {
				alpha[3*o], alpha[3*o+1], alpha[3*o+2] = float32(a), float32(a), float32(a)
			}
		}
	})
	return out, alpha, err
}

// projectBaseList is srcs in the order of parts.
func ProjectBaseList(parts []ProjectPart, srcs map[*scenemodel.Part]*ProjectBaseSource) []*ProjectBaseSource {
	out := make([]*ProjectBaseSource, len(parts))
	for i, pp := range parts {
		out[i] = srcs[pp.P]
	}
	return out
}
