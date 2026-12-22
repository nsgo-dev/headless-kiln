package sceneboids

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

func mustField(t *testing.T, spec string) scenesculpt.ForceField {
	t.Helper()
	f, err := scenesculpt.ParseForceField(spec)
	if err != nil {
		t.Fatalf("ParseForceField(%q): %v", spec, err)
	}
	return f
}

func near3(a, b [3]float64, tol float64) bool { return scenesculpt.Norm3(scenecore3.Sub3(a, b)) <= tol }

func TestForceFieldAccelerations(t *testing.T) {
	var zero [3]float64
	for _, c := range []struct {
		spec string
		p, v [3]float64
		want [3]float64
	}{
		{"force:strength=2", [3]float64{3, 0, 4}, zero, [3]float64{1.2, 0, 1.6}},
		{"force:strength=-2,origin=1,0,0", [3]float64{1, 5, 0}, zero, [3]float64{0, -2, 0}},
		{"force:shape=plane,strength=3", [3]float64{4, -2, 1}, zero, [3]float64{0, -3, 0}},
		{"wind:direction=2,0,0,strength=5", [3]float64{7, 8, 9}, zero, [3]float64{5, 0, 0}},
		// Counterclockwise seen from +y: at +x the push is toward -z.
		{"vortex:strength=4", [3]float64{2, 3, 0}, zero, [3]float64{0, 0, -4}},
		{"drag:linear=0.5", zero, [3]float64{2, 0, 0}, [3]float64{-1, 0, 0}},
		{"drag:quadratic=0.5", zero, [3]float64{0, -2, 0}, [3]float64{0, 2, 0}},
		{"harmonic:strength=3,origin=0,1,0", [3]float64{1, 1, 0}, zero, [3]float64{-3, 0, 0}},
		{"harmonic:strength=3,damping=2", zero, [3]float64{0, 0, 1}, [3]float64{0, 0, -2}},
		{"harmonic:shape=plane,strength=2", [3]float64{5, 1, 5}, zero, [3]float64{0, -2, 0}},
	} {
		f := mustField(t, c.spec)
		if got := f.ForceAt(c.p, c.v, 0); !near3(got, c.want, 1e-12) {
			t.Errorf("%s at %v moving %v = %v, want %v", c.spec, c.p, c.v, got, c.want)
		}
	}
	// On its axis a vortex, and at its origin a point force, has no direction.
	vortex, point := mustField(t, "vortex:strength=4"), mustField(t, "force:strength=4")
	if got := vortex.ForceAt([3]float64{0, 2, 0}, zero, 0); got != zero {
		t.Errorf("vortex on its axis = %v, want zero", got)
	}
	if got := point.ForceAt(zero, zero, 0); got != zero {
		t.Errorf("point force at its origin = %v, want zero", got)
	}
}

func TestForceFieldTurbulence(t *testing.T) {
	f := mustField(t, "turbulence:strength=2,size=0.5,seed=3")
	g := mustField(t, "turbulence:strength=2,size=0.5,seed=4")
	var sum, diff float64
	for i := range 64 {
		p := [3]float64{0.37 * float64(i), 0.11 * float64(i%7), -0.23 * float64(i%5)}
		a := f.ForceAt(p, [3]float64{}, 0)
		if b := f.ForceAt(p, [3]float64{9, 9, 9}, 10); a != b {
			t.Fatalf("turbulence must not depend on velocity or time: %v vs %v", a, b)
		}
		for _, c := range a {
			if math.Abs(c) > 2*1.01 {
				t.Fatalf("turbulence component %v beyond strength 2", c)
			}
		}
		sum += scenesculpt.Norm3(a)
		diff += scenesculpt.Norm3(scenecore3.Sub3(a, g.ForceAt(p, [3]float64{}, 0)))
	}
	if sum/64 < 0.2 || diff/64 < 0.2 {
		t.Fatalf("turbulence should vary in space and by seed: mean %v, seed difference %v", sum/64, diff/64)
	}
}

