package scene

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/physics3d"
)

// Rigid body constraint types, named as Blender's Rigid Body Constraint panel names them.
const (
	RigidConstraintFixed         = "fixed"
	RigidConstraintPoint         = "point"
	RigidConstraintHinge         = "hinge"
	RigidConstraintSlider        = "slider"
	RigidConstraintPiston        = "piston"
	RigidConstraintGeneric       = "generic"
	RigidConstraintGenericSpring = "generic_spring"
	RigidConstraintMotor         = "motor"

	// RigidConnectAll links every touching pair; RigidConnectNearest keeps only the shortest links that still join each touching cluster, as Blender's Chain by Distance avoids redundant links.
	RigidConnectAll     = "all"
	RigidConnectNearest = "nearest"
)

// RigidConstraintTypes and RigidConnectPatterns list the accepted constraint type and connect pattern names.
var (
	RigidConstraintTypes = []string{RigidConstraintFixed, RigidConstraintPoint, RigidConstraintHinge, RigidConstraintSlider, RigidConstraintPiston, RigidConstraintGeneric, RigidConstraintGenericSpring, RigidConstraintMotor}
	RigidConnectPatterns = []string{RigidConnectAll, RigidConnectNearest}
)

// Blender's Rigid Body Constraint defaults.
const (
	DefaultRigidBreakThreshold  = 10.0
	DefaultRigidMotorMaxImpulse = 1.0
	// DefaultRigidConnectTolerance is the widest gap in metres at which Connect still treats two shards as touching.
	DefaultRigidConnectTolerance = 0.01
)

// RigidAxisRanges holds optional [min, max] limits per axis: an absent axis is free and [0, 0] locks it.
type RigidAxisRanges struct {
	X *[2]float64 `yaml:"x,omitempty" json:"x,omitempty"`
	Y *[2]float64 `yaml:"y,omitempty" json:"y,omitempty"`
	Z *[2]float64 `yaml:"z,omitempty" json:"z,omitempty"`
}

func (r *RigidAxisRanges) axes() [3]*[2]float64 {
	if r == nil {
		return [3]*[2]float64{}
	}
	return [3]*[2]float64{r.X, r.Y, r.Z}
}

// RigidSpring is one axis's spring toward its starting pose: stiffness in N/m (N*m/rad when angular) and damping in N*s/m (N*m*s/rad).
type RigidSpring struct {
	Stiffness float64 `yaml:"stiffness" json:"stiffness"`
	Damping   float64 `yaml:"damping,omitempty" json:"damping,omitempty"`
}

// RigidAxisSprings holds an optional spring per axis.
type RigidAxisSprings struct {
	X *RigidSpring `yaml:"x,omitempty" json:"x,omitempty"`
	Y *RigidSpring `yaml:"y,omitempty" json:"y,omitempty"`
	Z *RigidSpring `yaml:"z,omitempty" json:"z,omitempty"`
}

func (s RigidAxisSprings) axes() [3]*RigidSpring { return [3]*RigidSpring{s.X, s.Y, s.Z} }

// RigidSprings are a generic_spring constraint's linear and angular springs.
type RigidSprings struct {
	Linear  RigidAxisSprings `yaml:"linear,omitempty" json:"linear,omitempty"`
	Angular RigidAxisSprings `yaml:"angular,omitempty" json:"angular,omitempty"`
}

