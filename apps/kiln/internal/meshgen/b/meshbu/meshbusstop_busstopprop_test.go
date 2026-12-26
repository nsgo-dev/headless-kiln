package meshbu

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

func TestMeshBusStopPropAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style       string
		material    string
		wantMat     string
		width       string
		depth       string
		height      string
		wantSubmesh int
	}{
		{style: "arched-modern", material: "", wantMat: "city", width: "3.8", depth: "1.85", height: "2.55", wantSubmesh: 7},
		{style: "timber-rural", material: "", wantMat: "timber", width: "3.4", depth: "1.75", height: "2.5", wantSubmesh: 7},
		{style: "cyber", material: "", wantMat: "neon", width: "4.2", depth: "2.0", height: "2.7", wantSubmesh: 7},
		{style: "arched-modern", material: "weathered", wantMat: "weathered", width: "4.8", depth: "1.9", height: "2.6", wantSubmesh: 7},
		{style: "cyber", material: "stainless", wantMat: "stainless", width: "3.6", depth: "1.8", height: "2.5", wantSubmesh: 7},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		name := tc.style
		if tc.material != "" {
			name += "-" + tc.material
		}
		t.Run(name, func(t *testing.T) {
			outPath := filepath.Join(dir, "busstop-"+name+".glb")
			args := []string{
				"gen", "mesh", "busstop",
				"-style", tc.style,
				"-width", tc.width,
				"-depth", tc.depth,
				"-height", tc.height,
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}
			if tc.material != "" {
				args = append(args, "-material", tc.material)
			}
			var stdout, stderr bytes.Buffer
			code := Run(args, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh busstop %s exit %d, stderr=%s stdout=%s", name, code, stderr.String(), stdout.String())
			}

			var doc mbsspResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style || doc.Material != tc.wantMat || !doc.Lit {
				t.Fatalf("unexpected report header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != tc.wantSubmesh || len(doc.Materials) != tc.wantSubmesh {
				t.Fatalf("expected %d-material bus stop mesh for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					tc.wantSubmesh, name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("%s invalid bounds: min=%v max=%v", name, doc.BoundsMin, doc.BoundsMax)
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
				t.Fatalf("gltf.Load(%s): %v", name, err)
			}
			if len(g.Materials) != tc.wantSubmesh {
				t.Fatalf("%s expected %d materials in GLB, got %d", name, tc.wantSubmesh, len(g.Materials))
			}

			foundGlass := false
			foundEmissive := false
			for _, mat := range g.Materials {
				if strings.Contains(mat.Name, "glass") {
					foundGlass = true
					if mat.AlphaMode != gltf.AlphaBlend || !mat.DoubleSided {
						t.Fatalf("%s glass material %q expected AlphaBlend + DoubleSided, got mode=%v doubleSided=%v",
							name, mat.Name, mat.AlphaMode, mat.DoubleSided)
					}
				}
				if mat.EmissiveFactor.X > 0 || mat.EmissiveFactor.Y > 0 || mat.EmissiveFactor.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundGlass {
				t.Fatalf("%s expected translucent glass material in GLB", name)
			}
			if !foundEmissive {
				t.Fatalf("%s with -lit=true expected emissive material in GLB", name)
			}

			// Validate raw mesh buffers directly via mbsspBuild.
			built, _, err := mbsspBuild(mbsspOptions{
				Style:    map[string]string{"arched-modern": "modern", "timber-rural": "rural", "cyber": "cyber"}[tc.style], // the builder has its own names
				Width:    doc.Width,
				Depth:    doc.Depth,
				Height:   doc.Height,
				Material: doc.Material,
				Lit:      doc.Lit,
				Seed:     doc.Seed,
			})
			if err != nil {
				t.Fatalf("mbsspBuild(%s): %v", name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: verts=%d indices=%d", name, part.MeshID, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d mismatched attribute lengths", name, part.MeshID)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d non-finite position at %d: %+v", name, part.MeshID, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d non-unit normal at %d: %+v (len=%v)", name, part.MeshID, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d non-finite UV at %d: %+v", name, part.MeshID, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d index[%d]=%d out of range [0,%d)", name, part.MeshID, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBusStopPropDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "busstop",
			"-style", "cyber",
			"-width", "4.0",
			"-depth", "1.9",
			"-height", "2.65",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("cyber determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=cyber") || !strings.Contains(stdout.String(), "material=neon") || !strings.Contains(stdout.String(), out) {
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

	// Unlit (-lit=false) disables emissive factors on materials.
	outUnlit := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "busstop",
		"-style", "arched-modern",
		"-lit=false",
		"-o", outUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit run failed: exit=%d stderr=%s", code, stderr.String())
	}
	rawUnlit, err := os.ReadFile(outUnlit)
	if err != nil {
		t.Fatalf("read unlit.glb: %v", err)
	}
	gUnlit, err := gltf.Load(rawUnlit, nil)
	if err != nil {
		t.Fatalf("gltf.Load(unlit): %v", err)
	}
	for _, mat := range gUnlit.Materials {
		if mat.EmissiveFactor.X > 0 || mat.EmissiveFactor.Y > 0 || mat.EmissiveFactor.Z > 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %q", mat.EmissiveFactor, mat.Name)
		}
	}

	// Width variation: wider shelter produces wider bounds and more triangles (e.g. extra column/LEDs).
	_, repNarrow, err := mbsspBuild(mbsspOptions{
		Style: "modern", Width: 3.0, Depth: 1.85, Height: 2.55, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build narrow modern: %v", err)
	}
	_, repWide, err := mbsspBuild(mbsspOptions{
		Style: "modern", Width: 5.0, Depth: 1.85, Height: 2.55, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build wide modern: %v", err)
	}
	if repWide.BoundsMax[0]-repWide.BoundsMin[0] <= repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0]+1.0 {
		t.Fatalf("expected wider shelter to increase X span significantly (narrow=%.2f vs wide=%.2f)",
			repNarrow.BoundsMax[0]-repNarrow.BoundsMin[0], repWide.BoundsMax[0]-repWide.BoundsMin[0])
	}
	if repWide.Triangles <= repNarrow.Triangles {
		t.Fatalf("expected wide modern shelter to have more triangles than narrow (%d vs %d)", repWide.Triangles, repNarrow.Triangles)
	}
}

func TestMeshBusStopPropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "busstop", "-style", "arched-modern"},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "extra.glb", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "victorian", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "-material", "marble", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "-width", "0", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "-width", "101", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "busstop", "-style", "arched-modern", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
