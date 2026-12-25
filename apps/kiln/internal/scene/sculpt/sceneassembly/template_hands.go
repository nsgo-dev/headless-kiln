package sceneassembly

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A generated model's hands are often mittens: its fingers fused into one paddle the finger joints can only bend whole. With the model's surface kept, template hands cut the model's bare hands off at the wrist and put the template body's in their place, welded to the model's wrist and painted from the model's own texture where the cut-off hand lay, so they take its colour and painted shading.

// The hands TemplateBodyOptions keep or replace, as kiln rig -body-hands names them.
const (
	HandsModel    = "model"
	HandsTemplate = "template"
)

// handCut is one bare hand of the model the template's replaces: the skin part it lies on, the arm tube and wrist station of the body that stand in for it, and the plane at that station that cuts it off.
type handCut struct {
	side, part int
	tube, iw   int
	// w is a point of the cut's plane and n its normal toward the fingers; u and v span it, as the wrist station's axes.
	w, n, u, v [3]float64
	// loop is the cut's vertices of the part, which the template's wrist is welded to.
	loop []int
	// reach is how far from w the model's hand reaches, cen is its vertices' centroid, and palm the normal of the plane it lies flattest in, zero when it lies flat in none.
	reach     float64
	cen, palm [3]float64
	// pts are the model hand's vertices, which fitHand measures its palm's width and depth across.
	pts [][3]float64
}

// handSurgery is what cutting the hands off does to the parts: by part and triangle, the triangles each hand is cut to, -1 for none, and those of its wrist next to the cut whose texture paints it too.
type HandSurgery struct {
	cuts []handCut
	hand [][]int8
	band [][]int8
	// stray marks, by part and triangle, the clothing's small pieces lying on a cut hand, which go with it.
	stray [][]bool
}

// removed marks the hands' triangles, by part and triangle, as coverSurface and removeSkin take them.
func (h *HandSurgery) Removed(n int) [][]bool {
	out := make([][]bool, n)
	for pi, hs := range h.hand {
		if hs == nil {
			continue
		}
		out[pi] = make([]bool, len(hs))
		for t, s := range hs {
			out[pi][t] = s >= 0
		}
	}
	for pi, st := range h.stray {
		if st != nil {
			out[pi] = st
		}
	}
	return out
}

const (
	// handReach is how far from the wrist, in the hand's lengths, the model's hand may reach.
	handReach = 1.6
	// handCutRadius is how far from the wrist's middle, in the template wrist's radii, the cut runs.
	handCutRadius = 2.6
	// handMinLength is the least share of the hand's length the model's bare hand must reach past the wrist to be replaced: a hand the clothing covers, a glove's, stays.
	handMinLength = 0.6
	// handBand is how far up the wrist, in the hand's lengths, the texture that paints the template hand reaches.
	handBand = 0.3
	// handOnPlane is how near the cut's plane, in metres, a vertex counts as on it.
	handOnPlane = 0.0015
)

// cutModelHands cuts each of the model's bare hands off at the template body's wrist: the skin triangles across the wrist's plane are split along it, and those past it that join the cut make up the hand. It returns nil when no hand is bare.
func CutModelHands(parts []MvPart, sk *basebody.Skeleton, tubes []basebody.Tube) *HandSurgery {
	h := &HandSurgery{hand: make([][]int8, len(parts)), band: make([][]int8, len(parts))}
	for k := range 2 {
		side := [2]string{"Left", "Right"}[k]
		ti := -1
		for i, t := range tubes {
			if t.Name == basebody.TubeName("arm", k) {
				ti = i
			}
		}
		if ti < 0 {
			continue
		}
		iw := -1
		for si, s := range tubes[ti].Stations {
			if s.Bone == side+"Hand" {
				iw = si
				break
			}
		}
		if iw < 0 {
			continue
		}
		st := tubes[ti].Stations[iw]
		c := handCut{side: k, tube: ti, iw: iw, w: st.C, u: st.U, v: st.V, n: scenesculpt.Unit3(scenecore3.Cross3(st.U, st.V))}
		L := sk.Hand[k].Length
		if scenecore3.Dot3(c.n, sk.Hand[k].Along) < 0 {
			c.n = scenesculpt.Scale3(c.n, -1)
		}
		rCut := handCutRadius * max(st.A, st.B)
		// The skin part the hand lies on: the one with the most skin past the wrist near it.
		best, bestN := -1, 0
		for pi, mp := range parts {
			if mp.Kind != "skin" || mp.D.Parts[mp.Pi].Skin == nil {
				continue
			}
			n := 0
			for _, p := range mp.World {
				d := scenecore3.Sub3(p, c.w)
				if s := scenecore3.Dot3(d, c.n); s > 0 && scenecore4.Vec3Len(d) < handReach*L {
					n++
				}
			}
			if n > bestN {
				best, bestN = pi, n
			}
		}
		if best < 0 {
			continue
		}
		c.part = best
		if h.hand[best] == nil {
			ntri := 0
			ForTris(parts[best], func(int, int, int) { ntri++ })
			h.hand[best], h.band[best] = filled(ntri, -1), filled(ntri, -1)
		}
		if h.stray == nil {
			h.stray = make([][]bool, len(parts))
		}
		if !h.cut(parts, &c, L, rCut) {
			continue
		}
		h.markStray(parts, c)
		fitHand(sk, tubes, &c)
		h.cuts = append(h.cuts, c)
	}
	if len(h.cuts) == 0 {
		return nil
	}
	return h
}

