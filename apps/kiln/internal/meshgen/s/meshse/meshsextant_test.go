package meshse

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

func TestMeshSextantPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name           string
		expectedFinish string
		minSubmeshes   int
	}{
		{"brass", "brass", 7},
		{"octant", "ebony", 7},
		{"cased", "brass", 8},
		{"stand", "brass", 8},
		{"steampunk", "aged", 7},
		{"modern", "black", 8},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := msxtBuild(msxtOptions{
				Preset: tc.name,
				Scale:  1.0,
				Angle:  25.0,
				Shades: true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("msxtBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset mismatch: got %q, want %q", rep.Preset, tc.name)
			}
			if rep.Finish != tc.expectedFinish {
				t.Fatalf("finish mismatch: got %q, want %q", rep.Finish, tc.expectedFinish)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("expected at least %d submeshes, got %d (%v)", tc.minSubmeshes, rep.Submeshes, rep.Materials)
			}
			// Must be grounded cleanly on y = 0.
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected minY == 0, got %v (bounds min=%v max=%v)", rep.BoundsMin[1], rep.BoundsMin, rep.BoundsMax)
			}
			if rep.BoundsMax[1] <= 0.04 {
				t.Fatalf("expected positive height, got maxY=%v", rep.BoundsMax[1])
			}

			// Validate every part's buffers, indices, and unit normals.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("part %s has 0 vertices", p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !msxtIsFinite(float64(pos.X)) || !msxtIsFinite(float64(pos.Y)) || !msxtIsFinite(float64(pos.Z)) {
							t.Fatalf("part %s vertex %d non-finite position: %+v", p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !msxtIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: len=%v (%+v)", p.Material.Name, i, l, n)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range: %d >= %d", p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSextantFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := msxtOptions{
		Preset: "steampunk",
		Scale:  1.25,
		Angle:  42.5,
		Shades: true,
		Finish: "gold",
		Seed:   99,
	}
	if _, err := msxtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := msxtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write det_b: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}

	// Shades=false removes the red/green glass shade submeshes.
	_, repWithShades, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 1, Angle: 25, Shades: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with shades: %v", err)
	}
	_, repNoShades, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 1, Angle: 25, Shades: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without shades: %v", err)
	}
	if repNoShades.Submeshes >= repWithShades.Submeshes || repNoShades.Triangles >= repWithShades.Triangles {
		t.Fatalf("expected -shades=false to reduce submeshes and triangles: with=(%d,%d) without=(%d,%d)",
			repWithShades.Submeshes, repWithShades.Triangles, repNoShades.Submeshes, repNoShades.Triangles)
	}

	// Scale doubles bounding box dimensions while staying grounded at y=0.
	_, repScale2, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 2.0, Angle: 25, Shades: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(repScale2.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded: minY=%v", repScale2.BoundsMin[1])
	}
	if math.Abs(repScale2.BoundsMax[1]-repWithShades.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("scale=2 height mismatch: got %v, want %v", repScale2.BoundsMax[1], repWithShades.BoundsMax[1]*2.0)
	}

	// All finishes succeed.
	for _, fin := range []string{"brass", "aged", "ebony", "black", "gold"} {
		_, repFin, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 1, Angle: 15, Shades: true, Finish: fin, Seed: 3})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if repFin.Finish != fin {
			t.Fatalf("finish mismatch: got %q, want %q", repFin.Finish, fin)
		}
	}

	// Index arm angle changes geometry bounds/positions.
	b0, _, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 1, Angle: 0, Shades: false, Seed: 1})
	if err != nil {
		t.Fatalf("angle 0: %v", err)
	}
	b60, _, err := msxtBuild(msxtOptions{Preset: "brass", Scale: 1, Angle: 60, Shades: false, Seed: 1})
	if err != nil {
		t.Fatalf("angle 60: %v", err)
	}
	if b0.Drawables[0].Parts[0].Mesh.Positions[len(b0.Drawables[0].Parts[0].Mesh.Positions)-1] ==
		b60.Drawables[0].Parts[0].Mesh.Positions[len(b60.Drawables[0].Parts[0].Mesh.Positions)-1] {
		// Compare mirror positions instead (index mirror rotates with angle).
		if b0.Drawables[0].Parts[2].Mesh.Positions[0] == b60.Drawables[0].Parts[2].Mesh.Positions[0] {
			t.Fatalf("expected -angle 0 vs 60 to move index arm/mirror vertices")
		}
	}
}

func TestMeshSextantCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCased := filepath.Join(dir, "cased.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sextant",
		"-preset", "cased",
		"-scale", "1.5",
		"-angle", "37.5",
		"-shades=true",
		"-finish", "gold",
		"-seed", "42",
		"-json",
		"-out", outCased,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsextant cased exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msxtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCased ||
		doc.Preset != "cased" || doc.Finish != "gold" || doc.Angle != 37.5 ||
		!doc.Shades || doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outCased)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for stand preset.
	outStand := filepath.Join(dir, "stand.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sextant",
		"-preset", "stand",
		"-angle", "12",
		"-shades=false",
		"-out", outStand,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsextant stand exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStand) ||
		!strings.Contains(stdout.String(), "preset=stand") ||
		!strings.Contains(stdout.String(), "shades=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSextantCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sextant"},
		{"gen", "mesh", "sextant", "extra.glb", "-out", outPath},
		{"gen", "mesh", "sextant", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "sextant", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "sextant", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "sextant", "-angle", "-1", "-out", outPath},
		{"gen", "mesh", "sextant", "-angle", "61", "-out", outPath},
		{"gen", "mesh", "sextant", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
