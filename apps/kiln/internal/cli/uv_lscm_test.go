package cli

import (
	"path/filepath"
	"testing"
)

func TestUVLSCMCLIFlagsAndGLBExport(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	for _, seamMode := range []string{"auto", "sharp", "symmetry"} {
		outGLB := filepath.Join(dir, "crate-lscm-"+seamMode+".glb")
		code, stdout, stderr := runCapture(t, "uv", spinScene, "-object", "crate",
			"-project", "lscm", "-seams", seamMode, "-margin", "4", "-uv-size", "512",
			"-o", outGLB, "-json")
		if code != ExitOK {
			t.Fatalf("kiln uv -project lscm -seams %s: exit %d, stderr=%s", seamMode, code, stderr)
		}
		var doc uvResult
		decodeOne(t, stdout, &doc)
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
	code, stdoutRect, stderr := runCapture(t, "uv", spinScene, "-object", "crate",
		"-project", "lscm", "-rectify", "-pack", "-o", rectOut, "-json")
	if code != ExitOK {
		t.Fatalf("kiln uv -project lscm -rectify -pack: exit %d, stderr=%s", code, stderr)
	}
	var rectDoc uvResult
	decodeOne(t, stdoutRect, &rectDoc)
	if rectDoc.Project != "lscm" || !rectDoc.Rectified || !rectDoc.Packed || rectDoc.Format != "glb" || rectDoc.Bytes == 0 {
		t.Errorf("unexpected rectify doc: %+v", rectDoc)
	}
	if rectDoc.Objects["crate"].OutOfBoundsTriangles != 0 {
		t.Errorf("rectified crate should have 0 OOB triangles: %+v", rectDoc.Objects["crate"])
	}

	// Standalone -rectify on exported GLB.
	rectOnly := filepath.Join(dir, "crate-rectify-only.glb")
	code, stdoutOnly, stderr := runCapture(t, "uv", rectOut, "-rectify", "-o", rectOnly, "-json")
	if code != ExitOK {
		t.Fatalf("kiln uv -rectify on GLB: exit %d, stderr=%s", code, stderr)
	}
	var onlyDoc uvResult
	decodeOne(t, stdoutOnly, &onlyDoc)
	if !onlyDoc.Rectified || onlyDoc.Format != "glb" || onlyDoc.Bytes == 0 {
		t.Errorf("unexpected standalone rectify doc: %+v", onlyDoc)
	}
}

func TestUVLSCMCLIValidation(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	code, _, _ := runCapture(t, "uv", spinScene, "-project", "lscm", "-seams", "bogus")
	if code != ExitUsage {
		t.Errorf("invalid -seams exit code = %d, want %d", code, ExitUsage)
	}
}
