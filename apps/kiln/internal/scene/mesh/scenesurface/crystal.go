package scenesurface

import (
	"cmp"
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

// Crystal is something grown from crystal, each of whose pieces is milky at its root and clear at its tip. Light it gives off comes from inside.
const Crystal Surface = scenelook.Crystal

var crystalWords = words("crystal crystals amethyst quartz")

// grownCrystal reports whether m is called crystal and is solid to the eye: what the light goes through is glass.
func grownCrystal(m *scenemodel.Material) bool {
	return m.AlphaMode == render3d.AlphaOpaque && m.Transmission == 0 && !m.Unlit && m.EmissiveTexture == nil && named(m, crystalWords)
}

// The texels along a crystal's length: as many where the atlas has room, and at least as many where it is full.
const (
	crystalTexels      = 384
	leastCrystalTexels = 48
)

// gem is one piece of crystal.
type gem struct {
	look *scenelook.Look
	// at is its root, long its length and axes the directions across and along it.
	at   vec
	long float64
	axes [3]vec
	// bent is set for a piece that curls, whose length runs over its surface. spine is its centre line in even steps of that length, and round whether it is shaded as a smooth body, without faces of its own.
	bent, round bool
	spine       []knot
}

// knot is a place on the centre line of a gem that curls: the middle of the gem there, and the directions across and along it.
type knot struct {
	at   vec
	axes [3]vec
}

// knots is how many of them a gem has: enough for two full turns.
const knots = 48

// crystals is a bake of the crystal parts of a model.
type crystals struct {
	tris  [][3]vec
	parts []*baked
	skins []skin
	gems  []*gem
	of    []*gem
	part  []int32
	// along is how far each corner lies from its gem's root, as a share of its length.
	along [][3]float64
	bends *bends
	reach float64
	texel float64
}

// bakeCrystals gives the parts of the surface Crystal maps of their own on one atlas and keeps the other passes off them.
func bakeCrystals(ctx context.Context, b *scenemodel.Built, o Options, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string, res *Result) error {
	h := &crystals{}
	var others [][3]vec
	var names []string
	light := 0.0
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			at := sceneassembly.NewBakePlacement(d, p, jms)
			q := &baked{d: d, p: p, first: len(h.tris), place: at.World, perVtx: at.PerVtx}
			world := q.triangles()
			if surface[p] != Crystal {
				if p.Material.AlphaMode == render3d.AlphaOpaque && p.Material.Transmission == 0 {
					others = append(others, world...)
				}
				continue
			}
			surface[p] = Kept
			q.corners = 3 * len(world)
			h.tris = append(h.tris, world...)
			for range world {
				h.part = append(h.part, int32(len(h.parts)))
			}
			h.parts = append(h.parts, q)
			m := &p.Material
			h.skins = append(h.skins, skin{name: name(p), base: vec{float64(m.BaseColor.X), float64(m.BaseColor.Y), float64(m.BaseColor.Z)}, rough: float64(m.Roughness), metal: float64(m.Metallic)})
			light = max(light, float64(m.Emissive.X), float64(m.Emissive.Y), float64(m.Emissive.Z))
			names = append(names, name(p))
		}
	}
	if len(h.parts) == 0 {
		return nil
	}
	size := h.grow(o)
	for _, q := range h.parts {
		h.rounded(q)
	}
	if !(size > 0) {
		return nil
	}
	for _, n := range names {
		res.note(n, Crystal, size)
	}
	uv, side, err := unwrapWorn(h.tris, o.Size, detail{least: leastAtlas, fine: crystalTexels / size, small: crystalTexels / size, coarse: leastCrystalTexels / size})
	if err != nil {
		if small, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
			return fmt.Errorf("crystal: the %d UV charts of its pieces do not fit an atlas of %d texels a side; give a larger -size, or larger and fewer crystals", small.Charts, small.Size)
		}
		return err
	}
	if err := spread(ctx, b, h.parts, uv); err != nil {
		return err
	}
	h.texel = texelSize(h.tris, uv, side)
	h.reach = max(0.014*size, 2*h.texel)
	res.Size = max(res.Size, side)
	maps, err := h.draw(ctx, side, newShape(append(slices.Clone(h.tris), others...), h.reach, 3*h.texel), light)
	if err != nil {
		return err
	}
	for _, q := range h.parts {
		m := &q.p.Material
		lit := m.Emissive != (math3d.Vec3{})
		m.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: m.BaseColor.W}
		m.Metallic, m.Roughness = 1, 1
		m.BaseColorTexture, m.NormalTexture, m.NormalScale = maps[0], maps[1], 1
		m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = maps[2], maps[2], 1
		m.UVTransform = render3d.UVTransform{}
		if lit {
			glow := float32(light * mostGlow)
			m.EmissiveTexture, m.Emissive = maps[3], math3d.Vec3{X: glow, Y: glow, Z: glow}
		}
		q.p.VertexColors, q.p.Mesh.Colors, q.p.Mesh.LinearColors = nil, nil, nil
	}
	return nil
}

