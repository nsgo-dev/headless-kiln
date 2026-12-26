package sceneboids

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// Rigid body types and collision shapes, named as Blender's Rigid Body panel names them.
const (
	RigidBodyActive  = "active"
	RigidBodyPassive = "passive"
	RigidBodyNone    = "none"

	RigidShapeBox     = "box"
	RigidShapeSphere  = "sphere"
	RigidShapeCapsule = "capsule"
	RigidShapeConvex  = "convex"
	RigidShapeMesh    = "mesh"
	// RigidShapeCompound fits one convex hull per drawing node beneath the body, as Blender's Compound Parent combines its children's shapes, so an L-shaped or hollow assembly does not collide as one hull.
	RigidShapeCompound = "compound"

	// RigidCollections is how many collision collections Blender's Rigid Body panel offers.
	RigidCollections = 20
)

// RigidBodyTypes and RigidBodyShapes list the accepted type and shape names.
var (
	RigidBodyTypes  = []string{RigidBodyActive, RigidBodyPassive, RigidBodyNone}
	RigidBodyShapes = []string{RigidShapeBox, RigidShapeSphere, RigidShapeCapsule, RigidShapeConvex, RigidShapeMesh, RigidShapeCompound}
)

// Blender's Rigid Body World and Rigid Body defaults.
const (
	DefaultRigidFPS            = 24
	DefaultRigidFrames         = 250
	DefaultRigidSubsteps       = 10
	DefaultRigidIterations     = 10
	DefaultRigidMass           = 1.0
	DefaultRigidFriction       = 0.5
	DefaultRigidLinearDamping  = 0.04
	DefaultRigidAngularDamping = 0.1
	// rigidHullVertices caps a convex shape's corners, as NSGo Game's default convex collider does.
	rigidHullVertices = physics3d.DefaultHullVertices
	// rigidMinHalf is the thinnest half extent a box keeps, so a plane still collides as a thin slab.
	rigidMinHalf = 1e-3
	// rigidGroundHalf is the half size of the -ground slab: wide and deep enough to act as an infinite floor while float32 keeps millimetres at its edge.
	rigidGroundHalf = 500
)

// RigidBodySettings is one node's resolved rigid body.
type RigidBodySettings struct {
	Type            string
	Shape           string
	Mass            float64
	Friction        float64
	Bounciness      float64
	LinearDamping   float64
	AngularDamping  float64
	Velocity        [3]float64
	AngularVelocity [3]float64
	// Animated makes a passive body follow its node's keys in the source clip, pushing active bodies as Blender's Animated checkbox does.
	Animated bool
	// Deactivation lets the body fall asleep once it rests.
	Deactivation bool
	// Collections are the 1-based collision collections the body is in; two bodies collide only when they share one, as in Blender. Empty means collection 1.
	Collections []int
	// Surface is the surface type contact events name for the body; empty takes the kiln_surface tag its materials carry most.
	Surface string
}

// RigidBodyRule overrides the settings of every node whose name matches the glob Match; later rules win.
type RigidBodyRule struct {
	Match           string      `yaml:"match" json:"match"`
	Type            string      `yaml:"type,omitempty" json:"type,omitempty"`
	Shape           string      `yaml:"shape,omitempty" json:"shape,omitempty"`
	Mass            *float64    `yaml:"mass,omitempty" json:"mass,omitempty"`
	Friction        *float64    `yaml:"friction,omitempty" json:"friction,omitempty"`
	Bounciness      *float64    `yaml:"bounciness,omitempty" json:"bounciness,omitempty"`
	LinearDamping   *float64    `yaml:"linearDamping,omitempty" json:"linearDamping,omitempty"`
	AngularDamping  *float64    `yaml:"angularDamping,omitempty" json:"angularDamping,omitempty"`
	Velocity        *[3]float64 `yaml:"velocity,omitempty" json:"velocity,omitempty"`
	AngularVelocity *[3]float64 `yaml:"angularVelocity,omitempty" json:"angularVelocity,omitempty"`
	Animated        *bool       `yaml:"animated,omitempty" json:"animated,omitempty"`
	Deactivation    *bool       `yaml:"deactivation,omitempty" json:"deactivation,omitempty"`
	Collections     []int       `yaml:"collections,omitempty" json:"collections,omitempty"`
	Surface         string      `yaml:"surface,omitempty" json:"surface,omitempty"`
}

// RigidBodySpec is a bodies file: per-node rules in order and the constraints between bodies.
type RigidBodySpec struct {
	Bodies      []RigidBodyRule       `yaml:"bodies"`
	Constraints []RigidConstraintRule `yaml:"constraints,omitempty"`
	// Fields are force fields acting on every active body.
	Fields []scenesculpt.ForceField `yaml:"fields,omitempty"`
}

// ParseRigidBodyRules decodes a bodies file and returns its rules; see ParseRigidBodySpec.
func ParseRigidBodyRules(data []byte) ([]RigidBodyRule, error) {
	f, err := ParseRigidBodySpec(data)
	return f.Bodies, err
}

