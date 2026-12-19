package animphysics

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
)

// maxContactPoints bounds the skin points a foot or hand is measured at, so a dense mesh costs no more than a coarse one.
const maxContactPoints = 96

// segment is one rigid body of the mass model, moving with joint: its centre of mass and inertia about it in the joint's frame.
type segment struct {
	joint   int
	mass    float64
	com     vec
	inertia mat3
}

// limb is a foot or a hand that can bear weight: the two-bone chain that places it, and points on its skin in the frames of the joints they move with.
type limb struct {
	name   string
	hand   bool
	chain  animcore.RigIKLeg
	points []limbPoint
}

type limbPoint struct {
	joint int
	local math3d.Vec3
}

// model is the rig, its mass model and its limbs.
type model struct {
	rp       *animclipedit.RigPose
	segs     []segment
	mass     float64
	limbs    []limb
	hips     int
	spine    int
	upper    float64
	legLen   float64
	source   string
	segments []Segment
	// restGround is the height of the lowest point of the feet at rest.
	restGround float64
}

// newModel builds the mass model of doc's rig from o.Ragdoll, or from a ragdoll fitted to the rest skin with the anthropometric masses of kiln collision -ragdoll, and finds its feet, hands, hips and spine.
func newModel(doc *gltf.Document, o Options) (*model, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, err
	}
	rp := animclipedit.NewRigPose(rig)
	bm := o.Map
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}
	bone := func(role string) int {
		if b, ok := bm.Bones[role]; ok {
			if j, ok := rig.BoneIndex(b); ok {
				return j
			}
		}
		return -1
	}
	skin := map[int][]math3d.Vec3{}
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, _ float32) { skin[j] = append(skin[j], p) })
	if len(skin) == 0 {
		return nil, errors.New("the model has no skin to fit body segments to; rig it with kiln rig")
	}
	m := &model{rp: rp, hips: bone("Hips"), spine: bone("Spine")}
	if m.hips < 0 {
		return nil, errors.New("the rig has no mapped Hips to move; map it with -map")
	}
	rag := o.Ragdoll
	m.source = "ragdoll"
	if rag == nil {
		m.source = "skin"
		var bones []collision.RagdollBone
		for j := range rig.JointCount() {
			pts := make([]cadcore.Vec3, len(skin[j]))
			for i, p := range skin[j] {
				pts[i] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
			}
			parent := ""
			if q := rp.Parents[j]; q >= 0 {
				parent = rig.BoneName(q)
			}
			wp := rp.RestG[j].Pos
			bones = append(bones, collision.RagdollBone{Name: rig.BoneName(j), Parent: parent, JointPos: cadcore.Vec3{X: float64(wp.X), Y: float64(wp.Y), Z: float64(wp.Z)}, Points: pts})
		}
		if rag, err = collision.BuildRagdoll(bones, collision.RagdollOptions{TotalMass: o.Mass}); err != nil {
			return nil, err
		}
	}
	scale := 1.0
	if o.Mass > 0 && rag.TotalMass > 0 && o.Ragdoll != nil {
		var sum float64
		for _, b := range rag.Bodies {
			sum += b.Mass
		}
		if sum > 0 {
			scale = o.Mass / sum
		}
	}
	for _, b := range rag.Bodies {
		j, ok := rig.BoneIndex(b.Bone)
		if !ok {
			return nil, fmt.Errorf("ragdoll body %q is on no bone of the rig", b.Bone)
		}
		mass := b.Mass * scale
		if !(mass > 0) || math.IsInf(mass, 0) {
			continue
		}
		principal, err := shapeInertia(b, mass)
		if err != nil {
			return nil, fmt.Errorf("ragdoll body %q: %w", b.Bone, err)
		}
		// The body turns with its bone: its inertia, about the body's own axes, is carried into the bone's rest frame.
		q := math3d.Quat{X: float32(b.Rotation[0]), Y: float32(b.Rotation[1]), Z: float32(b.Rotation[2]), W: float32(b.Rotation[3])}
		if q.LenSq() < 1e-12 {
			q = math3d.QuatIdentity()
		}
		rel := rotMat(rp.RestG[j].Rot).transpose().mul(rotMat(q))
		var diag mat3
		for i := range 3 {
			diag[i][i] = principal[i]
		}
		centre := math3d.Vec3{X: float32(b.Center[0]), Y: float32(b.Center[1]), Z: float32(b.Center[2])}
		m.segs = append(m.segs, segment{joint: j, mass: mass, com: vecOf(rp.RestG[j].Inverse().TransformPoint(centre)), inertia: rel.mul(diag).mul(rel.transpose())})
		m.segments = append(m.segments, Segment{Bone: b.Bone, Mass: r6(mass), Inertia: [3]float64{r6(principal[0]), r6(principal[1]), r6(principal[2])}})
		m.mass += mass
	}
	if len(m.segs) == 0 {
		return nil, errors.New("no body segment has mass")
	}
	for _, side := range []string{"Left", "Right"} {
		for _, hand := range []bool{false, true} {
			roles := [3]string{side + "UpperLeg", side + "LowerLeg", side + "Foot"}
			if hand {
				roles = [3]string{side + "UpperArm", side + "LowerArm", side + "Hand"}
			}
			chain := animbvh.ResolveRigIKLeg(rp, bone(roles[0]), bone(roles[1]), bone(roles[2]))
			if !chain.Valid {
				continue
			}
			l := limb{name: rig.BoneName(chain.Foot), hand: hand, chain: chain}
			for j := range rig.JointCount() {
				if j != chain.Foot && !rig.IsDescendant(chain.Foot, j) {
					continue
				}
				inv := rp.RestG[j].Inverse()
				for _, p := range skin[j] {
					l.points = append(l.points, limbPoint{joint: j, local: inv.TransformPoint(p)})
				}
			}
			if len(l.points) == 0 {
				l.points = []limbPoint{{joint: chain.Foot}}
			}
			if len(l.points) > maxContactPoints {
				// The lowest points at rest are the sole, which a foot stands on; the rest are kept evenly.
				slices.SortStableFunc(l.points, func(a, b limbPoint) int {
					ya, yb := rp.RestG[a.joint].TransformPoint(a.local).Y, rp.RestG[b.joint].TransformPoint(b.local).Y
					switch {
					case ya < yb:
						return -1
					case ya > yb:
						return 1
					}
					return 0
				})
				kept := make([]limbPoint, 0, maxContactPoints)
				low := maxContactPoints / 2
				kept = append(kept, l.points[:low]...)
				rest := l.points[low:]
				for i := range maxContactPoints - low {
					kept = append(kept, rest[i*len(rest)/(maxContactPoints-low)])
				}
				l.points = kept
			}
			if !hand && m.legLen == 0 {
				m.legLen = float64(chain.Length)
			}
			m.limbs = append(m.limbs, l)
		}
	}
	if !slices.ContainsFunc(m.limbs, func(l limb) bool { return !l.hand }) {
		return nil, errNoFeet
	}
	m.restGround = math.Inf(1)
	for _, l := range m.limbs {
		if !l.hand {
			pts := l.worldPoints(rp.RestG)
			m.restGround = min(m.restGround, pts[lowest(pts)][1])
		}
	}
	if m.spine >= 0 {
		if head := bone("Head"); head >= 0 && rig.IsDescendant(m.spine, head) {
			m.upper = float64(rp.RestG[head].Pos.Sub(rp.RestG[m.spine].Pos).Len())
		}
		if m.upper < 1e-3 {
			m.spine = -1
		}
	}
	return m, nil
}

