package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
)

// Ragdoll body shapes and joint types, as kiln collision -ragdoll writes them.
const (
	RagdollBox       = "box"
	RagdollSphere    = "sphere"
	RagdollCapsule   = "capsule"
	RagdollConeTwist = "cone-twist"
	RagdollHinge     = "hinge"
)

// Ragdoll bake defaults.
const (
	DefaultRagdollDuration = 3.0
	DefaultRagdollFPS      = 30
	DefaultRagdollSubsteps = 10
	// ragdollIterations is the solver's passes per substep: joint chains of a dozen bodies need more than a loose pile does.
	ragdollIterations = 20
	// ragdollFriction is skin and cloth on a floor, high enough that a body comes to rest instead of skating.
	ragdollFriction = 0.8
	// ragdollLinearDamping and ragdollAngularDamping are physics3d's per-second damping rates, as its own BuildRagdoll sets them.
	ragdollLinearDamping  = 0.05
	ragdollAngularDamping = 0.15
	// ragdollJitter is the largest angular velocity in rad/s a nonzero seed adds to each body, enough to topple a balanced pose.
	ragdollJitter = 0.25
	// ragdollMotorFrequency is the natural frequency in rad/s at which a motor of strength 1 pulls a joint toward its target, critically damped.
	ragdollMotorFrequency = 30.0
	// ragdollTouchGap is the widest gap in metres at which two bodies count as touching at rest and never collide with each other.
	ragdollTouchGap = 0.01
	// ragdollGroundHalf is the half size of the ground slab, as kiln rigidbody's.
	ragdollGroundHalf = 500
)

// RagdollBody is one bone's rigid body at the rest pose: a shape centred at Center and turned by Rotation (x, y, z, w), a capsule running along its local Y axis.
type RagdollBody struct {
	Bone        string
	Shape       string
	Center      [3]float64
	Rotation    [4]float64
	Radius      float64
	Height      float64
	HalfExtents [3]float64
	Mass        float64
}

// RagdollJoint joins the bodies of the Parent and Child bones at the world point Anchor. A hinge turns about Axis within Bend, counted from the rest pose, or by up to Swing1Deg either way without it; a cone-twist swings within the Swing1Deg by Swing2Deg ellipse and twists about Axis within [TwistMinDeg, TwistMaxDeg].
type RagdollJoint struct {
	Parent, Child string
	Type          string
	Anchor        [3]float64
	Axis          [3]float64
	Swing1Deg     float64
	Swing2Deg     float64
	TwistMinDeg   float64
	TwistMaxDeg   float64
	Bend          *RagdollBend
}

// RagdollBend is a hinge's signed range in degrees about its axis, positive flexing it.
type RagdollBend struct {
	MinDeg, MaxDeg float64
}

// RagdollRig is the bodies, joints and never-colliding body pairs of a ragdoll, as a *.ragdoll.yaml holds them.
type RagdollRig struct {
	Bodies      []RagdollBody
	Joints      []RagdollJoint
	IgnorePairs [][2]string
}

// RagdollImpulse is a hit: Impulse in N*s applied at the centre of Bone's body at the first frame.
type RagdollImpulse struct {
	Bone    string     `json:"bone"`
	Impulse [3]float64 `json:"impulse"`
}

// RagdollBakeOptions configures BakeRagdoll.
type RagdollBakeOptions struct {
	Rig RagdollRig
	// FromClip, when set, starts the ragdoll in that clip's pose at FromTime with the velocities the clip has there.
	FromClip string
	FromTime float64
	Impulses []RagdollImpulse
	// Ground adds a static floor whose top is at GroundY; Colliders adds static world-space triangles.
	Ground    bool
	GroundY   float64
	Colliders [][3][3]float64
	Duration  float64
	FPS       int
	Substeps  int
	// Seed, when nonzero, adds a seeded angular velocity of up to ragdollJitter to every body.
	Seed int64
	// BlendIn crossfades from the FromClip pose, which keeps playing, into the simulation over this many seconds.
	BlendIn float64
	// Motor in [0, 1] drives every joint toward the source pose (the FromClip pose playing on, else the rest pose); 0 leaves the ragdoll limp.
	Motor    float64
	ClipName string
}

