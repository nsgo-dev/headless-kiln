package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshBarrelAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		wantBulge    float64
		minMaterials int
		wantMat      string
	}{
		{"wooden", 0.15, 3, "barrel_iron"},
		{"oildrum", 0.0, 2, "drum_trim"},
		{"explosive", 0.0, 3, "explosive_stripe"},
		{"keg", 0.15, 3, "keg_tap"},
		{"scifi", 0.0, 3, "scifi_core"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBarrelOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshBarrel(opts)
			if err != nil {
				t.Fatalf("BuildMeshBarrel(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if math.Abs(rep.Bulge-tc.wantBulge) > 1e-9 {
				t.Fatalf("bulge = %g, want %g", rep.Bulge, tc.wantBulge)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < tc.minMaterials {
				t.Fatalf("materials = %v, want at least %d", rep.Materials, tc.minMaterials)
			}
			foundMat := false
			for _, m := range rep.Materials {
				if m == tc.wantMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("expected material %q in %v", tc.wantMat, rep.Materials)
			}

			// Verify grounding at Y=0 and exact height.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: BoundsMin[1]=%g", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("BoundsMax[1]=%g, want %g", rep.BoundsMax[1], opts.Height)
			}

			// Verify unit normals, outward winding consistency, and clean UVs on every part.
			parts := built.Drawables[0].Parts
			hasEmissive := false
			for pi, part := range parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%g (%v)", pi, vi, l, n)
					}
				}
				for vi, uv := range m.UVs {
					if !mbrlIsFinite(float64(uv.X)) || !mbrlIsFinite(float64(uv.Y)) ||
						uv.X < -1e-4 || uv.X > 1.0001 || uv.Y < -1e-4 || uv.Y > 1.0001 {
						t.Fatalf("part %d vert %d out-of-range UV (%g, %g)", pi, vi, uv.X, uv.Y)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					a := m.Positions[m.Indices[ti]]
					b := m.Positions[m.Indices[ti+1]]
					c := m.Positions[m.Indices[ti+2]]
					e1 := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
					e2 := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
					gn := math3d.Vec3{
						X: e1.Y*e2.Z - e1.Z*e2.Y,
						Y: e1.Z*e2.X - e1.X*e2.Z,
						Z: e1.X*e2.Y - e1.Y*e2.X,
					}
					gnLen := math.Sqrt(float64(gn.X*gn.X + gn.Y*gn.Y + gn.Z*gn.Z))
					if gnLen < 1e-9 {
						continue
					}
					na := m.Normals[m.Indices[ti]]
					nb := m.Normals[m.Indices[ti+1]]
					nc := m.Normals[m.Indices[ti+2]]
					avgN := math3d.Vec3{X: na.X + nb.X + nc.X, Y: na.Y + nb.Y + nc.Y, Z: na.Z + nb.Z + nc.Z}
					dot := float64(gn.X*avgN.X + gn.Y*avgN.Y + gn.Z*avgN.Z)
					if dot <= 0 {
						t.Fatalf("part %d tri %d inverted winding: dot=%g gn=%v avgN=%v", pi, ti/3, dot, gn, avgN)
					}
				}
			}
			if tc.name == "scifi" && !hasEmissive {
				t.Fatalf("scifi style must include an emissive core material")
			}
		})
	}
}

