package blendmod

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendbbone"
)

// The lattice interpolations.
const (
	latLinear     = 0
	latCardinal   = 1
	latBSpline    = 2
	latCatmullRom = 3
)

// Lattice is the Lattice modifier: in the lattice object's space each vertex moves by the lattice points' offsets from their places on the undeformed grid, blended per axis over the four grid points around it by the lattice's interpolation (linear, cardinal, B-spline or Catmull-Rom) with indices past the grid's ends held at its last point, by strength times its vertex group weight. The lattice points are where the lattice object's own modifiers move them (latticePoints). A modifier without a lattice object moves nothing. An object parented to a lattice with the Lattice parent type is deformed as by a Lattice modifier at full strength ahead of its stack (blend.LatticeParentModifier).
//
// The lattice's Outside setting changes nothing here: Blender recomputes the inner points from the outer ones only when the setting is turned on or the lattice is edited, and deforms by the points the file keeps, as observed by editing inner points with the setting on.
func Lattice(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	lat := md.Objects["object"]
	if lat == nil || lat.Type != "lattice" {
		return m, nil
	}
	lt := lat.Value.Get("data")
	if !lt.Valid() {
		return m, nil
	}
	if g := lt.String("vgroup"); g != "" {
		return nil, fmt.Errorf("the lattice's own vertex group %q is not evaluated", g)
	}
	if lt.Ptr("key") != 0 {
		return nil, errors.New("the lattice's shape keys are not evaluated")
	}
	n := [3]int{int(lt.Int("pntsu")), int(lt.Int("pntsv")), int(lt.Int("pntsw"))}
	kinds := [3]int64{lt.Int("typeu"), lt.Int("typev"), lt.Int("typew")}
	start := [3]float64{lt.Float("fu"), lt.Float("fv"), lt.Float("fw")}
	step := [3]float64{lt.Float("du"), lt.Float("dv"), lt.Float("dw")}
	points, err := latticePoints(lat, lt, n[0]*n[1]*n[2], md)
	if err != nil {
		return nil, err
	}
	if n[0] < 1 || n[1] < 1 || n[2] < 1 || len(points) < n[0]*n[1]*n[2] {
		return m, nil
	}
	for _, k := range kinds {
		if k < latLinear || k > latCatmullRom {
			return nil, fmt.Errorf("lattice interpolation %d is not evaluated", k)
		}
	}
	// offset holds each lattice point's move from its place on the grid.
	offset := make([][3]float64, n[0]*n[1]*n[2])
	for w := range n[2] {
		for u := range n[1] {
			for i := range n[0] {
				idx := (w*n[1]+u)*n[0] + i
				vec := points[idx]
				grid := [3]int{i, u, w}
				for a := range 3 {
					rest := start[a]
					if n[a] > 1 {
						rest += float64(grid[a]) * step[a]
					}
					offset[idx][a] = float64(vec[a]) - rest
				}
			}
		}
	}
	to, from := localTo(o, lat)
	// The modifier a lattice parent adds (blend.LatticeParentModifier) has no settings of its own: full strength on every vertex.
	strength, weights := 1.0, []float64(nil)
	if v.Valid() {
		strength = v.Float("strength")
		weights = groupWeights(o, m, v.String("name"), v.Int("flag")&1 != 0)
	}
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		w := strength * weightAt(weights, vi)
		if w == 0 {
			return p
		}
		q := to.Point(p)
		var spans [3][4]latticeTap
		for a := range 3 {
			spans[a] = taps(kinds[a], n[a], q[a], start[a], step[a])
		}
		var d [3]float64
		for _, tw := range spans[2] {
			for _, tv := range spans[1] {
				for _, tu := range spans[0] {
					f := tu.w * tv.w * tw.w
					if f == 0 {
						continue
					}
					off := offset[(tw.i*n[1]+tv.i)*n[0]+tu.i]
					for a := range 3 {
						d[a] += f * off[a]
					}
				}
			}
		}
		return lerp3(p, from.Point([3]float64{q[0] + d[0], q[1] + d[1], q[2] + d[2]}), w)
	}), nil
}

// latticeTap is one grid point an axis blends and its weight.
type latticeTap struct {
	i int
	w float64
}

// taps returns the four grid points along one axis around coordinate x and their weights, indices clamped to the grid.
func taps(kind int64, n int, x, start, step float64) [4]latticeTap {
	var out [4]latticeTap
	if n == 1 || step == 0 {
		out[1] = latticeTap{0, 1}
		return out
	}
	f := (x - start) / step
	base := math.Floor(f)
	w := splineWeights(kind, f-base)
	for k := range 4 {
		i := int(base) - 1 + k
		out[k] = latticeTap{min(max(i, 0), n-1), w[k]}
	}
	return out
}

