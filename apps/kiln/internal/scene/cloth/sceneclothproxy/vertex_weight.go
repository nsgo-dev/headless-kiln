package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type vwPart struct {
	d     *scenemodel.Drawable
	pi    int
	wpos  []math3d.Vec3
	wnorm []math3d.Vec3  // the part's world normals for slope groups, nil to weld normals by position
	joint map[string]int // the part's skin joint index by node name, nil when unskinned
}

// read returns c's value and membership for every vertex of part vp.
func (vp *vwPart) Read(c scenevertex.VwChannel, groups map[string]scenecore5.MaskSpec, bounds math3d.AABB) ([]float64, []bool, error) {
	p := &vp.d.Parts[vp.pi]
	n := len(p.Mesh.Positions)
	vals := make([]float64, n)
	mem := make([]bool, n)
	switch c.Kind {
	case scenevertex.VwJoint:
		j, ok := vp.joint[c.Name]
		if !ok {
			return vals, mem, nil
		}
		for v := range n {
			vals[v] = scenevertex.VwSkinWeight(p.Skin, v, j)
			mem[v] = vals[v] > 0
		}
	case scenevertex.VwColor:
		cols, ok := scenemesh.ReadPartLinearColors(p, &p.Mesh)
		for v := range n {
			mem[v] = true
			vals[v] = 1
			if !ok {
				continue
			}
			col := cols[v]
			vals[v] = float64([4]float32{col.X, col.Y, col.Z, col.W}[c.Comp])
		}
	case scenevertex.VwGroup:
		ms, ok := groups[c.Name]
		if !ok {
			return nil, nil, fmt.Errorf("unknown vertex group %q", c.Name)
		}
		w, err := EvaluateVertexMask(render3d.Mesh{Positions: vp.wpos, Normals: vp.wnorm, Indices: p.Mesh.Indices}, bounds, ms)
		if err != nil {
			return nil, nil, fmt.Errorf("vertex group %s: %w", c.Name, err)
		}
		copy(vals, w)
		for v := range mem {
			mem[v] = true
		}
	}
	return vals, mem, nil
}

// ApplyVertexWeights runs one of Blender's vertex weight modifiers on the visible parts of b, as kiln vweight does. groups holds the procedural vertex groups group: channels read. A rewritten skin vertex keeps the new weight of the modified joint, scales its other influences to fill the rest, and is packed to at most MaxInfluences joints summing to 1; a vertex left with no weight keeps its old influences.
func ApplyVertexWeights(b *scenemodel.Built, spec scenevertex.VWeightSpec, groups map[string]scenecore5.MaskSpec) (scenevertex.VWeightReport, error) {
	mm := &scenemesh.MeshMutator{Next: 1}
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
			}
		}
	}
	return applyVertexWeights(b, spec, groups, mm)
}

