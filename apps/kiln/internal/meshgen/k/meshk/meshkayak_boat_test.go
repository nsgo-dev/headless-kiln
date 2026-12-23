package meshk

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

func TestMeshKayakPresetAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"touring", "whitewater", "fishing"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mkykbBuild(mkykbOptions{
				Style:  style,
				Paddle: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mkykbBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 7 {
				t.Fatalf("expected at least 7 submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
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
					if !mkykbIsFinite(float64(p.X)) || !mkykbIsFinite(float64(p.Y)) || !mkykbIsFinite(float64(p.Z)) {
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
					if !mkykbIsFinite(float64(uv.X)) || !mkykbIsFinite(float64(uv.Y)) {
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

func TestMeshKayakPresetPaddleToggleAndCustomDimensions(t *testing.T) {
	for _, style := range []string{"touring", "whitewater", "fishing"} {
		t.Run(style, func(t *testing.T) {
			_, withPaddle, err := mkykbBuild(mkykbOptions{
				Style:  style,
				Width:  0.75,
				Depth:  3.90,
				Height: 0.42,
				Paddle: true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("with-paddle build: %v", err)
			}
			if withPaddle.Width != 0.75 || withPaddle.Depth != 3.90 || withPaddle.Height != 0.42 {
				t.Fatalf("custom dimensions not reflected in report: %+v", withPaddle)
			}

			_, noPaddle, err := mkykbBuild(mkykbOptions{
				Style:  style,
				Width:  0.75,
				Depth:  3.90,
				Height: 0.42,
				Paddle: false,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("no-paddle build: %v", err)
			}
			if noPaddle.Triangles >= withPaddle.Triangles {
				t.Fatalf("expected no-paddle tris (%d) < with-paddle tris (%d)", noPaddle.Triangles, withPaddle.Triangles)
			}
			if noPaddle.Submeshes >= withPaddle.Submeshes {
				t.Fatalf("expected no-paddle submeshes (%d) < with-paddle submeshes (%d)", noPaddle.Submeshes, withPaddle.Submeshes)
			}
		})
	}
}

func TestMeshKayakPresetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mkykbOptions{
		Style:  "fishing",
		Width:  0.90,
		Depth:  3.70,
		Height: 0.42,
		Paddle: true,
		Seed:   12345,
	}
	if _, err := mkykbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mkykbWriteGLB(outB, opts); err != nil {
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

func TestMeshKayakPresetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTouring := filepath.Join(dir, "touring_kayak.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "kayak",
		"-preset", "sea-touring",
		"-width", "0.64",
		"-length", "4.90",
		"-hull-depth", "0.39",
		"-seed", "99",
		"-json",
		"-o", outTouring,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayak touring exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mkykbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTouring ||
		doc.Style != "touring" || !doc.Paddle || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded kayak, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTouring)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 7 {
		t.Fatalf("expected multi-material kayak GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for whitewater style with -paddle=false.
	outWW := filepath.Join(dir, "whitewater_kayak.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kayak",
		"-preset", "playboat",
		"-paddle=false",
		"-o", outWW,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayak whitewater exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWW) ||
		!strings.Contains(stdout.String(), "preset=playboat") ||
		!strings.Contains(stdout.String(), "paddle=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshKayakPresetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "kayak", "-preset", "sea-touring"}},
		{"extra positional arg", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "kayak", "-preset", "catamaran", "-o", out}},
		{"width zero", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-width", "0", "-o", out}},
		{"width too small", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-width", "0.2", "-o", out}},
		{"width too large", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-width", "3.0", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-length", "0.8", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-length", "12.0", "-o", out}},
		{"height too small", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-hull-depth", "0.1", "-o", out}},
		{"height too large", []string{"gen", "mesh", "kayak", "-preset", "sea-touring", "-hull-depth", "2.0", "-o", out}},
		{"kayak-only flag", []string{"gen", "mesh", "kayak", "-preset", "playboat", "-cockpits", "2", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stdout=%s stderr=%s)", ExitUsage, tc.name, code, stdout.String(), stderr.String())
			}
		})
	}
}