func filled(n int, v int8) []int8 {
	out := make([]int8, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// cut splits the part's triangles across c's plane near the wrist and marks the hand past it, reporting whether it found a bare hand; when it did not, it leaves the marks as they were, though the split triangles stay split.
func (h *HandSurgery) cut(parts []MvPart, c *handCut, L, rCut float64) bool {
	mp := &parts[c.part]
	m := &mp.D.Parts[mp.Pi].Mesh
	if len(m.Indices) == 0 {
		for i := range m.Positions {
			m.Indices = append(m.Indices, uint32(i))
		}
	}
	sOf := func(v int) float64 { return scenecore3.Dot3(scenecore3.Sub3(mp.World[v], c.w), c.n) }
	// side is which side of the plane a vertex lies on: 1 past it, -1 on the wrist's side and 0 on it, within handOnPlane. The cut runs through a vertex on it rather than beside it, so it cuts off no sliver of a triangle, whose outline hull the toon look would turn inside out into a dark fleck.
	side := func(v int) int {
		switch s := sOf(v); {
		case s > handOnPlane:
			return 1
		case s < -handOnPlane:
			return -1
		}
		return 0
	}
	near := func(v int) bool {
		d := scenecore3.Sub3(mp.World[v], c.w)
		return scenecore4.Vec3Len(scenecore3.Sub3(d, scenesculpt.Scale3(c.n, scenecore3.Dot3(d, c.n)))) < rCut
	}
	ps := mp.D.Parts[mp.Pi].Skin
	edge := map[[2]int]int{}
	onLoop := map[int]bool{}
	addLoop := func(v int) {
		if !onLoop[v] {
			onLoop[v] = true
			c.loop = append(c.loop, v)
		}
	}
	cutAt := func(a, b int) int {
		key := [2]int{min(a, b), max(a, b)}
		if v, ok := edge[key]; ok {
			return v
		}
		sa, sb := sOf(a), sOf(b)
		v := lerpVertex(mp, ps, a, b, sa/(sa-sb))
		edge[key] = v
		addLoop(v)
		return v
	}
	idx := m.Indices
	hand, band := h.hand[c.part], h.band[c.part]
	var outIdx []uint32
	var outHand, outBand []int8
	var seeds []int
	var segs [][2]int
	emit := func(a, b, cc int, hs, bs int8, seed bool) {
		if seed {
			seeds = append(seeds, len(outHand))
		}
		outIdx = append(outIdx, uint32(a), uint32(b), uint32(cc))
		outHand, outBand = append(outHand, hs), append(outBand, bs)
	}
	for t := 0; t+2 < len(idx); t += 3 {
		tri := [3]int{int(idx[t]), int(idx[t+1]), int(idx[t+2])}
		hs, bs := hand[t/3], band[t/3]
		var s [3]int
		over, under := 0, 0
		for i, v := range tri {
			s[i] = side(v)
			switch s[i] {
			case 1:
				over++
			case -1:
				under++
			}
		}
		if over == 0 || over == 3 || hs >= 0 || (!near(tri[0]) && !near(tri[1]) && !near(tri[2])) {
			emit(tri[0], tri[1], tri[2], hs, bs, false)
			continue
		}
		// Clip the triangle to each side of the plane, keeping its winding; a vertex on the plane goes to both.
		var ov, un, at []int
		for i := range 3 {
			a, b := tri[i], tri[(i+1)%3]
			switch s[i] {
			case 1:
				ov = append(ov, a)
			case -1:
				un = append(un, a)
			default:
				ov, un, at = append(ov, a), append(un, a), append(at, a)
				addLoop(a)
			}
			if s[i]*s[(i+1)%3] < 0 {
				x := cutAt(a, b)
				ov, un, at = append(ov, x), append(un, x), append(at, x)
			}
		}
		if len(at) == 2 {
			segs = append(segs, [2]int{at[0], at[1]})
		}
		for i := 1; i+1 < len(un); i++ {
			emit(un[0], un[i], un[i+1], hs, bs, false)
		}
		for i := 1; i+1 < len(ov); i++ {
			emit(ov[0], ov[i], ov[i+1], hs, bs, true)
		}
	}
	m.Indices = outIdx
	h.hand[c.part], h.band[c.part] = outHand, outBand
	if len(seeds) == 0 {
		return false
	}
	// The hand: the triangles past the plane joined to the cut, edge to edge, within reach of the wrist.
	weld := WeldPoints(mp.World)
	// The wrist's loop is the cut's largest piece, its segments joined end to end; a smaller piece is skin the plane cuts elsewhere near the wrist, such as a thumb's root, which the strip to the template's wrist must not reach.
	{
		uf := NewIntUnionFind(len(mp.World))
		for _, sg := range segs {
			uf.Join(weld[sg[0]], weld[sg[1]])
		}
		size := map[int]int{}
		for _, v := range c.loop {
			size[uf.Find(weld[v])]++
		}
		big, bigN := -1, 0
		for r, n := range size {
			if n > bigN || (n == bigN && r < big) {
				big, bigN = r, n
			}
		}
		c.loop = slices.DeleteFunc(c.loop, func(v int) bool { return uf.Find(weld[v]) != big })
	}
	edges := map[[2]int][]int{}
	ntri := len(outIdx) / 3
	for t := range ntri {
		for i := range 3 {
			a, b := weld[outIdx[3*t+i]], weld[outIdx[3*t+(i+1)%3]]
			key := [2]int{min(a, b), max(a, b)}
			edges[key] = append(edges[key], t)
		}
	}
	past := func(t int) bool {
		for i := range 3 {
			v := int(outIdx[3*t+i])
			if side(v) < 0 || scenecore4.Vec3Len(scenecore3.Sub3(mp.World[v], c.w)) > handReach*L {
				return false
			}
		}
		return true
	}
	in := make([]bool, ntri)
	queue := []int{}
	for _, t := range seeds {
		if !in[t] && outHand[t] < 0 {
			in[t] = true
			queue = append(queue, t)
		}
	}
	reach := 0.0
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		for i := range 3 {
			reach = max(reach, sOf(int(outIdx[3*t+i])))
			a, b := weld[outIdx[3*t+i]], weld[outIdx[3*t+(i+1)%3]]
			for _, o := range edges[[2]int{min(a, b), max(a, b)}] {
				if !in[o] && outHand[o] < 0 && past(o) {
					in[o] = true
					queue = append(queue, o)
				}
			}
		}
	}
	if reach < handMinLength*L {
		return false
	}
	var pts [][3]float64
	for t := range ntri {
		if in[t] {
			for i := range 3 {
				p := mp.World[outIdx[3*t+i]]
				c.reach = max(c.reach, scenecore4.Vec3Len(scenecore3.Sub3(p, c.w)))
				c.cen = scenecore1.Add3(c.cen, p)
				pts = append(pts, p)
			}
		}
	}
	c.cen = scenesculpt.Scale3(c.cen, 1/float64(len(pts)))
	c.pts = pts
	var cov [3][3]float64
	for _, p := range pts {
		d := scenecore3.Sub3(p, c.cen)
		for a := range 3 {
			for b := range 3 {
				cov[a][b] += d[a] * d[b]
			}
		}
	}
	vals, vecs := scenesculpt.JacobiEigen3(cov)
	lo, mid := 0, 1
	for e := range 3 {
		if vals[e] < vals[lo] {
			lo = e
		}
	}
	for e := range 3 {
		if e != lo && (mid == lo || vals[e] < vals[mid]) {
			mid = e
		}
	}
	if vals[lo] < handFlat*vals[mid] {
		c.palm = scenesculpt.Unit3([3]float64{vecs[0][lo], vecs[1][lo], vecs[2][lo]})
	}
	for t := range ntri {
		if in[t] {
			outHand[t] = int8(c.side)
			continue
		}
		if outHand[t] >= 0 || outBand[t] >= 0 {
			continue
		}
		ok := true
		for i := range 3 {
			v := int(outIdx[3*t+i])
			if side(v) > 0 || sOf(v) < -handBand*L || !near(v) {
				ok = false
				break
			}
		}
		if ok {
			outBand[t] = int8(c.side)
		}
	}
	return true
}

// handStray is how far from the cut hand's surface a piece of clothing may lie and still be the hand's own: a generated hand's fingertip or nail the texture coloured as cloth, which would float clear of the template's fingers.
const handStray = 0.012

// markStray marks the clothing's pieces, welded, of at most fingerStrayVerts vertices, that lie wholly past c's cut and within handStray of the hand it cuts off.
func (h *HandSurgery) markStray(parts []MvPart, c handCut) {
	mp := parts[c.part]
	idx := mp.D.Parts[mp.Pi].Mesh.Indices
	var tris [][3][3]float64
	for t, s := range h.hand[c.part] {
		if s == int8(c.side) {
			tris = append(tris, [3][3]float64{mp.World[idx[3*t]], mp.World[idx[3*t+1]], mp.World[idx[3*t+2]]})
		}
	}
	if len(tris) == 0 {
		return
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	for pi, o := range parts {
		if o.Kind != "cloth" {
			continue
		}
		weld := WeldPoints(o.World)
		uf := NewIntUnionFind(len(o.World))
		ForTris(o, func(a, b, cc int) {
			uf.Join(weld[a], weld[b])
			uf.Join(weld[a], weld[cc])
		})
		bad, count := map[int]bool{}, map[int]int{}
		for v, p := range o.World {
			r := uf.Find(weld[v])
			count[r]++
			if scenecore3.Dot3(scenecore3.Sub3(p, c.w), c.n) <= 0 {
				bad[r] = true
				continue
			}
			if _, d := bvh.Closest(p, nil); d > handStray {
				bad[r] = true
			}
		}
		t := 0
		ForTris(o, func(a, _, _ int) {
			r := uf.Find(weld[a])
			if !bad[r] && count[r] <= fingerStrayVerts {
				if h.stray[pi] == nil {
					n := 0
					ForTris(o, func(int, int, int) { n++ })
					h.stray[pi] = make([]bool, n)
				}
				h.stray[pi][t] = true
			}
			t++
		})
	}
}

// lerpVertex appends to the part the vertex f of the way from a to b, every attribute it carries blended, and returns it.
func lerpVertex(mp *MvPart, ps *scenemodel.PartSkin, a, b int, f float64) int {
	p := &mp.D.Parts[mp.Pi]
	return appendBlend(mp, ps, [3]int{a, b, a}, [3]float64{1 - f, f, 0}, func(m *newVertex) {
		pa, pb := p.Mesh.Positions[a], p.Mesh.Positions[b]
		m.pos = pa.Add(pb.Sub(pa).Scale(float32(f)))
		m.world = scenecore1.Add3(mp.World[a], scenesculpt.Scale3(scenecore3.Sub3(mp.World[b], mp.World[a]), f))
		if len(p.Mesh.Normals) == len(p.Mesh.Positions) {
			na, nb := p.Mesh.Normals[a], p.Mesh.Normals[b]
			n := na.Scale(float32(1 - f)).Add(nb.Scale(float32(f)))
			if n.Len() > 0 {
				n = n.Norm()
			}
			m.nrm = n
		}
		if ps != nil {
			w := map[uint16]float64{}
			for _, x := range []struct {
				v int
				f float64
			}{{a, 1 - f}, {b, f}} {
				ws := [4]float32{ps.Weights[x.v].X, ps.Weights[x.v].Y, ps.Weights[x.v].Z, ps.Weights[x.v].W}
				for k := range 4 {
					if ws[k] > 0 {
						w[ps.Joints[x.v][k]] += float64(ws[k]) * x.f
					}
				}
			}
			m.joints, m.weights = Top4Joints(w)
		}
	})
}

// newVertex is a new vertex's attributes that appendBlend does not blend from the corners' itself: its place, local and world, its normal and its joints.
type newVertex struct {
	pos     math3d.Vec3
	world   [3]float64
	nrm     math3d.Vec3
	joints  [4]uint16
	weights math3d.Vec4
}

// appendBlend appends a vertex to the part: its UVs, colours and tangents blended from the part's vertices vs by the weights f, the rest as set fills them in. It returns the vertex.
func appendBlend(mp *MvPart, ps *scenemodel.PartSkin, vs [3]int, f [3]float64, set func(*newVertex)) int {
	p := &mp.D.Parts[mp.Pi]
	m := &p.Mesh
	n := len(m.Positions)
	var at newVertex
	set(&at)
	m.Positions = append(m.Positions, at.pos)
	if len(m.Normals) == n {
		m.Normals = append(m.Normals, at.nrm)
	}
	if len(m.UVs) == n {
		var uv math3d.Vec2
		for i, v := range vs {
			uv = uv.Add(m.UVs[v].Scale(float32(f[i])))
		}
		m.UVs = append(m.UVs, uv)
	}
	if len(m.UV2s) == n {
		var uv math3d.Vec2
		for i, v := range vs {
			uv = uv.Add(m.UV2s[v].Scale(float32(f[i])))
		}
		m.UV2s = append(m.UV2s, uv)
	}
	blend4 := func(xs []math3d.Vec4) math3d.Vec4 {
		var o math3d.Vec4
		for i, v := range vs {
			o = o.Add(xs[v].Scale(float32(f[i])))
		}
		return o
	}
	if len(p.VertexColors) == n {
		p.VertexColors = append(p.VertexColors, blend4(p.VertexColors))
		m.LinearColors = p.VertexColors
	} else if len(m.LinearColors) == n {
		m.LinearColors = append(m.LinearColors, blend4(m.LinearColors))
	}
	if len(m.Tangents) == n {
		t := blend4(m.Tangents)
		if l := math.Sqrt(float64(t.X*t.X + t.Y*t.Y + t.Z*t.Z)); l > 0 {
			t.X, t.Y, t.Z = t.X/float32(l), t.Y/float32(l), t.Z/float32(l)
		}
		t.W = m.Tangents[vs[0]].W
		m.Tangents = append(m.Tangents, t)
	}
	if len(m.Colors) == n {
		m.Colors = append(m.Colors, m.Colors[vs[0]])
	}
	if ps != nil && len(ps.Joints) == n {
		ps.Joints = append(ps.Joints, at.joints)
		ps.Weights = append(ps.Weights, at.weights)
	}
	mp.World = append(mp.World, at.world)
	return n
}

// fitWrists sets each cut hand's wrist ring of the template to the cut, so the template's hand starts where the model's wrist ends: centred on the cut's loop and as wide and deep as it, the palm's first rings no thinner than the wrist allows.
func (h *HandSurgery) FitWrists(parts []MvPart, tubes []basebody.Tube) {
	for _, c := range h.cuts {
		mp := parts[c.part]
		st := &tubes[c.tube].Stations[c.iw]
		var cen [3]float64
		for _, v := range c.loop {
			cen = scenecore1.Add3(cen, mp.World[v])
		}
		cen = scenesculpt.Scale3(cen, 1/float64(len(c.loop)))
		a, b := 0.0, 0.0
		for _, v := range c.loop {
			d := scenecore3.Sub3(mp.World[v], cen)
			a, b = max(a, math.Abs(scenecore3.Dot3(d, st.U))), max(b, math.Abs(scenecore3.Dot3(d, st.V)))
		}
		st.C, st.A, st.B, st.N = cen, a, b, 2
		// The palm's first rings widen from the wrist's toward the knuckles' in step with their distance, so the wrist does not flare at once to the palm's full width.
		if sts := tubes[c.tube].Stations; c.iw+wristFlare < len(sts) {
			m := sts[c.iw+wristFlare]
			for i := 1; i < wristFlare; i++ {
				n := &sts[c.iw+i]
				f := n.T / m.T
				n.A, n.B = a+f*(m.A-a), b+f*(m.B-b)
			}
		}
	}
}

// The hands' texture: handCell texels a side for each of a hand's six tubes, the palm, the thumb and the four fingers, in rows of handCellsAcross.
const (
	handCell        = 128
	handCellsAcross = 4
	handCells       = 12
	// handBlur is how far across the hand, in metres, the model's painted colour is blurred as it is baked: past a generated hand's painted creases between fused fingers, which would otherwise streak the template's.
	handBlur = 0.004
)

// handVertex is a vertex of the template's hands: a body vertex, or one of the model's wrist at a cut, at its angle round the wrist ring u.
type handVertex struct {
	body, loop int
	u          float64
}

// replaceHands drops the model's cut hands and adds the template body's in their place, from the wrist ring on with the thumb and fingers, as a drawable beside the skin they lay on, with the skin's look: welded to each cut by a strip from the cut's loop to the template's wrist ring, weighted as the body is, and painted with a texture baked from the model's own at the nearest point of the hand it replaces, blurred, so it takes the hand's colour and painted shading without its creases. It returns how many hands it replaced and how many of the model's triangles went.
func (h *HandSurgery) ReplaceHands(b *scenemodel.Built, parts []MvPart, body *basebody.Body, infl []basebody.Influence, jointOf []uint16) (hands, removed int) {
	if len(h.cuts) == 0 {
		return 0, 0
	}
	img := image.NewRGBA(image.Rect(0, 0, handCellsAcross*handCell, handCells/handCellsAcross*handCell))
	type built struct {
		node *scene3d.Node
		mesh render3d.Mesh
		ps   scenemodel.PartSkin
		mat  scenemodel.Material
		// vc is each vertex's colour, white with its outline width in alpha (handOutline).
		vc []math3d.Vec4
	}
	byPart := map[int]*built{}
	var order []int
	for _, c := range h.cuts {
		mp := &parts[c.part]
		p := &mp.D.Parts[mp.Pi]
		idx := p.Mesh.Indices
		hand, band := h.hand[c.part], h.band[c.part]
		// The colour's source: the hand's triangles and the wrist's next to the cut.
		var src []int
		var tris [][3][3]float64
		for t := range len(idx) / 3 {
			if hand[t] == int8(c.side) || band[t] == int8(c.side) {
				src = append(src, t)
				tris = append(tris, [3][3]float64{mp.World[idx[3*t]], mp.World[idx[3*t+1]], mp.World[idx[3*t+2]]})
			}
		}
		if len(src) == 0 {
			continue
		}
		tex := p.Material.BaseColorTexture
		uvs := sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.BaseColor)
		bvh := scenecore8.NewSurfaceBVH(tris)
		colourAt := func(q [3]float64) [3]float64 {
			// A skin without a texture takes its colour from its material's, which the hands' copy of it keeps.
			if tex == nil || tex.Image == nil || len(uvs) != len(p.Mesh.Positions) {
				return [3]float64{1, 1, 1}
			}
			ti, _ := bvh.Closest(q, nil)
			tr := &bvh.Tris[ti]
			_, bu, bv := scenecore4.ClosestPointOnTri(q, tr[0], tr[1], tr[2])
			t := src[ti]
			var uv math3d.Vec2
			for i, f := range [3]float64{1 - bu - bv, bu, bv} {
				uv = uv.Add(uvs[idx[3*t+i]].Scale(float32(f)))
			}
			return sampleSRGB(tex.Image, uv)
		}
		h.snapWrist(c, mp, body)
		tubes := h.handTubes(c, body)
		for i, ti := range tubes {
			h.bakeCell(img, 6*c.side+i, body, ti, h.firstStation(c, ti), colourAt)
		}
		bp := byPart[c.part]
		if bp == nil {
			bp = &built{mat: p.Material}
			byPart[c.part] = bp
			order = append(order, c.part)
		}
		// The hands draw from a node of their own beside the model's, as the template body does: a drawable's parts stand for its glTF primitives, whose looks the export matches by count.
		if bp.node == nil {
			parent := mp.D.Node.Parent()
			if parent == nil {
				parent = mp.D.Node
			}
			bp.node = scene3d.NewNode(scenecore5.HandsMaterial)
			if err := parent.AddChild(bp.node); err != nil {
				continue
			}
		}
		wm := mp.D.Node.WorldMatrix()
		inv, ok := bp.node.WorldMatrix().Inverse()
		if !ok {
			continue
		}
		h.thinWristOutline(c, mp)
		outline := h.handOutline(c, body, tubes)
		made := map[handVertex]uint32{}
		vert := func(hv handVertex) uint32 {
			if v, ok := made[hv]; ok {
				return v
			}
			var j [4]uint16
			var w math3d.Vec4
			var pos, nrm math3d.Vec3
			var uv math3d.Vec2
			if hv.loop >= 0 {
				pos = inv.TransformPoint(scenecore1.V32(mp.World[hv.loop]))
				if len(p.Mesh.Normals) == len(p.Mesh.Positions) {
					n, _ := scenecore3.NormalToWorld(wm, p.Mesh.Normals[hv.loop])
					nrm, _ = scenecore3.NormalToWorld(inv, n)
				}
				j, w = p.Skin.Joints[hv.loop], p.Skin.Weights[hv.loop]
				uv = handUV(6*c.side, hv.u, 0)
			} else {
				pos = inv.TransformPoint(scenecore1.V32(body.Pos[hv.body]))
				nrm, _ = scenecore3.NormalToWorld(inv, scenecore1.V32(body.Nrm[hv.body]))
				var ws [4]float32
				for k := range 4 {
					if infl[hv.body].Weights[k] > 0 {
						j[k], ws[k] = jointOf[infl[hv.body].Joints[k]], float32(infl[hv.body].Weights[k])
					}
				}
				w = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
				ti := body.Tube[hv.body]
				cell := 6*c.side + slices.Index(tubes, ti)
				s0 := h.firstStation(c, ti)
				ns := len(body.Tubes[ti].Stations)
				uv = handUV(cell, float64(body.K[hv.body])/float64(body.Tubes[ti].Ring), float64(body.Station[hv.body]-s0)/float64(ns-1-s0))
			}
			v := uint32(len(bp.mesh.Positions))
			bp.mesh.Positions = append(bp.mesh.Positions, pos)
			bp.mesh.Normals = append(bp.mesh.Normals, nrm)
			bp.mesh.UVs = append(bp.mesh.UVs, uv)
			bp.ps.Joints = append(bp.ps.Joints, j)
			bp.ps.Weights = append(bp.ps.Weights, w)
			bp.vc = append(bp.vc, math3d.Vec4{X: 1, Y: 1, Z: 1, W: outline(hv)})
			made[hv] = v
			return v
		}
		bv := func(v int) handVertex { return handVertex{body: v, loop: -1} }
		last := len(body.Tubes[c.tube].Stations) - 1
		for qi, q := range body.Quads {
			ti := body.QuadTube[qi]
			if !slices.Contains(tubes, ti) {
				continue
			}
			if ti == c.tube {
				lo := min(body.Station[q[0]], body.Station[q[1]], body.Station[q[2]], body.Station[q[3]])
				// The rings start past the wrist's, whose place the model's loop takes.
				if lo <= c.iw || (body.Cap[qi] && lo != last) {
					continue
				}
			}
			var tri [][3]int
			if scenecore4.Vec3Len(scenecore3.Sub3(body.Pos[q[0]], body.Pos[q[2]])) <= scenecore4.Vec3Len(scenecore3.Sub3(body.Pos[q[1]], body.Pos[q[3]])) {
				tri = [][3]int{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}}
			} else {
				tri = [][3]int{{q[0], q[1], q[3]}, {q[1], q[2], q[3]}}
			}
			for _, t := range tri {
				bp.mesh.Indices = append(bp.mesh.Indices, vert(bv(t[0])), vert(bv(t[1])), vert(bv(t[2])))
			}
		}
		for _, f := range h.bridge(c, mp, body) {
			bp.mesh.Indices = append(bp.mesh.Indices, vert(f[0]), vert(f[1]), vert(f[2]))
		}
		hands++
		// The hand's own triangles go.
		var keep []uint32
		var keepHand, keepBand []int8
		for t := range len(idx) / 3 {
			if hand[t] == int8(c.side) {
				removed++
				continue
			}
			keep = append(keep, idx[3*t], idx[3*t+1], idx[3*t+2])
			keepHand, keepBand = append(keepHand, hand[t]), append(keepBand, band[t])
		}
		p.Mesh.Indices = keep
		h.hand[c.part], h.band[c.part] = keepHand, keepBand
		p.LODs = nil
	}
	for pi, st := range h.stray {
		if st == nil {
			continue
		}
		mp := &parts[pi]
		m := &mp.D.Parts[mp.Pi].Mesh
		var keep []uint32
		t := 0
		ForTris(*mp, func(a, b, c int) {
			if !st[t] {
				keep = append(keep, uint32(a), uint32(b), uint32(c))
			}
			t++
		})
		m.Indices = keep
		mp.D.Parts[mp.Pi].LODs = nil
		compactPart(mp)
	}
	for pi, hs := range h.hand {
		if hs != nil {
			compactPart(&parts[pi])
		}
	}
	if len(order) == 0 {
		return hands, removed
	}
	var meshID, matID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			meshID, matID = max(meshID, p.MeshID), max(matID, p.MaterialID)
			for _, l := range p.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	tex := &scenemodel.Texture{Name: scenecore5.HandsMaterial + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp()}
	matID++
	for _, pi := range order {
		bp := byPart[pi]
		mp := parts[pi]
		m := bp.mat
		m.Name = scenecore5.HandsMaterial
		m.BaseColorTexture = tex
		m.NormalTexture, m.OcclusionTexture = nil, nil
		if m.Shading == scenemodel.MaterialToon {
			l := scenefbx.ToonLookOfMaterial(bp.mat)
			l.Part = "skin"
			if l.Outline != nil && l.OutlineMask == nil {
				l.OutlineMask = &scenefbx.ToonOutlineMask{Max: 1}
			}
			l.Apply(&m)
		}
		meshID++
		ps := bp.ps
		dd := &scenemodel.Drawable{Node: bp.node, Object: mp.D.Object, Skin: mp.D.Skin}
		bp.mesh.LinearColors = bp.vc
		dd.Parts = append(dd.Parts, scenemodel.Part{Mesh: bp.mesh, VertexColors: bp.vc, MeshID: meshID, MaterialID: matID, Skin: &ps, Material: m})
		b.Drawables = append(b.Drawables, dd)
		b.Meshes++
	}
	b.Materials++
	return hands, removed
}