// ParseRigidBodySpec decodes a bodies file, YAML or JSON, strictly: `bodies:` holds the rules in order, `constraints:` the constraints and `fields:` the force fields.
func ParseRigidBodySpec(data []byte) (RigidBodySpec, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f RigidBodySpec
	if err := dec.Decode(&f); err != nil {
		return RigidBodySpec{}, err
	}
	for i, r := range f.Bodies {
		if err := r.Validate(); err != nil {
			return RigidBodySpec{}, fmt.Errorf("bodies[%d]: %w", i, err)
		}
	}
	for i, c := range f.Constraints {
		if err := c.Validate(); err != nil {
			return RigidBodySpec{}, fmt.Errorf("constraints[%d]: %w", i, err)
		}
	}
	if err := scenesculpt.ValidateForceFields(f.Fields); err != nil {
		return RigidBodySpec{}, err
	}
	return f, nil
}

func (r RigidBodyRule) Validate() error {
	if strings.TrimSpace(r.Match) == "" {
		return errors.New("match is required")
	}
	if _, err := path.Match(r.Match, ""); err != nil {
		return fmt.Errorf("match %q: %w", r.Match, err)
	}
	if r.Type != "" && !slices.Contains(RigidBodyTypes, r.Type) {
		return fmt.Errorf("type must be one of %s, got %q", strings.Join(RigidBodyTypes, ", "), r.Type)
	}
	if r.Shape != "" && !slices.Contains(RigidBodyShapes, r.Shape) {
		return fmt.Errorf("shape must be one of %s, got %q", strings.Join(RigidBodyShapes, ", "), r.Shape)
	}
	check := func(name string, v *float64, lo, hi float64, loOpen bool) error {
		if v == nil {
			return nil
		}
		if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < lo || (loOpen && *v == lo) || *v > hi {
			return fmt.Errorf("%s out of range: %v", name, *v)
		}
		return nil
	}
	for _, c := range []struct {
		name   string
		v      *float64
		lo, hi float64
		open   bool
	}{
		{"mass", r.Mass, 0, math.MaxFloat32, true},
		{"friction", r.Friction, 0, math.MaxFloat32, false},
		{"bounciness", r.Bounciness, 0, 1, false},
		{"linearDamping", r.LinearDamping, 0, 1, false},
		{"angularDamping", r.AngularDamping, 0, 1, false},
	} {
		if err := check(c.name, c.v, c.lo, c.hi, c.open); err != nil {
			return err
		}
	}
	for _, v := range []*[3]float64{r.Velocity, r.AngularVelocity} {
		if v != nil && !scenecore3.Finite3(*v) {
			return fmt.Errorf("velocity must be finite, got %v", *v)
		}
	}
	if r.Collections != nil {
		if err := ValidateRigidCollections(r.Collections); err != nil {
			return fmt.Errorf("collections: %w", err)
		}
	}
	if r.Surface != "" {
		if err := ValidateRigidSurface(r.Surface); err != nil {
			return err
		}
	}
	return nil
}

// ValidateRigidCollections checks a non-empty list of collision collections, each in [1, RigidCollections].
func ValidateRigidCollections(c []int) error {
	if len(c) == 0 {
		return errors.New("needs at least one collection")
	}
	for _, n := range c {
		if n < 1 || n > RigidCollections {
			return fmt.Errorf("collection %d is outside 1 to %d", n, RigidCollections)
		}
	}
	return nil
}

// rigidLayer is the physics3d layer of collections; using it as both layer and mask makes two bodies collide exactly when they share a collection.
func rigidLayer(c []int) physics3d.LayerMask {
	if len(c) == 0 {
		return physics3d.LayerBit(0)
	}
	var m physics3d.LayerMask
	for _, n := range c {
		m |= physics3d.LayerBit(uint(n - 1))
	}
	return m
}

func (r RigidBodyRule) Apply(s *RigidBodySettings) {
	if r.Type != "" {
		s.Type = r.Type
	}
	if r.Shape != "" {
		s.Shape = r.Shape
	}
	setF := func(dst *float64, v *float64) {
		if v != nil {
			*dst = *v
		}
	}
	setF(&s.Mass, r.Mass)
	setF(&s.Friction, r.Friction)
	setF(&s.Bounciness, r.Bounciness)
	setF(&s.LinearDamping, r.LinearDamping)
	setF(&s.AngularDamping, r.AngularDamping)
	if r.Velocity != nil {
		s.Velocity = *r.Velocity
	}
	if r.AngularVelocity != nil {
		s.AngularVelocity = *r.AngularVelocity
	}
	if r.Animated != nil {
		s.Animated = *r.Animated
	}
	if r.Deactivation != nil {
		s.Deactivation = *r.Deactivation
	}
	if r.Collections != nil {
		s.Collections = slices.Clone(r.Collections)
	}
	if r.Surface != "" {
		s.Surface = r.Surface
	}
}

