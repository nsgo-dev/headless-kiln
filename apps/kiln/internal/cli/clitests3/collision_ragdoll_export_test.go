package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// ragdollExportBack undoes an engine's axes and units, independently of the exporter: pos maps a position, quat a rotation and axis a rotation axis back into glTF's frame of the same bone, in metres.
var ragdollExportBack = map[string]struct {
	pos, axis func([3]float64) cadcore.Vec3
	quat      func([4]float64) [4]float64
	scale     float64
}{
	"unity": {
		pos:   func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: -v[0], Y: v[1], Z: v[2]} },
		axis:  func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: -v[1], Z: -v[2]} },
		quat:  func(q [4]float64) [4]float64 { return [4]float64{q[0], -q[1], -q[2], q[3]} },
		scale: 1,
	},
	"unreal": {
		pos:   func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: v[2], Z: v[1]} },
		axis:  func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: -v[0], Y: -v[2], Z: -v[1]} },
		quat:  func(q [4]float64) [4]float64 { return [4]float64{-q[0], -q[2], -q[1], q[3]} },
		scale: 100,
	},
	"godot": {
		pos:   func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]} },
		axis:  func(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]} },
		quat:  func(q [4]float64) [4]float64 { return q },
		scale: 1,
	},
}

func rv3(a [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: a[0], Y: a[1], Z: a[2]} }

func testQuatRotate(q [4]float64, v cadcore.Vec3) cadcore.Vec3 {
	u := cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}
	t := u.Cross(v).Scale(2)
	return v.Add(t.Scale(q[3])).Add(u.Cross(t))
}

