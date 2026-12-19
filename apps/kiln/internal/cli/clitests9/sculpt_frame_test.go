package clitests9

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// framedArm is a body with an arm under a shoulder frame and a forearm under an elbow frame, and an elbow pose.
const framedArm = `version: 1
name: arm
resolution: 32
smoothness: 0.03
frames:
  - {name: shoulder, pos: [0.2, 0.5, 0], rot: [0, 0, -0.4]}
  - {name: elbow, parent: shoulder, pos: [0.3, 0, 0]}
poses:
  bent:
    elbow: {rot: [0, 0, 1.4]}
primitives:
  - {shape: ellipsoid, pos: [0, 0.4, 0], radii: [0.15, 0.25, 0.12]}
  - {shape: capsule, frame: shoulder, a: [0, 0, 0], b: [0.3, 0, 0], radius: 0.05, radiusB: 0.04}
  - {shape: capsule, frame: elbow, a: [0, 0, 0], b: [0.25, 0, 0], radius: 0.04, radiusB: 0.03}
`

// TestSculptPoseFlag checks that kiln sculpt -pose reports the pose and every frame's posed world matrix in -json, that the pose moves the forearm, and that an unknown pose is an error listing the poses.
func TestSculptPoseFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "arm.sculpt.yaml")
	clitest2.WriteFile(t, in, framedArm)
	run := func(args ...string) clicore.SculptResult {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, append([]string{"sculpt", in, "-o", filepath.Join(dir, "arm.glb"), "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln sculpt %v: exit %d, stdout=%s stderr=%s", args, code, st, stderr)
		}
		var sr clicore.SculptResult
		clitest1.DecodeOne(t, st, &sr)
		return sr
	}
	rest, bent := run(), run("-pose", "bent")
	if rest.Pose != "" || bent.Pose != "bent" {
		t.Fatalf("pose = %q and %q, want none and bent", rest.Pose, bent.Pose)
	}
	if len(bent.Frames) != 2 || bent.Frames[1].Name != "elbow" || bent.Frames[1].Parent != "shoulder" {
		t.Fatalf("frames = %+v", bent.Frames)
	}
	// The elbow keeps its place but turns: its translation is the same, its x axis is not.
	r, b := rest.Frames[1].World, bent.Frames[1].World
	for c := 12; c < 15; c++ {
		if math.Abs(r[c]-b[c]) > 1e-12 {
			t.Fatalf("the elbow moved from %v to %v", r[12:15], b[12:15])
		}
	}
	if math.Abs(r[0]-b[0]) < 0.1 {
		t.Fatalf("the elbow did not turn: x axis %v and %v", r[0:3], b[0:3])
	}
	if rest.Bounds == nil || bent.Bounds == nil || rest.Bounds.Max == bent.Bounds.Max {
		t.Fatalf("bounds %+v and %+v, want the bent forearm to change them", rest.Bounds, bent.Bounds)
	}

	code, st, _ := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-json", "-pose", "wave")
	if code == clicore.ExitOK {
		t.Fatal("an unknown pose succeeded")
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	if len(sr.Diagnostics) != 1 || !strings.Contains(sr.Diagnostics[0].Message, `unknown pose "wave" (the sculpt's poses are bent)`) || sr.Diagnostics[0].Line != 8 {
		t.Fatalf("diagnostics = %+v, want the unknown pose on the poses line", sr.Diagnostics)
	}
}
