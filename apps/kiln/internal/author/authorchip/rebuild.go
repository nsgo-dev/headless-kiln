package authorchip

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// uvBox is the UV bounds of one island of source triangles.
type uvBox struct{ lo, hi [2]float64 }

// computeIslands groups the source triangles that share a corner at the same position and UV, so a chip face can mirror its projected UVs back into the island of the face it is cut from.
func computeIslands(w *drawWork) []uvBox {
	parent := make([]int, len(w.tris))
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	type cornerKey struct {
		part int
		p    cadcore.Vec3
		u, v uint32
	}
	first := make(map[cornerKey]int)
	for ti, t := range w.tris {
		parent[ti] = ti
		m := &w.d.Parts[t.part].Mesh
		if len(m.UVs) != len(m.Positions) {
			continue
		}
		for k := range 3 {
			uv := m.UVs[t.vi[k]]
			key := cornerKey{t.part, t.p[k], math.Float32bits(uv.X), math.Float32bits(uv.Y)}
			if j, ok := first[key]; ok {
				if a, b := find(ti), find(j); a != b {
					parent[max(a, b)] = min(a, b)
				}
			} else {
				first[key] = ti
			}
		}
	}
	ids := make(map[int]int)
	var boxes []uvBox
	for ti := range w.tris {
		t := &w.tris[ti]
		m := &w.d.Parts[t.part].Mesh
		t.island = -1
		if len(m.UVs) != len(m.Positions) {
			continue
		}
		root := find(ti)
		id, ok := ids[root]
		if !ok {
			id = len(boxes)
			ids[root] = id
			boxes = append(boxes, uvBox{lo: [2]float64{math.Inf(1), math.Inf(1)}, hi: [2]float64{math.Inf(-1), math.Inf(-1)}})
		}
		t.island = id
		for k := range 3 {
			uv := m.UVs[t.vi[k]]
			bx := &boxes[id]
			bx.lo[0], bx.lo[1] = min(bx.lo[0], float64(uv.X)), min(bx.lo[1], float64(uv.Y))
			bx.hi[0], bx.hi[1] = max(bx.hi[0], float64(uv.X)), max(bx.hi[1], float64(uv.Y))
		}
	}
	return boxes
}

// mirrorInto folds x back into [lo, hi] by reflecting it at the bounds, so texture detail keeps its scale past an island's edge.
func mirrorInto(x, lo, hi float64) float64 {
	if hi <= lo {
		return lo
	}
	for range 4 {
		switch {
		case x < lo:
			x = 2*lo - x
		case x > hi:
			x = 2*hi - x
		default:
			return x
		}
	}
	return max(lo, min(hi, x))
}

// cut subtracts the drawable's chips among all, unless the same chips were already cut.
func (w *drawWork) cut(all []*chip) {
	var mine []*chip
	for _, c := range all {
		if c.drawable == w.idx {
			mine = append(mine, c)
		}
	}
	if len(mine) == w.cutCount {
		return
	}
	w.cutCount, w.cutChips, w.failed, w.used = len(mine), mine, 0, nil
	res := w.poly
	if len(mine) > 0 {
		var tools []*cadcore.PolyMesh
		for k, c := range mine {
			tools = append(tools, c.cutters(k)...)
		}
		out, err := cadcore.BooleanBatch(w.poly, tools, cadcore.BoolSubtract)
		if err != nil {
			// Cut one chip at a time and leave out those the boolean rejects.
			out = w.poly
			for k, c := range mine {
				next, err := cadcore.BooleanBatch(out, c.cutters(k), cadcore.BoolSubtract)
				if err != nil {
					w.failed++
					continue
				}
				out = next
			}
		}
		res = dropFragments(out, w.shells)
	}
	w.result = res
	present := make(map[int]bool)
	for _, f := range res.Faces {
		if f.Tag == "inner" {
			if k, err := strconv.Atoi(f.Material[1:]); err == nil {
				present[k] = true
			}
		}
	}
	for k, c := range mine {
		if present[k] {
			w.used = append(w.used, c)
		}
	}
	w.resultTris = 0
	for _, f := range res.Faces {
		w.resultTris += len(res.TriangulateFace(f.Verts))
	}
	topo := res.CheckTopology()
	w.resultClosed = topo.Watertight && topo.BoundaryEdges == 0 && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0
}

