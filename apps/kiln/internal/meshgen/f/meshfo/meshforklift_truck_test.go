package meshfo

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

// mfklfTestPresets are the forklift presets that build each forklift truck style.
var mfklfTestPresets = map[string]string{"warehouse": "counterbalance", "reach": "high-bay", "telehandler": "telehandler"}

func TestMeshForkliftTruckAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name       string
		minSubmesh int
		expectMat  string
	}{
		{"warehouse", 10, "forklift_safety_orange"},
		{"reach", 11, "forklift_crimson_enamel"},
		{"telehandler", 10, "forklift_construction_yellow"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "forklift",
				"-preset", mfklfTestPresets[tc.name],
				"-lift", "0.35",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh forklift %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfklfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != mfklfTestPresets[tc.name] || !doc.Pallet || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.8 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mfklfBuild(mfklfOptions{
				Style:  tc.name,
				Width:  mfklfDefaultWidth,
				Depth:  mfklfDefaultDepth,
				Height: mfklfDefaultHeight,
				Lift:   0.35,
				Pallet: true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfklfBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshForkliftTruckVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	var out1, err1, out2, err2 bytes.Buffer
	if code := Run([]string{"gen", "mesh", "forklift", "-preset", "counterbalance", "-seed", "99", "-o", p1}, nil, &out1, &err1); code != ExitOK {
		t.Fatalf("det1 exit %d: %s", code, err1.String())
	}
	if code := Run([]string{"gen", "mesh", "forklift", "-preset", "counterbalance", "-seed", "99", "-o", p2}, nil, &out2, &err2); code != ExitOK {
		t.Fatalf("det2 exit %d: %s", code, err2.String())
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical seed")
	}
	if !strings.Contains(out1.String(), "preset=counterbalance") || !strings.Contains(out1.String(), "pallet=true") {
		t.Fatalf("unexpected plain stdout: %q", out1.String())
	}

	// -lift=0.95 raises overall height above -lift=0.0 across all styles.
	for _, style := range []string{"warehouse", "reach", "telehandler"} {
		_, lowRep, err := mfklfBuild(mfklfOptions{
			Style:  style,
			Width:  mfklfDefaultWidth,
			Depth:  mfklfDefaultDepth,
			Height: mfklfDefaultHeight,
			Lift:   0.0,
			Pallet: true,
			Lit:    true,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s low lift build: %v", style, err)
		}
		_, highRep, err := mfklfBuild(mfklfOptions{
			Style:  style,
			Width:  mfklfDefaultWidth,
			Depth:  mfklfDefaultDepth,
			Height: mfklfDefaultHeight,
			Lift:   0.95,
			Pallet: true,
			Lit:    true,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s high lift build: %v", style, err)
		}
		if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.5 {
			t.Fatalf("%s expected high lift maxY (%.3f) > low lift maxY (%.3f) + 0.5",
				style, highRep.BoundsMax[1], lowRep.BoundsMax[1])
		}
	}

	// -pallet=false removes wood & cardboard submeshes and reduces triangle count.
	_, withPallet, err := mfklfBuild(mfklfOptions{
		Style:  "warehouse",
		Width:  mfklfDefaultWidth,
		Depth:  mfklfDefaultDepth,
		Height: mfklfDefaultHeight,
		Lift:   0.2,
		Pallet: true,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("withPallet build: %v", err)
	}
	_, noPallet, err := mfklfBuild(mfklfOptions{
		Style:  "warehouse",
		Width:  mfklfDefaultWidth,
		Depth:  mfklfDefaultDepth,
		Height: mfklfDefaultHeight,
		Lift:   0.2,
		Pallet: false,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("noPallet build: %v", err)
	}
	if noPallet.Triangles >= withPallet.Triangles {
		t.Fatalf("expected -pallet=false tris (%d) < -pallet=true tris (%d)", noPallet.Triangles, withPallet.Triangles)
	}
	if noPallet.Submeshes != withPallet.Submeshes-2 {
		t.Fatalf("expected -pallet=false submeshes (%d) == withPallet (%d) - 2", noPallet.Submeshes, withPallet.Submeshes)
	}

	// -lit=false disables emissive values on worklight & beacon materials.
	builtUnlit, repUnlit, err := mfklfBuild(mfklfOptions{
		Style:  "reach",
		Width:  mfklfDefaultWidth,
		Depth:  mfklfDefaultDepth,
		Height: mfklfDefaultHeight,
		Lift:   0.2,
		Pallet: false,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", part.Material.Emissive, part.Material.Name)
		}
	}
}

func TestMeshForkliftTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "forklift", "-preset", "counterbalance"},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "extra.glb", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-lift", "-0.1", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-lift", "1.2", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "counterbalance", "-material", "steel-grey", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "telehandler", "-tilt-angle", "5", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "warehouse", "-pallet=false", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