// mostGlow is the brightest a veil in a glowing crystal gets, in terms of its material's light.
const mostGlow = 7

// grow tells the pieces apart, finds the root and the length of each and returns the length of a usual one.
func (h *crystals) grow(o Options) float64 {
	pos := make([]vec, 0, 3*len(h.tris))
	for _, t := range h.tris {
		pos = append(pos, t[0], t[1], t[2])
	}
	h.bends = newBends(pos)
	tri, n := pieces(pos)
	of := make([][]int, n)
	for t, k := range tri {
		of[k] = append(of[k], t)
	}
	middle := vec{}
	for _, p := range pos {
		for a := range 3 {
			middle[a] += p[a] / float64(len(pos))
		}
	}
	h.of, h.along = make([]*gem, len(h.tris)), make([][3]float64, len(h.tris))
	type size struct{ long, area float64 }
	var sizes []size
	whole := 0.0
	for k, list := range of {
		g := h.stem(list, middle)
		g.look = scenelook.NewLook(scenelook.Named(scenelook.Crystal), o.Strength, 0.25, nil, o.Seed+int64(k)*7919)
		g.look.Fit(g.long, g.thick(h, list))
		for _, t := range list {
			h.of[t] = g
		}
		h.gems = append(h.gems, g)
		area := g.long * g.thick(h, list)
		sizes, whole = append(sizes, size{g.long, area}), whole+area
	}
	slices.SortFunc(sizes, func(a, b size) int { return cmp.Compare(b.long, a.long) })
	// A cluster is looked at as a whole: its larger crystals say how fine its maps are, however many small ones stand about them.
	seen := 0.0
	for _, s := range sizes {
		if seen += s.area; seen >= 0.4*whole {
			return s.long
		}
	}
	return 0
}

// thick is how wide the gem is across its length, twice the mean distance of its surface from its centre line.
func (g *gem) thick(h *crystals, list []int) float64 {
	area, sum := 0.0, 0.0
	for _, t := range list {
		q := &h.tris[t]
		area += length(cross(sub(q[1], q[0]), sub(q[2], q[0]))) / 2
	}
	sum = area / (math.Pi * max(g.long, 1e-9))
	return max(sum, g.long/40)
}