// RigidConstraintRule joins every body matching A to every body matching B, both globs on node names. Points and axes are in world space at frame 0; angles are radians.
type RigidConstraintRule struct {
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	A    string `yaml:"a" json:"a"`
	B    string `yaml:"b" json:"b"`
	Type string `yaml:"type" json:"type"`
	// Pivot defaults to A's node origin.
	Pivot *[3]float64 `yaml:"pivot,omitempty" json:"pivot,omitempty"`
	// Axis is the hinge axis (default +Y, Kiln's up as Blender's hinge turns about its up axis) or the slide, piston and motor axis (default +X).
	Axis     *[3]float64 `yaml:"axis,omitempty" json:"axis,omitempty"`
	Angle    *[2]float64 `yaml:"angle,omitempty" json:"angle,omitempty"`
	Distance *[2]float64 `yaml:"distance,omitempty" json:"distance,omitempty"`
	// Linear and Angular limit generic and generic_spring axes along world X, Y and Z.
	Linear  *RigidAxisRanges `yaml:"linear,omitempty" json:"linear,omitempty"`
	Angular *RigidAxisRanges `yaml:"angular,omitempty" json:"angular,omitempty"`
	Springs *RigidSprings    `yaml:"springs,omitempty" json:"springs,omitempty"`
	// Velocity (m/s) and AngularVelocity (rad/s) are a motor's targets along and about its axis, each driven with at most its max impulse per substep.
	Velocity          *float64 `yaml:"velocity,omitempty" json:"velocity,omitempty"`
	AngularVelocity   *float64 `yaml:"angularVelocity,omitempty" json:"angularVelocity,omitempty"`
	MaxImpulse        *float64 `yaml:"maxImpulse,omitempty" json:"maxImpulse,omitempty"`
	MaxAngularImpulse *float64 `yaml:"maxAngularImpulse,omitempty" json:"maxAngularImpulse,omitempty"`
	// Breakable constraints break once one substep's reaction impulse exceeds Threshold in N*s (N*m*s for torque).
	Breakable bool     `yaml:"breakable,omitempty" json:"breakable,omitempty"`
	Threshold *float64 `yaml:"threshold,omitempty" json:"threshold,omitempty"`
	// DisableCollisions, true unless set, stops the pair colliding with each other.
	DisableCollisions *bool `yaml:"disableCollisions,omitempty" json:"disableCollisions,omitempty"`
}

