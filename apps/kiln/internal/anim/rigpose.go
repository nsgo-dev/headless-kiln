package anim

import (
	"math"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// rigPose holds what the clip generator and the clip edits need of a rig: its parents, an order that visits every parent before its children, and its rest local and model-space transforms.
type rigPose struct {
	rig       *anim3d.Rig
	parents   []int
	order     []int
	restLocal []math3d.Transform
	restG     []math3d.Transform
}

func newRigPose(rig *anim3d.Rig) *rigPose {
	n := rig.JointCount()
	p := &rigPose{rig: rig, parents: make([]int, n), restLocal: make([]math3d.Transform, n)}
	children := make([][]int, n)
	for j := range n {
		p.parents[j] = rig.Parent(j)
		p.restLocal[j] = rig.RestTransform(j)
		if q := p.parents[j]; q >= 0 {
			children[q] = append(children[q], j)
		}
	}
	var visit func(int)
	visit = func(j int) {
		p.order = append(p.order, j)
		for _, c := range children[j] {
			visit(c)
		}
	}
	for j := range n {
		if p.parents[j] < 0 {
			visit(j)
		}
	}
	p.restG = p.globals(p.restLocal)
	return p
}

// globals returns the model-space transform of every joint for the local transforms local.
func (p *rigPose) globals(local []math3d.Transform) []math3d.Transform {
	g := make([]math3d.Transform, len(local))
	for _, j := range p.order {
		if q := p.parents[j]; q >= 0 {
			g[j] = g[q].Mul(local[j])
		} else {
			g[j] = local[j]
		}
	}
	return g
}

// parentG returns the model-space transform of j's parent in g, the identity for a root.
func (p *rigPose) parentG(g []math3d.Transform, j int) math3d.Transform {
	if q := p.parents[j]; q >= 0 {
		return g[q]
	}
	return math3d.TransformIdentity()
}

// sampledClip is a clip as every joint's local transform at each of its key times, in seconds.
type sampledClip struct {
	times  []float64
	frames [][]math3d.Transform
}

// frameTimes returns 0, every 1/fps before d and d itself, the key times of a clip d seconds long sampled at fps; a step within a microsecond of d is left out, so the last two keys stay apart.
func frameTimes(d float64, fps int) []float64 {
	times := []float64{0}
	for k := 1; ; k++ {
		t := float64(k) / float64(fps)
		if t >= d-1e-6 {
			break
		}
		times = append(times, t)
	}
	if d > 0 {
		times = append(times, d)
	}
	return times
}

// animation writes c as a LINEAR glTF animation named name: a rotation, translation or scale channel for each joint whose local value leaves its rest value in some key, with each rotation kept in the hemisphere of the key before it so interpolation takes the short way.
func (p *rigPose) animation(name string, c sampledClip) scene.GLBNodeAnimation {
	an := scene.GLBNodeAnimation{Name: name}
	for _, t := range c.times {
		an.Times = append(an.Times, float32(t))
	}
	const eps = 1e-6
	var trans, scales []scene.GLBNodeChannel
	for j := range p.restLocal {
		rest := p.restLocal[j]
		var rot, pos, scl bool
		for _, f := range c.frames {
			rot = rot || !f[j].Rot.ApproxEqual(rest.Rot, eps)
			pos = pos || !f[j].Pos.ApproxEqual(rest.Pos, eps)
			scl = scl || !f[j].Scale.ApproxEqual(rest.Scale, eps)
		}
		if rot {
			ch := scene.GLBNodeChannel{Node: j, Path: "rotation"}
			var prev math3d.Quat
			for k, f := range c.frames {
				q := f[j].Rot.Norm()
				if k > 0 && prev.Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				prev = q
				ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
			}
			an.Channels = append(an.Channels, ch)
		}
		if pos {
			ch := scene.GLBNodeChannel{Node: j, Path: "translation"}
			for _, f := range c.frames {
				ch.Values = append(ch.Values, f[j].Pos.X, f[j].Pos.Y, f[j].Pos.Z)
			}
			trans = append(trans, ch)
		}
		if scl {
			ch := scene.GLBNodeChannel{Node: j, Path: "scale"}
			for _, f := range c.frames {
				ch.Values = append(ch.Values, f[j].Scale.X, f[j].Scale.Y, f[j].Scale.Z)
			}
			scales = append(scales, ch)
		}
	}
	an.Channels = append(append(an.Channels, trans...), scales...)
	return an
}

// quatFromTo returns the shortest rotation turning direction a onto direction b, the identity when either is zero.
func quatFromTo(a, b math3d.Vec3) math3d.Quat {
	if a.LenSq() < 1e-12 || b.LenSq() < 1e-12 {
		return math3d.QuatIdentity()
	}
	a, b = a.Norm(), b.Norm()
	d := a.Dot(b)
	if d < -0.999999 {
		axis := math3d.Vec3{X: 1}.Cross(a)
		if axis.LenSq() < 1e-6 {
			axis = math3d.Vec3{Y: 1}.Cross(a)
		}
		return math3d.QuatFromAxisAngle(axis.Norm(), math.Pi)
	}
	c := a.Cross(b)
	return math3d.Quat{X: c.X, Y: c.Y, Z: c.Z, W: 1 + d}.Norm()
}

// rotX, rotY and rotZ are rotations of rad radians about the model axes.
func rotX(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rad))
}

func rotY(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(rad))
}

func rotZ(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(rad))
}