// RagdollBakeReport describes a baked ragdoll clip.
type RagdollBakeReport struct {
	Clip     string  `json:"clip"`
	FromClip string  `json:"fromClip,omitempty"`
	FromTime float64 `json:"fromTime,omitempty"`
	Duration float64 `json:"duration"`
	FPS      int     `json:"fps"`
	Keys     int     `json:"keys"`
	Substeps int     `json:"substeps"`
	Bodies   int     `json:"bodies"`
	Joints   int     `json:"joints"`
	Channels int     `json:"channels"`
	// SettledAt is the first frame from which every body sleeps to the end, or -1.
	SettledAt int `json:"settledAtFrame"`
	// MaxJointGap is the widest a joint's two anchors drifted apart in any frame, in metres, and MaxLimitExcessDeg the furthest a joint went past its limits.
	MaxJointGap       float64 `json:"maxJointGap"`
	MaxLimitExcessDeg float64 `json:"maxLimitExcessDeg"`
	// LowestPoint is the lowest any body reached in any frame.
	LowestPoint float64 `json:"lowestPoint"`
	// FinalSpeed and FinalAngularSpeed are the fastest body's speeds at the last frame.
	FinalSpeed        float64 `json:"finalSpeed"`
	FinalAngularSpeed float64 `json:"finalAngularSpeed"`
	// Root is the bone whose translation the clip keys; RootStart and RootEnd are its joint's world position at the first and last frame.
	Root      string     `json:"root"`
	RootStart [3]float64 `json:"rootStart"`
	RootEnd   [3]float64 `json:"rootEnd"`
}

// ragdollSimBody is one body in the world with the bone it moves.
type ragdollSimBody struct {
	src  RagdollBody
	node int
	body *physics3d.Body
	// offPos and offRot place the body in its bone's world frame, both from the rest pose.
	offPos V3
	offRot animcore.Quat64
	// root bodies have no parent joint and key their bone's translation too.
	root bool
}

// ragdollSimJoint is one joint in the world.
type ragdollSimJoint struct {
	src            RagdollJoint
	parent, child  int
	hinge          *physics3d.HingeJoint
	cone           *physics3d.SwingTwistJoint
	anchorP        V3 // in the parent body's frame
	anchorC        V3 // in the child body's frame
	restRel        animcore.Quat64
	swing1, swing2 float64
	twistMin       float64
	twistMax       float64
	hingeMin       float64
	hingeMax       float64
}

// ragdollTrace is what tests read of every recorded frame.
type RagdollTrace struct {
	Pos    [][]V3 `json:"-" yaml:"-" xml:"-"`
	Rot    [][]animcore.Quat64
	Lowest []float64 `json:"-" yaml:"-" xml:"-"`
}

// BakeRagdoll simulates o.Rig on NSGo Game's physics3d as Blender simulates a rigid body per bone held by rigid body constraints, and bakes the bodies' motion back onto their bones as a new clip o.ClipName of bone rotations and root translations (Bake To Keyframes), keeping the model's other clips.
func BakeRagdoll(glb []byte, o RagdollBakeOptions) ([]byte, RagdollBakeReport, error) {
	out, rep, _, err := InternalBakeRagdoll(glb, o)
	return out, rep, err
}

