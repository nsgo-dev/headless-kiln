package spritesheet

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// pose2D is a bone in the skeleton's space: X and Y in pixels with +Y up, Rot in degrees counter-clockwise.
type pose2D struct{ X, Y, Rot float64 }

// poser projects the subject's joints into the view: positions by orthographic projection, rotations by their twist about the view axis.
type poser struct {
	sub         *cutoutSubject
	v           cutoutView
	ax, ay, ppm float64
	restRot     []math3d.Quat // each joint's rest world rotation, by bone (index 0, the root, unused)
	restTheta   []float64     // each bone's setup world rotation
	bind        []pose2D      // each bone's setup local pose
}

func newPoser(sub *cutoutSubject, v cutoutView, ax, ay, ppm float64) *poser {
	return &poser{sub: sub, v: v, ax: ax, ay: ay, ppm: ppm}
}

// twistDeg is the angle, in degrees counter-clockwise about axis, of the twist of q about it: the part of the turn that a picture looking down axis shows.
func twistDeg(q math3d.Quat, axis math3d.Vec3) float64 {
	p := float64(q.X*axis.X + q.Y*axis.Y + q.Z*axis.Z)
	return wrapDeg(2 * math.Atan2(p, float64(q.W)) * 180 / math.Pi)
}

// wrapDeg wraps a into (-180, 180].
func wrapDeg(a float64) float64 {
	a = math.Mod(a, 360)
	switch {
	case a > 180:
		a -= 360
	case a <= -180:
		a += 360
	}
	return a
}

// world returns each bone's pose at the scene's current pose; before setup has run, rotations are the twist from the identity.
func (p *poser) world() []pose2D {
	out := make([]pose2D, len(p.sub.names))
	for i, n := range p.sub.joints {
		bi := i + 1
		pos, rot, _, _ := n.WorldMatrix().Decompose()
		out[bi].X = (float64(pos.Dot(p.v.right)) - p.ax) * p.ppm
		out[bi].Y = (float64(pos.Dot(p.v.up)) - p.ay) * p.ppm
		if p.restRot != nil {
			out[bi].Rot = p.restTheta[bi] + twistDeg(rot.Mul(p.restRot[bi].Conj()), p.v.toward)
		}
	}
	return out
}

// local turns world poses into each bone's pose in its parent's space.
func (p *poser) local(w []pose2D) []pose2D {
	out := make([]pose2D, len(w))
	for bi := 1; bi < len(w); bi++ {
		pp := w[p.sub.parent[bi]]
		x, y := rotate2D(w[bi].X-pp.X, w[bi].Y-pp.Y, -pp.Rot)
		out[bi] = pose2D{X: x, Y: y, Rot: w[bi].Rot - pp.Rot}
	}
	return out
}

// setup fixes the setup pose from the scene's current (rest) pose: each bone points at its first child that lies apart from it in the view, with that distance as its length, and a bone without one points as its parent does.
func (p *poser) setup() []CutoutBone {
	n := len(p.sub.names)
	p.restRot = make([]math3d.Quat, n)
	p.restTheta = make([]float64, n)
	for i, j := range p.sub.joints {
		_, rot, _, _ := j.WorldMatrix().Decompose()
		p.restRot[i+1] = rot
	}
	w := p.world()
	length := make([]float64, n)
	for bi := 1; bi < n; bi++ {
		p.restTheta[bi] = p.restTheta[p.sub.parent[bi]]
		for c := bi + 1; c < n; c++ {
			if p.sub.parent[c] != bi {
				continue
			}
			if d := math.Hypot(w[c].X-w[bi].X, w[c].Y-w[bi].Y); d > 1e-3 {
				p.restTheta[bi] = math.Atan2(w[c].Y-w[bi].Y, w[c].X-w[bi].X) * 180 / math.Pi
				length[bi] = d
				break
			}
		}
		w[bi].Rot = p.restTheta[bi]
	}
	p.bind = p.local(w)
	bones := make([]CutoutBone, n)
	for bi := range bones {
		b := CutoutBone{Name: p.sub.names[bi], X: round4(p.bind[bi].X), Y: round4(p.bind[bi].Y), Rotation: round4(p.bind[bi].Rot), Length: round4(length[bi]), WorldX: round4(w[bi].X), WorldY: round4(w[bi].Y), WorldRotation: round4(w[bi].Rot)}
		if bi > 0 {
			b.Parent = p.sub.names[p.sub.parent[bi]]
		}
		bones[bi] = b
	}
	return bones
}

