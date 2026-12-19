package scenemesh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// morphCapture is a drawable's morph targets as the deltas of each part, read back so a modifier that changes the parts' vertices can carry them onto the new ones.
type MorphCapture struct {
	Weights []float32   `json:"-" yaml:"-" xml:"-"`
	Parts   []morphPart `json:"-" yaml:"-" xml:"-"`
}

// morphPart is one part's mesh when its targets were read and the targets' deltas on it.
type morphPart struct {
	mesh    render3d.Mesh
	Targets []scenemodel.MorphTarget `json:"-" yaml:"-" xml:"-"`
}

// captureMorphs reads back d's morph targets through Drawable.MorphTargets, nil when d has none or a part's targets no longer match its vertices, as after a modifier that dropped them.
func CaptureMorphs(d *scenemodel.Drawable) *MorphCapture {
	names := d.MorphTargetNames()
	if len(names) == 0 {
		return nil
	}
	c := &MorphCapture{Weights: d.MorphWeights(), Parts: make([]morphPart, len(d.Parts))}
	for pi := range d.Parts {
		base := d.Parts[pi].Mesh
		n := len(base.Positions)
		targets := d.MorphTargets(pi)
		if n == 0 || len(targets) != len(names) {
			return nil
		}
		for _, t := range targets {
			if len(t.Positions) != n || (t.Normals != nil && len(t.Normals) != n) {
				return nil
			}
		}
		c.Parts[pi] = morphPart{mesh: scenecore2.CloneMesh(base), Targets: targets}
	}
	return c
}

// transferMorphs gives every part of d, whose vertices a modifier replaced since c was captured, c's targets carried onto the new vertices: each takes the deltas of the closest point of the part's captured surface, interpolated across that triangle. It restores d's weights and returns the capture of the new targets.
func transferMorphs(d *scenemodel.Drawable, c *MorphCapture) (*MorphCapture, error) {
	out := &MorphCapture{Weights: c.Weights, Parts: make([]morphPart, len(d.Parts))}
	for pi := range d.Parts {
		src := c.Parts[pi]
		targets := transferPartMorph(src.mesh, src.Targets, d.Parts[pi].Mesh)
		if err := d.SetMorphTargets(pi, targets); err != nil {
			return nil, err
		}
		out.Parts[pi] = morphPart{mesh: scenecore2.CloneMesh(d.Parts[pi].Mesh), Targets: targets}
	}
	return out, d.SetMorphWeights(c.Weights)
}

// morphCarrier keeps the morph targets of b's visible drawables across the steps of ApplyMeshModifiers: it reads them back before the first step and carries them onto each drawable whose parts a step replaced.
type morphCarrier struct {
	order []*scenemodel.Drawable
	caps  map[*scenemodel.Drawable]*MorphCapture
	ids   map[*scenemodel.Drawable][]uint32
}

func NewMorphCarrier(b *scenemodel.Built) *morphCarrier {
	mc := &morphCarrier{caps: map[*scenemodel.Drawable]*MorphCapture{}, ids: map[*scenemodel.Drawable][]uint32{}}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || len(d.MorphTargetNames()) == 0 {
			continue
		}
		// Targets that no longer fit their vertices stay as they are, for the export to report.
		if c := CaptureMorphs(d); c != nil {
			mc.order = append(mc.order, d)
			mc.Set(d, c)
		}
	}
	return mc
}

func (mc *morphCarrier) Set(d *scenemodel.Drawable, c *MorphCapture) {
	mc.caps[d] = c
	ids := make([]uint32, len(d.Parts))
	for pi := range d.Parts {
		ids[pi] = d.Parts[pi].MeshID
	}
	mc.ids[d] = ids
}

// changed reports whether a step replaced any of d's parts since its targets were captured.
func (mc *morphCarrier) changed(d *scenemodel.Drawable) bool {
	ids := mc.ids[d]
	if len(ids) != len(d.Parts) {
		return true
	}
	for pi := range d.Parts {
		if d.Parts[pi].MeshID != ids[pi] {
			return true
		}
	}
	return false
}

// transfer carries the targets onto the new vertices of every changed drawable by closest point, which suits steps that keep the surface where it was: subdivision, decimation and unwrapping.
func (mc *morphCarrier) Transfer() error {
	for _, d := range mc.order {
		if !mc.changed(d) {
			continue
		}
		c, err := transferMorphs(d, mc.caps[d])
		if err != nil {
			return fmt.Errorf("%s morph targets: %w", d.Object, err)
		}
		mc.Set(d, c)
	}
	return nil
}