func applyVertexWeights(b *scenemodel.Built, spec scenevertex.VWeightSpec, groups map[string]scenecore5.MaskSpec, mm *scenemesh.MeshMutator) (scenevertex.VWeightReport, error) {
	rep := scenevertex.VWeightReport{Op: scenevertex.VWeightOp(strings.ToLower(strings.TrimSpace(string(spec.Op)))), Group: strings.TrimSpace(spec.Group)}
	if b == nil {
		return rep, errors.New("scene is not built")
	}
	r, err := spec.Resolve()
	if err != nil {
		return rep, err
	}
	for _, name := range spec.GroupNames() {
		if _, ok := groups[name]; !ok {
			return rep, fmt.Errorf("unknown vertex group %q", name)
		}
	}
	bounds, _ := scenemesh.RestWorldBounds(b)

	// The proximity target and its geometry, whose own drawables the modifier leaves alone.
	var targetNode *scene3d.Node
	targetDraws := map[*scenemodel.Drawable]bool{}
	if r.Op == scenevertex.VWeightProximity {
		if targetNode = scenevertex.VwFindNode(b, r.Node); targetNode == nil {
			return rep, fmt.Errorf("no node named %q", r.Node)
		}
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil && scenevertex.VwUnder(d.Node, targetNode) {
				targetDraws[d] = true
			}
		}
	}

	// Rest world positions of every visible part, taken before any skin weight changes.
	wpos := map[*scenemodel.Part][]math3d.Vec3{}
	scenemesh.ForEachRestWorldVertex(b, func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, _ math3d.Mat4) {
		p := &d.Parts[part]
		if wpos[p] == nil {
			wpos[p] = make([]math3d.Vec3, len(p.Mesh.Positions))
		}
		wpos[p][vertex] = wp
	})

	var dist *vwDistance
	if r.Op == scenevertex.VWeightProximity {
		dist = newVWDistance(b, r, targetNode, targetDraws, wpos)
	}

	joints := map[*scenemodel.Skin]map[string]int{}
	var parts []*vwPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || targetDraws[d] {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			vp := &vwPart{d: d, pi: pi, wpos: wpos[p]}
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				if joints[d.Skin] == nil {
					joints[d.Skin] = scenevertex.VwJointIndex(d.Skin)
				}
				vp.joint = joints[d.Skin]
			}
			if r.Target.Kind == scenevertex.VwJoint {
				if _, ok := vp.joint[r.Target.Name]; !ok {
					continue
				}
			}
			parts = append(parts, vp)
		}
	}
	if len(parts) == 0 {
		if r.Target.Kind == scenevertex.VwJoint {
			return rep, fmt.Errorf("no visible skinned part has a joint named %q", r.Target.Name)
		}
		return rep, errors.New("no visible part has vertices")
	}

	// Compute the original and new weight and the selection of every vertex, as Blender's modifiers do before writing back.
	type partWeights struct {
		org, cur, neu []float64
		member, sel   []bool
	}
	pw := make([]partWeights, len(parts))
	idx := 0
	for i, vp := range parts {
		a, inA, err := vp.Read(r.Target, groups, bounds)
		if err != nil {
			return rep, err
		}
		n := len(a)
		w := partWeights{org: make([]float64, n), cur: a, neu: make([]float64, n), member: inA, sel: make([]bool, n)}
		var bv []float64
		var inB []bool
		if r.Op == scenevertex.VWeightMix && r.B.Set() {
			if bv, inB, err = vp.Read(r.B, groups, bounds); err != nil {
				return rep, err
			}
		}
		var mv []float64
		var inM []bool
		if r.Mask.Set() {
			if mv, inM, err = vp.Read(r.Mask, groups, bounds); err != nil {
				return rep, err
			}
		}
		var d []float64
		if r.Op == scenevertex.VWeightProximity {
			d = dist.Of(vp)
		}
		for v := range n {
			switch r.Op {
			case scenevertex.VWeightEdit:
				w.org[v] = r.DefA
				if inA[v] {
					w.org[v] = a[v]
				}
				w.sel[v] = true
				w.neu[v] = scenevertex.VwFalloff(r.Falloff, r.Curve, r.Invert, w.org[v], scenevertex.VwRandom(r.Seed, idx))
			case scenevertex.VWeightMix:
				wa, wb := r.DefA, r.DefB
				if inA[v] {
					wa = a[v]
				}
				hasB := false
				if inB != nil && inB[v] {
					wb, hasB = bv[v], true
				}
				w.org[v] = wa
				w.sel[v] = scenevertex.VwSelected(r.MixSet, inA[v], hasB)
				w.neu[v] = scenevertex.VwMix(r.MixMode, wa, wb)
			case scenevertex.VWeightProximity:
				w.org[v] = a[v]
				w.sel[v] = inA[v]
				w.neu[v] = scenevertex.VwFalloff(r.Falloff, r.Curve, r.Invert, scenevertex.VwDistanceWeight(d[v], r.MinD, r.MaxD), scenevertex.VwRandom(r.Seed, idx))
			}
			idx++
			f := r.MaskFactor
			if inM != nil {
				if !inM[v] {
					f = 0
				} else {
					f *= mv[v]
				}
			}
			w.neu[v] = w.org[v]*(1-f) + w.neu[v]*f
		}
		pw[i] = w
		rep.Parts++
		rep.Vertices += n
	}

	if r.Normalize {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, w := range pw {
			for v, s := range w.sel {
				if s {
					lo, hi = min(lo, w.neu[v]), max(hi, w.neu[v])
				}
			}
		}
		scale := 1.0
		if hi-lo > 1.1920929e-07 {
			scale = 1 / (hi - lo)
		} else {
			lo = 0
		}
		for _, w := range pw {
			for v, s := range w.sel {
				if s {
					w.neu[v] = (w.neu[v] - lo) * scale
				}
			}
		}
	}

	// Write back: members take the new weight or leave when it falls below the remove threshold; others join when it reaches the add threshold (mix always adds what it selects).
	doAdd, addThr := r.DoAdd, r.AddThr
	if r.Op == scenevertex.VWeightMix {
		doAdd, addThr = true, math.Inf(-1)
	}
	for i, vp := range parts {
		w := pw[i]
		n := len(w.cur)
		final := make([]float64, n)
		keep := make([]bool, n)
		dirty := make([]bool, n)
		for v := range n {
			if !w.sel[v] {
				final[v], keep[v] = w.cur[v], w.member[v]
				continue
			}
			rep.Affected++
			nw := scenecore1.Clamp01(w.neu[v])
			switch {
			case w.member[v] && r.DoRem && nw < r.RemThr:
				keep[v], dirty[v] = false, true
				rep.Removed++
			case w.member[v]:
				final[v], keep[v] = nw, true
				dirty[v] = nw != w.cur[v]
			case doAdd && nw >= addThr && nw > 0:
				final[v], keep[v], dirty[v] = nw, true, true
				rep.Added++
			default:
				final[v] = w.cur[v]
			}
		}
		changed, err := vp.write(r, final, keep, dirty, mm, &rep)
		if err != nil {
			return rep, err
		}
		rep.Changed += changed
	}

	// Statistics over the members afterwards, read back from what was stored.
	rep.MinWeight, rep.MaxWeight = math.Inf(1), math.Inf(-1)
	var sum float64
	for _, vp := range parts {
		vals, mem, err := vp.Read(r.Target, groups, bounds)
		if err != nil {
			return rep, err
		}
		for v, m := range mem {
			if !m {
				continue
			}
			rep.Members++
			sum += vals[v]
			rep.MinWeight, rep.MaxWeight = min(rep.MinWeight, vals[v]), max(rep.MaxWeight, vals[v])
		}
	}
	if rep.Members == 0 {
		rep.MinWeight, rep.MaxWeight = 0, 0
	} else {
		rep.MeanWeight = sum / float64(rep.Members)
	}
	return rep, nil
}