// stem finds the two ends of the piece the triangles in list make, walking over its surface, and takes for its root the one with more surface or, when they are alike, the one nearer the middle of the whole cluster, where crystals grow from.
func (h *crystals) stem(list []int, middle vec) *gem {
	id := map[vec]int{}
	var at []vec
	type edge struct {
		to   int
		long float64
	}
	var ways [][]edge
	corner := make([][3]int, len(list))
	for i, t := range list {
		for c, p := range h.tris[t] {
			v, ok := id[p]
			if !ok {
				v = len(at)
				id[p] = v
				at, ways = append(at, p), append(ways, nil)
			}
			corner[i][c] = v
		}
		for c := range 3 {
			a, b := corner[i][c], corner[i][(c+1)%3]
			d := length(sub(at[a], at[b]))
			ways[a], ways[b] = append(ways[a], edge{b, d}), append(ways[b], edge{a, d})
		}
	}
	walk := func(from int) ([]float64, int) {
		far := make([]float64, len(at))
		for v := range far {
			far[v] = math.Inf(1)
		}
		far[from] = 0
		q := &frontier{{from, 0}}
		end := from
		for q.Len() > 0 {
			s := heap.Pop(q).(reached)
			if s.far > far[s.v] {
				continue
			}
			if s.far > far[end] || s.far == far[end] && s.v < end {
				end = s.v
			}
			for _, e := range ways[s.v] {
				if d := s.far + e.long; d < far[e.to] {
					far[e.to] = d
					heap.Push(q, reached{e.to, d})
				}
			}
		}
		return far, end
	}
	_, a := walk(0)
	fromA, b := walk(a)
	whole := max(fromA[b], 1e-9)
	// over calls f with places spread evenly over the piece's surface, each with its weights on a triangle's corners and the area it stands for.
	over := func(f func(i int, w [3]float64, area float64)) {
		const n = 8
		for i, t := range list {
			q := &h.tris[t]
			area := length(cross(sub(q[1], q[0]), sub(q[2], q[0]))) / (2 * n * n)
			for a := range n {
				for b := range 2*(n-a) - 1 {
					u, v := (float64(a)+1.0/3)/n, (float64(b/2)+1.0/3)/n
					if b%2 == 1 {
						u, v = u+1.0/(3*n), v+1.0/(3*n)
					}
					f(i, [3]float64{1 - u - v, u, v}, area)
				}
			}
		}
	}
	blend := func(i int, w [3]float64, far []float64) float64 {
		c := corner[i]
		return w[0]*far[c[0]] + w[1]*far[c[1]] + w[2]*far[c[2]]
	}
	// ends are the two ends of the piece by how far each vertex lies along it, each the middle and the area of the surface within a seventh of its length.
	ends := func(far []float64, lo, hi float64) (at [2]vec, area [2]float64) {
		over(func(i int, w [3]float64, a float64) {
			k := (blend(i, w, far) - lo) / max(hi-lo, 1e-9)
			e := 0
			if k > 6.0/7 {
				e = 1
			} else if k > 1.0/7 {
				return
			}
			p := pointOn(&h.tris[list[i]], w)
			for c := range 3 {
				at[e][c] += p[c] * a
			}
			area[e] += a
		})
		for e := range 2 {
			for c := range 3 {
				at[e][c] /= max(area[e], 1e-30)
			}
		}
		return at, area
	}
	g := &gem{long: length(sub(at[b], at[a]))}
	g.bent = whole > 1.35*g.long
	far, lo, hi := fromA, 0.0, whole
	tips, area := ends(far, lo, hi)
	ax := vec{0, 1, 0}
	if g.bent {
		g.long = whole
	} else {
		// The straight line between the middles of both ends is the crystal's own axis, once the ends are cut square to it.
		far = make([]float64, len(at))
		for range 4 {
			ax = unit(sub(tips[1], tips[0]))
			lo, hi = math.Inf(1), math.Inf(-1)
			for v, p := range at {
				far[v] = dot(sub(p, tips[0]), ax)
				lo, hi = min(lo, far[v]), max(hi, far[v])
			}
			tips, area = ends(far, lo, hi)
		}
		g.long = hi - lo
	}
	flip := area[1] > 1.15*area[0] || area[1] > 0.87*area[0] && length(sub(tips[1], middle)) < length(sub(tips[0], middle))
	g.at = tips[0]
	if g.bent {
		sum, n := make([]vec, knots), make([]float64, knots)
		over(func(i int, w [3]float64, a float64) {
			k := (blend(i, w, far) - lo) / max(hi-lo, 1e-9)
			if flip {
				k = 1 - k
			}
			j := min(knots-1, max(0, int(k*knots)))
			p := pointOn(&h.tris[list[i]], w)
			for c := range 3 {
				sum[j][c] += p[c] * a
			}
			n[j] += a
		})
		g.spine = spine(sum, n)
	}
	if flip {
		g.at = tips[1]
		if !g.bent {
			ax = vec{-ax[0], -ax[1], -ax[2]}
		}
	}
	u := unit(cross(ax, vec{0.36, 0.48, 0.8}))
	g.axes = [3]vec{u, cross(ax, u), ax}
	for i, t := range list {
		for c, v := range corner[i] {
			k := (far[v] - lo) / max(hi-lo, 1e-9)
			if flip {
				k = 1 - k
			}
			if g.bent {
				k = g.nearest(at[v], k)
			}
			h.along[t][c] = k
		}
	}
	return g
}

