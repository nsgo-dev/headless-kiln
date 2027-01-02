package scenesurface

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
)

// The side in texels of the atlas a worn model is baked to when Options.Size says none: the smallest that gives an edge's wear edgeTexels across, from leastAtlas to usualAtlas, and up to mostAtlas where even leastTexels would not fit. One that holds only glazed parts may be as small as glazeAtlas.
const (
	glazeAtlas  = 256
	leastAtlas  = 1024
	usualAtlas  = 2048
	mostAtlas   = 4096
	edgeTexels  = 7
	leastTexels = 3
)

// skin is what one part looks like before it is worn.
type skin struct {
	surface                Surface
	base                   vec
	rough, metal           float64
	normalScale, occlusion float64
	// own are the maps a textured part comes with; a flat one is drawn with its surface's tile.
	own    bool
	maps   [4]*texsample.Sampler // base colour, normal, metallic-roughness, occlusion
	bodies map[Surface]*scenelook.Worn
	name   string
	// mean is the part's colour on average.
	mean vec
}

// facet is one triangle of the bake.
type facet struct {
	skin  *skin
	shell *shell
	// tile is the surface it is drawn with, one repeat covering repeat metres, and uv its corners' place on that tile or on the part's own maps, u and v the directions in which they run.
	tile   Surface
	repeat float64
	uv     [3][2]float64
	u, v   vec
	tint   [3]vec
	// pot is the glazed thing it belongs to, or nil.
	pot *pot
}

// baked is one part of the bake with its share of the facets.
type baked struct {
	d       *scenemodel.Drawable
	p       *scenemodel.Part
	skin    *skin
	first   int
	corners int
	place   math3d.Mat4
	perVtx  []math3d.Mat4
}

// carried reports whether m has nothing the bake would lose: its colours, factors and the four maps of glTF's base material.
func carried(m scenemodel.Material) bool {
	if m.AlphaMode != render3d.AlphaOpaque || m.BaseColor.W < 1 {
		return false
	}
	if m.UVTransform.IsIdentity() {
		m.UVTransform = render3d.UVTransform{}
	}
	return m == scenemodel.Material{
		Name: m.Name, Extras: m.Extras, BaseColor: m.BaseColor, Metallic: m.Metallic, Roughness: m.Roughness, IOR: m.IOR, Clearcoat: m.Clearcoat, ClearcoatRoughness: m.ClearcoatRoughness,
		BaseColorTexture: m.BaseColorTexture, MetallicRoughnessTexture: m.MetallicRoughnessTexture, NormalTexture: m.NormalTexture, OcclusionTexture: m.OcclusionTexture, NormalScale: m.NormalScale, OcclusionStrength: m.OcclusionStrength,
		AlphaCutoff: m.AlphaCutoff, DoubleSided: m.DoubleSided, VertexColors: m.VertexColors, UVTransform: m.UVTransform,
	}
}

// averaged is m without its maps, their averages in its factors, which is what tells its surface where its name does not.
func averaged(m *scenemodel.Material) *scenemodel.Material {
	out := *m
	out.BaseColorTexture, out.MetallicRoughnessTexture, out.NormalTexture, out.OcclusionTexture = nil, nil, nil, nil
	mean := func(t *scenemodel.Texture, srgb bool) [4]float64 {
		sum := [4]float64{1, 1, 1, 1}
		if t == nil {
			return sum
		}
		s, err := texsample.New(t)
		if err != nil {
			return sum
		}
		sum = [4]float64{}
		const n = 32
		for i := range n * n {
			c := s.Sample((float64(i%n)+0.5)/n, (float64(i/n)+0.5)/n, srgb)
			for k := range sum {
				sum[k] += c[k] / (n * n)
			}
		}
		return sum
	}
	c, f := mean(m.BaseColorTexture, true), mean(m.MetallicRoughnessTexture, false)
	out.BaseColor.X, out.BaseColor.Y, out.BaseColor.Z = out.BaseColor.X*float32(c[0]), out.BaseColor.Y*float32(c[1]), out.BaseColor.Z*float32(c[2])
	out.Roughness, out.Metallic = out.Roughness*float32(f[1]), out.Metallic*float32(f[2])
	return &out
}