// dropFragments keeps the keep largest shells of m, removing slivers two chips cut loose.
func dropFragments(m *cadcore.PolyMesh, keep int) *cadcore.PolyMesh {
	if m.CheckTopology().Shells <= keep {
		return m
	}
	parent := make([]int, len(m.Verts))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, f := range m.Faces {
		for _, v := range f.Verts[1:] {
			if a, b := find(f.Verts[0]), find(v); a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	vol := make(map[int]float64)
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			vol[find(f.Verts[0])] += m.Verts[t[0]].Dot(m.Verts[t[1]].Cross(m.Verts[t[2]])) / 6
		}
	}
	roots := make([]int, 0, len(vol))
	for r := range vol {
		roots = append(roots, r)
	}
	slices.SortFunc(roots, func(a, b int) int {
		if vol[a] != vol[b] {
			if vol[a] > vol[b] {
				return -1
			}
			return 1
		}
		return a - b
	})
	kept := make(map[int]bool)
	for _, r := range roots[:min(keep, len(roots))] {
		kept[r] = true
	}
	out := &cadcore.PolyMesh{Verts: m.Verts, SharpEdges: m.SharpEdges}
	for _, f := range m.Faces {
		if kept[find(f.Verts[0])] {
			out.Faces = append(out.Faces, f)
		}
	}
	return out
}

// rebuilder writes cut drawables back into their parts, sharing new MeshIDs and chip materials across the Built.
type rebuilder struct {
	b        *scenemodel.Built
	env      *placeEnv
	nextMesh uint32
	nextMat  uint32
	chipMats map[uint32]chipMat
	order    []uint32
}

type chipMat struct {
	id  uint32
	mat scenemodel.Material
}

// freshColors are the sRGB colours of the material a chip reveals: pale broken stone, raw wood and bare metal.
var freshColors = map[Preset]string{PresetStone: "#cdc5b6", PresetWood: "#d9b47c", PresetMetal: "#c8ccd1"}

// freshMix is how far auto moves the base colour towards the fresh colour: a little for stone, whose break is close to its weathered face, more for raw wood and nearly all the way for metal whose paint is gone.
var freshMix = map[Preset]float32{PresetStone: 0.3, PresetWood: 0.55, PresetMetal: 0.9}

func newRebuilder(b *scenemodel.Built, env *placeEnv) *rebuilder {
	r := &rebuilder{b: b, env: env, chipMats: make(map[uint32]chipMat), nextMesh: uint32(max(0, b.Meshes)), nextMat: uint32(max(0, b.Materials))}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			r.nextMesh = max(r.nextMesh, p.MeshID+1)
			r.nextMat = max(r.nextMat, p.MaterialID+1)
			for _, l := range p.LODs {
				r.nextMesh = max(r.nextMesh, l.MeshID+1)
			}
		}
	}
	return r
}

func (r *rebuilder) meshID() uint32 {
	id := r.nextMesh
	r.nextMesh++
	r.b.Meshes = max(r.b.Meshes, int(r.nextMesh))
	return id
}

