package blendgpmod

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Line Art settings (GreasePencilLineartModifierData and DNA_lineart_types.h).
const (
	lineartSourceCollection = 0
	lineartSourceObject     = 1
	lineartSourceScene      = 2

	lineartEdgeMark     = 1 << 0
	lineartContour      = 1 << 1
	lineartCrease       = 1 << 2
	lineartMaterial     = 1 << 3
	lineartIntersection = 1 << 4
	lineartLoose        = 1 << 5
	lineartLightContour = 1 << 6
	lineartShadow       = 1 << 8

	lineartCreaseOnSmooth  = 1 << 15
	lineartCreaseOnSharp   = 1 << 16
	lineartCustomCamera    = 1 << 17
	lineartBackFaceCulling = 1 << 19

	lineartMaterialMask = 1 << 0
)

// lineart is the Line Art modifier: on its target layer it adds the feature lines of the meshes of its source collection, object or the scene as its camera (the scene's, or its own) sees them: contours, where a face turns away from the camera next to one facing it, an edge with one face among them; creases, edges between faces bent further than the crease threshold from flat, only between faces shaded flat unless Crease On Smooth Surfaces is on, and the edges marked sharp; borders between materials; edges marked for Freestyle; loose edges; and the lines where their faces cross those of any mesh of the scene. A line reaching into the camera's frame widened by the overscan is kept whole, cut where the faces of any mesh of the scene in front of it from the camera start or stop hiding it, and the pieces hidden by as many faces as the occlusion levels allow, none by default, are kept. Pieces that meet end to end at the same level are chained into strokes, drawn half as wide as the modifier's radius, with its opacity and material, and pulled towards the camera by the stroke depth offset. The meshes are taken as their data has them, before their own modifiers, which is noted; how Blender picks the way a chain goes on where several lines meet differs, so the strokes may split differently, and the chaining and smoothing settings, masks, shadows, light contours and vertex groups are left out.
func lineart(e *Eval, md blend.Modifier) error {
	v := md.Value
	l := &e.Object.GreasePencil.Layers[e.Layer]
	if l.Name != v.String("target_layer") {
		return nil
	}
	edges := int(v.Int("edge_types"))
	flags := int(v.Int("calculation_flags"))
	if edges&(lineartLightContour|lineartShadow) != 0 {
		e.Note("the Line Art modifier %s draws no light contours or shadows", md.Name)
	}
	if v.Int("mask_switches")&lineartMaterialMask != 0 || v.Int("intersection_mask") != 0 {
		e.Note("the Line Art modifier %s draws every line: its material and intersection masks are left out", md.Name)
	}
	camObj := md.Scene.Camera
	if flags&lineartCustomCamera != 0 {
		camObj = md.Objects["source_camera"]
	}
	if camObj == nil || camObj.Camera == nil {
		return errors.New("it has no camera")
	}
	cam := newLineartCamera(camObj, md.Scene, v.Float("overscan"))
	if cam.ortho {
		e.Note("the Line Art modifier %s looks through an orthographic camera: the lines look the same from it, but Blender sets the points nearest it at another depth along the view", md.Name)
	}
	var sources []*blend.Object
	switch v.Int("source_type") {
	case lineartSourceObject:
		if o := md.Objects["source_object"]; o != nil {
			sources = append(sources, o)
		}
	case lineartSourceCollection:
		col := v.Get("source_collection")
		if col.Valid() {
			blocks := blend.CollectionObjects(col)
			for _, o := range md.Scene.Objects {
				if slices.Contains(blocks, o.Value.Block()) {
					sources = append(sources, o)
				}
			}
		}
	case lineartSourceScene:
		sources = md.Scene.Objects
	}
	// Every mesh of the scene hides lines and crosses the source meshes; only the sources draw their own.
	geo := &lineartGeometry{cam: cam}
	for _, o := range md.Scene.Objects {
		if o.Mesh == nil || o == e.Object {
			continue
		}
		for _, m := range o.Modifiers {
			if m.Viewport {
				e.Note("the Line Art modifier %s draws the mesh of %s as its data has it, before its modifiers", md.Name, o.Name)
				break
			}
		}
		geo.add(o, slices.Contains(sources, o), edges, flags, v.Float("crease_threshold"))
	}
	if edges&lineartIntersection != 0 {
		geo.intersections()
	}
	lo, hi := int(v.Int("level_start")), int(v.Int("level_start"))
	if v.Int("use_multiple_levels") != 0 {
		hi = max(int(v.Int("level_end")), lo)
	}
	pieces := geo.visible(lo, hi)
	chains := chain(pieces)
	inv, ok := e.Object.World.Mul(l.Matrix).Inverse()
	if !ok {
		return errors.New("the layer's transform cannot be inverted")
	}
	slot := 0
	if mat := v.Deref("target_material"); mat != nil {
		for i, m := range e.Object.Materials {
			if m != nil && m.Value.Block() == mat {
				slot = i
			}
		}
	}
	// Blender draws the lines half as wide as the modifier's radius says.
	radius, opacity, depth := float32(v.Float("radius")/2), float32(v.Float("opacity")), v.Float("stroke_depth_offset")
	colors := len(e.Drawing.Strokes) > 0 && e.Drawing.Strokes[0].Colors != nil
	for _, c := range chains {
		s := blend.Stroke{Material: slot, Type: blend.CurvePoly}
		for _, p := range c {
			p = vadd(p, vscale(cam.toward(p), depth))
			q := inv.Point(p)
			s.Positions = append(s.Positions, [3]float32{float32(q[0]), float32(q[1]), float32(q[2])})
			s.Radius = append(s.Radius, radius)
			s.Opacity = append(s.Opacity, opacity)
			if colors {
				s.Colors = append(s.Colors, [4]float32{})
			}
		}
		e.Drawing.Strokes = append(e.Drawing.Strokes, s)
	}
	return nil
}