// spine is the centre line through the middles sum/n, without those whose n is nothing, as knots whose directions across turn no more than the line does.
func spine(sum []vec, n []float64) []knot {
	out := make([]knot, len(sum))
	var known []int
	for i := range sum {
		if n[i] > 0 {
			known = append(known, i)
			for c := range 3 {
				out[i].at[c] = sum[i][c] / n[i]
			}
		}
	}
	for i := range out {
		if n[i] > 0 || len(known) == 0 {
			continue
		}
		k, _ := slices.BinarySearch(known, i)
		a, b := known[max(k-1, 0)], known[min(k, len(known)-1)]
		t := 0.0
		if b > a {
			t = float64(i-a) / float64(b-a)
		}
		out[i].at = lerpVec(out[a].at, out[b].at, t)
	}
	// The ring of triangles a step holds is not a whole one, so its middle strays a little.
	for range 3 {
		last := out[0].at
		for i := 1; i+1 < len(out); i++ {
			now := out[i].at
			for c := range 3 {
				out[i].at[c] = (last[c] + 2*now[c] + out[i+1].at[c]) / 4
			}
			last = now
		}
	}
	across := vec{0.36, 0.48, 0.8}
	for i := range out {
		ax := unit(sub(out[min(i+1, len(out)-1)].at, out[max(i-1, 0)].at))
		k := dot(across, ax)
		u := unit(vec{across[0] - k*ax[0], across[1] - k*ax[1], across[2] - k*ax[2]})
		if u == (vec{}) {
			u = unit(cross(ax, vec{0.8, 0.36, 0.48}))
		}
		out[i].axes = [3]vec{u, cross(ax, u), ax}
		across = u
	}
	return out
}

// nearest is how far along the centre line, as a share of its length, the place on it nearest p lies, which is not far from the one at about. The way over the surface is shorter inside a bend than outside, and goes from corner to corner.
func (g *gem) nearest(p vec, about float64) float64 {
	const reach = knots / 8
	from, to := max(int(about*knots)-reach, 0), min(int(about*knots)+reach, knots-1)
	best, at := math.Inf(1), about
	for i := from; i < to; i++ {
		a, b := g.spine[i].at, g.spine[i+1].at
		way := sub(b, a)
		t := 0.0
		if l := dot(way, way); l > 0 {
			t = dot(sub(p, a), way) / l
		}
		if (i > 0 || t > 0) && (i+2 < knots || t < 1) {
			t = min(1, max(0, t))
		}
		if d := length(sub(p, lerpVec(a, b, t))); d < best {
			best, at = d, (float64(i)+0.5+t)/knots
		}
	}
	return min(1, max(0, at))
}

