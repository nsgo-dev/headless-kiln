package blendsim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The flags of a rigid body world (RigidBodyWorld.flag), body (RigidBodyOb.flag) and constraint (RigidBodyCon.flag) kiln reads, as Blender 5.2 writes them.
const (
	worldMuted = 1 << 0

	bodyKinematic        = 1 << 0
	bodyUseDeactivation  = 1 << 3
	bodyStartDeactivated = 1 << 4
	bodyDisabled         = 1 << 5
	bodyUseMargin        = 1 << 6

	conEnabled           = 1 << 0
	conDisableCollisions = 1 << 2
	conUseBreaking       = 1 << 3
	conOverrideIter      = 1 << 4
	conLimitLinX         = 1 << 5
	conLimitAngX         = 1 << 8
	conSpringX           = 1 << 11
	conMotorLin          = 1 << 14
	conMotorAng          = 1 << 15
	conSpringAngX        = 1 << 16
)

// The collision shapes of a rigid body (RigidBodyOb.shape), by their DNA values.
var bodyShapes = map[int64]string{0: "box", 1: "sphere", 2: "capsule", 3: "cylinder", 4: "cone", 5: "convex_hull", 6: "mesh", 7: "compound"}

// The kinds of a rigid body constraint (RigidBodyCon.type), by their DNA values.
var constraintKinds = map[int64]string{8: "fixed", 0: "point", 1: "hinge", 3: "slider", 9: "piston", 5: "generic", 6: "generic_spring", 11: "motor"}

// RigidWorld is a scene's rigid body world: the objects it simulates, in the order its cache keeps them, its constraints, and its settings.
type RigidWorld struct {
	Bodies      []*RigidBody
	Constraints []*RigidConstraint
	// Enabled is unset for a world muted in Blender, which simulates nothing.
	Enabled bool
	// Substeps is the number of simulation steps per frame, Iterations the solver's iterations per step, TimeScale how fast the simulation runs.
	Substeps, Iterations int
	TimeScale            float64
	// Gravity is the scene's gravity, zero when the scene turns it off.
	Gravity [3]float64
	// Cache is the world's point cache, nil when it holds no frames: the location and rotation of each body in Bodies' order.
	Cache *Cache
	// Start and End are the frames the world simulates, its cache's range, baked or not.
	Start, End int
	// Nested is set when the world's collection has collections of its own, whose objects the cache numbers in an order kiln does not know.
	Nested bool
	// cached is the object of each point of the cache, nil for one the scene does not hold.
	cached []*blend.Object
}

// RigidBody is one object's rigid body settings.
type RigidBody struct {
	Object *blend.Object
	// Passive bodies do not move by the simulation; Kinematic ones follow their animation.
	Passive, Kinematic, Enabled bool
	// Shape is box, sphere, capsule, cylinder, cone, convex_hull, mesh or compound.
	Shape                          string
	Mass, Friction, Restitution    float64
	LinearDamping, AngularDamping  float64
	Margin                         float64
	UseMargin                      bool
	Deactivation, StartDeactivated bool
	Collections                    uint32
	MeshSource                     int
	LinearSleep, AngularSleep      float64
}

// RigidConstraint is one object's rigid body constraint: its kind, the two bodies it joins and its settings along the constraint object's local axes.
type RigidConstraint struct {
	Object *blend.Object
	// Kind is fixed, point, hinge, slider, piston, generic, generic_spring or motor.
	Kind                       string
	Body1, Body2               *blend.Object
	Enabled, DisableCollisions bool
	Breaking                   bool
	BreakingThreshold          float64
	OverrideIterations         bool
	Iterations                 int
	// LimitLin and LimitAng say which axes are limited, between the Lower and Upper values.
	LimitLin, LimitAng [3]bool
	LinLower, LinUpper [3]float64
	AngLower, AngUpper [3]float64
	// SpringLin and SpringAng say which axes have springs, of the stiffness and damping given; SpringType is 0 for Blender's first spring model and 1 for its second.
	SpringLin, SpringAng       [3]bool
	StiffnessLin, StiffnessAng [3]float64
	DampingLin, DampingAng     [3]float64
	SpringType                 int
	MotorLin, MotorAng         bool
	MotorLinVelocity           float64
	MotorAngVelocity           float64
	MotorLinMaxImpulse         float64
	MotorAngMaxImpulse         float64
}

