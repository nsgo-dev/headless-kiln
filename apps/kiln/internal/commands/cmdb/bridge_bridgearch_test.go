package cmdb

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBridgeArchAllStyles(t *testing.T) {
	cases := []struct {
		style      string
		material   string
		arches     string
		lit        bool
		wantArches int
		wantMat    string
		wantSM     int
	}{
		{"stone", "", "0", false, 3, "granite", 5},
		{"steel", "rusted", "2", true, 2, "rusted", 7},
		{"timber", "vermilion", "1", true, 1, "vermilion", 7},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			args := []string{
				"gen", "mesh", "bridge",
				"-style", tc.style,
				"-arches", tc.arches,
				"-json",
				"-o", outPath,
			}
			if tc.material != "" {
				args = append(args, "-material", tc.material)
			}
			if tc.lit {
				args = append(args, "-lit")
			}

			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mbrgaCommand}, args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh bridge %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mbrgaResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Arches != tc.wantArches || doc.Material != tc.wantMat {
				t.Fatalf("style %s: got arches=%d material=%q, want arches=%d material=%q",
					tc.style, doc.Arches, doc.Material, tc.wantArches, tc.wantMat)
			}
			if doc.Lit != tc.lit || doc.HasEmissive != tc.lit {
				t.Fatalf("style %s: got lit=%t hasEmissive=%t, want %t", tc.style, doc.Lit, doc.HasEmissive, tc.lit)
			}
			if doc.Submeshes != tc.wantSM {
				t.Fatalf("style %s: got submeshes=%d, want %d", tc.style, doc.Submeshes, tc.wantSM)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.style, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.style, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 || doc.Length <= 0 || doc.Width <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s: invalid dimensions %+v", tc.style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshBridgeArchMeshValidity(t *testing.T) {
	styles := []string{"stone", "steel", "timber"}
	for _, style := range styles {
		for _, arches := range []int{1, 3} {
			built, rep, err := mbrgaBuild(mbrgaOptions{
				Style:  style,
				Arches: arches,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mbrgaBuild(%s, arches=%d): %v", style, arches, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s arches=%d: minY=%v, want 0", style, arches, rep.BoundsMin[1])
			}
			if math.Abs((rep.BoundsMin[0]+rep.BoundsMax[0])*0.5) > 1e-3 ||
				math.Abs((rep.BoundsMin[2]+rep.BoundsMax[2])*0.5) > 1e-3 {
				t.Fatalf("style %s arches=%d: not centered on XZ: min=%v max=%v", style, arches, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
							style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", style, p.Material.Name, i)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s: index %d out of range [0,%d) at %d", style, p.Material.Name, idx, nPos, i)
						}
					}
				}
			}
		}
	}
}

func TestMeshBridgeArchVariations(t *testing.T) {
	// Increasing arch span count should increase triangle count.
	_, oneSpan, err := mbrgaBuild(mbrgaOptions{Style: "stone", Arches: 1, Seed: 7})
	if err != nil {
		t.Fatalf("1-arch build: %v", err)
	}
	_, fourSpan, err := mbrgaBuild(mbrgaOptions{Style: "stone", Arches: 4, Seed: 7})
	if err != nil {
		t.Fatalf("4-arch build: %v", err)
	}
	if fourSpan.Triangles <= oneSpan.Triangles {
		t.Fatalf("expected 4 arches to have more triangles than 1 arch: 1=%d 4=%d", oneSpan.Triangles, fourSpan.Triangles)
	}

	// -lit toggles emissive lantern materials and increases triangle/submesh counts.
	_, unlitRep, err := mbrgaBuild(mbrgaOptions{Style: "timber", Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	_, litRep, err := mbrgaBuild(mbrgaOptions{Style: "timber", Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	if unlitRep.HasEmissive || !litRep.HasEmissive {
		t.Fatalf("expected HasEmissive false when unlit (%t) and true when lit (%t)", unlitRep.HasEmissive, litRep.HasEmissive)
	}
	if litRep.Submeshes != unlitRep.Submeshes+2 || litRep.Triangles <= unlitRep.Triangles {
		t.Fatalf("expected -lit to add lantern submeshes and triangles: unlit=(%d,%d) lit=(%d,%d)",
			unlitRep.Submeshes, unlitRep.Triangles, litRep.Submeshes, litRep.Triangles)
	}

	// Custom dimensions should change reported bridge bounds.
	_, customRep, err := mbrgaBuild(mbrgaOptions{Style: "steel", Length: 36.0, Width: 8.5, Height: 9.5, Arches: 2, Material: "riveted", Seed: 7})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if customRep.Length < 35.0 || customRep.Width < 8.5 || customRep.Height < 8.5 {
		t.Fatalf("expected custom dimensions to apply, got %.2fx%.2fx%.2f", customRep.Length, customRep.Width, customRep.Height)
	}
}

func TestMeshBridgeArchDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mbrgaOptions{
		Style:    "stone",
		Length:   28.0,
		Width:    6.0,
		Height:   7.0,
		Arches:   3,
		Material: "sandstone",
		Lit:      true,
		Seed:     9876,
	}
	repA, err := mbrgaWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mbrgaWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("write B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
}

func TestMeshBridgeArchPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "timber.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbrgaCommand}, []string{
		"gen", "mesh", "bridge",
		"-style", "timber",
		"-material", "cedar",
		"-arches", "2",
		"-lit",
		"-seed", "9",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bridge plain exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=timber") ||
		!strings.Contains(out, "material=cedar") || !strings.Contains(out, "arches=2") || !strings.Contains(out, "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshBridgeArchUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bridge"},
		{"gen", "mesh", "bridge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bridge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bridge", "-material", "marble", "-o", outPath},
		{"gen", "mesh", "bridge", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "bridge", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "bridge", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "bridge", "-arches", "-1", "-o", outPath},
		{"gen", "mesh", "bridge", "-arches", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbrgaCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
