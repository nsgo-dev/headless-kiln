// Package holepaint gives the caps that close holes of a textured model a place in its textures: the hole a chart has where the surface has one, or a small patch painted from the colours around the hole into texels no face reads. Without either, a cap takes texels of the rest of the atlas, stretched across it.
package holepaint

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// gridMax caps the side of the grid of texels an atlas keeps its free ones in.
	gridMax = 2048
	// gap is the texels of the grid a patch stays away from what faces read, and grows by itself, for filtering and mipmaps.
	gap = 4
	// patchMin and patchMax bound the side of a patch, in texels of the grid. It holds a smooth blend, which needs few.
	patchMin, patchMax = 6, 64
	// overlap is the share of a hole's texels other faces may read before the hole is taken for something else than one in a chart.
	overlap = 0.25
)

// Edge is an edge of the rim of a hole, with the triangle of the surface beside it.
type Edge struct {
	Part *scenemodel.Part
	// UVs are the UVs of the ends of the edge and of the triangle's third corner.
	UVs [3]math3d.Vec2
	// I and J number the ends among the corners of the hole.
	I, J int
}

// Painter finds the caps of one model their places.
type Painter struct {
	atlases map[*scenemodel.Texture]*atlas
	parts   []*scenemodel.Part
}

// atlas is a set of textures the same UVs read.
type atlas struct {
	parts []*scenemodel.Part
	// paintable says that every map of the atlas can be painted and is read through the first UVs as they are.
	paintable bool
	// tiled says that the UVs repeat the textures, so there is no free texel.
	tiled bool
	w, h  int
	// used marks the texels of the grid faces read, near those within gap of one, and taken the patches.
	used, near []bool
	// faces counts the faces over the centre of each texel, as far as two.
	faces    []uint8
	measured bool
	sheet    image.Rectangle
	shelf    image.Point // where the next patch of the shelf goes
	shelfH   int
	full     bool
	canvas   map[*scenemodel.Texture]*canvas
}

// canvas is a texture being painted.
type canvas struct {
	read *texsample.Sampler
	// img is the painted copy, nil until something is.
	img *image.NRGBA
	// back is the colour most texels far from any face have, when most have one.
	back    [3]uint8
	hasBack bool
	looked  bool
}

// New prepares to paint the caps of b's parts.
func New(b *scenemodel.Built) *Painter {
	p := &Painter{atlases: map[*scenemodel.Texture]*atlas{}}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p.parts = append(p.parts, &d.Parts[pi])
		}
	}
	for _, part := range p.parts {
		maps := sceneuvsets.Textures(&part.Material)
		if len(maps) == 0 || part.Material.Triplanar {
			continue
		}
		var a *atlas
		for _, m := range maps {
			if o := p.atlases[*m.Field]; o != nil && o != a {
				if a == nil {
					a = o
				} else {
					a.parts = append(a.parts, o.parts...)
					for t, at := range p.atlases {
						if at == o {
							p.atlases[t] = a
						}
					}
				}
			}
		}
		if a == nil {
			a = &atlas{canvas: map[*scenemodel.Texture]*canvas{}}
		}
		a.parts = append(a.parts, part)
		for _, m := range maps {
			p.atlases[*m.Field] = a
		}
	}
	return p
}

// atlasOf returns the atlas part reads, or nil when it has no maps.
func (p *Painter) atlasOf(part *scenemodel.Part) *atlas {
	if p == nil || part == nil || part.Material.Triplanar {
		return nil
	}
	maps := sceneuvsets.Textures(&part.Material)
	if len(maps) == 0 {
		return nil
	}
	return p.atlases[*maps[0].Field]
}

// Cap places the cap of a hole whose rim is edges. at are its corners on the plane of the cap and tris its triangles, where the corner len(at) is the middle of the hole, and part is the one it joins. It returns the UVs of the corners and of the middle, and whether the corners keep the UVs the surface has there, or false for a part without maps.
func (p *Painter) Cap(part *scenemodel.Part, edges []Edge, at [][2]float64, tris [][3]int) (uvs []math3d.Vec2, chart, ok bool) {
	a := p.atlasOf(part)
	if a == nil || len(at) < 3 {
		return nil, false, false
	}
	a.measure()
	if rim, whole := rimUVs(part, edges, len(at)); whole {
		if turnsAlike(rim, tris, edges) {
			if a.tiled || a.shared(edges) {
				return rim, true, true
			}
			if a.free(rim, tris) {
				if a.paintable {
					a.repaint(part, edges, rim, tris)
				}
				return rim, true, true
			}
		}
	}
	if a.tiled {
		return follow(part, edges, at), false, true
	}
	if a.paintable {
		if uvs, ok := a.patch(part, edges, at); ok {
			return uvs, false, true
		}
	}
	return flat(part, edges, len(at)), false, true
}