// TestCollisionRagdollExport exports the autorigged humanoid's ragdoll for every engine twice and checks the files match, that the ragdoll YAML is the one written without -engine, and that every engine's sidecar lists every body and joint with numbers that map back onto the YAML's.
func TestCollisionRagdollExport(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)

	plainYAML := filepath.Join(dir, "plain.ragdoll.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", plainYAML, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("collision -ragdoll: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "exportFiles") {
		t.Error("the report without -engine lists export files")
	}

	var outs []map[string][]byte
	for run := range 2 {
		outDir := filepath.Join(dir, []string{"a", "b"}[run])
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		yamlPath := filepath.Join(outDir, "human.ragdoll.yaml")
		code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", yamlPath, "-engine", "unreal,unity,godot,nsgo", "-out-dir", outDir, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("collision -ragdoll -engine (run %d): exit %d\n%s\n%s", run, code, stdout, stderr)
		}
		var res clicore.CollisionCommandResult
		clitest1.DecodeOne(t, stdout, &res)
		files := map[string][]byte{}
		for _, p := range append(res.ExportFiles, yamlPath) {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			files[filepath.Base(p)] = b
		}
		outs = append(outs, files)
	}
	stem := strings.TrimSuffix(filepath.Base(rigged), filepath.Ext(rigged))
	want := []string{stem + ".ragdoll.unreal.json", stem + "_ragdoll_unreal.py", stem + ".ragdoll.unity.json", "KilnRagdollImporter.cs", stem + ".ragdoll.godot.json", stem + "_ragdoll_godot.gd", stem + ".ragdoll.scene.yaml"}
	for _, name := range want {
		if outs[0][name] == nil {
			t.Fatalf("no %s among %v", name, slices.Collect(func(yield func(string) bool) {
				for k := range outs[0] {
					if !yield(k) {
						return
					}
				}
			}))
		}
	}
	for name, data := range outs[0] {
		if !bytes.Equal(data, outs[1][name]) {
			t.Errorf("two runs wrote different %s", name)
		}
	}
	plain, err := os.ReadFile(plainYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain, outs[0]["human.ragdoll.yaml"]) {
		t.Error("-engine changed the ragdoll YAML")
	}

	var rag collision.Ragdoll
	if err := yaml.Unmarshal(plain, &rag); err != nil {
		t.Fatal(err)
	}
	sc, _, _, err := cliassemble2.LoadModelGLB(rigged, clicore.ModelVars{})
	if err != nil {
		t.Fatal(err)
	}
	rest := clicore.RagdollBoneRest(sc)

	for _, engine := range []string{"unreal", "unity", "godot"} {
		back := ragdollExportBack[engine]
		var side authormeshislands.RagdollSidecar
		if err := json.Unmarshal(outs[0][stem+".ragdoll."+engine+".json"], &side); err != nil {
			t.Fatalf("%s sidecar: %v", engine, err)
		}
		if side.Engine != engine || side.TotalMass != rag.TotalMass || len(side.Manual) == 0 {
			t.Errorf("%s sidecar header = %q %g, %d manual steps", engine, side.Engine, side.TotalMass, len(side.Manual))
		}
		if len(side.Bodies) != len(rag.Bodies) || len(side.Joints) != len(rag.Joints) {
			t.Fatalf("%s: %d bodies %d joints, want %d and %d", engine, len(side.Bodies), len(side.Joints), len(rag.Bodies), len(rag.Joints))
		}
		// The engine's capsule axis in the shape's own frame: Unreal's KSphylElem runs along Z, Unity's and Godot's capsules along Y.
		capAxis := [3]float64{0, 1, 0}
		if engine == "unreal" {
			capAxis = [3]float64{0, 0, 1}
		}
		for i, b := range rag.Bodies {
			sb := side.Bodies[i]
			if sb.Bone != b.Bone || sb.Shape != string(b.Shape) || sb.Mass != b.Mass {
				t.Errorf("%s body %d = %s %s %g kg, want %s %s %g", engine, i, sb.Bone, sb.Shape, sb.Mass, b.Bone, b.Shape, b.Mass)
				continue
			}
			br := rest[b.Bone]
			world := func(local cadcore.Vec3) cadcore.Vec3 {
				return testQuatRotate(br.Rot, local.Scale(br.Scale)).Add(br.Pos)
			}
			if d := world(back.pos(sb.Center).Scale(1 / back.scale)).Sub(rv3(b.Center)).Len(); d > 1e-5 {
				t.Errorf("%s %s center is %g m off", engine, b.Bone, d)
			}
			qWorld := func(q [4]float64) [4]float64 {
				l := back.quat(q)
				a, bq := br.Rot, l
				return [4]float64{
					a[3]*bq[0] + a[0]*bq[3] + a[1]*bq[2] - a[2]*bq[1],
					a[3]*bq[1] - a[0]*bq[2] + a[1]*bq[3] + a[2]*bq[0],
					a[3]*bq[2] + a[0]*bq[1] - a[1]*bq[0] + a[2]*bq[3],
					a[3]*bq[3] - a[0]*bq[0] - a[1]*bq[1] - a[2]*bq[2],
				}
			}(sb.Rotation)
			// The engine's capsule axis, turned by the shape's rotation in the engine, maps back onto the fitted long axis.
			long := testQuatRotate(qWorld, back.pos(capAxis))
			if b.Shape != collision.Sphere && math.Abs(math.Abs(long.Dot(rv3(b.Axis)))-1) > 1e-5 {
				t.Errorf("%s %s long axis %v, want along %v", engine, b.Bone, long, b.Axis)
			}
			k := back.scale * br.Scale
			switch b.Shape {
			case collision.Capsule:
				if math.Abs(sb.Radius/k-b.Radius) > 1e-5 || math.Abs(sb.Height/k-b.Height) > 1e-5 || math.Abs((sb.Length+2*sb.Radius)/k-b.Height) > 1e-5 {
					t.Errorf("%s %s capsule r=%g h=%g len=%g, want r=%g h=%g", engine, b.Bone, sb.Radius, sb.Height, sb.Length, b.Radius, b.Height)
				}
				if engine == "unity" && (sb.Direction == nil || *sb.Direction < -1 || *sb.Direction > 2) {
					t.Errorf("unity %s direction = %v", b.Bone, sb.Direction)
				}
			case collision.Sphere:
				if math.Abs(sb.Radius/k-b.Radius) > 1e-5 {
					t.Errorf("%s %s sphere r=%g, want %g", engine, b.Bone, sb.Radius, b.Radius)
				}
			case collision.Box:
				// Each engine extent, along the engine axis the box's own axis maps to, is twice the fitted half extent along it.
				size := back.pos(*sb.Size)
				for a := range 3 {
					if math.Abs(math.Abs(size.Axis(a))/k-2*b.HalfExtents[a]) > 1e-5 {
						t.Errorf("%s %s box size %v, want twice %v", engine, b.Bone, *sb.Size, *b.HalfExtents)
					}
				}
			}
		}
		for i, j := range rag.Joints {
			sj := side.Joints[i]
			if sj.Parent != j.Parent || sj.Child != j.Child || sj.Type != j.Type {
				t.Errorf("%s joint %d = %s-%s %s, want %s-%s %s", engine, i, sj.Parent, sj.Child, sj.Type, j.Parent, j.Child, j.Type)
				continue
			}
			cr := rest[j.Child]
			if d := testQuatRotate(cr.Rot, back.pos(sj.Anchor).Scale(cr.Scale/back.scale)).Add(cr.Pos).Sub(rv3(j.Anchor)).Len(); d > 1e-5 {
				t.Errorf("%s %s anchor is %g m off", engine, j.Child, d)
			}
			twist := testQuatRotate(cr.Rot, back.axis(sj.TwistAxis))
			if d := twist.Sub(rv3(j.Axis).Norm()).Len(); d > 1e-5 {
				t.Errorf("%s %s twist axis %v, want %v", engine, j.Child, twist, j.Axis)
			}
			swing := testQuatRotate(cr.Rot, back.axis(sj.SwingAxis))
			if d := swing.Sub(authormeshislands.RagdollSwingAxis(rv3(j.Axis).Norm())).Len(); d > 1e-5 {
				t.Errorf("%s %s swing axis %v, want the shared convention", engine, j.Child, swing)
			}
			tmin, tmax, s1, s2 := j.TwistMinDeg, j.TwistMaxDeg, j.Swing1Deg, j.Swing2Deg
			if j.Type == collision.JointHinge {
				tmin, tmax = j.HingeLimitsDeg()
				s1, s2 = 0, 0
			}
			if sj.TwistMinDeg != tmin || sj.TwistMaxDeg != tmax || sj.Swing1Deg != s1 || sj.Swing2Deg != s2 {
				t.Errorf("%s %s limits twist [%g, %g] swing %g/%g, want [%g, %g] %g/%g", engine, j.Child, sj.TwistMinDeg, sj.TwistMaxDeg, sj.Swing1Deg, sj.Swing2Deg, tmin, tmax, s1, s2)
			}
			if engine == "unreal" {
				u := sj.Unreal
				got := []float64{u.TwistDeg, u.Swing1Deg, u.Swing2Deg}
				want := []float64{max(math.Abs(tmin), math.Abs(tmax)), s1, s2}
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) || u.Alignment <= 0 || u.Alignment > 1 {
					t.Errorf("unreal %s limits %+v, want the ranges %v", j.Child, u, want)
				}
			}
		}
	}
	for name, marker := range map[string]string{stem + "_ragdoll_unreal.py": stem + ".ragdoll.unreal.json", stem + "_ragdoll_godot.gd": stem + ".ragdoll.godot.json", "KilnRagdollImporter.cs": "CharacterJoint"} {
		if !bytes.Contains(outs[0][name], []byte(marker)) {
			t.Errorf("%s does not mention %s", name, marker)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{rigged, "-ragdoll", "-engine", "unity"}, "-engine and -out-dir go together"},
		{[]string{rigged, "-ragdoll", "-out-dir", dir, "-json"}, "-engine and -out-dir go together"},
		{[]string{rigged, "-ragdoll", "-engine", "cryengine", "-out-dir", dir}, "want one of"},
		{[]string{rigged, "-mode", "hull", "-o", filepath.Join(dir, "x.glb"), "-engine", "unity", "-out-dir", dir}, "-engine needs -ragdoll"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"collision"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("collision %v: exit %d, out=%q err=%q, want usage %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}

// TestCollisionRagdollExportNSGoFalls loads the NSGo Game export of the humanoid's ragdoll, checks its joints keep the YAML's limits, and drops it half a metre onto a floor for three seconds: no position goes NaN, every joint stays connected and ends within its limits, and two runs end in the same place.
func TestCollisionRagdollExportNSGoFalls(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)
	yamlPath := filepath.Join(dir, "human.ragdoll.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", yamlPath, "-engine", "nsgo", "-out-dir", dir); code != clicore.ExitOK {
		t.Fatalf("collision -ragdoll -engine nsgo: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var rag collision.Ragdoll
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &rag); err != nil {
		t.Fatal(err)
	}
	stem := strings.TrimSuffix(filepath.Base(rigged), filepath.Ext(rigged))
	sceneRaw, err := os.ReadFile(filepath.Join(dir, stem+".ragdoll.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	const deg = 180 / math.Pi
	run := func() map[string]physics3d.Vec3 {
		doc, err := sceneformat.Parse(sceneRaw)
		if err != nil {
			t.Fatal(err)
		}
		built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
		if err != nil {
			t.Fatal(err)
		}
		// Twenty solver iterations, as kiln ragdoll steps its own rigs, which a game sets in game.yaml; physics3d's default of 8 lets joints go a few degrees further past their limits when the ragdoll lands.
		ph, err := scenemodel.BuildPhysics(built, &sceneformat.PhysicsSettings{SolverIterations3D: 20}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for id := range ph.Joints {
			if !strings.HasPrefix(id, "joint_") {
				t.Errorf("%s is a joint that joins no bones", id)
			}
		}
		if len(ph.Bodies) != len(rag.Bodies) || len(ph.Joints) != len(rag.Joints) {
			t.Fatalf("physics has %d bodies and %d joints, want %d and %d", len(ph.Bodies), len(ph.Joints), len(rag.Bodies), len(rag.Joints))
		}
		// The bodies that touch at rest without a joint between them never collide: each pair is a collisionIgnore3d object.
		ignored := map[[2]*physics3d.Body]bool{}
		for _, o := range doc.Layers[0].Objects {
			c, ok := o.Components[sceneformat.CollisionIgnore3DComponentName].(map[string]any)
			if !ok {
				continue
			}
			a, b := ph.Bodies[c["bodyA"].(string)], ph.Bodies[c["bodyB"].(string)]
			if a == nil || b == nil {
				t.Fatalf("%s ignores %v and %v, not two bodies", o.ID, c["bodyA"], c["bodyB"])
			}
			ignored[[2]*physics3d.Body{a, b}], ignored[[2]*physics3d.Body{b, a}] = true, true
		}
		if len(ignored) == 0 {
			t.Fatal("the scene lists no body pairs that never collide")
		}
		// The joints keep the YAML's limits.
		for _, j := range rag.Joints {
			switch pj := ph.Joints["joint_"+j.Child].(type) {
			case *physics3d.HingeJoint:
				lo, hi := j.HingeLimitsDeg()
				if j.Type != collision.JointHinge || !pj.EnableLimits || math.Abs(float64(pj.MinAngle)*deg-lo) > 1e-3 || math.Abs(float64(pj.MaxAngle)*deg-hi) > 1e-3 {
					t.Errorf("%s hinge [%g, %g] deg, want %s [%g, %g]", j.Child, float64(pj.MinAngle)*deg, float64(pj.MaxAngle)*deg, j.Type, lo, hi)
				}
			case *physics3d.SwingTwistJoint:
				// swing1 limits rotation around the shared swing axis, the joint's plane axis.
				if j.Type != collision.JointConeTwist || !pj.EnableSwingLimits || !pj.EnableTwistLimits || math.Abs(float64(pj.SwingMax1)*deg-j.Swing1Deg) > 1e-3 || math.Abs(float64(pj.SwingMax2)*deg-j.Swing2Deg) > 1e-3 || math.Abs(float64(pj.MinTwist)*deg-j.TwistMinDeg) > 1e-3 || math.Abs(float64(pj.MaxTwist)*deg-j.TwistMaxDeg) > 1e-3 {
					t.Errorf("%s swing-twist %+v, want %s %g/%g twist [%g, %g]", j.Child, pj, j.Type, j.Swing1Deg, j.Swing2Deg, j.TwistMinDeg, j.TwistMaxDeg)
				}
				plane := pj.BodyA.Rot.RotateVec(pj.PlaneAxisA)
				want := authormeshislands.RagdollSwingAxis(rv3(j.Axis).Norm())
				if d := (cadcore.Vec3{X: float64(plane.X), Y: float64(plane.Y), Z: float64(plane.Z)}).Sub(want).Len(); d > 1e-4 {
					t.Errorf("%s plane axis %v, want the swing axis %v", j.Child, plane, want)
				}
			default:
				t.Fatalf("joint_%s is %T", j.Child, pj)
			}
		}
		// A floor half a metre under the feet, which the ragdoll falls onto and crumples against.
		lowest := math.Inf(1)
		for _, b := range rag.Bodies {
			reach := b.Radius + b.Height/2
			if b.HalfExtents != nil {
				reach = rv3(*b.HalfExtents).Len()
			}
			lowest = min(lowest, b.Center[1]-reach)
		}
		ph.World.AddBody(physics3d.NewStaticBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: 50, Y: 1, Z: 50}}), physics3d.Vec3{Y: float32(lowest) - 1.5}))
		hips := ph.Bodies["Hips"]
		startY := hips.Pos.Y
		var worstGap, worstExcess, endExcess float64
		var worst string
		for frame := range 180 {
			ph.Step(time.Second / 60)
			for _, c := range ph.World.ActiveContacts() {
				if ignored[[2]*physics3d.Body{c.BodyA, c.BodyB}] {
					t.Fatalf("frame %d: two bodies listed as never colliding touch", frame)
				}
			}
			for name, b := range ph.Bodies {
				for _, v := range []float32{b.Pos.X, b.Pos.Y, b.Pos.Z, b.Rot.X, b.Rot.Y, b.Rot.Z, b.Rot.W} {
					if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
						t.Fatalf("%s went non-finite", name)
					}
				}
			}
			for _, j := range rag.Joints {
				var gap, excess float64
				switch pj := ph.Joints["joint_"+j.Child].(type) {
				case *physics3d.HingeJoint:
					a := float64(pj.Angle())
					excess = max(0, a-float64(pj.MaxAngle), float64(pj.MinAngle)-a)
					gap = jointGap(pj.BodyA, pj.BodyB, pj.LocalAnchorA, pj.LocalAnchorB)
				case *physics3d.SwingTwistJoint:
					s1, s2 := pj.SwingAngles()
					if u := math.Hypot(float64(s1/pj.SwingMax1), float64(s2/pj.SwingMax2)); u > 1 {
						excess = math.Hypot(float64(s1), float64(s2)) * (1 - 1/u)
					}
					tw := float64(pj.TwistAngle())
					excess = max(excess, tw-float64(pj.MaxTwist), float64(pj.MinTwist)-tw)
					gap = jointGap(pj.BodyA, pj.BodyB, pj.LocalAnchorA, pj.LocalAnchorB)
				}
				if gap > worstGap {
					worstGap = gap
				}
				if frame == 179 {
					endExcess = max(endExcess, excess*deg)
				}
				if excess*deg > worstExcess {
					worstExcess, worst = excess*deg, j.Child
				}
			}
		}
		if worstGap > 0.02 {
			t.Errorf("a joint came %g m apart, want the ragdoll to stay connected", worstGap)
		}
		// Landing loads the legs and spine past their limits for a few frames, as it does kiln ragdoll's own rigs; once down every joint is back within them.
		if worstExcess > 8 || endExcess > 1 {
			t.Errorf("%s went %g deg past its limits while landing and the worst joint ends %g past, want at most 8 and 1", worst, worstExcess, endExcess)
		}
		if fell := float64(startY - hips.Pos.Y); fell < 0.6 {
			t.Errorf("hips fell %g m in 3 s, want them on the floor at least 0.6 m lower", fell)
		}
		t.Logf("widest joint gap %.4f m, furthest past a limit %.2f deg (%s), hips fell %.3f m", worstGap, worstExcess, worst, startY-hips.Pos.Y)
		out := map[string]physics3d.Vec3{}
		for name, b := range ph.Bodies {
			out[name] = b.Pos
		}
		return out
	}
	a, b := run(), run()
	for name, p := range a {
		if b[name] != p {
			t.Errorf("%s ends at %v then %v, want the same", name, p, b[name])
		}
	}
}

// jointGap returns how far apart a joint's two anchors are in world space.
func jointGap(a, b *physics3d.Body, la, lb physics3d.Vec3) float64 {
	pa := a.Pos.Add(a.Rot.RotateVec(la))
	pb := b.Pos.Add(b.Rot.RotateVec(lb))
	return float64(pa.Sub(pb).Len())
}