// write stores the final weights of part vp's dirty vertices in its skin or COLOR_0 and returns how many vertices changed.
func (vp *vwPart) write(r scenevertex.VwResolved, final []float64, keep, dirty []bool, mm *scenemesh.MeshMutator, rep *scenevertex.VWeightReport) (int, error) {
	p := &vp.d.Parts[vp.pi]
	n := len(final)
	changed := 0
	switch r.Target.Kind {
	case scenevertex.VwColor:
		cols, had := scenemesh.ReadPartLinearColors(p, &p.Mesh)
		dst := make([]math3d.Vec4, n)
		if had {
			copy(dst, cols)
		} else {
			for v := range dst {
				dst[v] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			}
		}
		for v := range n {
			if !dirty[v] {
				continue
			}
			val := float32(0)
			if keep[v] {
				val = float32(final[v])
			}
			c := [4]float32{dst[v].X, dst[v].Y, dst[v].Z, dst[v].W}
			if c[r.Target.Comp] != val {
				changed++
			}
			c[r.Target.Comp] = val
			dst[v] = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
		}
		if changed == 0 {
			return 0, nil
		}
		m := p.Mesh
		if len(m.LinearColors) == n {
			m.LinearColors = append([]math3d.Vec4(nil), dst...)
		}
		if len(m.Colors) == n {
			m.Colors = append(m.Colors[:0:0], m.Colors...)
			for v, c := range dst {
				m.Colors[v] = scenemesh.PackLinearColor(c)
			}
		}
		return changed, mm.Set(vp.d, vp.pi, m, dst, p.Skin, "vweight")

	case scenevertex.VwJoint:
		j := uint16(vp.joint[r.Target.Name])
		old := p.Skin
		sk := &scenemodel.PartSkin{Joints: append([][4]uint16(nil), old.Joints...), Weights: append([]math3d.Vec4(nil), old.Weights...)}
		for v := range n {
			if !dirty[v] {
				continue
			}
			// Keep the new weight of joint j and scale the other influences to fill the rest, so the vertex still sums to 1.
			var others []scenecore3.JointWeight
			var rest float64
			for _, e := range scenecore6.UnpackInfluences(old.Joints[v], old.Weights[v]) {
				if e.Joint != j {
					others = append(others, e)
					rest += e.Weight
				}
			}
			nw := 0.0
			if keep[v] {
				nw = final[v]
			}
			switch {
			case nw <= 0 && rest <= 0:
				// Nothing would be left to bind the vertex: keep its old influences.
				continue
			case rest <= 0 || nw >= 1:
				others, nw = nil, 1
			default:
				for k := range others {
					others[k].Weight *= (1 - nw) / rest
				}
			}
			if nw > 0 {
				others = append(others, scenecore3.JointWeight{Joint: j, Weight: nw})
			}
			if len(others) > r.MaxInfl {
				rep.Pruned++
			}
			var infl int
			sk.Joints[v], sk.Weights[v], infl = scenecore7.PackInfluences(others, r.MaxInfl, scenelod.FallbackJointFor(old.Joints[v], len(vp.d.Skin.Joints)))
			if sk.Joints[v] != old.Joints[v] || sk.Weights[v] != old.Weights[v] {
				changed++
			}
			rep.SkinVertices++
			rep.MaxInfluences = max(rep.MaxInfluences, infl)
			sw := sk.Weights[v]
			rep.MaxWeightSumError = max(rep.MaxWeightSumError, math.Abs(float64(sw.X)+float64(sw.Y)+float64(sw.Z)+float64(sw.W)-1))
		}
		if changed == 0 {
			return 0, nil
		}
		return changed, mm.Set(vp.d, vp.pi, p.Mesh, p.VertexColors, sk, "vweight")
	}
	return 0, nil
}

