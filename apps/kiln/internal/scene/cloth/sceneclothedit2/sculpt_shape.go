package sceneclothedit2

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// gradient is the field's central-difference gradient at p.
func (f *SculptField) gradient(p [3]float64, h float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += h
		b[c] -= h
		g[c] = (f.SDF(a[0], a[1], a[2]) - f.SDF(b[0], b[1], b[2])) / (2 * h)
	}
	return g
}

// project moves p onto the field's surface by Newton steps along the gradient, each the closest-point step of an exact distance and at most four times the distance long, so a shallow gradient inside a smooth blend cannot fling the point to a far surface. It returns the point, the gradient there and whether the point is within the matched distance of the surface.
func (f *SculptField) Project(p [3]float64, voxel float64) ([3]float64, [3]float64, bool) {
	h, tol := scenesculpt.ShapeGradStep*voxel, scenesculpt.ShapeTolerance*voxel
	var g [3]float64
	d := 0.0
	for range scenesculpt.ShapeSteps {
		d = f.SDF(p[0], p[1], p[2])
		g = f.gradient(p, h)
		if math.Abs(d) <= tol {
			return p, g, true
		}
		gg := scenecore3.Dot3(g, g)
		if gg < 1e-12 {
			break
		}
		step := d / gg
		if l := math.Abs(d) / math.Sqrt(gg); l > 4*math.Abs(d) {
			step *= 4 * math.Abs(d) / l
		}
		p = scenecore3.Sub3(p, scenesculpt.Scale3(g, step))
	}
	d = f.SDF(p[0], p[1], p[2])
	g = f.gradient(p, h)
	return p, g, math.Abs(d) <= scenesculpt.ShapeMatched*voxel
}

// Eyes are the eyes of a sculpt as its morph targets move them: the lenses by their surface, the painted ones by the surface they are on, and the plain balls with the surfaces that lie on them.
type Eyes struct {
	lenses  map[int32]*sceneeyes.Lens
	painted map[int32][]*sceneeyes.Lens
	balls   map[int32][]*sceneeyes.Ball
	// face is the main solid, and on the balls that are surfaces of their own over it.
	face *SculptField
	on   []*sceneeyes.Ball
}

func mirrorOf(cp *scenesculpt.CompiledPrim) int {
	if cp.MirrorAxis == "" {
		return -1
	}
	return scenesculpt.AxisIdx(cp.MirrorAxis)
}

// deformsOf are the deforms that bend the primitive cp, the innermost first.
func (f *SculptField) deformsOf(cp *scenesculpt.CompiledPrim) []*scenesculpt.CompiledDeform {
	var out []*scenesculpt.CompiledDeform
	if g := cp.Group; g >= 0 && f.Groups[g].Deform != nil {
		out = append(out, f.Groups[g].Deform)
	}
	if f.deform != nil {
		out = append(out, f.deform)
	}
	return out
}

// groupTags are the surfaces of group g, the main solid's tag 0 for a group that melts into it and for none.
func (f *SculptField) groupTags(g int32) []int32 {
	if g < 0 || !f.Groups[g].Separate {
		return []int32{0}
	}
	var out []int32
	for k := range f.Shells {
		if f.Shells[k].Group == int(g) {
			out = append(out, int32(k+1))
		}
	}
	return out
}