func InternalBakeRagdoll(glb []byte, o RagdollBakeOptions) ([]byte, RagdollBakeReport, *RagdollTrace, error) {
	rep := RagdollBakeReport{Clip: o.ClipName, FromClip: o.FromClip, FromTime: o.FromTime, FPS: o.FPS, Substeps: o.Substeps, SettledAt: -1}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.FPS < 1 || o.FPS > animcore.MaxFPS:
		return nil, rep, nil, fmt.Errorf("fps must be 1..%d, got %d", animcore.MaxFPS, o.FPS)
	case o.Substeps < 1 || o.Substeps > 1000:
		return nil, rep, nil, fmt.Errorf("substeps must be 1..1000, got %d", o.Substeps)
	case !finite(o.Duration) || o.Duration <= 0:
		return nil, rep, nil, fmt.Errorf("duration must be > 0, got %v", o.Duration)
	case !finite(o.BlendIn) || o.BlendIn < 0:
		return nil, rep, nil, fmt.Errorf("blend-in must be >= 0, got %v", o.BlendIn)
	case !finite(o.Motor) || o.Motor < 0 || o.Motor > 1:
		return nil, rep, nil, fmt.Errorf("motor must be in [0, 1], got %v", o.Motor)
	case !finite(o.FromTime) || o.FromTime < 0:
		return nil, rep, nil, fmt.Errorf("from-time must be >= 0, got %v", o.FromTime)
	case strings.TrimSpace(o.ClipName) == "":
		return nil, rep, nil, errors.New("the baked clip needs a name")
	case len(o.Rig.Bodies) == 0:
		return nil, rep, nil, errors.New("the ragdoll rig has no bodies")
	}
	if o.FromClip == "" && (o.FromTime != 0 || o.BlendIn != 0) {
		return nil, rep, nil, errors.New("from-time and blend-in need a source clip")
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, nil, fmt.Errorf("load glb: %w", err)
	}
	if animcore.FindAnimationIndex(doc, o.ClipName) >= 0 {
		return nil, rep, nil, fmt.Errorf("the model already has a clip %q; choose another clip name", o.ClipName)
	}
	var src *gltf.Animation
	var clipEnd float64
	if o.FromClip != "" {
		ai := animcore.FindClipIndex(doc, o.FromClip)
		if ai < 0 {
			return nil, rep, nil, diag.Usagef("the model has no clip %q (it has %v)", o.FromClip, animcore.AvailableClipNames(doc))
		}
		src = &doc.Animations[ai]
		clipEnd = animcore.AsliceAnimDuration(*src)
		if o.FromTime > clipEnd+1e-6 {
			return nil, rep, nil, fmt.Errorf("from-time %gs is past the end of clip %q (%gs)", o.FromTime, o.FromClip, animcore.R6(clipEnd))
		}
	}
	srcTime := func(t float64) float32 { return float32(min(o.FromTime+t, clipEnd)) }

	nodeByName := map[string]int{}
	for i, nd := range doc.Nodes {
		if _, dup := nodeByName[nd.Name]; dup {
			nodeByName[nd.Name] = -1
			continue
		}
		nodeByName[nd.Name] = i
	}

	// Bodies, at the rest pose, in the rig's order.
	rest := NewDrvPose(doc)
	rest.Reset()
	h := time.Duration(math.Round(float64(time.Second) / float64(o.FPS*o.Substeps)))
	hs := h.Seconds()
	world := physics3d.NewWorld()
	world.Gravity = physics3d.Vec3{Y: -9.81}
	world.SolverIterations = ragdollIterations
	world.Substeps = 1
	bodies := make([]*ragdollSimBody, len(o.Rig.Bodies))
	bodyByBone := map[string]int{}
	for i, rb := range o.Rig.Bodies {
		if _, dup := bodyByBone[rb.Bone]; dup {
			return nil, rep, nil, fmt.Errorf("the rig has two bodies for bone %q", rb.Bone)
		}
		node, ok := nodeByName[rb.Bone]
		switch {
		case !ok:
			return nil, rep, nil, fmt.Errorf("the rig's bone %q is not a node of the model", rb.Bone)
		case node < 0:
			return nil, rep, nil, fmt.Errorf("the model has several nodes named %q", rb.Bone)
		case doc.Nodes[node].MatrixNotTRS:
			return nil, rep, nil, fmt.Errorf("bone %q has a matrix that is not a translation, rotation and scale", rb.Bone)
		}
		shape, err := ragdollShape(rb)
		if err != nil {
			return nil, rep, nil, fmt.Errorf("body %q: %w", rb.Bone, err)
		}
		if !finite(rb.Mass) || rb.Mass <= 0 {
			return nil, rep, nil, fmt.Errorf("body %q: mass must be > 0, got %v", rb.Bone, rb.Mass)
		}
		rot := animcore.Quat64{X: rb.Rotation[0], Y: rb.Rotation[1], Z: rb.Rotation[2], W: rb.Rotation[3]}.Norm()
		b := physics3d.NewDynamicBody(shape, ragdollVec(rb.Center), float32(rb.Mass))
		b.Tag = rb.Bone
		b.Rot = physQuat64(rot)
		b.Friction = ragdollFriction
		b.LinearDamping = ragdollLinearDamping
		b.AngularDamping = ragdollAngularDamping
		b.AllowSleep = true
		jp, jq, _ := MatDecompose(rest.WorldMatrix(node))
		inv := QuatConj64(jq)
		bodies[i] = &ragdollSimBody{
			src: rb, node: node, body: world.AddBody(b), root: true,
			offPos: RotateV3(inv, V3sub(rb.Center, jp)),
			offRot: QuatMul64(inv, rot).Norm(),
		}
		bodyByBone[rb.Bone] = i
	}
	if o.Ground {
		g := physics3d.NewStaticBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: ragdollGroundHalf, Y: 1, Z: ragdollGroundHalf}}), physics3d.Vec3{Y: float32(o.GroundY) - 1})
		g.Tag = "ground"
		g.Friction = ragdollFriction
		world.AddBody(g)
	}
	if len(o.Colliders) > 0 {
		verts := make([]physics3d.Vec3, 0, 3*len(o.Colliders))
		idx := make([]uint32, 0, 3*len(o.Colliders))
		for _, tri := range o.Colliders {
			for _, p := range tri {
				idx = append(idx, uint32(len(verts)))
				verts = append(verts, ragdollVec(p))
			}
		}
		tm := physics3d.NewTriMeshCollider(verts, idx)
		tm.Tag = "colliders"
		tm.Friction = ragdollFriction
		world.AddTriMesh(tm)
	}

	// Joints, built while every body rests so their angles count from the rest pose.
	joints := make([]*ragdollSimJoint, 0, len(o.Rig.Joints))
	for _, rj := range o.Rig.Joints {
		pi, okP := bodyByBone[rj.Parent]
		ci, okC := bodyByBone[rj.Child]
		if !okP || !okC {
			return nil, rep, nil, fmt.Errorf("joint %s-%s joins a bone with no body", rj.Parent, rj.Child)
		}
		if pi == ci {
			return nil, rep, nil, fmt.Errorf("joint %s-%s joins a body to itself", rj.Parent, rj.Child)
		}
		if !bodies[ci].root {
			return nil, rep, nil, fmt.Errorf("bone %q is the child of two joints", rj.Child)
		}
		j, err := newRagdollJoint(rj, bodies, pi, ci)
		if err != nil {
			return nil, rep, nil, err
		}
		bodies[ci].root = false
		world.AddJoint(j.joint())
		joints = append(joints, j)
	}
	ignore := func(a, b int) { world.IgnoreCollision(bodies[a].body, bodies[b].body) }
	for _, p := range o.Rig.IgnorePairs {
		a, okA := bodyByBone[p[0]]
		b, okB := bodyByBone[p[1]]
		if okA && okB && a != b {
			ignore(a, b)
		}
	}
	// Fitted colliders overlap where limbs meet the torso; bodies touching at rest never collide, or they would push the rig apart.
	for a := range bodies {
		for b := a + 1; b < len(bodies); b++ {
			if ragdollTouching(bodies[a].body, bodies[b].body) {
				ignore(a, b)
			}
		}
	}
	for _, imp := range o.Impulses {
		if _, ok := bodyByBone[imp.Bone]; !ok {
			return nil, rep, nil, fmt.Errorf("impulse bone %q has no body; bodies are %s", imp.Bone, ragdollBodyNames(bodies))
		}
	}

	// Bones keyed in depth order, so each bone's parent is posed before it.
	order := make([]int, len(bodies))
	for i := range order {
		order[i] = i
	}
	depth := func(n int) int {
		d := 0
		for p := doc.Nodes[n].Parent; p >= 0 && d <= len(doc.Nodes); p = doc.Nodes[p].Parent {
			d++
		}
		return d
	}
	slices.SortStableFunc(order, func(a, b int) int { return depth(bodies[a].node) - depth(bodies[b].node) })
	rootBody := -1
	for _, i := range order {
		if bodies[i].root {
			rootBody = i
			break
		}
	}
	if rootBody < 0 {
		return nil, rep, nil, errors.New("the rig's joints form a loop with no root body")
	}
	rep.Root = bodies[rootBody].src.Bone

	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	addKey := func(k key) {
		if !slices.Contains(driven, k) {
			driven = append(driven, k)
		}
	}
	for _, i := range order {
		addKey(key{bodies[i].node, gltf.PathRotation})
		if bodies[i].root {
			addKey(key{bodies[i].node, gltf.PathTranslation})
		}
	}
	if src != nil {
		for _, ch := range src.Channels {
			if ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) && ch.Path != gltf.PathWeights && len(ch.Times) > 0 && ch.Stride > 0 {
				addKey(key{ch.TargetNode, ch.Path})
			}
		}
	}
	slices.SortStableFunc(driven, func(a, b key) int {
		if a.node != b.node {
			return a.node - b.node
		}
		return strings.Compare(string(a.path), string(b.path))
	})

	// posed fills p with the source clip at t (the rest pose without one).
	posed := func(p *DrvPose, t float32) {
		p.Reset()
		if src == nil {
			return
		}
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			p.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, t))
		}
	}
	// raw is the source clip's exact values of every driven key at t, the rest values where the clip keys none.
	raw := func(t float32) [][]float32 {
		vals := make([][]float32, len(driven))
		for i, k := range driven {
			nd := doc.Nodes[k.node]
			switch k.path {
			case gltf.PathTranslation:
				vals[i] = []float32{nd.Translation.X, nd.Translation.Y, nd.Translation.Z}
			case gltf.PathScale:
				vals[i] = []float32{nd.Scale.X, nd.Scale.Y, nd.Scale.Z}
			default:
				vals[i] = []float32{nd.Rotation.X, nd.Rotation.Y, nd.Rotation.Z, nd.Rotation.W}
			}
		}
		if src == nil {
			return vals
		}
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			if i := slices.Index(driven, key{ch.TargetNode, ch.Path}); i >= 0 {
				vals[i] = animcore.SampleOrigChannelFlat(ch, t)
			}
		}
		return vals
	}
	// bodyPoses returns every body's world pose in the bone pose p.
	bodyPoses := func(p *DrvPose) ([]V3, []animcore.Quat64) {
		pos, rot := make([]V3, len(bodies)), make([]animcore.Quat64, len(bodies))
		for i, b := range bodies {
			jp, jq, _ := MatDecompose(p.WorldMatrix(b.node))
			pos[i] = V3add(jp, RotateV3(jq, b.offPos))
			rot[i] = QuatMul64(jq, b.offRot).Norm()
		}
		return pos, rot
	}

	// Start pose and velocities.
	if src != nil {
		cur := NewDrvPose(doc)
		posed(cur, srcTime(0))
		p0, q0 := bodyPoses(cur)
		dt := 1 / float64(o.FPS)
		t1 := o.FromTime + dt
		sign := 1.0
		if t1 > clipEnd {
			t1, sign = o.FromTime-dt, -1
		}
		var p1 []V3
		var q1 []animcore.Quat64
		if t1 >= 0 && clipEnd > 0 {
			next := NewDrvPose(doc)
			posed(next, float32(t1))
			p1, q1 = bodyPoses(next)
		}
		for i, b := range bodies {
			b.body.Pos, b.body.Rot = ragdollVec(p0[i]), physQuat64(q0[i])
			if p1 == nil {
				continue
			}
			v := V3scale(V3sub(p1[i], p0[i]), sign/dt)
			b.body.Vel = ragdollVec(v)
			w := physics3d.AngularVelocityBetween(physQuat64(q0[i]), physQuat64(q1[i]), float32(dt))
			b.body.AngVel = w.Scale(float32(sign))
		}
	}
	if o.Seed != 0 {
		rng := rand.New(rand.NewPCG(uint64(o.Seed), 0x9e3779b97f4a7c15))
		for _, b := range bodies {
			j := physics3d.Vec3{X: float32(rng.Float64()*2 - 1), Y: float32(rng.Float64()*2 - 1), Z: float32(rng.Float64()*2 - 1)}
			b.body.AngVel = b.body.AngVel.Add(j.Scale(ragdollJitter))
		}
	}
	for _, imp := range o.Impulses {
		bodies[bodyByBone[imp.Bone]].body.ApplyImpulse(ragdollVec(imp.Impulse))
	}

	// Motor targets: each joint's relative rotation in the source pose.
	targetPose := NewDrvPose(doc)
	motorTargets := func(t float64) []animcore.Quat64 {
		posed(targetPose, srcTime(t))
		_, rot := bodyPoses(targetPose)
		rel := make([]animcore.Quat64, len(joints))
		for k, j := range joints {
			rel[k] = QuatMul64(QuatConj64(rot[j.parent]), rot[j.child]).Norm()
		}
		return rel
	}
	drive := func(target []animcore.Quat64) {
		wn := ragdollMotorFrequency * o.Motor
		for k, j := range joints {
			p, c := bodies[j.parent].body, bodies[j.child].body
			qp, qc := quat64From(p.Rot), quat64From(c.Rot)
			rel := QuatMul64(QuatConj64(qp), qc)
			e := QuatLog64(QuatMul64(target[k], QuatConj64(rel)).Norm())
			errW := RotateV3(qp, e)
			relW := v3From(c.AngVel.Sub(p.AngVel))
			ip, ic := 1/float64(p.InvInertia), 1/float64(c.InvInertia)
			ieff := ip * ic / (ip + ic)
			imp := V3scale(V3sub(V3scale(errW, wn*wn), V3scale(relW, 2*wn)), ieff*hs)
			c.ApplyAngularImpulse(ragdollVec(imp))
			p.ApplyAngularImpulse(ragdollVec(V3scale(imp, -1)))
		}
	}

	frames := max(1, int(math.Round(o.Duration*float64(o.FPS))))
	trace := &RagdollTrace{}
	sim := NewDrvPose(doc)
	values := make([][]float32, len(driven))
	times := make([]float32, 0, frames+1)
	rep.LowestPoint = math.Inf(1)
	sleptAt := -1
	record := func(f int) {
		t := float64(f) / float64(o.FPS)
		times = append(times, float32(t))
		pos, rot := make([]V3, len(bodies)), make([]animcore.Quat64, len(bodies))
		lowest := math.Inf(1)
		for i, b := range bodies {
			pos[i], rot[i] = v3From(b.body.Pos), quat64From(b.body.Rot).Norm()
			bb := b.body.WorldShape().Bounds()
			lowest = min(lowest, float64(bb.Center.Y-bb.HalfExtents.Y))
		}
		trace.Pos, trace.Rot, trace.Lowest = append(trace.Pos, pos), append(trace.Rot, rot), append(trace.Lowest, lowest)
		rep.LowestPoint = min(rep.LowestPoint, lowest)
		for _, j := range joints {
			gap, excess := j.measure(pos, rot)
			rep.MaxJointGap = max(rep.MaxJointGap, gap)
			rep.MaxLimitExcessDeg = max(rep.MaxLimitExcessDeg, excess)
		}

		// Bodies back to bones: each bone's world pose from its body, made local under its parent as posed so far.
		posed(sim, srcTime(min(t, o.BlendIn)))
		for _, i := range order {
			b := bodies[i]
			jq := QuatMul64(rot[i], QuatConj64(b.offRot)).Norm()
			jp := V3sub(pos[i], RotateV3(jq, b.offPos))
			parent := identity16()
			if pn := doc.Nodes[b.node].Parent; pn >= 0 {
				parent = sim.WorldMatrix(pn)
			}
			_, pq, _ := MatDecompose(parent)
			lq := QuatMul64(QuatConj64(pq), jq).Norm()
			sim.Set(b.node, gltf.PathRotation, []float32{float32(lq.X), float32(lq.Y), float32(lq.Z), float32(lq.W)})
			if b.root {
				lp, ok := affineInvPoint(parent, jp)
				if !ok {
					lp = jp
				}
				sim.Set(b.node, gltf.PathTranslation, []float32{float32(lp[0]), float32(lp[1]), float32(lp[2])})
				if i == rootBody {
					if f == 0 {
						rep.RootStart = animclipedit.R6Vec3(jp)
					}
					rep.RootEnd = animclipedit.R6Vec3(jp)
				}
			}
		}
		w := 1.0
		if o.BlendIn > 0 && t < o.BlendIn {
			u := t / o.BlendIn
			w = u * u * (3 - 2*u)
		}
		var from [][]float32
		if w < 1 {
			from = raw(srcTime(t))
		}
		for k, d := range driven {
			v := sim.Get(d.node, d.path)
			switch {
			case w == 0:
				v = from[k]
			case w < 1 && d.path == gltf.PathRotation:
				a, b := animcore.ReadQuat64(from[k], 0).Norm(), animcore.ReadQuat64(v, 0)
				q := animcore.QuatSlerp64(a, b, w).Norm()
				v = []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
			case w < 1:
				for c := range v {
					v[c] = float32(float64(from[k][c]) + (float64(v[c])-float64(from[k][c]))*w)
				}
			}
			values[k] = append(values[k], v...)
		}
		asleep := true
		for _, b := range bodies {
			asleep = asleep && b.body.Sleeping
		}
		if !asleep {
			sleptAt = -1
		} else if sleptAt < 0 {
			sleptAt = f
		}
	}

	record(0)
	for f := 0; f < frames; f++ {
		var target []animcore.Quat64
		if o.Motor > 0 {
			target = motorTargets(float64(f) / float64(o.FPS))
		}
		for range o.Substeps {
			if target != nil {
				drive(target)
			}
			world.Step(h)
		}
		record(f + 1)
	}
	for _, b := range bodies {
		rep.FinalSpeed = max(rep.FinalSpeed, float64(b.body.Vel.Len()))
		rep.FinalAngularSpeed = max(rep.FinalAngularSpeed, float64(b.body.AngVel.Len()))
	}

	clip := animcore.AsliceClip{Name: o.ClipName}
	for k, d := range driven {
		ch := animcore.AsliceChannel{Node: d.node, Path: string(d.path), Interpolation: "LINEAR", Times: slices.Clone(times), Values: values[k], Stride: len(values[k]) / len(times)}
		if d.path == gltf.PathRotation {
			animcore.NormalizeAndUnwrapQuats(ch.Values)
		}
		clip.Channels = append(clip.Channels, ch)
	}
	entries := make([]animcore.AsliceAnimEntry, len(doc.Animations), len(doc.Animations)+1)
	for i := range doc.Animations {
		entries[i] = animcore.AsliceAnimEntry{KeepIndex: i, ExtrasFrom: -1}
	}
	entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clip})
	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, nil, fmt.Errorf("repack glb: %w", err)
	}

	rep.Duration = animcore.R6(float64(frames) / float64(o.FPS))
	rep.Keys = len(times)
	rep.Bodies, rep.Joints, rep.Channels = len(bodies), len(joints), len(driven)
	rep.SettledAt = sleptAt
	rep.MaxJointGap, rep.MaxLimitExcessDeg, rep.LowestPoint = animcore.R6(rep.MaxJointGap), animcore.R6(rep.MaxLimitExcessDeg), animcore.R6(rep.LowestPoint)
	rep.FinalSpeed, rep.FinalAngularSpeed = animcore.R6(rep.FinalSpeed), animcore.R6(rep.FinalAngularSpeed)
	return outGLB, rep, trace, nil
}

