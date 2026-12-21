package meshsc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func msculptWriteSphereGLB(t *testing.T, path string) {
	t.Helper()
	glb, _, err := sceneexportglb.ExportGLB(msculptTestBuilt(msculptTestSphere(0.5, 32, 16)), nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeshSculptCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.glb")
	msculptWriteSphereGLB(t, in)
	args := func(out string) []string {
		return []string{
			"meshsculpt", in,
			"-brush", "crease",
			"-stroke", "0.5,0.05,0; 0.4,0.3,0.05,0.12",
			"-stroke", "0,0.5,0.05 0.05,0.45,0.2,0.08,0.3",
			"-radius", "0.1",
			"-strength", "0.6",
			"-falloff", "sphere",
			"-spacing", "0.2",
			"-symmetry", "x",
			"-front-faces",
			"-connected",
			"-remesh", "1.4",
			"-json",
			"-o", out,
		}
	}
	outA, outB := filepath.Join(dir, "a.glb"), filepath.Join(dir, "sub", "b.glb")
	var stdout, stderr bytes.Buffer
	if code := Run(args(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsculpt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc msculptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshsculpt" || doc.Output != outA || doc.Brush != SculptCrease || doc.Falloff != "sphere" || doc.Symmetry != "x" ||
		doc.Strokes != 2 || doc.Stamps < 4 || doc.VerticesMoved == 0 || doc.Parts != 1 || doc.TrianglesAfter < doc.TrianglesBefore {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(a, nil); err != nil {
		t.Fatalf("output does not load: %v", err)
	}

	stdout.Reset()
	if code := Run(args(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run exit %d, stderr=%s", code, stderr.String())
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("meshsculpt output is not deterministic")
	}

	// A sculpted output sculpts again, and the plain summary names the file.
	stdout.Reset()
	outC := filepath.Join(dir, "c.glb")
	if code := Run([]string{"meshsculpt", outA, "-brush", "grab", "-stroke", "0,-0.5,0 0,-0.7,0", "-radius", "0.2", "-o", outC}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("grab exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outC) || !strings.Contains(stdout.String(), "grab") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// A stroke off the model fails with one JSON document.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshsculpt", in, "-stroke", "5,5,5", "-json", "-o", filepath.Join(dir, "d.glb")}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("off-model stroke exit %d, want %d", code, ExitFailed)
	}
	var fail msculptResult
	if err := json.Unmarshal(stdout.Bytes(), &fail); err != nil || fail.OK || !strings.Contains(fail.Error, "no vertex lies within") {
		t.Fatalf("off-model stroke document %q (%v)", stdout.String(), err)
	}
}

func TestMeshSculptCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.glb")
	out := filepath.Join(dir, "out.glb")
	msculptWriteSphereGLB(t, in)
	for _, args := range [][]string{
		{"meshsculpt"},
		{"meshsculpt", in, "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0"},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-o", filepath.Join(dir, "out.obj")},
		{"meshsculpt", in, "-stroke", "0.5,0", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-brush", "carve", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-brush", "grab", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-brush", "smooth", "-invert", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-brush", "flatten", "-strength", "2", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0,0.1,1.5", "-brush", "pinch", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-radius", "0", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0,-1", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-strength", "-1", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-falloff", "cubic", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-spacing", "0", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-spacing", "1.5", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-symmetry", "xw", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-remesh", "0.8", "-o", out},
		{"meshsculpt", in, "-stroke", "0.5,0,0", "-max-triangles", "-1", "-o", out},
		{"meshsculpt", in, "-stroke", "0,0,0 1e300,0,0", "-o", out},
		{"meshsculpt", in, "-stroke", "0,0,0 0.5,0,0", "-radius", "1e-300", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want %d; stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
