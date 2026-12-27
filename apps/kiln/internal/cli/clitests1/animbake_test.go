package clitests1

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestAnimBakeCLIOnHumanoidClips(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-in-place", "-fps", "60")
	clitest3.ClipRun(t, dir, "attack", "-fps", "60")
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "rig.baked.glb")

	code, stdout, stderr := clitest1.RunCapture(t, "animcompress", inPath, "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animcompress failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var res cliassetgraph.AnimbakeResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Command != "animcompress" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.AnimCompressReport == nil {
		t.Fatal("missing AnimCompressReport in JSON output")
	}
	if len(res.Clips) != 2 {
		t.Fatalf("expected 2 clips in report, got %d", len(res.Clips))
	}
	if res.KeyframesAfter >= res.KeyframesBefore {
		t.Fatalf("expected keyframe reduction: before=%d after=%d", res.KeyframesBefore, res.KeyframesAfter)
	}
	if res.ReductionPercent <= 0 {
		t.Fatalf("expected positive ReductionPercent, got %g", res.ReductionPercent)
	}
	if res.BytesAfter >= res.BytesBefore {
		t.Fatalf("expected smaller output GLB: before=%d after=%d", res.BytesBefore, res.BytesAfter)
	}
	if res.MaxPosError > 0.001+1e-6 {
		t.Fatalf("MaxPosError = %g exceeds default 0.001", res.MaxPosError)
	}
	if res.MaxRotErrorDeg > 0.25+1e-6 {
		t.Fatalf("MaxRotErrorDeg = %g exceeds default 0.25", res.MaxRotErrorDeg)
	}

	// Verify round-trip GLB loads cleanly and preserves meshes and skins.
	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(outBytes) != res.BytesAfter {
		t.Fatalf("file size %d != report bytesAfter %d", len(outBytes), res.BytesAfter)
	}
	inDoc, err := gltf.Load(inBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB failed: %v", err)
	}
	if len(outDoc.Meshes) != len(inDoc.Meshes) || len(outDoc.Skins) != len(inDoc.Skins) || len(outDoc.Materials) != len(inDoc.Materials) {
		t.Fatalf("non-animation data changed: meshes %d/%d skins %d/%d mats %d/%d",
			len(outDoc.Meshes), len(inDoc.Meshes), len(outDoc.Skins), len(inDoc.Skins), len(outDoc.Materials), len(inDoc.Materials))
	}

	// Verify determinism and the default output name: running animcompress a second time without -o yields identical bytes in <input stem>.compressed.glb.
	outPath2 := filepath.Join(dir, "rig.compressed.glb")
	code2, _, stderr2 := clitest1.RunCapture(t, "animcompress", inPath)
	if code2 != clicore.ExitOK {
		t.Fatalf("second animcompress failed (exit %d): %s", code2, stderr2)
	}
	outBytes2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(outBytes, outBytes2) {
		t.Fatal("animcompress CLI output is not deterministic")
	}

	// Verify -fps resampling.
	outFPS := filepath.Join(dir, "rig.fps24.glb")
	code3, stdout3, stderr3 := clitest1.RunCapture(t, "animcompress", inPath, "-o", outFPS, "-fps", "24", "-pos-tol", "0.002", "-rot-tol", "0.5", "-json")
	if code3 != clicore.ExitOK {
		t.Fatalf("animcompress -fps 24 failed (exit %d): %s", code3, stderr3)
	}
	var res3 cliassetgraph.AnimbakeResult
	clitest1.DecodeOne(t, stdout3, &res3)
	if !res3.OK || res3.BytesAfter >= res3.BytesBefore || res3.KeyframesAfter >= res3.KeyframesBefore {
		t.Fatalf("unexpected -fps 24 result: %+v", res3)
	}

	// Add a clip with a 30-keyframe constant rest-pose scale track and verify -drop-rest drops it via CLI.
	const n = 30
	times := make([]float32, n)
	scales := make([]float32, 0, n*3)
	trans := make([]float32, 0, n*3)
	for i := range n {
		u := float32(i) / float32(n-1)
		times[i] = u
		scales = append(scales, 1, 1, 1)
		trans = append(trans, u, 0, 0)
	}
	withStatic, _, err := scenecore6.AppendGLBAnimations(inBytes, []scenecore4.GLBNodeAnimation{
		{
			Name:  "static_test",
			Times: times,
			Channels: []scenecore2.GLBNodeChannel{
				{Node: 0, Path: "scale", Values: scales},
				{Node: 0, Path: "translation", Values: trans},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	staticPath := filepath.Join(dir, "rig.static.glb")
	if err := os.WriteFile(staticPath, withStatic, 0o644); err != nil {
		t.Fatal(err)
	}
	outDrop := filepath.Join(dir, "rig.drop.glb")
	code4, stdout4, stderr4 := clitest1.RunCapture(t, "animcompress", staticPath, "-o", outDrop, "-clip", "static_test", "-drop-rest", "-json")
	if code4 != clicore.ExitOK {
		t.Fatalf("animcompress -drop-rest failed (exit %d): %s", code4, stderr4)
	}
	var res4 cliassetgraph.AnimbakeResult
	clitest1.DecodeOne(t, stdout4, &res4)
	if !res4.OK || res4.ChannelsDropped != 1 || res4.ChannelsAfter != 1 || res4.KeyframesAfter != 2 {
		t.Fatalf("unexpected -drop-rest result: dropped=%d after=%d keys=%d", res4.ChannelsDropped, res4.ChannelsAfter, res4.KeyframesAfter)
	}
}

func TestAnimBakeCLIUsageErrors(t *testing.T) {
	if code, _, _ := clitest1.RunCapture(t, "animcompress"); code != clicore.ExitUsage {
		t.Fatalf("missing arg: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, stderr := clitest1.RunCapture(t, "animcompress", "model.txt"); code != clicore.ExitUsage || !strings.Contains(stderr, ".glb") {
		t.Fatalf("non-glb arg: exit %d stderr=%q", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "animcompress", "model.glb", "-pos-tol", "-1"); code != clicore.ExitUsage || !strings.Contains(stderr, "-pos-tol") {
		t.Fatalf("negative pos-tol: exit %d stderr=%q", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "animcompress", "model.glb", "-fps", "-10"); code != clicore.ExitUsage || !strings.Contains(stderr, "-fps") {
		t.Fatalf("negative fps: exit %d stderr=%q", code, stderr)
	}
}