// ragdollTouching reports whether two bodies overlap or lie within ragdollTouchGap of each other.
func ragdollTouching(a, b *physics3d.Body) bool {
	_, _, d, overlap := physics3d.ClosestPoints(a.WorldShape(), b.WorldShape())
	return overlap || d <= ragdollTouchGap
}

// RagdollTouchingPairs returns the pairs of bodies, as indices into bodies with the lower first, that touch at rest: fitted colliders overlap where limbs meet the torso, and such a pair must never collide or it pushes the rig apart.
func RagdollTouchingPairs(bodies []RagdollBody) ([][2]int, error) {
	built := make([]*physics3d.Body, len(bodies))
	for i, rb := range bodies {
		shape, err := ragdollShape(rb)
		if err != nil {
			return nil, fmt.Errorf("body %q: %w", rb.Bone, err)
		}
		b := physics3d.NewDynamicBody(shape, ragdollVec(rb.Center), 1)
		b.Rot = physQuat64(animcore.Quat64{X: rb.Rotation[0], Y: rb.Rotation[1], Z: rb.Rotation[2], W: rb.Rotation[3]}.Norm())
		built[i] = &b
	}
	var out [][2]int
	for a := range built {
		for b := a + 1; b < len(built); b++ {
			if ragdollTouching(built[a], built[b]) {
				out = append(out, [2]int{a, b})
			}
		}
	}
	return out, nil
}

