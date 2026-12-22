package meshre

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

func mrstkVerifyParts(t *testing.T, label string, parts []scenemodel.Part) {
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

func TestMeshReachStackerStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"container", 7},
		{"timber", 7},
		{"coil", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "reachstacker",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrstkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || math.Abs(doc.Elev-mrstkDefaultElev) > 1e-6 || !doc.Lit ||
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

			built, _, err := mrstkBuildScene(mrstkOptions{
				style:  tc.name,
				width:  mrstkDefaultWidth,
				depth:  mrstkDefaultDepth,
				height: mrstkDefaultHeight,
				elev:   mrstkDefaultElev,
				lit:    true,
				seed:   1,
			})
			if err != nil {
				t.Fatalf("mrstkBuildScene(%s): %v", tc.name, err)
			}
			mrstkVerifyParts(t, tc.name, built.Drawables[0].Parts)
		})
	}
}

func TestMeshReachStackerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "reachstacker",
			"-style", "timber",
			"-width", "4.5",
			"-depth", "12.0",
			"-height", "5.0",
			"-elev", "35",
			"-lit=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=timber") {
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

	// Boom elevation angle 10 deg vs 30 deg vs 55 deg monotonically increases overall height.
	_, repLow, err := mrstkBuildScene(mrstkOptions{style: "container", elev: 10, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("build elev=10: %v", err)
	}
	_, repMid, err := mrstkBuildScene(mrstkOptions{style: "container", elev: 30, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("build elev=30: %v", err)
	}
	_, repHigh, err := mrstkBuildScene(mrstkOptions{style: "container", elev: 55, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("build elev=55: %v", err)
	}
	if !(repLow.BoundsMax[1] < repMid.BoundsMax[1] && repMid.BoundsMax[1] < repHigh.BoundsMax[1]) {
		t.Fatalf("expected height(10)=%.3f < height(30)=%.3f < height(55)=%.3f",
			repLow.BoundsMax[1], repMid.BoundsMax[1], repHigh.BoundsMax[1])
	}

	// Lit=false dims work lamp & beacon emission compared to lit=true.
	builtLit, _, err := mrstkBuildScene(mrstkOptions{style: "coil", elev: 24, lit: true, seed: 3})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mrstkBuildScene(mrstkOptions{style: "coil", elev: 24, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}
	litLamp := builtLit.Drawables[0].Parts[len(builtLit.Drawables[0].Parts)-1].Material.Emissive
	darkLamp := builtDark.Drawables[0].Parts[len(builtDark.Drawables[0].Parts)-1].Material.Emissive
	if darkLamp.X >= litLamp.X || darkLamp.Y >= litLamp.Y {
		t.Fatalf("expected dark lamp emissive (%+v) < lit lamp emissive (%+v)", darkLamp, litLamp)
	}

	// Non-uniform scaling preserves unit normals, grounds on y=0, and scales bounds proportionally.
	_, rep1x, err := mrstkBuildScene(mrstkOptions{style: "container", width: mrstkDefaultWidth, depth: mrstkDefaultDepth, height: mrstkDefaultHeight, elev: 24, lit: true, seed: 5})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	builtScaled, repScaled, err := mrstkBuildScene(mrstkOptions{style: "container", width: mrstkDefaultWidth * 1.5, depth: mrstkDefaultDepth * 1.25, height: mrstkDefaultHeight * 1.2, elev: 24, lit: true, seed: 5})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	mrstkVerifyParts(t, "scaled", builtScaled.Drawables[0].Parts)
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
	if math.Abs(spanY2-1.2*spanY1) > 1e-3 {
		t.Fatalf("expected 1.2x height span %.4f, got %.4f", 1.2*spanY1, spanY2)
	}
}

func TestMeshReachStackerInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "reachstacker"}},
		{"positional_arg", []string{"gen", "mesh", "reachstacker", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "reachstacker", "-o", out, "-style", "crane"}},
		{"bad_width", []string{"gen", "mesh", "reachstacker", "-o", out, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "reachstacker", "-o", out, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "reachstacker", "-o", out, "-height", "0"}},
		{"elev_low", []string{"gen", "mesh", "reachstacker", "-o", out, "-elev", "4"}},
		{"elev_high", []string{"gen", "mesh", "reachstacker", "-o", out, "-elev", "65"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
