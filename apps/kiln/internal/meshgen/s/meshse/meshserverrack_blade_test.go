package meshse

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

func TestMeshServerBladeStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		msvblStyleEnterprise,
		msvblStyleLiquid,
		msvblStyleMainframe,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := msvblOptions{
				Style:    style,
				Material: msvblDefaultMaterial,
				Width:    msvblDefaultWidth,
				Depth:    msvblDefaultDepth,
				Height:   msvblDefaultHeight,
				Blades:   msvblDefaultBlades,
				Open:     false,
				Lit:      true,
				Seed:     42,
			}
			built, rep, err := msvblBuild(opts)
			if err != nil {
				t.Fatalf("msvblBuild(%s) failed: %v", style, err)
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

			// Verify every part has valid indices, finite positions, unit normals, and finite UVs.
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

			// Verify exported GLB loads cleanly via gltf.Load.
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			if _, err := msvblWriteGLB(outPath, opts); err != nil {
				t.Fatalf("msvblWriteGLB(%s): %v", style, err)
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

func TestMeshServerBladeMaterialPresets(t *testing.T) {
	presets := []string{
		msvblMatObsidian,
		msvblMatTitanium,
		msvblMatCleanroom,
		msvblMatRetro,
	}
	seen := make(map[[3]int]string)
	for _, mat := range presets {
		built, _, err := msvblBuild(msvblOptions{
			Style:    msvblStyleEnterprise,
			Material: mat,
			Width:    msvblDefaultWidth,
			Depth:    msvblDefaultDepth,
			Height:   msvblDefaultHeight,
			Blades:   8,
			Open:     false,
			Lit:      true,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("msvblBuild(material=%s): %v", mat, err)
		}
		col := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seen[key]; dup {
			t.Fatalf("material preset %s duplicated chassis color of %s", mat, prev)
		}
		seen[key] = mat
	}
}

func TestMeshServerBladeOptionsBladesOpenLitAndDims(t *testing.T) {
	// -lit=true adds emissive LED geometry and 2 materials compared to -lit=false.
	_, repLit, err := msvblBuild(msvblOptions{
		Style: msvblStyleEnterprise, Material: msvblMatObsidian,
		Width: 0.80, Depth: 1.10, Height: 2.10, Blades: 12, Open: false, Lit: true, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	_, repUnlit, err := msvblBuild(msvblOptions{
		Style: msvblStyleEnterprise, Material: msvblMatObsidian,
		Width: 0.80, Depth: 1.10, Height: 2.10, Blades: 12, Open: false, Lit: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive lit=%t unlit=%t", repLit.HasEmissive, repUnlit.HasEmissive)
	}
	if repLit.Triangles <= repUnlit.Triangles || len(repLit.Materials) != len(repUnlit.Materials)+2 {
		t.Fatalf("expected -lit=true to add LED triangles and 2 materials: lit=%+v unlit=%+v", repLit, repUnlit)
	}

	// Higher -blades increases triangle count monotonically.
	_, repB4, err := msvblBuild(msvblOptions{
		Style: msvblStyleLiquid, Material: msvblMatTitanium,
		Width: 0.80, Depth: 1.10, Height: 2.10, Blades: 4, Open: false, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("blades=4: %v", err)
	}
	_, repB12, err := msvblBuild(msvblOptions{
		Style: msvblStyleLiquid, Material: msvblMatTitanium,
		Width: 0.80, Depth: 1.10, Height: 2.10, Blades: 12, Open: false, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("blades=12: %v", err)
	}
	_, repB24, err := msvblBuild(msvblOptions{
		Style: msvblStyleLiquid, Material: msvblMatTitanium,
		Width: 0.80, Depth: 1.10, Height: 2.10, Blades: 24, Open: false, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("blades=24: %v", err)
	}
	if !(repB4.Triangles < repB12.Triangles && repB12.Triangles < repB24.Triangles) {
		t.Fatalf("expected triangles to grow with -blades: 4=%d 12=%d 24=%d", repB4.Triangles, repB12.Triangles, repB24.Triangles)
	}

	// -open=true swings the front door outward (+Z and -X).
	_, repClosed, err := msvblBuild(msvblOptions{
		Style: msvblStyleMainframe, Material: msvblMatRetro,
		Width: 0.85, Depth: 1.00, Height: 2.00, Blades: 8, Open: false, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("open=false: %v", err)
	}
	_, repOpen, err := msvblBuild(msvblOptions{
		Style: msvblStyleMainframe, Material: msvblMatRetro,
		Width: 0.85, Depth: 1.00, Height: 2.00, Blades: 8, Open: true, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("open=true: %v", err)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.30 {
		t.Fatalf("expected open door to extend +Z bounds: closed=%v open=%v", repClosed.BoundsMax, repOpen.BoundsMax)
	}
	if repOpen.BoundsMin[0] >= repClosed.BoundsMin[0]-0.10 {
		t.Fatalf("expected open door (108 deg) to extend -X bounds: closed=%v open=%v", repClosed.BoundsMin, repOpen.BoundsMin)
	}
	if math.Abs(repOpen.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected open cabinet grounded at y=0, got %v", repOpen.BoundsMin)
	}

	// Custom dimensions scale width, depth, and height proportionally.
	_, repBig, err := msvblBuild(msvblOptions{
		Style: msvblStyleEnterprise, Material: msvblMatCleanroom,
		Width: 1.20, Depth: 1.40, Height: 2.60, Blades: 16, Open: false, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	spanX := repBig.BoundsMax[0] - repBig.BoundsMin[0]
	spanY := repBig.BoundsMax[1] - repBig.BoundsMin[1]
	spanZ := repBig.BoundsMax[2] - repBig.BoundsMin[2]
	if spanX < 1.18 || spanZ < 1.38 || spanY < 2.55 {
		t.Fatalf("unexpected custom spans: X=%.2f Y=%.2f Z=%.2f", spanX, spanY, spanZ)
	}
}

func TestMeshServerBladeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msvblOptions{
		Style:    msvblStyleLiquid,
		Material: msvblMatTitanium,
		Width:    0.85,
		Depth:    1.15,
		Height:   2.20,
		Blades:   14,
		Open:     true,
		Lit:      true,
		Seed:     1337,
	}
	if _, err := msvblWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msvblWriteGLB(outB, opts); err != nil {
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

func TestMeshServerBladeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "liquid.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "serverrack",
		"-preset", "liquid",
		"-material", "titanium",
		"-width", "0.85",
		"-depth", "1.15",
		"-height", "2.20",
		"-units", "10",
		"-door-open-angle", "108",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh serverrack liquid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msvblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "liquid" || doc.Material != "titanium" || doc.Blades != 10 ||
		!doc.Open || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 10 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded cabinet, boundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for mainframe unlit.
	outPlain := filepath.Join(dir, "mainframe.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "serverrack",
		"-preset", "mainframe",
		"-material", "retro",
		"-units", "8",
		"-door-open-angle", "0",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh serverrack mainframe exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "style=mainframe") ||
		!strings.Contains(stdout.String(), "material=retro") ||
		!strings.Contains(stdout.String(), "blades=8") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshServerBladeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "serverrack"},
		{"gen", "mesh", "serverrack", "extra.glb", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-material", "wood", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-width", "0", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-units", "2", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-units", "30", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestMeshServerBladeFlagsRejectedElsewhere(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "serverrack", "-preset", "enterprise", "-door-open-angle", "45", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "liquid", "-cables=false", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "mainframe", "-led-a-color", "#ff0000", "-o", outPath},
		{"gen", "mesh", "serverrack", "-preset", "datacenter", "-material", "titanium", "-o", outPath},
		{"gen", "mesh", "serverrack", "-lit=false", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