// lineartCamera is the camera Line Art looks through, in world space.
type lineartCamera struct {
	pos, forward [3]float64
	ortho        bool
	// view maps world space to the camera's, looking down -Z.
	view polymesh.Mat4
	// sx and sy scale the camera's x and y (over the depth for a perspective camera) to the frame's -1 to 1, widened by the overscan.
	sx, sy     float64
	near, far  float64
	frameLimit float64
}

func newLineartCamera(o *blend.Object, sc *blend.Scene, overscan float64) *lineartCamera {
	c := o.Camera
	w := o.World
	view, _ := w.Inverse()
	cam := &lineartCamera{
		pos:     w.Point([3]float64{}),
		forward: vnorm(w.Vector([3]float64{0, 0, -1})),
		ortho:   c.Ortho,
		view:    view,
		near:    c.ClipStart,
		far:     c.ClipEnd,
	}
	width, height := sc.Width, sc.Height
	if width <= 0 || height <= 0 {
		width, height = 1920, 1080
	}
	horizontal := c.SensorFit == 1 || c.SensorFit == 0 && width >= height
	var half float64
	if c.Ortho {
		half = c.OrthoScale / 2
	} else {
		half = math.Tan(c.Angle() / 2)
	}
	if horizontal {
		cam.sx, cam.sy = 1/half, width/height/half
	} else {
		cam.sx, cam.sy = height/width/half, 1/half
	}
	cam.frameLimit = 1 + overscan
	return cam
}

// toward returns the unit direction from p to the camera.
func (c *lineartCamera) toward(p [3]float64) [3]float64 {
	if c.ortho {
		return vscale(c.forward, -1)
	}
	return vnorm(vsub(c.pos, p))
}

// frame returns where p falls in the camera's frame, -1 to 1 across it, and its depth in front of the camera.
func (c *lineartCamera) frame(p [3]float64) (x, y, depth float64) {
	q := c.view.Point(p)
	depth = -q[2]
	if c.ortho {
		return q[0] * c.sx, q[1] * c.sy, depth
	}
	if depth <= 1e-9 {
		return math.Inf(1), math.Inf(1), depth
	}
	return q[0] / depth * c.sx, q[1] / depth * c.sy, depth
}

// clip returns the part [u0, u1] of segment a-b inside the camera's widened frame and clip range, ok false when none is.
func (c *lineartCamera) clip(a, b [3]float64) (u0, u1 float64, ok bool) {
	qa, qb := c.view.Point(a), c.view.Point(b)
	u0, u1 = 0, 1
	// Each limit is a plane affine along the segment: f(u) = fa + u (fb - fa) >= 0.
	limit := func(fa, fb float64) {
		if fa < 0 && fb < 0 {
			u0, u1 = 1, 0
			return
		}
		if fa < 0 {
			u0 = max(u0, fa/(fa-fb))
		} else if fb < 0 {
			u1 = min(u1, fa/(fa-fb))
		}
	}
	limit(-qa[2]-c.near, -qb[2]-c.near)
	limit(c.far+qa[2], c.far+qb[2])
	for _, axis := range []struct {
		k int
		s float64
	}{{0, c.sx}, {1, c.sy}} {
		for _, sign := range []float64{1, -1} {
			// limit·depth - sign·s·coordinate >= 0, the depth 1 for an orthographic camera.
			da, db := -qa[2], -qb[2]
			if c.ortho {
				da, db = 1, 1
			}
			limit(c.frameLimit*da-sign*axis.s*qa[axis.k], c.frameLimit*db-sign*axis.s*qb[axis.k])
		}
	}
	return u0, u1, u1-u0 > 1e-9
}

