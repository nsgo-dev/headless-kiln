package clitests12

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVAuditBackwardCompatibleAndStretchHeatmap(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	covOut := filepath.Join(dir, "cov.png")
	code, stCov, stderr := clitest1.RunCapture(t, "uv", spinScene, "-size", "128", "-o", covOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv coverage: exit %d, stderr=%s", code, stderr)
	}
	var docCov cliuv.UvResult
	clitest1.DecodeOne(t, stCov, &docCov)
	if docCov.Format != "png" || docCov.Heatmap != "coverage" || docCov.Size != 128 {
		t.Errorf("unexpected coverage doc: %+v", docCov)
	}
	crate := docCov.Objects["crate"]
	if !crate.HasUV || crate.Coverage <= 0 || crate.TexelDensity <= 0 {
		t.Errorf("unexpected crate UV stats: %+v", crate)
	}

	stretchOut := filepath.Join(dir, "stretch.png")
	code, stStr, stderr := clitest1.RunCapture(t, "uv", spinScene, "-size", "128", "-heatmap", "stretch", "-o", stretchOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv stretch: exit %d, stderr=%s", code, stderr)
	}
	var docStr cliuv.UvResult
	clitest1.DecodeOne(t, stStr, &docStr)
	if docStr.Heatmap != "stretch" {
		t.Errorf("expected heatmap=stretch, got %q", docStr.Heatmap)
	}
	if docStr.PixelSHA256 == docCov.PixelSHA256 {
		t.Errorf("stretch heatmap PNG should differ from coverage PNG")
	}
	img := clitest2.DecodePNGFile(t, stretchOut)
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Errorf("stretch PNG bounds = %v, want 128x128", img.Bounds())
	}

	// -stretch shorthand sets heatmap=stretch.
	shortOut := filepath.Join(dir, "short.png")
	code, stShort, stderr := clitest1.RunCapture(t, "uv", spinScene, "-size", "128", "-stretch", "-o", shortOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -stretch: exit %d, stderr=%s", code, stderr)
	}
	var docShort cliuv.UvResult
	clitest1.DecodeOne(t, stShort, &docShort)
	if docShort.Heatmap != "stretch" || docShort.PixelSHA256 != docStr.PixelSHA256 {
		t.Errorf("-stretch shorthand did not match -heatmap stretch: %+v", docShort)
	}
}

func TestUVProjectModesAndGLBExport(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	modes := []struct {
		name string
		args []string
	}{
		{"smart", []string{"-project", "smart", "-angle-limit", "60", "-margin", "4", "-uv-size", "512"}},
		{"box", []string{"-project", "box", "-margin", "4", "-uv-size", "512"}},
		{"cylinder", []string{"-project", "cylinder", "-axis", "y"}},
		{"sphere", []string{"-project", "sphere", "-axis", "z"}},
		{"unfold", []string{"-project", "unfold", "-margin", "4", "-uv-size", "512"}},
	}

	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			glbOut := filepath.Join(dir, tc.name+".glb")
			cliArgs := append([]string{"uv", spinScene}, tc.args...)
			cliArgs = append(cliArgs, "-object", "crate", "-o", glbOut, "-json")
			code, stdout, stderr := clitest1.RunCapture(t, cliArgs...)
			if code != clicore.ExitOK {
				t.Fatalf("kiln uv %s: exit %d, stderr=%s", tc.name, code, stderr)
			}
			var doc cliuv.UvResult
			clitest1.DecodeOne(t, stdout, &doc)
			if doc.Format != "glb" || doc.Bytes == 0 || doc.Project != tc.name {
				t.Errorf("unexpected %s result: %+v", tc.name, doc)
			}
			st := doc.Objects["crate"]
			if !st.HasUV || st.OutOfBoundsTriangles != 0 || st.Coverage <= 0 {
				t.Errorf("unexpected %s crate stats: %+v", tc.name, st)
			}

			// Reload the exported GLB with kiln uv to verify it round-trips cleanly.
			auditPNG := filepath.Join(dir, tc.name+"-audit.png")
			code, auditOut, stderr := clitest1.RunCapture(t, "uv", glbOut, "-size", "64", "-o", auditPNG, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("reload %s GLB: exit %d, stderr=%s", tc.name, code, stderr)
			}
			var aDoc cliuv.UvResult
			clitest1.DecodeOne(t, auditOut, &aDoc)
			if len(aDoc.Objects) == 0 {
				t.Fatalf("reloaded %s GLB has no objects", tc.name)
			}
			for id, ost := range aDoc.Objects {
				if !ost.HasUV || ost.OutOfBoundsTriangles != 0 {
					t.Errorf("reloaded %s object %s invalid UVs: %+v", tc.name, id, ost)
				}
			}
		})
	}
}

func TestUVPackCLIOptions(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	packedOut := filepath.Join(dir, "packed.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate", "-pack", "-margin", "8", "-uv-size", "512", "-texel-density", "128", "-no-rotate", "-o", packedOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -pack: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.Packed || doc.Format != "glb" || doc.Bytes == 0 || doc.Charts < 1 {
		t.Errorf("unexpected pack doc: %+v", doc)
	}
	st := doc.Objects["crate"]
	if !st.HasUV || st.OutOfBoundsTriangles != 0 || st.TexelDensity <= 0 {
		t.Errorf("unexpected packed crate stats: %+v", st)
	}

	mergedOut := filepath.Join(dir, "merged.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "uv", spinScene, "-object", "crate", "-pack", "-merge-overlapping", "-uv-size", "512", "-o", mergedOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -pack -merge-overlapping: exit %d, stderr=%s", code, stderr)
	}
	var mergedDoc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &mergedDoc)
	if !mergedDoc.Packed || mergedDoc.Charts < 1 || mergedDoc.Charts+mergedDoc.MergedIslands < doc.Charts {
		t.Errorf("unexpected merge-overlapping doc: %+v (plain pack charts %d)", mergedDoc, doc.Charts)
	}
	if st := mergedDoc.Objects["crate"]; !st.HasUV || st.OutOfBoundsTriangles != 0 {
		t.Errorf("unexpected merge-overlapping crate stats: %+v", st)
	}

	// Validation checks.
	badCases := [][]string{
		{"uv", spinScene, "-merge-overlapping", "-o", filepath.Join(dir, "merge-no-pack.glb")},
		{"uv", spinScene, "-pack", "-merge-overlapping", "-fix-overlaps", "-o", filepath.Join(dir, "merge-fix.glb")},
		{"uv", spinScene, "-pack", "-merge-overlapping", "-udim", "2", "-o", filepath.Join(dir, "merge-udim.glb")},
		{"uv", spinScene, "-o", filepath.Join(dir, "no-op.glb")},
		{"uv", spinScene, "-project", "planar"},
		{"uv", spinScene, "-project", "cylinder", "-axis", "w"},
		{"uv", spinScene, "-project", "smart", "-angle-limit", "95"},
		{"uv", spinScene, "-heatmap", "unknown"},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("expected ExitUsage for %v, got %d", args, code)
		}
	}
}
