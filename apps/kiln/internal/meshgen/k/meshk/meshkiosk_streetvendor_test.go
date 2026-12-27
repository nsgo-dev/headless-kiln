package meshk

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

func TestMeshStreetVendorAllStylesAndValidity(t *testing.T) {
	styles := []string{"yatai", "cyberpunk", "crepe"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mstvBuild(mstvOptions{
				Style: style,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mstvBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.8 {
				t.Fatalf("style %s unexpectedly short: boundsMax=%v", style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %q invalid counts: verts=%d indices=%d", style, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %q mismatched attribute lengths", style, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %q vertex %d non-finite: %+v", style, p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("style %s part %q vertex %d non-unit normal len=%v", style, p.Material.Name, i, nLen)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %q vertex %d non-finite UV: %+v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %q index %d out of range [0,%d)", style, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshStreetVendorFlagsLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLB files.
	outA := filepath.Join(dir, "yatai_a.glb")
	outB := filepath.Join(dir, "yatai_b.glb")
	opts := mstvOptions{
		Style:  "yatai",
		Width:  2.8,
		Depth:  1.5,
		Height: 2.5,
		Lit:    true,
		Seed:   42,
	}
	repA, err := mstvWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mstvWriteGLB A: %v", err)
	}
	repB, err := mstvWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mstvWriteGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Submeshes != repB.Submeshes {
		t.Fatalf("non-deterministic report: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}

	// Lit toggle controls emissive output on glowing materials.
	builtLit, _, err := mstvBuild(mstvOptions{Style: "cyberpunk", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("cyberpunk lit: %v", err)
	}
	builtDark, _, err := mstvBuild(mstvOptions{Style: "cyberpunk", Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("cyberpunk unlit: %v", err)
	}
	hasEmissive := func(partsLen int, fn func(i int) [3]float32) bool {
		for i := 0; i < partsLen; i++ {
			e := fn(i)
			if e[0] > 0 || e[1] > 0 || e[2] > 0 {
				return true
			}
		}
		return false
	}
	litEmissive := hasEmissive(len(builtLit.Drawables[0].Parts), func(i int) [3]float32 {
		e := builtLit.Drawables[0].Parts[i].Material.Emissive
		return [3]float32{e.X, e.Y, e.Z}
	})
	darkEmissive := hasEmissive(len(builtDark.Drawables[0].Parts), func(i int) [3]float32 {
		e := builtDark.Drawables[0].Parts[i].Material.Emissive
		return [3]float32{e.X, e.Y, e.Z}
	})
	if !litEmissive || darkEmissive {
		t.Fatalf("unexpected emissive state: lit=%t dark=%t", litEmissive, darkEmissive)
	}

	// Stools toggle changes vertex count.
	_, repNoStools, err := mstvBuild(mstvOptions{Style: "yatai", Stools: false, StoolsSet: true, Seed: 1})
	if err != nil {
		t.Fatalf("no stools: %v", err)
	}
	_, repWithStools, err := mstvBuild(mstvOptions{Style: "yatai", Stools: true, StoolsSet: true, Seed: 1})
	if err != nil {
		t.Fatalf("with stools: %v", err)
	}
	if repWithStools.Vertices <= repNoStools.Vertices {
		t.Fatalf("expected stools to add vertices: %d vs %d", repWithStools.Vertices, repNoStools.Vertices)
	}

	// Non-uniform dimension scaling changes height proportionally.
	_, repTall, err := mstvBuild(mstvOptions{Style: "crepe", Height: 4.6, Seed: 1})
	if err != nil {
		t.Fatalf("crepe tall: %v", err)
	}
	_, repDef, err := mstvBuild(mstvOptions{Style: "crepe", Seed: 1})
	if err != nil {
		t.Fatalf("crepe default: %v", err)
	}
	if math.Abs(repTall.BoundsMax[1]-repDef.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("height 2x mismatch: %v vs 2*%v", repTall.BoundsMax[1], repDef.BoundsMax[1])
	}
}

func TestMeshStreetVendorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outYatai := filepath.Join(dir, "yatai.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mstvCommand}, []string{
		"gen", "mesh", "kiosk",
		"-style", "yatai",
		"-width", "2.5",
		"-depth", "1.4",
		"-height", "2.4",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outYatai,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kiosk yatai exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outYatai ||
		doc.Style != "yatai" || !doc.Lit || !doc.Stools || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outYatai)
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

	// Plain-text output for crepe style (defaults stools=false).
	outCrepe := filepath.Join(dir, "crepe.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mstvCommand}, []string{
		"gen", "mesh", "kiosk",
		"-style", "crepe",
		"-o", outCrepe,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kiosk crepe exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=crepe") || !strings.Contains(stdout.String(), "stools=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	// Usage error cases.
	badCases := [][]string{
		{"gen", "mesh", "kiosk"},
		{"gen", "mesh", "kiosk", "-o", filepath.Join(dir, "bad.glb"), "extra"},
		{"gen", "mesh", "kiosk", "-o", filepath.Join(dir, "bad.glb"), "-style", "unknown"},
		{"gen", "mesh", "kiosk", "-o", filepath.Join(dir, "bad.glb"), "-width", "-1"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := clikit.Run([]*clikit.Command{mstvCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
