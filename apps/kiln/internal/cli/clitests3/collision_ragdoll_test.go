package clitests3

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d/physics3dgltf"
	"go.yaml.in/yaml/v3"
)

// TestCollisionRagdollHumanoid rigs the humanoid fixture, exports a ragdoll YAML and embedded-collider GLB with kiln collision -ragdoll, checks determinism, anatomical limits, mass distribution and NSGo Game's glTF physics loader, and rejects invalid invocations.
func TestCollisionRagdollHumanoid(t *testing.T) {
	dir := t.TempDir()
	rigged, rr := clitest4.RigModel(t, dir, clitest2.RigHuman)

	var yamlOuts, glbOuts [][]byte
	var res clicore.CollisionCommandResult
	for run := range 2 {
		yamlPath := filepath.Join(dir, []string{"human.ragdoll.yaml", "human2.ragdoll.yaml"}[run])
		glbPath := filepath.Join(dir, []string{"human-ragdoll.glb", "human-ragdoll2.glb"}[run])
		code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-mass", "75", "-o", yamlPath, "-glb", glbPath, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln collision -ragdoll (run %d): exit %d\nstdout=%s\nstderr=%s", run, code, stdout, stderr)
		}
		clitest1.DecodeOne(t, stdout, &res)
		yb, err := os.ReadFile(yamlPath)
		if err != nil {
			t.Fatal(err)
		}
		gb, err := os.ReadFile(glbPath)
		if err != nil {
			t.Fatal(err)
		}
		yamlOuts = append(yamlOuts, yb)
		glbOuts = append(glbOuts, gb)
	}
	if !bytes.Equal(yamlOuts[0], yamlOuts[1]) {
		t.Error("two runs wrote different ragdoll YAML files")
	}
	if !bytes.Equal(glbOuts[0], glbOuts[1]) {
		t.Error("two runs wrote different ragdoll GLB files")
	}

	var parsed collision.Ragdoll
	if err := yaml.Unmarshal(yamlOuts[0], &parsed); err != nil {
		t.Fatalf("unmarshal ragdoll yaml: %v", err)
	}
	if parsed.Version != collision.RagdollVersion || parsed.TotalMass != 75 {
		t.Fatalf("header version=%d totalMass=%g, want 1 and 75", parsed.Version, parsed.TotalMass)
	}
	if len(parsed.Bodies) != len(rr.Bones) {
		t.Fatalf("bodies=%d, want %d", len(parsed.Bodies), len(rr.Bones))
	}
	if len(parsed.Joints) != len(rr.Bones)-1 || len(parsed.IgnorePairs) != len(parsed.Joints) {
		t.Fatalf("joints=%d ignorePairs=%d, want %d", len(parsed.Joints), len(parsed.IgnorePairs), len(rr.Bones)-1)
	}

	massSum := 0.0
	bodyByBone := map[string]collision.RagdollBody{}
	for _, b := range parsed.Bodies {
		massSum += b.Mass
		bodyByBone[b.Bone] = b
	}
	if math.Abs(massSum-75) > 1e-6 {
		t.Errorf("mass sum = %.9f, want 75", massSum)
	}
	if bodyByBone["Head"].Shape != collision.Sphere {
		t.Errorf("Head shape = %q, want sphere", bodyByBone["Head"].Shape)
	}
	if bodyByBone["Hips"].Shape != collision.Box || bodyByBone["Chest"].Shape != collision.Box {
		t.Errorf("Hips=%q Chest=%q, want box", bodyByBone["Hips"].Shape, bodyByBone["Chest"].Shape)
	}
	if bodyByBone["LeftUpperArm"].Shape != collision.Capsule || bodyByBone["LeftLowerLeg"].Shape != collision.Capsule {
		t.Errorf("LeftUpperArm=%q LeftLowerLeg=%q, want capsule", bodyByBone["LeftUpperArm"].Shape, bodyByBone["LeftLowerLeg"].Shape)
	}

	jointByChild := map[string]collision.RagdollJoint{}
	for _, j := range parsed.Joints {
		jointByChild[j.Child] = j
	}
	if j := jointByChild["LeftLowerLeg"]; j.Type != collision.JointHinge || j.Swing1Deg != 135 {
		t.Errorf("LeftLowerLeg joint = %+v, want hinge 135", j)
	}
	if j := jointByChild["RightLowerArm"]; j.Type != collision.JointHinge || j.Swing1Deg != 145 {
		t.Errorf("RightLowerArm joint = %+v, want hinge 145", j)
	}
	if j := jointByChild["LeftUpperArm"]; j.Type != collision.JointConeTwist || j.Swing1Deg != 85 || j.Swing2Deg != 60 {
		t.Errorf("LeftUpperArm joint = %+v, want cone-twist 85/60", j)
	}
	if j := jointByChild["Neck"]; j.Type != collision.JointConeTwist || j.Swing1Deg != 45 || j.Swing2Deg != 35 {
		t.Errorf("Neck joint = %+v, want cone-twist 45/35", j)
	}

	// Knees flex the shin back and elbows the forearm forward, and straighten no more than a few degrees past straight.
	vec := func(a [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: a[0], Y: a[1], Z: a[2]} }
	for child, flex := range map[string]cadcore.Vec3{"LeftLowerLeg": {Z: -1}, "RightLowerLeg": {Z: -1}, "LeftLowerArm": {Z: 1}, "RightLowerArm": {Z: 1}} {
		j := jointByChild[child]
		if j.Bend == nil || j.Bend.MinDeg > 0 || j.Bend.MaxDeg < 90 {
			t.Errorf("%s bend = %+v, want min <= 0 and max >= 90", child, j.Bend)
			continue
		}
		anchor, axis := vec(j.Anchor), vec(j.Axis)
		vParent, vChild := anchor.Sub(vec(bodyByBone[j.Parent].Center)), vec(bodyByBone[child].Center).Sub(anchor)
		// A positive turn about the axis moves the child along axis x vChild.
		if d := axis.Cross(vChild).Dot(flex); d <= 0 {
			t.Errorf("%s flexes %+g along %v, want toward it (axis %v)", child, d, flex, axis)
		}
		// The rest bend about the axis, from the parent's direction to the child's.
		pp, cc := vParent.Sub(axis.Scale(vParent.Dot(axis))), vChild.Sub(axis.Scale(vChild.Dot(axis)))
		rest := math.Atan2(pp.Cross(cc).Dot(axis), pp.Dot(cc)) * 180 / math.Pi
		if past := -(j.Bend.MinDeg + rest); past > 5.1 {
			t.Errorf("%s straightens %g deg past straight at its minimum (rest bend %g), want at most 5", child, past, rest)
		}
	}

	if res.Collision == nil || res.Collision.Coverage < 0.90 {
		t.Errorf("ragdoll collider coverage = %+v, want >= 0.90", res.Collision)
	}

	// Verify the embedded GLB colliders load cleanly in NSGo Game's glTF and physics3d loaders.
	doc := clitest1.LoadGLTF(t, filepath.Join(dir, "human-ragdoll.glb"))
	ncs, err := doc.ColliderNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(ncs) != len(parsed.Bodies) {
		t.Fatalf("GLB collider nodes = %d, want %d", len(ncs), len(parsed.Bodies))
	}
	built, err := physics3dgltf.BuildColliders(doc, physics3dgltf.ColliderOptions{})
	if err != nil {
		t.Fatalf("BuildColliders: %v", err)
	}
	if len(built.Bodies) != len(parsed.Bodies) {
		t.Errorf("physics3d bodies = %d, want %d", len(built.Bodies), len(parsed.Bodies))
	}
	// Each bone collider must be parented under its joint node.
	parented := 0
	for _, n := range doc.Nodes {
		for _, suffix := range []string{"-capsulecolonly", "-boxcolonly", "-spherecolonly"} {
			if bone, ok := strings.CutSuffix(n.Name, suffix); ok {
				if n.Parent < 0 || doc.Nodes[n.Parent].Name != bone {
					t.Errorf("collider %q parent is not joint %q", n.Name, bone)
				}
				parented++
			}
		}
	}
	if parented != len(parsed.Bodies) {
		t.Errorf("parented bone colliders = %d, want %d", parented, len(parsed.Bodies))
	}

	// Text output (default mass 70 kg).
	textYAML := filepath.Join(dir, "text.ragdoll.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", textYAML)
	if code != clicore.ExitOK || !strings.Contains(stdout, "ragdoll:") || !strings.Contains(stdout, "70.0 kg") {
		t.Errorf("text output: exit %d, stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Error / usage checks.
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{rigged}, clicore.ExitUsage, "-ragdoll or -mode"},
		{[]string{rigged, "-ragdoll", "-mass", "-10", "-json"}, clicore.ExitUsage, "finite and positive"},
		{[]string{rigged, "-ragdoll"}, clicore.ExitUsage, "needs -o"},
		{[]string{clitest2.RigHuman, "-ragdoll", "-json"}, clicore.ExitFailed, "needs a skinned model"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"collision"}, tc.args...)...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("collision %v: exit %d (want %d), out=%q err=%q, want %q", tc.args, code, tc.code, stdout, stderr, tc.want)
		}
	}
}

