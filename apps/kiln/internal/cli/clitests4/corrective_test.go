package clitests4

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func correctiveRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"corrective"}, args...), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCorrectiveCLIStaticPose(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	_, inPos := clitest1.CorrectivePositions(t, in)

	rest := filepath.Join(dir, "rest.glb")
	if code, out, errOut := correctiveRun(t, in, "-clip", "twist", "-t", "0", "-o", rest); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	d, restPos := clitest1.CorrectivePositions(t, rest)
	if d.Skin != nil || len(restPos) != len(inPos) {
		t.Fatalf("static output keeps its skin or changes its vertex count")
	}
	for v := range inPos {
		if dd := restPos[v].Sub(inPos[v]).Len(); dd > 1e-6 {
			t.Fatalf("rest pose moved vertex %d by %g", v, dd)
		}
	}

	// A pose moving the whole rig rigidly moves the corrected mesh rigidly.
	rot := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1, Y: 2, Z: 0.5}.Norm(), 1.1)
	poseFile := filepath.Join(dir, "rigid.pose.yaml")
	poseYAML := fmt.Sprintf("version: 1\nbones:\n  j0:\n    translation: [0.3, -0.2, 0.7]\n    quaternion: [%v, %v, %v, %v]\n", rot.X, rot.Y, rot.Z, rot.W)
	if err := os.WriteFile(poseFile, []byte(poseYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	rigidOut := filepath.Join(dir, "rigid.glb")
	if code, out, errOut := correctiveRun(t, in, "-pose", poseFile, "-iterations", "10", "-o", rigidOut); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	_, rigidPos := clitest1.CorrectivePositions(t, rigidOut)
	for v := range inPos {
		want := rot.RotateVec3(inPos[v]).Add(math3d.Vec3{X: 0.3, Y: -0.2, Z: 0.7})
		if dd := rigidPos[v].Sub(want).Len(); dd > 1e-5 {
			t.Fatalf("rigid pose: vertex %d is %g from the rigid transform", v, dd)
		}
	}

	posed := [2]string{filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")}
	for _, o := range posed {
		code, out, errOut := correctiveRun(t, in, "-clip", "twist", "-frame", "31", "-fps", "30", "-iterations", "20", "-smooth", "length-weight", "-o", o, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
		}
		var doc clidraw.CorrectiveResult
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, out)
		}
		if !doc.OK || doc.Clip != "twist" || doc.Time != 1 || doc.Frames != 1 || doc.MaxCorrection <= 0.05 || doc.Smooth != sceneclothproxy.CorrectiveSmoothLengthWeight {
			t.Fatalf("unexpected report: %+v", doc)
		}
	}
	a, _ := os.ReadFile(posed[0])
	b, _ := os.ReadFile(posed[1])
	if !bytes.Equal(a, b) {
		t.Fatal("two runs wrote different bytes")
	}
}

func TestCorrectiveCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	out := filepath.Join(dir, "baked.glb")
	code, stdout, errOut := correctiveRun(t, in, "-all", "-fps", "4", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, stdout)
	}
	var doc clidraw.CorrectiveResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	// At the 180 degree frame the ring weighted half and half to both joints has a singular skinning matrix, so no morph under the skin can move it.
	t.Logf("unrepresentable %d, max residual %g", doc.Unrepresentable, doc.MaxResidual)
	if doc.Clip != "twist" || doc.Frames != 5 || doc.Targets != 5 || doc.Unrepresentable == 0 || doc.Unrepresentable > 13 || doc.MaxResidual <= 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}

	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	names := d.MorphTargetNames()
	if d.Skin == nil || len(names) != 5 || names[0] != "corrective.twist.0" || names[4] != "corrective.twist.4" {
		t.Fatalf("skin %v, targets %v", d.Skin != nil, names)
	}
	// The last frame's target re-creates the corrected static pose on top of the skin.
	static := filepath.Join(dir, "static.glb")
	if code, o, e := correctiveRun(t, in, "-clip", "twist", "-t", "1", "-o", static); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, e, o)
	}
	_, want := clitest1.CorrectivePositions(t, static)
	if _, err := scenecore5.PoseGLTFClip(sc.Built, "twist", 1); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{0, 0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	posed, world := d.PosedMesh(0)
	for v, p := range posed.Positions {
		if math.Abs(float64(want[v].Y)-1) < 1e-3 {
			continue
		}
		if dd := world.TransformPoint(p).Sub(want[v]).Len(); dd > 1e-4 {
			t.Fatalf("baked frame vertex %d is %g from the static pose", v, dd)
		}
	}
}

func TestCorrectiveCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	rigid := filepath.Join(dir, "rigid.glb")
	clitest1.WriteCorrectiveTubeGLB(t, rigid, false)
	o := filepath.Join(dir, "o.glb")

	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{rigid, "-o", o, "-json"}, clicore.ExitFailed, "no skinned"},
		{[]string{in, "-clip", "nope", "-o", o, "-json"}, clicore.ExitFailed, "nope"},
		{[]string{in, "-iterations", "-1", "-o", o}, clicore.ExitUsage, "iterations"},
		{[]string{in, "-iterations", "201", "-o", o}, clicore.ExitUsage, "iterations"},
		{[]string{in, "-factor", "2", "-o", o}, clicore.ExitUsage, "factor"},
		{[]string{in, "-t", "1", "-frame", "3", "-o", o}, clicore.ExitUsage, "exclusive"},
		{[]string{in, "-frame", "0", "-o", o}, clicore.ExitUsage, "1-based"},
		{[]string{in, "-smooth", "cotan", "-o", o}, clicore.ExitUsage, "smooth"},
		{[]string{in, "-vgroup", "bone:j1", "-o", o}, clicore.ExitUsage, "vertex group"},
		{[]string{in, "-all", "-t", "1", "-o", o}, clicore.ExitUsage, "-all"},
		{[]string{in, "-t", "5", "-o", o, "-json"}, clicore.ExitFailed, "outside"},
		{[]string{in, "-vgroup", "joint:nope", "-o", o, "-json"}, clicore.ExitFailed, "nope"},
		{[]string{filepath.Join(dir, "x.obj")}, clicore.ExitUsage, ".glb"},
	} {
		code, stdout, stderr := correctiveRun(t, tc.args...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("%v: exit=%d stdout=%s stderr=%s, want exit %d mentioning %q", tc.args, code, stdout, stderr, tc.code, tc.want)
		}
	}
}
