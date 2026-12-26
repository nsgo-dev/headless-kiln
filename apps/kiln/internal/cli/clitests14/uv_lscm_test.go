package clitests14

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVLSCMCLIFlagsAndGLBExport(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	for _, seamMode := range []string{"auto", "sharp", "symmetry"} {
		outGLB := filepath.Join(dir, "crate-lscm-"+seamMode+".glb")
		code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate",
			"-project", "lscm", "-seams", seamMode, "-margin", "4", "-uv-size", "512",
			"-o", outGLB, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln uv -project lscm -seams %s: exit %d, stderr=%s", seamMode, code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Project != "lscm" || doc.Seams != seamMode || !doc.Packed || doc.Format != "glb" || doc.Bytes == 0 {
			t.Errorf("unexpected lscm (%s) doc: %+v", seamMode, doc)
		}
		if doc.Charts < 1 {
			t.Errorf("lscm (%s) expected charts >= 1, got %d", seamMode, doc.Charts)
		}
		crate := doc.Objects["crate"]
		if !crate.HasUV || crate.OutOfBoundsTriangles != 0 || crate.Coverage <= 0 {
			t.Errorf("unexpected crate stats for lscm (%s): %+v", seamMode, crate)
		}
	}

	// Test -project lscm -rectify -pack round-trip to GLB and audit reload.
	rectOut := filepath.Join(dir, "crate-lscm-rectify.glb")
	code, stdoutRect, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate",
		"-project", "lscm", "-rectify", "-pack", "-o", rectOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -project lscm -rectify -pack: exit %d, stderr=%s", code, stderr)
	}
	var rectDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdoutRect, &rectDoc)
	if rectDoc.Project != "lscm" || !rectDoc.Rectified || !rectDoc.Packed || rectDoc.Format != "glb" || rectDoc.Bytes == 0 {
		t.Errorf("unexpected rectify doc: %+v", rectDoc)
	}
	if rectDoc.Objects["crate"].OutOfBoundsTriangles != 0 {
		t.Errorf("rectified crate should have 0 OOB triangles: %+v", rectDoc.Objects["crate"])
	}

	// Standalone -rectify on exported GLB.
	rectOnly := filepath.Join(dir, "crate-rectify-only.glb")
	code, stdoutOnly, stderr := clitest1.RunCapture(t, "uv", rectOut, "-rectify", "-o", rectOnly, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -rectify on GLB: exit %d, stderr=%s", code, stderr)
	}
	var onlyDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdoutOnly, &onlyDoc)
	if !onlyDoc.Rectified || onlyDoc.Format != "glb" || onlyDoc.Bytes == 0 {
		t.Errorf("unexpected standalone rectify doc: %+v", onlyDoc)
	}
}

func TestUVLSCMCLIValidation(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	code, _, _ := clitest1.RunCapture(t, "uv", spinScene, "-project", "lscm", "-seams", "bogus")
	if code != clicore.ExitUsage {
		t.Errorf("invalid -seams exit code = %d, want %d", code, clicore.ExitUsage)
	}
}

func TestUVSeamSourcesCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	for _, project := range []string{"lscm", "smart"} {
		code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate", "-project", project, "-seams", "keep,material", "-o", filepath.Join(t.TempDir(), "crate.glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln uv -project %s -seams keep,material: exit %d, stderr=%s", project, code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Seams != "keep,material" || doc.SeamEdges == 0 || doc.Charts < 1 {
			t.Errorf("-project %s -seams keep,material: seams %q, %d seam edges, %d charts", project, doc.Seams, doc.SeamEdges, doc.Charts)
		}
	}
	for _, args := range [][]string{
		{"-project", "box", "-seams", "keep"},
		{"-seams", "material"},
		{"-project", "lscm", "-seams", "auto,symmetry"},
	} {
		code, _, _ := clitest1.RunCapture(t, append([]string{"uv", spinScene}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln uv %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "uv", spinScene, "-project", "lscm", "-seams", "edges:"+filepath.Join(t.TempDir(), "missing.txt")); code != clicore.ExitFailed || !strings.Contains(stderr, "seams: edges file: ") {
		t.Errorf("kiln uv with a missing edges file: exit %d, want %d; stderr=%s", code, clicore.ExitFailed, stderr)
	}
}