// chipMaterial derives the material of the surface a chip reveals from the source part's: the same maps, the base colour moved towards the preset's fresh colour or -chip-color, rougher and without clearcoat, and bare metal for the metal preset.
func (r *rebuilder) chipMaterial(p *scenemodel.Part) (uint32, scenemodel.Material) {
	if cm, ok := r.chipMats[p.MaterialID]; ok {
		return cm.id, cm.mat
	}
	m := p.Material
	name := p.MaterialExportName()
	if n := r.env.names[p.MaterialID]; n != "" {
		name = n
	}
	m.Name = name + "_chip"
	hex, mix := freshColors[r.env.opts.Preset], freshMix[r.env.opts.Preset]
	if c := r.env.opts.ChipColor; c != "auto" {
		hex, mix = c, 1
	}
	if target, err := authormeshislands.ParseBooleanHexColor(hex); err == nil {
		m.BaseColor.X += (target.X - m.BaseColor.X) * mix
		m.BaseColor.Y += (target.Y - m.BaseColor.Y) * mix
		m.BaseColor.Z += (target.Z - m.BaseColor.Z) * mix
	}
	m.Clearcoat = 0
	switch r.env.opts.Preset {
	case PresetStone:
		m.Roughness = max(m.Roughness, 0.85)
	case PresetWood:
		m.Roughness = max(m.Roughness, 0.8)
	case PresetMetal:
		m.Metallic, m.Roughness = 1, 0.35
	}
	id := r.nextMat
	r.nextMat++
	r.b.Materials = max(r.b.Materials, int(r.nextMat))
	r.chipMats[p.MaterialID] = chipMat{id: id, mat: m}
	r.order = append(r.order, p.MaterialID)
	return id, m
}

func (r *rebuilder) materialNames() []string {
	var out []string
	for _, k := range r.order {
		out = append(out, r.chipMats[k].mat.Name)
	}
	return out
}

// outTri is one triangle of the cut result: from source triangle src, or a face of chip k.
type outTri struct {
	v    [3]int
	src  int
	chip int
	n    cadcore.Vec3
	area float64
}

