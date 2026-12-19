package clitests12

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVTransformCLIFlagsAndGLBExport(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Scale + offset + rotate + flip-v -> GLB export.
	txOut := filepath.Join(dir, "transformed.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate",
		"-uv-scale", "2,1.5", "-uv-offset", "1.25,0.5", "-uv-rotate", "90", "-flip-v",
		"-o", txOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv transform: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.Transformed || doc.Format != "glb" || doc.Bytes == 0 {
		t.Errorf("unexpected transform doc: %+v", doc)
	}
	crate := doc.Objects["crate"]
	if !crate.HasUV || crate.Bounds == nil {
		t.Fatalf("unexpected transformed crate stats: %+v", crate)
	}
	// +1.25 U offset pushes UVs outside [0,1]^2.
	if crate.OutOfBoundsTriangles == 0 {
		t.Errorf("expected out-of-bounds triangles after +1.25 U offset, got 0 (bounds=%v)", *crate.Bounds)
	}

	// Normalize the transformed GLB back into [0,1]^2 with margin.
	normOut := filepath.Join(dir, "normalized.glb")
	code, stdoutNorm, stderr := clitest1.RunCapture(t, "uv", txOut, "-normalize-uv", "-margin", "8", "-uv-size", "512", "-flip-u", "-o", normOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv normalize: exit %d, stderr=%s", code, stderr)
	}
	var normDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdoutNorm, &normDoc)
	if !normDoc.Transformed || normDoc.Format != "glb" || normDoc.Bytes == 0 {
		t.Errorf("unexpected normalize doc: %+v", normDoc)
	}
	for id, st := range normDoc.Objects {
		if !st.HasUV || st.OutOfBoundsTriangles != 0 {
			t.Errorf("normalized object %s should have 0 OOB triangles: %+v", id, st)
		}
		if !slices.Equal(st.UDIMTiles, []int{1001}) {
			t.Errorf("normalized object %s UDIMTiles = %v, want [1001]", id, st.UDIMTiles)
		}
	}
}

func TestUVUDIMCLIFlagsAndAudit(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Smart-project crate (6 islands) and pack across 4 UDIM tiles.
	udimOut := filepath.Join(dir, "crate-udim.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate",
		"-project", "smart", "-udim", "4", "-margin", "4", "-uv-size", "512",
		"-o", udimOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -udim 4: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	wantTiles := []int{1001, 1002, 1003, 1004}
	if !doc.Packed || doc.Format != "glb" || doc.Bytes == 0 {
		t.Errorf("unexpected udim doc: %+v", doc)
	}
	if !slices.Equal(doc.UDIMTiles, wantTiles) {
		t.Errorf("doc.UDIMTiles = %v, want %v", doc.UDIMTiles, wantTiles)
	}
	if !slices.Equal(doc.Objects["crate"].UDIMTiles, wantTiles) {
		t.Errorf("crate UDIMTiles = %v, want %v", doc.Objects["crate"].UDIMTiles, wantTiles)
	}

	// Reload exported GLB and verify kiln uv audit detects all 4 UDIM tiles.
	auditPNG := filepath.Join(dir, "crate-udim-audit.png")
	code, auditStdout, stderr := clitest1.RunCapture(t, "uv", udimOut, "-size", "64", "-o", auditPNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("reload udim GLB: exit %d, stderr=%s", code, stderr)
	}
	var auditDoc cliuv.UvResult
	clitest1.DecodeOne(t, auditStdout, &auditDoc)
	if len(auditDoc.Objects) == 0 {
		t.Fatalf("reloaded udim GLB has no objects")
	}
	foundAll := false
	for _, st := range auditDoc.Objects {
		if slices.Equal(st.UDIMTiles, wantTiles) {
			foundAll = true
		}
	}
	if !foundAll {
		t.Errorf("reloaded GLB audit did not detect %v in objects: %+v", wantTiles, auditDoc.Objects)
	}

	// -udim-by-material on full spin scene.
	matOut := filepath.Join(dir, "by-mat.glb")
	code, matStdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-udim-by-material", "-uv-size", "512", "-o", matOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -udim-by-material: exit %d, stderr=%s", code, stderr)
	}
	var matDoc cliuv.UvResult
	clitest1.DecodeOne(t, matStdout, &matDoc)
	if !matDoc.Packed || matDoc.Format != "glb" || len(matDoc.UDIMTiles) < 1 || matDoc.UDIMTiles[0] != 1001 {
		t.Errorf("unexpected by-material doc: %+v", matDoc)
	}

	// Validation checks.
	badCases := [][]string{
		{"uv", spinScene, "-uv-scale", "0"},
		{"uv", spinScene, "-uv-scale", "abc"},
		{"uv", spinScene, "-uv-scale", "1,2,3"},
		{"uv", spinScene, "-uv-offset", "0.5"},
		{"uv", spinScene, "-uv-offset", "0.5,bad"},
		{"uv", spinScene, "-udim", "0"},
		{"uv", spinScene, "-udim", "101"},
		{"uv", spinScene, "-udim", "2", "-udim-by-material"},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("expected ExitUsage for %v, got %d", args, code)
		}
	}
}