// TestCollisionRagdollHingeAxes rigs the T-pose and A-pose humanoid fixtures, both facing +Z, and checks that each elbow flexes the hand toward the front and each knee the foot toward the back: a positive turn about the hinge axis moves them that way, and 90 degrees of it leaves them on that side of the joint. The A-pose arms bend sideways at rest, which once laid the elbows' axes front to back.
func TestCollisionRagdollHingeAxes(t *testing.T) {
	vec := func(a [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: a[0], Y: a[1], Z: a[2]} }
	turn := func(v, axis cadcore.Vec3, deg float64) cadcore.Vec3 {
		s, c := math.Sincos(deg * math.Pi / 180)
		return v.Scale(c).Add(axis.Cross(v).Scale(s)).Add(axis.Scale(axis.Dot(v) * (1 - c)))
	}
	for _, fixture := range []string{clitest2.RigHuman, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj")} {
		t.Run(filepath.Base(fixture), func(t *testing.T) {
			dir := t.TempDir()
			rigged, _ := clitest4.RigModel(t, dir, fixture)
			code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", filepath.Join(dir, "rig.ragdoll.yaml"), "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln collision -ragdoll: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
			}
			var res clicore.CollisionCommandResult
			clitest1.DecodeOne(t, stdout, &res)
			centers := map[string]cadcore.Vec3{}
			for _, b := range res.Ragdoll.Bodies {
				centers[b.Bone] = vec(b.Center)
			}
			checked := 0
			for _, j := range res.Ragdoll.Joints {
				tip, flex := "", cadcore.Vec3{}
				switch {
				case strings.HasSuffix(j.Child, "LowerArm"):
					tip, flex = strings.TrimSuffix(j.Child, "LowerArm")+"Hand", cadcore.Vec3{Z: 1}
				case strings.HasSuffix(j.Child, "LowerLeg"):
					tip, flex = strings.TrimSuffix(j.Child, "LowerLeg")+"Foot", cadcore.Vec3{Z: -1}
				default:
					continue
				}
				checked++
				anchor, axis := vec(j.Anchor), vec(j.Axis)
				v := centers[tip].Sub(anchor)
				if d := turn(v, axis, 10).Sub(v).Norm().Dot(flex); d < 0.9 {
					t.Errorf("%s: flexing by +10 deg moves %s %.3f along %v, want at least 0.9 (axis %v)", j.Child, tip, d, flex, axis)
				}
				if d := turn(v, axis, 90).Norm().Dot(flex); d < 0.5 {
					t.Errorf("%s: flexed 90 deg, %s lies %.3f along %v from the joint, want at least 0.5 (axis %v)", j.Child, tip, d, flex, axis)
				}
			}
			if checked != 4 {
				t.Errorf("checked %d elbows and knees, want 4", checked)
			}
		})
	}
}