// ragdollShape builds b's collider centred on its body origin.
func ragdollShape(b RagdollBody) (physics3d.Shape, error) {
	pos := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 }
	switch b.Shape {
	case RagdollSphere:
		if !pos(b.Radius) {
			return physics3d.Shape{}, fmt.Errorf("sphere radius must be > 0, got %v", b.Radius)
		}
		return physics3d.SphereShape(physics3d.Sphere{Radius: float32(b.Radius)}), nil
	case RagdollCapsule:
		if !pos(b.Radius) || !pos(b.Height) {
			return physics3d.Shape{}, fmt.Errorf("capsule radius and height must be > 0, got %v and %v", b.Radius, b.Height)
		}
		half := float32(max(b.Height/2-b.Radius, 0))
		return physics3d.CapsuleShape(physics3d.Capsule{A: physics3d.Vec3{Y: -half}, B: physics3d.Vec3{Y: half}, Radius: float32(b.Radius)}), nil
	case RagdollBox:
		h := b.HalfExtents
		if !pos(h[0]) || !pos(h[1]) || !pos(h[2]) {
			return physics3d.Shape{}, fmt.Errorf("box half extents must be > 0, got %v", h)
		}
		return physics3d.BoxShape(physics3d.Box{HalfExtents: ragdollVec(h)}), nil
	}
	return physics3d.Shape{}, fmt.Errorf("shape must be %s, %s or %s, got %q", RagdollBox, RagdollSphere, RagdollCapsule, b.Shape)
}