func newSkin(p *scenemodel.Part, name string, s Surface) (*skin, error) {
	m := &p.Material
	k := &skin{surface: s, name: name, base: vec{float64(m.BaseColor.X), float64(m.BaseColor.Y), float64(m.BaseColor.Z)}, rough: float64(m.Roughness), metal: float64(m.Metallic), normalScale: float64(m.NormalScale), occlusion: float64(m.OcclusionStrength), bodies: map[Surface]*scenelook.Worn{}}
	k.mean = k.base
	if !textured(m) && m.OcclusionTexture == nil {
		return k, nil
	}
	k.own = true
	a := averaged(m)
	k.mean = vec{float64(a.BaseColor.X), float64(a.BaseColor.Y), float64(a.BaseColor.Z)}
	for i, t := range []*scenemodel.Texture{m.BaseColorTexture, m.NormalTexture, m.MetallicRoughnessTexture, m.OcclusionTexture} {
		if t == nil {
			continue
		}
		var err error
		if k.maps[i], err = texsample.New(t); err != nil {
			return nil, fmt.Errorf("material %q: %w", name, err)
		}
	}
	return k, nil
}

// bakeWear draws the parts of b that surface names a surface for on one atlas, with the wear their shape and o.Wear call for, and gives them its maps. Without wear it draws only the glazed and the coated parts. The parts keep their materials' names and get UVs of their own; the maps already hold their colours.
func bakeWear(ctx context.Context, b *scenemodel.Built, o Options, pick *picker, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string, res *Result) error {
	e := extent(b)
	if e <= 0 {
		return nil
	}
	var (
		parts  []*baked
		tris   [][3]vec
		worlds [][][3]vec
		others [][3]vec
		facets []facet
		// wearing and bare are the parts that tris and others belong to.
		wearing, bare []dressing
	)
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
			q := &baked{d: d, p: p, first: len(tris), place: at.World, perVtx: at.PerVtx}
			world := q.triangles()
			s := surface[p]
			if s == Plain || s == Kept || o.Wear <= 0 && s != Glaze && o.coats == nil {
				if p.Material.AlphaMode == render3d.AlphaOpaque && p.Material.Transmission == 0 {
					bare = append(bare, o.dressing(p, name, len(others)))
					others = append(others, world...)
				}
				continue
			}
			var err error
			if q.skin, err = newSkin(p, name(p), s); err != nil {
				return err
			}
			worlds = append(worlds, world)
			wearing = append(wearing, o.dressing(p, name, len(tris)))
			tris = append(tris, world...)
			q.corners = 3 * len(world)
			parts = append(parts, q)
		}
	}
	if len(tris) == 0 {
		return nil
	}
	straight := newStraightener(b)
	pieces := make([]*pieced, len(parts))
	courses := make([]*laying, len(parts))
	for i, q := range parts {
		pieces[i] = q.pieces(q.straight(worlds[i], straight), o, pick, e, uint64(i+1))
		courses[i] = pieces[i].courses(q.skin.surface, pick.turn(q.skin.name, q.skin.surface), &o, e)
	}
	level := bonds(courses)
	for i, q := range parts {
		facets = append(facets, q.facets(worlds[i], pieces[i], o, pick.turn(q.skin.name, q.skin.surface), e, level[i], res)...)
	}
	reach := wearReach(e)
	need := detail{least: leastAtlas, fine: edgeTexels / reach, coarse: leastTexels / reach}
	pots := findPots(tris, facets, o)
	if o.Wear <= 0 && pots != nil {
		// What a glaze does follows the size of its pot, not that of the furniture the pot stands on.
		small, large := pots.spans()
		need.least, need.small = glazeAtlas, leastTexels/wearReach(small)
		reach = wearReach(large)
	}
	uv, size, err := unwrapWorn(tris, o.Size, need)
	if err != nil {
		if small, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
			what := "-wear"
			if o.Wear <= 0 {
				what = "glaze"
			}
			if len(o.coats) > 0 {
				what = "coats"
			}
			return fmt.Errorf("%s: the model's %d UV charts do not fit an atlas of %d texels a side; give a larger -size, or do its parts one after another with -only", what, small.Charts, small.Size)
		}
		return err
	}
	if err := spread(ctx, b, parts, uv); err != nil {
		return err
	}
	texel := texelSize(tris, uv, size)
	res.Size = size
	if o.Wear > 0 {
		res.Texel = texel
	}
	pots.measure(texel)
	all := append(slices.Clone(tris), others...)
	form := newShape(all, reach, leastTexels*texel)
	for i := range bare {
		bare[i].first += len(tris)
	}
	coats, err := newCoating(ctx, all, append(wearing, bare...), e, &o)
	if err != nil {
		return err
	}
	tiles := map[tileKey]*tileMips{}
	for i := range facets {
		s := facets[i].tile
		if s == "" {
			continue
		}
		key := facets[i].skin.key(s)
		if tiles[key] != nil {
			continue
		}
		t, err := tileOf(ctx, key, Options{Seed: o.Seed, Strength: o.Strength, Kept: o.Kept})
		if err != nil {
			return err
		}
		if tiles[key], err = newTileMips(t, facets[i].skin.base); err != nil {
			return err
		}
	}
	for _, f := range facets {
		if coats == nil && f.skin.bodies[f.tile] == nil {
			body, rusts := f.skin.body(f.tile)
			f.skin.bodies[f.tile] = scenelook.NewWorn(body, o.Wear, reach, rusts, o.Seed)
		}
	}
	w := &wornAtlas{worn: o.Wear > 0, pots: pots, size: size, texel: texel, tris: tris, facets: facets, tiles: tiles, form: form, coats: coats}
	maps, err := w.draw(ctx, parts)
	if err != nil {
		return err
	}
	for _, q := range parts {
		m := &q.p.Material
		m.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: m.BaseColor.W}
		m.Metallic, m.Roughness = 1, 1
		m.BaseColorTexture, m.NormalTexture, m.NormalScale = maps[0], maps[1], 1
		m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = maps[2], maps[2], 1
		m.UVTransform = render3d.UVTransform{}
		q.p.VertexColors, q.p.Mesh.Colors, q.p.Mesh.LinearColors = nil, nil, nil
	}
	return nil
}

