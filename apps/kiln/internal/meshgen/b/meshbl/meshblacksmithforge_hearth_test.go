package meshbl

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

func TestMeshForgeHearthStylesAndMeshValidity(t *testing.T) {
	styles := []string{"medieval", "dwarven", "portable"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mfghtBuildForgeHearth(mfghtOptions{
				Style:   style,
				Width:   1.8,
				Depth:   1.2,
				Height:  2.8,
				Lit:     true,
				Bellows: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mfghtBuildForgeHearth(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 7 {
				t.Fatalf("expected at least 7 distinct PBR material submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true when lit=true for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y=0 for %s, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 2.5 {
				t.Fatalf("expected chimney height >= 2.5m for %s, got %v", style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh buffers in %s part %s", style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("mismatched attribute counts in %s part %s", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s part %s", i, style, part.Material.Name)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s part %s: len=%v", i, style, part.Material.Name, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d in %s part %s", i, style, part.Material.Name)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range (%d >= %d) in %s part %s", i, idx, len(m.Positions), style, part.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshForgeHearthVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical seed and options yield byte-identical GLB output.
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mfghtOptions{
		Style:   "medieval",
		Width:   2.0,
		Depth:   1.3,
		Height:  3.0,
		Lit:     true,
		Bellows: true,
		Seed:    77,
	}
	repA, err := mfghtWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mfghtWriteGLB A: %v", err)
	}
	repB, err := mfghtWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mfghtWriteGLB B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	// -lit=false disables emissive materials across all styles.
	for _, style := range []string{"medieval", "dwarven", "portable"} {
		_, repUnlit, err := mfghtBuildForgeHearth(mfghtOptions{
			Style:   style,
			Width:   1.8,
			Depth:   1.2,
			Height:  2.8,
			Lit:     false,
			Bellows: true,
			Seed:    5,
		})
		if err != nil {
			t.Fatalf("unlit %s build: %v", style, err)
		}
		if repUnlit.HasEmissive {
			t.Fatalf("expected HasEmissive=false when lit=false for %s", style)
		}
	}

	// -bellows=false reduces geometry compared to -bellows=true for every style.
	for _, style := range []string{"medieval", "dwarven", "portable"} {
		_, repWith, err := mfghtBuildForgeHearth(mfghtOptions{
			Style:   style,
			Width:   1.8,
			Depth:   1.2,
			Height:  2.8,
			Lit:     true,
			Bellows: true,
			Seed:    9,
		})
		if err != nil {
			t.Fatalf("with-bellows %s build: %v", style, err)
		}
		_, repWithout, err := mfghtBuildForgeHearth(mfghtOptions{
			Style:   style,
			Width:   1.8,
			Depth:   1.2,
			Height:  2.8,
			Lit:     true,
			Bellows: false,
			Seed:    9,
		})
		if err != nil {
			t.Fatalf("without-bellows %s build: %v", style, err)
		}
		if repWithout.Triangles >= repWith.Triangles {
			t.Fatalf("expected fewer triangles without bellows for %s (%d >= %d)", style, repWithout.Triangles, repWith.Triangles)
		}
		if math.Abs(repWithout.BoundsMin[1]) > 1e-4 {
			t.Fatalf("expected grounded BoundsMin.Y=0 without bellows for %s, got %v", style, repWithout.BoundsMin)
		}
	}

	// Taller -height increases vertical bounds while staying grounded on y = 0.
	_, repShort, err := mfghtBuildForgeHearth(mfghtOptions{
		Style:   "dwarven",
		Width:   1.8,
		Depth:   1.2,
		Height:  2.2,
		Lit:     true,
		Bellows: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("short dwarven build: %v", err)
	}
	_, repTall, err := mfghtBuildForgeHearth(mfghtOptions{
		Style:   "dwarven",
		Width:   1.8,
		Depth:   1.2,
		Height:  4.2,
		Lit:     true,
		Bellows: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("tall dwarven build: %v", err)
	}
	if repTall.BoundsMax[1] <= repShort.BoundsMax[1]+1.5 {
		t.Fatalf("expected taller forge bounds: tall=%.3f short=%.3f", repTall.BoundsMax[1], repShort.BoundsMax[1])
	}
	if math.Abs(repTall.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded tall BoundsMin.Y=0, got %v", repTall.BoundsMin)
	}
}

func TestMeshForgeHearthCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "blacksmithforge",
		"-style", "stone-arch",
		"-width", "1.9",
		"-depth", "1.25",
		"-height", "2.9",
		"-lit=true",
		"-bellows=true",
		"-seed", "12",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh blacksmithforge stone-arch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfghtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Style != "medieval" || !doc.Lit || !doc.Bellows ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMedieval)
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

	// Plain text run for portable style without bellows.
	outPortable := filepath.Join(dir, "portable.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "blacksmithforge",
		"-style", "portable",
		"-bellows=false",
		"-lit=false",
		"-o", outPortable,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh blacksmithforge portable exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPortable) ||
		!strings.Contains(stdout.String(), "style=portable") ||
		!strings.Contains(stdout.String(), "bellows=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshForgeHearthCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch"},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "extra.glb", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "portable", "-tools=false", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "vaulted-smelter", "-material", "brick", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "-width", "0", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "-width", "12", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "blacksmithforge", "-style", "stone-arch", "-height", "20", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
