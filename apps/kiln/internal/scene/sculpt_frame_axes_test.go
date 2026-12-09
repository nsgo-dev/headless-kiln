package scene

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestSculptFrameAxesMatchRot checks that a frame given by x and up is the frame of the rot that turns +X and +Y onto them: the same field and mesh.
func TestSculptFrameAxesMatchRot(t *testing.T) {
	const src = `version: 1
resolution: 40
smoothness: 0.02
frames:
  - name: arm
    pos: [0.1, 0.3, 0]
    ORIENT
primitives:
  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.15}
  - {shape: capsule, frame: arm, a: [0, 0, 0], b: [0.3, 0, 0], radius: 0.04}
  - {shape: ellipsoid, frame: arm, pos: [0.3, 0.02, 0.01], radii: [0.06, 0.03, 0.04]}
`
	c, s := math.Cos(0.6), math.Sin(0.6)
	rot := compileSnapSrc(t, strings.Replace(src, "ORIENT", "rot: [0.3, 0, 0.6]", 1), 0)
	// rot [0.3, 0, 0.6] is Rz(0.6)·Rx(0.3): +X goes to (c, s, 0) and +Y to Rz·(0, cos 0.3, sin 0.3).
	up := [3]float64{-s * math.Cos(0.3), c * math.Cos(0.3), math.Sin(0.3)}
	axes := compileSnapSrc(t, strings.Replace(src, "ORIENT", "x: "+rvec([3]float64{c, s, 0})+"\n    up: "+rvec(up), 1), 0)
	// rot goes through NSGo Game's float32 quaternion, so the two agree to about 1e-8.
	rng := rand.New(rand.NewPCG(3, 5))
	for range 2000 {
		p := randomPoint(rng, rot)
		if a, b := axes.SDF(p[0], p[1], p[2]), rot.SDF(p[0], p[1], p[2]); math.Abs(a-b) > 1e-7 {
			t.Fatalf("SDF at %v is %.12f with x and up, %.12f with rot", p, a, b)
		}
	}
	// With no up, +Y is the world's +Y made perpendicular to +X, as for rot [0, 0, 0.6].
	compareSculpts(t, compileSnapSrc(t, strings.Replace(src, "ORIENT", "x: [2, 0, 0]", 1), 0), compileSnapSrc(t, strings.Replace(src, "ORIENT", "rot: [0, 0, 0]", 1), 0))
}

// TestSculptFrameLookAt checks that lookAt aims the frame's +X from its pos at the point, also when a pose moves the frame or aims it elsewhere.
func TestSculptFrameLookAt(t *testing.T) {
	const src = `version: 1
resolution: 32
frames:
  - name: neck
    pos: [0, 0.4, 0]
    lookAt: [0.3, 0.8, 0.2]
poses:
  low:
    neck: {pos: [0, 0.2, 0]}
  aim:
    neck: {lookAt: [0, 0.4, 1], up: [0, 1, 0]}
  turn:
    neck: {rot: [0, 1.5707963267948966, 0]}
primitives:
  - {shape: sphere, pos: [0, 0.2, 0], radius: 0.25}
  - {shape: capsule, frame: neck, a: [0, 0, 0], b: [0.2, 0, 0], radius: 0.05}
`
	for _, tc := range []struct {
		pose     string
		from, at [3]float64
	}{
		{"", [3]float64{0, 0.4, 0}, [3]float64{0.3, 0.8, 0.2}},
		{"low", [3]float64{0, 0.2, 0}, [3]float64{0.3, 0.8, 0.2}},
		{"aim", [3]float64{0, 0.4, 0}, [3]float64{0, 0.4, 1}},
		{"turn", [3]float64{0, 0.4, 0}, [3]float64{0, 0.4, -1}},
	} {
		doc, ds := ParseSculpt("f.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		doc.Pose = tc.pose
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		cp := &f.prims[1]
		want := sub3(tc.at, tc.from)
		want = [3]float64{tc.from[0] + 0.2*unit3(want)[0], tc.from[1] + 0.2*unit3(want)[1], tc.from[2] + 0.2*unit3(want)[2]}
		if dist3(cp.a, tc.from) > 1e-12 || dist3(cp.b, want) > 1e-12 {
			t.Errorf("pose %q: capsule from %v to %v, want %v to %v", tc.pose, cp.a, cp.b, tc.from, want)
		}
	}
}

// TestSculptFrameAxesErrors checks that each misuse of x, up and lookAt is an error on its line.
func TestSculptFrameAxesErrors(t *testing.T) {
	const base = `version: 1
resolution: 24
frames:
  - name: arm
    pos: [0, 0.3, 0]
    x: [1, 0, 0]
poses:
  p:
    arm: {pos: [0, 0.2, 0]}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
  - {shape: sphere, frame: arm, pos: [0.3, 0, 0], radius: 0.05}
`
	compileSnapSrc(t, base, 0)
	for _, tc := range []struct {
		name, src, lineHas, msgHas string
	}{
		{"rot and x", strings.Replace(base, "    x: [1, 0, 0]", "    x: [1, 0, 0]\n    rot: [0, 1, 0]", 1), "x: [1, 0, 0]", "rot and x both set"},
		{"x and lookAt", strings.Replace(base, "    x: [1, 0, 0]", "    x: [1, 0, 0]\n    lookAt: [1, 1, 1]", 1), "lookAt:", "x and lookAt both set"},
		{"up alone", strings.Replace(base, "    x: [1, 0, 0]", "    up: [0, 1, 0]", 1), "up: [0, 1, 0]", "needs one of them"},
		{"zero x", strings.Replace(base, "x: [1, 0, 0]", "x: [0, 0, 0]", 1), "x: [0, 0, 0]", "must not be zero length"},
		{"parallel up", strings.Replace(base, "    x: [1, 0, 0]", "    x: [1, 0, 0]\n    up: [-2, 0, 0]", 1), "up: [-2, 0, 0]", "parallel to the frame's +X"},
		{"look at itself", strings.Replace(base, "    x: [1, 0, 0]", "    lookAt: [0, 0.3, 0]", 1), "lookAt:", "gives +X no direction"},
		{"pose rot and x", strings.Replace(base, "{pos: [0, 0.2, 0]}", "{rot: [0, 1, 0], x: [0, 1, 0]}", 1), "arm: {rot", "rot and x both set"},
		{"pose up alone", strings.Replace(base, "{pos: [0, 0.2, 0]}", "{up: [0, 0, 1]}", 1), "arm: {up", "needs one of them"},
		{"frame key", strings.Replace(base, "x: [1, 0, 0]", "lookat: [1, 0, 0]", 1), "lookat:", "field lookat not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, msg, _ := snapErr(t, tc.src)
			if want := paintLineOf(t, tc.src, tc.lineHas); line != want {
				t.Errorf("line %d, want %d (%s)", line, want, msg)
			}
			if !strings.Contains(msg, tc.msgHas) {
				t.Errorf("message %q lacks %q", msg, tc.msgHas)
			}
		})
	}
}
