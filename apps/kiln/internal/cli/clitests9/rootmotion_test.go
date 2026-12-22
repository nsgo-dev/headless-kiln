package clitests9

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestRootMotionCLIModesAndCurveManifest(t *testing.T) {
	dir := clitest3.ClipRig(t)
	// Generate a traveling walk clip (default is traveling root motion, not -in-place).
	clitest3.ClipRun(t, dir, "walk", "-fps", "30")
	inPath := filepath.Join(dir, "rig.glb")

	// 1. Read-only curve mode with -curve <motion.json> and -json.
	curvePath := filepath.Join(dir, "walk_curve.json")
	code, stdout, stderr := clitest1.RunCapture(t, "rootmotion", inPath, "-mode", "curve", "-curve", curvePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rootmotion curve failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var curveRes clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &curveRes)
	if !curveRes.OK || curveRes.Command != "rootmotion" || curveRes.RootMotionCurveManifest == nil {
		t.Fatalf("unexpected curve result: %+v", curveRes)
	}
	if curveRes.Output != "" {
		t.Errorf("curve mode must not produce a GLB output, got %q", curveRes.Output)
	}
	if curveRes.Mode != animrootmotion.RootMotionExtCurve || curveRes.Frames < 5 || len(curveRes.Samples) != curveRes.Frames {
		t.Fatalf("unexpected curve manifest: mode=%q frames=%d samples=%d", curveRes.Mode, curveRes.Frames, len(curveRes.Samples))
	}
	if curveRes.TotalDistanceXZ <= 0.1 {
		t.Errorf("expected positive traveling distanceXZ on walk clip, got %g", curveRes.TotalDistanceXZ)
	}

	// Verify -curve JSON file matches manifest structure.
	curveRaw, err := os.ReadFile(curvePath)
	if err != nil {
		t.Fatalf("read curve json: %v", err)
	}
	var diskManifest animrootmotion.RootMotionCurveManifest
	if err := json.Unmarshal(curveRaw, &diskManifest); err != nil {
		t.Fatalf("decode curve json: %v", err)
	}
	if diskManifest.Frames != curveRes.Frames || diskManifest.RootBone != curveRes.RootBone {
		t.Fatalf("disk curve manifest mismatch: %+v vs %+v", diskManifest.Frames, curveRes.Frames)
	}

	// 2. In-place mode: converts traveling walk clip to ~0 net XZ displacement while preserving Y bounce.
	inplacePath := filepath.Join(dir, "walk.inplace.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "rootmotion", inPath, "-mode", "inplace", "-o", inplacePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rootmotion inplace failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var inplaceRes clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &inplaceRes)
	if !inplaceRes.OK || inplaceRes.Output != inplacePath {
		t.Fatalf("unexpected inplace result: %+v", inplaceRes)
	}

	// Re-analyze the in-place GLB with curve mode to confirm ~0 XZ travel.
	code, stdout, stderr = clitest1.RunCapture(t, "rootmotion", inplacePath, "-mode", "curve", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("re-analyze inplace failed (exit %d): %s", code, stderr)
	}
	var afterInplace clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &afterInplace)
	if afterInplace.TotalDistanceXZ > 1e-3 {
		t.Errorf("in-place GLB should have ~0 XZ travel, got totalDistanceXZ=%g", afterInplace.TotalDistanceXZ)
	}
	if bytes.Contains([]byte(stdout), []byte(`"bake`)) || inplaceRes.BakedDisplacement != nil {
		t.Errorf("non-bake modes must not report bake fields: %s", stdout)
	}

	// Bake the source clip's average travel back onto the in-place clip: the hips end where the source ended.
	dur := curveRes.Duration
	vel := fmt.Sprintf("%g,0,%g", curveRes.NetDisplacement[0]/dur, curveRes.NetDisplacement[2]/dur)
	code, stdout, stderr = clitest1.RunCapture(t, "rootmotion", inplacePath, "-mode", "bake", "-velocity", vel, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rootmotion bake failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var bakeRes clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &bakeRes)
	if bakeRes.Output != filepath.Join(dir, "walk.inplace.baked.glb") || bakeRes.BakedDisplacement == nil {
		t.Fatalf("unexpected bake result: %+v", bakeRes)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "rootmotion", bakeRes.Output, "-mode", "curve", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("re-analyze baked failed (exit %d): %s", code, stderr)
	}
	var afterBake clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &afterBake)
	for _, i := range []int{0, 2} {
		if d := afterBake.NetDisplacement[i] - curveRes.NetDisplacement[i]; math.Abs(d) > 1e-4 {
			t.Errorf("baked net displacement[%d]=%g, want %g", i, afterBake.NetDisplacement[i], curveRes.NetDisplacement[i])
		}
	}

	// 3. Extract mode: moves XZ travel onto ground-level Root bone (y=0).
	extractPath := filepath.Join(dir, "walk.rootmotion.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "rootmotion", inPath, "-mode", "extract", "-o", extractPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rootmotion extract failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var extractRes clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &extractRes)
	if !extractRes.OK || extractRes.TargetRootBone != "Root" {
		t.Fatalf("unexpected extract result: %+v", extractRes)
	}
	outBytes, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load extract GLB failed: %v", err)
	}
	rootIdx := -1
	for i, nd := range outDoc.Nodes {
		if nd.Name == "Root" {
			rootIdx = i
			break
		}
	}
	if rootIdx < 0 {
		t.Fatal("extract output GLB missing Root node")
	}
	foundRootPos := false
	for _, ch := range outDoc.Animations[0].Channels {
		if ch.TargetNode == rootIdx && ch.Path == gltf.PathTranslation {
			foundRootPos = true
			for k := range len(ch.Times) {
				if y := ch.Values[k*3+1]; math.Abs(float64(y)) > 1e-4 {
					t.Errorf("frame %d: Root Y must be 0, got %g", k, y)
				}
			}
		}
	}
	if !foundRootPos {
		t.Error("extract output GLB missing Root translation channel")
	}

	// 4. Determinism check: second run produces byte-identical GLB.
	extractPath2 := filepath.Join(dir, "walk.rootmotion2.glb")
	code, _, stderr = clitest1.RunCapture(t, "rootmotion", inPath, "-mode", "extract", "-o", extractPath2)
	if code != clicore.ExitOK {
		t.Fatalf("second extract failed: %s", stderr)
	}
	outBytes2, err := os.ReadFile(extractPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(outBytes, outBytes2) {
		t.Fatal("kiln rootmotion output is not deterministic")
	}
}

func TestRootMotionCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "a.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"rootmotion"}},
		{"bad ext", []string{"rootmotion", filepath.Join(dir, "a.yaml")}},
		{"bad mode", []string{"rootmotion", glb, "-mode", "teleport"}},
		{"curve with -o", []string{"rootmotion", glb, "-mode", "curve", "-o", filepath.Join(dir, "out.glb")}},
		{"bad -o ext", []string{"rootmotion", glb, "-o", filepath.Join(dir, "out.obj")}},
		{"bad -curve ext", []string{"rootmotion", glb, "-curve", filepath.Join(dir, "out.txt")}},
		{"negative fps", []string{"rootmotion", glb, "-fps", "-1"}},
		{"bake without travel", []string{"rootmotion", glb, "-mode", "bake"}},
		{"bake bad velocity", []string{"rootmotion", glb, "-mode", "bake", "-velocity", "1,2"}},
		{"bake with lock", []string{"rootmotion", glb, "-mode", "bake", "-velocity", "1,0,0", "-lock-yaw"}},
		{"velocity without bake", []string{"rootmotion", glb, "-velocity", "1,0,0"}},
		{"yaw-rate without bake", []string{"rootmotion", glb, "-mode", "extract", "-yaw-rate", "30"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Fatalf("args %v: exit=%d, want ExitUsage(%d)", tc.args, code, clicore.ExitUsage)
			}
		})
	}
}

// TestRootMotionCLIAllClipsAndSingleAxis holds what animrootmotion brought: -all processes every clip, -clip takes a 0-based index, and -lock-x and -lock-z strip one horizontal axis.
func TestRootMotionCLIAllClipsAndSingleAxis(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-fps", "30")
	clitest3.ClipRun(t, dir, "idle", "-fps", "30")
	inPath := filepath.Join(dir, "rig.glb")

	code, stdout, stderr := clitest1.RunCapture(t, "rootmotion", inPath, "-all", "-mode", "curve", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-all curve: exit %d: %s %s", code, stdout, stderr)
	}
	var all clitintmask.RootmotionResult
	clitest1.DecodeOne(t, stdout, &all)
	if all.RootMotionCurveManifest != nil || len(all.Clips) != 2 || all.Clips[0].Clip == all.Clips[1].Clip {
		t.Fatalf("-all: want two manifests, got %s", stdout)
	}

	curve := func(path string, args ...string) animrootmotion.RootMotionCurveManifest {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"rootmotion", path, "-mode", "curve", "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("curve %s: exit %d: %s", path, code, stderr)
		}
		var res clitintmask.RootmotionResult
		clitest1.DecodeOne(t, stdout, &res)
		return *res.RootMotionCurveManifest
	}
	walk := curve(inPath, "-clip", "walk")
	if byIndex := curve(inPath, "-clip", "0"); byIndex.Clip != all.Clips[0].Clip {
		t.Fatalf("-clip 0 read %q, want %q", byIndex.Clip, all.Clips[0].Clip)
	}
	if math.Hypot(walk.NetDisplacement[0], walk.NetDisplacement[2]) < 0.1 {
		t.Fatalf("walk does not travel: %v", walk.NetDisplacement)
	}

	// Each single-axis lock zeroes its own axis and leaves the other horizontal axis alone.
	for _, tc := range []struct {
		flag         string
		locked, kept int
	}{
		{"-lock-x", 0, 2},
		{"-lock-z", 2, 0},
	} {
		out := filepath.Join(dir, "walk"+tc.flag+".glb")
		if code, _, stderr := clitest1.RunCapture(t, "rootmotion", inPath, "-clip", "walk", "-lock-xz=false", tc.flag, "-o", out); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d: %s", tc.flag, code, stderr)
		}
		got := curve(out, "-clip", "walk")
		if math.Abs(got.NetDisplacement[tc.locked]) > 1e-3 {
			t.Errorf("%s left travel %v", tc.flag, got.NetDisplacement)
		}
		if math.Abs(got.NetDisplacement[tc.kept]-walk.NetDisplacement[tc.kept]) > 1e-3 {
			t.Errorf("%s changed the other axis: %v, want %v", tc.flag, got.NetDisplacement, walk.NetDisplacement)
		}
	}

	for _, args := range [][]string{
		{"-all", "-clip", "walk"},
		{"-mode", "bake", "-velocity", "1,0,0", "-lock-x"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"rootmotion", inPath}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
