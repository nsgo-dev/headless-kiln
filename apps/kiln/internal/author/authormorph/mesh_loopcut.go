package authormorph

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultLoopCutCuts is the number of loops inserted into each selected edge ring.
	DefaultLoopCutCuts = 1
	// MaxLoopCutCuts bounds the loops inserted per ring.
	MaxLoopCutCuts = 256
	// DefaultLoopCutSharpAngleDeg is the dihedral angle above which an edge gets holding loops with Offset.
	DefaultLoopCutSharpAngleDeg = 30.0
	// loopCutQuadCos is the minimum normal agreement (~30 degrees) for two triangles to count as one quad, looser than subdiv's coplanar test so curved quad meshes still form rings.
	loopCutQuadCos = 0.866
)

// LoopCutOptions configures LoopCutMesh and LoopCutBuilt. Exactly one selector is used: Near when NearSet, otherwise Axis and At.
type LoopCutOptions struct {
	// Near selects the single quad edge closest to this point (world space) and cuts its ring.
	Near    [3]float64
	NearSet bool
	// Axis ("x", "y" or "z") with At selects every ring with an edge whose endpoints lie strictly on opposite sides of the plane Axis = At (world space).
	Axis string
	At   float64
	// Cuts is the number of evenly spaced loops inserted per ring (1..MaxLoopCutCuts).
	Cuts int
	// Slide in [-1, 1] moves the loops toward one end of the ring edges, as Blender's edge slide does: positive toward the +Axis end with Axis, or with Near toward the start edge's end with the larger coordinate along its dominant axis.
	Slide float64
	// Smoothness bends new vertices off the straight edge along a curve through the endpoint normals (Blender's Smoothness, 0 keeps them on the edge).
	Smoothness float64
	// Offset, when positive, replaces the selectors, Cuts and Slide: every edge ring bordered by a sharp quad edge gets a loop Offset world units from that edge, on each side that has one, as Blender's Offset Edge Loops run on the sharp edges, so subdivision keeps them crisp.
	Offset float64
	// SharpAngleDeg is the dihedral angle in degrees above which an edge counts as sharp with Offset (0 uses DefaultLoopCutSharpAngleDeg).
	SharpAngleDeg float64
	// Seams also counts UV seams, open boundaries and the edges where two materials meet as sharp with Offset.
	Seams bool
}

// LoopCutReport summarizes a loop cut.
type LoopCutReport struct {
	Parts           int     `json:"parts"`
	Rings           int     `json:"rings"`
	ClosedRings     int     `json:"closedRings"`
	EdgesCut        int     `json:"edgesCut"`
	Cuts            int     `json:"cuts"`
	Slide           float64 `json:"slide"`
	Smoothness      float64 `json:"smoothness"`
	VerticesBefore  int     `json:"verticesBefore"`
	VerticesAfter   int     `json:"verticesAfter"`
	TrianglesBefore int     `json:"trianglesBefore"`
	TrianglesAfter  int     `json:"trianglesAfter"`
	Offset          float64 `json:"offset,omitempty"`
	SharpEdges      int     `json:"sharpEdges,omitempty"`
	ClampedCuts     int     `json:"clampedCuts,omitempty"`
}

// lcOrigin records the original vertices a new vertex blends, so morph target deltas follow it.
type lcOrigin struct {
	v [3]uint32
	w [3]float64
}