// RigidBodyOptions configures BakeRigidBodies: Defaults apply to every node before Rules.
type RigidBodyOptions struct {
	Defaults RigidBodySettings
	Rules    []RigidBodyRule
	Gravity  [3]float64
	FPS      int
	Frames   int
	Substeps int
	// Iterations is the solver's velocity and position passes per substep.
	Iterations int
	// Ground adds an invisible static floor whose top is at GroundY.
	Ground  bool
	GroundY float64
	// Explode, when set, gives every active body an impulse of Force newton-seconds away from it at the first frame, falling off with the square of the distance beyond one metre.
	Explode *[3]float64
	Force   float64
	// SourceClip names the clip animated passive bodies follow; empty takes the only one and fails when there are several.
	SourceClip string
	// ClipName names the baked clip.
	ClipName string
	// Constraints join bodies; Connect, when set, also links every touching pair of active bodies.
	Constraints []RigidConstraintRule
	Connect     *RigidConnect
	// Fields push every active body each substep with the force they put on its centre of mass, as Blender applies effectors to rigid bodies.
	Fields []scenesculpt.ForceField
	// Contacts, when set, records contact begins as clip events.
	Contacts *RigidContactOptions
}

// RigidBodyReport is one simulated node.
type RigidBodyReport struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Shape    string  `json:"shape"`
	Mass     float64 `json:"mass,omitempty"`
	Animated bool    `json:"animated,omitempty"`
	Keyed    bool    `json:"keyed"`
	Sleeping bool    `json:"sleeping,omitempty"`
	SleptAt  int     `json:"sleptAtFrame,omitempty"`
	// Collections appear only when a body is not in collection 1 alone.
	Collections []int `json:"collections,omitempty"`
	// Pieces is how many convex hulls a compound shape has.
	Pieces int `json:"pieces,omitempty"`
	// Surface is the surface type contact events name for the body, reported only when they are recorded.
	Surface string     `json:"surface,omitempty"`
	Start   [3]float64 `json:"start"`
	End     [3]float64 `json:"end"`
	EndRot  [4]float64 `json:"endRotation"`
}

// RigidBodyBake is a baked simulation: the clip with every active body's translation and rotation keys, and what each node did.
type RigidBodyBake struct {
	Animation scenemodel.GLBAnimation
	Bodies    []RigidBodyReport
	Active    int
	Passive   int
	// SettledAt is the first frame from which every active body sleeps to the end, or -1.
	SettledAt int
	// Constraints are the world's constraints in rule then connect order, Broken how many of them broke and Breaks the frames they broke in.
	Constraints []RigidConstraintReport
	Broken      int
	Breaks      []RigidBreakFrame
	// Contacts are the contact begins kept as the clip's events, in time order, with what the per-frame cap dropped; nil unless RigidBodyOptions.Contacts is set.
	Contacts *RigidContactReport
}

// rigidNode is a node that moves as one rigid body, carrying the geometry of every drawing node beneath it.
type rigidNode struct {
	name  string
	node  *scene3d.Node
	verts [][3]float64 // world space
	tris  [][3]uint32
	// pieces are the [start, end) ranges of verts each drawing node beneath it contributed, in draw order; a compound shape fits one hull per piece.
	pieces [][2]int
	// parts are the drawn parts beneath it with their triangle counts, which pick its surface.
	parts []rigidPart
}

type rigidPart struct {
	part *scenemodel.Part
	tris int
}

// rigidNodes returns the scene's candidate bodies in draw order: each drawing node with no drawing ancestor, so a model's glTF nodes and a scene's objects become bodies alike, and a drawing child moves with its parent.
func rigidNodes(b *scenemodel.Built) []*rigidNode {
	drawing := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) && len(d.Parts) > 0 {
			drawing[d.Node] = true
		}
	}
	var out []*rigidNode
	byNode := map[*scene3d.Node]*rigidNode{}
	names := map[string]int{}
	var jm []math3d.Mat4
	for _, d := range b.Drawables {
		if d == nil || !drawing[d.Node] {
			continue
		}
		top := d.Node
		for cur := d.Node.Parent(); cur != nil; cur = cur.Parent() {
			if drawing[cur] {
				top = cur
			}
		}
		rn := byNode[top]
		if rn == nil {
			name := top.Name
			if name == "" {
				name = fmt.Sprintf("node%d", len(out))
			}
			names[name]++
			if n := names[name]; n > 1 {
				name = fmt.Sprintf("%s#%d", name, n)
			}
			rn = &rigidNode{name: name, node: top}
			byNode[top] = rn
			out = append(out, rn)
		}
		start := len(rn.verts)
		for pi := range d.Parts {
			mesh := d.Parts[pi].Mesh
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			base := uint32(len(rn.verts))
			for _, p := range world {
				rn.verts = append(rn.verts, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			}
			n := len(world) / 3
			if len(mesh.Indices) >= 3 {
				n = len(mesh.Indices) / 3
			}
			rn.parts = append(rn.parts, rigidPart{part: &d.Parts[pi], tris: n})
			for t := range n {
				i0, i1, i2 := t*3, t*3+1, t*3+2
				if len(mesh.Indices) >= 3 {
					i0, i1, i2 = int(mesh.Indices[t*3]), int(mesh.Indices[t*3+1]), int(mesh.Indices[t*3+2])
				}
				if i0 >= len(world) || i1 >= len(world) || i2 >= len(world) {
					continue
				}
				rn.tris = append(rn.tris, [3]uint32{base + uint32(i0), base + uint32(i1), base + uint32(i2)})
			}
		}
		if end := len(rn.verts); end > start {
			rn.pieces = append(rn.pieces, [2]int{start, end})
		}
	}
	return out
}

