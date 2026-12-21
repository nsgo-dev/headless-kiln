package clitests10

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestSmoothCLIAllModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "noisy", clitest3.MakeCLISmoothNoisySphere(2, 1.0, 0.1), math3d.TransformIdentity())

	cases := []struct {
		name string
		mode string
		args []string
	}{
		{"taubin", "taubin", []string{"-mode", "taubin", "-iterations", "8", "-factor", "0.5"}},
		{"laplacian", "laplacian", []string{"-mode", "laplacian", "-iterations", "8", "-factor", "0.5", "-preserve-volume"}},
		{"laplacian_uniform", "laplacian", []string{"-mode", "laplacian", "-weight", "uniform", "-iterations", "8", "-factor", "0.5"}},
		{"hc", "hc", []string{"-mode", "hc", "-iterations", "8", "-factor", "0.5", "-alpha", "0.1", "-beta", "0.5"}},
		{"sharpen", "sharpen", []string{"-mode", "sharpen", "-iterations", "8", "-factor", "0.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "out-"+tc.name+".glb")
			argv := append([]string{"smooth", inPath}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln smooth %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc cliuv.SmoothResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "smooth" || string(doc.Mode) != tc.mode {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.VerticesTotal == 0 || doc.VerticesMoved == 0 {
				t.Fatalf("expected non-zero moved vertices: %+v", doc.SmoothReport)
			}
			if doc.MaxDisplacement <= 1e-4 || doc.MeanDisplacement <= 1e-5 {
				t.Fatalf("expected non-zero displacement: %+v", doc.SmoothReport)
			}
			if doc.VolumeBefore <= 0 || doc.VolumeAfter <= 0 {
				t.Fatalf("expected positive volumes: before=%v after=%v", doc.VolumeBefore, doc.VolumeAfter)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero GLB bytes")
			}

			reloaded, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload smoothed GLB failed: err=%v ds=%v", err, ds)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB missing drawable parts")
			}
		})
	}

	// Verify byte determinism across two identical runs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"smooth", inPath, "-mode", "taubin", "-iterations", "6", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d", len(bA), len(bB))
	}
}

func TestSmoothCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "noisy", clitest3.MakeCLISmoothNoisySphere(1, 1.0, 0.1), math3d.TransformIdentity())

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{"missing_input", []string{"smooth"}, "smooth takes one model or scene file"},
		{"invalid_mode", []string{"smooth", inPath, "-mode", "bogus", "-o", filepath.Join(dir, "x.glb")}, "unknown smooth mode"},
		{"invalid_iterations_low", []string{"smooth", inPath, "-iterations", "0", "-o", filepath.Join(dir, "x.glb")}, "-iterations must be between"},
		{"invalid_iterations_high", []string{"smooth", inPath, "-iterations", "999", "-o", filepath.Join(dir, "x.glb")}, "-iterations must be between"},
		{"invalid_factor", []string{"smooth", inPath, "-factor", "1.5", "-o", filepath.Join(dir, "x.glb")}, "-factor must be in [0, 1]"},
		{"invalid_axes", []string{"smooth", inPath, "-axes", "xyw", "-o", filepath.Join(dir, "x.glb")}, "invalid smooth axes"},
		{"invalid_hard_angle", []string{"smooth", inPath, "-hard-angle", "200", "-o", filepath.Join(dir, "x.glb")}, "-hard-angle must be in [0, 180]"},
		{"invalid_ext", []string{"smooth", inPath, "-o", filepath.Join(dir, "x.txt")}, "must end with"},
		{"invalid_weight", []string{"smooth", inPath, "-mode", "laplacian", "-weight", "umbrella", "-o", filepath.Join(dir, "x.glb")}, "unknown smooth weight"},
		{"weight_without_laplacian", []string{"smooth", inPath, "-weight", "uniform", "-o", filepath.Join(dir, "x.glb")}, "-weight applies to -mode laplacian"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(append(tc.args, "-json"), nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d; stderr=%s stdout=%s", clicore.ExitUsage, code, stderr.String(), stdout.String())
			}
			var doc clicore.JSONResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("expected valid JSON error envelope, got %v\n%s", err, stdout.String())
			}
			if doc.OK || !strings.Contains(doc.Error, tc.wantSub) {
				t.Fatalf("expected error containing %q, got %+v", tc.wantSub, doc)
			}
		})
	}
}