func lerpVec(a, b vec, t float64) vec {
	return vec{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// frame is the middle of the gem and the directions across and along it, the fraction along of its length from its root.
func (g *gem) frame(along float64) knot {
	if !g.bent {
		return knot{at: g.at, axes: g.axes}
	}
	t := min(knots-1, max(0, along*knots-0.5))
	i := min(knots-2, int(t))
	a, b := &g.spine[i], &g.spine[i+1]
	f := knot{at: lerpVec(a.at, b.at, t-float64(i))}
	ax := unit(lerpVec(a.axes[2], b.axes[2], t-float64(i)))
	u := lerpVec(a.axes[0], b.axes[0], t-float64(i))
	k := dot(u, ax)
	u = unit(vec{u[0] - k*ax[0], u[1] - k*ax[1], u[2] - k*ax[2]})
	f.axes = [3]vec{u, cross(ax, u), ax}
	return f
}

// hard is the cosine of the turn from which two faces that meet in an edge are two faces to the eye.
const hard = 0.94

// rounded marks the gems of the part q that curl and are shaded as round bodies. One with faces of its own has hard edges, where its shading breaks, that run along it: at least two of them from end to end.
func (h *crystals) rounded(q *baked) {
	m := &q.p.Mesh
	if h.of == nil || len(m.Normals) != len(m.Positions) {
		return
	}
	type side struct{ a, b math3d.Vec3 }
	seen := map[[2]vec]side{}
	edges := map[*gem]float64{}
	for t := q.first; t < q.first+q.corners/3; t++ {
		g := h.of[t]
		if !g.bent {
			continue
		}
		edges[g] += 0
		for c := range 3 {
			d := (c + 1) % 3
			key := [2]vec{h.tris[t][c], h.tris[t][d]}
			now := side{m.Normals[cornerOf(m, 3*(t-q.first)+c)].Norm(), m.Normals[cornerOf(m, 3*(t-q.first)+d)].Norm()}
			// The other triangle runs along the edge the other way.
			if o, ok := seen[[2]vec{key[1], key[0]}]; ok && o.b.Dot(now.a) < hard && o.a.Dot(now.b) < hard {
				edges[g] += math.Abs(h.along[t][c] - h.along[t][d])
			}
			seen[key] = now
		}
	}
	for g, long := range edges {
		g.round = long < 2
	}
}

// reached is a vertex and how far from the start it lies, and frontier those a walk goes on from, the nearest first.
type reached struct {
	v   int
	far float64
}

type frontier []reached

func (f frontier) Len() int { return len(f) }
func (f frontier) Less(i, j int) bool {
	return f[i].far < f[j].far || f[i].far == f[j].far && f[i].v < f[j].v
}
func (f frontier) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *frontier) Push(x any)   { *f = append(*f, x.(reached)) }
func (f *frontier) Pop() any {
	old := *f
	x := old[len(old)-1]
	*f = old[:len(old)-1]
	return x
}

// draw paints the atlas of n texels a side and returns its base colour, normal, occlusion-roughness-metallic and emissive maps, the last in terms of mostGlow times light.
func (h *crystals) draw(ctx context.Context, n int, form *shape, light float64) ([4]*scenemodel.Texture, error) {
	var out [4]*scenemodel.Texture
	maps := []sceneassembly.AtlasMap{sceneassembly.SRGBMap(), sceneassembly.NormalMap(), sceneassembly.LinearMap([3]float64{1, 0.5, 0}), sceneassembly.SRGBMap()}
	imgs, err := drawAtlas(ctx, n, h.parts, form, h.tris, maps, func(near *near, d *drawn, out []float32) {
		p := pointOn(&h.tris[d.t], d.bw)
		normal := unit(d.f.n)
		if normal == (vec{}) {
			normal = form.normal[d.t]
		}
		g, part := h.of[d.t], h.part[d.t]
		k, m := &h.skins[part], &h.parts[part].p.Material
		along := 0.0
		for c := range 3 {
			along += d.bw[c] * h.along[d.t][c]
		}
		f := g.frame(along)
		ax, rel := f.axes, sub(p, f.at)
		facing := vec{dot(normal, ax[0]), dot(normal, ax[1]), dot(normal, ax[2])}
		if g.bent && !g.round {
			// A face that follows the curl is one face, however its parts lean.
			if across := math.Hypot(facing[0], facing[1]); across > 0.3 {
				facing = vec{facing[0] / across, facing[1] / across, 0}
			}
		}
		in := scenelook.Point{P: vec{dot(rel, ax[0]), dot(rel, ax[1]), along * g.long}, Round: g.round, Side: facing, Up: normal[1], Open: 1 - near.creviceAt(p), Curv: h.bends.at(p, normal, h.reach), Along: along, Low: -1, Base: k.base, Rough: k.rough, Metal: k.metal, Texel: h.texel}
		s, slope := g.look.At(&in)
		bump := normal
		for a := range 3 {
			bump[a] -= ax[0][a]*slope[0] + ax[1][a]*slope[1] + ax[2][a]*slope[2]
		}
		tn := d.f.local(unit(bump))
		glow := 0.0
		if light > 0 {
			glow = min(1, g.look.Glow(&in, scenelook.RGB{float64(m.Emissive.X), float64(m.Emissive.Y), float64(m.Emissive.Z)})/mostGlow) / light
		}
		for a, e := range [3]float32{m.Emissive.X, m.Emissive.Y, m.Emissive.Z} {
			out[a], out[3+a], out[9+a] = float32(min(1, max(0, s.Color[a]))), float32(tn[a]), float32(glow*float64(e))
		}
		out[6], out[7], out[8] = float32((1-s.Shade)*(0.6+0.4*in.Open)), float32(min(1, max(0.04, s.Rough))), float32(s.Metal)
	})
	if err != nil {
		return out, err
	}
	for i, img := range imgs {
		out[i] = &scenemodel.Texture{Name: "crystal_" + [4]string{"baseColor", "normal", "orm", "emissive"}[i], Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	return out, nil
}