// Outline widths of the template hands, as shares of the skin's: the hull draws none on the weld's loop, where the arm's open edge and the hand's meet, rising to the whole width by the palm's next ring and, up the arm, over handWeldFade of the wrist's radius, short enough that the silhouette across the wrist only narrows there; the fingers and thumb draw handFingerOutline of it, and nothing on the half of a finger toward its root where it faces its neighbour, fading in as a point turns from it (handFingerInner, the cosine between its direction from the finger's axis and the neighbour's) and toward the tip from handFingerRoot of its length, so no line runs between fingers where they press together while their spread tips keep theirs.
const (
	handWeldFade      = 0.25
	handFingerOutline = 0.7
	handFingerInner0  = 0.3
	handFingerInner1  = 0.7
	handFingerRoot0   = 0.35
	handFingerRoot1   = 0.6
)

// thinWristOutline thins the outline of the arm's skin, whose look carries an outline mask in its vertex colours' alpha, to nothing at c's loop, fading in up the arm.
func (h *HandSurgery) thinWristOutline(c handCut, mp *MvPart) {
	p := &mp.D.Parts[mp.Pi]
	if len(p.VertexColors) != len(p.Mesh.Positions) || len(c.loop) == 0 {
		return
	}
	var r float64
	for _, v := range c.loop {
		r += scenecore4.Vec3Len(scenecore3.Sub3(mp.World[v], c.w))
	}
	reach := handWeldFade * r / float64(len(c.loop))
	if reach <= 0 {
		return
	}
	for v := range p.VertexColors {
		d := scenecore3.Sub3(mp.World[v], c.w)
		up := -scenecore3.Dot3(d, c.n)
		if up >= reach || scenecore4.Vec3Len(scenecore3.Sub3(d, scenesculpt.Scale3(c.n, scenecore3.Dot3(d, c.n)))) > 2*reach+r {
			continue
		}
		p.VertexColors[v].W = min(p.VertexColors[v].W, float32(sceneproctex.Smoothstep(0, reach, up)))
	}
	p.Mesh.LinearColors = p.VertexColors
}

