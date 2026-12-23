package meshcan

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

func TestMeshCanoeWildernessAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"birchbark", "cedar", "aluminum"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mcncrBuild(mcncrOptions{
				Style:   style,
				Width:   0.90,
				Depth:   4.80,
				Height:  0.58,
				Paddles: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mcncrBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 7 {
				t.Fatalf("expected at least 7 submeshes for %s with paddles, got %d (%v)", style, rep.Submeshes, rep.Materials)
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
					if !mcncrIsFinite(float64(p.X)) || !mcncrIsFinite(float64(p.Y)) || !mcncrIsFinite(float64(p.Z)) {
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
					if !mcncrIsFinite(float64(uv.X)) || !mcncrIsFinite(float64(uv.Y)) {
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

func TestMeshCanoeWildernessPaddlesToggleAndCustomDimensions(t *testing.T) {
	for _, style := range []string{"birchbark", "cedar", "aluminum"} {
		t.Run(style, func(t *testing.T) {
			_, withPaddles, err := mcncrBuild(mcncrOptions{
				Style:   style,
				Width:   1.10,
				Depth:   5.40,
				Height:  0.65,
				Paddles: true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("with-paddles build: %v", err)
			}

			_, noPaddles, err := mcncrBuild(mcncrOptions{
				Style:   style,
				Width:   1.10,
				Depth:   5.40,
				Height:  0.65,
				Paddles: false,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("no-paddles build: %v", err)
			}

			if noPaddles.Triangles >= withPaddles.Triangles {
				t.Fatalf("expected no-paddles tris (%d) < with-paddles tris (%d)", noPaddles.Triangles, withPaddles.Triangles)
			}
			if noPaddles.Submeshes >= withPaddles.Submeshes {
				t.Fatalf("expected no-paddles submeshes (%d) < with-paddles submeshes (%d)", noPaddles.Submeshes, withPaddles.Submeshes)
			}

			spanX := noPaddles.BoundsMax[0] - noPaddles.BoundsMin[0]
			spanZ := noPaddles.BoundsMax[2] - noPaddles.BoundsMin[2]
			if spanX < 1.0 || spanX > 1.35 {
				t.Fatalf("unexpected beam span X=%v for width=1.10", spanX)
			}
			if spanZ < 5.2 || spanZ > 5.7 {
				t.Fatalf("unexpected length span Z=%v for depth=5.40", spanZ)
			}
		})
	}
}

func TestMeshCanoeWildernessDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcncrOptions{
		Style:   "birchbark",
		Width:   0.95,
		Depth:   5.00,
		Height:  0.62,
		Paddles: true,
		Seed:    12345,
	}
	if _, err := mcncrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcncrWriteGLB(outB, opts); err != nil {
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

func TestMeshCanoeWildernessCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCedar := filepath.Join(dir, "cedar_canoe.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "canoe",
		"-preset", "wilderness-cedar",
		"-beam", "0.92",
		"-length", "5.10",
		"-hull-depth", "0.60",
		"-seed", "99",
		"-json",
		"-o", outCedar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh canoe -preset wilderness-cedar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcncrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCedar ||
		doc.Style != "cedar" || !doc.Paddles || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCedar)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 7 {
		t.Fatalf("expected multi-material canoe GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for the wilderness aluminum canoe with -paddles 0.
	outAluminum := filepath.Join(dir, "aluminum_canoe.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "canoe",
		"-preset", "wilderness-aluminum",
		"-paddles", "0",
		"-o", outAluminum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh canoe -preset wilderness-aluminum exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAluminum) ||
		!strings.Contains(stdout.String(), "preset=wilderness-aluminum") ||
		!strings.Contains(stdout.String(), "paddles=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCanoeWildernessCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark"}},
		{"extra positional arg", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-o", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "canoe", "-preset", "wilderness-fiberglass", "-o", out}},
		{"beam too small", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-beam", "0.2", "-o", out}},
		{"beam too large", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-beam", "3.0", "-o", out}},
		{"length too small", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-length", "1.0", "-o", out}},
		{"length too large", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-length", "12.0", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-hull-depth", "0.1", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-hull-depth", "2.5", "-o", out}},
		{"one paddle", []string{"gen", "mesh", "canoe", "-preset", "wilderness-birchbark", "-paddles", "1", "-o", out}},
		{"canoe-only flag", []string{"gen", "mesh", "canoe", "-preset", "wilderness-cedar", "-rocker", "0.1", "-o", out}},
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
