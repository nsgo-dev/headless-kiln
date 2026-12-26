package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFlagAllStyles(t *testing.T) {
	styles := []struct {
		name      string
		wantFlagW float64
		wantFlagH float64
	}{
		{"flagpole", 1.4, 0.9},
		{"banner", 0.8, 1.8},
		{"pennant", 1.4, 0.9},
		{"tapestry", 0.8, 1.8},
		{"stand", 0.8, 1.8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFlagOptions()
			opts.Style = tc.name
			opts.WindColors = true

			built, rep, err := BuildMeshFlag(opts)
			if err != nil {
				t.Fatalf("BuildMeshFlag(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Submeshes != 2 || rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if math.Abs(rep.FlagWidth-tc.wantFlagW) > 1e-6 || math.Abs(rep.FlagHeight-tc.wantFlagH) > 1e-6 {
				t.Fatalf("style %s: got flag (%g x %g), want (%g x %g)", tc.name, rep.FlagWidth, rep.FlagHeight, tc.wantFlagW, tc.wantFlagH)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("style %s: expected grounded BoundsMin[1]==0, got %g", tc.name, rep.BoundsMin[1])
			}
			if len(built.Drawables) != 2 {
				t.Fatalf("style %s: expected 2 drawables, got %d", tc.name, len(built.Drawables))
			}

			// Verify unit normals and valid indices on both submeshes.
			for di, d := range built.Drawables {
				if len(d.Parts) != 1 {
					t.Fatalf("drawable %d: expected 1 part, got %d", di, len(d.Parts))
				}
				mesh := d.Parts[0].Mesh
				if len(mesh.Positions) == 0 || len(mesh.Normals) != len(mesh.Positions) || len(mesh.UVs) != len(mesh.Positions) {
					t.Fatalf("drawable %d: mismatched attribute lengths pos=%d norm=%d uv=%d", di, len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
				}
				for vi, n := range mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-4 {
						t.Fatalf("drawable %d vert %d: normal not unit length (%g)", di, vi, nLen)
					}
				}
				for _, idx := range mesh.Indices {
					if int(idx) >= len(mesh.Positions) {
						t.Fatalf("drawable %d: index %d out of range (%d)", di, idx, len(mesh.Positions))
					}
				}
			}

			// Verify cloth material is DoubleSided and UVs span [0, 1]^2.
			clothPart := built.Drawables[1].Parts[0]
			if clothPart.Material.Name != "flag_cloth" || !clothPart.Material.DoubleSided {
				t.Fatalf("style %s: expected DoubleSided flag_cloth material, got %+v", tc.name, clothPart.Material)
			}
			uMin, uMax := float32(1e9), float32(-1e9)
			vMin, vMax := float32(1e9), float32(-1e9)
			for _, uv := range clothPart.Mesh.UVs {
				if uv.X < uMin {
					uMin = uv.X
				}
				if uv.X > uMax {
					uMax = uv.X
				}
				if uv.Y < vMin {
					vMin = uv.Y
				}
				if uv.Y > vMax {
					vMax = uv.Y
				}
			}
			if uMin < -1e-6 || uMax > 1+1e-6 || vMin < -1e-6 || vMax > 1+1e-6 {
				t.Fatalf("style %s: UVs out of [0,1]^2: U=[%g,%g] V=[%g,%g]", tc.name, uMin, uMax, vMin, vMax)
			}
			if math.Abs(float64(uMin)) > 1e-5 || math.Abs(float64(uMax-1)) > 1e-5 ||
				math.Abs(float64(vMin)) > 1e-5 || math.Abs(float64(vMax-1)) > 1e-5 {
				t.Fatalf("style %s: UVs should span [0,1]^2, got U=[%g,%g] V=[%g,%g]", tc.name, uMin, uMax, vMin, vMax)
			}

			// GLB round-trip via gltf.Load.
			outPath := filepath.Join(dir, tc.name+".glb")
			writeRep, err := WriteMeshFlagGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshFlagGLB(%s): %v", tc.name, err)
			}
			if writeRep.Output != outPath || writeRep.Submeshes != 2 {
				t.Fatalf("unexpected write report: %+v", writeRep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Meshes) != 2 || len(g.Materials) != 2 {
				t.Fatalf("style %s: expected 2 glTF meshes and 2 materials, got meshes=%d mats=%d", tc.name, len(g.Meshes), len(g.Materials))
			}
			foundClothColor := false
			foundDoubleSided := false
			for _, mat := range g.Materials {
				if mat.Name == "flag_cloth" && mat.DoubleSided {
					foundDoubleSided = true
				}
			}
			for _, m := range g.Meshes {
				for _, prim := range m.Primitives {
					if _, ok := prim.Attributes["COLOR_0"]; ok {
						foundClothColor = true
					}
				}
			}
			if !foundDoubleSided {
				t.Fatalf("style %s: expected doubleSided flag_cloth material in glTF", tc.name)
			}
			if !foundClothColor {
				t.Fatalf("style %s: expected COLOR_0 attribute on cloth mesh in glTF", tc.name)
			}
		})
	}
}

