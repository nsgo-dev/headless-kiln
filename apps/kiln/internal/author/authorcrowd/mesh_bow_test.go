package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mbowTestCheckMeshGeometry(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("unexpected built scene structure")
	}
	for _, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("part %q has empty geometry", part.Material.Name)
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("part %q attribute mismatch: pos=%d nrm=%d uv=%d",
				part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("part %q index count %d not divisible by 3", part.Material.Name, len(m.Indices))
		}
		for i, n := range m.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("part %q normal[%d] not unit length: len=%v n=%+v", part.Material.Name, i, l, n)
			}
			uv := m.UVs[i]
			if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
				uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
				t.Fatalf("part %q uv[%d] out of [0,1]: %+v", part.Material.Name, i, uv)
			}
		}
		// Verify outward winding agrees with vertex normals on non-degenerate triangles.
		var aligned, inverted int
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("part %q triangle index out of range: (%d,%d,%d) >= %d",
					part.Material.Name, i0, i1, i2, len(m.Positions))
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			fn := math3d.Vec3{
				X: e1.Y*e2.Z - e1.Z*e2.Y,
				Y: e1.Z*e2.X - e1.X*e2.Z,
				Z: e1.X*e2.Y - e1.Y*e2.X,
			}
			fl := math.Sqrt(float64(fn.X*fn.X + fn.Y*fn.Y + fn.Z*fn.Z))
			if fl < 1e-9 {
				continue
			}
			avgN := math3d.Vec3{
				X: m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X,
				Y: m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y,
				Z: m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z,
			}
			dot := float64(fn.X*avgN.X + fn.Y*avgN.Y + fn.Z*avgN.Z)
			if dot >= 0 {
				aligned++
			} else {
				inverted++
			}
		}
		if inverted > 0 {
			t.Fatalf("part %q has %d inverted triangles (out of %d non-degenerate)", part.Material.Name, inverted, aligned+inverted)
		}
	}
}

func TestMeshBowAllStyles(t *testing.T) {
	styles := []MeshBowStyle{
		MeshBowStyleRecurve,
		MeshBowStyleLongbow,
		MeshBowStyleCompound,
		MeshBowStyleCrossbow,
		MeshBowStyleSciFi,
	}
	dir := t.TempDir()

	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshBowOptions()
			opts.Style = st
			built, rep, err := BuildMeshBow(opts)
			if err != nil {
				t.Fatalf("BuildMeshBow(%s): %v", st, err)
			}
			mbowTestCheckMeshGeometry(t, built)

			if rep.Style != string(st) {
				t.Fatalf("Style = %q, want %q", rep.Style, st)
			}
			wantLen := mbowDefaultBowLength
			if st == MeshBowStyleCrossbow {
				wantLen = mbowDefaultCrossbowLength
			}
			if math.Abs(rep.Length-wantLen) > 1e-6 {
				t.Fatalf("Length = %v, want %v", rep.Length, wantLen)
			}
			if len(rep.Materials) < 4 {
				t.Fatalf("Materials = %v, want at least 4 PBR slots", rep.Materials)
			}

			// Grip-centered origin check: origin (0,0,0) lies inside the bounding box.
			for axis := range 3 {
				if !(rep.BoundsMin[axis] < 0 && rep.BoundsMax[axis] > 0) {
					t.Fatalf("axis %d not grip-centered around 0: [%v, %v]", axis, rep.BoundsMin[axis], rep.BoundsMax[axis])
				}
			}

			// Sci-Fi bow must have emissive plasma string/conduits.
			if st == MeshBowStyleSciFi {
				foundEmissive := false
				for _, part := range built.Drawables[0].Parts {
					if part.Material.Name == "bow_string" {
						em := part.Material.Emissive
						if em.X > 0 || em.Y > 0 || em.Z > 0 {
							foundEmissive = true
						}
					}
				}
				if !foundEmissive {
					t.Fatalf("scifi bow_string material has zero emissive")
				}
			}

			// GLB export & gltf.Load round-trip.
			outPath := filepath.Join(dir, string(st)+".glb")
			wrep, err := WriteMeshBowGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBowGLB(%s): %v", st, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wrep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("decoded glb meshes=%d mats=%d, want mats=%d",
					len(parsed.Meshes), len(parsed.Materials), len(rep.Materials))
			}
		})
	}
}