// newRagdollJoint builds rj between the parent and child bodies, which rest at the pose the joint's angles count from.
func newRagdollJoint(rj RagdollJoint, bodies []*ragdollSimBody, pi, ci int) (*ragdollSimJoint, error) {
	name := rj.Parent + "-" + rj.Child
	finite := func(vs ...float64) bool {
		for _, v := range vs {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return false
			}
		}
		return true
	}
	axis := rj.Axis
	if !finite(axis[0], axis[1], axis[2], rj.Anchor[0], rj.Anchor[1], rj.Anchor[2]) || V3len(axis) < 1e-9 {
		return nil, fmt.Errorf("joint %s needs a finite anchor and a non-zero axis", name)
	}
	axis = V3scale(axis, 1/V3len(axis))
	rad := math.Pi / 180
	j := &ragdollSimJoint{
		src: rj, parent: pi, child: ci,
		swing1: rj.Swing1Deg * rad, swing2: rj.Swing2Deg * rad, twistMin: rj.TwistMinDeg * rad, twistMax: rj.TwistMaxDeg * rad,
	}
	j.hingeMin, j.hingeMax = -j.swing1, j.swing1
	if rj.Bend != nil {
		j.hingeMin, j.hingeMax = rj.Bend.MinDeg*rad, rj.Bend.MaxDeg*rad
		if !finite(rj.Bend.MinDeg, rj.Bend.MaxDeg) || j.hingeMin > j.hingeMax || j.hingeMin < -math.Pi || j.hingeMax > math.Pi {
			return nil, fmt.Errorf("joint %s has a bend range out of range", name)
		}
	}
	if !finite(rj.Swing1Deg, rj.Swing2Deg, rj.TwistMinDeg, rj.TwistMaxDeg) || j.swing1 < 0 || j.swing1 > math.Pi || j.twistMin > j.twistMax || j.twistMin < -math.Pi || j.twistMax > math.Pi {
		return nil, fmt.Errorf("joint %s has limits out of range", name)
	}
	a, b := bodies[pi].body, bodies[ci].body
	qa, qb := quat64From(a.Rot), quat64From(b.Rot)
	j.anchorP = RotateV3(QuatConj64(qa), V3sub(rj.Anchor, v3From(a.Pos)))
	j.anchorC = RotateV3(QuatConj64(qb), V3sub(rj.Anchor, v3From(b.Pos)))
	j.restRel = QuatMul64(QuatConj64(qa), qb).Norm()
	axA := ragdollVec(RotateV3(QuatConj64(qa), axis))
	switch rj.Type {
	case RagdollHinge:
		j.hinge = physics3d.NewHingeJoint(a, b, ragdollVec(j.anchorP), ragdollVec(j.anchorC), axA)
		j.hinge.EnableLimits, j.hinge.MinAngle, j.hinge.MaxAngle = true, float32(j.hingeMin), float32(j.hingeMax)
	case RagdollConeTwist:
		if j.swing2 < 0 || j.swing2 > math.Pi {
			return nil, fmt.Errorf("joint %s has limits out of range", name)
		}
		c := physics3d.NewSwingTwistJoint(a, b, ragdollVec(j.anchorP), ragdollVec(j.anchorC), axA)
		c.EnableSwingLimits = true
		c.SwingMin1, c.SwingMax1 = float32(-j.swing1), float32(j.swing1)
		c.SwingMin2, c.SwingMax2 = float32(-j.swing2), float32(j.swing2)
		c.EnableTwistLimits = true
		c.MinTwist, c.MaxTwist = float32(j.twistMin), float32(j.twistMax)
		j.cone = c
	default:
		return nil, fmt.Errorf("joint %s: type must be %s or %s, got %q", name, RagdollConeTwist, RagdollHinge, rj.Type)
	}
	return j, nil
}