// vwDistance measures the proximity modifier's distance from a vertex to the target: its origin, or the nearest of its vertices, edges and faces at rest. A target without geometry falls back to its origin, as Blender's does.
type vwDistance struct {
	origin math3d.Vec3
	geom   bool
	near   [3]bool
	verts  [][3]float64
	edges  [][2][3]float64
	faces  *scenecore7.SurfaceBVH
}

func newVWDistance(b *scenemodel.Built, r scenevertex.VwResolved, target *scene3d.Node, draws map[*scenemodel.Drawable]bool, wpos map[*scenemodel.Part][]math3d.Vec3) *vwDistance {
	dd := &vwDistance{origin: target.WorldMatrix().TransformPoint(math3d.Vec3{}), near: r.Nearest}
	if r.Mode != scenevertex.VWeightGeometry {
		return dd
	}
	var tris [][3][3]float64
	for _, d := range b.Drawables {
		if !draws[d] || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			wp := wpos[p]
			if len(wp) == 0 {
				continue
			}
			at := func(i int) [3]float64 { return [3]float64{float64(wp[i].X), float64(wp[i].Y), float64(wp[i].Z)} }
			if r.Nearest[0] {
				for i := range wp {
					dd.verts = append(dd.verts, at(i))
				}
			}
			type edge struct {
				A, B int `json:"-" yaml:"-" xml:"-"`
			}
			seenEdge := map[edge]bool{}
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				if r.Nearest[2] {
					tris = append(tris, [3][3]float64{at(i0), at(i1), at(i2)})
				}
				if !r.Nearest[1] {
					return
				}
				for _, e := range [3]edge{{i0, i1}, {i1, i2}, {i2, i0}} {
					if e.A > e.B {
						e.A, e.B = e.B, e.A
					}
					if !seenEdge[e] {
						seenEdge[e] = true
						dd.edges = append(dd.edges, [2][3]float64{at(e.A), at(e.B)})
					}
				}
			})
		}
	}
	if len(tris) > 0 {
		dd.faces = scenecore8.NewSurfaceBVH(tris)
	}
	dd.geom = len(dd.verts) > 0 || len(dd.edges) > 0 || dd.faces != nil
	return dd
}