func TestMeshBowDrawPose(t *testing.T) {
	verticalStyles := []MeshBowStyle{
		MeshBowStyleRecurve,
		MeshBowStyleLongbow,
		MeshBowStyleCompound,
		MeshBowStyleSciFi,
	}
	for _, st := range verticalStyles {
		t.Run(string(st), func(t *testing.T) {
			restOpts := DefaultMeshBowOptions()
			restOpts.Style = st
			restOpts.Draw = 0.0
			_, restRep, err := BuildMeshBow(restOpts)
			if err != nil {
				t.Fatalf("rest BuildMeshBow: %v", err)
			}

			drawOpts := restOpts
			drawOpts.Draw = 0.8
			drawBuilt, drawRep, err := BuildMeshBow(drawOpts)
			if err != nil {
				t.Fatalf("draw BuildMeshBow: %v", err)
			}
			mbowTestCheckMeshGeometry(t, drawBuilt)

			restZExtent := restRep.BoundsMax[2] - restRep.BoundsMin[2]
			drawZExtent := drawRep.BoundsMax[2] - drawRep.BoundsMin[2]
			if drawZExtent <= restZExtent+0.25 {
				t.Fatalf("draw=0.8 Z-extent %v not significantly larger than draw=0 Z-extent %v", drawZExtent, restZExtent)
			}
			if drawRep.BoundsMin[2] >= restRep.BoundsMin[2]-0.25 {
				t.Fatalf("draw=0.8 BoundsMin[2] %v did not pull back from rest %v", drawRep.BoundsMin[2], restRep.BoundsMin[2])
			}
			if drawRep.NockPos[2] >= restRep.NockPos[2]-0.25 {
				t.Fatalf("draw=0.8 NockPos[2] %v did not pull back from rest %v", drawRep.NockPos[2], restRep.NockPos[2])
			}
		})
	}

	// Crossbow draw pulls the string nock point backward along the bolt rail (-Z).
	t.Run("crossbow", func(t *testing.T) {
		restOpts := DefaultMeshBowOptions()
		restOpts.Style = MeshBowStyleCrossbow
		restOpts.Draw = 0.0
		_, restRep, err := BuildMeshBow(restOpts)
		if err != nil {
			t.Fatalf("rest crossbow: %v", err)
		}
		drawOpts := restOpts
		drawOpts.Draw = 0.8
		drawBuilt, drawRep, err := BuildMeshBow(drawOpts)
		if err != nil {
			t.Fatalf("draw crossbow: %v", err)
		}
		mbowTestCheckMeshGeometry(t, drawBuilt)
		if drawRep.NockPos[2] >= restRep.NockPos[2]-0.10 {
			t.Fatalf("crossbow draw=0.8 NockPos[2] %v did not pull back from rest %v", drawRep.NockPos[2], restRep.NockPos[2])
		}
	})
}

func TestMeshBowArrowToggle(t *testing.T) {
	for _, st := range []MeshBowStyle{MeshBowStyleRecurve, MeshBowStyleCrossbow, MeshBowStyleSciFi} {
		t.Run(string(st), func(t *testing.T) {
			noArrow := DefaultMeshBowOptions()
			noArrow.Style = st
			noArrow.Draw = 0.5
			noArrow.Arrow = false
			_, repNo, err := BuildMeshBow(noArrow)
			if err != nil {
				t.Fatalf("BuildMeshBow(no arrow): %v", err)
			}

			withArrow := noArrow
			withArrow.Arrow = true
			builtYes, repYes, err := BuildMeshBow(withArrow)
			if err != nil {
				t.Fatalf("BuildMeshBow(with arrow): %v", err)
			}
			mbowTestCheckMeshGeometry(t, builtYes)

			if repYes.Triangles <= repNo.Triangles {
				t.Fatalf("with arrow tris=%d, want > %d", repYes.Triangles, repNo.Triangles)
			}
			if len(repYes.Materials) != len(repNo.Materials)+3 {
				t.Fatalf("with arrow materials=%v, want 3 extra arrow materials over %v", repYes.Materials, repNo.Materials)
			}
		})
	}
}

func TestMeshBowDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshBowOptions()
	opts.Style = MeshBowStyleCompound
	opts.Draw = 0.6
	opts.Arrow = true
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshBowGLB(p1, opts); err != nil {
		t.Fatalf("WriteMeshBowGLB 1: %v", err)
	}
	if _, err := WriteMeshBowGLB(p2, opts); err != nil {
		t.Fatalf("WriteMeshBowGLB 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("identical options produced non-deterministic GLB bytes")
	}

	opts.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshBowGLB(p3, opts); err != nil {
		t.Fatalf("WriteMeshBowGLB 3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read p3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshBowValidation(t *testing.T) {
	cases := []struct {
		name string
		opts MeshBowOptions
	}{
		{"unknown style", MeshBowOptions{Style: "trebuchet"}},
		{"negative length", MeshBowOptions{Style: MeshBowStyleRecurve, Length: -1}},
		{"nan length", MeshBowOptions{Style: MeshBowStyleRecurve, Length: math.NaN()}},
		{"draw below zero", MeshBowOptions{Style: MeshBowStyleRecurve, Draw: -0.1}},
		{"draw above one", MeshBowOptions{Style: MeshBowStyleRecurve, Draw: 1.1}},
		{"nan draw", MeshBowOptions{Style: MeshBowStyleRecurve, Draw: math.NaN()}},
		{"bad limb color", MeshBowOptions{Style: MeshBowStyleRecurve, LimbColor: "#123"}},
		{"bad grip color", MeshBowOptions{Style: MeshBowStyleRecurve, GripColor: "zzzzzz"}},
		{"bad string color", MeshBowOptions{Style: MeshBowStyleRecurve, StringColor: "#12345G"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBow(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshBowGLB("   ", DefaultMeshBowOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