// ReadRigidWorld reads the rigid body world of scene sc, nil when it has none: its bodies, each the object of sc that carries it, constraints and cache. Objects of the world's collection that sc does not hold, or that carry no rigid body, are left out of Bodies but keep their place in the cache. open reads the files of a disk cache beside the .blend.
func ReadRigidWorld(sc *blend.Scene, open func(string) ([]byte, error)) (*RigidWorld, error) {
	rw := sc.Value.Get("rigidbody_world")
	if !rw.Valid() {
		return nil, nil
	}
	byBlock := map[*blend.Block]*blend.Object{}
	for _, o := range sc.Objects {
		byBlock[o.Value.Block()] = o
	}
	w := &RigidWorld{
		Enabled:    rw.Int("flag")&worldMuted == 0,
		Substeps:   int(rw.Int("steps_per_second")),
		Iterations: int(rw.Int("num_solver_iterations")),
		TimeScale:  rw.Float("time_scale"),
	}
	if ps := sc.Value.Sub("physics_settings"); ps.Int("flag")&1 != 0 {
		g := ps.Floats("gravity")
		if len(g) == 3 {
			w.Gravity = [3]float64{g[0], g[1], g[2]}
		}
	}
	var cached []*blend.Object
	if g := rw.Get("group"); g.Valid() {
		for _, co := range g.List("gobject") {
			ob := co.Get("ob")
			o := byBlock[ob.Block()]
			cached = append(cached, o)
			if o == nil {
				continue
			}
			if b := readBody(o); b != nil {
				w.Bodies = append(w.Bodies, b)
			}
		}
		w.Nested = len(g.List("children")) > 0
	}
	if g := rw.Get("constraints"); g.Valid() {
		for _, co := range g.List("gobject") {
			o := byBlock[co.Get("ob").Block()]
			if o == nil {
				continue
			}
			if c := readConstraint(o, byBlock); c != nil {
				w.Constraints = append(w.Constraints, c)
			}
		}
	}
	pc := rw.Get("shared").Get("pointcache")
	if !pc.Valid() {
		pc = rw.Get("pointcache")
	}
	if pc.Valid() {
		w.Start, w.End = int(pc.Int("startframe")), int(pc.Int("endframe"))
		c, err := Open(pc, sc.Name, -1, sc.FileName, open)
		switch {
		case err == ErrNotBaked:
		case err != nil:
			return w, fmt.Errorf("the rigid body world's cache: %w", err)
		default:
			w.Cache = c
			w.cached = cached
		}
	}
	return w, nil
}

// readBody reads object o's rigid body settings, nil when it has none.
func readBody(o *blend.Object) *RigidBody {
	rb := o.Value.Get("rigidbody_object")
	if !rb.Valid() {
		return nil
	}
	flag := rb.Int("flag")
	shape, ok := bodyShapes[rb.Int("shape")]
	if !ok {
		shape = fmt.Sprintf("shape %d", rb.Int("shape"))
	}
	return &RigidBody{
		Object: o, Passive: rb.Int("type") == 1, Kinematic: flag&bodyKinematic != 0, Enabled: flag&bodyDisabled == 0,
		Shape: shape, Mass: rb.Float("mass"), Friction: rb.Float("friction"), Restitution: rb.Float("restitution"),
		LinearDamping: rb.Float("lin_damping"), AngularDamping: rb.Float("ang_damping"),
		Margin: rb.Float("margin"), UseMargin: flag&bodyUseMargin != 0,
		Deactivation: flag&bodyUseDeactivation != 0, StartDeactivated: flag&bodyStartDeactivated != 0,
		Collections: uint32(rb.Int("col_groups")), MeshSource: int(rb.Int("mesh_source")),
		LinearSleep: rb.Float("lin_sleep_thresh"), AngularSleep: rb.Float("ang_sleep_thresh"),
	}
}

