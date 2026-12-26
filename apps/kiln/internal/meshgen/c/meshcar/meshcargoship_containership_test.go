package meshcar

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

func TestMeshContainerShipAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name        string
		minMats     int
		wantBoxMats bool
	}{
		{name: "panamax", minMats: 13, wantBoxMats: true},
		{name: "feeder", minMats: 13, wantBoxMats: true},
		{name: "handysize-bulk", minMats: 11, wantBoxMats: false},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "cargoship",
				"-style", tc.name,
				"-width", "32",
				"-depth", "180",
				"-height", "42",
				"-stacks", "3",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("style %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcntsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Stacks != 3 || !doc.Lit {
				t.Fatalf("unexpected options in report: %+v", doc)
			}
			if doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("style=%s submeshes=%d mats=%v, want >= %d", doc.Style, doc.Submeshes, doc.Materials, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s keel not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 35.0 {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}
			if doc.BoundsMax[2]-doc.BoundsMin[2] < 170.0 {
				t.Fatalf("style %s unexpectedly short length: z=[%.2f, %.2f]", tc.name, doc.BoundsMin[2], doc.BoundsMax[2])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("gltf materials = %d, want %d", len(g.Materials), doc.Submeshes)
			}

			hasBoxMat := false
			for _, name := range doc.Materials {
				if strings.HasPrefix(name, "containership_box_") {
					hasBoxMat = true
					break
				}
			}
			if hasBoxMat != tc.wantBoxMats {
				t.Fatalf("style %s hasBoxMat=%t, want %t (mats=%v)", tc.name, hasBoxMat, tc.wantBoxMats, doc.Materials)
			}

			// Verify mesh validity via mcntsBuildScene.
			built, _, err := mcntsBuildScene(mcntsOptions{
				Style:  map[string]string{"panamax": "panamax", "feeder": "feeder", "handysize-bulk": "bulk"}[tc.name], // the builder has its own names
				Width:  32,
				Depth:  180,
				Height: 42,
				Stacks: 3,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcntsBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s has non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s has non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshContainerShipStacksLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "cargoship",
			"-style", "panamax",
			"-stacks", "4",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) ||
			!strings.Contains(stdout.String(), "style=panamax") ||
			!strings.Contains(stdout.String(), "stacks=4") {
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
		t.Fatalf("identical runs produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	// Verify -stacks variation increases triangle count on panamax and feeder.
	for _, style := range []string{"panamax", "feeder"} {
		_, rep0, err := mcntsBuildScene(mcntsOptions{
			Style:  style,
			Width:  mcntsDefaultWidth,
			Depth:  mcntsDefaultDepth,
			Height: mcntsDefaultHeight,
			Stacks: 0,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("mcntsBuildScene(%s, stacks=0): %v", style, err)
		}
		_, rep5, err := mcntsBuildScene(mcntsOptions{
			Style:  style,
			Width:  mcntsDefaultWidth,
			Depth:  mcntsDefaultDepth,
			Height: mcntsDefaultHeight,
			Stacks: 5,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("mcntsBuildScene(%s, stacks=5): %v", style, err)
		}
		if rep5.Triangles <= rep0.Triangles {
			t.Fatalf("style %s: stacks=5 tris (%d) should exceed stacks=0 tris (%d)", style, rep5.Triangles, rep0.Triangles)
		}
		if rep5.Submeshes <= rep0.Submeshes {
			t.Fatalf("style %s: stacks=5 submeshes (%d) should exceed stacks=0 submeshes (%d)", style, rep5.Submeshes, rep0.Submeshes)
		}
	}

	// Verify -lit toggles emissive lighting on bridge windows and navigation lights.
	builtUnlit, _, err := mcntsBuildScene(mcntsOptions{
		Style:  "panamax",
		Width:  mcntsDefaultWidth,
		Depth:  mcntsDefaultDepth,
		Height: mcntsDefaultHeight,
		Stacks: 2,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mcntsBuildScene unlit: %v", err)
	}
	builtLit, _, err := mcntsBuildScene(mcntsOptions{
		Style:  "panamax",
		Width:  mcntsDefaultWidth,
		Depth:  mcntsDefaultDepth,
		Height: mcntsDefaultHeight,
		Stacks: 2,
		Lit:    true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mcntsBuildScene lit: %v", err)
	}

	mcntsCountEmissive := func(partsLen int, check func(i int) (string, float32)) int {
		n := 0
		for i := 0; i < partsLen; i++ {
			_, sum := check(i)
			if sum > 0.1 {
				n++
			}
		}
		return n
	}
	unlitParts := builtUnlit.Drawables[0].Parts
	litParts := builtLit.Drawables[0].Parts
	nUnlit := mcntsCountEmissive(len(unlitParts), func(i int) (string, float32) {
		e := unlitParts[i].Material.Emissive
		return unlitParts[i].Material.Name, e.X + e.Y + e.Z
	})
	nLit := mcntsCountEmissive(len(litParts), func(i int) (string, float32) {
		e := litParts[i].Material.Emissive
		return litParts[i].Material.Name, e.X + e.Y + e.Z
	})
	if nUnlit != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", nUnlit)
	}
	if nLit != 4 {
		t.Fatalf("expected 4 emissive materials (glass + white + port + starboard) when -lit=true, got %d", nLit)
	}
}

func TestMeshContainerShipUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cargoship", "-style", "panamax"},
		{"gen", "mesh", "cargoship", "-style", "panamax", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-width", "0", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-width", "-10", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-height", "-5", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-stacks", "-1", "-o", outPath},
		{"gen", "mesh", "cargoship", "-style", "panamax", "-stacks", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