func (dd *vwDistance) Of(vp *vwPart) []float64 {
	out := make([]float64, len(vp.wpos))
	for v, wp := range vp.wpos {
		p := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
		if !dd.geom {
			o := [3]float64{float64(dd.origin.X), float64(dd.origin.Y), float64(dd.origin.Z)}
			d := scenecore3.Sub3(p, o)
			out[v] = math.Sqrt(scenecore3.Dot3(d, d))
			continue
		}
		best := math.Inf(1)
		for _, q := range dd.verts {
			d := scenecore3.Sub3(p, q)
			best = min(best, scenecore3.Dot3(d, d))
		}
		best = math.Sqrt(best)
		for _, e := range dd.edges {
			best = min(best, scenesculpt.PointSegmentDist(p, e[0], e[1]))
		}
		if dd.faces != nil {
			if _, d := dd.faces.Closest(p, nil); d < best {
				best = d
			}
		}
		out[v] = best
	}
	return out
}

// VertexChannelWeights reads a joint:<name> or color:r|g|b|a channel, as kiln vweight names them, for every visible part of b with vertices: a joint's summed skin weight (0 on vertices and parts it does not influence) or a linear COLOR_0 component (1 on parts without vertex colors). Commands that scale their effect per vertex, such as kiln normaledit -vgroup, read their weights through it.
func VertexChannelWeights(b *scenemodel.Built, channel string) (map[*scenemodel.Part][]float64, error) {
	if b == nil {
		return nil, errors.New("scene is not built")
	}
	c, err := scenevertex.ParseVWeightChannel(channel)
	if err != nil {
		return nil, err
	}
	if c.Kind == scenevertex.VwGroup {
		return nil, fmt.Errorf("channel %q must be joint:<name> or color:r|g|b|a", channel)
	}
	out := map[*scenemodel.Part][]float64{}
	joints := map[*scenemodel.Skin]map[string]int{}
	found := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			vp := &vwPart{d: d, pi: pi}
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				if joints[d.Skin] == nil {
					joints[d.Skin] = scenevertex.VwJointIndex(d.Skin)
				}
				vp.joint = joints[d.Skin]
			}
			if _, ok := vp.joint[c.Name]; ok || c.Kind != scenevertex.VwJoint {
				found = true
			}
			vals, _, err := vp.Read(c, nil, math3d.AABB{})
			if err != nil {
				return nil, err
			}
			out[p] = vals
		}
	}
	if !found && c.Kind == scenevertex.VwJoint {
		return nil, fmt.Errorf("no visible skinned part has a joint named %q", c.Name)
	}
	return out, nil
}
