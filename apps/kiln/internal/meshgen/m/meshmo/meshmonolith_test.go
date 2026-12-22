package meshmo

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

func TestMeshMonolithAllPresetsAndValidity(t *testing.T) {
	presets := []string{"alien", "precursor", "stonehenge", "brutalist", "eldritch", "portal"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mmnlBuildMonolith(mmnlOptions{
				Preset:   preset,
				Scale:    1.0,
				Height:   6.0,
				Floating: false,
				Glow:     true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mmnlBuildMonolith(%s) error: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 4 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: not grounded on y=0, minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("preset %s: non-positive maxY=%v", preset, rep.BoundsMax[1])
			}

			// Verify mesh positions, normals, UVs, and indices on every part.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mmnlIsFinite(float64(pos.X)) || !mmnlIsFinite(float64(pos.Y)) || !mmnlIsFinite(float64(pos.Z)) {
							t.Fatalf("preset %s part %s vert %d: non-finite position %v", preset, p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s normal %d: non-unit length %v", preset, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s: index %d out of range %d", preset, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshMonolithFlagsAndColors(t *testing.T) {
	colors := []string{"obsidian", "granite", "sandstone", "basalt", "titanium"}
	for _, c := range colors {
		_, rep, err := mmnlBuildMonolith(mmnlOptions{
			Preset: "alien",
			Scale:  1.0,
			Height: 5.0,
			Glow:   true,
			Color:  c,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
		if rep.Color != c {
			t.Fatalf("got color %q, want %q", rep.Color, c)
		}
	}

	// -glow=false omits the emissive submesh.
	_, repNoGlow, err := mmnlBuildMonolith(mmnlOptions{
		Preset: "eldritch",
		Scale:  1.0,
		Height: 6.0,
		Glow:   false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("glow=false failed: %v", err)
	}
	if repNoGlow.Submeshes != 3 {
		t.Fatalf("glow=false expected 3 submeshes, got %d (%v)", repNoGlow.Submeshes, repNoGlow.Materials)
	}
	for _, m := range repNoGlow.Materials {
		if m == "monolith_glow" {
			t.Fatalf("glow=false should not emit monolith_glow material")
		}
	}

	// -floating=true alters geometry (extra levitating shards / lift).
	_, repGrounded, err := mmnlBuildMonolith(mmnlOptions{
		Preset:   "alien",
		Scale:    1.0,
		Height:   6.0,
		Floating: false,
		Glow:     true,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("grounded alien failed: %v", err)
	}
	_, repFloating, err := mmnlBuildMonolith(mmnlOptions{
		Preset:   "alien",
		Scale:    1.0,
		Height:   6.0,
		Floating: true,
		Glow:     true,
		Seed:     5,
	})
	if err != nil {
		t.Fatalf("floating alien failed: %v", err)
	}
	if repFloating.Vertices <= repGrounded.Vertices {
		t.Fatalf("expected floating=true to add orbiting/split geometry: grounded=%d floating=%d", repGrounded.Vertices, repFloating.Vertices)
	}

	// -scale scales bounding box proportionally while staying grounded on y=0.
	_, repScaled, err := mmnlBuildMonolith(mmnlOptions{
		Preset: "brutalist",
		Scale:  2.0,
		Height: 6.0,
		Glow:   true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scaled brutalist failed: %v", err)
	}
	_, repUnscaled, err := mmnlBuildMonolith(mmnlOptions{
		Preset: "brutalist",
		Scale:  1.0,
		Height: 6.0,
		Glow:   true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("unscaled brutalist failed: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnscaled.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 did not double maxY: unscaled=%v scaled=%v", repUnscaled.BoundsMax[1], repScaled.BoundsMax[1])
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled monolith not grounded on y=0: minY=%v", repScaled.BoundsMin[1])
	}
}

func TestMeshMonolithDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mmnlOptions{
		Preset:   "eldritch",
		Scale:    1.2,
		Height:   7.0,
		Floating: true,
		Glow:     true,
		Color:    "obsidian",
		Seed:     42,
	}
	if _, err := mmnlWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmnlWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mmnlWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced non-identical GLBs")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLBs")
	}
}

func TestMeshMonolithCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "precursor.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "monolith",
		"-preset", "precursor",
		"-height", "8.0",
		"-scale", "1.25",
		"-floating",
		"-glow",
		"-color", "titanium",
		"-seed", "17",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmonolith precursor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmnlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "precursor" || doc.Color != "titanium" || !doc.Floating || !doc.Glow ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text CLI run for stonehenge preset.
	outPlain := filepath.Join(dir, "stonehenge.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "monolith",
		"-preset", "stonehenge",
		"-height", "5.5",
		"-glow=false",
		"-color", "granite",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmonolith stonehenge exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=stonehenge") || !strings.Contains(stdout.String(), "color=granite") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMonolithCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "monolith"},
		{"gen", "mesh", "monolith", "extra.glb", "-out", outPath},
		{"gen", "mesh", "monolith", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "monolith", "-color", "marble", "-out", outPath},
		{"gen", "mesh", "monolith", "-height", "0", "-out", outPath},
		{"gen", "mesh", "monolith", "-height", "-3", "-out", outPath},
		{"gen", "mesh", "monolith", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "monolith", "-scale", "-1", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
