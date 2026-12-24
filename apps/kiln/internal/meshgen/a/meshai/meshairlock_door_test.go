package meshai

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

func TestMeshAirlockDoorStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		malkdStyleStarship,
		malkdStyleSubmarine,
		malkdStyleBunker,
	}

	seenFrameColor := make(map[[3]int]string)

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := malkdBuild(malkdOptions{
				Style:    style,
				Material: malkdDefaultMaterial,
				Width:    malkdDefaultWidth,
				Depth:    malkdDefaultDepth,
				Height:   malkdDefaultHeight,
				Open:     0.25,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("malkdBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 10 {
				t.Fatalf("expected 10 materials for lit %s, got %d (%v)", style, len(rep.Materials), rep.Materials)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for lit %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, style, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, style, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", style, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
						if math.IsNaN(nx) || math.IsInf(nx, 0) ||
							math.IsNaN(ny) || math.IsInf(ny, 0) ||
							math.IsNaN(nz) || math.IsInf(nz, 0) {
							t.Fatalf("non-finite normal in %s/%s: %+v", style, p.Material.Name, n)
						}
						nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s/%s: len=%v (%+v)", style, p.Material.Name, nLen, n)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s/%s: %+v", style, p.Material.Name, uv)
						}
					}
				}
			}

			// Verify each style produces a distinct frame hull color.
			col := built.Drawables[0].Parts[0].Material.BaseColor
			key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
			if prev, dup := seenFrameColor[key]; dup {
				t.Fatalf("style %s duplicated frame hull color of %s", style, prev)
			}
			seenFrameColor[key] = style

			// Verify exported GLB loads cleanly via gltf.Load.
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			if _, err := malkdWriteGLB(outPath, malkdOptions{
				Style:    style,
				Material: malkdDefaultMaterial,
				Width:    malkdDefaultWidth,
				Depth:    malkdDefaultDepth,
				Height:   malkdDefaultHeight,
				Open:     0.5,
				Lit:      true,
				Seed:     42,
			}); err != nil {
				t.Fatalf("malkdWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 10 {
				t.Fatalf("expected 10 GLB materials for %s, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshAirlockDoorOpenLitMaterialsAndDimensions(t *testing.T) {
	// -lit=true adds emissive indicator and beacon materials compared to -lit=false.
	_, repLit, err := malkdBuild(malkdOptions{
		Style: malkdStyleStarship, Material: malkdMatSteel, Width: 2.6, Depth: 0.7, Height: 2.8, Open: 0.0, Lit: true, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	_, repUnlit, err := malkdBuild(malkdOptions{
		Style: malkdStyleStarship, Material: malkdMatSteel, Width: 2.6, Depth: 0.7, Height: 2.8, Open: 0.0, Lit: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive to track -lit: lit=%t unlit=%t", repLit.HasEmissive, repUnlit.HasEmissive)
	}
	if len(repLit.Materials) != len(repUnlit.Materials)+2 || repLit.Triangles <= repUnlit.Triangles {
		t.Fatalf("expected -lit=true to add 2 emissive materials and triangles: lit=%+v unlit=%+v", repLit, repUnlit)
	}

	// Opening a hinged submarine or bunker door swings it outward toward +Z.
	for _, style := range []string{malkdStyleSubmarine, malkdStyleBunker} {
		_, repClosed, err := malkdBuild(malkdOptions{
			Style: style, Material: malkdMatNaval, Width: 2.4, Depth: 0.7, Height: 2.6, Open: 0.0, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, repOpen, err := malkdBuild(malkdOptions{
			Style: style, Material: malkdMatNaval, Width: 2.4, Depth: 0.7, Height: 2.6, Open: 1.0, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.5 {
			t.Fatalf("expected hinged %s door to swing outward along +Z: closedMaxZ=%.3f openMaxZ=%.3f",
				style, repClosed.BoundsMax[2], repOpen.BoundsMax[2])
		}
	}

	// Verify all 5 material presets produce distinct frame colors.
	mats := []string{malkdMatSteel, malkdMatTitanium, malkdMatNaval, malkdMatWeathered, malkdMatCeramic}
	seenMat := make(map[[3]int]string)
	for _, m := range mats {
		built, _, err := malkdBuild(malkdOptions{
			Style: malkdStyleBunker, Material: m, Width: 2.6, Depth: 0.7, Height: 2.8, Open: 0.0, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("material %s: %v", m, err)
		}
		col := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seenMat[key]; dup {
			t.Fatalf("material %s duplicated base color of %s", m, prev)
		}
		seenMat[key] = m
	}

	// Custom dimensions scale width, depth, and height proportionally while remaining grounded.
	_, repBig, err := malkdBuild(malkdOptions{
		Style: malkdStyleStarship, Material: malkdMatTitanium, Width: 4.0, Depth: 1.2, Height: 3.6, Open: 0.0, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs(repBig.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected custom-sized door grounded at y=0, got %v", repBig.BoundsMin)
	}
	spanX := repBig.BoundsMax[0] - repBig.BoundsMin[0]
	spanY := repBig.BoundsMax[1] - repBig.BoundsMin[1]
	spanZ := repBig.BoundsMax[2] - repBig.BoundsMin[2]
	if spanX < 3.9 || spanY < 3.5 || spanZ < 1.15 {
		t.Fatalf("unexpected custom spans: X=%.2f Y=%.2f Z=%.2f", spanX, spanY, spanZ)
	}
}

func TestMeshAirlockDoorDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := malkdOptions{
		Style:    malkdStyleSubmarine,
		Material: malkdMatNaval,
		Width:    2.5,
		Depth:    0.75,
		Height:   2.7,
		Open:     0.4,
		Lit:      true,
		Seed:     99,
	}
	if _, err := malkdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := malkdWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLBs, got lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshAirlockDoorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "starship.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "airlock",
		"-preset", "starship",
		"-material", "titanium",
		"-width", "2.8",
		"-depth", "0.8",
		"-height", "3.0",
		"-open", "0.6",
		"-lit=true",
		"-seed", "5",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airlock starship exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc malkdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "starship" || doc.Material != "titanium" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 10 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded airlock door, boundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for bunker unlit.
	outPlain := filepath.Join(dir, "bunker.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "airlock",
		"-preset", "bunker",
		"-material", "weathered",
		"-open", "0.35",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airlock bunker exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=bunker") ||
		!strings.Contains(stdout.String(), "material=weathered") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify -h shows help and exits ExitOK (not reserved by a flag).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "airlock", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airlock -h exit %d, stderr=%s", code, stderr.String())
	}
}

func TestMeshAirlockDoorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "airlock", "-preset", "starship"},
		{"gen", "mesh", "airlock", "-preset", "starship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "bunker", "-finish", "white", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "vault", "-material", "steel", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-material", "wood", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-width", "0", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "airlock", "-preset", "dogged-bulkhead", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
