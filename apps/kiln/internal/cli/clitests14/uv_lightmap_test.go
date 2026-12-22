package clitests14

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVLightmapGenerateAuditAndChannelOpsCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// 1. Tile UV0 (out-of-bounds) and generate non-overlapping lightmap UV2 for the isolated crate.
	glbOut := filepath.Join(dir, "crate-uv2.glb")
	code, stdout, stderr := clitest1.RunCapture(t,
		"uv", spinScene,
		"-isolate", "crate",
		"-uv-scale", "3,3",
		"-generate-uv2",
		"-uv2-margin", "6",
		"-uv2-size", "512",
		"-uv2-angle", "60",
		"-o", glbOut,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -generate-uv2: exit %d, stderr=%s", code, stderr)
	}
	var genDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &genDoc)
	if !genDoc.GeneratedUV2 || genDoc.Format != "glb" || genDoc.Bytes == 0 || genDoc.Channel != 1 {
		t.Fatalf("unexpected generate-uv2 doc: %+v", genDoc)
	}
	st := genDoc.Objects["crate"]
	if !st.HasUV || st.OutOfBoundsTriangles != 0 || st.OverlapRatio > 0.01 || st.MinChartMarginPx < 5.0 || st.LightmapReady == nil || !*st.LightmapReady {
		t.Fatalf("generated UV2 not lightmap-ready: %+v", st)
	}

	// 2. Reload exported GLB and audit channel 0 (should still have tiled OOB UV0).
	uv0PNG := filepath.Join(dir, "uv0.png")
	code, st0Out, stderr := clitest1.RunCapture(t, "uv", glbOut, "-channel", "0", "-size", "128", "-o", uv0PNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("audit reloaded channel 0: exit %d, stderr=%s", code, stderr)
	}
	var doc0 cliuv.UvResult
	clitest1.DecodeOne(t, st0Out, &doc0)
	if doc0.Channel != 0 || doc0.Format != "png" {
		t.Fatalf("unexpected channel 0 doc: %+v", doc0)
	}
	foundOOB := false
	for _, ost := range doc0.Objects {
		if ost.OutOfBoundsTriangles > 0 {
			foundOOB = true
		}
	}
	if !foundOOB {
		t.Errorf("expected reloaded UV0 to preserve tiled out-of-bounds triangles: %+v", doc0.Objects)
	}

	// 3. Reload exported GLB and audit channel 1 via -audit-uv2.
	uv2PNG := filepath.Join(dir, "uv2.png")
	code, st1Out, stderr := clitest1.RunCapture(t, "uv", glbOut, "-audit-uv2", "-uv2-size", "512", "-size", "128", "-o", uv2PNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("audit reloaded -audit-uv2: exit %d, stderr=%s", code, stderr)
	}
	var doc1 cliuv.UvResult
	clitest1.DecodeOne(t, st1Out, &doc1)
	if doc1.Channel != 1 || doc1.Format != "png" {
		t.Fatalf("unexpected -audit-uv2 doc: %+v", doc1)
	}
	if doc1.PixelSHA256 == doc0.PixelSHA256 {
		t.Errorf("UV2 layout PNG should differ from UV0 layout PNG")
	}
	for id, ost := range doc1.Objects {
		if !ost.HasUV || ost.OutOfBoundsTriangles != 0 || ost.OverlapRatio > 0.01 || ost.MinChartMarginPx < 5.0 || ost.LightmapReady == nil || !*ost.LightmapReady {
			t.Errorf("reloaded object %s UV2 not lightmap-ready: %+v", id, ost)
		}
	}

	// 4. Swap UV0 and UV1 -> channel 0 becomes lightmap-clean, channel 1 becomes tiled OOB.
	swappedGLB := filepath.Join(dir, "swapped.glb")
	code, swapOut, stderr := clitest1.RunCapture(t, "uv", glbOut, "-swap-uv", "-o", swappedGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -swap-uv: exit %d, stderr=%s", code, stderr)
	}
	var swapDoc cliuv.UvResult
	clitest1.DecodeOne(t, swapOut, &swapDoc)
	if swapDoc.ChannelOp != "swap" {
		t.Errorf("expected channelOp=swap, got %q", swapDoc.ChannelOp)
	}
	for id, ost := range swapDoc.Objects {
		if ost.OutOfBoundsTriangles != 0 {
			t.Errorf("after swap, object %s UV0 should be clean [0,1]^2, got %+v", id, ost)
		}
	}

	// 5. Copy 0:1 -> UV1 becomes clean again.
	copiedGLB := filepath.Join(dir, "copied.glb")
	code, copyOut, stderr := clitest1.RunCapture(t, "uv", swappedGLB, "-copy-uv", "0:1", "-audit-uv2", "-o", copiedGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -copy-uv 0:1: exit %d, stderr=%s", code, stderr)
	}
	var copyDoc cliuv.UvResult
	clitest1.DecodeOne(t, copyOut, &copyDoc)
	if copyDoc.ChannelOp != "copy:0:1" || copyDoc.Channel != 1 {
		t.Errorf("unexpected copy-uv doc: %+v", copyDoc)
	}
	for id, ost := range copyDoc.Objects {
		if !ost.HasUV || ost.OutOfBoundsTriangles != 0 || ost.LightmapReady == nil || !*ost.LightmapReady {
			t.Errorf("after copy 0:1, object %s UV2 should be lightmap-ready, got %+v", id, ost)
		}
	}

	// 6. Drop UV2 -> reloading with -audit-uv2 reports HasUV=false.
	droppedGLB := filepath.Join(dir, "dropped.glb")
	code, dropOut, stderr := clitest1.RunCapture(t, "uv", copiedGLB, "-drop-uv2", "-o", droppedGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -drop-uv2: exit %d, stderr=%s", code, stderr)
	}
	var dropDoc cliuv.UvResult
	clitest1.DecodeOne(t, dropOut, &dropDoc)
	if dropDoc.ChannelOp != "drop-uv2" {
		t.Errorf("expected channelOp=drop-uv2, got %q", dropDoc.ChannelOp)
	}

	dropAuditPNG := filepath.Join(dir, "drop-audit.png")
	code, dropAuditOut, stderr := clitest1.RunCapture(t, "uv", droppedGLB, "-audit-uv2", "-size", "64", "-o", dropAuditPNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("audit dropped GLB: exit %d, stderr=%s", code, stderr)
	}
	var dropAuditDoc cliuv.UvResult
	clitest1.DecodeOne(t, dropAuditOut, &dropAuditDoc)
	for id, ost := range dropAuditDoc.Objects {
		if ost.HasUV || ost.LightmapReady == nil || *ost.LightmapReady {
			t.Errorf("after -drop-uv2, object %s should have HasUV=false, got %+v", id, ost)
		}
	}
}

func TestUVLightmapCLIValidationErrors(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	badCases := [][]string{
		{"uv", spinScene, "-channel", "2"},
		{"uv", spinScene, "-audit-uv2", "-channel", "0"},
		{"uv", spinScene, "-copy-uv", "2:0"},
		{"uv", spinScene, "-copy-uv", "0:0"},
		{"uv", spinScene, "-copy-uv", "0:1", "-swap-uv"},
		{"uv", spinScene, "-swap-uv", "-drop-uv2"},
		{"uv", spinScene, "-generate-uv2", "-drop-uv2"},
		{"uv", spinScene, "-generate-uv2", "-copy-uv", "0:1"},
		{"uv", spinScene, "-generate-uv2", "-uv2-angle", "95"},
		{"uv", spinScene, "-generate-uv2", "-uv2-size", "32"},
		{"uv", spinScene, "-generate-uv2", "-uv2-margin", "300"},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("expected ExitUsage for %v, got %d", args, code)
		}
	}
}