// Finish gives every part that reads a painted texture the new one.
func (p *Painter) Finish() {
	if p == nil {
		return
	}
	now := map[*scenemodel.Texture]*scenemodel.Texture{}
	for t, a := range p.atlases {
		c := a.canvas[t]
		if c == nil || c.img == nil {
			continue
		}
		painted := *t
		painted.Image, painted.Encoded = c.img, nil
		now[t] = &painted
	}
	if len(now) == 0 {
		return
	}
	for _, part := range p.parts {
		for _, m := range sceneuvsets.Textures(&part.Material) {
			if t := now[*m.Field]; t != nil {
				*m.Field = t
			}
		}
		for li := range part.LODs {
			if part.LODs[li].Material == nil {
				continue
			}
			for _, m := range sceneuvsets.Textures(part.LODs[li].Material) {
				if t := now[*m.Field]; t != nil {
					*m.Field = t
				}
			}
		}
	}
}

// rimUVs returns the UVs of the n corners of the hole and, last, of its middle, when edges all lie in one chart of the maps part reads.
func rimUVs(part *scenemodel.Part, edges []Edge, n int) ([]math3d.Vec2, bool) {
	uvs := make([]math3d.Vec2, n+1)
	have := make([]bool, n)
	near := func(a, b math3d.Vec2) bool {
		return math.Abs(float64(a.X-b.X)) < 1e-5 && math.Abs(float64(a.Y-b.Y)) < 1e-5
	}
	for _, e := range edges {
		if e.Part != part && !sameMaps(e.Part, part) {
			return nil, false
		}
		for k, c := range [2]int{e.I, e.J} {
			if have[c] && !near(uvs[c], e.UVs[k]) {
				return nil, false
			}
			uvs[c], have[c] = e.UVs[k], true
		}
	}
	if slices.Contains(have, false) {
		return nil, false
	}
	for c := range n {
		uvs[n].X += uvs[c].X / float32(n)
		uvs[n].Y += uvs[c].Y / float32(n)
	}
	return uvs, true
}

// sameMaps reports whether a and b, two materials of one surface, read the same textures.
func sameMaps(a, b *scenemodel.Part) bool {
	return slices.EqualFunc(sceneuvsets.Textures(&a.Material), sceneuvsets.Textures(&b.Material), func(x, y sceneuvsets.NamedTexture) bool {
		return x.Name == y.Name && *x.Field == *y.Field
	})
}

func area(a, b, c math3d.Vec2) float64 {
	return 0.5 * float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X))
}

// turnsAlike reports whether tris, laid out by uvs, all have an area and wind the way the faces along edges do. The outline of a chart, which is all around the faces rather than among them, winds the other way.
func turnsAlike(uvs []math3d.Vec2, tris [][3]int, edges []Edge) bool {
	pos, neg := 0.0, 0.0
	for _, t := range tris {
		if a := area(uvs[t[0]], uvs[t[1]], uvs[t[2]]); a > 0 {
			pos += a
		} else {
			neg -= a
		}
	}
	faces := 0.0
	for _, e := range edges {
		// The rim runs along its edges against the faces beside them.
		faces -= area(e.UVs[0], e.UVs[1], e.UVs[2])
	}
	// A sliver of the rim may turn over.
	return pos+neg > 0 && min(pos, neg) < 0.02*(pos+neg) && faces*(pos-neg) > 0
}

// measure marks the texels of a's grid its faces read.
func (a *atlas) measure() {
	if a.measured {
		return
	}
	a.measured, a.paintable = true, true
	for _, part := range a.parts {
		m := &part.Material
		for s := range sceneuvsets.Anisotropy + 1 {
			if !sceneuvsets.Plain(m, s) {
				a.paintable = false
			}
		}
		for _, t := range sceneuvsets.Textures(m) {
			if a.canvas[*t.Field] != nil {
				continue
			}
			c := &canvas{}
			a.canvas[*t.Field] = c
			tex := *t.Field
			if !paints(tex.Image) {
				a.paintable = false
				continue
			}
			var err error
			if c.read, err = texsample.New(tex); err != nil || c.read == nil {
				a.paintable = false
				continue
			}
			a.w, a.h = max(a.w, min(c.read.Width, gridMax)), max(a.h, min(c.read.Height, gridMax))
		}
	}
	if a.w == 0 {
		a.w, a.h = 256, 256
	}
	a.used = make([]bool, a.w*a.h)
	a.faces = make([]uint8, a.w*a.h)
	total := 0.0
	for _, part := range a.parts {
		m := &part.Mesh
		if len(m.UVs) != len(m.Positions) {
			continue
		}
		n := len(m.Indices)
		if n == 0 {
			n = len(m.Positions)
		}
		for c := 0; c+2 < n; c += 3 {
			var t [3]math3d.Vec2
			for k := range 3 {
				v := c + k
				if len(m.Indices) > 0 {
					v = int(m.Indices[v])
				}
				t[k] = m.UVs[v]
				if t[k].X < -1e-3 || t[k].Y < -1e-3 || t[k].X > 1+1e-3 || t[k].Y > 1+1e-3 {
					a.tiled = true
				}
			}
			if a.tiled {
				return
			}
			total += math.Abs(area(t[0], t[1], t[2]))
			a.fill(t, 0.75, func(o int) { a.used[o] = true })
			a.fill(t, 0, func(o int) { a.faces[o] = min(a.faces[o]+1, 2) })
		}
	}
	// Faces that share texels many times over are laid on a trim sheet or a tile.
	a.tiled = total > 1.5
	a.near = a.grow(a.used, gap)
}

