package sceneparams

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// frameXf is the spec's world transform of a frame, computed independently of sculpt_frame.go: p goes to pos + s·R·p, with R from rot in the Rz·Ry·Rx convention.
type frameXf struct {
	pos [3]float64
	r   [3][3]float64
	s   float64
}

func newFrameXf(pos, rot [3]float64, s float64) frameXf {
	return frameXf{pos: pos, r: scenesculpt.SculptRotation(rot), s: s}
}

func (x frameXf) Point(p [3]float64) [3]float64 {
	var q [3]float64
	for i := range 3 {
		q[i] = x.pos[i] + x.s*(x.r[i][0]*p[0]+x.r[i][1]*p[1]+x.r[i][2]*p[2])
	}
	return q
}

func (x frameXf) Dir(v [3]float64) [3]float64 {
	var q [3]float64
	for i := range 3 {
		q[i] = x.r[i][0]*v[0] + x.r[i][1]*v[1] + x.r[i][2]*v[2]
	}
	return q
}

// then is the frame x placed in parent: parent·x.
func (x frameXf) then(parent frameXf) frameXf {
	return frameXf{pos: parent.Point(x.pos), r: scenesculpt.MulMat3(parent.r, x.r), s: parent.s * x.s}
}

// compileFrameSrc parses and compiles a sculpt source with pose applied, failing the test on any problem.
func compileFrameSrc(t *testing.T, src, pose string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("frame.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	doc.Pose = pose
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// sameSDF checks that two fields agree within tol at sampled points around want.
func sameSDF(t *testing.T, got, want *sceneclothedit2.SculptField, tol float64) {
	t.Helper()
	rng := rand.New(rand.NewPCG(3, 5))
	for range 3000 {
		p := randomPoint(rng, want)
		if a, b := got.SDF(p[0], p[1], p[2]), want.SDF(p[0], p[1], p[2]); math.Abs(a-b) > tol {
			t.Fatalf("SDF at %v is %.15f, world-written gives %.15f", p, a, b)
		}
	}
}

// TestSculptFrameMatchesWorld checks that every shape bound to a frame with a position, rotation and scale, including one turned by its own rot, a tube with up and a repeated sphere, gives the same field as the same primitives written in sculpt coordinates with the frame's transform applied by hand.
func TestSculptFrameMatchesWorld(t *testing.T) {
	pos, rot, s := [3]float64{0.3, 0.5, -0.1}, [3]float64{0.4, -0.7, 0.25}, 1.5
	fx := newFrameXf(pos, rot, s)
	framed := `version: 1
resolution: 32
smoothness: 0.03
frames:
  - name: limb
    pos: ` + rvec(pos) + `
    rot: ` + rvec(rot) + `
    scale: 1.5
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}
  - {shape: sphere, frame: limb, pos: [0.1, 0.05, 0], radius: 0.06}
  - {shape: capsule, frame: limb, a: [0, 0, 0], b: [0.2, -0.1, 0.05], radius: 0.04, radiusB: 0.02, rot: [0.3, 0, 0]}
  - {shape: ellipsoid, frame: limb, pos: [0.05, 0.1, 0.02], radii: [0.05, 0.03, 0.08]}
  - {shape: box, frame: limb, pos: [-0.1, 0, 0.05], size: [0.06, 0.04, 0.05], round: 0.01, op: subtract, k: 0.01}
  - {shape: torus, frame: limb, pos: [0, -0.1, 0], radius: 0.06, tubeRadius: 0.015}
  - shape: tube
    frame: limb
    up: [0, 1, 0]
    points:
      - {pos: [0, 0, 0.1], radius: 0.02, width: 0.03}
      - {pos: [0.1, 0.02, 0.15], radius: 0.015, width: 0.02}
      - {pos: [0.2, 0, 0.2], radius: 0.005}
  - {shape: sphere, frame: limb, pos: [0, 0.15, 0], radius: 0.03, repeat: {count: 3, offset: [0.1, 0, 0], scale: 0.5}}
`
	// The capsule turns about its midpoint by its own rot first, then the frame moves it.
	own := scenesculpt.SculptRotation([3]float64{0.3, 0, 0})
	mid := [3]float64{0.1, -0.05, 0.025}
	ca, cb := fx.Point(scenesculpt.RotateAbout(own, mid, [3]float64{0, 0, 0})), fx.Point(scenesculpt.RotateAbout(own, mid, [3]float64{0.2, -0.1, 0.05}))
	var spheres strings.Builder
	for j := range 3 {
		tj := float64(j) / 2
		c := fx.Point([3]float64{0.1 * tj, 0.15, 0})
		spheres.WriteString("  - {shape: sphere, pos: " + rvec(c) + ", radius: " + rnum(0.03*(1+(0.5-1)*tj)*s) + "}\n")
	}
	world := `version: 1
resolution: 32
smoothness: 0.03
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}
  - {shape: sphere, pos: ` + rvec(fx.Point([3]float64{0.1, 0.05, 0})) + `, radius: ` + rnum(0.06*s) + `}
  - {shape: capsule, a: ` + rvec(ca) + `, b: ` + rvec(cb) + `, radius: ` + rnum(0.04*s) + `, radiusB: ` + rnum(0.02*s) + `}
  - {shape: ellipsoid, pos: ` + rvec(fx.Point([3]float64{0.05, 0.1, 0.02})) + `, radii: ` + rvec(scenesculpt.Scale3([3]float64{0.05, 0.03, 0.08}, s)) + `, rot: ` + rvec(rot) + `}
  - {shape: box, pos: ` + rvec(fx.Point([3]float64{-0.1, 0, 0.05})) + `, size: ` + rvec(scenesculpt.Scale3([3]float64{0.06, 0.04, 0.05}, s)) + `, round: ` + rnum(0.01*s) + `, rot: ` + rvec(rot) + `, op: subtract, k: 0.01}
  - {shape: torus, pos: ` + rvec(fx.Point([3]float64{0, -0.1, 0})) + `, radius: ` + rnum(0.06*s) + `, tubeRadius: ` + rnum(0.015*s) + `, rot: ` + rvec(rot) + `}
  - shape: tube
    up: ` + rvec(fx.Dir([3]float64{0, 1, 0})) + `
    points:
      - {pos: ` + rvec(fx.Point([3]float64{0, 0, 0.1})) + `, radius: ` + rnum(0.02*s) + `, width: ` + rnum(0.03*s) + `}
      - {pos: ` + rvec(fx.Point([3]float64{0.1, 0.02, 0.15})) + `, radius: ` + rnum(0.015*s) + `, width: ` + rnum(0.02*s) + `}
      - {pos: ` + rvec(fx.Point([3]float64{0.2, 0, 0.2})) + `, radius: ` + rnum(0.005*s) + `}
` + spheres.String()
	got, want := compileFrameSrc(t, framed, ""), compileFrameSrc(t, world, "")
	if len(got.Prims) != len(want.Prims) {
		t.Fatalf("%d primitives, world-written %d", len(got.Prims), len(want.Prims))
	}
	sameSDF(t, got, want, 1e-12)
}

// TestSculptFrameSnapDir checks that a snap's dir is read in the primitive's frame and its gap in sculpt metres: a sphere snapped along -Y of a turned, scaled frame lands where the world-written sphere snapped along the turned direction does.
func TestSculptFrameSnapDir(t *testing.T) {
	rot := [3]float64{0, 0, 0.3}
	fx := newFrameXf([3]float64{0, 0.8, 0}, rot, 2)
	src := func(frame, sphere string) string {
		return `version: 1
resolution: 24
` + frame + `primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
` + sphere
	}
	framed := src(`frames:
  - {name: f, pos: [0, 0.8, 0], rot: `+rvec(rot)+`, scale: 2}
`, "  - {shape: sphere, frame: f, pos: [0, 0, 0], radius: 0.02, k: 0, snap: {gap: 0.01, dir: [0, -1, 0]}}\n")
	world := src("", "  - {shape: sphere, pos: [0, 0.8, 0], radius: 0.04, k: 0, snap: {gap: 0.01, dir: "+rvec(fx.Dir([3]float64{0, -1, 0}))+"}}\n")
	got, want := compileFrameSrc(t, framed, ""), compileFrameSrc(t, world, "")
	g, w := got.Prims[1].Pos, want.Prims[1].Pos
	if d := scenesculpt.Dist3(g, w); d > 1e-9 {
		t.Fatalf("snapped to %v, world-written %v", g, w)
	}
	// The sphere moved along the turned -Y until it sits 0.01 m off the body.
	if d := scenesculpt.Norm3(g) - 0.3; math.Abs(d-0.01) > 1e-6 {
		t.Fatalf("snapped sphere centre is %v m off the body, want the gap 0.01", d)
	}
	if len(got.Snaps()) != 1 || scenesculpt.Dist3(got.Snaps()[0].Pos, g) > 1e-12 {
		t.Fatalf("snaps = %+v, want the snapped position in sculpt space", got.Snaps())
	}
}

// TestSculptFramesNest checks that a frame under a parent composes parent·T·R·S: a sphere and a capsule in the child land at the hand-composed positions, an ellipsoid turns by the product of the rotations, and Frames reports each world matrix in column-major order.
func TestSculptFramesNest(t *testing.T) {
	const src = `version: 1
resolution: 24
frames:
  - {name: body, pos: [0.1, 0.4, 0], rot: [0, 0.5, 0], scale: 2}
  - {name: arm, parent: body, pos: [0.2, 0, 0], rot: [0, 0, -0.8]}
  - {name: hand, parent: arm, pos: [0.15, 0, 0], rot: [0.3, 0, 0], scale: 0.5}
primitives:
  - {shape: sphere, frame: body, pos: [0, 0, 0], radius: 0.1}
  - {shape: sphere, frame: hand, pos: [0.02, 0.01, 0], radius: 0.02}
  - {shape: capsule, frame: arm, a: [0, 0, 0], b: [0.15, 0, 0], radius: 0.02}
  - {shape: ellipsoid, frame: hand, pos: [0, 0, 0], radii: [0.03, 0.01, 0.02], rot: [0, 0.2, 0]}
`
	f := compileFrameSrc(t, src, "")
	body := newFrameXf([3]float64{0.1, 0.4, 0}, [3]float64{0, 0.5, 0}, 2)
	arm := newFrameXf([3]float64{0.2, 0, 0}, [3]float64{0, 0, -0.8}, 1).then(body)
	hand := newFrameXf([3]float64{0.15, 0, 0}, [3]float64{0.3, 0, 0}, 0.5).then(arm)
	near := func(what string, got, want [3]float64) {
		t.Helper()
		if scenesculpt.Dist3(got, want) > 1e-12 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	near("hand sphere", f.Prims[1].Pos, hand.Point([3]float64{0.02, 0.01, 0}))
	if r := f.Prims[1].R1; math.Abs(r-0.02) > 1e-15 {
		t.Errorf("hand sphere radius = %v, want 0.02 (scale 2 · 1 · 0.5)", r)
	}
	near("capsule a", f.Prims[2].A, arm.Point([3]float64{}))
	near("capsule b", f.Prims[2].B, arm.Point([3]float64{0.15, 0, 0}))
	wantRot := scenesculpt.MulMat3(hand.r, scenesculpt.SculptRotation([3]float64{0, 0.2, 0}))
	for i := range 3 {
		for j := range 3 {
			if math.Abs(f.Prims[3].Rot[i][j]-wantRot[i][j]) > 1e-12 {
				t.Fatalf("ellipsoid rot = %v, want %v", f.Prims[3].Rot, wantRot)
			}
		}
	}
	frames := f.Frames()
	if len(frames) != 3 || frames[0].Name != "body" || frames[0].Parent != "" || frames[2].Name != "hand" || frames[2].Parent != "arm" {
		t.Fatalf("frames = %+v", frames)
	}
	m := frames[2].World
	for c := range 3 {
		for r := range 3 {
			if math.Abs(m[c*4+r]-hand.s*hand.r[r][c]) > 1e-12 {
				t.Fatalf("hand world = %v, want column %d of s·R", m, c)
			}
		}
		if math.Abs(m[12+c]-hand.pos[c]) > 1e-12 || m[c*4+3] != 0 {
			t.Fatalf("hand world = %v, want translation %v", m, hand.pos)
		}
	}
	if m[15] != 1 {
		t.Fatalf("hand world = %v, want m[15] = 1", m)
	}
}

// TestSculptFrameScaleLeavesBlend checks that a frame's scale multiplies a primitive's lengths but not its k, colorBlend or snap gap, which stay in sculpt metres.
func TestSculptFrameScaleLeavesBlend(t *testing.T) {
	const src = `version: 1
resolution: 24
smoothness: 0.05
frames:
  - {name: big, scale: 3}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}
  - {shape: capsule, frame: big, a: [0.1, 0, 0], b: [0.2, 0, 0], radius: 0.02, k: 0.01, colorBlend: 0.004, color: '#ff0000'}
  - {shape: sphere, frame: big, pos: [0, 0.2, 0], radius: 0.01}
`
	f := compileFrameSrc(t, src, "")
	c := f.Prims[1]
	if math.Abs(c.R1-0.06) > 1e-15 || math.Abs(c.R2-0.06) > 1e-15 || math.Abs(c.B[0]-0.6) > 1e-15 {
		t.Fatalf("capsule r1, r2, b = %v, %v, %v, want 0.06, 0.06 and x 0.6", c.R1, c.R2, c.B)
	}
	if c.K != 0.01 || c.Cb != 0.004 {
		t.Fatalf("capsule k, colorBlend = %v, %v, want 0.01 and 0.004 unscaled", c.K, c.Cb)
	}
	if k := f.Prims[2].K; k != 0.05 {
		t.Fatalf("framed sphere k = %v, want the document's smoothness 0.05 unscaled", k)
	}
}

// TestSculptFrameMirror checks that a mirrored frame-bound primitive gives the same field as the hand-written world primitive under the same document mirror.
func TestSculptFrameMirror(t *testing.T) {
	rot := [3]float64{0.2, 0.3, -0.4}
	fx := newFrameXf([3]float64{0.25, 0.5, 0.05}, rot, 1.2)
	framed := `version: 1
resolution: 32
smoothness: 0.03
mirror: x
frames:
  - {name: wing, pos: [0.25, 0.5, 0.05], rot: ` + rvec(rot) + `, scale: 1.2}
primitives:
  - {shape: ellipsoid, pos: [0, 0.5, 0], radii: [0.15, 0.2, 0.25]}
  - {shape: capsule, frame: wing, a: [0, 0, 0], b: [0.3, 0.05, -0.1], radius: 0.04, radiusB: 0.015}
  - {shape: ellipsoid, frame: wing, pos: [0.15, 0, -0.05], radii: [0.12, 0.015, 0.06]}
`
	world := `version: 1
resolution: 32
smoothness: 0.03
mirror: x
primitives:
  - {shape: ellipsoid, pos: [0, 0.5, 0], radii: [0.15, 0.2, 0.25]}
  - {shape: capsule, a: ` + rvec(fx.Point([3]float64{})) + `, b: ` + rvec(fx.Point([3]float64{0.3, 0.05, -0.1})) + `, radius: ` + rnum(0.04*1.2) + `, radiusB: ` + rnum(0.015*1.2) + `}
  - {shape: ellipsoid, pos: ` + rvec(fx.Point([3]float64{0.15, 0, -0.05})) + `, radii: ` + rvec(scenesculpt.Scale3([3]float64{0.12, 0.015, 0.06}, 1.2)) + `, rot: ` + rvec(rot) + `}
`
	sameSDF(t, compileFrameSrc(t, framed, ""), compileFrameSrc(t, world, ""), 1e-12)
}

// TestSculptBoneFrame checks that a bone bound to a frame reads its head and tail in that frame, giving the same skeleton and joint matrices as the world head and tail.
func TestSculptBoneFrame(t *testing.T) {
	fx := newFrameXf([3]float64{0, 0.6, 0.1}, [3]float64{0.5, 0, 0}, 1.5)
	head, tail := fx.Point([3]float64{}), fx.Point([3]float64{0, -0.3, 0})
	framed := `version: 1
resolution: 24
frames:
  - {name: thigh, pos: [0, 0.6, 0.1], rot: [0.5, 0, 0], scale: 1.5}
bones:
  - {name: hip, frame: thigh, head: [0, 0, 0], tail: [0, -0.3, 0]}
primitives:
  - {shape: capsule, frame: thigh, a: [0, 0, 0], b: [0, -0.3, 0], radius: 0.05, bone: hip}
`
	world := `version: 1
resolution: 24
bones:
  - {name: hip, head: ` + rvec(head) + `, tail: ` + rvec(tail) + `}
primitives:
  - {shape: capsule, a: ` + rvec(head) + `, b: ` + rvec(tail) + `, radius: 0.075, bone: hip}
`
	got, want := compileFrameSrc(t, framed, ""), compileFrameSrc(t, world, "")
	if scenesculpt.Dist3(got.Bones[0].Head, want.Bones[0].Head) > 1e-12 || scenesculpt.Dist3(got.Bones[0].Tail, want.Bones[0].Tail) > 1e-12 {
		t.Fatalf("bone = %+v, world-written %+v", got.Bones[0], want.Bones[0])
	}
	parse := func(src string) *scenesculpt.SculptDoc {
		doc, ds := ParseSculpt("bone.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		return doc
	}
	gs, _ := skinSculpt(t, parse(framed), math3d.Mat4Identity())
	ws, _ := skinSculpt(t, parse(world), math3d.Mat4Identity())
	gj, wj := gs.Built.Drawables[0].Skin.Joints, ws.Built.Drawables[0].Skin.Joints
	if len(gj) != 1 || len(wj) != 1 {
		t.Fatalf("joints = %d and %d, want 1", len(gj), len(wj))
	}
	gm, wm := gj[0].WorldMatrix(), wj[0].WorldMatrix()
	for i := range gm {
		if math.Abs(float64(gm[i]-wm[i])) > 1e-6 {
			t.Fatalf("joint world matrix = %v, world-written %v", gm, wm)
		}
	}
}

// poseArm is a body with a two-segment arm, an upper arm under a shoulder frame and a forearm under an elbow frame that is its child, and two poses of the elbow.
const poseArm = `version: 1
resolution: 32
frames:
  - {name: shoulder, pos: [0.25, 0.6, 0], rot: [0, 0, -0.3]}
  - {name: elbow, parent: shoulder, pos: [0.3, 0, 0]}
poses:
  bent:
    elbow: {rot: [0, 0, 1.2]}
  reach:
    shoulder: {rot: [0, 0, 0.4]}
    elbow: {rot: [0, -0.5, 0], pos: [0.32, 0, 0]}
primitives:
  - {shape: ellipsoid, pos: [0, 0.4, 0], radii: [0.2, 0.3, 0.15]}
  - {shape: capsule, frame: shoulder, a: [0, 0, 0], b: [0.3, 0, 0], radius: 0.05, radiusB: 0.04}
  - {shape: capsule, frame: elbow, a: [0, 0, 0], b: [0.25, 0, 0], radius: 0.04, radiusB: 0.03}
`

// TestSculptPose checks that a pose replaces only the values it lists: posing the elbow moves only the forearm, every other primitive compiles bit for bit the same, the field is unchanged wherever the forearm is not the nearest surface in either pose, and Frames reports the posed world matrices.
func TestSculptPose(t *testing.T) {
	rest, bent := compileFrameSrc(t, poseArm, ""), compileFrameSrc(t, poseArm, "bent")
	for _, i := range []int{0, 1} {
		if rest.Prims[i].Pos != bent.Prims[i].Pos || rest.Prims[i].A != bent.Prims[i].A || rest.Prims[i].B != bent.Prims[i].B {
			t.Fatalf("primitive %d moved under the elbow pose: %+v, rest %+v", i, bent.Prims[i], rest.Prims[i])
		}
	}
	if rest.Prims[2].B == bent.Prims[2].B {
		t.Fatal("the forearm did not move under the elbow pose")
	}
	if rest.Prims[2].A != bent.Prims[2].A {
		t.Fatalf("the forearm's root moved from %v to %v; the elbow pose only turns it", rest.Prims[2].A, bent.Prims[2].A)
	}
	rng := rand.New(rand.NewPCG(9, 2))
	checked := 0
	for range 4000 {
		p := randomPoint(rng, rest)
		others := math.Min(rest.PrimDistanceOf(0, nil, p[0], p[1], p[2]), rest.PrimDistanceOf(1, nil, p[0], p[1], p[2]))
		if rest.PrimDistanceOf(2, nil, p[0], p[1], p[2]) <= others || bent.PrimDistanceOf(2, nil, p[0], p[1], p[2]) <= others {
			continue
		}
		checked++
		if a, b := rest.SDF(p[0], p[1], p[2]), bent.SDF(p[0], p[1], p[2]); a != b {
			t.Fatalf("SDF at %v away from the forearm changed from %v to %v", p, a, b)
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d points away from the forearm", checked)
	}
	// reach replaces the shoulder's rot and both of the elbow's keys: the elbow sits 0.32 m along the turned shoulder.
	reach := compileFrameSrc(t, poseArm, "reach")
	sh := newFrameXf([3]float64{0.25, 0.6, 0}, [3]float64{0, 0, 0.4}, 1)
	el := newFrameXf([3]float64{0.32, 0, 0}, [3]float64{0, -0.5, 0}, 1).then(sh)
	if scenesculpt.Dist3(reach.Prims[2].A, el.Point([3]float64{})) > 1e-12 || scenesculpt.Dist3(reach.Prims[2].B, el.Point([3]float64{0.25, 0, 0})) > 1e-12 {
		t.Fatalf("reach forearm = %v..%v, want %v..%v", reach.Prims[2].A, reach.Prims[2].B, el.Point([3]float64{}), el.Point([3]float64{0.25, 0, 0}))
	}
	if w := reach.Frames()[1].World; math.Abs(w[12]-el.pos[0]) > 1e-12 || math.Abs(w[13]-el.pos[1]) > 1e-12 {
		t.Fatalf("reach elbow world = %v, want translation %v", w, el.pos)
	}
}

// TestSculptFrameErrors checks that each frame, pose and frame-binding mistake is an error on the line of the key at fault.
func TestSculptFrameErrors(t *testing.T) {
	const prim = "primitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}\n"
	for _, tc := range []struct {
		name, src, pose, line, want string
	}{
		{"unknown frame", "version: 1\nframes:\n  - {name: a}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.2, frame: b}\n", "", "frame: b", `unknown frame "b"`},
		{"unknown parent", "version: 1\nframes:\n  - {name: a, parent: z}\n" + prim, "", "parent: z", `parent "z" is not a frame declared before "a"`},
		{"later parent", "version: 1\nframes:\n  - {name: a, parent: b}\n  - {name: b}\n" + prim, "", "parent: b", `parent "b" is not a frame declared before "a"`},
		{"duplicate", "version: 1\nframes:\n  - {name: a}\n  - name: a\n" + prim, "", "- name: a", `frame "a" is declared twice`},
		{"default", "version: 1\nframes:\n  - name: default\n" + prim, "", "name: default", `"default" is reserved`},
		{"no name", "version: 1\nframes:\n  - pos: [0, 1, 0]\n" + prim, "", "pos: [0, 1, 0]", "every frame needs a name"},
		{"zero scale", "version: 1\nframes:\n  - {name: a, scale: 0}\n" + prim, "", "scale: 0", "must be positive"},
		{"negative scale", "version: 1\nframes:\n  - name: a\n    scale: -2\n" + prim, "", "scale: -2", "must be positive"},
		{"nan scale", "version: 1\nframes:\n  - name: a\n    scale: .nan\n" + prim, "", "scale: .nan", "must be a finite number"},
		{"inf pos", "version: 1\nframes:\n  - name: a\n    pos: [0, .inf, 0]\n" + prim, "", "pos: [0, .inf, 0]", "must be a finite number"},
		{"pose unknown frame", "version: 1\nframes:\n  - name: a\nposes:\n  wave:\n    b: {rot: [0, 1, 0]}\n" + prim, "", "b: {rot", `pose "wave" names unknown frame "b"`},
		{"pose nan", "version: 1\nframes:\n  - name: a\nposes:\n  wave:\n    a:\n      rot: [0, .nan, 0]\n" + prim, "", "rot: [0, .nan, 0]", "must be a finite number"},
		{"unknown pose", "version: 1\nframes:\n  - name: a\nposes:\n  wave:\n    a: {rot: [0, 1, 0]}\n  sit: {}\n" + prim, "jump", "poses:", `unknown pose "jump" (the sculpt's poses are sit, wave)`},
		{"no poses", "version: 1\n" + prim, "jump", "", `unknown pose "jump" (the sculpt declares no poses)`},
		{"group frame", "version: 1\ngroups:\n  - {name: g, frame: q}\n" + prim, "", "frame: q", `unknown frame "q"`},
		{"bone frame", "version: 1\nbones:\n  - {name: hip, head: [0, 1, 0], tail: [0, 0, 0], frame: q}\n" + prim, "", "frame: q", `unknown frame "q"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, ds := ParseSculpt("frame.sculpt.yaml", []byte(tc.src))
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			doc.Pose = tc.pose
			_, err := sceneclothedit2.CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled without an error")
			}
			d := scenesculpt.SculptDiagnostic("frame.sculpt.yaml", []byte(tc.src), err)
			if !strings.Contains(d.Message, tc.want) {
				t.Errorf("message = %q, want it to contain %q", d.Message, tc.want)
			}
			if tc.line == "" {
				if d.Line != 0 {
					t.Errorf("line = %d, want none", d.Line)
				}
				return
			}
			if want := paintLineOf(t, tc.src, tc.line); d.Line != want {
				t.Errorf("line = %d (field %q), want %d", d.Line, d.Field, want)
			}
		})
	}
	var many strings.Builder
	many.WriteString("version: 1\nframes:\n")
	for i := range scenesculpt.SculptMaxFrames + 1 {
		many.WriteString("  - name: f" + rnum(float64(i)) + "\n")
	}
	many.WriteString(prim)
	doc, ds := ParseSculpt("frame.sculpt.yaml", []byte(many.String()))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if _, err := sceneclothedit2.CompileSculpt(doc, 0); err == nil || !strings.Contains(err.Error(), "more than the 256") {
		t.Fatalf("257 frames: err = %v, want a limit error", err)
	}
}

// TestSculptFrameGroupDefault checks that a group's frame places the members that set none, and a member's own frame overrides it.
func TestSculptFrameGroupDefault(t *testing.T) {
	const src = `version: 1
resolution: 24
frames:
  - {name: up, pos: [0, 1, 0]}
  - {name: side, pos: [1, 0, 0]}
groups:
  - {name: g, frame: up}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1, group: g}
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1, group: g, frame: side}
`
	f := compileFrameSrc(t, src, "")
	if f.Prims[1].Pos != [3]float64{0, 1, 0} || f.Prims[2].Pos != [3]float64{1, 0, 0} {
		t.Fatalf("member positions = %v and %v, want the group's frame [0 1 0] and the member's own [1 0 0]", f.Prims[1].Pos, f.Prims[2].Pos)
	}
}

// TestSculptUnusedFramesUnchanged checks that frames nothing binds, and an identity frame something binds, leave the field and mesh exactly as the file without them.
func TestSculptUnusedFramesUnchanged(t *testing.T) {
	const body = `primitives:
  - {shape: ellipsoid, pos: [0, 0.4, 0], radii: [0.2, 0.3, 0.15], rot: [0.1, 0.2, 0]}
  - {shape: capsule, a: [0.1, 0.5, 0], b: [0.4, 0.3, 0.1], radius: 0.05, FRAME}
  - shape: tube
    points:
      - {pos: [0, 0.7, 0], radius: 0.03}
      - {pos: [0, 0.9, 0.1], radius: 0.01}
`
	plain := "version: 1\nresolution: 32\nsmoothness: 0.03\n" + strings.Replace(body, ", FRAME", "", 1)
	framed := "version: 1\nresolution: 32\nsmoothness: 0.03\nframes:\n  - {name: id}\n  - {name: moved, pos: [1, 2, 3], rot: [0.1, 0, 0], scale: 2}\nposes:\n  p:\n    moved: {pos: [0, 0, 0]}\n" + strings.Replace(body, "FRAME", "frame: id", 1)
	a, b := compileFrameSrc(t, plain, ""), compileFrameSrc(t, framed, "p")
	am, _, err := a.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	bm, _, err := b.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if len(am.Positions) != len(bm.Positions) || len(am.Indices) != len(bm.Indices) {
		t.Fatalf("mesh has %d vertices and %d indices, without frames %d and %d", len(bm.Positions), len(bm.Indices), len(am.Positions), len(am.Indices))
	}
	for i := range am.Positions {
		if am.Positions[i] != bm.Positions[i] {
			t.Fatalf("vertex %d is %v, without frames %v", i, bm.Positions[i], am.Positions[i])
		}
	}
	for i := range am.Indices {
		if am.Indices[i] != bm.Indices[i] {
			t.Fatalf("index %d differs", i)
		}
	}
}