func (r RigidConstraintRule) validate() error {
	if !slices.Contains(RigidConstraintTypes, r.Type) {
		return fmt.Errorf("type must be one of %s, got %q", strings.Join(RigidConstraintTypes, ", "), r.Type)
	}
	for _, g := range []struct{ name, v string }{{"a", r.A}, {"b", r.B}} {
		if strings.TrimSpace(g.v) == "" {
			return fmt.Errorf("%s is required", g.name)
		}
		if _, err := path.Match(g.v, ""); err != nil {
			return fmt.Errorf("%s %q: %w", g.name, g.v, err)
		}
	}
	allowed := func(field string, set bool, types ...string) error {
		if set && !slices.Contains(types, r.Type) {
			return fmt.Errorf("%s applies to %s constraints, not %s", field, strings.Join(types, " and "), r.Type)
		}
		return nil
	}
	isMotor := r.Type == RigidConstraintMotor
	for _, c := range []error{
		allowed("axis", r.Axis != nil, RigidConstraintHinge, RigidConstraintSlider, RigidConstraintPiston, RigidConstraintMotor),
		allowed("angle", r.Angle != nil, RigidConstraintHinge, RigidConstraintPiston),
		allowed("distance", r.Distance != nil, RigidConstraintSlider, RigidConstraintPiston),
		allowed("linear", r.Linear != nil, RigidConstraintGeneric, RigidConstraintGenericSpring),
		allowed("angular", r.Angular != nil, RigidConstraintGeneric, RigidConstraintGenericSpring),
		allowed("springs", r.Springs != nil, RigidConstraintGenericSpring),
		allowed("velocity", r.Velocity != nil, RigidConstraintMotor),
		allowed("angularVelocity", r.AngularVelocity != nil, RigidConstraintMotor),
		allowed("maxImpulse", r.MaxImpulse != nil, RigidConstraintMotor),
		allowed("maxAngularImpulse", r.MaxAngularImpulse != nil, RigidConstraintMotor),
	} {
		if c != nil {
			return c
		}
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if r.Pivot != nil && !finite3(*r.Pivot) {
		return fmt.Errorf("pivot must be finite, got %v", *r.Pivot)
	}
	if r.Axis != nil {
		a := *r.Axis
		if !finite3(a) || a[0]*a[0]+a[1]*a[1]+a[2]*a[2] < 1e-12 {
			return fmt.Errorf("axis must be a finite non-zero vector, got %v", a)
		}
	}
	rng := func(name string, v *[2]float64) error {
		if v != nil && (!finite(v[0]) || !finite(v[1]) || v[0] > v[1]) {
			return fmt.Errorf("%s must be finite [min, max] with min <= max, got %v", name, *v)
		}
		return nil
	}
	if err := cmp.Or(rng("angle", r.Angle), rng("distance", r.Distance)); err != nil {
		return err
	}
	for i, ax := range []string{"x", "y", "z"} {
		if err := cmp.Or(rng("linear."+ax, r.Linear.axes()[i]), rng("angular."+ax, r.Angular.axes()[i])); err != nil {
			return err
		}
		if r.Springs == nil {
			continue
		}
		for _, sp := range []struct {
			kind string
			s    *RigidSpring
		}{{"linear", r.Springs.Linear.axes()[i]}, {"angular", r.Springs.Angular.axes()[i]}} {
			kind, s := sp.kind, sp.s
			if s != nil && (!finite(s.Stiffness) || !finite(s.Damping) || s.Stiffness < 0 || s.Damping < 0 || s.Stiffness+s.Damping == 0) {
				return fmt.Errorf("springs.%s.%s needs finite stiffness and damping >= 0, not both 0, got %+v", kind, ax, *s)
			}
		}
	}
	if r.Type == RigidConstraintGenericSpring && (r.Springs == nil || springCount(r.Springs) == 0) {
		return errors.New("generic_spring needs at least one spring")
	}
	if isMotor {
		if r.Velocity == nil && r.AngularVelocity == nil {
			return errors.New("motor needs velocity or angularVelocity")
		}
		for _, v := range []struct {
			name string
			v    *float64
			pos  bool
		}{{"velocity", r.Velocity, false}, {"angularVelocity", r.AngularVelocity, false}, {"maxImpulse", r.MaxImpulse, true}, {"maxAngularImpulse", r.MaxAngularImpulse, true}} {
			if v.v != nil && (!finite(*v.v) || (v.pos && *v.v <= 0)) {
				return fmt.Errorf("%s out of range: %v", v.name, *v.v)
			}
		}
	}
	if r.Threshold != nil {
		if !r.Breakable {
			return errors.New("threshold needs breakable: true")
		}
		if !finite(*r.Threshold) || *r.Threshold <= 0 {
			return fmt.Errorf("threshold must be > 0, got %v", *r.Threshold)
		}
	}
	return nil
}

func springCount(s *RigidSprings) int {
	n := 0
	lin, ang := s.Linear.axes(), s.Angular.axes()
	for k := range 3 {
		if lin[k] != nil {
			n++
		}
		if ang[k] != nil {
			n++
		}
	}
	return n
}

// RigidConnect is Blender's Connect operator: it links every pair of touching active bodies with a constraint of Type pivoting at their midpoint.
type RigidConnect struct {
	Type string
	// Threshold > 0 makes the links breakable at that impulse.
	Threshold float64
	Pattern   string
	// Tolerance is the widest gap in metres between two colliders that still counts as touching.
	Tolerance float64
}

// RigidConstraintReport is one constraint in the world.
type RigidConstraintReport struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	A         string  `json:"a"`
	B         string  `json:"b"`
	Threshold float64 `json:"breakingThreshold,omitempty"`
	// BrokeAt is the frame the constraint broke at and Impulse the substep reaction impulse that broke it.
	BrokeAt int     `json:"brokeAtFrame,omitempty"`
	Impulse float64 `json:"breakImpulse,omitempty"`
}

// RigidBreakFrame lists the constraints, by index into the bake's Constraints, that broke during one frame.
type RigidBreakFrame struct {
	Frame       int   `json:"frame"`
	Count       int   `json:"count"`
	Constraints []int `json:"constraints"`
}

// rigidJoint is one constraint added to the world.
type rigidJoint struct {
	report RigidConstraintReport
	joint  physics3d.Joint3D
}