func (j *ragdollSimJoint) joint() physics3d.Joint3D {
	if j.hinge != nil {
		return j.hinge
	}
	return j.cone
}

// measure returns how far apart the joint's anchors are in metres and how far past its limits it is in degrees, for bodies at pos and rot.
func (j *ragdollSimJoint) measure(pos []V3, rot []animcore.Quat64) (gap, excessDeg float64) {
	ap := V3add(pos[j.parent], RotateV3(rot[j.parent], j.anchorP))
	ac := V3add(pos[j.child], RotateV3(rot[j.child], j.anchorC))
	gap = V3len(V3sub(ap, ac))
	var excess float64
	if j.hinge != nil {
		a := float64(j.hinge.Angle())
		excess = max(0, a-j.hingeMax, j.hingeMin-a)
	} else {
		s1, s2 := j.cone.SwingAngles()
		a, b := float64(s1), float64(s2)
		if u := math.Hypot(a/max(j.swing1, 1e-9), b/max(j.swing2, 1e-9)); u > 1 {
			excess = math.Hypot(a, b) * (1 - 1/u)
		}
		tw := float64(j.cone.TwistAngle())
		excess = max(excess, tw-j.twistMax, j.twistMin-tw)
	}
	return gap, excess * 180 / math.Pi
}

