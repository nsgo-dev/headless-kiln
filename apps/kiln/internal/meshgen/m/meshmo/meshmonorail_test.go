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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mmnrlVerifyParts(t *testing.T, label string, parts []scenemodel.Part) {
	t.Helper()
	if len(parts) == 0 {
		t.Fatalf("%s: expected non-empty parts", label)
	}
	for _, part := range parts {
		nVerts := uint32(len(part.Mesh.Positions))
		if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
			t.Fatalf("%s part %d mismatched attribute counts", label, part.MeshID)
		}
		if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
			t.Fatalf("%s part %d invalid index count %d", label, part.MeshID, len(part.Mesh.Indices))
		}
		for _, p := range part.Mesh.Positions {
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
				math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
				t.Fatalf("%s non-finite position: %+v", label, p)
			}
		}
		for _, n := range part.Mesh.Normals {
			mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
				t.Fatalf("%s non-unit normal %+v (len=%v)", label, n, mag)
			}
		}
		for _, uv := range part.Mesh.UVs {
			if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
				math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
				t.Fatalf("%s non-finite UV: %+v", label, uv)
			}
		}
		for _, idx := range part.Mesh.Indices {
			if idx >= nVerts {
				t.Fatalf("%s index %d out of range [0, %d)", label, idx, nVerts)
			}
		}
	}
}

func TestMeshMonorailStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"straddle", 9},
		{"retro", 9},
		{"suspended", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "monorail",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmnrlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Track || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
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

			built, _, err := mmnrlBuildScene(mmnrlOptions{
				style:  tc.name,
				width:  mmnrlDefaultWidth,
				depth:  mmnrlDefaultDepth,
				height: mmnrlDefaultHeight,
				track:  true,
				lit:    true,
				seed:   1,
			})
			if err != nil {
				t.Fatalf("mmnrlBuildScene(%s): %v", tc.name, err)
			}
			mmnrlVerifyParts(t, tc.name, built.Drawables[0].Parts)
		})
	}
}

func TestMeshMonorailFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "monorail",
			"-style", "retro",
			"-width", "3.6",
			"-depth", "16.5",
			"-height", "6.0",
			"-track=true",
			"-lit=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=retro") {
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
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// -track=true vs -track=false: guideway adds geometry and concrete submesh, while both remain grounded at y=0.
	for _, style := range []string{"straddle", "retro", "suspended"} {
		builtWith, repWith, err := mmnrlBuildScene(mmnrlOptions{style: style, track: true, lit: true, seed: 3})
		if err != nil {
			t.Fatalf("build %s track=true: %v", style, err)
		}
		builtNo, repNo, err := mmnrlBuildScene(mmnrlOptions{style: style, track: false, lit: true, seed: 3})
		if err != nil {
			t.Fatalf("build %s track=false: %v", style, err)
		}
		mmnrlVerifyParts(t, style+"_track", builtWith.Drawables[0].Parts)
		mmnrlVerifyParts(t, style+"_notrack", builtNo.Drawables[0].Parts)
		if repWith.Triangles <= repNo.Triangles {
			t.Fatalf("%s: expected track=true (%d tris) > track=false (%d tris)", style, repWith.Triangles, repNo.Triangles)
		}
		if repWith.Submeshes <= repNo.Submeshes {
			t.Fatalf("%s: expected track=true (%d submeshes) > track=false (%d submeshes)", style, repWith.Submeshes, repNo.Submeshes)
		}
		if math.Abs(repNo.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s track=false not grounded: boundsMin=%v", style, repNo.BoundsMin)
		}
	}

	// -lit=false dims headlight, taillight, and cabin emissives compared to -lit=true.
	builtLit, _, err := mmnrlBuildScene(mmnrlOptions{style: "straddle", track: true, lit: true, seed: 5})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDim, _, err := mmnrlBuildScene(mmnrlOptions{style: "straddle", track: true, lit: false, seed: 5})
	if err != nil {
		t.Fatalf("build dim: %v", err)
	}
	litParts := builtLit.Drawables[0].Parts
	dimParts := builtDim.Drawables[0].Parts
	// Last 3 parts are headlight, taillight, cabin.
	nParts := len(litParts)
	if dimParts[nParts-3].Material.Emissive.Z >= litParts[nParts-3].Material.Emissive.Z {
		t.Fatalf("expected dim headlight emissive < lit emissive")
	}
	if dimParts[nParts-2].Material.Emissive.X >= litParts[nParts-2].Material.Emissive.X {
		t.Fatalf("expected dim taillight emissive < lit emissive")
	}
	if dimParts[nParts-1].Material.Emissive.X >= litParts[nParts-1].Material.Emissive.X {
		t.Fatalf("expected dim cabin emissive < lit emissive")
	}

	// Non-uniform scaling preserves unit normals and scales bounds proportionally.
	_, rep1x, err := mmnrlBuildScene(mmnrlOptions{style: "suspended", width: mmnrlDefaultWidth, depth: mmnrlDefaultDepth, height: mmnrlDefaultHeight, track: true, lit: true, seed: 7})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	builtScaled, repScaled, err := mmnrlBuildScene(mmnrlOptions{style: "suspended", width: mmnrlDefaultWidth * 1.5, depth: mmnrlDefaultDepth * 2.0, height: mmnrlDefaultHeight * 1.25, track: true, lit: true, seed: 7})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	mmnrlVerifyParts(t, "scaled", builtScaled.Drawables[0].Parts)
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", repScaled.BoundsMin)
	}
	spanX1 := rep1x.BoundsMax[0] - rep1x.BoundsMin[0]
	spanX2 := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(spanX2-1.5*spanX1) > 1e-3 {
		t.Fatalf("expected 1.5x width span %.4f, got %.4f", 1.5*spanX1, spanX2)
	}
	spanY1 := rep1x.BoundsMax[1] - rep1x.BoundsMin[1]
	spanY2 := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(spanY2-1.25*spanY1) > 1e-3 {
		t.Fatalf("expected 1.25x height span %.4f, got %.4f", 1.25*spanY1, spanY2)
	}
	spanZ1 := rep1x.BoundsMax[2] - rep1x.BoundsMin[2]
	spanZ2 := repScaled.BoundsMax[2] - repScaled.BoundsMin[2]
	if math.Abs(spanZ2-2.0*spanZ1) > 1e-3 {
		t.Fatalf("expected 2.0x depth span %.4f, got %.4f", 2.0*spanZ1, spanZ2)
	}
}

func TestMeshMonorailInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "monorail"}},
		{"positional_arg", []string{"gen", "mesh", "monorail", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "monorail", "-o", out, "-style", "maglev"}},
		{"bad_width", []string{"gen", "mesh", "monorail", "-o", out, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "monorail", "-o", out, "-depth", "-2"}},
		{"bad_height", []string{"gen", "mesh", "monorail", "-o", out, "-height", "0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