// restFrames returns, for every vertex of every captured drawable, the linear part of the matrix that takes it to its rest world position.
func (mc *morphCarrier) RestFrames() map[*scenemodel.Drawable][][]math3d.Mat3 {
	out := map[*scenemodel.Drawable][][]math3d.Mat3{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range mc.order {
		frames := make([][]math3d.Mat3, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := scenecore5.RestVertexMatrices(d, p, jms)
			frames[pi] = make([]math3d.Mat3, len(p.Mesh.Positions))
			for v := range frames[pi] {
				frames[pi][v] = m(v).Mat3()
			}
		}
		out[d] = frames
	}
	return out
}

// similarity carries the targets through a step that keeps every vertex and moves the model by a similarity of uniform scale scale in world space, such as normalize-size, center and ground: an offset taken to world space by the vertex's rest frame before the step and scaled comes back through its rest frame after it.
func (mc *morphCarrier) Similarity(before map[*scenemodel.Drawable][][]math3d.Mat3, scale float32) error {
	after := mc.RestFrames()
	for _, d := range mc.order {
		if !mc.changed(d) {
			continue
		}
		c := mc.caps[d]
		out := &MorphCapture{Weights: c.Weights, Parts: make([]morphPart, len(d.Parts))}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			src := c.Parts[pi]
			if len(src.mesh.Positions) != n {
				return fmt.Errorf("%s part %d: the step changed its vertex count, so its morph targets cannot follow it", d.Object, pi)
			}
			targets := make([]scenemodel.MorphTarget, len(src.Targets))
			for ti, t := range src.Targets {
				nt := scenemodel.MorphTarget{Name: t.Name, Positions: make([]math3d.Vec3, n)}
				for v, dp := range t.Positions {
					inv, ok := after[d][pi][v].Inverse()
					if !ok {
						return fmt.Errorf("%s part %d: vertex %d has a singular rest frame", d.Object, pi, v)
					}
					nt.Positions[v] = inv.MulVec3(before[d][pi][v].MulVec3(dp).Scale(scale))
				}
				if t.Normals != nil && len(src.mesh.Normals) == n && len(p.Mesh.Normals) == n {
					nt.Normals = make([]math3d.Vec3, n)
					for v, dn := range t.Normals {
						// A normal goes to world space by the inverse transpose and comes back by the transpose; the uniform scale leaves its direction alone.
						binv, ok := before[d][pi][v].Inverse()
						if !ok {
							continue
						}
						w := binv.Transpose().MulVec3(src.mesh.Normals[v].Add(dn))
						if w.Len() == 0 {
							continue
						}
						nt.Normals[v] = after[d][pi][v].Transpose().MulVec3(w.Norm()).Norm().Sub(p.Mesh.Normals[v])
					}
				}
				targets[ti] = nt
			}
			if err := d.SetMorphTargets(pi, targets); err != nil {
				return fmt.Errorf("%s morph targets: %w", d.Object, err)
			}
			out.Parts[pi] = morphPart{mesh: scenecore2.CloneMesh(p.Mesh), Targets: targets}
		}
		if err := d.SetMorphWeights(c.Weights); err != nil {
			return err
		}
		mc.Set(d, out)
	}
	return nil
}

// transferPartMorph returns targets, given on src's vertices, carried onto dst's vertices by closest point on src's triangles.
func transferPartMorph(src render3d.Mesh, targets []scenemodel.MorphTarget, dst render3d.Mesh) []scenemodel.MorphTarget {
	g := newTriGrid(src)
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, t := range targets {
		out[ti] = scenemodel.MorphTarget{Name: t.Name, Positions: make([]math3d.Vec3, len(dst.Positions))}
		if t.Normals != nil {
			out[ti].Normals = make([]math3d.Vec3, len(dst.Positions))
		}
	}
	hasNormals := len(dst.Normals) == len(dst.Positions)
	for v, p := range dst.Positions {
		var nrm math3d.Vec3
		if hasNormals {
			nrm = dst.Normals[v]
		}
		tri, bc, ok := g.Closest(p, nrm)
		if !ok {
			continue
		}
		for ti, t := range targets {
			out[ti].Positions[v] = baryVec3(t.Positions, tri, bc)
			if t.Normals != nil {
				out[ti].Normals[v] = baryVec3(t.Normals, tri, bc)
			}
		}
	}
	return out
}

func baryVec3(vs []math3d.Vec3, tri [3]uint32, bc [3]float64) math3d.Vec3 {
	var s [3]float64
	for k := range 3 {
		x := vs[tri[k]]
		s[0] += bc[k] * float64(x.X)
		s[1] += bc[k] * float64(x.Y)
		s[2] += bc[k] * float64(x.Z)
	}
	return math3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}
}

// triGrid buckets a mesh's triangles in a uniform grid for closest-point queries.
type triGrid struct {
	pos   [][3]float64
	tris  [][3]uint32
	norms [][3]float64
	lo    [3]float64
	cell  float64
	cells map[[3]int32][]int32
}

