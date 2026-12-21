package cmdsc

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

func TestScrewCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("preset json output", func(t *testing.T) {
		out := filepath.Join(dir, "chalice.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"screw", "-preset", "chalice", "-steps", "24", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc screwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "screw" {
			t.Errorf("unexpected result header: ok=%v cmd=%q", doc.OK, doc.Command)
		}
		if doc.Preset != "chalice" || doc.Steps != 24 || doc.Vertices == 0 || doc.Triangles == 0 {
			t.Errorf("unexpected report: %+v", doc.ScrewReport)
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

	t.Run("custom profile and options", func(t *testing.T) {
		out := filepath.Join(dir, "cylinder.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"screw",
			"-profile", "0.5,0;0.5,1",
			"-steps", "32",
			"-angle", "360",
			"-color", "#4488cc",
			"-metallic", "0.5",
			"-roughness", "0.3",
			"-o", out,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc screwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "custom" || doc.ProfilePoints != 2 {
			t.Errorf("unexpected custom report: preset=%q pts=%d", doc.Preset, doc.ProfilePoints)
		}
		if math.Abs(doc.Bounds.Min[1]) > 1e-4 || math.Abs(doc.Bounds.Max[1]-1.0) > 1e-4 {
			t.Errorf("unexpected Y bounds: [%g, %g]", doc.Bounds.Min[1], doc.Bounds.Max[1])
		}
	})

	t.Run("helical spring-coil preset", func(t *testing.T) {
		out := filepath.Join(dir, "spring.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"screw", "-preset", "spring-coil", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc screwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "spring-coil" || doc.Iterations != 4 || doc.ScrewPitch <= 0 {
			t.Errorf("unexpected spring-coil report: %+v", doc.ScrewReport)
		}
	})

	t.Run("former meshscrew presets, scale and reversed sweep", func(t *testing.T) {
		out := filepath.Join(dir, "bolt.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"screw", "-preset", "bolt-thread", "-axis", "z", "-angle", "-360", "-scale", "1.5", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc screwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "bolt-thread" || doc.Iterations != 5 || math.Abs(doc.ScrewPitch-0.12) > 1e-12 || doc.Scale != 1.5 || doc.AngleDeg != -360 || doc.Axis != "z" {
			t.Errorf("unexpected bolt-thread report: %+v", doc.ScrewReport)
		}

		stdout.Reset()
		code = Run([]string{"screw", "-profile", "0.5:0,0.2:0.5,0.4:1.0", "-steps", "200", "-o", filepath.Join(dir, "colon.glb"), "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("r:y profile exit %d, stderr=%s", code, stderr.String())
		}
		doc = screwResult{}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "custom" || doc.ProfilePoints != 3 || doc.Steps != 200 {
			t.Errorf("unexpected r:y profile report: %+v", doc.ScrewReport)
		}
	})

	t.Run("usage and validation errors", func(t *testing.T) {
		cases := [][]string{
			{"screw"}, // missing -o
			{"screw", "extra.glb", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-o", filepath.Join(dir, "bad.obj")},
			{"screw", "-preset", "nonexistent", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-profile", "-0.5,0;0.5,1", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-angle", "0", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-scale", "0", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-scale", "-2", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-axis", "q", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-color", "xyz", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-metallic", "2.0", "-o", filepath.Join(dir, "a.glb")},
			{"screw", "-roughness", "-0.5", "-o", filepath.Join(dir, "a.glb")},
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
