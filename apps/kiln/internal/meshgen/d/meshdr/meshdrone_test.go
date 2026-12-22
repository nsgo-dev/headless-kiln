package meshdr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshDroneCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshfiretruck.DroneStyleNames() {
		t.Run(style, func(t *testing.T) {
			out := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "drone",
				"-style", style,
				"-o", out,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("exit=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
			}

			var doc mdrnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			for axis := range 3 {
				mid := (doc.Bounds.Min[axis] + doc.Bounds.Max[axis]) * 0.5
				if math.Abs(mid) > 1e-4 {
					t.Fatalf("not centered on axis %d: bounds=%+v", axis, doc.Bounds)
				}
			}
			if !doc.Glow || doc.Rotors == 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("expected glow+rotors+UVs+tangents, got %+v", doc)
			}

			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			gdoc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(gdoc.Meshes) == 0 {
				t.Fatalf("expected glTF meshes in %s", out)
			}
		})
	}
}

func TestMeshDroneCLIRotorGlowAndColorFlags(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "drone",
		"-style", "combat",
		"-span", "1.1",
		"-rotor-angle", "45",
		"-glow=false",
		"-hull-color", "#2b3036",
		"-trim-color", "#14171a",
		"-glow-color", "#ff5500",
		"-seed", "9",
		"-o", out,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated combat drone") || !strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
}

func TestMeshDroneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing-output", []string{"gen", "mesh", "drone"}},
		{"bad-ext", []string{"gen", "mesh", "drone", "-o", filepath.Join(dir, "bad.obj")}},
		{"positional-arg", []string{"gen", "mesh", "drone", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad-style", []string{"gen", "mesh", "drone", "-style", "invalid", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive-span", []string{"gen", "mesh", "drone", "-span", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad-hull-color", []string{"gen", "mesh", "drone", "-hull-color", "nope", "-o", filepath.Join(dir, "a.glb")}},
		{"bad-trim-color", []string{"gen", "mesh", "drone", "-trim-color", "#1234", "-o", filepath.Join(dir, "a.glb")}},
		{"bad-glow-color", []string{"gen", "mesh", "drone", "-glow-color", "#zzzzzz", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("exit=%d want ExitUsage (%d); stderr=%q stdout=%q", code, ExitUsage, stderr.String(), stdout.String())
			}
			var env clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("expected valid JSON error envelope: %v\nraw: %s", err, stdout.String())
			}
			if env.OK || env.Error == "" {
				t.Fatalf("expected ok=false with error message, got %+v", env)
			}
		})
	}
}
