package meshbo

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

func TestMeshBoilerMachineAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"horizontal", "vertical", "steampunk"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{mblrmCommand}, []string{
				"gen", "mesh", "boiler",
				"-style", style,
				"-valves", "4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh boiler %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mblrmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Valves != 4 || !doc.Lit ||
				doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", style, doc.BoundsMin)
			}
			if doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
				t.Fatalf("expected positive dimensions for %s, got %.3fx%.3fx%.3f", style, doc.Width, doc.Depth, doc.Height)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != 8 {
				t.Fatalf("%s: expected 8 materials in GLB, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshBoilerMachineMeshValidity(t *testing.T) {
	cases := []mblrmOptions{
		{style: "horizontal", lit: true, valves: 3, seed: 11},
		{style: "vertical", lit: true, valves: 5, seed: 22},
		{style: "steampunk", lit: true, valves: 6, seed: 33},
		{style: "horizontal", width: 3.0, depth: 1.5, height: 2.2, lit: false, valves: 2, seed: 44},
	}

	for _, opts := range cases {
		built, rep, err := mblrmBuild(opts)
		if err != nil {
			t.Fatalf("mblrmBuild(%+v): %v", opts, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("mblrmBuild(%+v): empty mesh", opts)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("mblrmBuild(%+v): not grounded, minY=%v", opts, rep.BoundsMin[1])
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %s: mismatched attribute lengths", opts.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if !mblrmIsFinite(float64(p.X)) || !mblrmIsFinite(float64(p.Y)) || !mblrmIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %s: non-finite position at %d: %v", opts.style, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
					if !mblrmIsFinite(nx) || !mblrmIsFinite(ny) || !mblrmIsFinite(nz) {
						t.Fatalf("%s part %s: non-finite normal at %d: %v", opts.style, part.Material.Name, i, n)
					}
					nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal at %d: len=%v", opts.style, part.Material.Name, i, nl)
					}
				}
				for i, uv := range m.UVs {
					if !mblrmIsFinite(float64(uv.X)) || !mblrmIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %s: non-finite uv at %d: %v", opts.style, part.Material.Name, i, uv)
					}
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s: index count %d not multiple of 3", opts.style, part.Material.Name, len(m.Indices))
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: index[%d]=%d out of range %d", opts.style, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshBoilerMachineVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "boiler", "-style", "steampunk", "-valves", "5", "-lit=true", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-o", out)
		if code := clikit.Run([]*clikit.Command{mblrmCommand}, args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and flags")
	}

	// Dimension overrides scale bounding box accurately.
	_, repDim, err := mblrmBuild(mblrmOptions{
		style:  "vertical",
		width:  1.8,
		depth:  1.4,
		height: 3.2,
		lit:    true,
		valves: 3,
		seed:   5,
	})
	if err != nil {
		t.Fatalf("build dims: %v", err)
	}
	if math.Abs(repDim.Width-1.8) > 1e-3 || math.Abs(repDim.Depth-1.4) > 1e-3 || math.Abs(repDim.Height-3.2) > 1e-3 {
		t.Fatalf("expected 1.8x1.4x3.2, got %.4fx%.4fx%.4f", repDim.Width, repDim.Depth, repDim.Height)
	}

	// Valve count changes geometry count.
	_, repZero, err := mblrmBuild(mblrmOptions{style: "horizontal", lit: true, valves: 0, seed: 2})
	if err != nil {
		t.Fatalf("build 0 valves: %v", err)
	}
	_, repThree, err := mblrmBuild(mblrmOptions{style: "horizontal", lit: true, valves: 3, seed: 2})
	if err != nil {
		t.Fatalf("build 3 valves: %v", err)
	}
	_, repEight, err := mblrmBuild(mblrmOptions{style: "horizontal", lit: true, valves: 8, seed: 2})
	if err != nil {
		t.Fatalf("build 8 valves: %v", err)
	}
	if !(repZero.Vertices < repThree.Vertices && repThree.Vertices < repEight.Vertices) {
		t.Fatalf("expected vertices to grow with valves: 0=%d, 3=%d, 8=%d", repZero.Vertices, repThree.Vertices, repEight.Vertices)
	}
	if repZero.Submeshes != 7 || repThree.Submeshes != 8 {
		t.Fatalf("expected 7 submeshes with 0 valves and 8 with 3 valves, got %d and %d", repZero.Submeshes, repThree.Submeshes)
	}

	// Lit flag toggles coal and gauge emissive.
	builtLit, _, err := mblrmBuild(mblrmOptions{style: "steampunk", lit: true, valves: 2, seed: 4})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mblrmBuild(mblrmOptions{style: "steampunk", lit: false, valves: 2, seed: 4})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}
	litMap := map[string]float32{}
	for _, p := range builtLit.Drawables[0].Parts {
		litMap[p.Material.Name] = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	darkMap := map[string]float32{}
	for _, p := range builtDark.Drawables[0].Parts {
		darkMap[p.Material.Name] = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
	}
	if litMap["boiler_coal"] <= 0 || darkMap["boiler_coal"] != 0 {
		t.Fatalf("expected boiler_coal lit emissive > 0 (%v) and dark == 0 (%v)", litMap["boiler_coal"], darkMap["boiler_coal"])
	}
	if litMap["boiler_gauge"] <= 0 || darkMap["boiler_gauge"] != 0 {
		t.Fatalf("expected boiler_gauge lit emissive > 0 (%v) and dark == 0 (%v)", litMap["boiler_gauge"], darkMap["boiler_gauge"])
	}

	// Plain-text CLI output.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mblrmCommand}, []string{
		"gen", "mesh", "boiler",
		"-style", "vertical",
		"-valves", "2",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) || !strings.Contains(outStr, "style=vertical") || !strings.Contains(outStr, "valves=2") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshBoilerMachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "boiler"},
		{"gen", "mesh", "boiler", "extra.glb", "-o", outPath},
		{"gen", "mesh", "boiler", "-style", "nuclear", "-o", outPath},
		{"gen", "mesh", "boiler", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "boiler", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "boiler", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "boiler", "-valves", "-1", "-o", outPath},
		{"gen", "mesh", "boiler", "-valves", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mblrmCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