// handOutline returns the outline width, as a share of the skin's, of each vertex of c's template hand, whose tubes are tubes: the palm's first, then the thumb's and the fingers' from the index to the little finger.
func (h *HandSurgery) handOutline(c handCut, body *basebody.Body, tubes []int) func(handVertex) float32 {
	// Each finger's neighbours, by tube.
	neighbours := map[int][]int{}
	for i := 2; i < len(tubes); i++ {
		for _, j := range []int{i - 1, i + 1} {
			if j >= 2 && j < len(tubes) {
				neighbours[tubes[i]] = append(neighbours[tubes[i]], tubes[j])
			}
		}
	}
	return func(hv handVertex) float32 {
		if hv.loop >= 0 {
			return 0
		}
		ti, si := body.Tube[hv.body], body.Station[hv.body]
		if ti == c.tube {
			return float32(min(max(float64(si-c.iw), 0), 1))
		}
		w := handFingerOutline
		st := body.Tubes[ti].Stations
		root := 1 - sceneproctex.Smoothstep(handFingerRoot0, handFingerRoot1, float64(si)/float64(max(len(st)-1, 1)))
		cen := st[min(si, len(st)-1)].C
		radial := scenecore3.Sub3(body.Pos[hv.body], cen)
		if l := scenecore4.Vec3Len(radial); l > 0 {
			radial = scenesculpt.Scale3(radial, 1/l)
			axis := scenecore3.Sub3(st[len(st)-1].C, st[0].C)
			if al := scenecore4.Vec3Len(axis); al > 0 {
				axis = scenesculpt.Scale3(axis, 1/al)
			}
			for _, nb := range neighbours[ti] {
				ns := body.Tubes[nb].Stations
				to := scenecore3.Sub3(ns[min(si, len(ns)-1)].C, cen)
				to = scenecore3.Sub3(to, scenesculpt.Scale3(axis, scenecore3.Dot3(to, axis)))
				if tl := scenecore4.Vec3Len(to); tl > 0 {
					w *= 1 - root*sceneproctex.Smoothstep(handFingerInner0, handFingerInner1, scenecore3.Dot3(radial, scenesculpt.Scale3(to, 1/tl)))
				}
			}
		}
		return float32(w)
	}
}