// paints reports whether img holds texels of eight bits, which can be painted without losing any.
func paints(img image.Image) bool {
	switch img.(type) {
	case *image.NRGBA, *image.RGBA, *image.Gray, *image.YCbCr, *image.NYCbCrA, *image.Paletted:
		return true
	}
	return false
}

// fill calls fn with each texel of the grid whose centre lies in t or within reach texels of it.
func (a *atlas) fill(t [3]math3d.Vec2, reach float64, fn func(o int)) {
	fillTriangle(a.w, a.h, t, reach, func(x, y int) { fn(y*a.w + x) })
}

func fillTriangle(w, h int, t [3]math3d.Vec2, reach float64, fn func(x, y int)) {
	var p [3][2]float64
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for k := range 3 {
		p[k] = [2]float64{float64(t[k].X) * float64(w), float64(t[k].Y) * float64(h)}
		for i := range 2 {
			lo[i], hi[i] = min(lo[i], p[k][i]), max(hi[i], p[k][i])
		}
	}
	x0, x1 := max(int(math.Floor(lo[0]-reach-0.5)), 0), min(int(math.Ceil(hi[0]+reach-0.5)), w-1)
	y0, y1 := max(int(math.Floor(lo[1]-reach-0.5)), 0), min(int(math.Ceil(hi[1]+reach-0.5)), h-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if triangleDistance(p, [2]float64{float64(x) + 0.5, float64(y) + 0.5}) <= reach {
				fn(x, y)
			}
		}
	}
}

// triangleDistance is how far q lies from the triangle p, 0 inside it.
func triangleDistance(p [3][2]float64, q [2]float64) float64 {
	pos, neg := false, false
	best := math.Inf(1)
	for k := range 3 {
		a, b := p[k], p[(k+1)%3]
		c := (b[0]-a[0])*(q[1]-a[1]) - (b[1]-a[1])*(q[0]-a[0])
		pos, neg = pos || c > 0, neg || c < 0
		best = min(best, segmentDistance(a, b, q))
	}
	if !pos || !neg {
		if (p[1][0]-p[0][0])*(p[2][1]-p[0][1]) != (p[1][1]-p[0][1])*(p[2][0]-p[0][0]) {
			return 0
		}
	}
	return best
}

func segmentDistance(a, b, q [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = min(max(((q[0]-a[0])*dx+(q[1]-a[1])*dy)/l, 0), 1)
	}
	return math.Hypot(a[0]+t*dx-q[0], a[1]+t*dy-q[1])
}

// grow returns mask with every texel within by texels, along each axis, of a set one set too.
func (a *atlas) grow(mask []bool, by int) []bool {
	out := make([]bool, len(mask))
	tmp := make([]bool, len(mask))
	for y := range a.h {
		last := -by - 1
		for x := range a.w + by {
			if x < a.w && mask[y*a.w+x] {
				last = x
				for b := max(x-by, 0); b < x; b++ {
					tmp[y*a.w+b] = true
				}
			}
			if x < a.w && x-last <= by {
				tmp[y*a.w+x] = true
			}
		}
	}
	for x := range a.w {
		last := -by - 1
		for y := range a.h {
			if tmp[y*a.w+x] {
				last = y
				for b := max(y-by, 0); b < y; b++ {
					out[b*a.w+x] = true
				}
			}
			if y-last <= by {
				out[y*a.w+x] = true
			}
		}
	}
	return out
}

// free reports whether hardly any texel of the hole uvs and tris outline is read by a face.
func (a *atlas) free(uvs []math3d.Vec2, tris [][3]int) bool {
	all, read := 0, 0
	for _, t := range tris {
		a.fill([3]math3d.Vec2{uvs[t[0]], uvs[t[1]], uvs[t[2]]}, 0, func(o int) {
			all++
			if a.used[o] {
				read++
			}
		})
	}
	// The faces around the hole read the texels along its rim, which is most of a small one.
	return all < 64 || float64(read) <= overlap*float64(all)+2*math.Sqrt(float64(all))
}

// shared reports whether other faces read the same texels as those along edges, as the two halves of a mirrored model do. The hole has its picture then, from the other half.
func (a *atlas) shared(edges []Edge) bool {
	n := 0
	for _, e := range edges {
		x := int(float64(e.UVs[0].X+e.UVs[1].X+e.UVs[2].X) / 3 * float64(a.w))
		y := int(float64(e.UVs[0].Y+e.UVs[1].Y+e.UVs[2].Y) / 3 * float64(a.h))
		if x >= 0 && y >= 0 && x < a.w && y < a.h && a.faces[y*a.w+x] > 1 {
			n++
		}
	}
	return 2*n > len(edges)
}
