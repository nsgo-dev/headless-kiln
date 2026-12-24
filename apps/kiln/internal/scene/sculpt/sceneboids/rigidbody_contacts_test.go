package sceneboids

import (
	"math"
	"reflect"
	"testing"
)

const rigidDropHeight = 1.25 // metres between the box's underside and the ground

// metres between the box's underside and the ground

func rigidContactOpts(frames int) RigidBodyOptions {
	opts := rigidOpts(frames)
	opts.Ground = true
	opts.Defaults.Shape = RigidShapeBox
	opts.Contacts = &RigidContactOptions{MinSpeed: DefaultRigidContactMinSpeed, Window: DefaultRigidContactWindow, MaxPerFrame: DefaultRigidContactMaxPerFrame}
	return opts
}

func bakeContacts(t *testing.T, objects string, opts RigidBodyOptions) *RigidBodyBake {
	t.Helper()
	bake, err := BakeRigidBodies(loadRigidScene(t, objects), opts)
	if err != nil {
		t.Fatal(err)
	}
	if bake.Contacts == nil {
		t.Fatal("no contact report")
	}
	return bake
}

const rigidDropBox = `      - id: box
        "y": 1.75
        mesh: box
`

func TestRigidContactsBoxDropFiresOnceAtImpact(t *testing.T) {
	opts := rigidContactOpts(72)
	bake := bakeContacts(t, rigidDropBox, opts)
	evs := bake.Contacts.Events
	if len(evs) != 1 {
		t.Fatalf("want one contact event, got %+v", bake.Contacts)
	}
	e := evs[0]
	g := 9.81
	wantT, wantV := math.Sqrt(2*rigidDropHeight/g), math.Sqrt(2*g*rigidDropHeight)
	if math.Abs(e.Time-wantT) > 0.01 {
		t.Errorf("impact at %vs, want %vs", e.Time, wantT)
	}
	if math.Abs(e.Speed-wantV)/wantV > 0.02 {
		t.Errorf("impact speed %v, want sqrt(2gh) = %v", e.Speed, wantV)
	}
	// The box stops dead (no bounciness), so it loses all its momentum to the ground.
	if math.Abs(e.Impulse-wantV)/wantV > 0.15 {
		t.Errorf("impulse %v N*s, want about m*v = %v", e.Impulse, wantV)
	}
	if e.A != "box" || e.B != rigidGroundName || e.SurfaceA != rigidSurfaceDefault || e.SurfaceB != rigidSurfaceDefault {
		t.Errorf("unexpected pair %+v", e)
	}
	if e.Normal[1] < 0.99 || math.Abs(e.Point[1]) > 0.02 {
		t.Errorf("want an upward normal at the ground, got point %v normal %v", e.Point, e.Normal)
	}
	if f := e.Time * float64(opts.FPS); f <= float64(e.Frame-1) || f > float64(e.Frame)+1e-6 {
		t.Errorf("frame %d does not end the substep at %vs", e.Frame, e.Time)
	}
	if bake.SettledAt < 0 {
		t.Fatalf("box never settled: %+v", bake.Bodies)
	}
	ce := bake.Animation.Events
	if len(ce) != 1 || ce[0].Name != RigidContactEventName || ce[0].Payload != "default|default" || ce[0].Data["float"] != e.Speed || ce[0].Data["b"] != "ground" {
		t.Fatalf("unexpected clip events %+v", ce)
	}
}

func TestRigidContactsRestingStackIsQuiet(t *testing.T) {
	bake := bakeContacts(t, `      - id: a
        "y": 0.5
        mesh: box
      - id: b
        "y": 1.5
        mesh: box
      - id: c
        "y": 2.5
        mesh: box
`, rigidContactOpts(96))
	if c := bake.Contacts; len(c.Events) != 0 || c.Slow == 0 {
		t.Fatalf("a resting stack must make no events, only slow begins: %+v", c)
	}
}

func TestRigidContactsMinSpeed(t *testing.T) {
	opts := rigidContactOpts(48)
	opts.Contacts.MinSpeed = 6 // above sqrt(2gh) ~ 4.95
	if c := bakeContacts(t, rigidDropBox, opts).Contacts; len(c.Events) != 0 || c.Slow == 0 {
		t.Fatalf("a slower impact than -contact-min-speed must not fire: %+v", c)
	}
}