// snapWrist moves the template's wrist ring onto the cut's loop, each ring vertex to the loop's point at its angle round the wrist, so the strip between them lies flat on the model's wrist rather than standing out of it as a lip.
func (h *HandSurgery) snapWrist(c handCut, mp *MvPart, body *basebody.Body) {
	st := body.Tubes[c.tube].Stations[c.iw]
	angle := func(p [3]float64) float64 {
		d := scenecore3.Sub3(p, st.C)
		return math.Atan2(scenecore3.Dot3(d, st.V), scenecore3.Dot3(d, st.U))
	}
	type at struct {
		p, n [3]float64
		a    float64
	}
	// The ring takes the model's normals as well as its places, so the light runs on across the weld without a crease the toon outline would draw.
	m := &mp.D.Parts[mp.Pi].Mesh
	wm := mp.D.Node.WorldMatrix()
	var loop []at
	for _, v := range c.loop {
		var n [3]float64
		if len(m.Normals) == len(m.Positions) {
			if w, ok := scenecore3.NormalToWorld(wm, m.Normals[v]); ok {
				n = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}
		}
		loop = append(loop, at{mp.World[v], n, angle(mp.World[v])})
	}
	if len(loop) < 3 {
		return
	}
	sort.Slice(loop, func(i, j int) bool { return loop[i].a < loop[j].a })
	R := body.Tubes[c.tube].Ring
	for k := 0; k <= R; k++ {
		v := body.Vertex(c.tube, c.iw, k)
		a := angle(body.Pos[v])
		// The loop's two points either side of a, round the wrist.
		j := sort.Search(len(loop), func(i int) bool { return loop[i].a >= a })
		p0, p1 := loop[(j-1+len(loop))%len(loop)], loop[j%len(loop)]
		a0, a1 := p0.a, p1.a
		if j == 0 {
			a0 -= 2 * math.Pi
		}
		if j == len(loop) {
			a1 += 2 * math.Pi
		}
		f := 0.5
		if a1-a0 > 1e-9 {
			f = (a - a0) / (a1 - a0)
		}
		body.Pos[v] = scenecore1.Add3(p0.p, scenesculpt.Scale3(scenecore3.Sub3(p1.p, p0.p), f))
		if n := scenecore1.Add3(scenesculpt.Scale3(p0.n, 1-f), scenesculpt.Scale3(p1.n, f)); scenecore4.Vec3Len(n) > 1e-6 {
			body.Nrm[v] = scenesculpt.Unit3(n)
		}
	}
	// The palm's first rings, up to the wristWeld'th past the wrist's, run along a curve for each place round the ring, which leaves the wrist along the model's skin in the forearm's direction and meets the palm in the palm's, so the arm bends into the palm without a crease or a notch the toon outline would draw.
	sts := body.Tubes[c.tube].Stations
	end := c.iw + wristWeld
	if c.iw < 1 || end+1 >= len(sts) {
		return
	}
	arm := scenesculpt.Unit3(scenecore3.Sub3(st.C, sts[c.iw-1].C))
	// Each ring's share of the way from the wrist's to the last's, by the distance between their middles.
	ts := make([]float64, wristWeld+1)
	for i := 1; i <= wristWeld; i++ {
		ts[i] = ts[i-1] + scenecore4.Vec3Len(scenecore3.Sub3(sts[c.iw+i].C, sts[c.iw+i-1].C))
	}
	for i := range ts {
		ts[i] /= max(ts[wristWeld], 1e-9)
	}
	for k := 0; k <= R; k++ {
		p0, n0 := body.Pos[body.Vertex(c.tube, c.iw, k)], body.Nrm[body.Vertex(c.tube, c.iw, k)]
		p1 := body.Pos[body.Vertex(c.tube, end, k)]
		d := scenecore4.Vec3Len(scenecore3.Sub3(p1, p0))
		t0 := scenecore3.Sub3(arm, scenesculpt.Scale3(n0, scenecore3.Dot3(arm, n0)))
		if scenecore4.Vec3Len(t0) < 1e-9 {
			t0 = arm
		}
		t0 = scenesculpt.Scale3(scenesculpt.Unit3(t0), d)
		t1 := scenesculpt.Scale3(scenesculpt.Unit3(scenecore3.Sub3(body.Pos[body.Vertex(c.tube, end+1, k)], body.Pos[body.Vertex(c.tube, end-1, k)])), d)
		for i := 1; i < wristWeld; i++ {
			t := ts[i]
			t2, t3 := t*t, t*t*t
			p := scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(p0, 2*t3-3*t2+1), scenesculpt.Scale3(t0, t3-2*t2+t)), scenecore1.Add3(scenesculpt.Scale3(p1, -2*t3+3*t2), scenesculpt.Scale3(t1, t3-t2)))
			body.Pos[body.Vertex(c.tube, c.iw+i, k)] = p
		}
	}
	// Their normals, and the last's, follow the curves' surface.
	for si := c.iw + 1; si <= end; si++ {
		for k := 0; k <= R; k++ {
			v := body.Vertex(c.tube, si, k)
			kp, kn := (k-1+R)%R, (k+1)%R
			along := scenecore3.Sub3(body.Pos[body.Vertex(c.tube, si+1, k)], body.Pos[body.Vertex(c.tube, si-1, k)])
			round := scenecore3.Sub3(body.Pos[body.Vertex(c.tube, si, kn)], body.Pos[body.Vertex(c.tube, si, kp)])
			n := scenecore3.Cross3(along, round)
			if scenecore4.Vec3Len(n) < 1e-12 {
				continue
			}
			if scenecore3.Dot3(n, body.Nrm[v]) < 0 {
				n = scenesculpt.Scale3(n, -1)
			}
			body.Nrm[v] = scenesculpt.Unit3(n)
		}
	}
}

// wristFlare counts the palm's rings from the wrist's to the first at its full width, the knuckles'.
const wristFlare = 3

// wristWeld counts the palm's rings from the wrist's that snapWrist curves from the arm into the palm.
const wristWeld = 2

// handTubes are the body's tubes that make up c's hand: its arm tube, of which the hand takes the stations from the wrist ring on, then the thumb and the four fingers.
func (h *HandSurgery) handTubes(c handCut, body *basebody.Body) []int {
	out := []int{c.tube}
	for _, n := range []string{"thumb", "index", "middle", "ring", "little"} {
		if ti := body.TubeIndex(basebody.TubeName(n, c.side)); ti >= 0 {
			out = append(out, ti)
		}
	}
	return out
}

// firstStation is the first station of tube ti in c's hand: the wrist ring's on the arm tube, the first on the others.
func (h *HandSurgery) firstStation(c handCut, ti int) int {
	if ti == c.tube {
		return c.iw
	}
	return 0
}

// handUV is the hands' texture's coordinates of point (u, v) of a cell, u round the tube and v along it, both from 0 to 1, inset half a texel from the cell's edges.
func handUV(cell int, u, v float64) math3d.Vec2 {
	rows := handCells / handCellsAcross
	in := func(f float64) float64 { return (0.5 + f*(handCell-1)) / handCell }
	x := (float64(cell%handCellsAcross) + in(min(max(u, 0), 1))) / handCellsAcross
	y := (float64(cell/handCellsAcross) + in(min(max(v, 0), 1))) / float64(rows)
	return math3d.Vec2{X: float32(x), Y: float32(y)}
}

// bakeCell paints cell of img with tube ti of the body from station s0 on: each texel the colour colourAt gives at its point of the tube, then blurred by handBlur across the surface, round the tube and along it; on the arm tube the blur fades in from the wrist ring, whose colour stays the model's at the cut.
func (h *HandSurgery) bakeCell(img *image.RGBA, cell int, body *basebody.Body, ti, s0 int, colourAt func([3]float64) [3]float64) {
	t := body.Tubes[ti]
	ns := len(t.Stations)
	at := func(u, v float64) [3]float64 {
		sf := float64(s0) + v*float64(ns-1-s0)
		kf := u * float64(t.Ring)
		si, ki := min(int(sf), ns-2), min(int(kf), t.Ring-1)
		fs, fk := sf-float64(si), kf-float64(ki)
		p := func(s, k int) [3]float64 { return body.Pos[body.Vertex(ti, s, k)] }
		a := scenecore1.Add3(scenesculpt.Scale3(p(si, ki), 1-fk), scenesculpt.Scale3(p(si, ki+1), fk))
		bb := scenecore1.Add3(scenesculpt.Scale3(p(si+1, ki), 1-fk), scenesculpt.Scale3(p(si+1, ki+1), fk))
		return scenecore1.Add3(scenesculpt.Scale3(a, 1-fs), scenesculpt.Scale3(bb, fs))
	}
	n := handCell
	col := make([][3]float64, n*n)
	pos := make([][3]float64, n*n)
	for y := range n {
		for x := range n {
			u, v := (float64(x))/float64(n-1), (float64(y))/float64(n-1)
			pos[y*n+x] = at(u, v)
			col[y*n+x] = colourAt(pos[y*n+x])
		}
	}
	// The blur's reach in texels round the tube and along it, from the texels' size on the surface.
	round, along := 0.0, 0.0
	for y := range n {
		round += scenecore4.Vec3Len(scenecore3.Sub3(pos[y*n+1], pos[y*n]))
	}
	for x := range n {
		along += scenecore4.Vec3Len(scenecore3.Sub3(pos[n+x], pos[x]))
	}
	round, along = round/float64(n), along/float64(n)
	ru, rv := 0, 0
	if round > 1e-9 {
		ru = min(int(handBlur/round), n/2)
	}
	if along > 1e-9 {
		rv = min(int(handBlur/along), n/2)
	}
	blur := slices.Clone(col)
	tmp := make([][3]float64, n*n)
	for range 2 {
		for y := range n {
			for x := range n {
				var s [3]float64
				for d := -ru; d <= ru; d++ {
					s = scenecore1.Add3(s, blur[y*n+((x+d)%n+n)%n])
				}
				tmp[y*n+x] = scenesculpt.Scale3(s, 1/float64(2*ru+1))
			}
		}
		for y := range n {
			for x := range n {
				var s [3]float64
				for d := -rv; d <= rv; d++ {
					s = scenecore1.Add3(s, tmp[min(max(y+d, 0), n-1)*n+x])
				}
				blur[y*n+x] = scenesculpt.Scale3(s, 1/float64(2*rv+1))
			}
		}
	}
	ox, oy := (cell%handCellsAcross)*n, (cell/handCellsAcross)*n
	for y := range n {
		f := 1.0
		if s0 > 0 {
			f = sceneproctex.Smoothstep(0, 0.2, float64(y)/float64(n-1))
		}
		for x := range n {
			c := scenecore1.Add3(scenesculpt.Scale3(col[y*n+x], 1-f), scenesculpt.Scale3(blur[y*n+x], f))
			img.SetRGBA(ox+x, oy+y, color.RGBA{R: u8(c[0]), G: u8(c[1]), B: u8(c[2]), A: 255})
		}
	}
}

func u8(x float64) uint8 { return uint8(math.Round(min(max(x, 0), 1) * 255)) }

// sampleSRGB is img's colour at uv, bilinear, sRGB in 0..1, the coordinates wrapping as glTF's default sampler's do.
func sampleSRGB(img image.Image, uv math3d.Vec2) [3]float64 {
	bnd := img.Bounds()
	w, hh := bnd.Dx(), bnd.Dy()
	fx := (float64(uv.X)-math.Floor(float64(uv.X)))*float64(w) - 0.5
	fy := (float64(uv.Y)-math.Floor(float64(uv.Y)))*float64(hh) - 0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	ax, ay := fx-float64(x0), fy-float64(y0)
	px := func(x, y int) [3]float64 {
		x, y = (x%w+w)%w, (y%hh+hh)%hh
		r, g, bl, _ := img.At(bnd.Min.X+x, bnd.Min.Y+y).RGBA()
		return [3]float64{float64(r) / 65535, float64(g) / 65535, float64(bl) / 65535}
	}
	top := scenecore1.Add3(scenesculpt.Scale3(px(x0, y0), 1-ax), scenesculpt.Scale3(px(x0+1, y0), ax))
	bot := scenecore1.Add3(scenesculpt.Scale3(px(x0, y0+1), 1-ax), scenesculpt.Scale3(px(x0+1, y0+1), ax))
	return scenecore1.Add3(scenesculpt.Scale3(top, 1-ay), scenesculpt.Scale3(bot, ay))
}