func (o *LoopCutOptions) Normalize() (int, error) {
	if o.Offset != 0 {
		if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) || o.Offset < 0 {
			return 0, fmt.Errorf("loopcut: offset must be a positive finite distance, got %v", o.Offset)
		}
		if o.SharpAngleDeg == 0 {
			o.SharpAngleDeg = DefaultLoopCutSharpAngleDeg
		}
		if math.IsNaN(o.SharpAngleDeg) || o.SharpAngleDeg < 0 || o.SharpAngleDeg > 180 {
			return 0, fmt.Errorf("loopcut: sharp angle must be in [0, 180], got %v", o.SharpAngleDeg)
		}
		if math.IsNaN(o.Smoothness) || math.IsInf(o.Smoothness, 0) {
			return 0, fmt.Errorf("loopcut: smoothness must be finite, got %v", o.Smoothness)
		}
		return -1, nil
	}
	if o.Cuts == 0 {
		o.Cuts = DefaultLoopCutCuts
	}
	if o.Cuts < 1 || o.Cuts > MaxLoopCutCuts {
		return 0, fmt.Errorf("loopcut: cuts must be in [1, %d], got %d", MaxLoopCutCuts, o.Cuts)
	}
	if math.IsNaN(o.Slide) || o.Slide < -1 || o.Slide > 1 {
		return 0, fmt.Errorf("loopcut: slide must be in [-1, 1], got %v", o.Slide)
	}
	if math.IsNaN(o.Smoothness) || math.IsInf(o.Smoothness, 0) {
		return 0, fmt.Errorf("loopcut: smoothness must be finite, got %v", o.Smoothness)
	}
	if o.NearSet {
		for _, v := range o.Near {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, fmt.Errorf("loopcut: near point must be finite, got %v", o.Near)
			}
		}
		return -1, nil
	}
	if math.IsNaN(o.At) || math.IsInf(o.At, 0) {
		return 0, fmt.Errorf("loopcut: at must be finite, got %v", o.At)
	}
	switch o.Axis {
	case "x":
		return 0, nil
	case "y":
		return 1, nil
	case "z":
		return 2, nil
	}
	return 0, fmt.Errorf("loopcut: axis must be x, y or z, got %q", o.Axis)
}

// lcFaceRef is one face around a position edge: a paired quad (quad >= 0) or an unpaired triangle.
type lcFaceRef struct {
	quad int
	tri  int
}

// lcCutEdge is a position edge receiving cuts, oriented so its cut parameters run from pa to pb.
type lcCutEdge struct {
	pa, pb uint32
	pos    []math3d.Vec3
	t      []float64
}

// lcRingQuad is a quad cut across its sides side and side+2.
type lcRingQuad struct {
	quad int
	side int
}

// lcPart is a surface to cut: a part, or the parts of an object that meet.
type lcPart struct {
	sm        *authormeshchair.SeamMesh
	posID     []uint32
	posCoords [][3]float64
	world     [][3]float64
	quads     []authormeshdecimate.TriQuadPair
	triQuad   []int
	// kept are the faces of a mesh that keeps its polygons.
	kept      []authormeshchair.SeamFace
	edgeFaces map[[2]uint32][]lcFaceRef
	// origins describes the vertices appended past the original count, in order.
	origins []lcOrigin
	// sides lists the quad side edges in quad then side order, so selection is deterministic.
	sides [][2]uint32
}

func newLCPart(sm *authormeshchair.SeamMesh, wm *math3d.Mat4) *lcPart {
	p := &lcPart{sm: sm}
	p.posID = authormeshchair.BuildPositionIDs(sm.Positions)
	p.posCoords, _ = authormeshdecimate.BuildPosCoords(sm.Positions, p.posID)
	p.world = make([][3]float64, len(p.posCoords))
	for i, c := range p.posCoords {
		if wm == nil {
			p.world[i] = c
			continue
		}
		w := wm.TransformPoint(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])})
		p.world[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	var paired []bool
	if p.kept = sm.Polygons(p.posID); p.kept != nil {
		p.quads, paired, _ = authormeshdecimate.QuadsOf(p.kept, len(sm.Tris))
	} else {
		p.quads, paired = authormeshdecimate.PairTrianglesIntoQuads(sm.Positions, sm.Tris, p.posID, nil, loopCutQuadCos)
	}
	p.triQuad = make([]int, len(sm.Tris))
	for i := range p.triQuad {
		p.triQuad[i] = -1
	}
	p.edgeFaces = make(map[[2]uint32][]lcFaceRef, len(sm.Tris)*3/2)
	seen := make(map[[2]uint32]bool, len(p.quads)*4)
	for qi, q := range p.quads {
		p.triQuad[q.T0] = qi
		p.triQuad[q.T1] = qi
		for s := range 4 {
			k := authormeshchair.U32EdgeKey(q.Pids[s], q.Pids[(s+1)%4])
			p.edgeFaces[k] = append(p.edgeFaces[k], lcFaceRef{quad: qi, tri: -1})
			if !seen[k] {
				seen[k] = true
				p.sides = append(p.sides, k)
			}
		}
	}
	for ti, t := range sm.Tris {
		if paired[ti] {
			continue
		}
		for k := range 3 {
			a, b := p.posID[t[k]], p.posID[t[(k+1)%3]]
			if a == b {
				continue
			}
			e := authormeshchair.U32EdgeKey(a, b)
			p.edgeFaces[e] = append(p.edgeFaces[e], lcFaceRef{quad: -1, tri: ti})
		}
	}
	return p
}

