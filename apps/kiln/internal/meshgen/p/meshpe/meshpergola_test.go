package meshpe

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

func TestMeshPergolaAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"garden", "wisteria", "modern"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mprglBuild(mprglOptions{
				Style:  style,
				Width:  3.8,
				Depth:  3.2,
				Height: 2.8,
				Vines:  true,
				Lights: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mprglBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("expected at least 5 submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %s has invalid buffer sizes: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %s attribute count mismatch: pos=%d norm=%d uv=%d", part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mprglIsFinite(float64(p.X)) || !mprglIsFinite(float64(p.Y)) || !mprglIsFinite(float64(p.Z)) {
						t.Fatalf("part %s vertex %d non-finite: %v", part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %s normal %d not unit length: len=%v", part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if !mprglIsFinite(float64(uv.X)) || !mprglIsFinite(float64(uv.Y)) {
						t.Fatalf("part %s uv %d non-finite: %v", part.Material.Name, i, uv)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %s index %d out of range: %d >= %d", part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshPergolaVinesAndLightsToggles(t *testing.T) {
	for _, style := range []string{"garden", "wisteria", "modern"} {
		t.Run(style, func(t *testing.T) {
			_, fullRep, err := mprglBuild(mprglOptions{
				Style:  style,
				Width:  4.0,
				Depth:  3.4,
				Height: 2.9,
				Vines:  true,
				Lights: true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("full build: %v", err)
			}

			_, noVinesRep, err := mprglBuild(mprglOptions{
				Style:  style,
				Width:  4.0,
				Depth:  3.4,
				Height: 2.9,
				Vines:  false,
				Lights: true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("no-vines build: %v", err)
			}
			if noVinesRep.Triangles >= fullRep.Triangles {
				t.Fatalf("expected no-vines tris (%d) < full tris (%d)", noVinesRep.Triangles, fullRep.Triangles)
			}

			_, bareRep, err := mprglBuild(mprglOptions{
				Style:  style,
				Width:  4.0,
				Depth:  3.4,
				Height: 2.9,
				Vines:  false,
				Lights: false,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("bare build: %v", err)
			}
			if bareRep.Triangles >= noVinesRep.Triangles {
				t.Fatalf("expected bare tris (%d) < no-vines tris (%d)", bareRep.Triangles, noVinesRep.Triangles)
			}
		})
	}
}

func TestMeshPergolaDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mprglOptions{
		Style:  "wisteria",
		Width:  5.0,
		Depth:  3.6,
		Height: 3.0,
		Vines:  true,
		Lights: true,
		Seed:   12345,
	}
	if _, err := mprglWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mprglWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic byte-identical GLB output, got %d vs %d bytes", len(dataA), len(dataB))
	}
}

func TestMeshPergolaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGarden := filepath.Join(dir, "garden_pergola.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pergola",
		"-style", "garden",
		"-width", "4.2",
		"-depth", "3.4",
		"-height", "2.9",
		"-seed", "99",
		"-json",
		"-o", outGarden,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pergola garden exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprglResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGarden ||
		doc.Style != "garden" || !doc.Vines || !doc.Lights || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGarden)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material pergola GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for modern style with -vines=false.
	outModern := filepath.Join(dir, "modern_pergola.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pergola",
		"-style", "modern",
		"-vines=false",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pergola modern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) ||
		!strings.Contains(stdout.String(), "style=modern") ||
		!strings.Contains(stdout.String(), "vines=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPergolaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "pergola"}},
		{"extra positional arg", []string{"gen", "mesh", "pergola", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "pergola", "-style", "baroque", "-o", out}},
		{"width too small", []string{"gen", "mesh", "pergola", "-width", "0.5", "-o", out}},
		{"width too large", []string{"gen", "mesh", "pergola", "-width", "20", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "pergola", "-depth", "1.0", "-o", out}},
		{"height too small", []string{"gen", "mesh", "pergola", "-height", "1.2", "-o", out}},
		{"height too large", []string{"gen", "mesh", "pergola", "-height", "9.0", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