// rigidSim is one node in the physics world.
type rigidSim struct {
	rn  *rigidNode
	set RigidBodySettings
	// shape is the resolved shape; offset is the body origin (its centre of mass) in the node's unscaled frame.
	shape  string
	offset physics3d.Vec3
	pieces int
	body   *physics3d.Body
	// mesh is the static collider of a passive mesh body, which has no body.
	mesh *physics3d.TriMeshCollider
	// parent is the rest world transform of the node's parent, which local keys are relative to.
	parent  math3d.Transform
	track   *nodeTrack
	sleptAt int
	pos     []math3d.Vec3
	rot     []math3d.Quat
}

func rigidVec(v [3]float64) physics3d.Vec3 {
	return physics3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func physQuat(q math3d.Quat) physics3d.Quat {
	return physics3d.Quat{X: q.X, Y: q.Y, Z: q.Z, W: q.W}
}

// rigidShape builds the kind of collider around local, points in the node's unscaled world frame (origin at the node, axes along its rotation) and returns it with the body origin in that frame.
func rigidShape(kind string, local []physics3d.Vec3) (physics3d.Shape, physics3d.Vec3, string, error) {
	lo := physics3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
	hi := physics3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for _, p := range local {
		lo = physics3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = physics3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	center := lo.Add(hi).Scale(0.5)
	half := hi.Sub(lo).Scale(0.5)
	switch kind {
	case RigidShapeConvex:
		pts := make([]physics3d.Vec3, len(local))
		for i, p := range local {
			pts[i] = p.Sub(center)
		}
		h, err := physics3d.NewConvexHull(pts, rigidHullVertices)
		if errors.Is(err, physics3d.ErrDegenerateHull) {
			// A flat or linear node has no hull; it collides as a thin box, as Blender's convex shape of a plane does.
			return rigidShape(RigidShapeBox, local)
		}
		if err != nil {
			return physics3d.Shape{}, physics3d.Vec3{}, "", err
		}
		h = h.Recentered()
		off := center.Add(h.Center)
		h.Center = physics3d.Vec3{}
		return physics3d.ConvexHullShape(h), off, kind, nil
	case RigidShapeSphere:
		r := max(half.X, half.Y, half.Z, rigidMinHalf)
		return physics3d.SphereShape(physics3d.Sphere{Radius: r}), center, kind, nil
	case RigidShapeCapsule:
		// The capsule runs along the longest axis of the node's bounds, its radius the larger of the other two half extents.
		axis := physics3d.Vec3{Y: 1}
		long, r := half.Y, max(half.X, half.Z)
		if half.X >= half.Y && half.X >= half.Z {
			axis, long, r = physics3d.Vec3{X: 1}, half.X, max(half.Y, half.Z)
		} else if half.Z > half.Y {
			axis, long, r = physics3d.Vec3{Z: 1}, half.Z, max(half.X, half.Y)
		}
		r = max(r, rigidMinHalf)
		seg := max(long-r, 0)
		return physics3d.CapsuleShape(physics3d.Capsule{A: axis.Scale(-seg), B: axis.Scale(seg), Radius: r}), center, kind, nil
	default:
		half = physics3d.Vec3{X: max(half.X, rigidMinHalf), Y: max(half.Y, rigidMinHalf), Z: max(half.Z, rigidMinHalf)}
		return physics3d.BoxShape(physics3d.Box{HalfExtents: half}), center, RigidShapeBox, nil
	}
}

// rigidCompound fits one convex hull to each piece of local, points in the node's unscaled world frame, and returns them as a compound shape whose origin is its centre of mass, with that origin in the frame and the hull count. Pieces share the body's mass by volume.
func rigidCompound(local []physics3d.Vec3, pieces [][2]int) (physics3d.Shape, physics3d.Vec3, int, error) {
	children := make([]physics3d.CompoundChild, 0, len(pieces))
	for _, pc := range pieces {
		hull, off, _, err := rigidShape(RigidShapeConvex, local[pc[0]:pc[1]])
		if err != nil {
			return physics3d.Shape{}, physics3d.Vec3{}, 0, err
		}
		children = append(children, physics3d.CompoundChild{Shape: hull, Offset: off, Rot: physics3d.QuatIdentity()})
	}
	if len(children) == 0 {
		return physics3d.Shape{}, physics3d.Vec3{}, 0, errors.New("compound shape needs geometry")
	}
	com := physics3d.ComputeCompoundMassProperties(children, 1).CenterOfMass
	for i := range children {
		children[i].Offset = children[i].Offset.Sub(com)
	}
	return physics3d.CompoundShape(children...), com, len(children), nil
}

// blenderDamping converts Blender's damping, the fraction of velocity lost per second, into physics3d's per-substep 1/(1+d*dt) factor at substep h.
func blenderDamping(d, h float64) float32 {
	if d <= 0 {
		return 0
	}
	if d >= 1 {
		return 1e6
	}
	return float32((math.Pow(1-d, -h) - 1) / h)
}

// BakeRigidBodies simulates sc's nodes as a Blender Rigid Body World on NSGo Game's physics3d and bakes every active body's motion into one clip of translation and rotation keys, one per frame from frame 0 to opts.Frames (Bake To Keyframes).
func BakeRigidBodies(sc *sceneclothedit1.Scene, opts RigidBodyOptions) (*RigidBodyBake, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: rigidbody needs a built scene")
	}
	if opts.FPS <= 0 || opts.Frames <= 0 || opts.Substeps <= 0 || opts.Iterations <= 0 {
		return nil, errors.New("scene: rigidbody needs positive fps, frames, substeps and iterations")
	}
	if err := scenesculpt.ValidateForceFields(opts.Fields); err != nil {
		return nil, fmt.Errorf("scene: rigidbody %w", err)
	}
	if c := opts.Contacts; c != nil {
		if err := c.Validate(); err != nil {
			return nil, fmt.Errorf("scene: rigidbody contacts: %w", err)
		}
	}
	nodes := rigidNodes(sc.Built)
	if len(nodes) == 0 {
		return nil, errors.New("scene: rigidbody input draws no geometry")
	}

	matched := make([]int, len(opts.Rules))
	sims := make([]*rigidSim, 0, len(nodes))
	for _, rn := range nodes {
		set := opts.Defaults
		for i, r := range opts.Rules {
			if ok, _ := path.Match(r.Match, rn.name); ok {
				r.Apply(&set)
				matched[i]++
			}
		}
		if set.Type == RigidBodyNone {
			continue
		}
		if set.Type == RigidBodyActive && set.Shape == RigidShapeMesh {
			return nil, fmt.Errorf("scene: rigidbody %q: shape mesh is for passive bodies only", rn.name)
		}
		if set.Type == RigidBodyActive && set.Animated {
			return nil, fmt.Errorf("scene: rigidbody %q: only passive bodies can be animated", rn.name)
		}
		if set.Animated && set.Shape == RigidShapeMesh {
			return nil, fmt.Errorf("scene: rigidbody %q: an animated passive body cannot use shape mesh, which collides only where it rests", rn.name)
		}
		sims = append(sims, &rigidSim{rn: rn, set: set, sleptAt: -1})
	}
	for i, n := range matched {
		if n == 0 {
			return nil, fmt.Errorf("scene: rigidbody bodies[%d] (match %q) matches no node; nodes are %s", i, opts.Rules[i].Match, rigidNodeNames(nodes))
		}
	}

	var clip *scenemodel.GLBAnimation
	if opts.SourceClip != "" { // a wrong name fails even when no body follows the clip
		c, err := sourceClip(sc.Built, opts.FPS, opts.SourceClip)
		if err != nil {
			return nil, err
		}
		clip = c
	}
	for _, s := range sims {
		if !s.set.Animated {
			continue
		}
		if clip == nil {
			c, err := sourceClip(sc.Built, opts.FPS, opts.SourceClip)
			if err != nil {
				return nil, err
			}
			clip = c
		}
		s.track = newNodeTrack(clip, s.rn.node)
		if s.track == nil {
			return nil, fmt.Errorf("scene: rigidbody %q is animated but clip %q has no keys on it", s.rn.name, clip.Name)
		}
	}

	h := 1 / float64(opts.FPS) / float64(opts.Substeps)
	w := physics3d.NewWorld()
	w.Gravity = rigidVec(opts.Gravity)
	w.SolverIterations = opts.Iterations
	w.Substeps = 1
	var ground *physics3d.Body
	if opts.Ground {
		g := physics3d.NewStaticBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: rigidGroundHalf, Y: 1, Z: rigidGroundHalf}}), physics3d.Vec3{Y: float32(opts.GroundY) - 1})
		g.Tag = "ground"
		// The ground stands in for the world's floor, so every collection lands on it.
		g.Layer, g.Mask = physics3d.LayerAll, physics3d.LayerAll
		g.Friction = float32(opts.Defaults.Friction)
		g.Restitution = float32(opts.Defaults.Bounciness)
		ground = w.AddBody(g)
	}

	bake := &RigidBodyBake{SettledAt: -1}
	for _, s := range sims {
		wt := s.rn.node.WorldTransform()
		if p := s.rn.node.Parent(); p != nil {
			s.parent = p.WorldTransform()
		} else {
			s.parent = math3d.TransformIdentity()
		}
		rot := physQuat(wt.Rot.Norm())
		inv := rot.Conjugate()
		origin := physics3d.Vec3{X: wt.Pos.X, Y: wt.Pos.Y, Z: wt.Pos.Z}
		if s.set.Shape == RigidShapeMesh {
			verts := make([]physics3d.Vec3, len(s.rn.verts))
			for i, v := range s.rn.verts {
				verts[i] = rigidVec(v)
			}
			idx := make([]uint32, 0, 3*len(s.rn.tris))
			for _, t := range s.rn.tris {
				idx = append(idx, t[0], t[1], t[2])
			}
			tm := physics3d.NewTriMeshCollider(verts, idx)
			tm.Tag = s.rn.name
			tm.Friction = float32(s.set.Friction)
			tm.Restitution = float32(s.set.Bounciness)
			tm.Layer = rigidLayer(s.set.Collections)
			tm.Mask = tm.Layer
			w.AddTriMesh(tm)
			s.mesh = tm
			s.shape = RigidShapeMesh
			bake.Passive++
			continue
		}
		local := make([]physics3d.Vec3, len(s.rn.verts))
		for i, v := range s.rn.verts {
			local[i] = inv.RotateVec(rigidVec(v).Sub(origin))
		}
		var (
			shape physics3d.Shape
			off   physics3d.Vec3
			kind  string
			err   error
		)
		if s.set.Shape == RigidShapeCompound {
			shape, off, s.pieces, err = rigidCompound(local, s.rn.pieces)
			kind = RigidShapeCompound
		} else {
			shape, off, kind, err = rigidShape(s.set.Shape, local)
		}
		if err != nil {
			return nil, fmt.Errorf("scene: rigidbody %q: %w", s.rn.name, err)
		}
		s.shape, s.offset = kind, off
		pos := origin.Add(rot.RotateVec(off))
		var b physics3d.Body
		switch {
		case s.set.Type == RigidBodyActive:
			b = physics3d.NewDynamicBody(shape, pos, float32(s.set.Mass))
			b.LinearDamping = blenderDamping(s.set.LinearDamping, h)
			b.AngularDamping = blenderDamping(s.set.AngularDamping, h)
			b.Vel = rigidVec(s.set.Velocity)
			b.AngVel = rigidVec(s.set.AngularVelocity)
			b.AllowSleep = s.set.Deactivation
			bake.Active++
		case s.set.Animated:
			b = physics3d.Body{Shape: shape, Pos: pos, Kinematic: true}
			bake.Passive++
		default:
			b = physics3d.NewStaticBody(shape, pos)
			bake.Passive++
		}
		b.Tag = s.rn.name
		b.Rot = rot
		b.Friction = float32(s.set.Friction)
		b.Restitution = float32(s.set.Bounciness)
		b.Layer = rigidLayer(s.set.Collections)
		b.Mask = b.Layer
		s.body = w.AddBody(b)
	}
	if bake.Active == 0 {
		return nil, errors.New("scene: rigidbody has no active body to simulate")
	}
	joints, err := buildRigidConstraints(sims, opts.Constraints, opts.Connect, h)
	if err != nil {
		return nil, err
	}
	var contacts *rigidContacts
	if opts.Contacts != nil {
		contacts = newRigidContacts(sc.Built, *opts.Contacts, sims, ground)
	}
	jointIndex := make(map[physics3d.Joint3D]int, len(joints))
	for i, j := range joints {
		w.AddJoint(j.joint)
		jointIndex[j.joint] = i
	}

	if opts.Explode != nil && opts.Force != 0 {
		c := rigidVec(*opts.Explode)
		for _, s := range sims {
			if s.set.Type != RigidBodyActive {
				continue
			}
			d := s.body.WorldCenterOfMass().Sub(c)
			dist := d.Len()
			dir := physics3d.Vec3{Y: 1}
			if dist > 1e-6 {
				dir = d.Scale(1 / dist)
			}
			s.body.ApplyImpulse(dir.Scale(float32(opts.Force / max(1, float64(dist*dist)))))
		}
	}

	record := func() {
		for _, s := range sims {
			if s.set.Type != RigidBodyActive {
				continue
			}
			p, q := s.body.Pos.Sub(s.body.Rot.RotateVec(s.offset)), s.body.Rot.Norm()
			lp, lq := s.toLocal(math3d.Vec3{X: p.X, Y: p.Y, Z: p.Z}, math3d.Quat{X: q.X, Y: q.Y, Z: q.Z, W: q.W})
			if n := len(s.rot); n > 0 && s.rot[n-1].Dot(lq) < 0 {
				lq = math3d.Quat{X: -lq.X, Y: -lq.Y, Z: -lq.Z, W: -lq.W}
			}
			s.pos = append(s.pos, lp)
			s.rot = append(s.rot, lq)
		}
	}
	drive := func(t0, t1 float64) {
		for _, s := range sims {
			if s.track == nil {
				continue
			}
			p0, q0 := s.drivenPose(t0)
			p1, q1 := s.drivenPose(t1)
			s.body.Pos, s.body.Rot = p0, q0
			s.body.Vel = p1.Sub(p0).Scale(float32(1 / (t1 - t0)))
			s.body.AngVel = physics3d.AngularVelocityBetween(q0, q1, float32(t1-t0))
		}
	}

	push := func(t float64) {
		if len(opts.Fields) == 0 {
			return
		}
		for _, s := range sims {
			if s.set.Type != RigidBodyActive {
				continue
			}
			c, v := s.body.WorldCenterOfMass(), s.body.Vel
			f := scenesculpt.ForceFieldsAt(opts.Fields, [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}, t)
			if f != ([3]float64{}) {
				s.body.ApplyImpulse(rigidVec(scenesculpt.Scale3(f, h)))
			}
		}
	}

	step := time.Duration(math.Round(h * float64(time.Second)))
	times := make([]float32, 0, opts.Frames+1)
	times = append(times, 0)
	record()
	for f := 0; f < opts.Frames; f++ {
		for sub := 0; sub < opts.Substeps; sub++ {
			t := float64(f)/float64(opts.FPS) + float64(sub)*h
			drive(t, t+h)
			push(t)
			if contacts != nil {
				contacts.before()
			}
			w.Step(step)
			if contacts != nil {
				contacts.after(w.ContactEvents(), t+h, f+1)
			}
			for _, ev := range w.JointBreakEvents() {
				i := jointIndex[ev.Joint]
				r := &joints[i].report
				r.BrokeAt = f + 1
				r.Impulse = scenescatter.Round6(float64(max(ev.Force.Len(), ev.Torque.Len())) * h)
				if n := len(bake.Breaks); n == 0 || bake.Breaks[n-1].Frame != f+1 {
					bake.Breaks = append(bake.Breaks, RigidBreakFrame{Frame: f + 1})
				}
				br := &bake.Breaks[len(bake.Breaks)-1]
				br.Count++
				br.Constraints = append(br.Constraints, i)
				bake.Broken++
			}
		}
		if contacts != nil {
			contacts.endFrame()
		}
		times = append(times, float32(float64(f+1)/float64(opts.FPS)))
		record()
		for _, s := range sims {
			if s.set.Type != RigidBodyActive {
				continue
			}
			if !s.body.Sleeping {
				s.sleptAt = -1
			} else if s.sleptAt < 0 {
				s.sleptAt = f + 1
			}
		}
	}

	bake.Animation = scenemodel.GLBAnimation{Name: opts.ClipName, Times: times}
	allAsleep := true
	for _, s := range sims {
		r := RigidBodyReport{Name: s.rn.name, Type: s.set.Type, Shape: s.shape, Animated: s.set.Animated, Pieces: s.pieces}
		if c := s.set.Collections; len(c) > 0 && !slices.Equal(c, []int{1}) {
			r.Collections = c
		}
		if contacts != nil {
			r.Surface = contacts.surfaceOf(s)
		}
		wt := s.rn.node.WorldTransform()
		r.Start = [3]float64{scenescatter.Round6(float64(wt.Pos.X)), scenescatter.Round6(float64(wt.Pos.Y)), scenescatter.Round6(float64(wt.Pos.Z))}
		r.End = r.Start
		q := wt.Rot.Norm()
		r.EndRot = [4]float64{scenescatter.Round6(float64(q.X)), scenescatter.Round6(float64(q.Y)), scenescatter.Round6(float64(q.Z)), scenescatter.Round6(float64(q.W))}
		if s.set.Type == RigidBodyActive {
			r.Mass = s.set.Mass
			r.Keyed = true
			r.Sleeping = s.body.Sleeping
			if s.sleptAt >= 0 {
				r.SleptAt = s.sleptAt
			} else {
				allAsleep = false
			}
			p, q := s.body.Pos.Sub(s.body.Rot.RotateVec(s.offset)), s.body.Rot.Norm()
			r.End = [3]float64{scenescatter.Round6(float64(p.X)), scenescatter.Round6(float64(p.Y)), scenescatter.Round6(float64(p.Z))}
			r.EndRot = [4]float64{scenescatter.Round6(float64(q.X)), scenescatter.Round6(float64(q.Y)), scenescatter.Round6(float64(q.Z)), scenescatter.Round6(float64(q.W))}
			bake.SettledAt = max(bake.SettledAt, s.sleptAt)
			bake.Animation.Channels = append(bake.Animation.Channels,
				scenemodel.GLBChannel{Node: s.rn.node, NodeName: s.rn.node.Name, Path: scenemodel.GLBPathTranslation, Translations: s.pos},
				scenemodel.GLBChannel{Node: s.rn.node, NodeName: s.rn.node.Name, Path: scenemodel.GLBPathRotation, Rotations: s.rot})
		}
		bake.Bodies = append(bake.Bodies, r)
	}
	if !allAsleep {
		bake.SettledAt = -1
	}
	for _, j := range joints {
		bake.Constraints = append(bake.Constraints, j.report)
	}
	if contacts != nil {
		bake.Contacts = contacts.report()
		bake.Animation.Events = contacts.clipEvents()
	}
	return bake, nil
}