// dressing is the part p, whose triangles start at first.
func (o *Options) dressing(p *scenemodel.Part, name func(*scenemodel.Part) string, first int) dressing {
	d := dressing{first: first, material: name(p)}
	if o.part != nil {
		d.part = o.part(p)
	}
	return d
}

// triangles are the part's in the world, wound anticlockwise seen from outside, for a skinned part as its joints hold it at rest.
func (q *baked) triangles() [][3]vec {
	m := &q.p.Mesh
	pos := make([]vec, len(m.Positions))
	for i, p := range m.Positions {
		at := q.place
		if q.perVtx != nil {
			at = q.perVtx[i]
		}
		w := at.TransformPoint(p)
		pos[i] = vec{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	n := triangleCount(m)
	out := make([][3]vec, n)
	for t := range n {
		a, b, c := cornerOf(m, 3*t), cornerOf(m, 3*t+1), cornerOf(m, 3*t+2)
		if q.mirrored() {
			b, c = c, b
		}
		out[t] = [3]vec{pos[a], pos[b], pos[c]}
	}
	return out
}

// straight is world, the part's triangles, as they were before what the file says bent them.
func (q *baked) straight(world [][3]vec, s straightener) [][3]vec {
	if q.perVtx != nil || s[q.d.Node] == nil {
		return world
	}
	p := *q.p
	p.Mesh = s.mesh(q.d.Node, p.Mesh)
	w := *q
	w.p = &p
	return w.triangles()
}

func (q *baked) mirrored() bool {
	at := q.place
	if len(q.perVtx) > 0 {
		at = q.perVtx[0]
	}
	return sceneassembly.Mat4LinearDet(at) < 0
}

func triangleCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func cornerOf(m *render3d.Mesh, i int) int {
	if len(m.Indices) >= 3 {
		return int(m.Indices[i])
	}
	return i
}

// pieced is a part taken apart into its connected pieces, and the surface that suits each.
type pieced struct {
	pos    []vec
	tri    []int
	shells []shell
	suits  []Surface
}

// pieces takes the triangles world of the part apart.
func (q *baked) pieces(world [][3]vec, o Options, pick *picker, e float64, part uint64) *pieced {
	c := &pieced{pos: make([]vec, 0, 3*len(world))}
	for _, t := range world {
		c.pos = append(c.pos, t[0], t[1], t[2])
	}
	var n int
	c.tri, n = pieces(c.pos)
	c.shells = layOut(c.pos, c.tri, n, uint64(o.Seed)+part<<20)
	c.suits = o.suits(q.skin.surface, pick.quarried(q.skin.name), e, c.pos, c.tri, c.shells)
	return c
}

// courses are those of the pieces that are laid level in some, of a part of the surface s, or nil.
func (c *pieced) courses(s Surface, turn Grain, o *Options, e float64) *laying {
	if s == Stone {
		s = Masonry
	}
	if !level(s) || turn != "" && turn != Level {
		return nil
	}
	return &laying{pos: c.pos, tri: c.tri, shells: c.shells, s: s, repeat: o.repeat(s, e), of: c.suits}
}

// facets lays the part's triangles world on the tile that suits each of its pieces c, or on its own maps.
func (q *baked) facets(world [][3]vec, c *pieced, o Options, turn Grain, e float64, courses []bond, res *Result) []facet {
	pos, tri, shells := c.pos, c.tri, c.shells
	m := &q.p.Mesh
	colours := q.p.VertexColors
	if len(colours) != len(m.Positions) {
		colours = nil
	}
	out := make([]facet, len(world))
	drawn := map[Surface]*laid{}
	for t := range world {
		f := &out[t]
		f.skin, f.shell = q.skin, &shells[tri[t]]
		order := [3]int{0, 1, 2}
		if q.mirrored() {
			order = [3]int{0, 2, 1}
		}
		for k, c := range order {
			f.tint[k] = vec{1, 1, 1}
			if v := cornerOf(m, 3*t+c); colours != nil {
				f.tint[k] = vec{float64(colours[v].X), float64(colours[v].Y), float64(colours[v].Z)}
			}
		}
		if q.skin.own {
			if len(m.UVs) == len(m.Positions) {
				for k, c := range order {
					p := m.UVs[cornerOf(m, 3*t+c)]
					f.uv[k] = [2]float64{float64(p.X), float64(p.Y)}
				}
				f.u, f.v = uvAxes(world[t], f.uv)
			}
			continue
		}
		if q.skin.surface == Glaze || q.skin.surface == coated {
			// The pot draws it (findPots), or it has one colour below its coats.
			continue
		}
		f.tile = c.suits[tri[t]]
		f.repeat = o.repeat(f.tile, e)
		res.note(q.skin.name, f.tile, f.repeat)
		if drawn[f.tile] == nil {
			l := lay(pos, tri, shells, f.tile, turn, f.repeat, courses)
			l.ends(pos, tri, shells, f.tile, turn, f.repeat)
			drawn[f.tile] = &l
		}
		l := drawn[f.tile]
		if l.cuts != nil && l.cuts[t].surface != "" {
			f.tile, f.repeat = l.cuts[t].surface, l.cuts[t].repeat
		}
		f.u, f.v = l.u[t], l.v[t]
		copy(f.uv[:], l.uv[3*t:])
		if c.pos[3*t] != world[t][0] || c.pos[3*t+1] != world[t][1] || c.pos[3*t+2] != world[t][2] {
			// It was laid while it was straight and runs along with the bend.
			f.u, f.v = uvAxes(world[t], f.uv)
		}
	}
	return out
}

// uvAxes are the unit directions in which the texture coordinates uv grow across the triangle t.
func uvAxes(t [3]vec, uv [3][2]float64) (u, v vec) {
	e1, e2 := sub(t[1], t[0]), sub(t[2], t[0])
	a, b := uv[1][0]-uv[0][0], uv[1][1]-uv[0][1]
	c, d := uv[2][0]-uv[0][0], uv[2][1]-uv[0][1]
	det := a*d - b*c
	if math.Abs(det) < 1e-18 {
		return vec{}, vec{}
	}
	for k := range 3 {
		u[k] = (e1[k]*d - e2[k]*b) / det
		v[k] = (e2[k]*a - e1[k]*c) / det
	}
	return unit(u), unit(v)
}

// detail is how fine an atlas is to be, in texels to the metre: as fine as fine up to usualAtlas texels a side and as small up to leastAtlas, and never coarser than coarse. least is the smallest side to try.
type detail struct {
	least               int
	fine, small, coarse float64
}

// side is the side in texels of the atlas on which to lay out an area of square metres.
func (d detail) side(area float64) int {
	// Charts fill about six tenths of an atlas.
	size, wide := d.least, math.Sqrt(area/0.6)
	for size < usualAtlas && float64(size) < d.fine*wide || size < leastAtlas && float64(size) < d.small*wide {
		size *= 2
	}
	return size
}

// unwrapWorn unfolds the triangles onto one atlas, of size texels a side or, for 0, of the size need calls for, and returns the place of each corner.
func unwrapWorn(tris [][3]vec, size int, need detail) ([]math3d.Vec2, int, error) {
	m := render3d.Mesh{Indices: make([]uint32, 0, 3*len(tris))}
	at := map[vec]uint32{}
	area := 0.0
	for _, t := range tris {
		c := cross(sub(t[1], t[0]), sub(t[2], t[0]))
		area += length(c) / 2
		for _, p := range t {
			i, ok := at[p]
			if !ok {
				i = uint32(len(m.Positions))
				at[p] = i
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			}
			m.Indices = append(m.Indices, i)
		}
	}
	most, dense := size, 0.0
	if size == 0 {
		size, most, dense = need.side(area), mostAtlas, need.coarse
	}
	r, got, err := scenemesh.UnwrapForAtlas(m, math3d.Mat4Identity(), size, most, 0, dense, true)
	if err != nil {
		return nil, 0, err
	}
	if r.PerCorner {
		return r.UV2, got, nil
	}
	uv := make([]math3d.Vec2, len(m.Indices))
	for c, i := range m.Indices {
		uv[c] = r.UV2[i]
	}
	return uv, got, nil
}

// spread gives each part its corners of the atlas, and the normals and tangents its normal map is read with.
func spread(ctx context.Context, b *scenemodel.Built, parts []*baked, uv []math3d.Vec2) error {
	of := map[*scenemodel.Part]*baked{}
	for _, q := range parts {
		of[q.p] = q
		if len(q.p.Mesh.Normals) != len(q.p.Mesh.Positions) {
			q.p.Mesh = scenecore2.CloneMesh(q.p.Mesh)
			sceneassembly.EnsureFlatNormals(&q.p.Mesh)
		}
	}
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVProject: func(p *scenemodel.Part, _ render3d.Mesh, _ math3d.Mat4) (lightbake.UnwrapResult, bool) {
		q := of[p]
		if q == nil {
			return lightbake.UnwrapResult{}, false
		}
		mine := slices.Clone(uv[3*q.first : 3*q.first+q.corners])
		if q.mirrored() {
			for t := 0; t < len(mine); t += 3 {
				mine[t+1], mine[t+2] = mine[t+2], mine[t+1]
			}
		}
		return lightbake.UnwrapResult{UV2: mine, PerCorner: true}, true
	}}); err != nil {
		return err
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, q := range parts {
		if err := scenemesh.GltfTangents(&q.p.Mesh); err != nil {
			return err
		}
		// The part's vertices were split where its charts part, so a skinned one needs their matrices again.
		q.perVtx = sceneassembly.NewBakePlacement(q.d, q.p, jms).PerVtx
	}
	return nil
}

// texelSize is the side in metres of what one texel of the atlas covers, on average.
func texelSize(tris [][3]vec, uv []math3d.Vec2, size int) float64 {
	area, flat := 0.0, 0.0
	for t, q := range tris {
		area += length(cross(sub(q[1], q[0]), sub(q[2], q[0])))
		a, b, c := uv[3*t], uv[3*t+1], uv[3*t+2]
		flat += math.Abs(float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X))
	}
	if flat <= 0 {
		return 1e-3
	}
	return math.Sqrt(area/flat) / float64(size)
}