func newTriGrid(m render3d.Mesh) *triGrid {
	g := &triGrid{pos: make([][3]float64, len(m.Positions)), cells: map[[3]int32][]int32{}}
	for i, p := range m.Positions {
		g.pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			g.tris = append(g.tris, [3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]})
		}
	} else {
		for i := 0; i+2 < len(m.Positions); i += 3 {
			g.tris = append(g.tris, [3]uint32{uint32(i), uint32(i + 1), uint32(i + 2)})
		}
	}
	if len(g.tris) == 0 {
		return g
	}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	g.lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	edges := 0.0
	g.norms = make([][3]float64, len(g.tris))
	for ti, t := range g.tris {
		a, b, c := g.pos[t[0]], g.pos[t[1]], g.pos[t[2]]
		for k := range 3 {
			g.lo[k] = min(g.lo[k], a[k], b[k], c[k])
			hi[k] = max(hi[k], a[k], b[k], c[k])
		}
		edges += scenesculpt.Dist3(a, b) + scenesculpt.Dist3(b, c) + scenesculpt.Dist3(c, a)
		g.norms[ti] = scenesculpt.Unit3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)))
	}
	// Cells about two average edges wide keep a handful of triangles each.
	g.cell = 2 * edges / float64(3*len(g.tris))
	if !(g.cell > 0) {
		g.cell = max(hi[0]-g.lo[0], hi[1]-g.lo[1], hi[2]-g.lo[2], 1e-6)
	}
	for ti, t := range g.tris {
		var tlo, thi [3]int32
		for k := range 3 {
			a, b, c := g.pos[t[0]][k], g.pos[t[1]][k], g.pos[t[2]][k]
			tlo[k], thi[k] = g.Key(min(a, b, c)), g.Key(max(a, b, c))
		}
		for x := tlo[0]; x <= thi[0]; x++ {
			for y := tlo[1]; y <= thi[1]; y++ {
				for z := tlo[2]; z <= thi[2]; z++ {
					k := [3]int32{x, y, z}
					g.cells[k] = append(g.cells[k], int32(ti))
				}
			}
		}
	}
	return g
}

func (g *triGrid) Key(v float64) int32 {
	return int32(math.Floor(v / g.cell))
}

// closest returns the triangle closest to p and p's barycentric coordinates on it. Of triangles at nearly the same distance, it takes the one facing most along nrm, so a vertex of one lip does not take the other lip's motion where they touch.
func (g *triGrid) Closest(p math3d.Vec3, nrm math3d.Vec3) ([3]uint32, [3]float64, bool) {
	if len(g.tris) == 0 {
		return [3]uint32{}, [3]float64{}, false
	}
	q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	n := [3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)}
	c := [3]int32{g.Key(q[0]), g.Key(q[1]), g.Key(q[2])}
	// A small slack, a thousandth of a cell, lets facing break near ties.
	slack := 1e-3 * g.cell
	best, bestScore := -1, math.Inf(1)
	var bestBC [3]float64
	seen := map[int32]bool{}
	for r := int32(0); ; r++ {
		for x := c[0] - r; x <= c[0]+r; x++ {
			for y := c[1] - r; y <= c[1]+r; y++ {
				for z := c[2] - r; z <= c[2]+r; z++ {
					if max(Abs32(x-c[0]), Abs32(y-c[1]), Abs32(z-c[2])) != r {
						continue
					}
					for _, ti := range g.cells[[3]int32{x, y, z}] {
						if seen[ti] {
							continue
						}
						seen[ti] = true
						t := g.tris[ti]
						cp, bc := closestOnTriangle(q, g.pos[t[0]], g.pos[t[1]], g.pos[t[2]])
						score := scenesculpt.Dist3(q, cp) + slack*(1-scenecore3.Dot3(g.norms[ti], n))/2
						if score < bestScore || (score == bestScore && int(ti) < best) {
							best, bestScore, bestBC = int(ti), score, bc
						}
					}
				}
			}
		}
		// Every cell beyond ring r lies at least r cells away.
		if best >= 0 && bestScore <= float64(r)*g.cell {
			break
		}
		if len(seen) == len(g.tris) {
			break
		}
	}
	return g.tris[best], bestBC, true
}

// closestOnTriangle returns the point of triangle abc closest to p and its barycentric coordinates (Ericson, Real-Time Collision Detection, 5.1.5).
func closestOnTriangle(p, a, b, c [3]float64) ([3]float64, [3]float64) {
	ab, ac, ap := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a), scenecore3.Sub3(p, a)
	d1, d2 := scenecore3.Dot3(ab, ap), scenecore3.Dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, [3]float64{1, 0, 0}
	}
	bp := scenecore3.Sub3(p, b)
	d3, d4 := scenecore3.Dot3(ab, bp), scenecore3.Dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, [3]float64{0, 1, 0}
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return scenecore1.Add3(a, scenesculpt.Scale3(ab, v)), [3]float64{1 - v, v, 0}
	}
	cp := scenecore3.Sub3(p, c)
	d5, d6 := scenecore3.Dot3(ab, cp), scenecore3.Dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return scenecore1.Add3(a, scenesculpt.Scale3(ac, w)), [3]float64{1 - w, 0, w}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return scenecore1.Add3(b, scenesculpt.Scale3(scenecore3.Sub3(c, b), w)), [3]float64{0, 1 - w, w}
	}
	den := va + vb + vc
	if den == 0 {
		return a, [3]float64{1, 0, 0}
	}
	v, w := vb/den, vc/den
	return scenecore1.Add3(a, scenecore1.Add3(scenesculpt.Scale3(ab, v), scenesculpt.Scale3(ac, w))), [3]float64{1 - v - w, v, w}
}

func Abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
