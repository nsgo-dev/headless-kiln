package meshan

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

func TestMeshShipAnchorAllStylesAndValidity(t *testing.T) {
	styles := []string{mshpaStyleAdmiralty, mshpaStyleStockless, mshpaStyleGrapnel}
	for _, style := range styles {
		for _, chain := range []bool{true, false} {
			name := style + "_chain"
			if !chain {
				name = style + "_nochain"
			}
			t.Run(name, func(t *testing.T) {
				opts := mshpaOptions{
					Style:    style,
					Chain:    chain,
					Wear:     0.45,
					Material: mshpaResolveMaterial(style, ""),
					Seed:     17,
				}
				built, rep, err := mshpaBuild(opts)
				if err != nil {
					t.Fatalf("mshpaBuild(%s): %v", name, err)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 {
					t.Fatalf("%s: empty geometry: %+v", name, rep)
				}
				if rep.Submeshes < 3 || len(rep.Materials) != rep.Submeshes {
					t.Fatalf("%s: expected >= 3 material slots, got submeshes=%d mats=%v", name, rep.Submeshes, rep.Materials)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s: expected grounded minY=0, got %v", name, rep.BoundsMin[1])
				}
				if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
					t.Fatalf("%s: expected positive dimensions, got %.4fx%.4fx%.4f", name, rep.Width, rep.Depth, rep.Height)
				}
				if len(built.Drawables) != 1 {
					t.Fatalf("%s: expected 1 drawable, got %d", name, len(built.Drawables))
				}

				for _, part := range built.Drawables[0].Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid counts pos=%d idx=%d", name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: mismatched attribute lengths", name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s vert %d: non-finite position %v", name, part.Material.Name, i, p)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s vert %d: non-unit normal len=%f", name, part.Material.Name, i, nLen)
						}
						uv := m.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s vert %d: non-finite UV %v", name, part.Material.Name, i, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d >= %d)", name, part.Material.Name, i, idx, nVerts)
						}
					}
				}
			})
		}
	}
}

func TestMeshShipAnchorDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical CLI invocations produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	baseArgs := []string{
		"gen", "mesh", "anchor",
		"-preset", "oak-stock-admiralty",
		"-finish", "bronze",
		"-chain=true",
		"-wear", "0.6",
		"-height", "3.0",
		"-seed", "42",
	}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, baseArgs...), "-o", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: exit=%d stderr=%s", out, code, stderr.String())
		}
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Chain toggle changes triangle count significantly.
	_, repWithChain, err := mshpaBuild(mshpaOptions{Style: mshpaStyleStockless, Chain: true, Wear: 0.2, Material: mshpaMatPresetNavalSteel, Seed: 3})
	if err != nil {
		t.Fatalf("stockless chain=true: %v", err)
	}
	_, repNoChain, err := mshpaBuild(mshpaOptions{Style: mshpaStyleStockless, Chain: false, Wear: 0.2, Material: mshpaMatPresetNavalSteel, Seed: 3})
	if err != nil {
		t.Fatalf("stockless chain=false: %v", err)
	}
	if repWithChain.Triangles <= repNoChain.Triangles {
		t.Fatalf("expected chain=true tris (%d) > chain=false tris (%d)", repWithChain.Triangles, repNoChain.Triangles)
	}

	// Wear toggle adds barnacle & patina geometry when wear > 0.05.
	_, repClean, err := mshpaBuild(mshpaOptions{Style: mshpaStyleGrapnel, Chain: true, Wear: 0.0, Material: mshpaMatPresetIron, Seed: 5})
	if err != nil {
		t.Fatalf("grapnel wear=0: %v", err)
	}
	_, repWorn, err := mshpaBuild(mshpaOptions{Style: mshpaStyleGrapnel, Chain: true, Wear: 0.85, Material: mshpaMatPresetIron, Seed: 5})
	if err != nil {
		t.Fatalf("grapnel wear=0.85: %v", err)
	}
	if repWorn.Triangles <= repClean.Triangles || repWorn.Submeshes <= repClean.Submeshes {
		t.Fatalf("expected worn anchor to add barnacles/patina (clean=%d tris/%d subs, worn=%d tris/%d subs)",
			repClean.Triangles, repClean.Submeshes, repWorn.Triangles, repWorn.Submeshes)
	}

	// Explicit dimension overrides (-width, -height, -depth).
	_, repDim, err := mshpaBuild(mshpaOptions{
		Style:    mshpaStyleAdmiralty,
		Width:    1.90,
		Height:   3.20,
		Depth:    1.80,
		Chain:    false,
		Wear:     0.3,
		Material: mshpaMatPresetGalvanized,
		Seed:     9,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs(repDim.Width-1.90) > 1e-3 || math.Abs(repDim.Height-3.20) > 1e-3 || math.Abs(repDim.Depth-1.80) > 1e-3 {
		t.Fatalf("expected 1.90x3.20x1.80, got %.4fx%.4fx%.4f", repDim.Width, repDim.Height, repDim.Depth)
	}
}

func TestMeshShipAnchorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "stockless.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "anchor",
		"-preset", "naval-stockless",
		"-finish", "rusted",
		"-chain=true",
		"-wear", "0.75",
		"-height", "2.8",
		"-seed", "11",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh anchor json exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshpaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != mshpaStyleStockless || doc.Material != mshpaMatPresetRusted ||
		!doc.Chain || doc.Seed != 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.Height-2.8) > 1e-3 {
		t.Fatalf("expected height ~2.8, got %v", doc.Height)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Materials) != doc.Submeshes || len(g.Meshes) == 0 {
		t.Fatalf("unexpected GLB contents: mats=%d (want %d) meshes=%d", len(g.Materials), doc.Submeshes, len(g.Meshes))
	}

	// Plain text run for grapnel style.
	outPlain := filepath.Join(dir, "grapnel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "anchor",
		"-preset", "four-fluke-grapnel",
		"-chain=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh anchor plain exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=four-fluke-grapnel") ||
		!strings.Contains(stdout.String(), "chain=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshShipAnchorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty"}},
		{"extra positional arg", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "anchor", "-preset", "mushroom", "-o", out}},
		{"anchor-only flag", []string{"gen", "mesh", "anchor", "-preset", "naval-stockless", "-stock=false", "-o", out}},
		{"shipanchor-only flag", []string{"gen", "mesh", "anchor", "-preset", "danforth", "-wear", "0.5", "-o", out}},
		{"bad material", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-finish", "titanium", "-o", out}},
		{"wear negative", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-wear", "-0.1", "-o", out}},
		{"wear too high", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-wear", "1.5", "-o", out}},
		{"negative height", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-height", "-1", "-o", out}},
		{"too small width", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-width", "0.05", "-o", out}},
		{"too large depth", []string{"gen", "mesh", "anchor", "-preset", "oak-stock-admiralty", "-depth", "40", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
