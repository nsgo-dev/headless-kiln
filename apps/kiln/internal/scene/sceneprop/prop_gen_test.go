package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestPropGenAllTypesAndGLBExport(t *testing.T) {
	types := PropKitTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 prop kit types, got %d: %v", len(types), types)
	}

	wantMats := map[string][]string{
		PropTypeCrate:      {"wood", "metal"},
		PropTypeBarrel:     {"wood", "metal"},
		PropTypeChest:      {"wood", "metal"},
		PropTypeTable:      {"wood"},
		PropTypeBench:      {"wood"},
		PropTypeLantern:    {"metal", "emissive"},
		PropTypeSignpost:   {"wood", "metal"},
		PropTypeColumnRuin: {"stone"},
	}

	for _, propType := range types {
		t.Run(propType, func(t *testing.T) {
			sc, stats, err := BuildProp(PropSpec{Type: propType, Seed: 1})
			if err != nil {
				t.Fatalf("BuildProp(%s): %v", propType, err)
			}
			if stats.Type != propType {
				t.Fatalf("type = %q, want %q", stats.Type, propType)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", propType)
			}
			if !slices.Equal(stats.Materials, wantMats[propType]) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats[propType])
			}

			// Every prop must rest flush on Y = 0 (bottom-center pivot).
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", propType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.1 {
				t.Errorf("%s MaxY = %.6f, expected positive height", propType, stats.Bounds.Max[1])
			}
			// Symmetric props should be centered around X=0, Z=0.
			if propType != PropTypeSignpost {
				cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
				cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
				if math.Abs(cx) > 0.05 || math.Abs(cz) > 0.05 {
					t.Errorf("%s center (%.4f, %.4f) not near (0, 0)", propType, cx, cz)
				}
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
			}
			for i, p := range parts {
				wantName := stats.Materials[i]
				if p.Material.Name != wantName {
					t.Errorf("part %d material name = %q, want %q", i, p.Material.Name, wantName)
				}
				if sc.MaterialNames[p.MaterialID] != wantName {
					t.Errorf("sc.MaterialNames[%d] = %q, want %q", p.MaterialID, sc.MaterialNames[p.MaterialID], wantName)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals count mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs count mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents count mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
					}
				}
				if wantName == "emissive" {
					em := p.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Errorf("emissive material has zero Emissive vector: %+v", em)
					}
				}
				if wantName == "metal" && p.Material.Metallic <= 0.5 {
					t.Errorf("metal material metallic = %v, want > 0.5", p.Material.Metallic)
				}
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", propType, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestPropGenDeterminismSeedAndScale(t *testing.T) {
	spec := PropSpec{
		Type:          PropTypeColumnRuin,
		Scale:         1.5,
		Seed:          42,
		StoneColor:    "#b2ada2",
		WoodColor:     "#774422",
		MetalColor:    "#333840",
		EmissiveColor: "#44ccff",
	}
	sc1, st1, err := BuildProp(spec)
	if err != nil {
		t.Fatalf("BuildProp 1: %v", err)
	}
	sc2, st2, err := BuildProp(spec)
	if err != nil {
		t.Fatalf("BuildProp 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs")
	}

	// Different seed on column-ruin changes the broken top fracture profile.
	scOther, _, err := BuildProp(PropSpec{Type: PropTypeColumnRuin, Scale: 1.5, Seed: 99})
	if err != nil {
		t.Fatalf("BuildProp seed 99: %v", err)
	}
	glbOther, _, err := sceneexportglb.ExportGLB(scOther.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different column-ruin fracture geometry")
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildProp(PropSpec{Type: PropTypeCrate, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("crate 1x: %v", err)
	}
	_, stTwo, err := BuildProp(PropSpec{Type: PropTypeCrate, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("crate 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-4 {
			t.Errorf("axis %d Min: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Min[axis], 2*stOne.Bounds.Min[axis])
		}
		if math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-4 {
			t.Errorf("axis %d Max: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Max[axis], 2*stOne.Bounds.Max[axis])
		}
	}
}

func TestPropGenValidation(t *testing.T) {
	badCases := []PropSpec{
		{Type: "spaceship"},
		{Type: PropTypeCrate, Scale: -1},
		{Type: PropTypeCrate, Scale: math.NaN()},
		{Type: PropTypeCrate, Scale: math.Inf(1)},
		{Type: PropTypeCrate, WoodColor: "invalid"},
		{Type: PropTypeBarrel, MetalColor: "#12"},
		{Type: PropTypeColumnRuin, StoneColor: "nothex"},
		{Type: PropTypeLantern, EmissiveColor: "#gggggg"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildProp(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}

// TestVaultedArchIsClosed checks that the end caps of a vaulted arch meet its bottom along whole edges, without a T-junction in the middle of the bottom edge.
func TestVaultedArchIsClosed(t *testing.T) {
	var b PropMeshBuilder
	b.AddVaultedArchX(-0.5, 0.5, 0.4, 0.28, 0.25, 12)
	ids := map[math3d.Vec3]int32{}
	var tris [][3]int32
	for i := 0; i+2 < len(b.Idx); i += 3 {
		var tri [3]int32
		for k := range tri {
			p := b.Pos[b.Idx[i+k]]
			if _, ok := ids[p]; !ok {
				ids[p] = int32(len(ids))
			}
			tri[k] = ids[p]
		}
		tris = append(tris, tri)
	}
	if c := scenetopology.CountEdges(tris); c.Boundary != 0 || c.NonManifold != 0 || c.Inconsistent != 0 {
		t.Errorf("boundary=%d non-manifold=%d inconsistent=%d of %d edges", c.Boundary, c.NonManifold, c.Inconsistent, c.Edges)
	}
}