// rebuild replaces the parts of w's drawable with the cut result and returns its triangles, those of the chips and the detail levels dropped.
func (r *rebuilder) rebuild(w *drawWork) (int, int, int) {
	res := w.result
	var tris []outTri
	for _, f := range res.Faces {
		src, ch := -1, -1
		if f.Tag == "inner" {
			ch, _ = strconv.Atoi(f.Material[1:])
		} else {
			src, _ = strconv.Atoi(f.Tag[1:])
		}
		for _, t := range res.TriangulateFace(f.Verts) {
			p0 := res.Verts[t[0]]
			cr := res.Verts[t[1]].Sub(p0).Cross(res.Verts[t[2]].Sub(p0))
			tris = append(tris, outTri{v: t, src: src, chip: ch, n: cr.Norm(), area: cr.Len()})
		}
	}
	for i := range tris {
		t := &tris[i]
		if t.chip >= 0 {
			t.src = w.chipSource(res, t)
		}
		if t.n.LenSq() == 0 {
			t.n = w.tris[t.src].n
		}
	}
	// Smooth chips (dents) share normals between their faces within 60 degrees.
	corners := make(map[[2]int][]int)
	for i, t := range tris {
		if t.chip >= 0 && w.cutChips[t.chip].smooth {
			for _, v := range t.v {
				corners[[2]int{v, t.chip}] = append(corners[[2]int{v, t.chip}], i)
			}
		}
	}

	parts := w.d.Parts
	base := make([]*outMesh, len(parts))
	chips := make([]*outMesh, len(parts))
	separate := r.env.opts.ChipColor != "none"
	local := make(map[int]math3d.Vec3)
	posOf := func(v int) math3d.Vec3 {
		if p, ok := local[v]; ok {
			return p
		}
		wp := res.Verts[v]
		p, ok := w.localPos[wp]
		if !ok {
			p = w.inv.TransformPoint(math3d.Vec3{X: float32(wp.X), Y: float32(wp.Y), Z: float32(wp.Z)})
		}
		local[v] = p
		return p
	}
	order := [3]int{0, 1, 2}
	if w.flip {
		order = [3]int{0, 2, 1}
	}
	maskAttr := r.env.opts.MaskAttribute
	chipTris := 0
	for _, t := range tris {
		st := w.tris[t.src]
		pi := st.part
		var om *outMesh
		if t.chip >= 0 && separate && !w.cutChips[t.chip].keep {
			if chips[pi] == nil {
				chips[pi] = newOutMesh(&parts[pi], maskAttr)
			}
			om = chips[pi]
		} else {
			if base[pi] == nil {
				base[pi] = newOutMesh(&parts[pi], maskAttr)
			}
			om = base[pi]
		}
		var corner [3]vattr
		for k, v := range t.v {
			wp := res.Verts[v]
			if t.chip < 0 {
				corner[k] = om.sample(st, baseBary(wp, st), nil, w.islands)
				continue
			}
			n := t.n
			if w.cutChips[t.chip].smooth {
				var acc cadcore.Vec3
				for _, j := range corners[[2]int{v, t.chip}] {
					if tris[j].n.Dot(t.n) > 0.5 {
						acc = acc.Add(tris[j].n.Scale(tris[j].area))
					}
				}
				if acc.LenSq() > 0 {
					n = acc.Norm()
				}
			}
			pb := planeBary(wp, st.p)
			corner[k] = om.sample(st, closestBary(wp, st.p), &pb, w.islands)
			corner[k].n = w.localNormal(n)
			corner[k].mask = 1
		}
		if t.chip >= 0 {
			chipTris++
			if om.hasTan {
				tan := triTangent([3]math3d.Vec3{posOf(t.v[0]), posOf(t.v[1]), posOf(t.v[2])}, [3]math3d.Vec2{corner[0].uv, corner[1].uv, corner[2].uv}, corner[0].n)
				for k := range corner {
					corner[k].tan = orthoTangent(tan, corner[k].n)
				}
			}
		}
		var idx [3]uint32
		for k := range 3 {
			idx[k] = om.add(t.v[k], posOf(t.v[k]), &corner[k])
		}
		om.m.Indices = append(om.m.Indices, idx[order[0]], idx[order[1]], idx[order[2]])
	}

	lods := 0
	var out []scenemodel.Part
	for pi := range parts {
		p := parts[pi]
		lods += len(p.LODs)
		if base[pi] == nil || len(base[pi].m.Indices) == 0 {
			continue
		}
		p.Mesh, p.VertexColors = base[pi].finish()
		p.MeshID, p.LODs = r.meshID(), nil
		out = append(out, p)
	}
	for pi := range parts {
		if chips[pi] == nil {
			continue
		}
		id, mat := r.chipMaterial(&parts[pi])
		m, vc := chips[pi].finish()
		out = append(out, scenemodel.Part{Mesh: m, VertexColors: vc, MeshID: r.meshID(), Material: mat, MaterialID: id})
	}
	w.d.Parts = out
	// The kept parts are copies of the originals, so their private mesh keys and prebuilt LOD levels still describe the uncut geometry; GeometryChanged refreshes them and grows b.Meshes so an in-process Renderer uploads the cut meshes.
	r.b.GeometryChanged(w.d)
	return len(tris), chipTris, lods
}

// chipSource picks the source triangle a chip face takes its UVs and colours from: the nearby face it most nearly faces the same way as.
func (w *drawWork) chipSource(res *cadcore.PolyMesh, t *outTri) int {
	ch := w.cutChips[t.chip]
	_, _, rad := ch.capsule()
	c := res.Verts[t.v[0]].Add(res.Verts[t.v[1]]).Add(res.Verts[t.v[2]]).Scale(1.0 / 3)
	best, bestScore := ch.f1, math.Inf(-1)
	for _, ti := range w.bvh.QueryPoint(c, rad*1.5, nil) {
		st := w.tris[ti]
		bc := closestBary(c, st.p)
		q := st.p[0].Scale(bc[0]).Add(st.p[1].Scale(bc[1])).Add(st.p[2].Scale(bc[2]))
		score := st.n.Dot(t.n) - 0.5*q.Sub(c).Len()/max(rad, 1e-12)
		if score > bestScore || (score == bestScore && ti < best) {
			best, bestScore = ti, score
		}
	}
	return best
}

