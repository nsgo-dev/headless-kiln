package authormeshbook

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

func mtrcTestVerifyBuilt(t *testing.T, label string, built *scenemodel.Built, rep MeshTorchReport) {
	t.Helper()
	if rep.Vertices == 0 || rep.Triangles == 0 || rep.Submeshes == 0 {
		t.Fatalf("%s: empty torch mesh: %+v", label, rep)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
		t.Fatalf("%s: unexpected drawable/parts count: drawables=%d parts=%d report=%d",
			label, len(built.Drawables), len(built.Drawables[0].Parts), rep.Submeshes)
	}

	foundEmissive := false
	for _, p := range built.Drawables[0].Parts {
		m := p.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("%s/%s: invalid mesh counts pos=%d idx=%d", label, p.Material.Name, len(m.Positions), len(m.Indices))
		}
		if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("%s/%s: attribute mismatch pos=%d nrm=%d uv=%d",
				label, p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		for i, v := range m.Positions {
			if !mtrcIsFinite(float64(v.X)) || !mtrcIsFinite(float64(v.Y)) || !mtrcIsFinite(float64(v.Z)) {
				t.Fatalf("%s/%s: non-finite position at %d: %+v", label, p.Material.Name, i, v)
			}
		}
		for i, n := range m.Normals {
			if !mtrcIsFinite(float64(n.X)) || !mtrcIsFinite(float64(n.Y)) || !mtrcIsFinite(float64(n.Z)) {
				t.Fatalf("%s/%s: non-finite normal at %d: %+v", label, p.Material.Name, i, n)
			}
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", label, p.Material.Name, i, l, n)
			}
		}
		for i, uv := range m.UVs {
			if !mtrcIsFinite(float64(uv.X)) || !mtrcIsFinite(float64(uv.Y)) {
				t.Fatalf("%s/%s: non-finite UV at %d: %+v", label, p.Material.Name, i, uv)
			}
		}
		// Check triangle index validity and outward winding agreement with vertex normals.
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("%s/%s: out-of-range triangle index at %d", label, p.Material.Name, ti)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			gn := mtrcCross(mtrcVecSub(p1, p0), mtrcVecSub(p2, p0))
			area2 := math.Sqrt(float64(gn.X*gn.X + gn.Y*gn.Y + gn.Z*gn.Z))
			if area2 < 1e-9 {
				continue
			}
			avgN := math3d.Vec3{
				X: m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X,
				Y: m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y,
				Z: m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z,
			}
			dot := float64(gn.X*avgN.X + gn.Y*avgN.Y + gn.Z*avgN.Z)
			if dot < -1e-6*area2 {
				t.Fatalf("%s/%s: inverted winding at tri %d: dot=%v area2=%v", label, p.Material.Name, ti/3, dot, area2)
			}
		}
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			foundEmissive = true
		}
	}

	if foundEmissive != rep.HasEmissive {
		t.Fatalf("%s: HasEmissive=%v, found=%v", label, rep.HasEmissive, foundEmissive)
	}
	if rep.Lit && !rep.HasEmissive {
		t.Fatalf("%s: lit torch must have an emissive flame/crystal material", label)
	}
	if !rep.Lit && rep.HasEmissive {
		t.Fatalf("%s: unlit torch must not have emissive materials", label)
	}
}