func lcSegmentDistSq(p, a, b [3]float64) float64 {
	d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	w := [3]float64{p[0] - a[0], p[1] - a[1], p[2] - a[2]}
	dd := authormeshchair.Dot64(d, d)
	t := 0.0
	if dd > 0 {
		t = math.Max(0, math.Min(1, authormeshchair.Dot64(w, d)/dd))
	}
	q := [3]float64{a[0] + t*d[0] - p[0], a[1] + t*d[1] - p[1], a[2] + t*d[2] - p[2]}
	return authormeshchair.Dot64(q, q)
}

// orientNear orders an edge so its start has the smaller coordinate along the edge's dominant world axis.
func (p *lcPart) orientNear(e [2]uint32) (uint32, uint32) {
	a, b := p.world[e[0]], p.world[e[1]]
	axis := 0
	for k := 1; k < 3; k++ {
		if math.Abs(b[k]-a[k]) > math.Abs(b[axis]-a[axis]) {
			axis = k
		}
	}
	if b[axis] < a[axis] {
		return e[1], e[0]
	}
	return e[0], e[1]
}

// LoopCutMesh applies a loop cut to a single mesh in its own coordinates.
func LoopCutMesh(m render3d.Mesh, opts LoopCutOptions) (render3d.Mesh, LoopCutReport, error) {
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Parts: []scenemodel.Part{{Mesh: m}}}}}
	rep, err := loopCutDrawables(b, opts, false)
	if err != nil {
		return render3d.Mesh{}, rep, err
	}
	return b.Drawables[0].Parts[0].Mesh, rep, nil
}

// LoopCutBuilt applies a loop cut to the visible drawable parts of b in place, selecting rings in world space.
func LoopCutBuilt(b *scenemodel.Built, opts LoopCutOptions) (LoopCutReport, error) {
	if b == nil {
		return LoopCutReport{}, errors.New("loopcut: nil built scene")
	}
	return loopCutDrawables(b, opts, true)
}

type lcPartRef struct {
	d *scenemodel.Drawable
	j *authorpartjoin.Joined
	p *lcPart
}

func loopCutDrawables(b *scenemodel.Built, opts LoopCutOptions, visibleOnly bool) (LoopCutReport, error) {
	axis, err := opts.Normalize()
	if err != nil {
		return LoopCutReport{}, err
	}
	rep := LoopCutReport{Cuts: opts.Cuts, Slide: opts.Slide, Smoothness: opts.Smoothness}
	if opts.Offset > 0 {
		rep = LoopCutReport{Smoothness: opts.Smoothness, Offset: opts.Offset}
	}

	var parts []lcPartRef
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if visibleOnly && (d.Node == nil || !authoruv.UvNodeChainVisible(d.Node)) {
			continue
		}
		var wm *math3d.Mat4
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			wm = &m
		}
		var pis []int
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) > 0 {
				pis = append(pis, pi)
			}
		}
		// The parts of an object are its materials, and a ring runs on from one to the next.
		for _, group := range authorpartjoin.Groups(d, pis) {
			j := authorpartjoin.Join(d, group)
			parts = append(parts, lcPartRef{d: d, j: j, p: newLCPart(&j.Mesh, wm)})
		}
	}

	// starts holds each part's selected edges, oriented.
	starts := make([][][2]uint32, len(parts))
	if opts.Offset > 0 {
		for i := range parts {
			starts[i] = parts[i].p.sides
		}
	} else if opts.NearSet {
		best, bestPart := math.Inf(1), -1
		var bestEdge [2]uint32
		for i, pr := range parts {
			for _, e := range pr.p.sides {
				d := lcSegmentDistSq(opts.Near, pr.p.world[e[0]], pr.p.world[e[1]])
				if d < best {
					best, bestPart, bestEdge = d, i, e
				}
			}
		}
		if bestPart >= 0 {
			a, c := parts[bestPart].p.orientNear(bestEdge)
			starts[bestPart] = append(starts[bestPart], [2]uint32{a, c})
		}
	} else {
		for i, pr := range parts {
			for _, e := range pr.p.sides {
				a, c := pr.p.world[e[0]][axis], pr.p.world[e[1]][axis]
				switch {
				case a < opts.At && c > opts.At:
					starts[i] = append(starts[i], e)
				case c < opts.At && a > opts.At:
					starts[i] = append(starts[i], [2]uint32{e[1], e[0]})
				}
			}
		}
	}

	for i, pr := range parts {
		if len(starts[i]) == 0 {
			continue
		}
		origN := len(pr.p.sm.Positions)
		var rings, closed, edges int
		if opts.Offset > 0 {
			var sharp, clamped int
			rings, closed, edges, sharp, clamped = pr.p.holdLoops(opts)
			rep.SharpEdges += sharp
			rep.ClampedCuts += clamped
		} else {
			rings, closed, edges = pr.p.cut(starts[i], opts)
		}
		if rings == 0 {
			continue
		}
		rep.Rings += rings
		rep.ClosedRings += closed
		rep.EdgesCut += edges
		for k := range pr.j.Of {
			if err := lcWritePart(pr, k, origN, &rep); err != nil {
				return rep, err
			}
		}
	}
	if rep.Rings == 0 {
		if opts.Offset > 0 {
			return rep, fmt.Errorf("loopcut: no quad edge ring borders an edge sharper than %v degrees", opts.SharpAngleDeg)
		}
		if opts.NearSet {
			return rep, errors.New("loopcut: no quad faces to cut (pairs of triangles count as quads)")
		}
		return rep, fmt.Errorf("loopcut: no quad edge crosses the plane %s = %v", opts.Axis, opts.At)
	}
	return rep, nil
}