// toLocal turns a world pose of s's node into its local translation and rotation under its parent's rest pose.
func (s *rigidSim) toLocal(p math3d.Vec3, q math3d.Quat) (math3d.Vec3, math3d.Quat) {
	pinv := s.parent.Rot.Norm().Inverse()
	d := pinv.RotateVec3(p.Sub(s.parent.Pos))
	sc := s.parent.Scale
	if sc.X != 0 && sc.Y != 0 && sc.Z != 0 {
		d = math3d.Vec3{X: d.X / sc.X, Y: d.Y / sc.Y, Z: d.Z / sc.Z}
	}
	return d, pinv.Mul(q).Norm()
}

// drivenPose is the body pose of an animated passive node at time t: its parent's rest pose times its keyed local pose, moved to the body origin.
func (s *rigidSim) drivenPose(t float64) (physics3d.Vec3, physics3d.Quat) {
	local := s.track.Sample(float32(t))
	world := s.parent.Mul(local)
	rot := physQuat(world.Rot.Norm())
	pos := physics3d.Vec3{X: world.Pos.X, Y: world.Pos.Y, Z: world.Pos.Z}
	return pos.Add(rot.RotateVec(s.offset)), rot
}

func rigidNodeNames(nodes []*rigidNode) string {
	names := make([]string, len(nodes))
	for i, n := range nodes {
		names[i] = n.name
	}
	return strings.Join(names, ", ")
}