// Eyes are f's eyes that close and look about.
func (f *SculptField) Eyes() *Eyes {
	e := &Eyes{lenses: map[int32]*sceneeyes.Lens{}, painted: map[int32][]*sceneeyes.Lens{}, balls: map[int32][]*sceneeyes.Ball{}, face: f}
	for k := range f.Shells {
		if l := f.Lens(int32(k + 1)); l != nil {
			e.lenses[int32(k+1)] = l
		}
	}
	name := func(i int) string { return f.Names[f.Srcs[i]] }
	for i := range f.Prims {
		cp := &f.Prims[i]
		if lay, ok := cp.Lay.(*scenelay.Eye); ok {
			if !lay.Painted() || len(cp.Under) == 0 {
				continue
			}
			l := &sceneeyes.Lens{Eye: lay, Axis: mirrorOf(cp), Deforms: f.deformsOf(cp)}
			for _, tag := range f.groupTags(f.Prims[cp.Under[0]].Group) {
				e.painted[tag] = append(e.painted[tag], l)
			}
			continue
		}
		if !sceneeyes.IsBall(&scenesculpt.SculptPrimitive{Name: name(i), Shape: cp.Shape, Op: cp.Op}) {
			continue
		}
		b := &sceneeyes.Ball{Pos: cp.Pos, Radii: cp.Radii, Rot: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, Axis: mirrorOf(cp), Deforms: f.deformsOf(cp)}
		if cp.Shape == "sphere" {
			b.Radii = [3]float64{cp.R1, cp.R1, cp.R1}
		}
		if cp.Rotated {
			b.Rot = cp.Rot
		}
		if !(min(b.Radii[0], b.Radii[1], b.Radii[2]) > 0) {
			continue
		}
		tags := f.groupTags(cp.Group)
		if b.Fused = slices.Equal(tags, []int32{0}); !b.Fused {
			// On a stalk, an eye has no face to close into: none at its middle, or none behind its top.
			thin := min(b.Radii[0], b.Radii[1], b.Radii[2])
			near := func(up, back float64) float64 {
				at := [3]float64{b.Pos[0], b.Pos[1] + up, b.Pos[2] - back}
				for _, d := range b.Deforms {
					at = d.Fwd(at)
				}
				return f.SDF(at[0], at[1], at[2])
			}
			top := .8 * b.High()
			b.Free = near(0, 0) > .3*thin || min(near(top, 0), near(top, .5*b.High()), near(top, b.High())) > .3*b.High()
			e.on = append(e.on, b)
		}
		for _, tag := range tags {
			if tag > 0 {
				if m := f.Shells[tag-1].Member; m >= 0 && m != int32(i) && sceneeyes.RoundsEye(name(int(m))) {
					continue
				}
			}
			e.balls[tag] = append(e.balls[tag], b)
		}
	}
	return e
}

// Move is where the vertex p of the surface tag, whose normal is n, goes as the eyes close (shut) or turn to look (scenesculpt.SculptShape.Look).
func (e *Eyes) Move(tag int32, shut bool, look [2]float64, p, n [3]float64) (q, m [3]float64) {
	if l := e.lenses[tag]; l != nil {
		return l.Move(shut, look, p, n)
	}
	q, m = p, n
	for _, l := range e.painted[tag] {
		if q, m = l.Move(shut, look, p, n); q != p {
			return q, m
		}
	}
	for _, b := range e.balls[tag] {
		if q = b.Move(shut, look, p); q != p {
			if shut && !b.Fused {
				q = e.over(b, p, q)
			}
			return q, n
		}
	}
	if tag == 0 && shut {
		// The face an open ball hides may wear the pupil painted on the ball, so it folds up under the shut one.
		for _, b := range e.on {
			if q = b.Under(p); q != p {
				if q, _, ok := e.face.Project(q, e.face.Voxel()); ok {
					return q, n
				}
			}
		}
	}
	return p, n
}

// over lays the place q of a shut ball's vertex close over the face, where its place p on the open one shows: the face bulges out of a straight line, and a ball that stands out of it would close to a shelf.
func (e *Eyes) over(b *sceneeyes.Ball, p, q [3]float64) [3]float64 {
	high := e.face.SDF(p[0], p[1], p[2])
	if high <= 0 {
		return q
	}
	high = min(high, .1*b.High())
	for range 4 {
		d := e.face.SDF(q[0], q[1], q[2])
		if math.Abs(d-high) < .01*high {
			break
		}
		g := e.face.gradient(q, scenesculpt.ShapeGradStep*e.face.Voxel())
		l := scenesculpt.Norm3(g)
		if l < 1e-6 {
			break
		}
		for c := range 3 {
			q[c] += g[c] / l * (high - d)
		}
	}
	return q
}

// FoldEdge is how long the edges of the surface tag may be at p for a painted eye there to close, which ok says there is.
func (e *Eyes) FoldEdge(tag int32, p [3]float64) (edge float64, ok bool) {
	for _, l := range e.painted[tag] {
		if edge, ok = l.FoldEdge(p); ok {
			return edge, true
		}
	}
	return 0, false
}

// Painted is how many painted eyes close, a pair counted as two.
func (e *Eyes) Painted() int {
	n := 0
	seen := map[*sceneeyes.Lens]bool{}
	for _, ls := range e.painted {
		for _, l := range ls {
			if !seen[l] && l.Eye.Blinks() {
				seen[l] = true
				if n++; l.Axis >= 0 {
					n++
				}
			}
		}
	}
	return n
}