// clips projects every glTF clip of the models the subject's joints belong to, keyed every 1/o.FPS seconds and at its end, as offsets from the setup pose. The scene is back at its rest pose when it returns.
func (p *poser) clips(o CutoutOptions) ([]CutoutAnimation, error) {
	isJoint := map[*scene3d.Node]bool{}
	for _, j := range p.sub.joints {
		isJoint[j] = true
	}
	ids := make([]string, 0, len(p.sub.b.Models))
	for id, m := range p.sub.b.Models {
		if m == nil || m.Doc == nil || len(m.Doc.Animations) == 0 || !slices.ContainsFunc(m.Nodes, func(n *scene3d.Node) bool { return isJoint[n] }) {
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	loops := map[string]bool{}
	for _, n := range o.LoopNames {
		loops[n] = true
	}
	var out []CutoutAnimation
	used := map[string]bool{}
	for _, id := range ids {
		m := p.sub.b.Models[id]
		for ai := range m.Doc.Animations {
			clip, err := anim3d.ClipFromGLTF(m.Doc, ai)
			if err != nil {
				return nil, fmt.Errorf("-cutout: clip %d of %s: %w", ai, id, err)
			}
			name := unsafeName.ReplaceAllString(m.Doc.Animations[ai].Name, "_")
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			for base, k := name, 2; used[name]; k++ {
				name = fmt.Sprintf("%s_%d", base, k)
			}
			used[name] = true
			saved := map[*scene3d.Node]math3d.Transform{}
			for _, tr := range clip.Tracks {
				if tr.JointIndex >= 0 && tr.JointIndex < len(m.Nodes) && m.Nodes[tr.JointIndex] != nil {
					saved[m.Nodes[tr.JointIndex]] = m.Nodes[tr.JointIndex].Local
				}
			}
			dur := clip.Duration.Seconds()
			frames := max(scenecore2.FramesCovering(dur, float64(o.FPS)), 0)
			a := CutoutAnimation{Name: name, Duration: round4(dur), Loop: o.Loop || loops[name], Bones: map[string]*CutoutTimeline{}}
			series := make([][]CutoutKey, len(p.sub.names))
			for k := 0; k <= frames; k++ {
				t := min(float64(k)/float64(o.FPS), dur)
				pose := clip.Sample(time.Duration(t * float64(time.Second)))
				for _, tr := range clip.Tracks {
					if ni := tr.JointIndex; ni >= 0 && ni < len(m.Nodes) && m.Nodes[ni] != nil && ni < len(pose.Joints) {
						m.Nodes[ni].SetLocal(pose.Joints[ni])
					}
				}
				loc := p.local(p.world())
				for bi := 1; bi < len(loc); bi++ {
					key := CutoutKey{Time: round4(t), X: loc[bi].X - p.bind[bi].X, Y: loc[bi].Y - p.bind[bi].Y, Rotation: wrapDeg(loc[bi].Rot - p.bind[bi].Rot)}
					if s := series[bi]; len(s) > 0 {
						// Unwrapped against the key before, so a runtime that interpolates the numbers turns the short way.
						key.Rotation = s[len(s)-1].Rotation + wrapDeg(key.Rotation-s[len(s)-1].Rotation)
					}
					series[bi] = append(series[bi], key)
				}
			}
			for n, l := range saved {
				n.SetLocal(l)
			}
			a.Keys = frames + 1
			for bi := 1; bi < len(series); bi++ {
				tl := &CutoutTimeline{}
				rot, move := false, false
				for _, k := range series[bi] {
					rot = rot || math.Abs(k.Rotation) > 1e-3
					move = move || math.Abs(k.X) > 1e-3 || math.Abs(k.Y) > 1e-3
				}
				for _, k := range series[bi] {
					if rot {
						tl.Rotate = append(tl.Rotate, CutoutKey{Time: k.Time, Rotation: round4(k.Rotation)})
					}
					if move {
						tl.Translate = append(tl.Translate, CutoutKey{Time: k.Time, X: round4(k.X), Y: round4(k.Y)})
					}
				}
				if rot || move {
					a.Bones[p.sub.names[bi]] = tl
				}
			}
			out = append(out, a)
		}
	}
	return out, nil
}