// shapeInertia returns the principal moments of inertia of body b of mass kg about its own axes, from NSGo Game's physics3d mass properties of its shape.
func shapeInertia(b collision.RagdollBody, mass float64) ([3]float64, error) {
	var s physics3d.Shape
	switch b.Shape {
	case collision.Sphere:
		s = physics3d.SphereShape(physics3d.Sphere{Radius: float32(b.Radius)})
	case collision.Capsule:
		half := float32(max(b.Height/2-b.Radius, 0))
		s = physics3d.CapsuleShape(physics3d.Capsule{A: physics3d.Vec3{Y: -half}, B: physics3d.Vec3{Y: half}, Radius: float32(b.Radius)})
	case collision.Box:
		if b.HalfExtents == nil {
			return [3]float64{}, errors.New("a box needs halfExtents")
		}
		h := *b.HalfExtents
		s = physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: float32(h[0]), Y: float32(h[1]), Z: float32(h[2])}})
	default:
		return [3]float64{}, fmt.Errorf("shape must be box, sphere or capsule, got %q", b.Shape)
	}
	p := physics3d.ComputeCompoundMassProperties([]physics3d.CompoundChild{{Shape: s, Mass: float32(mass)}}, float32(mass))
	return [3]float64{float64(p.Inertia.XX), float64(p.Inertia.YY), float64(p.Inertia.ZZ)}, nil
}

// pose is one frame measured: every joint's model-space transform, each segment's centre of mass and rotation, and the body's centre of mass.
type pose struct {
	g   []math3d.Transform
	seg []vec
	q   []math3d.Quat
	com vec
}

func (m *model) measure(local []math3d.Transform) pose {
	g := m.rp.Globals(local)
	p := pose{g: g, seg: make([]vec, len(m.segs)), q: make([]math3d.Quat, len(m.segs))}
	for i, s := range m.segs {
		t := g[s.joint]
		p.seg[i] = vecOf(t.TransformPoint(s.com.m3()))
		p.q[i] = t.Rot.Norm()
		p.com = p.com.add(p.seg[i].scale(s.mass))
	}
	p.com = p.com.scale(1 / m.mass)
	return p
}

// momentum returns the angular momentum about the centre of mass over the step from frame k to k+1 of poses, from the segments' displacements and turns over it, and the body's inertia about the centre of mass halfway through it.
func (m *model) momentum(poses []pose, times []float64, k int) (vec, mat3) {
	a, b := poses[k], poses[k+1]
	dt := times[k+1] - times[k]
	var l vec
	var inertia mat3
	if dt <= 0 {
		return l, inertia
	}
	com := a.com.add(b.com).scale(0.5)
	vc := b.com.sub(a.com).scale(1 / dt)
	for i, s := range m.segs {
		r := a.seg[i].add(b.seg[i]).scale(0.5).sub(com)
		v := b.seg[i].sub(a.seg[i]).scale(1 / dt).sub(vc)
		w := rotationVector(b.q[i].Mul(a.q[i].Inverse())).scale(1 / dt)
		rot := rotMat(a.q[i].Slerp(b.q[i], 0.5))
		iw := rot.mul(s.inertia).mul(rot.transpose())
		l = l.add(r.cross(v).scale(s.mass)).add(iw.mulVec(w))
		inertia = inertia.add(iw).add(pointInertia(r).scale(s.mass))
	}
	return l, inertia
}

// points returns limb l's skin points in model space for the joint transforms g.
func (l *limb) worldPoints(g []math3d.Transform) []vec {
	out := make([]vec, len(l.points))
	for i, p := range l.points {
		out[i] = vecOf(g[p.joint].TransformPoint(p.local))
	}
	return out
}

// lowest returns the index of the lowest of pts, the earliest on a tie.
func lowest(pts []vec) int {
	best := 0
	for i, p := range pts {
		if p[1] < pts[best][1] {
			best = i
		}
	}
	return best
}
