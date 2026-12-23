package meshcy

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCyberDeskAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name            string
		defaultMonitors int
		expectHolo      bool
	}{
		{name: "hacker", defaultMonitors: 4, expectHolo: false},
		{name: "security", defaultMonitors: 6, expectHolo: false},
		{name: "netrunner", defaultMonitors: 3, expectHolo: true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cyberdesk",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh cyberdesk %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcdkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Monitors != tc.defaultMonitors {
				t.Fatalf("monitors=%d, want %d", doc.Monitors, tc.defaultMonitors)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected valid multi-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected workstation height > 1.0m, got boundsMax=%v", doc.BoundsMax)
			}
			if tc.expectHolo && !slices.Contains(doc.Materials, "cyberdesk_holo_glass") {
				t.Fatalf("expected %s to include cyberdesk_holo_glass material, got %v", tc.name, doc.Materials)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshCyberDeskFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify deterministic byte-identical GLB output for identical flags and seed.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "cyberdesk",
			"-style", "hacker",
			"-width", "2.20",
			"-depth", "0.95",
			"-height", "0.80",
			"-monitors", "5",
			"-accent", "#ff44cc",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s exit %d: stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=hacker") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}

	// Verify -glow=false removes rgbStrip material and -cables=false reduces cable geometry.
	runJSON := func(args ...string) mcdkResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		full := append([]string{"gen", "mesh", "cyberdesk", "-json"}, args...)
		if code := Run(full, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("args %v failed (exit %d): stderr=%s", args, code, stderr.String())
		}
		var doc mcdkResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc
	}

	withAll := runJSON("-style", "security", "-glow=true", "-cables=true", "-o", filepath.Join(dir, "all.glb"))
	noGlow := runJSON("-style", "security", "-glow=false", "-cables=false", "-o", filepath.Join(dir, "noglow.glb"))
	if !slices.Contains(withAll.Materials, "cyberdesk_rgb_strip") {
		t.Fatalf("expected cyberdesk_rgb_strip when -glow=true, got %v", withAll.Materials)
	}
	if slices.Contains(noGlow.Materials, "cyberdesk_rgb_strip") {
		t.Fatalf("did not expect cyberdesk_rgb_strip when -glow=false, got %v", noGlow.Materials)
	}
	if noGlow.Triangles >= withAll.Triangles {
		t.Fatalf("expected fewer triangles without glow/cables: got %d vs %d", noGlow.Triangles, withAll.Triangles)
	}
}

func TestMeshCyberDeskNormalsAndUVs(t *testing.T) {
	for _, style := range []string{"hacker", "security", "netrunner"} {
		built, rep, err := mcdkBuild(mcdkOptions{
			Style:  style,
			Width:  mcdkDefaultWidth,
			Depth:  mcdkDefaultDepth,
			Height: mcdkDefaultHeight,
			Glow:   true,
			Cables: true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mcdkBuild(%s): %v", style, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("mcdkBuild(%s): empty geometry", style)
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d norm=%d uv=%d",
						style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s/%s: invalid normal at %d: %v (len=%v)", style, part.Material.Name, i, n, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
						t.Fatalf("%s/%s: NaN UV at %d", style, part.Material.Name, i)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, idx, len(m.Positions))
					}
				}
			}
		}
	}
}

func TestMeshCyberDeskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cyberdesk"},
		{"gen", "mesh", "cyberdesk", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-height", "0.3", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-monitors", "-1", "-o", outPath},
		{"gen", "mesh", "cyberdesk", "-monitors", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex accent fails during build (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cyberdesk", "-accent", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad accent: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