// lcWritePart writes the k-th part pr joins back to its drawable, its shape keys extended to the new vertices, and adds it to rep, unless none of the new vertices, those from origN on, is its.
func lcWritePart(pr lcPartRef, k, origN int, rep *LoopCutReport) error {
	pi := pr.j.Of[k]
	part := &pr.d.Parts[pi]
	before := part.Mesh
	n := len(before.Positions)
	start := 0
	if pr.j.Starts != nil {
		start = pr.j.Starts[k]
		if !slices.Contains(pr.p.sm.Parts[origN:], int32(k)) {
			return nil
		}
	}
	rep.Parts++
	rep.VerticesBefore += n
	rep.TrianglesBefore += meshfaces.Triangles(&before)
	targets := pr.d.MorphTargets(pi)
	keep := pr.j.WritePart(pr.d, k)
	if len(before.Tangents) == n {
		minsRefreshTangents(&part.Mesh)
	}
	if len(targets) > 0 {
		extend := func(d []math3d.Vec3) []math3d.Vec3 {
			if keep == nil {
				return lcExtendDeltas(d, pr.p.origins)
			}
			all := make([]math3d.Vec3, origN)
			copy(all[start:], d)
			all = lcExtendDeltas(all, pr.p.origins)
			out := make([]math3d.Vec3, len(keep))
			for i, v := range keep {
				out[i] = all[v]
			}
			return out
		}
		for ti := range targets {
			targets[ti].Positions = extend(targets[ti].Positions)
			if len(targets[ti].Normals) > 0 {
				targets[ti].Normals = extend(targets[ti].Normals)
			}
		}
		if err := pr.d.SetMorphTargets(pi, targets); err != nil {
			return fmt.Errorf("loopcut: morph targets: %w", err)
		}
	}
	rep.VerticesAfter += len(part.Mesh.Positions)
	rep.TrianglesAfter += len(part.Mesh.Indices) / 3
	return nil
}

