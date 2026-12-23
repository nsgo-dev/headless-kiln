package meshdu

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

func TestMeshDumpTruckAllStyles(t *testing.T) {
	cases := []struct {
		style  string
		tip    string
		loaded bool
		lit    bool
		wantSM int
	}{
		{"construction", "0", false, false, 9},
		{"mining", "0.5", true, true, 10},
		{"articulated", "1", true, false, 10},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			args := []string{
				"gen", "mesh", "dumptruck",
				"-style", tc.style,
				"-tip", tc.tip,
				"-json",
				"-o", outPath,
			}
			if tc.loaded {
				args = append(args, "-loaded")
			}
			if tc.lit {
				args = append(args, "-lit")
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh dumptruck %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mdmptResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Loaded != tc.loaded || doc.Lit != tc.lit || doc.HasEmissive != tc.lit {
				t.Fatalf("style %s: got loaded=%t lit=%t hasEmissive=%t, want loaded=%t lit=%t",
					tc.style, doc.Loaded, doc.Lit, doc.HasEmissive, tc.loaded, tc.lit)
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
			if doc.BoundsMax[1] <= 0 || doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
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

func TestMeshDumpTruckMeshValidity(t *testing.T) {
	styles := []string{"construction", "mining", "articulated"}
	for _, style := range styles {
		for _, tip := range []float64{0.0, 0.5, 1.0} {
			built, rep, err := mdmptBuild(mdmptOptions{
				Style:  style,
				Tip:    tip,
				Loaded: true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mdmptBuild(%s, tip=%v): %v", style, tip, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s tip=%v: minY=%v, want 0", style, tip, rep.BoundsMin[1])
			}
			if math.Abs((rep.BoundsMin[0]+rep.BoundsMax[0])*0.5) > 1e-3 ||
				math.Abs((rep.BoundsMin[2]+rep.BoundsMax[2])*0.5) > 1e-3 {
				t.Fatalf("style %s tip=%v: not centered on XZ: min=%v max=%v", style, tip, rep.BoundsMin, rep.BoundsMax)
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

func TestMeshDumpTruckVariations(t *testing.T) {
	// Tipping the bed should increase overall truck height.
	_, flatRep, err := mdmptBuild(mdmptOptions{Style: "construction", Tip: 0.0, Seed: 7})
	if err != nil {
		t.Fatalf("flat build: %v", err)
	}
	_, tippedRep, err := mdmptBuild(mdmptOptions{Style: "construction", Tip: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("tipped build: %v", err)
	}
	if tippedRep.Height <= flatRep.Height+0.5 {
		t.Fatalf("expected tipped bed to raise overall height: flat=%.3f tipped=%.3f", flatRep.Height, tippedRep.Height)
	}

	// Loading gravel/ore should add the cargo submesh and increase triangle count.
	_, loadedRep, err := mdmptBuild(mdmptOptions{Style: "construction", Tip: 0.0, Loaded: true, Seed: 7})
	if err != nil {
		t.Fatalf("loaded build: %v", err)
	}
	if loadedRep.Submeshes != flatRep.Submeshes+1 || loadedRep.Triangles <= flatRep.Triangles {
		t.Fatalf("expected -loaded to add cargo submesh and triangles: flat=(%d,%d) loaded=(%d,%d)",
			flatRep.Submeshes, flatRep.Triangles, loadedRep.Submeshes, loadedRep.Triangles)
	}

	// -lit toggles emissive materials.
	_, litRep, err := mdmptBuild(mdmptOptions{Style: "mining", Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	if flatRep.HasEmissive || !litRep.HasEmissive {
		t.Fatalf("expected HasEmissive false when unlit (%t) and true when lit (%t)", flatRep.HasEmissive, litRep.HasEmissive)
	}
}

func TestMeshDumpTruckDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mdmptOptions{
		Style:  "articulated",
		Width:  3.2,
		Depth:  9.5,
		Height: 3.5,
		Tip:    0.65,
		Loaded: true,
		Lit:    true,
		Seed:   9876,
	}
	repA, err := mdmptWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mdmptWriteGLB(outB, opts)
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

func TestMeshDumpTruckPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "mining.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dumptruck",
		"-style", "mining",
		"-tip", "0.35",
		"-loaded",
		"-lit",
		"-seed", "9",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dumptruck plain exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=mining") ||
		!strings.Contains(out, "tip=0.35") || !strings.Contains(out, "loaded=true") || !strings.Contains(out, "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshDumpTruckUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dumptruck"},
		{"gen", "mesh", "dumptruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-tip", "-0.1", "-o", outPath},
		{"gen", "mesh", "dumptruck", "-tip", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