func ragdollBodyNames(bodies []*ragdollSimBody) string {
	names := make([]string, len(bodies))
	for i, b := range bodies {
		names[i] = b.src.Bone
	}
	return strings.Join(names, ", ")
}

func ragdollVec(v V3) physics3d.Vec3 {
	return physics3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func v3From(v physics3d.Vec3) V3 { return V3{float64(v.X), float64(v.Y), float64(v.Z)} }

func physQuat64(q animcore.Quat64) physics3d.Quat {
	return physics3d.Quat{X: float32(q.X), Y: float32(q.Y), Z: float32(q.Z), W: float32(q.W)}
}

func quat64From(q physics3d.Quat) animcore.Quat64 {
	return animcore.Quat64{X: float64(q.X), Y: float64(q.Y), Z: float64(q.Z), W: float64(q.W)}
}

func identity16() [16]float64 {
	return [16]float64{0: 1, 5: 1, 10: 1, 15: 1}
}

// affineInvPoint maps the world point p into the frame of the column-major affine matrix m.
func affineInvPoint(m [16]float64, p V3) (V3, bool) {
	inv, ok := m3inv(m3of(m))
	if !ok {
		return V3{}, false
	}
	return m3vec(inv, V3{p[0] - m[12], p[1] - m[13], p[2] - m[14]}), true
}
