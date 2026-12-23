package mesho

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

func TestMeshOutpostAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"scifi", "military", "arctic"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := moutpBuild(moutpOptions{
				Style:  style,
				Width:  6.0,
				Depth:  4.5,
				Height: 3.2,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("moutpBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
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
					if !moutpIsFinite(float64(p.X)) || !moutpIsFinite(float64(p.Y)) || !moutpIsFinite(float64(p.Z)) {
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
					if !moutpIsFinite(float64(uv.X)) || !moutpIsFinite(float64(uv.Y)) {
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

func TestMeshOutpostDimensions(t *testing.T) {
	_, smallRep, err := moutpBuild(moutpOptions{
		Style:  "arctic",
		Width:  4.5,
		Depth:  3.5,
		Height: 2.6,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("small build: %v", err)
	}
	_, largeRep, err := moutpBuild(moutpOptions{
		Style:  "arctic",
		Width:  9.0,
		Depth:  7.0,
		Height: 4.5,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX {
		t.Fatalf("expected larger width to increase X span: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1] {
		t.Fatalf("expected larger height to increase Y max: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshOutpostDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := moutpOptions{
		Style:  "military",
		Width:  6.5,
		Depth:  5.0,
		Height: 3.4,
		Seed:   12345,
	}
	if _, err := moutpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := moutpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB output across runs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshOutpostCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "outpost",
		"-style", "scifi",
		"-width", "6.2",
		"-depth", "4.6",
		"-height", "3.3",
		"-seed", "9",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh outpost scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc moutpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for military and arctic.
	for _, st := range []string{"military", "arctic"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "outpost",
			"-style", st,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh outpost %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+st) {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshOutpostCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "outpost"},
		{"gen", "mesh", "outpost", "-o", outPath, "extra"},
		{"gen", "mesh", "outpost", "-o", outPath, "-style", "unknown"},
		{"gen", "mesh", "outpost", "-o", outPath, "-width", "0"},
		{"gen", "mesh", "outpost", "-o", outPath, "-depth", "-2"},
		{"gen", "mesh", "outpost", "-o", outPath, "-height", "0"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
