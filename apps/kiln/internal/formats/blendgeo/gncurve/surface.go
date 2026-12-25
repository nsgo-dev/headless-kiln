package gncurve

// Deform Curves on Surface. This file was written from the Blender manual (Modeling > Geometry Nodes > Curve > Operations > Deform Curves on Surface) and from the curves Blender's Python API evaluates for the fixtures, without reference to Blender's source code.

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendbbone"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// restPositionFlag is the object's modifier flag that adds the rest_position attribute to its evaluated mesh (Object.add_rest_position_attribute).
const restPositionFlag = 1

// The armature modifier's deform flags.
const (
	armatureGroups         = 1
	armatureEnvelopes      = 2
	armaturePreserveVolume = 4
)

// uvEpsilon is how far outside a triangle, in barycentric weight, a UV may lie and still be in it.
const uvEpsilon = 1e-6

type (
	surfaceKey struct {
		o     *blend.Object
		frame float64
	}
	surfaceStateKey struct{ frame float64 }
)

// deformCurvesOnSurface moves the curves of a Curves object's own modifier with its surface, the mesh object the curves name, as the surface's shape keys and armature move it from its rest position. Each curve is moved rigidly in the surface's space, from the triangle its surface_uv_coordinate lies in, in the surface's UV map, on the rest mesh to the same triangle on the deformed mesh: by the move of its point at the UV and the turn of its frame there, whose normal is mixed from the triangle's corner normals and whose tangent runs along its first edge. A UV on an edge or vertex is in the last triangle that has it. The rest mesh is the surface's rest_position attribute, which Blender adds only to a surface set to add it (Add Rest Position), so the curves of any other surface, of no surface, or whose UV is outside the map are left as they are, as they are in a mesh object's modifier.
func deformCurvesOnSurface(x *gn.Exec) error {
	g, err := x.Geometry("Curves")
	if err != nil {
		return err
	}
	out, err := deformOnSurface(x, g)
	if err != nil {
		return err
	}
	x.Set("Curves", gn.GeometryValue(out))
	return nil
}