// splineWeights are the weights of the four grid points around a coordinate t of the way from the second to the third.
func splineWeights(kind int64, t float64) [4]float64 {
	t2, t3 := t*t, t*t*t
	switch kind {
	case latLinear:
		return [4]float64{0, 1 - t, t, 0}
	case latBSpline:
		return [4]float64{(1 - t) * (1 - t) * (1 - t) / 6, (3*t3 - 6*t2 + 4) / 6, (-3*t3 + 3*t2 + 3*t + 1) / 6, t3 / 6}
	}
	// A cardinal spline of tension c: Catmull-Rom's is 0.5, Blender's cardinal 0.71.
	c := 0.71
	if kind == latCatmullRom {
		c = 0.5
	}
	return [4]float64{-c*t3 + 2*c*t2 - c*t, (2-c)*t3 + (c-3)*t2 + 1, (c-2)*t3 + (3-2*c)*t2 + c*t, c*t3 - c*t2}
}

// pointModifiers are the evaluators EvalPoints runs. They are set in init, as Modifiers holds Lattice.
var pointModifiers map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error)

func init() {
	pointModifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){"armature": ArmaturePoints}
	for k, f := range Modifiers {
		pointModifiers[k] = f
	}
}

// latticePoints returns the n points of lattice data lt, in its object's space, after the lattice object lat's own modifiers on in the viewport, in stack order, as Blender evaluates the lattice before the Lattice modifier by reads it: each modifier is given a copy of lat whose mesh holds the points, with no faces, and their weights in the lattice's vertex groups. A modifier kiln does not evaluate on a lattice is an error naming it.
func latticePoints(lat *blend.Object, lt blend.Value, n int, by blend.Modifier) ([][3]float32, error) {
	pm := &blend.Mesh{Name: lt.IDName(), Value: lt}
	for _, p := range lt.Elems("def") {
		if len(pm.Positions) == n {
			break
		}
		vec := p.Floats("vec")
		if len(vec) < 3 {
			return nil, errors.New("a lattice point has no position")
		}
		pm.Positions = append(pm.Positions, [3]float32{float32(vec[0]), float32(vec[1]), float32(vec[2])})
	}
	if !slices.ContainsFunc(lat.Modifiers, func(md blend.Modifier) bool { return md.Viewport }) {
		return pm.Positions, nil
	}
	on := *lat
	on.Mesh = pm
	for _, g := range lt.List("vertex_group_names") {
		pm.VertexGroups = append(pm.VertexGroups, g.String("name"))
	}
	if len(pm.VertexGroups) > 0 {
		on.VertexGroups = pm.VertexGroups
	}
	if dverts := lt.Elems("dvert"); len(dverts) == len(pm.Positions) {
		pm.Weights = make([][]blend.Weight, len(dverts))
		for i, dv := range dverts {
			for _, w := range dv.Elems("dw") {
				pm.Weights[i] = append(pm.Weights[i], blend.Weight{Group: int(w.Int("def_nr")), Weight: float32(w.Float("weight"))})
			}
		}
	}
	m := pm
	for _, md := range lat.Modifiers {
		if !md.Viewport {
			continue
		}
		if by.Scene != nil {
			md.Scene = by.Scene
		}
		md.Points = by.Points
		out, err := EvalPoints(&on, m, md)
		if err != nil {
			return nil, fmt.Errorf("the lattice %s's %s modifier %q: %w", lat.Name, md.Kind, md.Name, err)
		}
		m = out
	}
	return m.Positions, nil
}

// The Armature modifier's deform flags (ArmatureModifierData.deformflag).
const (
	armatureGroups         = 1 << 0
	armatureEnvelopes      = 1 << 1
	armaturePreserveVolume = 1 << 2
	armatureInvertGroup    = 1 << 4
)

// ArmaturePoints is the Armature modifier on points that have no skin to stand for it, a lattice's or a curve's control points: every point moves by the weighted mean of how the deforming bones that hold it have moved from rest to the pose of blend.Object.PoseMat (each bone's pose matrix after the inverse of its rest one, in the armature's space), its weights normalised, a point no bone holds staying put. With vertex groups on the bones a point is weighted to hold it, each times its envelope where the bone multiplies them; with bone envelopes on, a point in no deforming bone's group is held by the bones' envelopes. A curve has no vertex groups, so only envelopes move it. Then the modifier's own vertex group blends the point back by its weight. Preserving volume is an error.
func ArmaturePoints(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	return ArmatureDeform(o, m, md, nil)
}