// localNormal turns a world normal into the drawable's node space: the transpose of the world matrix, the inverse of its inverse transpose.
func (w *drawWork) localNormal(n cadcore.Vec3) math3d.Vec3 {
	m := w.world
	x := float64(m[0])*n.X + float64(m[1])*n.Y + float64(m[2])*n.Z
	y := float64(m[4])*n.X + float64(m[5])*n.Y + float64(m[6])*n.Z
	z := float64(m[8])*n.X + float64(m[9])*n.Y + float64(m[10])*n.Z
	l := math.Sqrt(x*x + y*y + z*z)
	if l == 0 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// baseBary is p's barycentric coordinates in source triangle t, exact at its corners and on its edges, so the faces a cut splits keep their attributes where they meet untouched ones.
func baseBary(p cadcore.Vec3, t srcTri) [3]float64 {
	for k := range 3 {
		if p == t.p[k] {
			var bc [3]float64
			bc[k] = 1
			return bc
		}
	}
	bc := planeBary(p, t.p)
	var sum float64
	for k := range bc {
		if bc[k] < 1e-9 {
			bc[k] = 0
		}
		sum += bc[k]
	}
	if sum == 0 {
		return [3]float64{1, 0, 0}
	}
	for k := range bc {
		bc[k] /= sum
	}
	return bc
}

// vattr is one output vertex's attributes.
type vattr struct {
	n      math3d.Vec3
	uv     math3d.Vec2
	uv2    math3d.Vec2
	tan    math3d.Vec4
	lin    math3d.Vec4
	vc     math3d.Vec4
	col8   int
	custom []float32
	mask   float32
}

// outMesh accumulates the rebuilt mesh of one part, with the attributes its source has.
type outMesh struct {
	src                             *scenemodel.Part
	hasN, hasUV, hasUV2, hasTan     bool
	hasLin, hasCol8, hasVC, hasMask bool
	custom                          []string
	comps                           []int
	maskAttr                        string
	m                               render3d.Mesh
	vc                              []math3d.Vec4
	cust                            [][]float32
	mask                            []float32
	dedup                           map[vkey]uint32
}

type vkey struct {
	v int
	h uint64
}

func newOutMesh(p *scenemodel.Part, maskAttr string) *outMesh {
	m := &p.Mesh
	n := len(m.Positions)
	o := &outMesh{
		src: p, maskAttr: maskAttr, dedup: make(map[vkey]uint32),
		hasN: len(m.Normals) == n, hasUV: len(m.UVs) == n, hasUV2: len(m.UV2s) == n, hasTan: len(m.Tangents) == n,
		hasLin: len(m.LinearColors) == n, hasCol8: len(m.Colors) == n, hasVC: len(p.VertexColors) == n,
	}
	for name, a := range m.Custom {
		if name == maskAttr && a.Components == 1 {
			o.hasMask = true
			continue
		}
		if name != maskAttr {
			o.custom = append(o.custom, name)
		}
	}
	slices.Sort(o.custom)
	for _, name := range o.custom {
		o.comps = append(o.comps, m.Custom[name].Components)
	}
	o.cust = make([][]float32, len(o.custom))
	return o
}

// sample interpolates the source attributes of t at barycentric bc; for a chip face, pb are the unclamped coordinates on t's plane its UVs are projected from and mirrored into t's island.
func (o *outMesh) sample(t srcTri, bc [3]float64, pb *[3]float64, islands []uvBox) vattr {
	m := &o.src.Mesh
	var a vattr
	vi := t.vi
	top := 0
	for k := range 3 {
		if bc[k] > bc[top] {
			top = k
		}
	}
	mix3 := func(get func(int) math3d.Vec3, w [3]float64) math3d.Vec3 {
		var x, y, z float64
		for k := range 3 {
			v := get(int(vi[k]))
			x += w[k] * float64(v.X)
			y += w[k] * float64(v.Y)
			z += w[k] * float64(v.Z)
		}
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	mix2 := func(s []math3d.Vec2, w [3]float64) [2]float64 {
		var x, y float64
		for k := range 3 {
			x += w[k] * float64(s[vi[k]].X)
			y += w[k] * float64(s[vi[k]].Y)
		}
		return [2]float64{x, y}
	}
	mix4 := func(s []math3d.Vec4) math3d.Vec4 {
		var x, y, z, ww float64
		for k := range 3 {
			v := s[vi[k]]
			x += bc[k] * float64(v.X)
			y += bc[k] * float64(v.Y)
			z += bc[k] * float64(v.Z)
			ww += bc[k] * float64(v.W)
		}
		return math3d.Vec4{X: float32(x), Y: float32(y), Z: float32(z), W: float32(ww)}
	}
	if o.hasN {
		a.n = normalize32(mix3(func(i int) math3d.Vec3 { return m.Normals[i] }, bc))
	}
	if o.hasUV {
		if pb == nil {
			uv := mix2(m.UVs, bc)
			a.uv = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
		} else {
			uv := mix2(m.UVs, *pb)
			if t.island >= 0 {
				bx := islands[t.island]
				uv[0], uv[1] = mirrorInto(uv[0], bx.lo[0], bx.hi[0]), mirrorInto(uv[1], bx.lo[1], bx.hi[1])
			}
			a.uv = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
		}
	}
	if o.hasUV2 {
		uv := mix2(m.UV2s, bc)
		a.uv2 = math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
	}
	if o.hasTan {
		tx := normalize32(mix3(func(i int) math3d.Vec3 { v := m.Tangents[i]; return math3d.Vec3{X: v.X, Y: v.Y, Z: v.Z} }, bc))
		a.tan = math3d.Vec4{X: tx.X, Y: tx.Y, Z: tx.Z, W: m.Tangents[vi[top]].W}
	}
	if o.hasLin {
		a.lin = mix4(m.LinearColors)
	}
	if o.hasVC {
		a.vc = mix4(o.src.VertexColors)
	}
	a.col8 = int(vi[top])
	for _, name := range o.custom {
		at := m.Custom[name]
		nc := at.Components
		for c := range nc {
			var v float64
			for k := range 3 {
				v += bc[k] * float64(at.Data[int(vi[k])*nc+c])
			}
			if at.Format != render3d.VertexAttributeFloat {
				v = clamp01(v)
			}
			a.custom = append(a.custom, float32(v))
		}
	}
	if o.hasMask {
		at := m.Custom[o.maskAttr]
		var v float64
		for k := range 3 {
			v += bc[k] * float64(at.Data[vi[k]])
		}
		a.mask = float32(v)
	}
	return a
}

func (a *vattr) hash() uint64 {
	h := fnv.New64a()
	var buf [4]byte
	put := func(fs ...float32) {
		for _, f := range fs {
			binary.LittleEndian.PutUint32(buf[:], math.Float32bits(f))
			h.Write(buf[:])
		}
	}
	put(a.n.X, a.n.Y, a.n.Z, a.uv.X, a.uv.Y, a.uv2.X, a.uv2.Y, a.tan.X, a.tan.Y, a.tan.Z, a.tan.W, a.lin.X, a.lin.Y, a.lin.Z, a.lin.W, a.vc.X, a.vc.Y, a.vc.Z, a.vc.W, a.mask, float32(a.col8))
	put(a.custom...)
	return h.Sum64()
}

func (o *outMesh) add(v int, pos math3d.Vec3, a *vattr) uint32 {
	key := vkey{v: v, h: a.hash()}
	if id, ok := o.dedup[key]; ok {
		return id
	}
	id := uint32(len(o.m.Positions))
	o.dedup[key] = id
	o.m.Positions = append(o.m.Positions, pos)
	if o.hasN {
		o.m.Normals = append(o.m.Normals, a.n)
	}
	if o.hasUV {
		o.m.UVs = append(o.m.UVs, a.uv)
	}
	if o.hasUV2 {
		o.m.UV2s = append(o.m.UV2s, a.uv2)
	}
	if o.hasTan {
		o.m.Tangents = append(o.m.Tangents, a.tan)
	}
	if o.hasLin {
		o.m.LinearColors = append(o.m.LinearColors, a.lin)
	}
	if o.hasCol8 {
		o.m.Colors = append(o.m.Colors, o.src.Mesh.Colors[a.col8])
	}
	if o.hasVC {
		o.vc = append(o.vc, a.vc)
	}
	off := 0
	for ci, nc := range o.comps {
		o.cust[ci] = append(o.cust[ci], a.custom[off:off+nc]...)
		off += nc
	}
	o.mask = append(o.mask, a.mask)
	return id
}

func (o *outMesh) finish() (render3d.Mesh, []math3d.Vec4) {
	m := o.m
	m.Custom = make(map[string]render3d.VertexAttribute, len(o.custom)+1)
	for ci, name := range o.custom {
		src := o.src.Mesh.Custom[name]
		m.Custom[name] = render3d.VertexAttribute{Format: src.Format, Components: src.Components, Data: o.cust[ci]}
	}
	m.Custom[o.maskAttr] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 1, Data: o.mask}
	return m, o.vc
}

func normalize32(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l == 0 {
		return v
	}
	return math3d.Vec3{X: float32(float64(v.X) / l), Y: float32(float64(v.Y) / l), Z: float32(float64(v.Z) / l)}
}

// triTangent is the UV-aligned tangent of a triangle with bitangent sign in W, or a tangent perpendicular to n when its UVs are degenerate.
func triTangent(p [3]math3d.Vec3, uv [3]math3d.Vec2, n math3d.Vec3) math3d.Vec4 {
	e1 := vec3(p[1]).Sub(vec3(p[0]))
	e2 := vec3(p[2]).Sub(vec3(p[0]))
	du1, dv1 := float64(uv[1].X-uv[0].X), float64(uv[1].Y-uv[0].Y)
	du2, dv2 := float64(uv[2].X-uv[0].X), float64(uv[2].Y-uv[0].Y)
	det := du1*dv2 - du2*dv1
	nn := vec3(n)
	if math.Abs(det) < 1e-20 {
		ref := cadcore.Vec3{X: 1}
		if math.Abs(nn.X) > 0.9 {
			ref = cadcore.Vec3{Y: 1}
		}
		t := ref.Sub(nn.Scale(ref.Dot(nn))).Norm()
		return math3d.Vec4{X: float32(t.X), Y: float32(t.Y), Z: float32(t.Z), W: 1}
	}
	r := 1 / det
	t := e1.Scale(dv2 * r).Sub(e2.Scale(dv1 * r))
	b := e2.Scale(du1 * r).Sub(e1.Scale(du2 * r))
	sign := 1.0
	if nn.Cross(t).Dot(b) < 0 {
		sign = -1
	}
	return math3d.Vec4{X: float32(t.X), Y: float32(t.Y), Z: float32(t.Z), W: float32(sign)}
}

// orthoTangent makes t's direction a unit vector perpendicular to n, keeping its sign.
func orthoTangent(t math3d.Vec4, n math3d.Vec3) math3d.Vec4 {
	tv, nv := cadcore.Vec3{X: float64(t.X), Y: float64(t.Y), Z: float64(t.Z)}, vec3(n)
	o := tv.Sub(nv.Scale(tv.Dot(nv))).Norm()
	if o.LenSq() == 0 {
		ref := cadcore.Vec3{X: 1}
		if math.Abs(nv.X) > 0.9 {
			ref = cadcore.Vec3{Y: 1}
		}
		o = ref.Sub(nv.Scale(ref.Dot(nv))).Norm()
	}
	return math3d.Vec4{X: float32(o.X), Y: float32(o.Y), Z: float32(o.Z), W: t.W}
}
