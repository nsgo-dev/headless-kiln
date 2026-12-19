package meshsc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeshScrewCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("default vase json", func(t *testing.T) {
		outPath := filepath.Join(dir, "vase.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshscrew", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc mscrResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "meshscrew" {
			t.Fatalf("unexpected result header: %+v", doc.Result)
		}
		if doc.Preset != "vase" || doc.Axis != "y" || doc.Steps != 32 || doc.Iterations != 1 {
			t.Errorf("unexpected report defaults: %+v", doc.MeshScrewReport)
		}
		if doc.Vertices == 0 || doc.Triangles == 0 {
			t.Errorf("expected non-empty mesh, got %d verts, %d tris", doc.Vertices, doc.Triangles)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-5 {
			t.Errorf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin[1])
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty GLB at %s: %v", outPath, err)
		}
	})

	t.Run("spring preset defaults", func(t *testing.T) {
		outPath := filepath.Join(dir, "spring.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshscrew", "-preset", "spring", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		var doc mscrResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if doc.Preset != "spring" || doc.Iterations != 4 || doc.Screw <= 0 {
			t.Errorf("unexpected spring report: %+v", doc.MeshScrewReport)
		}
	})

	t.Run("custom profile helical text output", func(t *testing.T) {
		outPath := filepath.Join(dir, "custom.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"meshscrew",
			"-profile", "0.5:0,0.2:0.5,0.4:1.0",
			"-axis", "z",
			"-steps", "20",
			"-angle", "180",
			"-screw", "0.2",
			"-iterations", "3",
			"-cap-ends=false",
			"-scale", "1.5",
			"-color", "#D97706",
			"-metallic", "0.8",
			"-roughness", "0.25",
			"-o", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=custom") || !strings.Contains(stdout.String(), "axis=z") {
			t.Errorf("unexpected text output: %q", stdout.String())
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected GLB at %s: %v", outPath, err)
		}
	})
}

func TestMeshScrewCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing -o", []string{"meshscrew"}, ExitUsage},
		{"non-glb output", []string{"meshscrew", "-o", filepath.Join(dir, "out.obj")}, ExitUsage},
		{"extra positional arg", []string{"meshscrew", "-o", outPath, "extra.glb"}, ExitUsage},
		{"bad axis", []string{"meshscrew", "-axis", "q", "-o", outPath}, ExitUsage},
		{"steps too low", []string{"meshscrew", "-steps", "2", "-o", outPath}, ExitUsage},
		{"angle zero", []string{"meshscrew", "-angle", "0", "-o", outPath}, ExitUsage},
		{"iterations zero", []string{"meshscrew", "-iterations", "0", "-o", outPath}, ExitUsage},
		{"scale zero", []string{"meshscrew", "-scale", "0", "-o", outPath}, ExitUsage},
		{"bad color", []string{"meshscrew", "-color", "red", "-o", outPath}, ExitUsage},
		{"unknown preset", []string{"meshscrew", "-preset", "unknown", "-o", outPath}, ExitFailed},
		{"custom without profile", []string{"meshscrew", "-preset", "custom", "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit %d, want %d (stderr=%s)", code, tc.wantCode, stderr.String())
			}
		})
	}

	// Verify -json emits a valid failure document on error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"meshscrew", "-preset", "nope", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected failure for unknown preset")
	}
	var res clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error doc, got %v: %s", err, stdout.String())
	}
	if res.OK {
		t.Errorf("expected ok=false in JSON failure document")
	}
}
