package sceneboids

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func loadRigidScene(t *testing.T, objects string) *sceneclothedit1.Scene {
	t.Helper()
	src := "version: 4\nname: Rigid\nlayers:\n  - name: main\n    objects:\n" + objects
	sc, ds, err := sceneclothedit1.LoadBytes("rigid.scene.yaml", []byte(src), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	return sc
}

func rigidOpts(frames int) RigidBodyOptions {
	return RigidBodyOptions{
		Defaults: RigidBodySettings{
			Type:           RigidBodyActive,
			Shape:          RigidShapeConvex,
			Mass:           DefaultRigidMass,
			Friction:       DefaultRigidFriction,
			LinearDamping:  DefaultRigidLinearDamping,
			AngularDamping: DefaultRigidAngularDamping,
			Deactivation:   true,
		},
		Gravity:    [3]float64{0, -9.81, 0},
		FPS:        DefaultRigidFPS,
		Frames:     frames,
		Substeps:   DefaultRigidSubsteps,
		Iterations: DefaultRigidIterations,
		ClipName:   "rigidbody",
	}
}

// track returns the baked translation keys of node.
func track(t *testing.T, a scenemodel.GLBAnimation, node string) [][3]float64 {
	t.Helper()
	for _, ch := range a.Channels {
		if ch.NodeName == node && ch.Path == scenemodel.GLBPathTranslation {
			out := make([][3]float64, len(ch.Translations))
			for i, p := range ch.Translations {
				out[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			return out
		}
	}
	t.Fatalf("no translation channel on %q", node)
	return nil
}

func TestRigidBodyStackStaysStable(t *testing.T) {
	sc := loadRigidScene(t, `      - id: a
        "y": 0.5
        mesh: box
      - id: b
        "y": 1.5
        mesh: box
      - id: c
        "y": 2.5
        mesh: box
`)
	opts := rigidOpts(72)
	opts.Ground = true
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"a", "b", "c"} {
		for f, p := range track(t, bake.Animation, name) {
			want := 0.5 + float64(i)
			if math.Abs(p[1]-want) > 0.01 || math.Hypot(p[0], p[2]) > 0.01 {
				t.Fatalf("%s drifted at frame %d: %v, want y %v", name, f, p, want)
			}
		}
	}
	if bake.SettledAt < 0 {
		t.Fatalf("stack never fell asleep: %+v", bake.Bodies)
	}
}

func TestRigidBodyBounceDecays(t *testing.T) {
	sc := loadRigidScene(t, `      - id: ball
        "y": 3
        mesh: sphere
`)
	opts := rigidOpts(120)
	opts.Ground = true
	opts.Defaults.Shape = RigidShapeSphere
	opts.Defaults.Bounciness = 0.7
	opts.Defaults.Deactivation = false
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	ys := track(t, bake.Animation, "ball")
	var peaks []float64
	for f := 1; f+1 < len(ys); f++ {
		if ys[f][1] > ys[f-1][1] && ys[f][1] >= ys[f+1][1] && ys[f][1] > 0.55 {
			peaks = append(peaks, ys[f][1])
		}
	}
	if len(peaks) < 2 {
		t.Fatalf("want at least two bounces, got peaks %v", peaks)
	}
	prev := ys[0][1]
	for _, p := range peaks {
		if p >= prev {
			t.Fatalf("bounce peaks must fall: start %v, peaks %v", ys[0][1], peaks)
		}
		prev = p
	}
	for f, p := range ys {
		if p[1] < 0.5-0.02 {
			t.Fatalf("ball sank into the ground at frame %d: y=%v", f, p[1])
		}
	}
}

func TestRigidBodyExplosionPushesShardsOutward(t *testing.T) {
	var b strings.Builder
	names := []string{"s0", "s1", "s2", "s3"}
	xs := []string{"0.3", "-0.3", "0.3", "-0.3"}
	zs := []string{"0.3", "0.3", "-0.3", "-0.3"}
	for i, n := range names {
		b.WriteString("      - id: " + n + "\n        x: " + xs[i] + "\n        \"y\": 1\n        posZ: " + zs[i] + "\n        scaleX: 0.25\n        scaleY: 0.25\n        scaleZ: 0.25\n        mesh: box\n")
	}
	sc := loadRigidScene(t, b.String())
	opts := rigidOpts(12)
	opts.Gravity = [3]float64{}
	opts.Explode = &[3]float64{0, 1, 0}
	opts.Force = 4
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		tr := track(t, bake.Animation, n)
		r0 := math.Hypot(tr[0][0], tr[0][2])
		r1 := math.Hypot(tr[len(tr)-1][0], tr[len(tr)-1][2])
		if r1 < r0+0.5 {
			t.Fatalf("%s moved from radius %v only to %v", n, r0, r1)
		}
	}
}

func TestRigidBodyRulesAndPassive(t *testing.T) {
	sc := loadRigidScene(t, `      - id: floor
        "y": -0.1
        scaleX: 4
        scaleY: 0.2
        scaleZ: 4
        mesh: box
      - id: crate
        "y": 2
        mesh: box
      - id: prop
        "y": 5
        mesh: box
`)
	rules, err := ParseRigidBodyRules([]byte("bodies:\n  - match: fl*\n    type: passive\n    shape: mesh\n  - match: prop\n    type: none\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts := rigidOpts(48)
	opts.Rules = rules
	bake, err := BakeRigidBodies(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if bake.Active != 1 || bake.Passive != 1 || len(bake.Bodies) != 2 {
		t.Fatalf("want one active and one passive body, got %+v", bake.Bodies)
	}
	for _, ch := range bake.Animation.Channels {
		if ch.NodeName != "crate" {
			t.Fatalf("only the active crate is keyed, got a channel on %q", ch.NodeName)
		}
	}
	if y := bake.Bodies[1].End[1]; math.Abs(y-0.5) > 0.02 {
		t.Fatalf("crate rests at y=%v, want 0.5 on the mesh floor", y)
	}

	for _, bad := range []string{
		"bodies:\n  - match: crate\n    type: wobbly\n",
		"bodies:\n  - match: crate\n    bounciness: 2\n",
		"bodies:\n  - type: passive\n",
		"bodies:\n  - match: crate\n    colour: red\n",
	} {
		if _, err := ParseRigidBodyRules([]byte(bad)); err == nil {
			t.Fatalf("want an error for %q", bad)
		}
	}
	opts.Rules = []RigidBodyRule{{Match: "nothing*"}}
	if _, err := BakeRigidBodies(sc, opts); err == nil || !strings.Contains(err.Error(), "matches no node") {
		t.Fatalf("want a rule matching no node to fail, got %v", err)
	}
	opts.Rules = []RigidBodyRule{{Match: "crate", Shape: RigidShapeMesh}}
	if _, err := BakeRigidBodies(sc, opts); err == nil {
		t.Fatal("want an active mesh shape to fail")
	}
}
