package sceneboids

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rotTrack returns the baked rotation keys of node.
func rotTrack(t *testing.T, a scenemodel.GLBAnimation, node string) []math3d.Quat {
	t.Helper()
	for _, ch := range a.Channels {
		if ch.NodeName == node && ch.Path == scenemodel.GLBPathRotation {
			return ch.Rotations
		}
	}
	t.Fatalf("no rotation channel on %q", node)
	return nil
}

func constrainedBake(t *testing.T, objects, spec string, opts RigidBodyOptions) *RigidBodyBake {
	t.Helper()
	sc := loadRigidScene(t, objects)
	f, err := ParseRigidBodySpec([]byte(spec))
	if err != nil {
		t.Fatalf("spec: %v", err)
	}
	opts.Rules, opts.Constraints = f.Bodies, f.Constraints
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	return bake
}

func len3(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

func TestRigidConstraintFixedPairFallsAsOneBody(t *testing.T) {
	bake := constrainedBake(t, `      - id: a
        "y": 3
        mesh: box
      - id: b
        x: 1.2
        "y": 3.3
        mesh: box
`, `bodies:
  - match: a
    angularVelocity: [1, 2, 0.5]
constraints:
  - {a: a, b: b, type: fixed}
`, rigidOpts(48))
	if len(bake.Constraints) != 1 || bake.Broken != 0 {
		t.Fatalf("want one unbroken constraint, got %+v", bake.Constraints)
	}
	pa, pb := track(t, bake.Animation, "a"), track(t, bake.Animation, "b")
	qa, qb := rotTrack(t, bake.Animation, "a"), rotTrack(t, bake.Animation, "b")
	rel := func(f int) ([3]float64, math3d.Quat) {
		d := scenecore3.Sub3(pb[f], pa[f])
		inv := qa[f].Norm().Inverse()
		v := inv.RotateVec3(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
		return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}, inv.Mul(qb[f]).Norm()
	}
	d0, r0 := rel(0)
	for f := range pa {
		d, r := rel(f)
		if len3(scenecore3.Sub3(d, d0)) > 0.02 || math.Abs(float64(r.Dot(r0))) < 0.9995 {
			t.Fatalf("frame %d: relative pose drifted from %v %v to %v %v", f, d0, r0, d, r)
		}
	}
	if pa[len(pa)-1][1] > 1 || qa[len(qa)-1].Dot(qa[0]) > 0.99 {
		t.Fatalf("the pair should fall and tumble: end %v %v", pa[len(pa)-1], qa[len(qa)-1])
	}
}

const rigidDoorScene = `      - id: post
        "y": 1
        scaleX: 0.1
        scaleY: 2
        scaleZ: 0.1
        mesh: box
      - id: door
        x: 0.6
        "y": 1
        scaleX: 1
        scaleY: 2
        scaleZ: 0.05
        mesh: box
`

func TestRigidConstraintHingeSwingsAboutItsAxisWithinLimits(t *testing.T) {
	bake := constrainedBake(t, rigidDoorScene, `bodies:
  - match: post
    type: passive
  - match: door
    angularVelocity: [0.8, 3, 0.6]
    velocity: [0, 0.5, -1.5]
constraints:
  - {a: post, b: door, type: hinge, pivot: [0.1, 1, 0], angle: [-0.4, 0.6]}
`, rigidOpts(48))
	pos, rot := track(t, bake.Animation, "door"), rotTrack(t, bake.Animation, "door")
	maxAngle := 0.0
	for f := range pos {
		q := rot[f].Norm()
		if math.Hypot(float64(q.X), float64(q.Z)) > 0.01 {
			t.Fatalf("frame %d: door tilted off its hinge axis: %v", f, q)
		}
		angle := 2 * math.Atan2(float64(q.Y), float64(q.W))
		if angle < -0.45 || angle > 0.65 {
			t.Fatalf("frame %d: hinge angle %v outside [-0.4, 0.6]", f, angle)
		}
		maxAngle = max(maxAngle, angle)
		if d := len3(scenecore3.Sub3(pos[f], [3]float64{0.1, 1, 0})); math.Abs(d-0.5) > 0.01 {
			t.Fatalf("frame %d: door centre is %v from the pivot, want 0.5", f, d)
		}
		if math.Abs(pos[f][1]-1) > 0.01 {
			t.Fatalf("frame %d: door sagged to y %v", f, pos[f][1])
		}
	}
	if maxAngle < 0.55 {
		t.Fatalf("the door should swing up to its 0.6 limit, reached %v", maxAngle)
	}
}

func TestRigidConstraintSliderMovesOnlyAlongItsAxis(t *testing.T) {
	opts := rigidOpts(48)
	opts.Gravity = [3]float64{}
	bake := constrainedBake(t, `      - id: rail
        mesh: box
      - id: car
        x: 2
        mesh: box
`, `bodies:
  - match: rail
    type: passive
  - match: car
    velocity: [1, 1, -1]
    angularVelocity: [1, 2, 3]
constraints:
  - {a: rail, b: car, type: slider, distance: [-0.2, 0.5]}
`, opts)
	pos, rot := track(t, bake.Animation, "car"), rotTrack(t, bake.Animation, "car")
	maxX := 0.0
	for f := range pos {
		if math.Hypot(pos[f][1], pos[f][2]) > 0.01 || math.Abs(float64(rot[f].Norm().W)) < 0.9999 {
			t.Fatalf("frame %d: car left its rail: %v %v", f, pos[f], rot[f])
		}
		if pos[f][0] > 2.52 || pos[f][0] < 1.78 {
			t.Fatalf("frame %d: car at x %v beyond its [-0.2, 0.5] limits", f, pos[f][0])
		}
		maxX = max(maxX, pos[f][0])
	}
	if maxX < 2.45 {
		t.Fatalf("the car should slide to its 0.5 limit, reached %v", maxX)
	}
}

func TestRigidConstraintSpringOscillatesAndSettles(t *testing.T) {
	bake := constrainedBake(t, `      - id: hook
        "y": 3
        mesh: box
      - id: weight
        "y": 1.5
        mesh: box
`, `bodies:
  - match: hook
    type: passive
constraints:
  - a: hook
    b: weight
    type: generic_spring
    linear: {x: [0, 0], z: [0, 0]}
    angular: {x: [0, 0], y: [0, 0], z: [0, 0]}
    springs: {linear: {y: {stiffness: 50, damping: 2}}}
`, rigidOpts(168))
	ys := track(t, bake.Animation, "weight")
	rest := 1.5 - 9.81/50
	crossings, prev := 0, ys[0][1]-rest
	for _, p := range ys[1:] {
		if d := p[1] - rest; (d > 0) != (prev > 0) {
			crossings++
			prev = d
		}
	}
	if crossings < 3 {
		t.Fatalf("the spring should oscillate about y %v, crossed it %d times", rest, crossings)
	}
	end := ys[len(ys)-1]
	if math.Abs(end[1]-rest) > 0.01 || math.Hypot(end[0], end[2]) > 0.01 {
		t.Fatalf("the weight should settle at y %v, ended at %v", rest, end)
	}
}

const rigidStackScene = `      - id: s1
        "y": 0.5
        mesh: box
      - id: s2
        "y": 1.505
        mesh: box
      - id: s3
        "y": 2.51
        mesh: box
`

func TestRigidConstraintBreakableStackHoldsUntilHit(t *testing.T) {
	opts := rigidOpts(48)
	opts.Ground = true
	opts.Connect = &RigidConnect{Type: RigidConstraintFixed, Threshold: 2, Pattern: RigidConnectAll, Tolerance: DefaultRigidConnectTolerance}
	held := constrainedBake(t, rigidStackScene, "bodies: []\n", opts)
	if len(held.Constraints) != 2 || held.Broken != 0 || len(held.Breaks) != 0 {
		t.Fatalf("an untouched stack should keep its 2 links, got %d broken of %+v", held.Broken, held.Constraints)
	}

	hit := rigidStackScene + `      - id: ball
        x: -3
        "y": 2.5
        mesh: sphere
`
	spec := "bodies:\n  - match: ball\n    shape: sphere\n    mass: 50\n    velocity: [12, 0, 0]\n"
	a := constrainedBake(t, hit, spec, opts)
	if len(a.Constraints) != 2 || a.Broken == 0 || len(a.Breaks) == 0 {
		t.Fatalf("a heavy ball should break the stack: %+v %+v", a.Constraints, a.Breaks)
	}
	for _, br := range a.Breaks {
		for _, i := range br.Constraints {
			c := a.Constraints[i]
			if c.BrokeAt != br.Frame || c.Impulse <= c.Threshold {
				t.Fatalf("constraint %+v broke at frame %d below its threshold", c, br.Frame)
			}
		}
	}
	b := constrainedBake(t, hit, spec, opts)
	if !reflect.DeepEqual(a.Constraints, b.Constraints) || !reflect.DeepEqual(a.Breaks, b.Breaks) || !reflect.DeepEqual(a.Animation, b.Animation) {
		t.Fatal("two runs of the same constrained bake differ")
	}
}

func TestRigidConnectLinksOnlyTouchingBodies(t *testing.T) {
	// A 2x2 grid 2 cm apart, plus a far box: four side links, diagonals 2.8 cm apart stay unlinked.
	objects := `      - id: a
        mesh: box
      - id: b
        x: 1.02
        mesh: box
      - id: c
        "y": 1.02
        mesh: box
      - id: d
        x: 1.02
        "y": 1.02
        mesh: box
      - id: far
        x: 5
        mesh: box
`
	opts := rigidOpts(1)
	opts.Gravity = [3]float64{}
	opts.Connect = &RigidConnect{Type: RigidConstraintFixed, Pattern: RigidConnectAll, Tolerance: 0.025}
	all := constrainedBake(t, objects, "bodies: []\n", opts)
	pairs := func(b *RigidBodyBake) string {
		var out []string
		for _, c := range b.Constraints {
			out = append(out, c.A+"-"+c.B)
		}
		return strings.Join(out, " ")
	}
	if got := pairs(all); got != "a-b a-c b-d c-d" {
		t.Fatalf("connect all linked %q", got)
	}
	if all.Constraints[0].Threshold != 0 {
		t.Fatalf("threshold 0 should leave links unbreakable: %+v", all.Constraints[0])
	}
	opts.Connect.Pattern = RigidConnectNearest
	if got := pairs(constrainedBake(t, objects, "bodies: []\n", opts)); strings.Count(got, "-") != 3 || strings.Contains(got, "far") {
		t.Fatalf("connect nearest should span the grid with 3 links, got %q", got)
	}
}

func TestRigidConstraintsNoneLeaveTheBakeUnchanged(t *testing.T) {
	objects := `      - id: a
        "y": 2
        rotX: 0.3
        mesh: box
      - id: b
        x: 4
        "y": 3
        mesh: box
`
	opts := rigidOpts(24)
	opts.Ground = true
	sc := loadRigidScene(t, objects)
	plain, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Connect = &RigidConnect{Type: RigidConstraintFixed, Threshold: 1, Pattern: RigidConnectAll, Tolerance: DefaultRigidConnectTolerance}
	sc = loadRigidScene(t, objects)
	connected, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(connected.Constraints) != 0 || !reflect.DeepEqual(plain.Animation.Times, connected.Animation.Times) || !reflect.DeepEqual(plain.Bodies, connected.Bodies) {
		t.Fatal("a connect that links nothing changed the bake")
	}
	for i := range plain.Animation.Channels {
		if !reflect.DeepEqual(plain.Animation.Channels[i].Translations, connected.Animation.Channels[i].Translations) || !reflect.DeepEqual(plain.Animation.Channels[i].Rotations, connected.Animation.Channels[i].Rotations) {
			t.Fatalf("channel %d differs", i)
		}
	}
}

func TestRigidConstraintSpecErrors(t *testing.T) {
	for _, bad := range []string{
		"constraints:\n  - {a: x, b: y, type: rope}\n",
		"constraints:\n  - {a: x, type: fixed}\n",
		"constraints:\n  - {a: '[', b: y, type: fixed}\n",
		"constraints:\n  - {a: x, b: y, type: fixed, axis: [0, 1, 0]}\n",
		"constraints:\n  - {a: x, b: y, type: hinge, axis: [0, 0, 0]}\n",
		"constraints:\n  - {a: x, b: y, type: hinge, angle: [1, -1]}\n",
		"constraints:\n  - {a: x, b: y, type: slider, angle: [0, 1]}\n",
		"constraints:\n  - {a: x, b: y, type: generic, springs: {linear: {x: {stiffness: 1}}}}\n",
		"constraints:\n  - {a: x, b: y, type: generic_spring}\n",
		"constraints:\n  - {a: x, b: y, type: generic_spring, springs: {linear: {x: {stiffness: -1}}}}\n",
		"constraints:\n  - {a: x, b: y, type: motor}\n",
		"constraints:\n  - {a: x, b: y, type: motor, velocity: 1, maxImpulse: 0}\n",
		"constraints:\n  - {a: x, b: y, type: fixed, threshold: 5}\n",
		"constraints:\n  - {a: x, b: y, type: fixed, breakable: true, threshold: -1}\n",
		"constraints:\n  - {a: x, b: y, type: fixed, stiffness: 1}\n",
	} {
		if _, err := ParseRigidBodySpec([]byte(bad)); err == nil {
			t.Errorf("want an error for %q", bad)
		}
	}
	if _, err := ParseRigidBodySpec([]byte("bodies: []\nconstraints:\n  - {a: x, b: y, type: motor, angularVelocity: 2, maxAngularImpulse: 3}\n")); err != nil {
		t.Fatal(err)
	}

	sc := loadRigidScene(t, rigidStackScene)
	opts := rigidOpts(2)
	opts.Constraints = []RigidConstraintRule{{A: "s1", B: "nothing*", Type: RigidConstraintFixed}}
	if _, err := BakeRigidBodies(sc, opts); err == nil || !strings.Contains(err.Error(), "matches no rigid body") {
		t.Fatalf("want an unmatched glob to fail, got %v", err)
	}
	opts.Rules = []RigidBodyRule{{Match: "s[12]", Type: RigidBodyPassive}}
	opts.Constraints = []RigidConstraintRule{{A: "s1", B: "s2", Type: RigidConstraintFixed}}
	if _, err := BakeRigidBodies(loadRigidScene(t, rigidStackScene), opts); err == nil || !strings.Contains(err.Error(), "no pair with an active body") {
		t.Fatalf("want two passive bodies to fail, got %v", err)
	}
}

func TestRigidConstraintMotorDrivesAHingedWheelAndPistonKeepsItsAxis(t *testing.T) {
	opts := rigidOpts(48)
	opts.Gravity = [3]float64{}
	bake := constrainedBake(t, `      - id: axle
        mesh: box
      - id: wheel
        z: 1.2
        mesh: box
      - id: rod
        x: 3
        mesh: box
`, `bodies:
  - match: axle
    type: passive
  - match: rod
    velocity: [0, 0, 1]
    angularVelocity: [1, 1, 1]
constraints:
  - {a: axle, b: wheel, type: hinge, pivot: [0, 0, 1.2], axis: [0, 0, 1]}
  - {a: axle, b: wheel, type: motor, axis: [0, 0, 1], angularVelocity: 2, maxAngularImpulse: 5}
  - {a: axle, b: rod, type: piston, pivot: [3, 0, 0], axis: [0, 0, 1], distance: [-1, 0.5]}
`, opts)
	rot := rotTrack(t, bake.Animation, "wheel")
	q0, q1 := rot[len(rot)-2].Norm(), rot[len(rot)-1].Norm()
	if w := 2 * math.Acos(min(1, math.Abs(float64(q0.Dot(q1))))) * 24; math.Abs(w-2) > 0.05 {
		t.Fatalf("the motor should spin the wheel at 2 rad/s, got %v", w)
	}
	if q := q1; math.Hypot(float64(q.X), float64(q.Y)) > 0.01 {
		t.Fatalf("the wheel left its hinge axis: %v", q)
	}
	pos, rr := track(t, bake.Animation, "rod"), rotTrack(t, bake.Animation, "rod")
	for f := range pos {
		q := rr[f].Norm()
		if math.Hypot(pos[f][0]-3, pos[f][1]) > 0.01 || pos[f][2] > 0.52 || math.Hypot(float64(q.X), float64(q.Y)) > 0.01 {
			t.Fatalf("frame %d: piston rod left its axis or limit: %v %v", f, pos[f], q)
		}
	}
	if end := rr[len(rr)-1].Norm(); math.Abs(float64(end.W)) > 0.99 || pos[len(pos)-1][2] < 0.45 {
		t.Fatalf("the rod should turn about and slide along its axis: %v %v", pos[len(pos)-1], end)
	}
}