// wornAtlas is the bake of one atlas.
type wornAtlas struct {
	worn   bool
	pots   *pottery
	size   int
	texel  float64
	tris   [][3]vec
	facets []facet
	tiles  map[tileKey]*tileMips
	form   *shape
	coats  *coating
}

// draw paints the atlas and returns its base colour, normal and occlusion-roughness-metallic maps.
func (w *wornAtlas) draw(ctx context.Context, parts []*baked) ([3]*scenemodel.Texture, error) {
	var out [3]*scenemodel.Texture
	n := w.size
	maps := []sceneassembly.AtlasMap{sceneassembly.SRGBMap(), sceneassembly.NormalMap(), sceneassembly.LinearMap([3]float64{1, 0.5, 0})}
	imgs, err := drawAtlas(ctx, n, parts, w.form, w.tris, maps, func(near *near, d *drawn, out []float32) {
		s, n := w.texelAt(near, d.t, d.bw, unit(d.f.n))
		tn := d.f.local(n)
		for a := range 3 {
			out[a], out[3+a] = float32(s.Color[a]), float32(tn[a])
		}
		out[6], out[7], out[8] = float32(1-s.Shade), float32(min(1, max(0.04, s.Rough))), float32(s.Metal)
	})
	if err != nil {
		return out, err
	}
	for i, img := range imgs {
		out[i] = &scenemodel.Texture{Name: "worn_" + [3]string{"baseColor", "normal", "orm"}[i], Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	return out, nil
}

// drawnTile is the side in texels of the squares drawAtlas works in, in each of which the texels of one triangle follow one another.
const drawnTile = 8

// drawn is a texel of an atlas: the triangle t it lies on, the barycentric point bw there and the frame its normal map is read in.
type drawn struct {
	x, y int
	t    int32
	bw   vec
	f    frame
}

// drawAtlas draws maps of n a side over the texels the parts cover. texel draws one, three values for each map into out, and measures the form around it with near, which looks from its triangle, one of tris.
func drawAtlas(ctx context.Context, n int, parts []*baked, form *shape, tris [][3]vec, maps []sceneassembly.AtlasMap, texel func(near *near, d *drawn, out []float32)) ([]*image.NRGBA, error) {
	meshes := make([]render3d.Mesh, len(parts))
	frames := make([][]frame, len(parts))
	mirrored := make([]bool, len(parts))
	for i, q := range parts {
		meshes[i] = q.p.Mesh
		frames[i] = q.frames()
		mirrored[i] = q.mirrored()
	}
	owner, cut := scenesculpt.RasterizeAtlas(n, meshes)
	at := func(x, y int) (d drawn, ok bool) {
		own := owner[y*n+x]
		if own == scenesculpt.AtlasUncovered {
			return d, false
		}
		// A triangle smaller than a texel owns one by its middle.
		bw, i := vec{1.0 / 3, 1.0 / 3, 1.0 / 3}, own
		if own < 0 {
			i = -own - 2
		}
		t := cut[i]
		if own >= 0 {
			px, py, area := scenesculpt.AtlasTriUV(float64(n), &meshes[t.Mesh], t)
			bw = sceneassembly.AtlasBaryClamped(px, py, area, float64(x)+0.5, float64(y)+0.5)
		}
		f := &d.f
		for k, v := range t.Idx {
			c := &frames[t.Mesh][v]
			for a := range 3 {
				f.n[a] += bw[k] * c.n[a]
				f.t[a] += bw[k] * c.t[a]
			}
			f.w += bw[k] * c.w
		}
		if mirrored[t.Mesh] {
			bw[1], bw[2] = bw[2], bw[1]
		}
		d.x, d.y, d.t, d.bw = x, y, int32(parts[t.Mesh].first+t.Tri), bw
		return d, true
	}
	type scratch struct {
		near near
		tile []drawn
		out  []float32
	}
	idle := sync.Pool{New: func() any { return &scratch{near: near{s: form}, out: make([]float32, 3*len(maps))} }}
	return sceneassembly.DrawAtlas(n, owner, scenesculpt.ColorTextureDilation, maps, func(from, end int, rows [][]float32) error {
		return scenesculpt.ParallelCtx(ctx, (end-from+drawnTile-1)/drawnTile, func(i int) {
			s := idle.Get().(*scratch)
			defer idle.Put(s)
			top := from + i*drawnTile
			for left := 0; left < n; left += drawnTile {
				s.tile = s.tile[:0]
				for y := top; y < min(top+drawnTile, end); y++ {
					for x := left; x < min(left+drawnTile, n); x++ {
						if d, ok := at(x, y); ok {
							s.tile = append(s.tile, d)
						}
					}
				}
				for rest := s.tile; len(rest) > 0; {
					// The texels of the first one's triangle come first.
					t, k := rest[0].t, 0
					lo, hi := vec{math.Inf(1), math.Inf(1), math.Inf(1)}, vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
					for j := range rest {
						if rest[j].t != t {
							continue
						}
						rest[k], rest[j] = rest[j], rest[k]
						p := pointOn(&tris[t], rest[k].bw)
						for a := range 3 {
							lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
						}
						k++
					}
					s.near.look(t, lo, hi)
					for j := range rest[:k] {
						d := &rest[j]
						texel(&s.near, d, s.out)
						o := 3 * ((d.y-from)*n + d.x)
						for m, row := range rows {
							copy(row[o:o+3], s.out[3*m:])
						}
					}
					rest = rest[k:]
				}
			}
		})
	})
}

// pointOn is the barycentric point bw of the triangle q.
func pointOn(q *[3]vec, bw vec) vec {
	var p vec
	for i := range 3 {
		for a := range 3 {
			p[a] += bw[i] * q[i][a]
		}
	}
	return p
}

// frame is a vertex's normal and tangent in the world, w the side its bitangent lies on.
type frame struct {
	n, t vec
	w    float64
}

func (q *baked) frames() []frame {
	m, place := q.p.Mesh, q.place
	if q.perVtx != nil {
		m, place = sceneassembly.RestPoseMesh(m, q.perVtx), math3d.Mat4Identity()
	}
	turn, ok := scenecore1.WorldNormalMatrix(place)
	flip := 1.0
	if sceneassembly.Mat4LinearDet(place) < 0 {
		flip = -1
	}
	out := make([]frame, len(m.Positions))
	for i := range out {
		n := vec{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
		if ok {
			n = scenecore1.MulMat3Vec(turn, n)
		}
		out[i].n, out[i].w = unit(n), flip
		if i < len(m.Tangents) {
			t := m.Tangents[i]
			out[i].t = unit(sceneassembly.MulLinearMat4Vec(place, vec{float64(t.X), float64(t.Y), float64(t.Z)}))
			out[i].w = flip * float64(t.W)
		}
	}
	return out
}

// local is the world direction d in the frame's tangent space, as a normal map stores it.
func (f *frame) local(d vec) vec {
	n := unit(f.n)
	k := dot(f.t, n)
	t := unit(vec{f.t[0] - n[0]*k, f.t[1] - n[1]*k, f.t[2] - n[2]*k})
	if t == (vec{}) {
		t, _ = scenesculpt.OrthoBasis(n)
	}
	b := cross(n, t)
	side := 1.0
	if f.w < 0 {
		side = -1
	}
	return unit(vec{dot(d, t), side * dot(d, b), max(0.05, dot(d, n))})
}

// texelAt is the worn surface at the barycentric point bw of the triangle t, whose smooth normal is n, and the normal its relief gives it. near measures the shape around it.
func (w *wornAtlas) texelAt(near *near, t int32, bw vec, n vec) (scenelook.Sample, vec) {
	f, q := &w.facets[t], &w.tris[t]
	k := f.skin
	if n == (vec{}) {
		n = w.form.normal[t]
	}
	var p, tint vec
	var uv [2]float64
	for i := range 3 {
		for a := range 3 {
			p[a] += bw[i] * q[i][a]
			tint[a] += bw[i] * f.tint[i][a]
		}
		uv[0] += bw[i] * f.uv[i][0]
		uv[1] += bw[i] * f.uv[i][1]
	}
	if f.pot != nil {
		return w.glazedAt(near, t, p, n, tint)
	}
	base := scenelook.RGB{k.base[0] * tint[0], k.base[1] * tint[1], k.base[2] * tint[2]}
	rough, metal, open := k.rough, k.metal, 1.0
	relief := vec{0, 0, 1}
	if k.own {
		if s := k.maps[0]; s != nil {
			c := s.Sample(uv[0], uv[1], true)
			base = scenelook.RGB{base[0] * c[0], base[1] * c[1], base[2] * c[2]}
		}
		if s := k.maps[1]; s != nil {
			c := s.Sample(uv[0], uv[1], false)
			relief = vec{(2*c[0] - 1) * k.normalScale, (2*c[1] - 1) * k.normalScale, 2*c[2] - 1}
		}
		if s := k.maps[2]; s != nil {
			c := s.Sample(uv[0], uv[1], false)
			rough, metal = rough*c[1], metal*c[2]
		}
		if s := k.maps[3]; s != nil {
			open = 1 - k.occlusion*(1-s.Sample(uv[0], uv[1], false)[0])
		}
	} else if f.tile != "" {
		c := w.tiles[k.key(f.tile)].sample(uv[0], uv[1], w.texel/f.repeat)
		base = scenelook.RGB{base[0] * c[0], base[1] * c[1], base[2] * c[2]}
		relief, open = vec{c[3], c[4], c[5]}, c[6]
		rough, metal = min(1, rough*c[7]), metal*c[8]
	}
	// The relief of the surface itself, in the world: U runs along f.u and V, which points down an image, along f.v.
	bump := unit(vec{
		n[0]*relief[2] + f.u[0]*relief[0] - f.v[0]*relief[1],
		n[1]*relief[2] + f.u[1]*relief[0] - f.v[1]*relief[1],
		n[2]*relief[2] + f.u[2]*relief[0] - f.v[2]*relief[1],
	})
	use := near.at(p)
	if w.coats != nil {
		s, slope := w.coats.lay(k.name, &scenelook.Point{P: p, Up: n[1], Side: n, Open: open * (1 - use.crevice), Curv: use.edge - use.crevice, Groove: w.coats.groove(use.gap, w.texel), Corner: use.crevice, Along: -1, Low: -1, Base: base, Rough: rough, Metal: metal, Texel: w.texel})
		s.Shade = 1 - open*(1-s.Shade)
		return s, unit(sub(bump, slope))
	}
	ax := &f.shell.axes
	along := func(v vec) vec { return vec{dot(v, ax[0]), dot(v, ax[1]), dot(v, ax[2])} }
	in := scenelook.Point{P: along(p), Side: unit(along(n)), Base: base, Rough: rough, Metal: metal, Texel: w.texel}
	s, slope := k.bodies[f.tile].At(&in, scenelook.Use{Edge: use.edge, Crevice: use.crevice, Slope: along(use.slope)})
	s.Shade = 1 - open*(1-s.Shade)
	for a := range 3 {
		bump[a] -= ax[0][a]*slope[0] + ax[1][a]*slope[1] + ax[2][a]*slope[2]
	}
	return s, unit(bump)
}
