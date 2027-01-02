package sceneeyes

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Lens is an eye that stands out of a face, as a sculpt's surfaces see it: Axis is the mirror axis its reflection is across, -1 for none, and Deforms what bends the sculpt after the eye was laid, the innermost first.
type Lens struct {
	Eye     *scenelay.Eye
	Axis    int
	Deforms []*scenesculpt.CompiledDeform
}

func (l *Lens) bend(p [3]float64) [3]float64 {
	for _, d := range l.Deforms {
		p = d.Fwd(p)
	}
	return p
}

// written takes p on the sculpt's surface back to where the eye was laid, across the mirror when it is on the reflection.
func (l *Lens) written(p [3]float64) (q [3]float64, mirrored bool) {
	for i := len(l.Deforms) - 1; i >= 0; i-- {
		p[0], p[1], p[2] = l.Deforms[i].Inv(p[0], p[1], p[2])
	}
	if l.Axis < 0 {
		return p, false
	}
	q = p
	q[l.Axis] = -q[l.Axis]
	if math.Abs(l.Eye.Dist(q)) < math.Abs(l.Eye.Dist(p)) {
		return q, true
	}
	return p, false
}

// turned is the direction n at p, where the eye was laid, as the deforms turn it.
func (l *Lens) turned(p, n [3]float64) [3]float64 {
	if len(l.Deforms) == 0 {
		return n
	}
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > .7 {
		up = [3]float64{1, 0, 0}
	}
	a := scenesculpt.Unit3(scenecore3.Cross3(up, n))
	b := scenecore3.Cross3(n, a)
	h := 1e-3 * l.Eye.Half()
	at := l.bend(p)
	step := func(d [3]float64) [3]float64 {
		q := l.bend([3]float64{p[0] + d[0]*h, p[1] + d[1]*h, p[2] + d[2]*h})
		return [3]float64{q[0] - at[0], q[1] - at[1], q[2] - at[2]}
	}
	return scenesculpt.Unit3(scenecore3.Cross3(step(a), step(b)))
}

func vec(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// Mesh is the lens and its reflection, fine enough for vertex colours when fine.
func (l *Lens) Mesh(fine bool) render3d.Mesh {
	src := l.Eye.Mesh(fine)
	m := render3d.Mesh{Indices: src.Indices}
	for i, p := range src.Positions {
		m.Positions = append(m.Positions, vec(p))
		m.Normals = append(m.Normals, vec(src.Normals[i]))
	}
	if l.Axis >= 0 {
		m = scenesculpt.WithReflection(m, l.Axis)
	}
	if len(l.Deforms) > 0 {
		for i := range m.Positions {
			p, n := m.Positions[i], m.Normals[i]
			q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			m.Positions[i], m.Normals[i] = vec(l.bend(q)), vec(l.turned(q, [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}))
		}
	}
	return m
}

// OnTop reports whether p, on the sculpt's surface, is on the lens's outer face.
func (l *Lens) OnTop(p [3]float64) bool {
	q, _ := l.written(p)
	return l.Eye.OnTop(q)
}

// Morph is where the vertex p of the lens's mesh, whose normal is n, goes in a shape in which the lens is to, closed as well when shut.
func (l *Lens) Morph(to *Lens, shut bool, p, n [3]float64) (q, m [3]float64) {
	at, mirrored := l.written(p)
	flip := func(v [3]float64) [3]float64 {
		if mirrored {
			v[l.Axis] = -v[l.Axis]
		}
		return v
	}
	n0 := flip(n)
	q, m = l.Eye.Follow(to.Eye, at, n0)
	if shut && l.Eye.Blinks() {
		var lid bool
		var ln [3]float64
		if q, ln, lid = to.Eye.Shut(q); lid {
			m = ln
		}
	}
	q, m = flip(q), flip(m)
	return to.bend(q), to.turned(q, m)
}

// Move is where the vertex p of the lens's mesh, or of the face under a painted eye, whose normal is n, goes as the eye closes (shut) or turns to look, in the axes of scenesculpt.SculptShape.Look.
func (l *Lens) Move(shut bool, look [2]float64, p, n [3]float64) (q, m [3]float64) {
	if !l.Eye.Blinks() {
		return p, n
	}
	if shut && !l.Eye.Painted() {
		return l.Morph(l, true, p, n)
	}
	at, mirrored := l.written(p)
	flip := func(v [3]float64) [3]float64 {
		if mirrored {
			v[l.Axis] = -v[l.Axis]
		}
		return v
	}
	n0 := flip(n)
	if shut {
		q, m = l.Eye.Fold(at), n0
	} else {
		q, m = l.Eye.Look(at, n0, look[0], look[1], mirrored)
	}
	if q == at {
		return p, n
	}
	q, m = flip(q), flip(m)
	if l.Eye.Painted() {
		// The face keeps its own shading, which the slide along it hardly turns.
		return l.bend(q), n
	}
	return l.bend(q), l.turned(q, m)
}

// FoldEdge is how long the face's edges may be at p for a painted eye there to close, which ok says there is.
func (l *Lens) FoldEdge(p [3]float64) (edge float64, ok bool) {
	if !l.Eye.Painted() || !l.Eye.Blinks() {
		return 0, false
	}
	at, _ := l.written(p)
	return l.Eye.FoldEdge(at)
}
