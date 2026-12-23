package meshpy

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

func TestMeshPylonSciFiStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	expectedMats := []string{
		"pylon_hull",
		"pylon_trim",
		"pylon_frame",
		"pylon_conduit",
		"pylon_hazard",
		"pylon_energy_core",
		"pylon_status_accent",
	}

	styles := []string{"alien", "relay", "cyber"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "pylonscifi",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh pylonscifi %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mpylsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != len(doc.Materials) {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, doc)
			}
			for _, wantMat := range expectedMats {
				if !mpylsHasMat(doc.Materials, wantMat) {
					t.Fatalf("style %s missing expected material %q in %v", style, wantMat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 4.0 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			// Verify GLB loads cleanly via gltf.Load.
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mpylsBuildModel(mpylsOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mpylsBuildModel %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid counts verts=%d indices=%d", style, part.Material.Name, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute length mismatch", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mpylsVec3Finite(v.X, v.Y, v.Z) {
							t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !mpylsVec2Finite(uv.X, uv.Y) {
							t.Fatalf("%s part %s non-finite UV %v", style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						if !mpylsVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("%s part %s non-finite normal %v", style, part.Material.Name, n)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, l)
						}
					}
					if part.Material.Name == "pylon_energy_core" || part.Material.Name == "pylon_status_accent" {
						e := part.Material.Emissive
						if e.X <= 0 && e.Y <= 0 && e.Z <= 0 {
							t.Fatalf("%s %s material must be emissive when lit=true, got %+v", style, part.Material.Name, e)
						}
					}
				}
			}
		})
	}

	// Plain text output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "pylonscifi", "-style", "relay", "-o", outPlain}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=relay") || !strings.Contains(stdout.String(), "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPylonSciFiLitToggleAndDimensions(t *testing.T) {
	for _, style := range []string{"alien", "relay", "cyber"} {
		litBuilt, litRep, err := mpylsBuildModel(mpylsOptions{
			Style: style,
			Lit:   true,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		dimBuilt, dimRep, err := mpylsBuildModel(mpylsOptions{
			Style: style,
			Lit:   false,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if dimRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s expected unlit tris (%d) < lit tris (%d)", style, dimRep.Triangles, litRep.Triangles)
		}
		for _, part := range litBuilt.Drawables[0].Parts {
			if part.Material.Name == "pylon_energy_core" {
				if part.Material.Emissive.X == 0 && part.Material.Emissive.Y == 0 && part.Material.Emissive.Z == 0 {
					t.Fatalf("%s lit core should be emissive", style)
				}
			}
		}
		for _, part := range dimBuilt.Drawables[0].Parts {
			if part.Material.Name == "pylon_energy_core" || part.Material.Name == "pylon_status_accent" {
				if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
					t.Fatalf("%s unlit %s should have zero emissive, got %+v", style, part.Material.Name, part.Material.Emissive)
				}
			}
		}
	}

	// Custom dimensions (-width, -depth, -height) scale bounds proportionally.
	_, smallRep, err := mpylsBuildModel(mpylsOptions{
		Style:  "cyber",
		Width:  1.4,
		Depth:  1.4,
		Height: 3.2,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("small cyber build: %v", err)
	}
	_, largeRep, err := mpylsBuildModel(mpylsOptions{
		Style:  "cyber",
		Width:  3.6,
		Depth:  3.4,
		Height: 8.5,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("large cyber build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	smallSpanZ := smallRep.BoundsMax[2] - smallRep.BoundsMin[2]
	largeSpanZ := largeRep.BoundsMax[2] - largeRep.BoundsMin[2]
	if largeSpanX <= smallSpanX+1.5 {
		t.Fatalf("expected wider X span: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeSpanZ <= smallSpanZ+1.2 {
		t.Fatalf("expected deeper Z span: small=%.3f large=%.3f", smallSpanZ, largeSpanZ)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1]+4.0 {
		t.Fatalf("expected taller Y height: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
	if math.Abs(smallRep.BoundsMin[1]) > 1e-5 || math.Abs(largeRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded custom bounds: small=%v large=%v", smallRep.BoundsMin, largeRep.BoundsMin)
	}
}

func TestMeshPylonSciFiDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mpylsOptions{
		Style: "alien",
		Lit:   true,
		Seed:  77,
	}
	if _, err := mpylsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpylsWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("gen mesh pylonscifi output is not byte-for-byte deterministic")
	}
}

func TestMeshPylonSciFiUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pylonscifi"},
		{"gen", "mesh", "pylonscifi", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-width", "99", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "pylonscifi", "-height", "50", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mpylsHasMat(mats []string, target string) bool {
	for _, m := range mats {
		if m == target {
			return true
		}
	}
	return false
}

func mpylsVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}

func mpylsVec2Finite(x, y float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0)
}