// buildRigidConstraints resolves the rules and the connect operator into joints between sims' bodies, in rule order then connect order.
func buildRigidConstraints(sims []*rigidSim, rules []RigidConstraintRule, connect *RigidConnect, h float64) ([]*rigidJoint, error) {
	var bodies []*rigidSim
	for _, s := range sims {
		if s.body != nil {
			bodies = append(bodies, s)
		}
	}
	names := func() string {
		out := make([]string, len(bodies))
		for i, s := range bodies {
			out[i] = s.rn.name
		}
		return strings.Join(out, ", ")
	}
	var joints []*rigidJoint
	for i, r := range rules {
		match := func(field, glob string) ([]*rigidSim, error) {
			var out []*rigidSim
			for _, s := range bodies {
				if ok, _ := path.Match(glob, s.rn.name); ok {
					out = append(out, s)
				}
			}
			if len(out) == 0 {
				return nil, fmt.Errorf("scene: rigidbody constraints[%d] %s %q matches no rigid body; bodies are %s", i, field, glob, names())
			}
			return out, nil
		}
		as, err := match("a", r.A)
		if err != nil {
			return nil, err
		}
		bs, err := match("b", r.B)
		if err != nil {
			return nil, err
		}
		name := r.Name
		if name == "" {
			name = fmt.Sprintf("constraints[%d]", i)
		}
		seen := map[[2]*rigidSim]bool{}
		added := 0
		for _, sa := range as {
			for _, sb := range bs {
				if sa == sb || seen[[2]*rigidSim{sa, sb}] || seen[[2]*rigidSim{sb, sa}] {
					continue
				}
				if sa.set.Type != RigidBodyActive && sb.set.Type != RigidBodyActive {
					continue
				}
				seen[[2]*rigidSim{sa, sb}] = true
				j, err := newRigidJoint(r, sa, sb, h)
				if err != nil {
					return nil, fmt.Errorf("scene: rigidbody constraints[%d]: %w", i, err)
				}
				j.report.Name = name
				joints = append(joints, j)
				added++
			}
		}
		if added == 0 {
			return nil, fmt.Errorf("scene: rigidbody constraints[%d] joins no pair with an active body (a %q, b %q)", i, r.A, r.B)
		}
	}
	if connect != nil {
		pairs := touchingPairs(bodies, connect.Tolerance, connect.Pattern)
		for k, p := range pairs {
			sa, sb := bodies[p[0]], bodies[p[1]]
			ca, cb := sa.body.WorldCenterOfMass(), sb.body.WorldCenterOfMass()
			mid := ca.Add(cb).Scale(0.5)
			r := RigidConstraintRule{Type: connect.Type, Pivot: &[3]float64{float64(mid.X), float64(mid.Y), float64(mid.Z)}}
			if r.Type == RigidConstraintMotor {
				zero := 0.0
				r.Velocity = &zero
			}
			if connect.Threshold > 0 {
				r.Breakable, r.Threshold = true, &connect.Threshold
			}
			j, err := newRigidJoint(r, sa, sb, h)
			if err != nil {
				return nil, fmt.Errorf("scene: rigidbody connect: %w", err)
			}
			j.report.Name = fmt.Sprintf("connect[%d]", k)
			joints = append(joints, j)
		}
	}
	return joints, nil
}

// touchingPairs returns the index pairs of active bodies whose colliders lie within tol of each other, in body order; RigidConnectNearest keeps a minimum spanning forest by centre distance.
func touchingPairs(bodies []*rigidSim, tol float64, pattern string) [][2]int {
	type edge struct {
		i, j int
		d    float32
	}
	shapes := make([]physics3d.Shape, len(bodies))
	boxes := make([]physics3d.Box, len(bodies))
	for i, s := range bodies {
		shapes[i] = s.body.WorldShape()
		boxes[i] = shapes[i].Bounds()
	}
	t := float32(tol)
	var edges []edge
	for i := range bodies {
		if bodies[i].set.Type != RigidBodyActive {
			continue
		}
		for j := i + 1; j < len(bodies); j++ {
			if bodies[j].set.Type != RigidBodyActive {
				continue
			}
			a, b := boxes[i], boxes[j]
			d := a.Center.Sub(b.Center)
			if absf32(d.X) > a.HalfExtents.X+b.HalfExtents.X+t || absf32(d.Y) > a.HalfExtents.Y+b.HalfExtents.Y+t || absf32(d.Z) > a.HalfExtents.Z+b.HalfExtents.Z+t {
				continue
			}
			if _, _, dist, overlap := physics3d.ClosestPoints(shapes[i], shapes[j]); overlap || dist <= t {
				edges = append(edges, edge{i, j, bodies[i].body.WorldCenterOfMass().Sub(bodies[j].body.WorldCenterOfMass()).Len()})
			}
		}
	}
	if pattern == RigidConnectNearest {
		slices.SortStableFunc(edges, func(a, b edge) int { return cmp.Compare(a.d, b.d) })
		parent := make([]int, len(bodies))
		for i := range parent {
			parent[i] = i
		}
		var find func(int) int
		find = func(x int) int {
			for parent[x] != x {
				parent[x] = parent[parent[x]]
				x = parent[x]
			}
			return x
		}
		kept := edges[:0]
		for _, e := range edges {
			if ri, rj := find(e.i), find(e.j); ri != rj {
				parent[ri] = rj
				kept = append(kept, e)
			}
		}
		edges = kept
		slices.SortStableFunc(edges, func(a, b edge) int { return cmp.Or(cmp.Compare(a.i, b.i), cmp.Compare(a.j, b.j)) })
	}
	out := make([][2]int, len(edges))
	for k, e := range edges {
		out[k] = [2]int{e.i, e.j}
	}
	return out
}

