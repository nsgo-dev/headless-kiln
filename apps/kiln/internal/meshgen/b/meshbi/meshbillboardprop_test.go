package meshbi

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

func TestMeshBillboardPropAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style       string
		material    string
		wantMatName string
		wantMats    int
	}{
		{style: "highway", material: "galvanized", wantMatName: "billboard_steel_galvanized", wantMats: 6},
		{style: "rooftop", material: "weathered", wantMatName: "billboard_steel_weathered", wantMats: 6},
		{style: "cyber", material: "darksteel", wantMatName: "billboard_steel_darksteel", wantMats: 6},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, "billboard-"+tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "billboardprop",
				"-style", tc.style,
				"-material", tc.material,
				"-lit=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbillboardprop %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mblbpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Material != tc.material || !doc.Lit {
				t.Fatalf("unexpected report header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != tc.wantMats || len(doc.Materials) != tc.wantMats {
				t.Fatalf("expected %d-material billboard mesh for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					tc.wantMats, tc.style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("%s invalid bounds: min=%v max=%v", tc.style, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("file size %d != report bytes %d", len(raw), doc.Bytes)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != tc.wantMats {
				t.Fatalf("%s expected %d materials in GLB, got %d", tc.style, tc.wantMats, len(g.Materials))
			}

			foundSteel := false
			foundEmissive := false
			for _, mat := range g.Materials {
				if mat.Name == tc.wantMatName {
					foundSteel = true
				}
				if mat.EmissiveFactor.X > 0 || mat.EmissiveFactor.Y > 0 || mat.EmissiveFactor.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundSteel {
				t.Fatalf("%s missing expected steel material %q in GLB", tc.style, tc.wantMatName)
			}
			if !foundEmissive {
				t.Fatalf("%s with -lit=true expected at least one emissive material in GLB", tc.style)
			}

			// Validate raw mesh buffers directly via mblbpBuild.
			built, _, err := mblbpBuild(mblbpOptions{
				Style:    tc.style,
				Width:    doc.Width,
				Depth:    doc.Depth,
				Height:   doc.Height,
				Material: doc.Material,
				Lit:      doc.Lit,
				Seed:     doc.Seed,
			})
			if err != nil {
				t.Fatalf("mblbpBuild(%s): %v", tc.style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: verts=%d indices=%d", tc.style, part.MeshID, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d mismatched attribute lengths", tc.style, part.MeshID)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d non-finite position at %d: %+v", tc.style, part.MeshID, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d non-unit normal at %d: %+v (len=%v)", tc.style, part.MeshID, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d non-finite UV at %d: %+v", tc.style, part.MeshID, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d index[%d]=%d out of range [0,%d)", tc.style, part.MeshID, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBillboardPropDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "billboardprop",
			"-style", "cyber",
			"-width", "11.5",
			"-depth", "2.4",
			"-height", "10.0",
			"-material", "painted",
			"-seed", "77",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("cyber determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=cyber") || !strings.Contains(stdout.String(), "material=painted") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-for-byte deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Unlit mode: -lit=false disables emissive factors on display and neon materials.
	outUnlit := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "billboardprop",
		"-style", "cyber",
		"-lit=false",
		"-out", outUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit run failed: exit=%d stderr=%s", code, stderr.String())
	}
	unlitRaw, err := os.ReadFile(outUnlit)
	if err != nil {
		t.Fatalf("read unlit GLB: %v", err)
	}
	gUnlit, err := gltf.Load(unlitRaw, nil)
	if err != nil {
		t.Fatalf("gltf.Load(unlit): %v", err)
	}
	for _, mat := range gUnlit.Materials {
		if mat.EmissiveFactor.X > 0 || mat.EmissiveFactor.Y > 0 || mat.EmissiveFactor.Z > 0 {
			t.Fatalf("unlit billboard material %q unexpectedly has emissive %v", mat.Name, mat.EmissiveFactor)
		}
	}

	// Dimension scaling: wider highway billboard yields wider bounds and more floodlights/ribs.
	_, repSmall, err := mblbpBuild(mblbpOptions{
		Style: "highway", Width: 6.0, Depth: 1.5, Height: 8.0, Material: "galvanized", Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build small highway: %v", err)
	}
	_, repLarge, err := mblbpBuild(mblbpOptions{
		Style: "highway", Width: 18.0, Depth: 2.2, Height: 14.0, Material: "galvanized", Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build large highway: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected wider highway billboard to have more triangles (%d vs %d)", repLarge.Triangles, repSmall.Triangles)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected wider highway billboard to have wider X span")
	}
}

func TestMeshBillboardPropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "billboardprop"},
		{"gen", "mesh", "billboardprop", "extra.glb", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-style", "neonbus", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-material", "wood", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-width", "0", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-width", "101", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-depth", "-1", "-out", outPath},
		{"gen", "mesh", "billboardprop", "-height", "0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