// readConstraint reads object o's rigid body constraint, nil when it has none.
func readConstraint(o *blend.Object, byBlock map[*blend.Block]*blend.Object) *RigidConstraint {
	rc := o.Value.Get("rigidbody_constraint")
	if !rc.Valid() {
		return nil
	}
	flag := rc.Int("flag")
	kind, ok := constraintKinds[rc.Int("type")]
	if !ok {
		kind = fmt.Sprintf("type %d", rc.Int("type"))
	}
	c := &RigidConstraint{
		Object: o, Kind: kind, Enabled: flag&conEnabled != 0, DisableCollisions: flag&conDisableCollisions != 0,
		Breaking: flag&conUseBreaking != 0, BreakingThreshold: rc.Float("breaking_threshold"),
		OverrideIterations: flag&conOverrideIter != 0, Iterations: int(rc.Int("num_solver_iterations")),
		SpringType: int(rc.Int("spring_type")),
		MotorLin:   flag&conMotorLin != 0, MotorAng: flag&conMotorAng != 0,
		MotorLinVelocity: rc.Float("motor_lin_target_velocity"), MotorAngVelocity: rc.Float("motor_ang_target_velocity"),
		MotorLinMaxImpulse: rc.Float("motor_lin_max_impulse"), MotorAngMaxImpulse: rc.Float("motor_ang_max_impulse"),
	}
	if b := rc.Deref("ob1"); b != nil {
		c.Body1 = byBlock[b]
	}
	if b := rc.Deref("ob2"); b != nil {
		c.Body2 = byBlock[b]
	}
	axes := [3]string{"x", "y", "z"}
	for i, a := range axes {
		c.LimitLin[i] = flag&(conLimitLinX<<i) != 0
		c.LimitAng[i] = flag&(conLimitAngX<<i) != 0
		c.SpringLin[i] = flag&(conSpringX<<i) != 0
		c.SpringAng[i] = flag&(conSpringAngX<<i) != 0
		c.LinLower[i], c.LinUpper[i] = rc.Float("limit_lin_"+a+"_lower"), rc.Float("limit_lin_"+a+"_upper")
		c.AngLower[i], c.AngUpper[i] = rc.Float("limit_ang_"+a+"_lower"), rc.Float("limit_ang_"+a+"_upper")
		c.StiffnessLin[i], c.StiffnessAng[i] = rc.Float("spring_stiffness_"+a), rc.Float("spring_stiffness_ang_"+a)
		c.DampingLin[i], c.DampingAng[i] = rc.Float("spring_damping_"+a), rc.Float("spring_damping_ang_"+a)
	}
	return c
}

// BodyTransform returns the world transform the baked cache gives body o at frame: its cached location and rotation with the scale of its world transform, between cached frames the locations blended linearly and the rotations spherically, and before the cache's first frame or after its last the first or last one's. A frame at which the cache holds o's location or rotation as not finite, as Blender caches the bodies of a simulation that blew up (BlowUps), takes the last cached frame before it where they are finite, and a frame between the two the finite one's. ok is false when the cache does not move o: it holds no frames, o is not in the world's collection, o is a passive or kinematic body, whose rotation the cache leaves zero, or the cache holds no finite pose of o before frame.
func (w *RigidWorld) BodyTransform(o *blend.Object, frame float64) (m blend.Mat4, ok bool, err error) {
	i := w.point(o)
	if i < 0 {
		return m, false, nil
	}
	lo, hi, t, err := w.Cache.bracket(frame)
	if err != nil {
		return m, false, err
	}
	p, q, ok, finite := bodyPose(lo, i)
	if !ok {
		return m, false, nil
	}
	if !finite {
		if p, q, ok, err = w.lastFinite(i, lo.Frame); !ok {
			return m, false, err
		}
		return compose(p, q, o.World), true, nil
	}
	if hi != lo && t > 0 {
		p1, q1, ok, finite := bodyPose(hi, i)
		if !ok {
			return m, false, nil
		}
		if finite {
			for k := range 3 {
				p[k] += t * (p1[k] - p[k])
			}
			q = slerp(q, q1, t)
		}
	}
	return compose(p, q, o.World), true, nil
}