// bridge is the strip of triangles from the cut's loop on the model's wrist to the template's first ring past the wrist's, both taken round the wrist in order, each triangle facing out. The loop stands in for the wrist's ring, so the hand shares the model's vertices there rather than meeting them along a strip of slivers, whose outline hull the toon look would turn inside out into a dashed line. The loop's vertices take their place round the ring, u, for the texture.
func (h *HandSurgery) bridge(c handCut, mp *MvPart, body *basebody.Body) [][3]handVertex {
	st := body.Tubes[c.tube].Stations[c.iw]
	R := body.Tubes[c.tube].Ring
	si := c.iw + 1
	// Angles round the wrist, each ring's about its own middle.
	var mid [3]float64
	for k := range R {
		mid = scenecore1.Add3(mid, body.Pos[body.Vertex(c.tube, si, k)])
	}
	mid = scenesculpt.Scale3(mid, 1/float64(R))
	var lc [3]float64
	for _, v := range c.loop {
		lc = scenecore1.Add3(lc, mp.World[v])
	}
	lc = scenesculpt.Scale3(lc, 1/float64(max(len(c.loop), 1)))
	angleAbout := func(p, o [3]float64) float64 {
		d := scenecore3.Sub3(p, o)
		a := math.Atan2(scenecore3.Dot3(d, st.V), scenecore3.Dot3(d, st.U))
		if a < 0 {
			a += 2 * math.Pi
		}
		return a
	}
	type at struct {
		hv handVertex
		a  float64
	}
	var ring []at
	for k := range R {
		v := body.Vertex(c.tube, si, k)
		ring = append(ring, at{handVertex{body: v, loop: -1}, angleAbout(body.Pos[v], mid)})
	}
	// A loop vertex's u is its place between the two of the ring it falls between.
	// Angles are taken from the ring's first vertex on, which need not lie at the wrist's angle 0 once the palm's first ring curves and turns away from the wrist's.
	rel := func(a float64) float64 { return math.Mod(a-ring[0].a+4*math.Pi, 2*math.Pi) }
	uOf := func(a float64) float64 {
		aa := rel(a)
		for k := range R {
			a0, a1 := rel(ring[k].a), 2*math.Pi
			if k+1 < R {
				a1 = rel(ring[k+1].a)
			}
			if aa >= a0 && aa <= a1 && a1 > a0 {
				return (float64(k) + (aa-a0)/(a1-a0)) / float64(R)
			}
		}
		return 0
	}
	var model []at
	seen := map[[3]int64]bool{}
	for _, v := range c.loop {
		p := mp.World[v]
		k := [3]int64{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
		if seen[k] {
			continue
		}
		seen[k] = true
		a := angleAbout(p, lc)
		model = append(model, at{handVertex{body: -1, loop: v, u: uOf(a)}, a})
	}
	if len(model) < 3 {
		return nil
	}
	sort.Slice(model, func(i, j int) bool { return model[i].a < model[j].a })
	sort.Slice(ring, func(i, j int) bool { return ring[i].a < ring[j].a })
	pos := func(hv handVertex) [3]float64 {
		if hv.loop >= 0 {
			return mp.World[hv.loop]
		}
		return body.Pos[hv.body]
	}
	var out [][3]handVertex
	add := func(a, b, cc handVertex) {
		pa, pb, pc := pos(a), pos(b), pos(cc)
		nrm := scenecore3.Cross3(scenecore3.Sub3(pb, pa), scenecore3.Sub3(pc, pa))
		dir := scenecore3.Sub3(scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(pa, pb), pc), 1.0/3), scenesculpt.Scale3(scenecore1.Add3(lc, mid), 0.5))
		dir = scenecore3.Sub3(dir, scenesculpt.Scale3(c.n, scenecore3.Dot3(dir, c.n)))
		if scenecore3.Dot3(nrm, dir) < 0 {
			b, cc = cc, b
		}
		// A triangle across the ring's seam takes the seam's copy of its first vertex, and its loop vertices their u past the seam, so its texture does not run back across the cell.
		us := []*handVertex{&a, &b, &cc}
		lo, hi := 1.0, 0.0
		for _, x := range us {
			u := x.u
			if x.loop < 0 {
				u = float64(body.K[x.body]) / float64(R)
			}
			lo, hi = min(lo, u), max(hi, u)
		}
		if hi-lo > 0.5 {
			for _, x := range us {
				if x.loop >= 0 && x.u < 0.5 {
					x.u = 1
				} else if x.loop < 0 && body.K[x.body] == 0 {
					x.body = body.Vertex(c.tube, si, R)
				}
			}
		}
		out = append(out, [3]handVertex{a, b, cc})
	}
	// Walk both rings round once, each step advancing the one whose next vertex comes first.
	nm, nr := len(model), len(ring)
	next := func(xs []at, i int) float64 {
		a := xs[(i+1)%len(xs)].a
		if i+1 >= len(xs) {
			a += 2 * math.Pi
		}
		return a
	}
	for i, j := 0, 0; i < nm || j < nr; {
		if j >= nr || (i < nm && next(model, i) <= next(ring, j)) {
			add(model[i%nm].hv, model[(i+1)%nm].hv, ring[j%nr].hv)
			i++
		} else {
			add(model[i%nm].hv, ring[(j+1)%nr].hv, ring[j%nr].hv)
			j++
		}
	}
	return out
}

// compactPart drops the part's vertices no triangle uses any longer, with every attribute they carry.
func compactPart(mp *MvPart) {
	p := &mp.D.Parts[mp.Pi]
	m := &p.Mesh
	n := len(m.Positions)
	used := make([]bool, n)
	for _, v := range m.Indices {
		used[v] = true
	}
	to := make([]uint32, n)
	var order []int
	for v, u := range used {
		if u {
			to[v] = uint32(len(order))
			order = append(order, v)
		}
	}
	if len(order) == n {
		return
	}
	for i, v := range m.Indices {
		m.Indices[i] = to[v]
	}
	m.Positions = keepAt(m.Positions, order, n)
	m.Normals = keepAt(m.Normals, order, n)
	m.UVs = keepAt(m.UVs, order, n)
	m.UV2s = keepAt(m.UV2s, order, n)
	m.Tangents = keepAt(m.Tangents, order, n)
	m.Colors = keepAt(m.Colors, order, n)
	if len(p.VertexColors) == n {
		p.VertexColors = keepAt(p.VertexColors, order, n)
		m.LinearColors = p.VertexColors
	} else {
		m.LinearColors = keepAt(m.LinearColors, order, n)
	}
	if ps := p.Skin; ps != nil {
		ps.Joints = keepAt(ps.Joints, order, n)
		ps.Weights = keepAt(ps.Weights, order, n)
	}
	mp.World = keepAt(mp.World, order, n)
}

// keepAt is xs's elements at order, when xs has one per vertex of the n, and xs as it is otherwise.
func keepAt[T any](xs []T, order []int, n int) []T {
	if len(xs) != n {
		return xs
	}
	out := make([]T, len(order))
	for i, v := range order {
		out[i] = xs[v]
	}
	return out
}

// wristScan bounds modelWrist's search along the forearm, as shares of the forearm's length from the rig's wrist: from wristScanHand into the hand up to wristScanArm up the arm.
const (
	wristScanHand = 0.0
	wristScanArm  = 0.45
	// wristWiden is how much wider than the narrowest section so far the model may grow up the arm before the scan stops at the forearm.
	wristWiden = 1.25
	// wristBins are the sectors round a section the model's skin must fill, all but one, for it to be a bare wrist rather than one a cuff or bracelet covers.
	wristBins = 12
	// wristOpen is how many sections in a row, a hundredth of the forearm apart, may fail to go all round before the scan takes it for a cuff or bracelet and stops: a generated mesh's seams leave single ones open.
	wristOpen = 3
	// wristKnee is how much wider than the arm's narrowest the wrist may be.
	wristKnee = 1.08
)