// ArmatureDeform is ArmaturePoints that, when basis gives the pose basis of each bone of the modifier's armature, moves what a B-Bone holds by the two segment ends either side of it (blendbbone.Weights) rather than as a straight bone.
func ArmatureDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier, basis func(b *blend.Bone) blend.Transform) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("deformflag")
	groups, envelopes := flag&armatureGroups != 0 && m.Weights != nil, flag&armatureEnvelopes != 0
	arm := md.Objects["object"]
	if arm == nil || arm.Armature == nil || (!groups && !envelopes) {
		return m, nil
	}
	if flag&armaturePreserveVolume != 0 {
		return nil, errors.New("preserving volume is not evaluated")
	}
	inv, ok := o.World.Inverse()
	if !ok {
		return nil, errors.New("the object's transform cannot be inverted")
	}
	armInv, ok := arm.World.Inverse()
	if !ok {
		return nil, errors.New("the armature's transform cannot be inverted")
	}
	toArmature := armInv.Mul(o.World)
	// moves holds how each deforming bone that can hold a point moves points in the object's space, byGroup those that name a vertex group.
	type move struct {
		b *blend.Bone
		m blend.Mat4
		// ends holds the moves of a B-Bone's segment ends.
		ends []blend.Mat4
	}
	pose := &blendbbone.Pose{Basis: basis, Matrix: func(b *blend.Bone) blend.Mat4 {
		p, _ := arm.PoseMat(b.Name)
		return p
	}}
	var moves []move
	byGroup := map[int]move{}
	for _, b := range arm.Armature.Bones {
		g := slices.Index(o.VertexGroups, b.Name)
		if !b.Deform || (g < 0 && !envelopes) {
			continue
		}
		p, ok := arm.PoseMat(b.Name)
		if !ok {
			return nil, fmt.Errorf("the bone %q is not in %s's pose", b.Name, arm.Name)
		}
		rest, ok := b.Rest.Inverse()
		if !ok {
			return nil, fmt.Errorf("the rest transform of bone %q cannot be inverted", b.Name)
		}
		mv := move{b: b, m: inv.Mul(arm.World).Mul(p).Mul(rest).Mul(toArmature)}
		if basis != nil && b.BBone.Segments > 1 {
			atRest := blendbbone.Segments(arm.Armature, b, nil)
			for i, s := range blendbbone.Segments(arm.Armature, b, pose) {
				rest, ok := b.Rest.Mul(atRest[i]).Inverse()
				if !ok {
					return nil, fmt.Errorf("the rest transform of bone %q's segments cannot be inverted", b.Name)
				}
				mv.ends = append(mv.ends, inv.Mul(arm.World).Mul(p).Mul(s).Mul(rest).Mul(toArmature))
			}
		}
		moves = append(moves, mv)
		if g >= 0 && groups {
			byGroup[g] = mv
		}
	}
	mask := groupWeights(o, m, v.String("defgrp_name"), flag&armatureInvertGroup != 0)
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		var sum [3]float64
		total := 0.0
		at := toArmature.Point(p)
		by := func(m blend.Mat4, w float64) {
			q := m.Point(p)
			for k := range 3 {
				sum[k] += w * q[k]
			}
			total += w
		}
		add := func(mv move, w float64) {
			if mv.ends == nil {
				by(mv.m, w)
				return
			}
			i, wi, j, wj := blendbbone.Weights(mv.b, at, w)
			by(mv.ends[i], wi)
			by(mv.ends[j], wj)
		}
		grouped := false
		if groups && vi < len(m.Weights) {
			for _, w := range m.Weights[vi] {
				mv, ok := byGroup[w.Group]
				if !ok || w.Weight <= 0 {
					continue
				}
				grouped = true
				f := float64(w.Weight)
				if envelopes && mv.b.Envelope.Multiply {
					f *= mv.b.EnvelopeFalloff(at)
				}
				add(mv, f)
			}
		}
		if envelopes && !grouped {
			for _, mv := range moves {
				add(mv, mv.b.Envelope.Weight*mv.b.EnvelopeFalloff(at))
			}
		}
		if total <= 0 {
			return p
		}
		return lerp3(p, [3]float64{sum[0] / total, sum[1] / total, sum[2] / total}, weightAt(mask, vi))
	}), nil
}