func lcExtendDeltas(d []math3d.Vec3, origins []lcOrigin) []math3d.Vec3 {
	for _, o := range origins {
		var x, y, z float64
		for i, v := range o.v {
			x += o.w[i] * float64(d[v].X)
			y += o.w[i] * float64(d[v].Y)
			z += o.w[i] * float64(d[v].Z)
		}
		d = append(d, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	}
	return d
}

// cut walks the rings from the oriented start edges, inserts the loops and rebuilds the part's triangles.
func (p *lcPart) cut(starts [][2]uint32, opts LoopCutOptions) (rings, closed, edgesCut int) {
	cutEdges := make(map[[2]uint32]*lcCutEdge)
	var order [][2]uint32
	addEdge := func(a, b uint32) bool {
		k := authormeshchair.U32EdgeKey(a, b)
		if _, ok := cutEdges[k]; ok {
			return false
		}
		cutEdges[k] = &lcCutEdge{pa: a, pb: b}
		order = append(order, k)
		return true
	}
	claimed := make(map[int]bool)
	var ringQuads []lcRingQuad

	// walk crosses quads from edge (pa, pb) through face, cutting each opposite edge, and reports whether it came back to stop.
	walk := func(pa, pb uint32, face int, stop [2]uint32) bool {
		for {
			if claimed[face] {
				return false
			}
			q := p.quads[face]
			side := -1
			for s := range 4 {
				if authormeshchair.U32EdgeKey(q.Pids[s], q.Pids[(s+1)%4]) == authormeshchair.U32EdgeKey(pa, pb) {
					side = s
					break
				}
			}
			if side < 0 {
				return false
			}
			claimed[face] = true
			ringQuads = append(ringQuads, lcRingQuad{quad: face, side: side})
			// The corner next to pa across the quad continues pa's side of the ring.
			var na, nb uint32
			if q.Pids[side] == pa {
				na, nb = q.Pids[(side+3)%4], q.Pids[(side+2)%4]
			} else {
				na, nb = q.Pids[(side+2)%4], q.Pids[(side+3)%4]
			}
			k := authormeshchair.U32EdgeKey(na, nb)
			if k == stop {
				return true
			}
			if !addEdge(na, nb) {
				return false
			}
			refs := p.edgeFaces[k]
			if len(refs) != 2 {
				return false
			}
			next := refs[0]
			if next.quad == face {
				next = refs[1]
			}
			if next.quad < 0 || next.quad == face {
				return false
			}
			pa, pb, face = na, nb, next.quad
		}
	}

	for _, s := range starts {
		k := authormeshchair.U32EdgeKey(s[0], s[1])
		if _, done := cutEdges[k]; done {
			continue
		}
		var quads []int
		refs := p.edgeFaces[k]
		if len(refs) <= 2 {
			for _, r := range refs {
				if r.quad >= 0 && !claimed[r.quad] {
					quads = append(quads, r.quad)
				}
			}
		}
		if len(quads) == 0 {
			continue
		}
		addEdge(s[0], s[1])
		rings++
		if walk(s[0], s[1], quads[0], k) {
			closed++
			continue
		}
		if len(quads) > 1 {
			walk(s[0], s[1], quads[1], k)
		}
	}
	if rings == 0 {
		return 0, 0, 0
	}

	p.placeCuts(cutEdges, order, opts)
	p.rebuild(cutEdges, ringQuads, false)
	return rings, closed, len(order)
}

// placeCuts gives every cut edge the evenly spaced, slid parameters and places its new vertices.
func (p *lcPart) placeCuts(cutEdges map[[2]uint32]*lcCutEdge, order [][2]uint32, opts LoopCutOptions) {
	n := opts.Cuts
	ts := make([]float64, n)
	for i := range n {
		t := float64(i+1) / float64(n+1)
		if opts.Slide >= 0 {
			t += opts.Slide * (1 - t)
		} else {
			t *= 1 + opts.Slide
		}
		ts[i] = t
	}
	for _, k := range order {
		cutEdges[k].t = ts
	}
	p.placePositions(cutEdges, order, opts.Smoothness)
}

// placePositions computes each cut edge's positions from its parameters; with smoothness they follow Blender's curve through the endpoint normals.
func (p *lcPart) placePositions(cutEdges map[[2]uint32]*lcCutEdge, order [][2]uint32, smoothness float64) {
	var pidNormals [][3]float64
	if smoothness != 0 {
		// Angle-weighted, as Blender's vertex normals are, so a face's triangulation does not tilt them.
		pidNormals = make([][3]float64, len(p.posCoords))
		for _, t := range p.sm.Tris {
			a, b, c := p.sm.Positions[t[0]], p.sm.Positions[t[1]], p.sm.Positions[t[2]]
			fn, area := authormeshchair.TriNormal64(a, b, c)
			if area <= 0 {
				continue
			}
			angles := authormeshchair.TriCornerAngles64(a, b, c)
			for k, v := range t {
				id := p.posID[v]
				pidNormals[id][0] += angles[k] * fn[0]
				pidNormals[id][1] += angles[k] * fn[1]
				pidNormals[id][2] += angles[k] * fn[2]
			}
		}
	}

	for _, k := range order {
		ce := cutEdges[k]
		a, b := p.posCoords[ce.pa], p.posCoords[ce.pb]
		d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		l := math.Sqrt(authormeshchair.Dot64(d, d))
		var ta, tb [3]float64
		smooth := smoothness != 0 && l > 0
		if smooth {
			ta, smooth = lcEdgeTangent(d, l, pidNormals[ce.pa])
			if smooth {
				tb, smooth = lcEdgeTangent(d, l, pidNormals[ce.pb])
			}
		}
		ce.pos = make([]math3d.Vec3, len(ce.t))
		for i, t := range ce.t {
			var q [3]float64
			for c := range 3 {
				lin := a[c] + t*d[c]
				if smooth {
					t2, t3 := t*t, t*t*t
					h := (2*t3-3*t2+1)*a[c] + (t3-2*t2+t)*ta[c] + (-2*t3+3*t2)*b[c] + (t3-t2)*tb[c]
					lin += smoothness * (h - lin)
				}
				q[c] = lin
			}
			ce.pos[i] = math3d.Vec3{X: minsCleanZero(float32(q[0])), Y: minsCleanZero(float32(q[1])), Z: minsCleanZero(float32(q[2]))}
		}
	}
}

// lcEdgeTangent projects the edge direction onto the plane of normal n and scales it to the edge length.
func lcEdgeTangent(d [3]float64, l float64, n [3]float64) ([3]float64, bool) {
	nl := math.Sqrt(authormeshchair.Dot64(n, n))
	if nl <= 1e-18 {
		return [3]float64{}, false
	}
	n = [3]float64{n[0] / nl, n[1] / nl, n[2] / nl}
	dn := authormeshchair.Dot64(d, n)
	t := [3]float64{d[0] - dn*n[0], d[1] - dn*n[1], d[2] - dn*n[2]}
	tl := math.Sqrt(authormeshchair.Dot64(t, t))
	if tl <= 1e-12 {
		return [3]float64{}, false
	}
	s := l / tl
	return [3]float64{t[0] * s, t[1] * s, t[2] * s}, true
}

// rebuild replaces ring quads with strips and splits every other triangle touching a cut edge, so the mesh stays watertight. With grid, a quad cut across both side pairs with matching counts becomes a grid of quads instead.
func (p *lcPart) rebuild(cutEdges map[[2]uint32]*lcCutEdge, ringQuads []lcRingQuad, grid bool) {
	sm := p.sm
	flags := minsAttrFlags{
		hasNorm:   len(sm.Normals) > 0,
		hasUV:     len(sm.Uvs) > 0,
		hasUV2:    len(sm.Uv2s) > 0,
		hasCol:    len(sm.Colors) > 0,
		hasLinCol: len(sm.LinearColors) > 0,
		hasTan:    len(sm.Tangents) > 0,
		hasVCol:   len(sm.VertexColors) > 0,
		hasSkin:   sm.Skin != nil,
	}
	newVerts := make(map[[3]uint32]uint32)

	// blend appends a vertex at pos whose attributes blend u and v by t.
	blend := func(u, v uint32, t float64, pos math3d.Vec3) uint32 {
		view := render3d.Mesh{Positions: sm.Positions, Normals: sm.Normals, UVs: sm.Uvs, UV2s: sm.Uv2s, Colors: sm.Colors, LinearColors: sm.LinearColors, Tangents: sm.Tangents}
		var norm math3d.Vec3
		if flags.hasNorm {
			na, nb := sm.Normals[u], sm.Normals[v]
			norm = minsNormalizeVec3(math3d.Vec3{
				X: float32((1-t)*float64(na.X) + t*float64(nb.X)),
				Y: float32((1-t)*float64(na.Y) + t*float64(nb.Y)),
				Z: float32((1-t)*float64(na.Z) + t*float64(nb.Z)),
			})
		}
		vd := minsBlendVertex(&view, sm.VertexColors, sm.Skin, []uint32{u, v, u}, []float64{1 - t, t, 0}, pos, norm, flags)
		idx := sm.CloneVertex(u)
		sm.Positions[idx] = vd.pos
		if flags.hasNorm {
			sm.Normals[idx] = vd.norm
		}
		if flags.hasUV {
			sm.Uvs[idx] = vd.uv
		}
		if flags.hasUV2 {
			sm.Uv2s[idx] = vd.uv2
		}
		if flags.hasCol {
			sm.Colors[idx] = vd.col
		}
		if flags.hasLinCol {
			sm.LinearColors[idx] = vd.linCol
		}
		if flags.hasTan {
			sm.Tangents[idx] = vd.tan
		}
		if flags.hasVCol {
			sm.VertexColors[idx] = vd.vcol
		}
		if flags.hasSkin {
			sm.Skin.Joints[idx] = vd.joints
			sm.Skin.Weights[idx] = vd.weight
		}
		p.origins = append(p.origins, lcOrigin{v: [3]uint32{u, v, u}, w: [3]float64{1 - t, t, 0}})
		return idx
	}
	cutsOn := func(a, b uint32) int {
		if ce, ok := cutEdges[authormeshchair.U32EdgeKey(p.posID[a], p.posID[b])]; ok {
			return len(ce.t)
		}
		return 0
	}
	// param returns the parameter of the k-th cut going from attribute vertex u to v.
	param := func(u, v uint32, k int) float64 {
		ce := cutEdges[authormeshchair.U32EdgeKey(p.posID[u], p.posID[v])]
		if p.posID[u] != ce.pa {
			return 1 - ce.t[len(ce.t)-k]
		}
		return ce.t[k-1]
	}
	// point returns the k-th vertex (0..n+1) going from attribute vertex u to v along a cut edge, sharing new vertices between faces that share both endpoints so seams stay split and everything else stays welded.
	point := func(u, v uint32, k int) uint32 {
		if k == 0 {
			return u
		}
		ce := cutEdges[authormeshchair.U32EdgeKey(p.posID[u], p.posID[v])]
		n := len(ce.t)
		if k == n+1 {
			return v
		}
		if p.posID[u] != ce.pa {
			u, v, k = v, u, n+1-k
		}
		key := [3]uint32{u, v, uint32(k)}
		if idx, ok := newVerts[key]; ok {
			return idx
		}
		idx := blend(u, v, ce.t[k-1], ce.pos[k-1])
		newVerts[key] = idx
		return idx
	}
	isCut := func(a, b uint32) bool {
		return cutsOn(a, b) > 0
	}

	// A ring quad whose rails are cut by another ring is split per triangle instead, or into a grid with grid.
	ringSide := make(map[int]int, len(ringQuads))
	gridSide := make(map[int]int)
	for _, rq := range ringQuads {
		v := p.quads[rq.quad].Verts
		r1, r3 := cutsOn(v[(rq.side+1)%4], v[(rq.side+2)%4]), cutsOn(v[(rq.side+3)%4], v[rq.side])
		if r1 > 0 || r3 > 0 {
			if _, done := gridSide[rq.quad]; grid && !done && r1 == r3 && cutsOn(v[rq.side], v[(rq.side+1)%4]) == cutsOn(v[(rq.side+2)%4], v[(rq.side+3)%4]) {
				gridSide[rq.quad] = rq.side
			}
			continue
		}
		ringSide[rq.quad] = rq.side
	}

	tris := sm.Tris
	out := make([][3]uint32, 0, 2*len(tris))
	var faces []uint32
	emitQuad := func(a, b, c, d uint32) {
		if authormeshchair.Vec3DistSq64(sm.Positions[a], sm.Positions[c]) <= authormeshchair.Vec3DistSq64(sm.Positions[b], sm.Positions[d]) {
			out = append(out, [3]uint32{a, b, c}, [3]uint32{a, c, d})
		} else {
			out = append(out, [3]uint32{a, b, d}, [3]uint32{b, c, d})
		}
		faces = append(faces, 4)
	}
	// split writes triangle ti, or for the first triangle of a ring quad its strip or grid.
	split := func(ti int, t [3]uint32) {
		if qi := p.triQuad[ti]; qi >= 0 {
			if side, ok := ringSide[qi]; ok {
				q := p.quads[qi]
				if ti != q.T0 {
					return
				}
				v := q.Verts
				a0, a1 := v[side], v[(side+1)%4]
				b0, b1 := v[(side+3)%4], v[(side+2)%4]
				for k := 0; k <= cutsOn(a0, a1); k++ {
					emitQuad(point(a0, a1, k), point(a0, a1, k+1), point(b0, b1, k+1), point(b0, b1, k))
				}
				return
			}
			if side, ok := gridSide[qi]; ok {
				q := p.quads[qi]
				if ti != q.T0 {
					return
				}
				v := q.Verts
				s0, s1, s2, s3 := v[side], v[(side+1)%4], v[(side+2)%4], v[(side+3)%4]
				n, m := cutsOn(s0, s1), cutsOn(s0, s3)
				// g[i][j] runs i along s0->s1 and j along s0->s3; interior vertices sit where the two loops cross.
				g := make([][]uint32, n+2)
				for i := range g {
					g[i] = make([]uint32, m+2)
					g[i][0], g[i][m+1] = point(s0, s1, i), point(s3, s2, i)
				}
				for j := 1; j <= m; j++ {
					g[0][j], g[n+1][j] = point(s0, s3, j), point(s1, s2, j)
				}
				for i := 1; i <= n; i++ {
					sigma := 0.5 * (param(s0, s1, i) + param(s3, s2, i))
					for j := 1; j <= m; j++ {
						tau := (1-sigma)*param(s0, s3, j) + sigma*param(s1, s2, j)
						a, b := sm.Positions[g[i][0]], sm.Positions[g[i][m+1]]
						pos := math3d.Vec3{
							X: minsCleanZero(float32((1-tau)*float64(a.X) + tau*float64(b.X))),
							Y: minsCleanZero(float32((1-tau)*float64(a.Y) + tau*float64(b.Y))),
							Z: minsCleanZero(float32((1-tau)*float64(a.Z) + tau*float64(b.Z))),
						}
						g[i][j] = blend(g[i][0], g[i][m+1], tau, pos)
					}
				}
				for i := 0; i <= n; i++ {
					for j := 0; j <= m; j++ {
						emitQuad(g[i][j], g[i+1][j], g[i+1][j+1], g[i][j+1])
					}
				}
				return
			}
		}
		var cutSides []int
		for k := range 3 {
			if p.posID[t[k]] != p.posID[t[(k+1)%3]] && isCut(t[k], t[(k+1)%3]) {
				cutSides = append(cutSides, k)
			}
		}
		before := len(out)
		switch len(cutSides) {
		case 0:
			out = append(out, t)
		case 1:
			k := cutSides[0]
			u, v, apex := t[k], t[(k+1)%3], t[(k+2)%3]
			for j := 0; j <= cutsOn(u, v); j++ {
				out = append(out, [3]uint32{point(u, v, j), point(u, v, j+1), apex})
			}
		default:
			var poly []uint32
			for k := range 3 {
				u, v := t[k], t[(k+1)%3]
				poly = append(poly, u)
				if slices.Contains(cutSides, k) {
					for j := 1; j <= cutsOn(u, v); j++ {
						poly = append(poly, point(u, v, j))
					}
				}
			}
			fn, _ := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
			c := sm.InternalAppendAveragedVertex(t[:], math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])})
			p.origins = append(p.origins, lcOrigin{v: t, w: [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}})
			for j := range poly {
				out = append(out, [3]uint32{poly[j], poly[(j+1)%len(poly)], c})
			}
		}
		for range len(out) - before {
			faces = append(faces, 3)
		}
	}
	if p.kept == nil {
		for ti, t := range tris {
			split(ti, t)
		}
		sm.Tris = out
		return
	}
	crossed := make(map[int]bool)
	for _, rq := range ringQuads {
		crossed[rq.quad] = true
	}
	for _, f := range p.kept {
		if qi := p.triQuad[f.Tri]; f.Tris == 1 && f.Pids[0] == f.Pids[1] || qi >= 0 && crossed[qi] {
			for t := f.Tri; t < f.Tri+f.Tris; t++ {
				split(t, tris[t])
			}
			continue
		}
		// A face beside a ring gets the cut points of its edges as corners.
		var loop []uint32
		n := len(f.Verts)
		for k, u := range f.Verts {
			v := f.Verts[(k+1)%n]
			loop = append(loop, u)
			if p.posID[u] == p.posID[v] {
				continue
			}
			for j := 1; j <= cutsOn(u, v); j++ {
				loop = append(loop, point(u, v, j))
			}
		}
		if len(loop) == n {
			out = append(out, tris[f.Tri:f.Tri+f.Tris]...)
			faces = append(faces, uint32(f.Tris+2))
			continue
		}
		idx := meshfaces.AppendTriangles(nil, loop, meshfaces.Positions(sm.Positions))
		for t := 0; t < len(idx); t += 3 {
			out = append(out, [3]uint32(idx[t:t+3]))
		}
		faces = append(faces, uint32(len(loop)))
	}
	sm.Faces = faces
	sm.Tris = out
}