// modelWrist is where the model's own bare wrist lies along its forearm, from elbow e to the rig's wrist w: where its skin, scanned up from the rig's wrist, narrows to within wristKnee of the arm's narrowest, the scan ending where the skin no longer goes all round, as under a cuff or bracelet, or widens into the forearm. The rig places the wrist from the voxels, which a wide generated hand can pull down into the palm. It returns the section's middle, false when no section of skin goes all round.
func ModelWrist(parts []MvPart, e, w [3]float64) ([3]float64, bool) {
	dir := scenecore3.Sub3(w, e)
	lf := scenecore4.Vec3Len(dir)
	if lf < 1e-6 {
		return w, false
	}
	dir = scenesculpt.Scale3(dir, 1/lf)
	u := scenesculpt.Unit3(scenecore3.Cross3(dir, [3]float64{0, 0, 1}))
	if scenecore4.Vec3Len(scenecore3.Cross3(dir, [3]float64{0, 0, 1})) < 1e-6 {
		u = [3]float64{1, 0, 0}
	}
	v := scenecore3.Cross3(dir, u)
	rLim := 0.25 * lf
	var edges [][2][3]float64
	for _, mp := range parts {
		if mp.Kind != "skin" {
			continue
		}
		ForTris(mp, func(a, b, c int) {
			for _, ed := range [3][2]int{{a, b}, {b, c}, {c, a}} {
				p, q := mp.World[ed[0]], mp.World[ed[1]]
				sp, sq := scenecore3.Dot3(scenecore3.Sub3(p, w), dir), scenecore3.Dot3(scenecore3.Sub3(q, w), dir)
				if max(sp, sq) < -wristScanArm*lf-0.01 || min(sp, sq) > wristScanHand*lf+0.01 {
					continue
				}
				edges = append(edges, [2][3]float64{p, q})
			}
		})
	}
	type section struct {
		cen [3]float64
		r   float64
	}
	var secs []section
	bestR, found := math.Inf(1), false
	step := 0.01 * lf
	open := 0
	for d := wristScanHand * lf; d >= -wristScanArm*lf; d -= step {
		at := scenecore1.Add3(w, scenesculpt.Scale3(dir, d))
		var pts [][3]float64
		for _, ed := range edges {
			sp, sq := scenecore3.Dot3(scenecore3.Sub3(ed[0], at), dir), scenecore3.Dot3(scenecore3.Sub3(ed[1], at), dir)
			if (sp > 0) == (sq > 0) {
				continue
			}
			x := scenecore1.Add3(ed[0], scenesculpt.Scale3(scenecore3.Sub3(ed[1], ed[0]), sp/(sp-sq)))
			if off := scenecore3.Sub3(x, at); scenecore4.Vec3Len(scenecore3.Sub3(off, scenesculpt.Scale3(dir, scenecore3.Dot3(off, dir)))) < rLim {
				pts = append(pts, x)
			}
		}
		if len(pts) < wristBins/2 {
			if open++; found && open > wristOpen {
				break
			}
			continue
		}
		var cen [3]float64
		for _, p := range pts {
			cen = scenecore1.Add3(cen, p)
		}
		cen = scenesculpt.Scale3(cen, 1/float64(len(pts)))
		var bins [wristBins]bool
		r := 0.0
		for _, p := range pts {
			x := scenecore3.Sub3(p, cen)
			r += scenecore4.Vec3Len(x)
			a := math.Atan2(scenecore3.Dot3(x, v), scenecore3.Dot3(x, u))
			bins[min(int((a+math.Pi)/(2*math.Pi)*wristBins), wristBins-1)] = true
		}
		r /= float64(len(pts))
		filled := 0
		for _, b := range bins {
			if b {
				filled++
			}
		}
		if filled < wristBins-1 {
			if open++; found && open > wristOpen {
				break
			}
			continue
		}
		open = 0
		if found && r > wristWiden*bestR {
			break
		}
		secs = append(secs, section{cen, r})
		if r < bestR {
			bestR, found = r, true
		}
	}
	// The wrist is where the hand starts to widen from the narrowest of the arm: the first section, up from the hand, within wristKnee of it.
	for _, sc := range secs {
		if sc.r <= wristKnee*bestR {
			return sc.cen, true
		}
	}
	return w, false
}

// moveSkinJoint moves the skin's joint named name to world point p at rest, its descendants staying where they are, and binds it and them afresh there, so the mesh at rest does not move.
func MoveSkinJoint(skin *scenemodel.Skin, name string, p [3]float64) bool {
	at := -1
	for i, j := range skin.Joints {
		if j != nil && j.Name == name {
			at = i
		}
	}
	if at < 0 {
		return false
	}
	n := skin.Joints[at]
	kids := slices.Clone(n.Children())
	was := make([]math3d.Vec3, len(kids))
	for i, c := range kids {
		was[i] = c.WorldMatrix().TransformPoint(math3d.Vec3{})
	}
	parent := n.Parent()
	local := scenecore1.V32(p)
	if parent != nil {
		inv, ok := parent.WorldMatrix().Inverse()
		if !ok {
			return false
		}
		local = inv.TransformPoint(scenecore1.V32(p))
	}
	n.SetPosition(local)
	if inv, ok := n.WorldMatrix().Inverse(); ok {
		for i, c := range kids {
			c.SetPosition(inv.TransformPoint(was[i]))
		}
	}
	// The joint's and its descendants' binds: their rest transforms have changed or been re-expressed.
	under := map[*scene3d.Node]bool{n: true}
	var walk func(x *scene3d.Node)
	walk = func(x *scene3d.Node) {
		for _, c := range x.Children() {
			under[c] = true
			walk(c)
		}
	}
	walk(n)
	for i, j := range skin.Joints {
		if j != nil && under[j] && i < len(skin.InverseBind) {
			if m, ok := j.WorldMatrix().Inverse(); ok {
				skin.InverseBind[i] = m
			}
		}
	}
	return true
}

// handScale bounds how far fitHand scales the template's hand.
const (
	handScaleMin = 0.8
	handScaleMax = 1.6
	// handTip is the share of the model hand's reach the template's fingertips reach: a generated mitten runs to a point past where its fingers would end.
	handTip = 0.9
	// handWide bounds how much wider, for its length, the template's palm may grow than the template draws it: a mitten's palm spreads with the thumb fused to it.
	handWide = 1.15
)

// handPronate is how far, in radians, fitHand turns the model's palm's plane about the hand toward the back.
const handPronate = 0.4

// handFlat is how much thinner than wide, by variance, the model's hand must be for its palm's plane to set the template's.
const handFlat = 0.6

// The template's fingers as the model's hands take them: fingerShort of the template's length from their bases, fingerFlat of its depth across the palm's normal, and narrowing by fingerTaper more toward their tips, slender and flat as a drawn hand's rather than round tubes.
const (
	fingerShort = 0.88
	fingerFlat  = 0.8
	fingerTaper = 0.18
)

// fingerArch sinks each finger, index to little, toward the palm by a share of the hand's length, as the knuckles' arch does, so a resting hand's fingers seen along the knuckles lie behind one another rather than each showing its own edge.
var fingerArch = [4]float64{0, 0, 0.005, 0.012}

// thumbRoot scales the thumb's first rings, by the wrist, which the palm's first rings, taking the wrist's shape, no longer cover.
var thumbRoot = []float64{0.55, 0.7, 0.85, 1}

// handPalm is the span along the hand, as shares of its reach from the wrist, over which fitHand measures the palm's width and depth.
var handPalm = [2]float64{0.2, 0.55}

// fitHand turns and scales the template's hand on side c.side about its wrist, its palm past the wrist ring, thumb, fingers and their joints, to lie as the model's hand it replaces does: pointing to the model hand's middle, its palm in the plane the model's lies flattest in, as wide and thick across the palm as the model's, though no wider for its length than the template's proportions, and reaching nearly as far from the wrist. Of the plane's two sides the palm faces the one toward the body and the back, as a hanging hand's does.
func fitHand(sk *basebody.Skeleton, tubes []basebody.Tube, c *handCut) {
	side := [2]string{"Left", "Right"}[c.side]
	sfx := [2]string{"L", "R"}[c.side]
	w := sk.Pos(side + "Hand")
	inHand := func(ti, si int) bool {
		if ti == c.tube {
			return si > c.iw
		}
		return strings.HasSuffix(tubes[ti].Name, sfx) && isFingerTube(tubes[ti].Name)
	}
	shapeFingers(sk, tubes, side, sfx)
	ring := func(fn func(p [3]float64)) {
		for ti, t := range tubes {
			for si, st := range t.Stations {
				if inHand(ti, si) {
					for k := range t.Ring {
						fn(st.Point(2 * math.Pi * float64(k) / float64(t.Ring)))
					}
				}
			}
		}
	}
	var cen [3]float64
	n := 0
	ring(func(p [3]float64) { cen, n = scenecore1.Add3(cen, p), n+1 })
	if n == 0 {
		return
	}
	cen = scenesculpt.Scale3(cen, 1/float64(n))
	hf := &sk.Hand[c.side]
	// The frames: the hand's middle's direction, its palm's normal and their cross, the template's and the model's.
	dt := scenesculpt.Unit3(scenecore3.Sub3(cen, w))
	pt := scenesculpt.Unit3(scenecore3.Sub3(hf.Palm, scenesculpt.Scale3(dt, scenecore3.Dot3(hf.Palm, dt))))
	dm, pm := dt, pt
	if c.palm != ([3]float64{}) {
		dm = scenesculpt.Unit3(scenecore3.Sub3(c.cen, c.w))
		pm = scenesculpt.Unit3(scenecore3.Sub3(c.palm, scenesculpt.Scale3(dm, scenecore3.Dot3(c.palm, dm))))
		toward := scenesculpt.Unit3([3]float64{-[2]float64{1, -1}[c.side], 0, -1})
		if scenecore3.Dot3(pm, toward) < 0 {
			pm = scenesculpt.Scale3(pm, -1)
		}
		// A relaxed hand turns its palm further back than a generated hand's lies flat against the thigh, so neither a front nor a back view sees it edge on.
		if a, b := scenesculpt.RotateAboutAxis(pm, dm, handPronate), scenesculpt.RotateAboutAxis(pm, dm, -handPronate); a[2] < b[2] {
			pm = a
		} else {
			pm = b
		}
	}
	ft := [3][3]float64{dt, pt, scenecore3.Cross3(dt, pt)}
	fm := [3][3]float64{dm, pm, scenecore3.Cross3(dm, pm)}
	// size measures points about the wrist in frame f: how far they reach, and their palm's spread across the palm and out of it.
	size := func(f [3][3]float64, each func(func([3]float64))) (reach, across, depth float64) {
		each(func(p [3]float64) { reach = max(reach, scenecore4.Vec3Len(scenecore3.Sub3(p, w))) })
		var xs, ys []float64
		each(func(p [3]float64) {
			d := scenecore3.Sub3(p, w)
			if a := scenecore3.Dot3(d, f[0]); a >= handPalm[0]*reach && a <= handPalm[1]*reach {
				xs, ys = append(xs, scenecore3.Dot3(d, f[2])), append(ys, scenecore3.Dot3(d, f[1]))
			}
		})
		return reach, spread(xs), spread(ys)
	}
	tr, tx, ty := size(ft, ring)
	mr, mx, my := size(fm, func(fn func([3]float64)) {
		for _, p := range c.pts {
			fn(p)
		}
	})
	clamp := func(f float64) float64 { return min(max(f, handScaleMin), handScaleMax) }
	// The scales along the hand, across the palm and out of it.
	fl, fx, fy := 1.0, 1.0, 1.0
	if tr > 1e-6 && mr > 1e-6 {
		fl = clamp(handTip * mr / tr)
	}
	if tx > 1e-6 && mx > 1e-6 {
		fx = min(clamp(mx/tx), handWide*fl)
	}
	if ty > 1e-6 && my > 1e-6 {
		fy = min(max(clamp(my/ty), 0.8*fx), 1.25*fx)
	}
	// vec maps a template vector, and at a point, about the wrist: its coordinates in the template's frame, scaled, put back in the model's.
	vec := func(v [3]float64) [3]float64 {
		a, b, d := scenecore3.Dot3(v, ft[0])*fl, scenecore3.Dot3(v, ft[1])*fy, scenecore3.Dot3(v, ft[2])*fx
		return scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(fm[0], a), scenesculpt.Scale3(fm[1], b)), scenesculpt.Scale3(fm[2], d))
	}
	at := func(p [3]float64) [3]float64 { return scenecore1.Add3(w, vec(scenecore3.Sub3(p, w))) }
	for ti := range tubes {
		for si := range tubes[ti].Stations {
			if inHand(ti, si) {
				st := &tubes[ti].Stations[si]
				u, v := vec(st.U), vec(st.V)
				st.C, st.U, st.V, st.A, st.B = at(st.C), scenesculpt.Unit3(u), scenesculpt.Unit3(v), st.A*scenecore4.Vec3Len(u), st.B*scenecore4.Vec3Len(v)
			}
		}
	}
	// The wrist ring takes the palm's turn too, so the hand's first rings do not twist away from it.
	wr := &tubes[c.tube].Stations[c.iw]
	wr.U, wr.V = scenesculpt.Unit3(vec(wr.U)), scenesculpt.Unit3(vec(wr.V))
	for i, j := range sk.Joints {
		if j.Name != side+"Hand" && strings.HasPrefix(j.Name, side) && isFingerJoint(strings.TrimPrefix(j.Name, side)) {
			sk.Joints[i].Pos = at(j.Pos)
		}
	}
	hf.Along, hf.Thumb, hf.Palm = scenesculpt.Unit3(vec(hf.Along)), scenesculpt.Unit3(vec(hf.Thumb)), scenesculpt.Unit3(vec(hf.Palm))
	hf.Length *= fl
	relaxHand(sk, tubes, side, sfx)
}