func TestForceFieldFalloff(t *testing.T) {
	var zero [3]float64
	sphere := mustField(t, "wind:direction=1,0,0,strength=8,falloff=sphere,power=2,minDistance=1,maxDistance=5")
	for _, c := range []struct {
		p    [3]float64
		want float64
	}{
		{[3]float64{0.5, 0, 0}, 8},        // inside minDistance
		{[3]float64{0, 2, 0}, 8 / 4.0},    // 1/(1+2-1)^2
		{[3]float64{0, 0, 4}, 8 / 16.0},   // 1/(1+4-1)^2
		{[3]float64{0, 5.01, 0}, 0},       // beyond maxDistance
		{[3]float64{3, 4, 0}, 8 / 25.0},   // |p| = 5, on the edge
		{[3]float64{-3, -4, 0}, 8 / 25.0}, // the sphere is symmetric
	} {
		if got := sphere.ForceAt(c.p, zero, 0)[0]; math.Abs(got-c.want) > 1e-12 {
			t.Errorf("sphere falloff at %v = %v, want %v", c.p, got, c.want)
		}
	}
	// A tube measures from the axis, so moving along it changes nothing.
	tube := mustField(t, "force:strength=1,falloff=tube,power=1,maxDistance=3")
	a := tube.ForceAt([3]float64{1, 0, 0}, zero, 0)
	b := tube.ForceAt([3]float64{1, 0.001, 0}, zero, 0)
	if math.Abs(scenesculpt.Norm3(a)-0.5) > 1e-9 || math.Abs(scenesculpt.Norm3(b)-0.5) > 1e-6 {
		t.Errorf("tube falloff at 1 m from the axis = %v and %v, want magnitude 0.5", a, b)
	}
	if got := tube.ForceAt([3]float64{0, 100, 3.5}, zero, 0); got != zero {
		t.Errorf("tube beyond maxDistance = %v, want zero", got)
	}
	// A plane's sphere falloff measures the distance from the plane.
	plane := mustField(t, "wind:shape=plane,strength=1,falloff=sphere,power=1")
	if got := plane.ForceAt([3]float64{50, 1, -50}, zero, 0)[1]; math.Abs(got-0.5) > 1e-12 {
		t.Errorf("plane falloff 1 m from the plane = %v, want 0.5", got)
	}
}