// sourceClip returns the model clip name picks, by name or 0-based index, or the only one when it is empty, resampled at fps.
func sourceClip(b *scenemodel.Built, fps int, name string) (*scenemodel.GLBAnimation, error) {
	clips, _ := scenefbx.ModelClips(b, fps)
	var names []string
	for i := range clips {
		names = append(names, clips[i].Animation.Name)
	}
	if name == "" {
		switch len(clips) {
		case 0:
			return nil, errors.New("scene: rigidbody has animated passive bodies but the input has no clip")
		case 1:
			return &clips[0].Animation, nil
		}
		return nil, diag.Usagef("scene: rigidbody: the input has %d clips (%s); name the one animated passive bodies follow with -source-clip", len(clips), strings.Join(names, ", "))
	}
	if i := animclipsel.Find(names, name); i >= 0 {
		return &clips[i].Animation, nil
	}
	return nil, diag.Usagef("scene: rigidbody source clip %q not found (clips: %s)", name, strings.Join(names, ", "))
}

// nodeTrack samples one node's keyed translation and rotation in a clip, holding its rest values where the clip keys neither.
type nodeTrack struct {
	rest  math3d.Transform
	times []float32
	pos   []math3d.Vec3
	rot   []math3d.Quat
}

func newNodeTrack(a *scenemodel.GLBAnimation, n *scene3d.Node) *nodeTrack {
	tr := &nodeTrack{rest: n.Local, times: a.Times}
	for _, ch := range a.Channels {
		if ch.Node != n {
			continue
		}
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			tr.pos = ch.Translations
		case scenemodel.GLBPathRotation:
			tr.rot = ch.Rotations
		}
	}
	if tr.pos == nil && tr.rot == nil {
		return nil
	}
	return tr
}

func (tr *nodeTrack) Sample(t float32) math3d.Transform {
	out := tr.rest
	if len(tr.times) == 0 {
		return out
	}
	i, u := 0, float32(0)
	switch last := len(tr.times) - 1; {
	case t <= tr.times[0]:
	case t >= tr.times[last]:
		i = last
	default:
		i, _ = slices.BinarySearch(tr.times, t)
		i--
		if span := tr.times[i+1] - tr.times[i]; span > 0 {
			u = (t - tr.times[i]) / span
		}
	}
	j := min(i+1, len(tr.times)-1)
	if tr.pos != nil {
		a, b := tr.pos[i], tr.pos[j]
		out.Pos = a.Add(b.Sub(a).Scale(u))
	}
	if tr.rot != nil {
		out.Rot = tr.rot[i].Slerp(tr.rot[j], u)
	}
	return out
}