// newRigidJoint builds r's physics3d joint between sa's and sb's bodies at their frame-0 poses. Thresholds and motor impulses are per substep h, as Bullet applies them, so they become forces by dividing by h.
func newRigidJoint(r RigidConstraintRule, sa, sb *rigidSim, h float64) (*rigidJoint, error) {
	a, b := sa.body, sb.body
	pivot := sa.rn.node.WorldTransform().Pos
	p := physics3d.Vec3{X: pivot.X, Y: pivot.Y, Z: pivot.Z}
	if r.Pivot != nil {
		p = rigidVec(*r.Pivot)
	}
	invA, invB := a.Rot.Norm().Conjugate(), b.Rot.Norm().Conjugate()
	anchorA, anchorB := invA.RotateVec(p.Sub(a.Pos)), invB.RotateVec(p.Sub(b.Pos))
	axis := physics3d.Vec3{X: 1}
	if r.Type == RigidConstraintHinge {
		axis = physics3d.Vec3{Y: 1}
	}
	if r.Axis != nil {
		axis = rigidVec(*r.Axis).Norm()
	}
	// frameA and frameB orient a six-degree-of-freedom joint's X along axis, or along world X for generic constraints.
	world := physics3d.QuatFromTo(physics3d.Vec3{X: 1}, axis)
	if r.Type == RigidConstraintGeneric || r.Type == RigidConstraintGenericSpring {
		world = physics3d.QuatIdentity()
	}
	sixDOF := func() *physics3d.SixDOFJoint {
		j := physics3d.NewSixDOFJoint(a, b, anchorA, anchorB)
		j.LocalFrameA = invA.Mul(world).Norm()
		j.LocalFrameB = invB.Mul(world).Norm()
		return j
	}
	limit := func(v *[2]float64) physics3d.AxisConfig {
		switch {
		case v == nil:
			return physics3d.AxisConfig{Mode: physics3d.AxisFree}
		case v[0] == 0 && v[1] == 0:
			return physics3d.AxisConfig{Mode: physics3d.AxisLocked}
		}
		return physics3d.AxisConfig{Mode: physics3d.AxisLimited, Min: float32(v[0]), Max: float32(v[1])}
	}
	locked := physics3d.AxisConfig{Mode: physics3d.AxisLocked}
	collide := r.DisableCollisions != nil && !*r.DisableCollisions
	var breakForce float32
	threshold := 0.0
	if r.Breakable {
		threshold = DefaultRigidBreakThreshold
		if r.Threshold != nil {
			threshold = *r.Threshold
		}
		breakForce = float32(threshold / h)
	}

	var joint physics3d.Joint3D
	switch r.Type {
	case RigidConstraintFixed:
		joint = &physics3d.FixedJoint{BodyA: a, BodyB: b, LocalAnchorA: anchorA, LocalAnchorB: anchorB, BreakForce: breakForce, BreakTorque: breakForce, CollideConnected: collide}
	case RigidConstraintPoint:
		joint = &physics3d.BallJoint{BodyA: a, BodyB: b, LocalAnchorA: anchorA, LocalAnchorB: anchorB, BreakForce: breakForce, BreakTorque: breakForce, CollideConnected: collide}
	case RigidConstraintHinge:
		// A struct literal instead of NewHingeJoint, which reuses A's local axis for B; switch back once https://github.com/nsgo-dev/nsgo-game/issues/4031 lands.
		j := &physics3d.HingeJoint{BodyA: a, BodyB: b, LocalAnchorA: anchorA, LocalAnchorB: anchorB, LocalAxisA: invA.RotateVec(axis), LocalAxisB: invB.RotateVec(axis), BreakForce: breakForce, BreakTorque: breakForce, CollideConnected: collide}
		if r.Angle != nil {
			j.EnableLimits, j.MinAngle, j.MaxAngle = true, float32(r.Angle[0]), float32(r.Angle[1])
		}
		joint = j
	case RigidConstraintSlider:
		j := &physics3d.SliderJoint{BodyA: a, BodyB: b, LocalAnchorA: anchorA, LocalAnchorB: anchorB, LocalAxisA: invA.RotateVec(axis), BreakForce: breakForce, BreakTorque: breakForce, CollideConnected: collide}
		if r.Distance != nil {
			j.EnableLimits, j.MinTranslation, j.MaxTranslation = true, float32(r.Distance[0]), float32(r.Distance[1])
		}
		joint = j
	case RigidConstraintPiston:
		j := sixDOF()
		j.Linear = [3]physics3d.AxisConfig{limit(r.Distance), locked, locked}
		j.Angular = [3]physics3d.AxisConfig{limit(r.Angle), locked, locked}
		j.BreakForce, j.BreakTorque, j.CollideConnected = breakForce, breakForce, collide
		joint = j
	case RigidConstraintGeneric, RigidConstraintGenericSpring:
		j := sixDOF()
		lin, ang := r.Linear.axes(), r.Angular.axes()
		for k := range 3 {
			j.Linear[k], j.Angular[k] = limit(lin[k]), limit(ang[k])
		}
		if r.Springs != nil {
			ls, as := r.Springs.Linear.axes(), r.Springs.Angular.axes()
			for k := range 3 {
				if s := ls[k]; s != nil {
					j.Linear[k].Stiffness, j.Linear[k].Damping = float32(s.Stiffness), float32(s.Damping)
				}
				if s := as[k]; s != nil {
					j.Angular[k].Stiffness, j.Angular[k].Damping = float32(s.Stiffness), float32(s.Damping)
				}
			}
		}
		j.BreakForce, j.BreakTorque, j.CollideConnected = breakForce, breakForce, collide
		joint = j
	case RigidConstraintMotor:
		// Blender's motor only drives: every axis stays free, so a hinge or slider must hold the pair on its path.
		j := sixDOF()
		if r.Velocity != nil {
			imp := cmp.Or(derefF(r.MaxImpulse), DefaultRigidMotorMaxImpulse)
			j.Linear[0] = physics3d.AxisConfig{Mode: physics3d.AxisFree, Drive: physics3d.DriveVelocity, TargetVel: float32(*r.Velocity), MaxForce: float32(imp / h)}
		}
		if r.AngularVelocity != nil {
			imp := cmp.Or(derefF(r.MaxAngularImpulse), DefaultRigidMotorMaxImpulse)
			j.Angular[0] = physics3d.AxisConfig{Mode: physics3d.AxisFree, Drive: physics3d.DriveVelocity, TargetVel: float32(*r.AngularVelocity), MaxForce: float32(imp / h)}
		}
		j.BreakForce, j.BreakTorque, j.CollideConnected = breakForce, breakForce, collide
		joint = j
	default:
		return nil, fmt.Errorf("unknown constraint type %q", r.Type)
	}
	return &rigidJoint{
		report: RigidConstraintReport{Type: r.Type, A: sa.rn.name, B: sb.rn.name, Threshold: threshold},
		joint:  joint,
	}, nil
}

func absf32(v float32) float32 { return float32(math.Abs(float64(v))) }

func derefF(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
