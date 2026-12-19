package cmde

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestExtrudeCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("preset json output", func(t *testing.T) {
		out := filepath.Join(dir, "star.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"extrude", "-preset", "star", "-depth", "0.2", "-bevel", "0.02", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc extrudeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "extrude" {
			t.Errorf("unexpected result header: ok=%v cmd=%q", doc.OK, doc.Command)
		}
		if doc.Preset != "star" || doc.ContourPoints != 10 || doc.Vertices == 0 || doc.Triangles == 0 {
			t.Errorf("unexpected report: %+v", doc.Extrude2DReport)
		}
		if doc.Bytes <= 0 {
			t.Errorf("expected non-zero GLB bytes, got %d", doc.Bytes)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read output glb: %v", err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load output: %v", err)
		}
	})

	t.Run("custom points and options", func(t *testing.T) {
		out := filepath.Join(dir, "square.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"extrude",
			"-points", "0,0;1,0;1,1;0,1",
			"-depth", "0.5",
			"-bevel", "0",
			"-color", "#d9a441",
			"-metallic", "0.7",
			"-roughness", "0.3",
			"-emissive", "#221100",
			"-o", out,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc extrudeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "custom" || doc.ContourPoints != 4 {
			t.Errorf("unexpected custom report: preset=%q pts=%d", doc.Preset, doc.ContourPoints)
		}
		if math.Abs(doc.Bounds.Size[2]-0.5) > 1e-4 {
			t.Errorf("unexpected Z size: %g, want 0.5", doc.Bounds.Size[2])
		}
	})

	t.Run("axis y hex-tile text output", func(t *testing.T) {
		out := filepath.Join(dir, "hex.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"extrude", "-preset", "hex-tile", "-axis", "y", "-depth", "0.12", "-o", out}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "extruded hex-tile") {
			t.Errorf("unexpected stdout: %s", stdout.String())
		}
	})

	t.Run("usage and validation errors", func(t *testing.T) {
		cases := [][]string{
			{"extrude"}, // missing -o
			{"extrude", "extra.glb", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-o", filepath.Join(dir, "bad.obj")},
			{"extrude", "-preset", "nonexistent", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-points", "0,0;1,0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-depth", "0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-bevel", "-0.1", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-scale", "0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-axis", "x", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-color", "xyz", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-emissive", "xyz", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-metallic", "2.0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-roughness", "-0.5", "-o", filepath.Join(dir, "a.glb")},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := Run(args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
			}
		}
	})
}