func TestMeshFlagWaveAndWindColors(t *testing.T) {
	for _, style := range []string{"flagpole", "banner", "pennant", "tapestry", "stand"} {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFlagOptions()
			opts.Style = style
			opts.WaveAmp = 0.2
			opts.WindColors = true

			built, _, err := BuildMeshFlag(opts)
			if err != nil {
				t.Fatalf("BuildMeshFlag(%s): %v", style, err)
			}
			cloth := built.Drawables[1].Parts[0]
			if len(cloth.VertexColors) != len(cloth.Mesh.Positions) {
				t.Fatalf("expected %d vertex colors, got %d", len(cloth.Mesh.Positions), len(cloth.VertexColors))
			}

			pinnedCount := 0
			freeCount := 0
			maxFreeAbsZ := 0.0
			for i, p := range cloth.Mesh.Positions {
				w := float64(cloth.VertexColors[i].X)
				if w < -1e-6 || w > 1+1e-6 {
					t.Fatalf("vert %d: wind weight out of [0,1]: %g", i, w)
				}
				if w <= 1e-6 {
					pinnedCount++
					if math.Abs(float64(p.Z)) > 1e-6 {
						t.Fatalf("style %s vert %d: pinned edge must stay at z==0, got z=%g", style, i, p.Z)
					}
				}
				if w >= 1.0-1e-6 {
					freeCount++
					if az := math.Abs(float64(p.Z)); az > maxFreeAbsZ {
						maxFreeAbsZ = az
					}
				}
			}
			if pinnedCount == 0 || freeCount == 0 {
				t.Fatalf("style %s: expected both pinned (w=0) and free (w=1) vertices, got pinned=%d free=%d", style, pinnedCount, freeCount)
			}
			if maxFreeAbsZ < 0.05 {
				t.Fatalf("style %s: expected non-zero Z displacement on free edge with WaveAmp=0.2, got max|z|=%g", style, maxFreeAbsZ)
			}
		})
	}

	// WindColors=false omits vertex colors and COLOR_0.
	opts := DefaultMeshFlagOptions()
	opts.WindColors = false
	built, rep, err := BuildMeshFlag(opts)
	if err != nil {
		t.Fatalf("BuildMeshFlag(windColors=false): %v", err)
	}
	if rep.WindColors {
		t.Fatalf("expected WindColors=false in report")
	}
	if len(built.Drawables[1].Parts[0].VertexColors) != 0 {
		t.Fatalf("expected no vertex colors when WindColors=false")
	}
}

func TestMeshFlagDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshFlagOptions()
	opts.Style = "banner"
	opts.WaveAmp = 0.18

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshFlagGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshFlagGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshFlagInvalidOptions(t *testing.T) {
	bad := []MeshFlagOptions{
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.Style = "sail"; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.Height = 0; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.Height = -2; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.FlagWidth = -0.5; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.FlagHeight = -0.5; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.WaveAmp = -0.1; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.WaveAmp = 1.5; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.PoleColor = "xyz"; return o }(),
		func() MeshFlagOptions { o := DefaultMeshFlagOptions(); o.ClothColor = "#1234"; return o }(),
	}
	for i, opts := range bad {
		if _, _, err := BuildMeshFlag(opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := WriteMeshFlagGLB("", DefaultMeshFlagOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
