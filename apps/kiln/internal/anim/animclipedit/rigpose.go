package animclipedit

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// rigPose holds what the clip generator and the clip edits need of a rig: its parents, an order that visits every parent before its children, and its rest local and model-space transforms.
type RigPose struct {
	Rig       *anim3d.Rig `json:"-" yaml:"-" xml:"-"`
	Parents   []int       `json:"-" yaml:"-" xml:"-"`
	Order     []int       `json:"-" yaml:"-" xml:"-"`
	RestLocal []math3d.Transform
	RestG     []math3d.Transform `json:"-" yaml:"-" xml:"-"`
}

func NewRigPose(rig *anim3d.Rig) *RigPose {
	n := rig.JointCount()
	p := &RigPose{Rig: rig, Parents: make([]int, n), RestLocal: make([]math3d.Transform, n)}
	children := make([][]int, n)
	for j := range n {
		p.Parents[j] = rig.Parent(j)
		p.RestLocal[j] = rig.RestTransform(j)
		if q := p.Parents[j]; q >= 0 {
			children[q] = append(children[q], j)
		}
	}
	var visit func(int)
	visit = func(j int) {
		p.Order = append(p.Order, j)
		for _, c := range children[j] {
			visit(c)
		}
	}
	for j := range n {
		if p.Parents[j] < 0 {
			visit(j)
		}
	}
	p.RestG = p.Globals(p.RestLocal)
	return p
}

// globals returns the model-space transform of every joint for the local transforms local.
func (p *RigPose) Globals(local []math3d.Transform) []math3d.Transform {
	g := make([]math3d.Transform, len(local))
	for _, j := range p.Order {
		if q := p.Parents[j]; q >= 0 {
			g[j] = g[q].Mul(local[j])
		} else {
			g[j] = local[j]
		}
	}
	return g
}

// parentG returns the model-space transform of j's parent in g, the identity for a root.
func (p *RigPose) ParentG(g []math3d.Transform, j int) math3d.Transform {
	if q := p.Parents[j]; q >= 0 {
		return g[q]
	}
	return math3d.TransformIdentity()
}

// animation writes c as a LINEAR glTF animation named name: a rotation, translation or scale channel for each joint whose local value leaves its rest value in some key, with each rotation kept in the hemisphere of the key before it so interpolation takes the short way.
func (p *RigPose) Animation(name string, c animcore.SampledClip) scenecore4.GLBNodeAnimation {
	an := scenecore4.GLBNodeAnimation{Name: name}
	for _, t := range c.Times {
		an.Times = append(an.Times, float32(t))
	}
	const eps = 1e-6
	var trans, scales []scenecore2.GLBNodeChannel
	for j := range p.RestLocal {
		rest := p.RestLocal[j]
		var rot, pos, scl bool
		for _, f := range c.Frames {
			rot = rot || !f[j].Rot.ApproxEqual(rest.Rot, eps)
			pos = pos || !f[j].Pos.ApproxEqual(rest.Pos, eps)
			scl = scl || !f[j].Scale.ApproxEqual(rest.Scale, eps)
		}
		if rot {
			ch := scenecore2.GLBNodeChannel{Node: j, Path: "rotation"}
			var prev math3d.Quat
			for k, f := range c.Frames {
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
			ch := scenecore2.GLBNodeChannel{Node: j, Path: "translation"}
			for _, f := range c.Frames {
				ch.Values = append(ch.Values, f[j].Pos.X, f[j].Pos.Y, f[j].Pos.Z)
			}
			trans = append(trans, ch)
		}
		if scl {
			ch := scenecore2.GLBNodeChannel{Node: j, Path: "scale"}
			for _, f := range c.Frames {
				ch.Values = append(ch.Values, f[j].Scale.X, f[j].Scale.Y, f[j].Scale.Z)
			}
			scales = append(scales, ch)
		}
	}
	an.Channels = append(append(an.Channels, trans...), scales...)
	return an
}
