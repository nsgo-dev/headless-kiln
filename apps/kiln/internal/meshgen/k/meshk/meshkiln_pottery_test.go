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
)

// mpklnTestPresets maps the builder's style names to the kiln -preset values that run them.
var mpklnTestPresets = map[string]string{mpklnStyleBeehive: "brick-beehive", mpklnStyleAnagama: "tunnel-anagama", mpklnStyleElectric: "electric"}

func TestMeshPotteryKilnAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
		minHeight    float64
	}{
		{name: "beehive", minMaterials: 7, minHeight: 3.5},
		{name: "anagama", minMaterials: 7, minHeight: 2.0},
		{name: "electric", minMaterials: 6, minHeight: 0.9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "kiln",
				"-preset", mpklnTestPresets[tc.name],
				"-open", "1",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpklnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if !doc.Open || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected flags in report: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("insufficient geometry for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh integrity directly via mpklnBuild.
			built, _, err := mpklnBuild(mpklnOptions{
				style: tc.name,
				open:  true,
				lit:   true,
				seed:  42,
			})
			if err != nil {
				t.Fatalf("mpklnBuild(%s) failed: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nPos := len(part.Mesh.Positions)
					if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", tc.name, part.Material.Name, len(part.Mesh.Indices))
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s part %s has non-finite vertex %v", tc.name, part.Material.Name, p)
						}
						n := part.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %s has non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nl)
						}
						uv := part.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s index %d out of range %d", tc.name, part.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshPotteryKilnVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -open raises electric kiln lid significantly in +Y.
	_, repClosed, err := mpklnBuild(mpklnOptions{style: "electric", open: false, lit: false, seed: 7})
	if err != nil {
		t.Fatalf("electric closed failed: %v", err)
	}
	_, repOpen, err := mpklnBuild(mpklnOptions{style: "electric", open: true, lit: false, seed: 7})
	if err != nil {
		t.Fatalf("electric open failed: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.4 {
		t.Fatalf("expected open electric lid to increase max Y (closed=%.3f, open=%.3f)", repClosed.BoundsMax[1], repOpen.BoundsMax[1])
	}

	// Verify -open changes beehive door geometry.
	_, bhClosed, err := mpklnBuild(mpklnOptions{style: "beehive", open: false, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("beehive closed failed: %v", err)
	}
	_, bhOpen, err := mpklnBuild(mpklnOptions{style: "beehive", open: true, lit: false, seed: 3})
	if err != nil {
		t.Fatalf("beehive open failed: %v", err)
	}
	if bhOpen.BoundsMax[2] <= bhClosed.BoundsMax[2]+0.1 {
		t.Fatalf("expected swung-open beehive door to extend +Z (closed=%.3f, open=%.3f)", bhClosed.BoundsMax[2], bhOpen.BoundsMax[2])
	}

	// Verify -lit toggles emissive ember/coil material.
	for _, st := range []string{"beehive", "anagama", "electric"} {
		builtLit, _, err := mpklnBuild(mpklnOptions{style: st, lit: true, seed: 5})
		if err != nil {
			t.Fatalf("%s lit failed: %v", st, err)
		}
		builtUnlit, _, err := mpklnBuild(mpklnOptions{style: st, lit: false, seed: 5})
		if err != nil {
			t.Fatalf("%s unlit failed: %v", st, err)
		}
		mpklnFindEmber := func(parts []struct {
			name string
			emX  float32
		}) float32 {
			for _, p := range parts {
				if p.name == "potterykiln_ember" {
					return p.emX
				}
			}
			return -1
		}
		var litList, unlitList []struct {
			name string
			emX  float32
		}
		for _, p := range builtLit.Drawables[0].Parts {
			litList = append(litList, struct {
				name string
				emX  float32
			}{p.Material.Name, p.Material.Emissive.X})
		}
		for _, p := range builtUnlit.Drawables[0].Parts {
			unlitList = append(unlitList, struct {
				name string
				emX  float32
			}{p.Material.Name, p.Material.Emissive.X})
		}
		if mpklnFindEmber(litList) <= 0 {
			t.Fatalf("%s: expected lit=true ember emissive > 0", st)
		}
		if mpklnFindEmber(unlitList) != 0 {
			t.Fatalf("%s: expected lit=false ember emissive == 0", st)
		}
	}

	// Verify custom -width/-depth/-height scaling preserves grounded base and unit normals.
	defW, defD, defH := mpklnDefaultDims("anagama")
	builtScaled, repScaled, err := mpklnBuild(mpklnOptions{
		style:  "anagama",
		width:  defW * 1.5,
		depth:  defD * 1.25,
		height: defH * 1.4,
		seed:   9,
	})
	if err != nil {
		t.Fatalf("scaled anagama failed: %v", err)
	}
	_, repBase, err := mpklnBuild(mpklnOptions{style: "anagama", seed: 9})
	if err != nil {
		t.Fatalf("base anagama failed: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*1.4) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", repBase.BoundsMax[1]*1.4, repScaled.BoundsMax[1])
	}
	for _, p := range builtScaled.Drawables[0].Parts {
		for _, n := range p.Mesh.Normals {
			nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nl-1.0) > 1e-3 {
				t.Fatalf("non-uniform scaling broke unit normal: %v (len=%v)", n, nl)
			}
		}
	}

	// Verify byte-for-byte deterministic GLB output for identical seed.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "kiln",
			"-preset", "brick-beehive",
			"-open", "1",
			"-lit",
			"-seed", "123",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=beehive") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-for-byte deterministic GLB for identical seed")
	}
}

func TestMeshPotteryKilnCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kiln", "-preset", "brick-beehive"},
		{"gen", "mesh", "kiln", "-preset", "electric", "extra.glb", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "electric", "-width", "0", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "electric", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "electric", "-depth", "0.05", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "electric", "-height", "99", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "tunnel-anagama", "-pots", "3", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "brick-beehive", "-finish", "stone", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "studio", "-open", "1", "-o", outPath},
		{"gen", "mesh", "kiln", "-preset", "rotary", "-width", "2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
