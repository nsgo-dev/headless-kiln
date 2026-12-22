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

func TestMeshDumpsterBinStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name        string
		defaultBase string
		defaultMat  string
		minMats     int
	}{
		{"alley", "casters", "green", 6},
		{"rolloff", "skids", "rusty", 6},
		{"recycling", "casters", "blue", 6},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dumpsterbin",
				"-style", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdmpbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			cw, cd, ch := mdmpbCanonicalDims(tc.name)
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Base != tc.defaultBase || doc.Material != tc.defaultMat ||
				doc.Width != cw || doc.Depth != cd || doc.Height != ch ||
				doc.Open != 0 || doc.Fill != 0 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mdmpbBuildScene(mdmpbOptions{
				style: tc.name,
				open:  0.4,
				fill:  0.7,
				seed:  mdmpbDefaultSeed,
			})
			if err != nil {
				t.Fatalf("mdmpbBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute counts", tc.name, part.MeshID)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid index count %d", tc.name, part.MeshID, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position: %+v", tc.name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal %+v (len=%v)", tc.name, n, mag)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV: %+v", tc.name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0, %d)", tc.name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshDumpsterBinOptionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dumpsterbin",
			"-style", "alley",
			"-width", "2.1",
			"-depth", "1.5",
			"-height", "1.45",
			"-open", "0.65",
			"-fill", "0.8",
			"-base", "skids",
			"-material", "yellow",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=alley") ||
			!strings.Contains(stdout.String(), "material=yellow") || !strings.Contains(stdout.String(), "base=skids") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// -open changes lid/tailgate geometry for every style.
	for _, style := range []string{"alley", "rolloff", "recycling"} {
		closedOut := filepath.Join(dir, style+"_closed.glb")
		openOut := filepath.Join(dir, style+"_open.glb")
		if _, err := mdmpbWriteGLB(closedOut, mdmpbOptions{style: style, open: 0, seed: 1}); err != nil {
			t.Fatalf("write closed %s: %v", style, err)
		}
		if _, err := mdmpbWriteGLB(openOut, mdmpbOptions{style: style, open: 0.85, seed: 1}); err != nil {
			t.Fatalf("write open %s: %v", style, err)
		}
		closedBytes, _ := os.ReadFile(closedOut)
		openBytes, _ := os.ReadFile(openOut)
		if bytes.Equal(closedBytes, openBytes) {
			t.Fatalf("expected -open to produce distinct geometry for style %s", style)
		}
	}

	// -fill adds trash bag and cardboard submeshes and increases triangle count.
	_, emptyRep, err := mdmpbBuildScene(mdmpbOptions{style: "alley", fill: 0, seed: 7})
	if err != nil {
		t.Fatalf("empty build: %v", err)
	}
	_, filledRep, err := mdmpbBuildScene(mdmpbOptions{style: "alley", fill: 0.75, seed: 7})
	if err != nil {
		t.Fatalf("filled build: %v", err)
	}
	if filledRep.Submeshes != emptyRep.Submeshes+2 {
		t.Fatalf("expected +2 submeshes (trashBag + cardboard) when filled, got empty=%d filled=%d", emptyRep.Submeshes, filledRep.Submeshes)
	}
	if filledRep.Triangles <= emptyRep.Triangles {
		t.Fatalf("expected filled triangles (%d) > empty triangles (%d)", filledRep.Triangles, emptyRep.Triangles)
	}

	// -base casters vs skids produces distinct geometry.
	_, castersRep, err := mdmpbBuildScene(mdmpbOptions{style: "rolloff", base: "casters", seed: 1})
	if err != nil {
		t.Fatalf("casters build: %v", err)
	}
	_, skidsRep, err := mdmpbBuildScene(mdmpbOptions{style: "rolloff", base: "skids", seed: 1})
	if err != nil {
		t.Fatalf("skids build: %v", err)
	}
	if castersRep.Triangles == skidsRep.Triangles {
		t.Fatalf("expected distinct triangle counts for casters vs skids, got identical %d", castersRep.Triangles)
	}

	// Material presets select the expected body material name.
	for _, preset := range []string{"green", "blue", "rusty", "yellow", "galvanized", "charcoal"} {
		_, rep, err := mdmpbBuildScene(mdmpbOptions{style: "alley", material: preset, seed: 1})
		if err != nil {
			t.Fatalf("material preset %s: %v", preset, err)
		}
		if len(rep.Materials) == 0 || rep.Materials[0] != "dumpster_body_"+preset {
			t.Fatalf("preset %s: unexpected body material %v", preset, rep.Materials)
		}
	}

	// Non-uniform dimensions scale bounds proportionally and preserve unit normals and y=0 grounding.
	_, repBase, err := mdmpbBuildScene(mdmpbOptions{style: "recycling", width: 1.36, depth: 1.08, height: 1.42, seed: 3})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	builtScaled, repScaled, err := mdmpbBuildScene(mdmpbOptions{style: "recycling", width: 2.04, depth: 1.62, height: 2.13, seed: 3})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	baseSpanX := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	scaledSpanX := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(scaledSpanX-1.5*baseSpanX) > 1e-3 {
		t.Fatalf("width scaling mismatch: base=%.4f scaled=%.4f", baseSpanX, scaledSpanX)
	}
	baseSpanY := repBase.BoundsMax[1] - repBase.BoundsMin[1]
	scaledSpanY := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(scaledSpanY-1.5*baseSpanY) > 1e-3 || math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("height scaling mismatch: base=%.4f scaled=%.4f minY=%.5f", baseSpanY, scaledSpanY, repScaled.BoundsMin[1])
	}
	for _, d := range builtScaled.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(mag-1.0) > 1e-3 {
					t.Fatalf("non-uniform scaling broke unit normal: %+v (len=%v)", n, mag)
				}
			}
		}
	}
}

func TestMeshDumpsterBinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dumpsterbin"},
		{"gen", "mesh", "dumpsterbin", "extra.glb", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-base", "tracks", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-material", "chrome", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-width", "0.2", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-width", "12", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-depth", "-1", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-depth", "15", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-height", "0.1", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-height", "8", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-open", "1.5", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-fill", "-0.2", "-out", outPath},
		{"gen", "mesh", "dumpsterbin", "-fill", "1.2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