// lineartTri is a triangle of the source meshes in world space.
type lineartTri struct {
	p [3][3]float64
	// n is the face's normal, not normalised.
	n [3]float64
	// lo and hi bound its projection in the frame, for the grid.
	lo, hi [2]float64
	behind bool
	// source is whether the triangle's mesh draws lines, rather than only hiding them and crossing the source meshes.
	source bool
}

// lineartLine is a feature line of the source meshes, and the triangles it lies on, which do not hide it.
type lineartLine struct {
	a, b [3]float64
	own  []int
}

type lineartGeometry struct {
	cam   *lineartCamera
	tris  []lineartTri
	lines []lineartLine
	// verts are the vertices of each triangle, numbered across the meshes, so a mesh's neighbouring faces do not count as crossing.
	verts  [][3]int
	meshes int
}

// add adds the triangles of object o's mesh and, when it is a source, its feature lines.
func (g *lineartGeometry) add(o *blend.Object, source bool, edges, flags int, crease float64) {
	m := o.Mesh
	pos := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = o.World.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
	}
	nf := len(m.FaceOffsets) - 1
	if nf < 0 {
		nf = 0
	}
	id := g.meshes << 32
	g.meshes++
	normals := make([][3]float64, nf)
	faceTris := make([][]int, nf)
	for f := range nf {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		var n [3]float64
		for i := range corners {
			a, b := pos[corners[i]], pos[corners[(i+1)%len(corners)]]
			n[0] += (a[1] - b[1]) * (a[2] + b[2])
			n[1] += (a[2] - b[2]) * (a[0] + b[0])
			n[2] += (a[0] - b[0]) * (a[1] + b[1])
		}
		normals[f] = n
		for i := 1; i+1 < len(corners); i++ {
			t := lineartTri{p: [3][3]float64{pos[corners[0]], pos[corners[i]], pos[corners[i+1]]}, n: n, source: source}
			g.project(&t)
			faceTris[f] = append(faceTris[f], len(g.tris))
			g.tris = append(g.tris, t)
			g.verts = append(g.verts, [3]int{id | int(corners[0]), id | int(corners[i]), id | int(corners[i+1])})
		}
	}
	if !source {
		return
	}
	// The faces around each edge, by its vertices.
	type key [2]int32
	around := map[key][]int{}
	for f := range nf {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for i := range corners {
			a, b := corners[i], corners[(i+1)%len(corners)]
			around[key{min(a, b), max(a, b)}] = append(around[key{min(a, b), max(a, b)}], f)
		}
	}
	sharp := func(i int) bool { return i < len(m.SharpEdges) && m.SharpEdges[i] }
	flat := func(f int) bool { return f < len(m.SharpFaces) && m.SharpFaces[f] }
	var marks []float32
	for _, at := range m.Attributes {
		if at.Name == "freestyle_edge" {
			marks = at.Values
		}
	}
	material := func(f int) *blend.Material {
		slot := 0
		if f < len(m.MaterialIndex) {
			slot = int(m.MaterialIndex[f])
		}
		if slot < len(o.Materials) {
			return o.Materials[slot]
		}
		return nil
	}
	facing := func(f int, p [3]float64) float64 {
		if g.cam.ortho {
			return -vdot(normals[f], g.cam.forward)
		}
		return vdot(normals[f], vsub(g.cam.pos, p))
	}
	cosCrease := math.Cos(math.Pi - crease)
	for i, ed := range m.Edges {
		a, b := pos[ed[0]], pos[ed[1]]
		fs := around[key{min(ed[0], ed[1]), max(ed[0], ed[1])}]
		on := false
		switch {
		case len(fs) == 0:
			on = edges&lineartLoose != 0
		case len(fs) == 1:
			on = edges&lineartContour != 0
		default:
			f0, f1 := fs[0], fs[1]
			if edges&lineartContour != 0 && (facing(f0, a) > 0) != (facing(f1, a) > 0) {
				on = true
			}
			if edges&lineartCrease != 0 {
				n0, n1 := vnorm(normals[f0]), vnorm(normals[f1])
				smooth := !flat(f0) && !flat(f1)
				if (vdot(n0, n1) < cosCrease && (!smooth || flags&lineartCreaseOnSmooth != 0)) || (sharp(i) && flags&lineartCreaseOnSharp != 0) {
					on = true
				}
			}
			if edges&lineartMaterial != 0 && material(f0) != material(f1) {
				on = true
			}
		}
		if edges&lineartEdgeMark != 0 && i < len(marks) && marks[i] != 0 {
			on = true
		}
		if !on {
			continue
		}
		var own []int
		for _, f := range fs {
			own = append(own, faceTris[f]...)
		}
		g.lines = append(g.lines, lineartLine{a: a, b: b, own: own})
	}
}

