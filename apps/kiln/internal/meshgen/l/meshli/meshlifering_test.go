package meshli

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

func TestMeshLifeRingPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantMinMats  int
		wantDefColor string
		wantDefPost  bool
	}{
		{"ring", 4, "orange", false},
		{"cabinet", 5, "orange", true},
		{"post", 5, "orange", true},
		{"vintage", 4, "vintage", false},
		{"pool", 5, "white", true},
		{"shiprail", 5, "orange", false},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mlfrBuild(mlfrOptions{
				Preset: tc.name,
				Scale:  1.0,
				Rope:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mlfrBuild(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset=%q, want %q", rep.Preset, tc.name)
			}
			if rep.Color != tc.wantDefColor {
				t.Fatalf("color=%q, want %q", rep.Color, tc.wantDefColor)
			}
			if rep.Post != tc.wantDefPost {
				t.Fatalf("post=%t, want %t", rep.Post, tc.wantDefPost)
			}
			if rep.Submeshes < tc.wantMinMats {
				t.Fatalf("submeshes=%d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinMats, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every part's positions, normals, UVs, and triangle indices.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("empty part %q", part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in %q: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("indices not multiple of 3 in %q: %d", part.Material.Name, len(m.Indices))
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("non-finite position at %d in %q: %v", i, part.Material.Name, v)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal at %d in %q: %v (len=%v)", i, part.Material.Name, n, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("non-finite UV at %d in %q: %v", i, part.Material.Name, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("index %d out of range [0,%d) at %d in %q", idx, nVerts, i, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshLifeRingFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options produce identical GLB bytes.
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	opts := mlfrOptions{Preset: "shiprail", Scale: 1.25, Rope: true, Post: true, PostSet: true, Color: "red", Seed: 99}
	if _, err := mlfrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mlfrWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected identical GLB bytes for identical options")
	}

	// Scale doubles bounding box height.
	_, rep1, err := mlfrBuild(mlfrOptions{Preset: "ring", Scale: 1.0, Rope: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mlfrBuild(mlfrOptions{Preset: "ring", Scale: 2.0, Rope: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x scale height: h1=%.4f h2=%.4f", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}

	// -rope=false removes lifering_rope submesh and reduces vertex count.
	_, repNoRope, err := mlfrBuild(mlfrOptions{Preset: "ring", Scale: 1.0, Rope: false, Seed: 1})
	if err != nil {
		t.Fatalf("no rope: %v", err)
	}
	if repNoRope.Vertices >= rep1.Vertices {
		t.Fatalf("expected fewer vertices with -rope=false: with=%d without=%d", rep1.Vertices, repNoRope.Vertices)
	}
	for _, m := range repNoRope.Materials {
		if m == "lifering_rope" {
			t.Fatalf("did not expect lifering_rope material when -rope=false")
		}
	}

	// -post=true adds pier mounting post to ring preset and increases height.
	_, repPost, err := mlfrBuild(mlfrOptions{Preset: "ring", Scale: 1.0, Rope: true, Post: true, PostSet: true, Seed: 1})
	if err != nil {
		t.Fatalf("ring with post: %v", err)
	}
	if repPost.BoundsMax[1] <= rep1.BoundsMax[1]+0.5 {
		t.Fatalf("expected taller bounds with -post=true: without=%.3f with=%.3f", rep1.BoundsMax[1], repPost.BoundsMax[1])
	}

	// All color schemes build cleanly.
	for _, c := range []string{"orange", "red", "white", "yellow", "vintage"} {
		_, repC, err := mlfrBuild(mlfrOptions{Preset: "cabinet", Scale: 1.0, Rope: true, Color: c, Seed: 3})
		if err != nil {
			t.Fatalf("color %q: %v", c, err)
		}
		if repC.Color != c {
			t.Fatalf("color=%q, want %q", repC.Color, c)
		}
	}
}

func TestMeshLifeRingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCab := filepath.Join(dir, "cabinet.glb")

	// JSON run for waterfront pier cabinet preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lifering",
		"-preset", "cabinet",
		"-scale", "1.1",
		"-rope=true",
		"-post=true",
		"-color", "orange",
		"-seed", "7",
		"-json",
		"-out", outCab,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlifering cabinet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlfrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCab ||
		doc.Preset != "cabinet" || doc.Color != "orange" || !doc.Rope || !doc.Post ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded cabinet, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCab)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for poolside rescue station.
	outPool := filepath.Join(dir, "pool.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "lifering",
		"-preset", "pool",
		"-out", outPool,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlifering pool exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPool) ||
		!strings.Contains(stdout.String(), "preset=pool") ||
		!strings.Contains(stdout.String(), "color=white") ||
		!strings.Contains(stdout.String(), "post=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLifeRingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lifering"},
		{"gen", "mesh", "lifering", "extra.glb", "-out", outPath},
		{"gen", "mesh", "lifering", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "lifering", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "lifering", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "lifering", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