func deformOnSurface(x *gn.Exec, g *gn.Geometry) (*gn.Geometry, error) {
	self := x.Env.Object
	if g.Curves == nil || g.Curves.Size(gn.Curve) == 0 || self == nil || self.Curves == nil || x.Env.Scene == nil {
		return g, nil
	}
	cv := self.Curves.Value
	b := cv.Deref("surface")
	if b == nil {
		return g, nil
	}
	so := x.Env.Scene.Object(cv.File().View(b))
	if so == nil || so.Mesh == nil || so.Value.Int("modifier_flag")&restPositionFlag == 0 {
		return g, nil
	}
	uvs, ok, err := gn.Read(g.Curves, "surface_uv_coordinate", gn.Curve)
	if err != nil || !ok {
		return g, err
	}
	s := x.Env.Cached(surfaceKey{so, x.Env.Frame}, func() any { return loadSurface(x, so) }).(*surfaceShape)
	if s.err != nil {
		return nil, s.err
	}
	grid := s.grid(cv.CString("surface_uv_map"))
	if grid == nil {
		return g, nil
	}
	toSurface, _ := so.World.Inverse()
	toSurface = toSurface.Mul(self.World)
	fromSurface, ok := toSurface.Inverse()
	if !ok {
		return g, nil
	}
	c := g.Curves.Copy()
	// Bézier handles move with their points.
	var moved []*gn.Attribute
	for _, name := range []string{"position", "handle_left", "handle_right"} {
		a, ok, err := gn.Read(g.Curves, name, gn.Point)
		if err != nil {
			return nil, err
		}
		if ok {
			moved = append(moved, &gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DFloat3, Data: cloneVecs(a)})
		}
	}
	for k := range c.Size(gn.Curve) {
		u := uvs.Vec(k)
		move, ok := s.move(grid, [2]float64{float64(u.X), float64(u.Y)})
		if !ok {
			continue
		}
		for p := c.CurveOffsets[k]; p < c.CurveOffsets[k+1]; p++ {
			for _, a := range moved {
				q := a.Data.Vec(int(p))
				at := toSurface.Point([3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
				a.Data.SetVec(int(p), v3(fromSurface.Point(move(at))).vec())
			}
		}
	}
	for _, a := range moved {
		c.Set(a)
	}
	out := g.Copy()
	out.Curves = c
	return out, nil
}

func cloneVecs(a *gn.Array) *gn.Array {
	out := gn.NewArray(gn.TVector, a.Len())
	for i := range a.Len() {
		out.SetVec(i, a.Vec(i))
	}
	return out
}

// surfaceShape is a surface's mesh at rest and deformed, with the deformed mesh's triangles and the corner normals of each.
type surfaceShape struct {
	m           *blend.Mesh
	rest, now   []v3
	tris        [][3]int32
	restN, nowN [][3]float32
	grids       map[string]*uvGrid
	err         error
}

// loadSurface reads surface object so as the node sees it: its mesh after its modifiers, in the shape its shape keys and armature give it at the scene's frame, which the import evaluates (blend.Modifier.Evaluate) and which without it keyed and armatureDeform give its own mesh, and its rest positions.
func loadSurface(x *gn.Exec, so *blend.Object) *surfaceShape {
	m, shaped := so.Mesh, false
	if x.Env.Evaluate != nil {
		if e := x.Env.Evaluate(so); e != nil {
			m, shaped = e, true
		}
	}
	s := &surfaceShape{m: m, grids: map[string]*uvGrid{}}
	var st *blend.State
	state := func() *blend.State {
		if st == nil {
			frame := x.Env.Frame
			st = x.Env.Cached(surfaceStateKey{frame}, func() any { return x.Env.Scene.Evaluate(frame) }).(*blend.State)
		}
		return st
	}
	s.rest = restPositions(m)
	s.now = keyed(so, m, state)
	if !shaped {
		if s.err = armatureDeform(so, m, s.now, state); s.err != nil {
			return s
		}
	}
	deformed := withPositions(m, s.now)
	for f := range m.Faces() {
		s.tris = append(s.tris, deformed.Triangles(f)...)
	}
	version := x.Env.Scene.Version
	s.restN = withPositions(m, s.rest).CornerNormals(version)
	s.nowN = deformed.CornerNormals(version)
	return s
}

// restPositions are the mesh's rest_position attribute, or without one its positions, which before any modifier are the same.
func restPositions(m *blend.Mesh) []v3 {
	out := make([]v3, len(m.Positions))
	if i := slices.IndexFunc(m.Attributes, func(a blend.Attribute) bool { return a.Name == "rest_position" }); i >= 0 {
		if a := m.Attributes[i]; a.Domain == "point" && a.Components == 3 && len(a.Values) == 3*len(out) {
			for v := range out {
				out[v] = v3{float64(a.Values[3*v]), float64(a.Values[3*v+1]), float64(a.Values[3*v+2])}
			}
			return out
		}
	}
	for v, p := range m.Positions {
		out[v] = v3{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	return out
}

// withPositions is m moved to ps.
func withPositions(m *blend.Mesh, ps []v3) *blend.Mesh {
	out := *m
	out.Positions = make([][3]float32, len(ps))
	for v, p := range ps {
		out.Positions[v] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	return &out
}

// keyed is m's positions with its shape keys mixed in at their values at the scene's frame: each relative key's offset from the key it is relative to, scaled by its value, clamped to its slider range, and at each vertex by its vertex group, muted keys left out; absolute keys by their weights at the mesh's evaluation time.
func keyed(o *blend.Object, m *blend.Mesh, state func() *blend.State) []v3 {
	out := make([]v3, len(m.Positions))
	for v, p := range m.Positions {
		out[v] = v3{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	if len(m.ShapeKeys) < 2 {
		return out
	}
	var values map[string]float64
	moved := false
	if os := state().Objects[o]; os != nil {
		values, moved = os.Keys, os.KeysMoved
	}
	var absolute []float64
	if m.AbsoluteKeys {
		absolute = m.AbsoluteWeights(m.EvalTime)
	}
	for i, k := range m.ShapeKeys[1:] {
		rel := m.ShapeKeys[0]
		w := float64(k.Value)
		if v, ok := values[k.Name]; ok {
			w = max(float64(k.SliderMin), min(float64(k.SliderMax), v))
		}
		switch {
		case m.AbsoluteKeys:
			w = 0
			if v, ok := values[k.Name]; ok && moved {
				w = v
			} else if i < len(absolute) {
				w = absolute[i]
			}
		case k.Mute:
			continue
		case k.Relative >= 0 && k.Relative < len(m.ShapeKeys):
			rel = m.ShapeKeys[k.Relative]
		}
		if w == 0 || len(k.Positions) != len(out) || len(rel.Positions) != len(out) {
			continue
		}
		mask := groupWeights(o, m, k.VertexGroup)
		for v := range out {
			s := w
			if mask != nil {
				s *= mask[v]
			}
			a, b := k.Positions[v], rel.Positions[v]
			out[v] = out[v].add(v3{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}.scale(s))
		}
	}
	return out
}

// groupWeights is each vertex's weight in o's vertex group name, 0 outside it, or nil for no group or one o lacks.
func groupWeights(o *blend.Object, m *blend.Mesh, name string) []float64 {
	g := slices.Index(o.VertexGroups, name)
	if name == "" || g < 0 {
		return nil
	}
	out := make([]float64, len(m.Positions))
	for v := range min(len(out), len(m.Weights)) {
		for _, w := range m.Weights[v] {
			if w.Group == g {
				out[v] = float64(w.Weight)
			}
		}
	}
	return out
}

// armatureDeform moves ps by o's armature modifiers, as Blender's armature modifier moves them by vertex groups: each vertex by the pose of each deforming bone that names one of its groups, weighed by its weight there over its total weight in those groups; a vertex in none stays. Envelopes, preserving volume, a modifier's own vertex group, multi-modifiers and bone constraints are errors.
func armatureDeform(o *blend.Object, m *blend.Mesh, ps []v3, state func() *blend.State) error {
	for _, md := range o.Modifiers {
		arm := md.Objects["object"]
		if md.Kind != "armature" || !md.Viewport || arm == nil || arm.Armature == nil {
			continue
		}
		flag := md.Value.Int("deformflag")
		switch {
		case flag&armatureEnvelopes != 0:
			return fmt.Errorf("the surface %s is deformed by bone envelopes, which kiln does not apply to curves on it", o.Name)
		case flag&armaturePreserveVolume != 0:
			return fmt.Errorf("the surface %s is deformed preserving volume, which kiln does not apply to curves on it", o.Name)
		case md.Value.Int("multi") != 0 || md.Value.String("defgrp_name") != "":
			return fmt.Errorf("the armature modifier %q of the surface %s is a multi-modifier or limited by a vertex group, which kiln does not apply to curves on it", md.Name, o.Name)
		case flag&armatureGroups == 0 || m.Weights == nil:
			continue
		}
		for _, pc := range arm.Value.Get("pose").List("chanbase") {
			if len(pc.List("constraints")) > 0 {
				return fmt.Errorf("the armature %s deforming the surface %s has bone constraints, which kiln does not apply to curves on it", arm.Name, o.Name)
			}
		}
		skins := boneSkins(o, arm, state)
		bone := make([]int, len(o.VertexGroups))
		for g, name := range o.VertexGroups {
			bone[g] = slices.IndexFunc(arm.Armature.Bones, func(b *blend.Bone) bool { return b.Name == name && b.Deform })
		}
		for v := range min(len(ps), len(m.Weights)) {
			var sum v3
			total := 0.0
			for _, w := range m.Weights[v] {
				if w.Group < 0 || w.Group >= len(bone) || bone[w.Group] < 0 || w.Weight <= 0 {
					continue
				}
				sum = sum.add(skins(bone[w.Group], ps[v]).scale(float64(w.Weight)))
				total += float64(w.Weight)
			}
			if total > 0 {
				ps[v] = sum.scale(1 / total)
			}
		}
	}
	return nil
}

// boneSkins moves a point p of o, in o's space, as bone i of armature object arm moves it: from the bone's rest to its pose at the scene's frame, each bone posed by its own channels under its parent's pose as it inherits it (blend.Bone.PoseMatrix), a B-Bone by the two segment ends either side of where p lies along it (blendbbone.Weights).
func boneSkins(o, arm *blend.Object, state func() *blend.State) func(i int, p v3) v3 {
	channels := arm.ShownPose()
	if arm.Anim != nil || arm.DataAnim != nil {
		if os := state().Objects[arm]; os != nil {
			channels = os.Pose
		}
	}
	bones := arm.Armature.Bones
	poses := map[*blend.Bone]blend.Mat4{}
	var pose func(b *blend.Bone) blend.Mat4
	pose = func(b *blend.Bone) blend.Mat4 {
		if p, ok := poses[b]; ok {
			return p
		}
		basis := blend.Identity()
		if t, ok := channels[b.Name]; ok {
			basis = t.Matrix()
		}
		parent := blend.Identity()
		if b.Parent != nil {
			parent = pose(b.Parent)
		}
		p := b.PoseMatrix(parent, basis)
		poses[b] = p
		return p
	}
	toArm, _ := arm.World.Inverse()
	toArm = toArm.Mul(o.World)
	fromArm, _ := toArm.Inverse()
	out := make([]blend.Mat4, len(bones))
	segs := make([][]blend.Mat4, len(bones))
	bpose := &blendbbone.Pose{Matrix: pose, Basis: func(b *blend.Bone) blend.Transform {
		if t, ok := channels[b.Name]; ok {
			return t
		}
		return blend.Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, BBone: blend.UnposedBBone()}
	}}
	for i, b := range bones {
		inv, _ := b.Rest.Inverse()
		out[i] = fromArm.Mul(pose(b)).Mul(inv).Mul(toArm)
		if b.BBone.Segments < 2 {
			continue
		}
		rest := blendbbone.Segments(arm.Armature, b, nil)
		for k, s := range blendbbone.Segments(arm.Armature, b, bpose) {
			inv, _ := b.Rest.Mul(rest[k]).Inverse()
			segs[i] = append(segs[i], fromArm.Mul(pose(b)).Mul(s).Mul(inv).Mul(toArm))
		}
	}
	return func(i int, p v3) v3 {
		if segs[i] == nil {
			return v3(out[i].Point(p))
		}
		j, wj, k, wk := blendbbone.Weights(bones[i], toArm.Point(p), 1)
		return v3(segs[i][j].Point(p)).scale(wj).add(v3(segs[i][k].Point(p)).scale(wk))
	}
}

// uvGrid buckets the surface's triangles by the cells of their UV bounds, for finding the triangles a UV lies in.
type uvGrid struct {
	uv       [][2]float32
	lo, size [2]float64
	n        int
	cells    [][]int32
}

// grid is the bucketing of the surface's triangles in its UV map name, nil when the mesh has no such map.
func (s *surfaceShape) grid(name string) *uvGrid {
	if g, ok := s.grids[name]; ok {
		return g
	}
	i := slices.IndexFunc(s.m.UVs, func(u blend.UVMap) bool { return u.Name == name })
	var g *uvGrid
	if i >= 0 && len(s.m.UVs[i].Data) == len(s.m.CornerVerts) && len(s.tris) > 0 {
		g = newUVGrid(s.m.UVs[i].Data, s.tris)
	}
	s.grids[name] = g
	return g
}

func newUVGrid(uv [][2]float32, tris [][3]int32) *uvGrid {
	bounds := func(t [3]int32) (lo, hi [2]float64) {
		lo, hi = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, c := range t {
			for a := range 2 {
				lo[a], hi[a] = min(lo[a], float64(uv[c][a])), max(hi[a], float64(uv[c][a]))
			}
		}
		return lo, hi
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		l, h := bounds(t)
		for a := range 2 {
			lo[a], hi[a] = min(lo[a], l[a]), max(hi[a], h[a])
		}
	}
	g := &uvGrid{uv: uv, lo: lo, n: max(1, int(math.Sqrt(float64(len(tris)))))}
	// A triangle goes in every cell its bounds touch, widened so that a UV the containment tolerance lets in is in one of them.
	margin := uvEpsilon * max(1, hi[0]-lo[0], hi[1]-lo[1])
	for a := range 2 {
		g.size[a] = max(hi[a]-lo[a], 1e-12) / float64(g.n)
	}
	g.cells = make([][]int32, g.n*g.n)
	for i, t := range tris {
		l, h := bounds(t)
		x0, y0 := g.cell([2]float64{l[0] - margin, l[1] - margin})
		x1, y1 := g.cell([2]float64{h[0] + margin, h[1] + margin})
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				g.cells[y*g.n+x] = append(g.cells[y*g.n+x], int32(i))
			}
		}
	}
	return g
}

// cell is the cell p lies in, clamped to the grid.
func (g *uvGrid) cell(p [2]float64) (int, int) {
	var out [2]int
	for a := range 2 {
		out[a] = min(g.n-1, max(0, int(math.Floor((p[a]-g.lo[a])/g.size[a]))))
	}
	return out[0], out[1]
}

// find is the last triangle p lies in and its barycentric weights there.
func (g *uvGrid) find(tris [][3]int32, p [2]float64) (int, [3]float64, bool) {
	x, y := g.cell(p)
	for _, i := range slices.Backward(g.cells[y*g.n+x]) {
		if w, ok := g.weights(tris[i], p); ok {
			return int(i), w, true
		}
	}
	return 0, [3]float64{}, false
}

// weights are p's barycentric weights in triangle t of the UV map, false when p lies outside it or the triangle has no area there.
func (g *uvGrid) weights(t [3]int32, p [2]float64) ([3]float64, bool) {
	at := func(c int32) [2]float64 { return [2]float64{float64(g.uv[c][0]), float64(g.uv[c][1])} }
	a, b, c := at(t[0]), at(t[1]), at(t[2])
	cross := func(u, v [2]float64) float64 { return u[0]*v[1] - u[1]*v[0] }
	sub := func(u, v [2]float64) [2]float64 { return [2]float64{u[0] - v[0], u[1] - v[1]} }
	d := cross(sub(b, a), sub(c, a))
	if math.Abs(d) < 1e-20 {
		return [3]float64{}, false
	}
	wa := cross(sub(b, p), sub(c, p)) / d
	wb := cross(sub(c, p), sub(a, p)) / d
	w := [3]float64{wa, wb, 1 - wa - wb}
	return w, min(w[0], w[1], w[2]) >= -uvEpsilon
}

// move is the rigid move of the surface's space that takes the rest frame at uv to the deformed one, false when uv lies in no triangle or a frame there has no direction.
func (s *surfaceShape) move(g *uvGrid, uv [2]float64) (func(p [3]float64) [3]float64, bool) {
	i, w, ok := g.find(s.tris, uv)
	if !ok {
		return nil, false
	}
	t := s.tris[i]
	rest, ok0 := s.frame(t, w, s.rest, s.restN)
	now, ok1 := s.frame(t, w, s.now, s.nowN)
	if !ok0 || !ok1 {
		return nil, false
	}
	return func(p [3]float64) [3]float64 {
		d := v3(p).sub(rest.at)
		l := v3{rest.t.dot(d), rest.b.dot(d), rest.n.dot(d)}
		return now.at.add(now.t.scale(l[0])).add(now.b.scale(l[1])).add(now.n.scale(l[2]))
	}, true
}

// surfaceFrame is a point on the surface with its tangent, bitangent and normal.
type surfaceFrame struct{ at, t, b, n v3 }

// frame is the frame at weights w in triangle t of the mesh at ps with corner normals cn: the point the weights mix, the normal they mix from the corners' normals, and the tangent along the triangle's first edge made square to the normal.
func (s *surfaceShape) frame(t [3]int32, w [3]float64, ps []v3, cn [][3]float32) (surfaceFrame, bool) {
	var f surfaceFrame
	for k, c := range t {
		f.at = f.at.add(ps[s.m.CornerVerts[c]].scale(w[k]))
		n := cn[c]
		f.n = f.n.add(v3{float64(n[0]), float64(n[1]), float64(n[2])}.scale(w[k]))
	}
	if f.n.length() == 0 {
		return f, false
	}
	f.n = f.n.normalized()
	e := ps[s.m.CornerVerts[t[1]]].sub(ps[s.m.CornerVerts[t[0]]])
	e = e.sub(f.n.scale(f.n.dot(e)))
	if e.length() == 0 {
		return f, false
	}
	f.t = e.normalized()
	f.b = f.n.cross(f.t)
	return f, true
}