// BlowUps returns, for each body whose pose the cache holds as not finite at some frame, the first such frame, nil when the cache holds no frames. Blender caches NaN locations once Bullet's solver fails, as constraints that fight each other can make it, and gives such a body a NaN location from then on.
func (w *RigidWorld) BlowUps() (map[*blend.Object]int, error) {
	if w.Cache == nil {
		return nil, nil
	}
	out := map[*blend.Object]int{}
	for _, f := range w.Cache.Frames() {
		fr, err := w.Cache.Frame(f)
		if err != nil {
			return nil, err
		}
		for i, o := range w.cached {
			if _, seen := out[o]; o == nil || seen {
				continue
			}
			if _, _, ok, finite := bodyPose(fr, i); ok && !finite {
				out[o] = f
			}
		}
	}
	return out, nil
}

// point returns the index of body o's point in the cache, -1 when the cache holds no frames or does not hold o.
func (w *RigidWorld) point(o *blend.Object) int {
	if w.Cache == nil {
		return -1
	}
	return slices.Index(w.cached, o)
}

// lastFinite returns the pose of the body at point i of the last cached frame before frame at which it is finite, ok false when there is none or the cache does not move the body there.
func (w *RigidWorld) lastFinite(i, frame int) (p [3]float64, q [4]float64, ok bool, err error) {
	fs := w.Cache.Frames()
	for j := len(fs) - 1; j >= 0; j-- {
		if fs[j] >= frame {
			continue
		}
		fr, err := w.Cache.Frame(fs[j])
		if err != nil {
			return p, q, false, err
		}
		p, q, ok, finite := bodyPose(fr, i)
		if !ok || finite {
			return p, q, ok, nil
		}
	}
	return p, q, false, nil
}

// bodyPose returns the location and rotation (w first) frame fr caches for the body at point i. ok is false when fr does not hold them or leaves the rotation zero, as it does for a passive or kinematic body; finite is false when one of them is NaN or infinite.
func bodyPose(fr *Frame, i int) (p [3]float64, q [4]float64, ok, finite bool) {
	if i >= fr.Points || fr.Location == nil || fr.Rotation == nil {
		return p, q, false, false
	}
	l, r := fr.Location[i], fr.Rotation[i]
	if r == ([4]float32{}) {
		return p, q, false, false
	}
	finite = true
	for k, v := range l {
		p[k] = float64(v)
		finite = finite && !math.IsNaN(p[k]) && !math.IsInf(p[k], 0)
	}
	for k, v := range r {
		q[k] = float64(v)
		finite = finite && !math.IsNaN(q[k]) && !math.IsInf(q[k], 0)
	}
	return p, q, true, finite
}

// compose returns the transform at location p, turned by quaternion q (w first), with the scale along each axis of world.
func compose(p [3]float64, q [4]float64, world blend.Mat4) blend.Mat4 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	w, x, y, z := q[0]/n, q[1]/n, q[2]/n, q[3]/n
	r := [9]float64{
		1 - 2*(y*y+z*z), 2 * (x*y + w*z), 2 * (x*z - w*y),
		2 * (x*y - w*z), 1 - 2*(x*x+z*z), 2 * (y*z + w*x),
		2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y),
	}
	var m blend.Mat4
	for c := range 3 {
		s := math.Sqrt(world[4*c]*world[4*c] + world[4*c+1]*world[4*c+1] + world[4*c+2]*world[4*c+2])
		if world.Det3() < 0 && c == 0 {
			s = -s
		}
		for k := range 3 {
			m[4*c+k] = r[3*c+k] * s
		}
	}
	m[12], m[13], m[14], m[15] = p[0], p[1], p[2], 1
	return m
}

// slerp blends unit quaternions a and b (w first) by t along the shorter arc.
func slerp(a, b [4]float64, t float64) [4]float64 {
	d := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
	if d < 0 {
		d = -d
		b = [4]float64{-b[0], -b[1], -b[2], -b[3]}
	}
	ka, kb := 1-t, t
	if d < 0.9995 {
		th := math.Acos(d)
		ka, kb = math.Sin((1-t)*th)/math.Sin(th), math.Sin(t*th)/math.Sin(th)
	}
	return [4]float64{ka*a[0] + kb*b[0], ka*a[1] + kb*b[1], ka*a[2] + kb*b[2], ka*a[3] + kb*b[3]}
}