func TestMeshBarrelOpenTopHoopsAndBulge(t *testing.T) {
	// Open-top should carve a hollow interior cavity while keeping Y in [0, H].
	for _, style := range []string{"wooden", "oildrum", "explosive", "keg", "scifi"} {
		closedOpts := DefaultMeshBarrelOptions()
		closedOpts.Style = style
		_, closedRep, err := BuildMeshBarrel(closedOpts)
		if err != nil {
			t.Fatalf("closed %s: %v", style, err)
		}

		openOpts := DefaultMeshBarrelOptions()
		openOpts.Style = style
		openOpts.OpenTop = true
		_, openRep, err := BuildMeshBarrel(openOpts)
		if err != nil {
			t.Fatalf("open %s: %v", style, err)
		}
		if !openRep.OpenTop {
			t.Fatalf("open %s: OpenTop=false", style)
		}
		if math.Abs(openRep.BoundsMin[1]) > 1e-4 || math.Abs(openRep.BoundsMax[1]-openOpts.Height) > 1e-4 {
			t.Fatalf("open %s bounds Y=[%g,%g], want [0,%g]", style, openRep.BoundsMin[1], openRep.BoundsMax[1], openOpts.Height)
		}
		if openRep.Triangles == closedRep.Triangles {
			t.Fatalf("open %s triangle count (%d) unexpectedly equals closed (%d)", style, openRep.Triangles, closedRep.Triangles)
		}
	}

	// Hoops count changes triangle count.
	noHoopOpts := DefaultMeshBarrelOptions()
	noHoopOpts.Style = "wooden"
	noHoopOpts.Hoops = 0
	_, rep0, err := BuildMeshBarrel(noHoopOpts)
	if err != nil {
		t.Fatalf("hoops=0: %v", err)
	}
	sixHoopOpts := DefaultMeshBarrelOptions()
	sixHoopOpts.Style = "wooden"
	sixHoopOpts.Hoops = 6
	_, rep6, err := BuildMeshBarrel(sixHoopOpts)
	if err != nil {
		t.Fatalf("hoops=6: %v", err)
	}
	if rep6.Triangles <= rep0.Triangles {
		t.Fatalf("expected hoops=6 (%d tris) > hoops=0 (%d tris)", rep6.Triangles, rep0.Triangles)
	}

	// Bulge increases radial X/Z extent.
	flatOpts := DefaultMeshBarrelOptions()
	flatOpts.Style = "wooden"
	flatOpts.Bulge = 0.0
	flatOpts.Hoops = 0
	flatOpts.OpenTop = true
	_, flatRep, err := BuildMeshBarrel(flatOpts)
	if err != nil {
		t.Fatalf("bulge=0: %v", err)
	}
	bulgeOpts := flatOpts
	bulgeOpts.Bulge = 0.35
	_, bulgeRep, err := BuildMeshBarrel(bulgeOpts)
	if err != nil {
		t.Fatalf("bulge=0.35: %v", err)
	}
	if bulgeRep.BoundsMax[0] <= flatRep.BoundsMax[0]+0.08 {
		t.Fatalf("expected bulge=0.35 maxX (%g) significantly > bulge=0 (%g)", bulgeRep.BoundsMax[0], flatRep.BoundsMax[0])
	}
}

func TestMeshBarrelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "barrel_a.glb")
	outB := filepath.Join(dir, "barrel_b.glb")
	outDiffSeed := filepath.Join(dir, "barrel_seed2.glb")

	opts := DefaultMeshBarrelOptions()
	opts.Style = "wooden"
	opts.BodyColor = "#8B5A2B"
	opts.HoopColor = "#22262A"
	opts.Seed = 42

	repA, err := WriteMeshBarrelGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBarrelGLB A: %v", err)
	}
	repB, err := WriteMeshBarrelGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBarrelGLB B: %v", err)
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
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	// Different seed should vary stave geometry.
	opts.Seed = 99
	if _, err := WriteMeshBarrelGLB(outDiffSeed, opts); err != nil {
		t.Fatalf("WriteMeshBarrelGLB seed 99: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outDiffSeed)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}

	// gltf.Load round-trip check for all 5 styles.
	for _, style := range []string{"wooden", "oildrum", "explosive", "keg", "scifi"} {
		p := filepath.Join(dir, style+".glb")
		o := DefaultMeshBarrelOptions()
		o.Style = style
		if _, err := WriteMeshBarrelGLB(p, o); err != nil {
			t.Fatalf("write %s: %v", style, err)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", style, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("gltf.Load(%s): %v", style, err)
		}
		if len(g.Meshes) == 0 || len(g.Materials) < 2 {
			t.Fatalf("gltf %s unexpected counts: meshes=%d mats=%d", style, len(g.Meshes), len(g.Materials))
		}
	}
}

func TestMeshBarrelValidationErrors(t *testing.T) {
	base := DefaultMeshBarrelOptions()
	cases := []struct {
		name   string
		mutate func(*MeshBarrelOptions)
	}{
		{"invalid style", func(o *MeshBarrelOptions) { o.Style = "crate" }},
		{"zero height", func(o *MeshBarrelOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshBarrelOptions) { o.Height = -1 }},
		{"nan height", func(o *MeshBarrelOptions) { o.Height = math.NaN() }},
		{"zero radius", func(o *MeshBarrelOptions) { o.Radius = 0 }},
		{"bulge too high", func(o *MeshBarrelOptions) { o.Bulge = 0.5 }},
		{"bulge invalid neg", func(o *MeshBarrelOptions) { o.Bulge = -0.2 }},
		{"hoops negative", func(o *MeshBarrelOptions) { o.Hoops = -1 }},
		{"hoops too high", func(o *MeshBarrelOptions) { o.Hoops = 13 }},
		{"segments too low", func(o *MeshBarrelOptions) { o.Segments = 5 }},
		{"segments too high", func(o *MeshBarrelOptions) { o.Segments = 129 }},
		{"bad body color", func(o *MeshBarrelOptions) { o.BodyColor = "red" }},
		{"bad hoop color", func(o *MeshBarrelOptions) { o.HoopColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := BuildMeshBarrel(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBarrelGLB("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
