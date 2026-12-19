package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestWNormalsCLIModesJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	bevelPath := filepath.Join(dir, "beveled.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	// Create a beveled cube as input for wnormals.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"bevel", inPath, "-width", "0.06", "-segments", "1", "-weighted-normals=false", "-o", bevelPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bevel setup exit=%d stderr=%s", code, stderr.String())
	}

	for _, mode := range []string{"face-area", "corner-angle", "area-angle"} {
		t.Run(mode, func(t *testing.T) {
			outPath := filepath.Join(dir, "out-"+mode+".glb")
			stdout.Reset()
			stderr.Reset()
			code := cliassetgraph.Run([]string{
				"wnormals", bevelPath,
				"-mode", mode,
				"-weight", "80",
				"-keep-sharp=false",
				"-sharp-angle", "60",
				"-threshold", "0.01",
				"-recalc-tangents=true",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln wnormals -mode %s exit=%d stderr=%s stdout=%s", mode, code, stderr.String(), stdout.String())
			}

			var doc clitexpack.WnormalsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "wnormals" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if string(doc.Mode) != mode || doc.Weight != 80 || doc.KeepSharp {
				t.Fatalf("unexpected report: %+v", doc.WeightedNormalsReport)
			}
			if doc.VerticesTotal == 0 || doc.PlanarFaces != 26 {
				t.Fatalf("unexpected counts: %+v", doc.WeightedNormalsReport)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero output bytes")
			}

			reloaded, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload wnormals GLB failed: err=%v ds=%v", err, ds)
			}
		})
	}

	// Text output + determinism check.
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"wnormals", bevelPath, "-mode", "face-area", "-weight", "50", "-o", out1}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("det1 exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode face-area") || !strings.Contains(stdout.String(), "planar-faces 26") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"wnormals", bevelPath, "-mode", "face-area", "-weight", "50", "-o", out2}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("det2 exit=%d stderr=%s", code, stderr.String())
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestWNormalsCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	cases := []struct {
		name string
		args []string
	}{
		{"missing_input", []string{"wnormals"}},
		{"invalid_mode", []string{"wnormals", inPath, "-mode", "bogus", "-o", outPath}},
		{"weight_zero", []string{"wnormals", inPath, "-weight", "0", "-o", outPath}},
		{"weight_too_high", []string{"wnormals", inPath, "-weight", "101", "-o", outPath}},
		{"sharp_angle_oob", []string{"wnormals", inPath, "-sharp-angle", "200", "-o", outPath}},
		{"coplanar_angle_oob", []string{"wnormals", inPath, "-coplanar-angle", "-1", "-o", outPath}},
		{"threshold_oob", []string{"wnormals", inPath, "-threshold", "1.5", "-o", outPath}},
		{"bad_ext", []string{"wnormals", inPath, "-o", filepath.Join(dir, "out.txt")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("case %s: exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}