// TestForceFieldFalloffMatchesBlender checks the falloff weights against Blender 5.2's force fields as testdata/gen/forcefield_falloff_blender.py records them, with the field's axis along +z.
func TestForceFieldFalloffMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/forcefield_falloff_blender.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []struct {
			Name string `json:"name"`
			Kiln struct {
				Shape       string  `json:"shape"`
				Falloff     string  `json:"falloff"`
				Power       float64 `json:"power"`
				MinDistance float64 `json:"minDistance"`
				MaxDistance float64 `json:"maxDistance"`
			} `json:"kiln"`
			Points  [][3]float64 `json:"points"`
			Weights []float64    `json:"weights"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	var zero [3]float64
	worst := 0.0
	for _, c := range golden.Cases {
		k := c.Kiln
		f := scenesculpt.ForceField{Type: scenesculpt.ForceFieldForce, Shape: k.Shape, Direction: [3]float64{0, 0, 1}, Strength: 1, Falloff: k.Falloff, Power: k.Power, MinDistance: k.MinDistance, MaxDistance: k.MaxDistance}
		if err := f.Validate(); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		for i, p := range c.Points {
			got := scenesculpt.Norm3(f.ForceAt(p, zero, 0))
			worst = max(worst, math.Abs(got-c.Weights[i]))
			if math.Abs(got-c.Weights[i]) > 1e-4 {
				t.Errorf("%s at %v: weight %v, Blender %v", c.Name, p, got, c.Weights[i])
			}
		}
	}
	t.Logf("max error against Blender: %.3g", worst)
}

func TestForceFieldNoise(t *testing.T) {
	f := mustField(t, "wind:direction=0,0,1,strength=10,noise=0.5,seed=9")
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range 200 {
		tm := 0.05 * float64(i)
		s := f.ForceAt([3]float64{0.3, 0.7, 0.1}, [3]float64{}, tm)[2]
		if again := f.ForceAt([3]float64{0.3, 0.7, 0.1}, [3]float64{}, tm)[2]; again != s {
			t.Fatal("noise is not deterministic")
		}
		lo, hi = math.Min(lo, s), math.Max(hi, s)
	}
	if lo < 5-1e-9 || hi > 15+1e-9 || hi-lo < 1 {
		t.Fatalf("noise 0.5 should vary strength 10 within [5, 15] over time, got [%v, %v]", lo, hi)
	}
}

func TestParseForceFieldErrors(t *testing.T) {
	for spec, want := range map[string]string{
		"gravity:strength=1":              "type must be one of",
		"wind":                            "non-zero strength",
		"wind:strength=1,colour=2":        "unknown key",
		"wind:strength=1,strength=2":      "given twice",
		"wind:direction=1,0,strength=1":   "takes x,y,z",
		"wind:direction=0,0,0,strength=1": "", // the zero direction is the default +y
		"wind:strength=x":                 "strength",
		"drag:strength=1,linear=1":        "not strength",
		"drag:":                           "linear or quadratic",
		"force:strength=1,linear=1":       "for drag",
		"force:strength=1,damping=1":      "for harmonic",
		"wind:strength=1,size=2":          "for turbulence",
		"wind:strength=1,power=2":         "need falloff",
		"wind:strength=1,shape=box":       "shape must be one of",
		"wind:strength=1,falloff=cone":    "falloff must be one of",
		"wind:strength=1,noise=-1":        ">= 0",
		"wind:strength=1,falloff=sphere,minDistance=3,maxDistance=2": "below minDistance",
		"wind:1":                   "want key=value",
		"wind:strength=1,seed=1.5": "seed",
	} {
		_, err := scenesculpt.ParseForceField(spec)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: unexpected error %v", spec, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: error %v, want it to mention %q", spec, err, want)
		}
	}
	f := mustField(t, "turbulence:strength=1")
	if f.Size != 1 || f.Shape != scenesculpt.ForceShapePoint || f.Falloff != scenesculpt.ForceFalloffNone || f.Direction != [3]float64{0, 1, 0} {
		t.Fatalf("defaults not filled in: %+v", f)
	}
	spec, err := ParseRigidBodySpec([]byte("bodies: []\nfields:\n  - type: wind\n    direction: [2, 0, 0]\n    strength: 3\n"))
	if err != nil || len(spec.Fields) != 1 || spec.Fields[0].Direction != [3]float64{1, 0, 0} {
		t.Fatalf("bodies file fields: %+v, %v", spec.Fields, err)
	}
	if _, err := ParseRigidBodySpec([]byte("fields:\n  - type: wind\n")); err == nil || !strings.Contains(err.Error(), "fields[0]") {
		t.Fatalf("bad bodies file field: %v", err)
	}
}

func TestRigidBodyWindDriftsDownwind(t *testing.T) {
	sc := loadRigidScene(t, `      - id: crate
        "y": 0.5
        mesh: box
`)
	opts := rigidOpts(48)
	opts.Ground = true
	opts.Defaults.Friction = 0
	opts.Fields = []scenesculpt.ForceField{mustField(t, "wind:direction=1,0,0,strength=4")}
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	ys := track(t, bake.Animation, "crate")
	end := ys[len(ys)-1]
	// 4 N on 1 kg for 2 s on frictionless ground is about 8 m, less the 0.04/s linear damping.
	if end[0] < 6 || end[0] > 8.5 || math.Abs(end[2]) > 0.05 || math.Abs(end[1]-0.5) > 0.05 {
		t.Fatalf("crate should slide about 8 m downwind along +x, ended at %v", end)
	}
	for f := 1; f < len(ys); f++ {
		if ys[f][0] < ys[f-1][0]-1e-6 {
			t.Fatalf("crate moved upwind at frame %d: %v -> %v", f, ys[f-1], ys[f])
		}
	}
	// A heavier crate drifts less under the same wind.
	opts.Defaults.Mass = 4
	heavy, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if he := track(t, heavy.Animation, "crate"); he[len(he)-1][0] > end[0]/3 {
		t.Fatalf("a 4 kg crate drifted %v m, the 1 kg one %v m", he[len(he)-1][0], end[0])
	}
}

func TestRigidBodyDragSlowsBodies(t *testing.T) {
	sc := loadRigidScene(t, `      - id: puck
        "y": 5
        mesh: sphere
`)
	opts := rigidOpts(48)
	opts.Gravity = [3]float64{}
	opts.Defaults.Shape = RigidShapeSphere
	opts.Defaults.LinearDamping = 0
	opts.Defaults.Velocity = [3]float64{3, 0, 0}
	free, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Fields = []scenesculpt.ForceField{mustField(t, "drag:linear=1")}
	dragged, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	fx := track(t, free.Animation, "puck")
	dx := track(t, dragged.Animation, "puck")
	// Free it coasts 6 m in 2 s; with linear drag 1/s it covers 3*(1-e^-2) = 2.59 m.
	if got := fx[len(fx)-1][0]; math.Abs(got-6) > 0.05 {
		t.Fatalf("free puck travelled %v m, want 6", got)
	}
	if got := dx[len(dx)-1][0]; math.Abs(got-3*(1-math.Exp(-2))) > 0.05 {
		t.Fatalf("dragged puck travelled %v m, want %v", got, 3*(1-math.Exp(-2)))
	}
}

func TestRigidBodyFieldsOutOfReachChangeNothing(t *testing.T) {
	sc := loadRigidScene(t, `      - id: a
        "y": 2
        mesh: box
      - id: b
        "x": 1.5
        "y": 3
        mesh: box
`)
	opts := rigidOpts(36)
	opts.Ground = true
	base, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Fields = []scenesculpt.ForceField{mustField(t, "force:origin=100,0,0,strength=50,falloff=sphere,maxDistance=10")}
	same, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(base, same) {
		t.Fatal("a field that reaches no body changed the bake")
	}
}

func TestRigidBodyFieldsDeterministic(t *testing.T) {
	sc := loadRigidScene(t, `      - id: a
        "y": 2
        mesh: box
      - id: b
        "x": 1.5
        "y": 3
        mesh: sphere
`)
	opts := rigidOpts(36)
	opts.Ground = true
	opts.Fields = []scenesculpt.ForceField{
		mustField(t, "turbulence:strength=6,size=0.7,seed=5"),
		mustField(t, "wind:direction=1,0,1,strength=2,noise=0.8,seed=2"),
		mustField(t, "vortex:strength=3"),
	}
	a, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two identical field bakes differ")
	}
	opts.Fields = []scenesculpt.ForceField{{Type: scenesculpt.ForceFieldWind}}
	if _, err := BakeRigidBodies(sc, opts); err == nil || !strings.Contains(err.Error(), "fields[0]") {
		t.Fatalf("invalid field accepted: %v", err)
	}
}

func TestBoidsVortexMakesThemCircle(t *testing.T) {
	opts := boidTestOptions(boidRule(BoidRuleAverageSpeed))
	opts.Wander = 0
	opts.Level = 1
	opts.Frames = 144
	opts.SpawnCenter = [3]float64{4, 5, 0}
	opts.SpawnSize = [3]float64{1, 0, 1}
	// The vortex turns them around +y, and a point attraction stops them spiralling out.
	opts.Fields = []scenesculpt.ForceField{mustField(t, "vortex:strength=6"), mustField(t, "force:strength=-6")}
	res, err := SimulateBoids(nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i := range res.Pos {
		var swept float64
		prev := math.Atan2(res.Pos[i][0][2], res.Pos[i][0][0])
		for f := 1; f < opts.Frames; f++ {
			a := math.Atan2(res.Pos[i][f][2], res.Pos[i][f][0])
			d := a - prev
			for d > math.Pi {
				d -= 2 * math.Pi
			}
			for d < -math.Pi {
				d += 2 * math.Pi
			}
			swept += d
			prev = a
		}
		// Counterclockwise seen from +y is from +x toward -z, a falling atan2(z, x).
		if swept > -math.Pi {
			t.Fatalf("boid %d swept %v rad around the vortex, want over half a counterclockwise turn", i, swept)
		}
		if r := math.Hypot(res.Pos[i][opts.Frames-1][0], res.Pos[i][opts.Frames-1][2]); r > 12 {
			t.Fatalf("boid %d escaped the vortex to radius %v", i, r)
		}
	}
	plain := boidTestOptions(boidRule(BoidRuleAverageSpeed))
	plain.Wander, plain.Level, plain.Frames = 0, 1, 144
	plain.SpawnCenter, plain.SpawnSize = opts.SpawnCenter, opts.SpawnSize
	a, err := SimulateBoids(nil, plain)
	if err != nil {
		t.Fatal(err)
	}
	plain.Fields = []scenesculpt.ForceField{}
	b, err := SimulateBoids(nil, plain)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("an empty field list changed the flock")
	}
	again, err := SimulateBoids(nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res, again) {
		t.Fatal("two identical vortex flocks differ")
	}
}