// A hanging hand's fingers at rest as the model's hands take them, on top of the template's: each joint of each, index to little, bends toward the palm by fingerRelax radians, the index least and the little finger most, as a relaxed hand's fingers fall in a cascade, and each fans out by fingerFan radians toward the thumb, the others away from it the further they lie from the index, so the fingers seen along the knuckles part rather than stack edge to edge. The index, which the thumb folds against in a fist, neither fans toward the thumb nor bends as far as the middle finger, so the clips' fists close without the fingers passing through each other or the thumb.
var (
	fingerRelax = [4][3]float64{{0.07, 0.12, 0.05}, {0.12, 0.2, 0.08}, {0.18, 0.26, 0.1}, {0.24, 0.32, 0.12}}
	fingerFan   = [4]float64{0, -0.07, -0.11, -0.17}
)

// relaxHand poses the template's fingers on side sfx at rest as fingerRelax and fingerFan say, each turned about its joints, their rings and the joints past them with it.
func relaxHand(sk *basebody.Skeleton, tubes []basebody.Tube, side, sfx string) {
	hf := sk.Hand[map[string]int{"Left": 0, "Right": 1}[side]]
	// turn turns the rings of tube ti past joint j of the chain, and the joints past it, by angle about the axis through joint j.
	turn := func(ti int, prefix string, segs []string, j int, axis [3]float64, angle float64) {
		ji := sk.Index(prefix + segs[j])
		if ji < 0 || scenecore4.Vec3Len(axis) < 1e-9 {
			return
		}
		axis = scenesculpt.Unit3(axis)
		pivot := sk.Joints[ji].Pos
		rot := func(p [3]float64) [3]float64 {
			return scenecore1.Add3(pivot, scenesculpt.RotateAboutAxis(scenecore3.Sub3(p, pivot), axis, angle))
		}
		st := tubes[ti].Stations
		for si := range st {
			seg := slices.Index(segs, strings.TrimPrefix(st[si].Bone, prefix))
			if seg > j || (seg == j && st[si].T > 0) {
				st[si].C, st[si].U, st[si].V = rot(st[si].C), scenesculpt.RotateAboutAxis(st[si].U, axis, angle), scenesculpt.RotateAboutAxis(st[si].V, axis, angle)
			}
		}
		for k := j + 1; k < len(segs); k++ {
			if i := sk.Index(prefix + segs[k]); i >= 0 {
				sk.Joints[i].Pos = rot(sk.Joints[i].Pos)
			}
		}
	}
	dirOf := func(prefix string, segs []string, j int) [3]float64 {
		a, b := sk.Index(prefix+segs[j]), sk.Index(prefix+segs[j+1])
		if a < 0 || b < 0 {
			return [3]float64{}
		}
		return scenesculpt.Unit3(scenecore3.Sub3(sk.Joints[b].Pos, sk.Joints[a].Pos))
	}
	segs := basebody.FingerSegments
	for fi, name := range basebody.Fingers {
		ti := slices.IndexFunc(tubes, func(t basebody.Tube) bool { return t.Name == strings.ToLower(name)+sfx })
		if ti < 0 {
			continue
		}
		prefix := side + name
		turn(ti, prefix, segs, 0, scenecore3.Cross3(dirOf(prefix, segs, 0), hf.Thumb), fingerFan[fi])
		// The four bend about one axis, in parallel planes, as the clips' fists do, so neighbours fold beside each other rather than into each other.
		for j := range segs {
			turn(ti, prefix, segs, j, scenecore3.Cross3(hf.Along, hf.Palm), fingerRelax[fi][j])
		}
	}
}

// spread is how far xs spread, from their 3rd to their 97th percentile, past the stray few.
func spread(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	slices.Sort(xs)
	at := func(q float64) float64 { return xs[int(q*float64(len(xs)-1))] }
	return at(0.97) - at(0.03)
}

// shapeFingers draws the template's fingers and thumb on side sfx shorter, flatter and more tapered, as fingerShort, fingerFlat and fingerTaper say, the fingers sunk along the knuckles' arch, fingerArch, and the thumb's root sunk into the palm, thumbRoot, their joints moving with them.
func shapeFingers(sk *basebody.Skeleton, tubes []basebody.Tube, side, sfx string) {
	hf := sk.Hand[map[string]int{"Left": 0, "Right": 1}[side]]
	for fi, name := range basebody.Fingers {
		tn := strings.ToLower(name) + sfx
		ti := slices.IndexFunc(tubes, func(t basebody.Tube) bool { return t.Name == tn })
		if ti < 0 {
			continue
		}
		base := sk.Pos(side + name + basebody.FingerSegments[0])
		arch := scenesculpt.Scale3(hf.Palm, fingerArch[fi]*hf.Length)
		st := tubes[ti].Stations
		for si := range st {
			share := float64(si) / float64(len(st)-1)
			st[si].C = scenecore1.Add3(scenecore1.Add3(base, scenesculpt.Scale3(scenecore3.Sub3(st[si].C, base), fingerShort)), arch)
			taper := 1 - fingerTaper*share
			// U lies across the palm's normal: the finger's depth.
			st[si].A *= fingerFlat * taper
			st[si].B *= taper
		}
		for si, seg := range basebody.FingerSegments {
			if i := sk.Index(side + name + seg); i >= 0 {
				p := sk.Joints[i].Pos
				if si > 0 {
					p = scenecore1.Add3(base, scenesculpt.Scale3(scenecore3.Sub3(p, base), fingerShort))
				}
				sk.Joints[i].Pos = scenecore1.Add3(p, arch)
			}
		}
	}
	// The thumb, from its proximal bone on, as the fingers; its metacarpal, in the palm, keeps its length.
	ti := slices.IndexFunc(tubes, func(t basebody.Tube) bool { return t.Name == "thumb"+sfx })
	if ti < 0 {
		return
	}
	base := sk.Pos(side + "Thumb" + basebody.ThumbSegments[1])
	st := tubes[ti].Stations
	for si := range st {
		share := float64(si) / float64(len(st)-1)
		if strings.HasSuffix(st[si].Bone, basebody.ThumbSegments[0]) {
			// Its root, by the wrist, sinks into the palm rather than bulge from the wrist's side.
			f := thumbRoot[min(si, len(thumbRoot)-1)]
			st[si].A, st[si].B = st[si].A*f, st[si].B*f
			continue
		}
		st[si].C = scenecore1.Add3(base, scenesculpt.Scale3(scenecore3.Sub3(st[si].C, base), fingerShort))
		// The thumb's V is the palm's normal, so B is its depth.
		taper := 1 - fingerTaper*share
		st[si].A *= taper
		st[si].B *= fingerFlat * taper
	}
	if i := sk.Index(side + "Thumb" + basebody.ThumbSegments[2]); i >= 0 {
		sk.Joints[i].Pos = scenecore1.Add3(base, scenesculpt.Scale3(scenecore3.Sub3(sk.Joints[i].Pos, base), fingerShort))
	}
}

// isFingerJoint reports whether a joint's name, less its side, is a thumb's or finger's.
func isFingerJoint(n string) bool {
	if strings.HasPrefix(n, "Thumb") {
		return true
	}
	for _, f := range basebody.Fingers {
		if strings.HasPrefix(n, f) {
			return true
		}
	}
	return false
}
