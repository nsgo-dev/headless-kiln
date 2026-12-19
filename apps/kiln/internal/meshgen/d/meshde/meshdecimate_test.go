package meshde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mdcmWriteTestSphereGLB(t *testing.T, path string) {
	t.Helper()
	cubePath := filepath.Join(filepath.Dir(path), ".cube-src.glb")
	msbdModWriteTestCubeGLB(t, cubePath)
	opts := authormeshdecimate.DefaultMeshSubdivOptions()
	opts.Mode = "loop"
	opts.Levels = 2
	if _, err := authormeshdecimate.SubdivMeshGLB(cubePath, path, opts); err != nil {
		t.Fatalf("prepare subdivided test GLB: %v", err)
	}
}

func TestMeshDecimateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outLOD1 := filepath.Join(dir, "sphere-lod1.glb")
	mdcmWriteTestSphereGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshdecimate", inPath,
		"-ratio", "0.5",
		"-preserve-borders",
		"-recompute-normals",
		"-json",
		"-o", outLOD1,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecimate ratio exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdcmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdecimate" || doc.Output != outLOD1 ||
		doc.PrimitivesProcessed != 1 || doc.TrianglesBefore != 192 ||
		doc.TrianglesAfter > 96 || doc.TrianglesAfter < 1 ||
		doc.EdgesCollapsed <= 0 || doc.ReductionRatio <= 0 || doc.ReductionRatio > 0.5+1e-9 {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	// Verify output GLB parses cleanly and preserves materials.
	outBytes, err := os.ReadFile(outLOD1)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output glb: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Plain-text mode with explicit -target-tris.
	outLOD2 := filepath.Join(dir, "sphere-lod2.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshdecimate", inPath,
		"-target-tris", "40",
		"-o", outLOD2,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecimate target-tris exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLOD2) || !strings.Contains(stdout.String(), "tris=192->") || !strings.Contains(stdout.String(), "collapsed=") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshDecimateCLICollapseOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	mdcmWriteTestSphereGLB(t, inPath)
	out := filepath.Join(dir, "out.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshdecimate", inPath, "-ratio", "0.4", "-symmetry", "x", "-vgroup", "color:r", "-vgroup-factor", "3", "-invert-vgroup", "-attr-weight", "1", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mdcmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.TrianglesAfter >= doc.TrianglesBefore || doc.LockedVertices == 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}
}

func TestMeshDecimateCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "out.glb")
	mdcmWriteTestSphereGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no_args", []string{"meshdecimate"}, ExitUsage},
		{"missing_output", []string{"meshdecimate", inPath}, ExitUsage},
		{"ratio_too_low", []string{"meshdecimate", inPath, "-ratio", "0.001", "-o", outPath}, ExitUsage},
		{"ratio_too_high", []string{"meshdecimate", inPath, "-ratio", "1.5", "-o", outPath}, ExitUsage},
		{"negative_target_tris", []string{"meshdecimate", inPath, "-target-tris", "-10", "-o", outPath}, ExitUsage},
		{"negative_max_error", []string{"meshdecimate", inPath, "-max-error", "-0.5", "-o", outPath}, ExitUsage},
		{"bad_symmetry", []string{"meshdecimate", inPath, "-symmetry", "w", "-o", outPath}, ExitUsage},
		{"bad_vgroup", []string{"meshdecimate", inPath, "-vgroup", "bone:spine", "-o", outPath}, ExitUsage},
		{"bad_vgroup_color", []string{"meshdecimate", inPath, "-vgroup", "color:q", "-o", outPath}, ExitUsage},
		{"factor_without_vgroup", []string{"meshdecimate", inPath, "-vgroup-factor", "2", "-o", outPath}, ExitUsage},
		{"invert_without_vgroup", []string{"meshdecimate", inPath, "-invert-vgroup", "-o", outPath}, ExitUsage},
		{"factor_out_of_range", []string{"meshdecimate", inPath, "-vgroup", "color:r", "-vgroup-factor", "2000", "-o", outPath}, ExitUsage},
		{"negative_attr_weight", []string{"meshdecimate", inPath, "-attr-weight", "-1", "-o", outPath}, ExitUsage},
		{"allow_seams_without_attr", []string{"meshdecimate", inPath, "-allow-seams", "-o", outPath}, ExitUsage},
		{"missing_joint", []string{"meshdecimate", inPath, "-vgroup", "joint:nope", "-o", outPath}, ExitFailed},
		{"missing_input", []string{"meshdecimate", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("args=%v: got exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