// project bounds triangle t in the frame.
func (g *lineartGeometry) project(t *lineartTri) {
	t.lo = [2]float64{math.Inf(1), math.Inf(1)}
	t.hi = [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range t.p {
		x, y, d := g.cam.frame(p)
		if !g.cam.ortho && d <= 1e-9 {
			t.behind = true
			continue
		}
		t.lo = [2]float64{min(t.lo[0], x), min(t.lo[1], y)}
		t.hi = [2]float64{max(t.hi[0], x), max(t.hi[1], y)}
	}
}

// intersections adds the lines where triangles that share no vertex cross, one of them from a source mesh.
func (g *lineartGeometry) intersections() {
	n := len(g.tris)
	type box struct{ lo, hi [3]float64 }
	boxes := make([]box, n)
	order := make([]int, n)
	for i, t := range g.tris {
		b := box{lo: t.p[0], hi: t.p[0]}
		for _, p := range t.p[1:] {
			for k := range 3 {
				b.lo[k] = min(b.lo[k], p[k])
				b.hi[k] = max(b.hi[k], p[k])
			}
		}
		boxes[i] = box{lo: vsub(b.lo, [3]float64{1e-9, 1e-9, 1e-9}), hi: vadd(b.hi, [3]float64{1e-9, 1e-9, 1e-9})}
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if boxes[a].lo[0] < boxes[b].lo[0] {
			return -1
		}
		if boxes[a].lo[0] > boxes[b].lo[0] {
			return 1
		}
		return a - b
	})
	for x, i := range order {
		for _, j := range order[x+1:] {
			if boxes[j].lo[0] > boxes[i].hi[0] {
				break
			}
			if boxes[j].lo[1] > boxes[i].hi[1] || boxes[i].lo[1] > boxes[j].hi[1] || boxes[j].lo[2] > boxes[i].hi[2] || boxes[i].lo[2] > boxes[j].hi[2] {
				continue
			}
			if !g.tris[i].source && !g.tris[j].source || g.shareVertex(i, j) {
				continue
			}
			if a, b, ok := triCross(g.tris[i], g.tris[j]); ok {
				g.lines = append(g.lines, lineartLine{a: a, b: b, own: []int{i, j}})
			}
		}
	}
}

// shareVertex reports whether triangles i and j are of one mesh and share a vertex.
func (g *lineartGeometry) shareVertex(i, j int) bool {
	for _, a := range g.verts[i] {
		for _, b := range g.verts[j] {
			if a == b {
				return true
			}
		}
	}
	return false
}

// triCross returns the segment where triangles s and t cross, ok false when they do not.
func triCross(s, t lineartTri) (a, b [3]float64, ok bool) {
	// The part of s's edges in t's plane gives an interval along the line where the planes meet, and likewise for t; the crossing is their overlap.
	dir := vcross(s.n, t.n)
	if vlen(dir) < 1e-12*vlen(s.n)*vlen(t.n) {
		return a, b, false
	}
	ia, oka := planeInterval(s, t)
	ib, okb := planeInterval(t, s)
	if !oka || !okb {
		return a, b, false
	}
	d := vnorm(dir)
	pa := [2]float64{vdot(ia[0], d), vdot(ia[1], d)}
	pb := [2]float64{vdot(ib[0], d), vdot(ib[1], d)}
	if pa[0] > pa[1] {
		pa[0], pa[1] = pa[1], pa[0]
		ia[0], ia[1] = ia[1], ia[0]
	}
	if pb[0] > pb[1] {
		pb[0], pb[1] = pb[1], pb[0]
		ib[0], ib[1] = ib[1], ib[0]
	}
	lo, hi := max(pa[0], pb[0]), min(pa[1], pb[1])
	if hi-lo < 1e-9 {
		return a, b, false
	}
	a, b = ia[0], ia[1]
	if pb[0] > pa[0] {
		a = ib[0]
	}
	if pb[1] < pa[1] {
		b = ib[1]
	}
	return a, b, true
}

