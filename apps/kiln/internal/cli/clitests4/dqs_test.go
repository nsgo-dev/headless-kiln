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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

func dqsRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"dqs"}, args...), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestDQSCLIStaticPose(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	_, inPos := clitest1.CorrectivePositions(t, in)

	rest := filepath.Join(dir, "rest.glb")
	if code, out, errOut := dqsRun(t, in, "-clip", "twist", "-t", "0", "-o", rest); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	d, restPos := clitest1.CorrectivePositions(t, rest)
	if d.Skin != nil || len(restPos) != len(inPos) {
		t.Fatal("static output keeps its skin or changes its vertex count")
	}
	for v := range inPos {
		if dd := restPos[v].Sub(inPos[v]).Len(); dd > 1e-6 {
			t.Fatalf("rest pose moved vertex %d by %g", v, dd)
		}
	}

	posed := [2]string{filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")}
	for _, o := range posed {
		code, out, errOut := dqsRun(t, in, "-clip", "twist", "-frame", "31", "-fps", "30", "-o", o, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
		}
		var doc clidraw.DqsResult
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, out)
		}
		if !doc.OK || doc.Clip != "twist" || doc.Time != 1 || doc.Frames != 1 || doc.Mix != 1 || doc.MaxCorrection < 0.45 {
			t.Fatalf("unexpected report: %+v", doc)
		}
	}
	a, _ := os.ReadFile(posed[0])
	b, _ := os.ReadFile(posed[1])
	if !bytes.Equal(a, b) {
		t.Fatal("two runs wrote different bytes")
	}
	// At 180 degrees the half-and-half ring keeps its radius instead of collapsing to the axis.
	_, pos := clitest1.CorrectivePositions(t, posed[0])
	for v, p := range pos {
		if math.Abs(float64(p.Y)-1) < 1e-3 {
			if r := math.Hypot(float64(p.X), float64(p.Z)); r < 0.45 {
				t.Fatalf("mid ring vertex %d at radius %g", v, r)
			}
		}
	}
}

func TestDQSCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	out := filepath.Join(dir, "baked.glb")
	code, stdout, errOut := dqsRun(t, in, "-all", "-fps", "4", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, stdout)
	}
	var doc clidraw.DqsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	// Only the 180 degree frame blends the mid ring's joints into a singular matrix.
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
	if d.Skin == nil || len(names) != 5 || names[0] != "dqs.twist.0" || names[4] != "dqs.twist.4" {
		t.Fatalf("skin %v, targets %v", d.Skin != nil, names)
	}
	// Every frame without a singular matrix, skinned linearly with its target, lands on the static dual quaternion pose.
	for f := range 4 {
		tm := float64(f) / 4
		static := filepath.Join(dir, fmt.Sprintf("static%d.glb", f))
		if code, o, e := dqsRun(t, in, "-clip", "twist", "-t", fmt.Sprint(tm), "-o", static); code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, e, o)
		}
		_, want := clitest1.CorrectivePositions(t, static)
		if _, err := scenecore5.PoseGLTFClip(sc.Built, "twist", tm); err != nil {
			t.Fatal(err)
		}
		w := make([]float32, 5)
		w[f] = 1
		if err := d.SetMorphWeights(w); err != nil {
			t.Fatal(err)
		}
		posed, world := d.PosedMesh(0)
		for v, p := range posed.Positions {
			if dd := world.TransformPoint(p).Sub(want[v]).Len(); dd > 1e-4 {
				t.Fatalf("frame %d: baked vertex %d is %g from the static pose", f, v, dd)
			}
		}
	}
}

func TestDQSCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	clitest1.WriteCorrectiveTubeGLB(t, in, true)
	rigid := filepath.Join(dir, "rigid.glb")
	clitest1.WriteCorrectiveTubeGLB(t, rigid, false)
	o := filepath.Join(dir, "o.glb")
	pose := filepath.Join(dir, "p.pose.yaml")
	if err := os.WriteFile(pose, []byte("version: 1\nbones:\n  j1:\n    rotation: [0, 90, 0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{rigid, "-o", o, "-json"}, clicore.ExitFailed, "no skinned"},
		{[]string{in, "-clip", "nope", "-o", o, "-json"}, clicore.ExitFailed, "nope"},
		{[]string{in, "-mix", "1.5", "-o", o}, clicore.ExitUsage, "mix"},
		{[]string{in, "-mix", "-0.1", "-o", o}, clicore.ExitUsage, "mix"},
		{[]string{in, "-t", "1", "-frame", "3", "-o", o}, clicore.ExitUsage, "exclusive"},
		{[]string{in, "-frame", "0", "-o", o}, clicore.ExitUsage, "1-based"},
		{[]string{in, "-vgroup", "bone:j1", "-o", o}, clicore.ExitUsage, "vertex group"},
		{[]string{in, "-invert-vgroup", "-o", o}, clicore.ExitUsage, "-vgroup"},
		{[]string{in, "-all", "-t", "1", "-o", o}, clicore.ExitUsage, "-all"},
		{[]string{in, "-pose", pose, "-all", "-o", o}, clicore.ExitUsage, "-pose"},
		{[]string{in, "-name", "x", "-o", o}, clicore.ExitUsage, "-name"},
		{[]string{in, "-o", filepath.Join(dir, "o.obj")}, clicore.ExitUsage, ".glb"},
		{[]string{in, "-t", "5", "-o", o, "-json"}, clicore.ExitFailed, "outside"},
		{[]string{in, "-vgroup", "joint:nope", "-o", o, "-json"}, clicore.ExitFailed, "nope"},
		{[]string{filepath.Join(dir, "x.obj")}, clicore.ExitUsage, ".glb"},
		{[]string{}, clicore.ExitUsage, "one skinned"},
	} {
		code, stdout, stderr := dqsRun(t, tc.args...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("%v: exit=%d stdout=%s stderr=%s, want exit %d mentioning %q", tc.args, code, stdout, stderr, tc.code, tc.want)
		}
	}
	// A pose file works on its own.
	if code, out, errOut := dqsRun(t, in, "-pose", pose, "-mix", "0.5", "-vgroup", "joint:j1", "-o", o); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
}