// TestCollisionRagdollQuadruped rigs the dog quadruped fixture and verifies that kiln collision -ragdoll generates valid quadruped colliders and joint limits.
func TestCollisionRagdollQuadruped(t *testing.T) {
	dir := t.TempDir()
	dogOBJ := filepath.Join("..", "character", "autorig", "testdata", "dog.obj")
	rigged, _ := clitest4.RigModel(t, dir, dogOBJ, "-template", "quadruped")

	yamlPath := filepath.Join(dir, "dog.ragdoll.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-mass", "25", "-o", yamlPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("quadruped collision -ragdoll: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var res clicore.CollisionCommandResult
	clitest1.DecodeOne(t, stdout, &res)
	if res.Ragdoll == nil || len(res.Ragdoll.Bodies) < 15 || len(res.Ragdoll.Joints) != len(res.Ragdoll.Bodies)-1 {
		t.Fatalf("quadruped ragdoll = %+v", res.Ragdoll)
	}
	massSum := 0.0
	for _, b := range res.Ragdoll.Bodies {
		massSum += b.Mass
	}
	if math.Abs(massSum-25) > 1e-6 {
		t.Errorf("quadruped mass sum = %.9f, want 25", massSum)
	}
	hinges := 0
	for _, j := range res.Ragdoll.Joints {
		if j.Type == collision.JointHinge {
			hinges++
		}
	}
	if hinges < 4 {
		t.Errorf("quadruped hinge joints = %d, want at least 4 (elbows/knees)", hinges)
	}
}