func TestRigidContactsCoalesceBounces(t *testing.T) {
	ball := `      - id: ball
        "y": 3
        mesh: sphere
`
	opts := rigidContactOpts(120)
	opts.Defaults.Shape = RigidShapeSphere
	opts.Defaults.Bounciness = 0.7
	opts.Defaults.Deactivation = false
	opts.Contacts.Window = 0
	apart := bakeContacts(t, ball, opts).Contacts
	if len(apart.Events) < 2 || apart.Coalesced != 0 {
		t.Fatalf("want every bounce as its own event without a window, got %+v", apart)
	}
	for i := 1; i < len(apart.Events); i++ {
		if apart.Events[i].Speed >= apart.Events[i-1].Speed {
			t.Fatalf("bounces must slow down: %+v", apart.Events)
		}
	}

	opts.Contacts.Window = 10
	one := bakeContacts(t, ball, opts).Contacts
	if len(one.Events) != 1 || one.Coalesced != len(apart.Events)-1 || one.Events[0].Coalesced != one.Coalesced {
		t.Fatalf("want the bounces folded into one event, got %+v (apart %d)", one, len(apart.Events))
	}
	if e := one.Events[0]; e.Time != apart.Events[0].Time || e.Speed != apart.Events[0].Speed {
		t.Fatalf("the folded event must keep the first impact's time and the hardest speed: %+v vs %+v", e, apart.Events[0])
	}
}

func TestRigidContactsPerFrameCap(t *testing.T) {
	boxes := `      - id: a
        "y": 1.75
        mesh: box
      - id: b
        x: 3
        "y": 1.75
        mesh: box
      - id: c
        x: 6
        "y": 1.75
        mesh: box
      - id: d
        x: 9
        "y": 1.75
        mesh: box
`
	opts := rigidContactOpts(48)
	all := bakeContacts(t, boxes, opts).Contacts
	if len(all.Events) != 4 || all.Dropped != 0 {
		t.Fatalf("want four impacts, got %+v", all)
	}
	opts.Contacts.MaxPerFrame = 2
	capped := bakeContacts(t, boxes, opts).Contacts
	if len(capped.Events) != 2 || capped.Dropped != 2 {
		t.Fatalf("want two of four kept, got %+v", capped)
	}
}

func TestRigidContactsSurfacesAndDeterminism(t *testing.T) {
	opts := rigidContactOpts(48)
	opts.Contacts.GroundSurface = "concrete"
	opts.Rules = []RigidBodyRule{{Match: "box", Surface: "wood"}}
	first := bakeContacts(t, rigidDropBox, opts)
	if len(first.Contacts.Events) != 1 {
		t.Fatalf("want one event, got %+v", first.Contacts)
	}
	if e := first.Contacts.Events[0]; e.SurfaceA != "wood" || e.SurfaceB != "concrete" || first.Animation.Events[0].Payload != "wood|concrete" {
		t.Fatalf("surfaces not carried: %+v %+v", e, first.Animation.Events)
	}
	if first.Bodies[0].Surface != "wood" {
		t.Fatalf("body report surface %q, want wood", first.Bodies[0].Surface)
	}
	again := bakeContacts(t, rigidDropBox, opts)
	if !reflect.DeepEqual(first.Contacts, again.Contacts) || !reflect.DeepEqual(first.Animation.Events, again.Animation.Events) {
		t.Fatalf("contact events differ between runs:\n%+v\n%+v", first.Contacts, again.Contacts)
	}
}

func TestRigidContactsValidate(t *testing.T) {
	for _, o := range []RigidContactOptions{{MinSpeed: -1}, {Window: math.NaN()}, {MaxPerFrame: -1}, {GroundSurface: "Stone"}} {
		opts := rigidContactOpts(4)
		opts.Contacts = &o
		if _, err := BakeRigidBodies(loadRigidScene(t, rigidDropBox), opts); err == nil {
			t.Errorf("%+v: want an error", o)
		}
	}
	if _, err := ParseRigidBodySpec([]byte("bodies:\n  - match: box\n    surface: Wood\n")); err == nil {
		t.Error("want an error for a surface name that is not lowercase")
	}
}

// TestRigidContactsPassiveMeshFires drops a box onto a passive mesh floor, a static triangle mesh collider rather than a body, and expects one event naming the floor with the solver's impulse.
func TestRigidContactsPassiveMeshFires(t *testing.T) {
	rules, err := ParseRigidBodyRules([]byte("bodies:\n  - match: floor\n    type: passive\n    shape: mesh\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts := rigidContactOpts(72)
	opts.Ground = false
	opts.Rules = rules
	bake := bakeContacts(t, `      - id: floor
        "y": -0.1
        scaleX: 4
        scaleY: 0.2
        scaleZ: 4
        mesh: box
`+rigidDropBox, opts)
	evs := bake.Contacts.Events
	if len(evs) != 1 {
		t.Fatalf("want one contact event, got %+v", bake.Contacts)
	}
	e := evs[0]
	wantV := math.Sqrt(2 * 9.81 * rigidDropHeight)
	if e.A != "box" || e.B != "floor" || e.Normal[1] < 0.99 || math.Abs(e.Speed-wantV)/wantV > 0.02 || math.Abs(e.Impulse-wantV)/wantV > 0.15 {
		t.Fatalf("unexpected event %+v, want box on floor at %v m/s", e, wantV)
	}
}
