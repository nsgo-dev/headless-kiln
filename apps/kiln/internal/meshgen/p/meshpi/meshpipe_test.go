package meshpi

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

func TestMeshPipeCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("default preset json", func(t *testing.T) {
		outPath := filepath.Join(dir, "lbend.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshpipe", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc mpipResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "meshpipe" {
			t.Fatalf("unexpected result header: %+v", doc.Result)
		}
		if doc.Preset != "l-bend" || doc.Sides != 12 || doc.ControlPoints != 3 || doc.Closed {
			t.Errorf("unexpected report defaults: %+v", doc.MeshPipeReport)
		}
		if doc.Vertices == 0 || doc.Triangles == 0 || doc.ArcLength <= 0 {
			t.Errorf("expected non-empty mesh, got %+v", doc.MeshPipeReport)
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty GLB at %s: %v", outPath, err)
		}
	})

	t.Run("custom points tapered text output", func(t *testing.T) {
		outPath := filepath.Join(dir, "custom.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"meshpipe",
			"-points", "0,0,0;0,2,0;2,2,0;2,0,0",
			"-radius", "0.25",
			"-end-radius", "0.1",
			"-sides", "16",
			"-smooth=false",
			"-cap=true",
			"-uv-tile-v", "2.0",
			"-color", "#d97706",
			"-material", "brass_pipe",
			"-o", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "pts=4") || !strings.Contains(stdout.String(), "sides=16") {
			t.Errorf("unexpected text output: %q", stdout.String())
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected GLB at %s: %v", outPath, err)
		}
	})

	t.Run("closed loop json", func(t *testing.T) {
		outPath := filepath.Join(dir, "loop.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"meshpipe",
			"-points", "1,0,0;0,1,0;-1,0,0;0,-1,0",
			"-closed",
			"-steps", "6",
			"-o", outPath,
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		var doc mpipResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !doc.Closed || doc.ControlPoints != 4 || doc.PathSamples != 24 {
			t.Errorf("unexpected closed report: %+v", doc.MeshPipeReport)
		}
	})

	t.Run("preset coil json", func(t *testing.T) {
		outPath := filepath.Join(dir, "coil.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshpipe", "-preset", "coil", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		var doc mpipResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if doc.Preset != "coil" || math.IsNaN(doc.ArcLength) || doc.ArcLength <= 4.0 {
			t.Errorf("unexpected coil report: %+v", doc.MeshPipeReport)
		}
	})
}

func TestMeshPipeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing -o", []string{"meshpipe"}, ExitUsage},
		{"non-glb output", []string{"meshpipe", "-o", filepath.Join(dir, "out.obj")}, ExitUsage},
		{"extra positional arg", []string{"meshpipe", "-o", outPath, "extra.glb"}, ExitUsage},
		{"radius zero", []string{"meshpipe", "-radius", "0", "-o", outPath}, ExitUsage},
		{"end-radius negative", []string{"meshpipe", "-end-radius", "-0.1", "-o", outPath}, ExitUsage},
		{"sides too low", []string{"meshpipe", "-sides", "2", "-o", outPath}, ExitUsage},
		{"steps too high", []string{"meshpipe", "-steps", "65", "-o", outPath}, ExitUsage},
		{"uv-tile-v zero", []string{"meshpipe", "-uv-tile-v", "0", "-o", outPath}, ExitUsage},
		{"bad color", []string{"meshpipe", "-color", "blue", "-o", outPath}, ExitUsage},
		{"malformed points", []string{"meshpipe", "-points", "0,0;1,1,1", "-o", outPath}, ExitUsage},
		{"single point", []string{"meshpipe", "-points", "0,0,0", "-o", outPath}, ExitFailed},
		{"unknown preset", []string{"meshpipe", "-preset", "unknown", "-o", outPath}, ExitFailed},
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
	code := Run([]string{"meshpipe", "-preset", "nope", "-o", outPath, "-json"}, nil, &stdout, &stderr)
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