// planeInterval returns the two points where the edges of triangle s meet the plane of triangle t, ok false when s does not reach it.
func planeInterval(s, t lineartTri) ([2][3]float64, bool) {
	var out [2][3]float64
	var d [3]float64
	for i, p := range s.p {
		d[i] = vdot(t.n, vsub(p, t.p[0]))
	}
	k := 0
	for i := range 3 {
		j := (i + 1) % 3
		if (d[i] > 0) != (d[j] > 0) && d[i] != d[j] {
			if k == 2 {
				break
			}
			u := d[i] / (d[i] - d[j])
			out[k] = vadd(s.p[i], vscale(vsub(s.p[j], s.p[i]), u))
			k++
		}
	}
	return out, k == 2
}

// visible returns the pieces of the feature lines in the camera's frame hidden by from lo to hi faces.
func (g *lineartGeometry) visible(lo, hi int) [][2][3]float64 {
	grid := newTriGrid(g.tris)
	var out [][2][3]float64
	for _, ln := range g.lines {
		// A line reaching into the widened frame is kept whole, as Blender keeps it without Image Boundary Trimming.
		if _, _, ok := g.cam.clip(ln.a, ln.b); !ok {
			continue
		}
		a, b := ln.a, ln.b
		// Events where a triangle starts (+1) or stops (-1) hiding the line, along it.
		type event struct {
			u float64
			d int
		}
		var evs []event
		for _, ti := range grid.near(g.cam, a, b) {
			if slices.Contains(ln.own, ti) {
				continue
			}
			if s, t, ok := g.hides(&g.tris[ti], a, b); ok {
				evs = append(evs, event{s, 1}, event{t, -1})
			}
		}
		slices.SortFunc(evs, func(x, y event) int {
			if x.u != y.u {
				if x.u < y.u {
					return -1
				}
				return 1
			}
			return y.d - x.d
		})
		level, from := 0, 0.0
		joined := false
		emit := func(to float64) {
			if to-from > 1e-9 && level >= lo && level <= hi {
				p := vadd(a, vscale(vsub(b, a), from))
				q := vadd(a, vscale(vsub(b, a), to))
				// Join onto the last piece of this line when this one goes on from it.
				if n := len(out); joined && out[n-1][1] == p {
					out[n-1][1] = q
				} else {
					out = append(out, [2][3]float64{p, q})
				}
				joined = true
			} else if to-from > 1e-9 {
				joined = false
			}
			from = to
		}
		for _, ev := range evs {
			if ev.u > from {
				emit(ev.u)
			}
			level += ev.d
		}
		emit(1)
	}
	return out
}

// hides returns the part [s, t] of segment a-b that triangle tr hides from the camera, ok false when it hides none: where the segment is inside the pyramid from the camera through the triangle and beyond its plane.
func (g *lineartGeometry) hides(tr *lineartTri, a, b [3]float64) (s, t float64, ok bool) {
	s, t = 0, 1
	// cut keeps the part of [s, t] where fa + u (fb - fa) > eps; a negative eps widens the triangle a little, so neighbouring faces leave no gap between them.
	cut := func(fa, fb, eps float64) bool {
		if fa <= eps && fb <= eps {
			return false
		}
		if fa <= eps {
			s = max(s, (eps-fa)/(fb-fa))
		} else if fb <= eps {
			t = min(t, (fa-eps)/(fa-fb))
		}
		return t > s
	}
	for i := range 3 {
		p, q, r := tr.p[i], tr.p[(i+1)%3], tr.p[(i+2)%3]
		var n [3]float64
		if g.cam.ortho {
			n = vcross(vsub(q, p), g.cam.forward)
		} else {
			n = vcross(vsub(q, p), vsub(g.cam.pos, p))
		}
		if vdot(n, vsub(r, p)) < 0 {
			n = vscale(n, -1)
		}
		l := vlen(n)
		if l == 0 {
			return 0, 0, false
		}
		n = vscale(n, 1/l)
		if !cut(vdot(n, vsub(a, p)), vdot(n, vsub(b, p)), -1e-7) {
			return 0, 0, false
		}
	}
	n := vnorm(tr.n)
	var side float64
	if g.cam.ortho {
		side = -vdot(n, g.cam.forward)
	} else {
		side = vdot(n, vsub(g.cam.pos, tr.p[0]))
	}
	if side == 0 {
		return 0, 0, false
	}
	if side > 0 {
		n = vscale(n, -1)
	}
	// Beyond the plane is where n points, away from the camera.
	if !cut(vdot(n, vsub(a, tr.p[0])), vdot(n, vsub(b, tr.p[0])), 1e-6) {
		return 0, 0, false
	}
	return s, t, true
}