func TestMeshTorchAllStyles(t *testing.T) {
	styles := []struct {
		name      string
		bracket   bool
		wantLen   float64
		checkFunc func(t *testing.T, rep MeshTorchReport)
	}{
		{
			name:    "sconce",
			bracket: true,
			wantLen: 0.65,
			checkFunc: func(t *testing.T, rep MeshTorchReport) {
				if math.Abs(rep.BoundsMin[2]) > 1e-4 {
					t.Fatalf("sconce wall plate should sit flush at Z=0, got BoundsMin[2]=%v", rep.BoundsMin[2])
				}
			},
		},
		{
			name:    "handheld",
			bracket: false,
			wantLen: 0.65,
			checkFunc: func(t *testing.T, rep MeshTorchReport) {
				if rep.BoundsMin[1] >= -0.15 || rep.BoundsMax[1] <= 0.35 {
					t.Fatalf("handheld should be grip-centered around Y=0, got Y=[%v, %v]", rep.BoundsMin[1], rep.BoundsMax[1])
				}
			},
		},
		{
			name:    "cage",
			bracket: true,
			wantLen: 0.65,
			checkFunc: func(t *testing.T, rep MeshTorchReport) {
				if math.Abs(rep.BoundsMin[2]) > 1e-4 {
					t.Fatalf("cage with bracket should sit flush at Z=0, got BoundsMin[2]=%v", rep.BoundsMin[2])
				}
			},
		},
		{
			name:    "tiki",
			bracket: false,
			wantLen: 1.50,
			checkFunc: func(t *testing.T, rep MeshTorchReport) {
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("tiki stake should start at Y=0, got BoundsMin[1]=%v", rep.BoundsMin[1])
				}
				if rep.BoundsMax[1] < 1.5 {
					t.Fatalf("tiki total height should exceed 1.5m, got %v", rep.BoundsMax[1])
				}
			},
		},
		{
			name:    "arcane",
			bracket: false,
			wantLen: 0.65,
			checkFunc: func(t *testing.T, rep MeshTorchReport) {
				if rep.Submeshes < 3 {
					t.Fatalf("arcane lit torch should have at least 3 submeshes, got %d", rep.Submeshes)
				}
			},
		},
	}

	dir := t.TempDir()
	for _, sc := range styles {
		t.Run(sc.name, func(t *testing.T) {
			opts := DefaultMeshTorchOptions()
			opts.Style = sc.name
			opts.Bracket = sc.bracket

			built, rep, err := BuildMeshTorch(opts)
			if err != nil {
				t.Fatalf("BuildMeshTorch(%s) failed: %v", sc.name, err)
			}
			if rep.Style != sc.name {
				t.Fatalf("style=%q, want %q", rep.Style, sc.name)
			}
			if math.Abs(rep.Length-sc.wantLen) > 1e-6 {
				t.Fatalf("length=%v, want %v", rep.Length, sc.wantLen)
			}
			mtrcTestVerifyBuilt(t, sc.name, built, rep)
			sc.checkFunc(t, rep)

			// Verify GLB export and gltf.Load round-trip.
			outPath := filepath.Join(dir, sc.name+".glb")
			wrep, err := WriteMeshTorchGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTorchGLB(%s) failed: %v", sc.name, err)
			}
			if wrep.Output != outPath || wrep.Triangles != rep.Triangles {
				t.Fatalf("write report mismatch: %+v vs %+v", wrep, rep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			gdoc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", sc.name, err)
			}
			if len(gdoc.Materials) != rep.Submeshes {
				t.Fatalf("%s: gltf materials=%d, want %d", sc.name, len(gdoc.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshTorchLitAndBracketToggles(t *testing.T) {
	styles := []string{"sconce", "handheld", "cage", "tiki", "arcane"}
	for _, style := range styles {
		t.Run(style+"/lit", func(t *testing.T) {
			litOpts := DefaultMeshTorchOptions()
			litOpts.Style = style
			litOpts.Lit = true
			litBuilt, litRep, err := BuildMeshTorch(litOpts)
			if err != nil {
				t.Fatalf("lit build failed: %v", err)
			}
			mtrcTestVerifyBuilt(t, style+"-lit", litBuilt, litRep)

			unlitOpts := litOpts
			unlitOpts.Lit = false
			unlitBuilt, unlitRep, err := BuildMeshTorch(unlitOpts)
			if err != nil {
				t.Fatalf("unlit build failed: %v", err)
			}
			mtrcTestVerifyBuilt(t, style+"-unlit", unlitBuilt, unlitRep)

			if litRep.Triangles <= unlitRep.Triangles {
				t.Fatalf("%s: expected lit tris (%d) > unlit tris (%d)", style, litRep.Triangles, unlitRep.Triangles)
			}
		})

		t.Run(style+"/bracket", func(t *testing.T) {
			withOpts := DefaultMeshTorchOptions()
			withOpts.Style = style
			withOpts.Bracket = true
			withBuilt, withRep, err := BuildMeshTorch(withOpts)
			if err != nil {
				t.Fatalf("bracket=true build failed: %v", err)
			}
			mtrcTestVerifyBuilt(t, style+"-bracket", withBuilt, withRep)

			noOpts := withOpts
			noOpts.Bracket = false
			noBuilt, noRep, err := BuildMeshTorch(noOpts)
			if err != nil {
				t.Fatalf("bracket=false build failed: %v", err)
			}
			mtrcTestVerifyBuilt(t, style+"-nobracket", noBuilt, noRep)

			if withRep.Triangles == noRep.Triangles && withRep.BoundsMin == noRep.BoundsMin {
				t.Fatalf("%s: bracket toggle had no effect on geometry", style)
			}
		})
	}
}

func TestMeshTorchDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTorchOptions()
	opts.Style = "sconce"
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshTorchGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshTorchGLB(p2, opts); err != nil {
		t.Fatalf("write b: %v", err)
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
		t.Fatalf("same seed produced non-identical GLB output")
	}

	optsDiff := opts
	optsDiff.Seed = 999
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshTorchGLB(p3, optsDiff); err != nil {
		t.Fatalf("write c: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshTorchValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTorchOptions)
	}{
		{"unknown style", func(o *MeshTorchOptions) { o.Style = "plasma" }},
		{"negative length", func(o *MeshTorchOptions) { o.Length = -1 }},
		{"too short length", func(o *MeshTorchOptions) { o.Length = 0.05 }},
		{"too long length", func(o *MeshTorchOptions) { o.Length = 12.0 }},
		{"nan length", func(o *MeshTorchOptions) { o.Length = math.NaN() }},
		{"bad wood color", func(o *MeshTorchOptions) { o.WoodColor = "brown" }},
		{"bad metal color", func(o *MeshTorchOptions) { o.MetalColor = "#12345" }},
		{"bad flame color", func(o *MeshTorchOptions) { o.FlameColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTorchOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTorch(opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTorchGLB("   ", DefaultMeshTorchOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