// triGrid buckets triangles by where they fall in the frame.
type triGrid struct {
	n      int
	lo, hi [2]float64
	cells  [][]int
	// wide holds triangles that cross behind the camera, tested against every line.
	wide []int
}

func newTriGrid(tris []lineartTri) *triGrid {
	g := &triGrid{n: max(1, min(64, int(math.Sqrt(float64(len(tris)))/2)))}
	g.lo = [2]float64{math.Inf(1), math.Inf(1)}
	g.hi = [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		if t.behind {
			continue
		}
		for k := range 2 {
			g.lo[k] = min(g.lo[k], t.lo[k])
			g.hi[k] = max(g.hi[k], t.hi[k])
		}
	}
	g.cells = make([][]int, g.n*g.n)
	for i, t := range tris {
		if t.behind {
			g.wide = append(g.wide, i)
			continue
		}
		x0, y0 := g.cell(t.lo)
		x1, y1 := g.cell(t.hi)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				g.cells[y*g.n+x] = append(g.cells[y*g.n+x], i)
			}
		}
	}
	return g
}

func (g *triGrid) cell(p [2]float64) (int, int) {
	var c [2]int
	for k := range 2 {
		span := g.hi[k] - g.lo[k]
		f := 0.0
		if span > 0 {
			f = (p[k] - g.lo[k]) / span
		}
		c[k] = max(0, min(g.n-1, int(f*float64(g.n))))
	}
	return c[0], c[1]
}

// near returns the triangles whose cells the projection of segment a-b crosses, each once.
func (g *triGrid) near(cam *lineartCamera, a, b [3]float64) []int {
	ax, ay, _ := cam.frame(a)
	bx, by, _ := cam.frame(b)
	x0, y0 := g.cell([2]float64{min(ax, bx), min(ay, by)})
	x1, y1 := g.cell([2]float64{max(ax, bx), max(ay, by)})
	seen := map[int]bool{}
	out := slices.Clone(g.wide)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for _, i := range g.cells[y*g.n+x] {
				if !seen[i] {
					seen[i] = true
					out = append(out, i)
				}
			}
		}
	}
	return out
}

// chain joins pieces that meet end to end into polylines: from each piece not yet used it follows the pieces meeting at its end, then at its start, taking at a meeting point the first piece found.
func chain(pieces [][2][3]float64) [][][3]float64 {
	type end struct {
		piece int
		start bool
	}
	at := map[[3]float64][]end{}
	snap := func(p [3]float64) [3]float64 {
		const q = 1e6
		return [3]float64{math.Round(p[0] * q), math.Round(p[1] * q), math.Round(p[2] * q)}
	}
	for i, p := range pieces {
		at[snap(p[0])] = append(at[snap(p[0])], end{i, true})
		at[snap(p[1])] = append(at[snap(p[1])], end{i, false})
	}
	used := make([]bool, len(pieces))
	next := func(p [3]float64) ([3]float64, bool) {
		for _, en := range at[snap(p)] {
			if used[en.piece] {
				continue
			}
			used[en.piece] = true
			if en.start {
				return pieces[en.piece][1], true
			}
			return pieces[en.piece][0], true
		}
		return p, false
	}
	var out [][][3]float64
	for i, p := range pieces {
		if used[i] {
			continue
		}
		used[i] = true
		line := [][3]float64{p[0], p[1]}
		for {
			q, ok := next(line[len(line)-1])
			if !ok {
				break
			}
			line = append(line, q)
		}
		var back [][3]float64
		for {
			from := line[0]
			if len(back) > 0 {
				from = back[len(back)-1]
			}
			q, ok := next(from)
			if !ok {
				break
			}
			back = append(back, q)
		}
		slices.Reverse(back)
		out = append(out, append(back, line...))
	}
	return out
}
