package scenevertex

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestBuildModularKitAllThemesAndBounds(t *testing.T) {
	const (
		grid       = 4.0
		wallHeight = 3.0
		halfG      = grid * 0.5
		eps        = 1e-4
	)

	expectedPieces := ModularKitPieces()
	if len(expectedPieces) != 8 {
		t.Fatalf("expected 8 modular kit pieces, got %d", len(expectedPieces))
	}
	themes := ModularThemes()
	if len(themes) != 5 {
		t.Fatalf("expected 5 modular kit themes, got %d", len(themes))
	}

	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			kit, err := BuildModularKit(ModularKitSpec{
				Theme:      theme,
				Grid:       grid,
				WallHeight: wallHeight,
			})
			if err != nil {
				t.Fatalf("BuildModularKit(%s): %v", theme, err)
			}
			if kit.Manifest.Theme != theme {
				t.Fatalf("manifest theme = %q, want %q", kit.Manifest.Theme, theme)
			}
			if len(kit.Pieces) != 8 || len(kit.Manifest.Pieces) != 8 {
				t.Fatalf("got %d pieces / %d manifest entries, want 8", len(kit.Pieces), len(kit.Manifest.Pieces))
			}

			seenConnectorTypes := make(map[string]bool)
			for i, p := range kit.Pieces {
				pm := p.Manifest
				if pm.Piece != expectedPieces[i] {
					t.Errorf("piece[%d] = %q, want %q", i, pm.Piece, expectedPieces[i])
				}
				if pm.File != expectedPieces[i]+".glb" {
					t.Errorf("piece %s file = %q, want %q", pm.Piece, pm.File, expectedPieces[i]+".glb")
				}
				if pm.Vertices == 0 || pm.Triangles == 0 {
					t.Errorf("piece %s produced empty geometry (verts=%d tris=%d)", pm.Piece, pm.Vertices, pm.Triangles)
				}
				if !pm.HasTangents {
					t.Errorf("piece %s missing tangents", pm.Piece)
				}
				if pm.Bounds.Min[0] < -halfG-eps || pm.Bounds.Max[0] > halfG+eps {
					t.Errorf("piece %s X bounds [%.4f, %.4f] overhang [-%.2f, %.2f]", pm.Piece, pm.Bounds.Min[0], pm.Bounds.Max[0], halfG, halfG)
				}
				if pm.Bounds.Min[2] < -halfG-eps || pm.Bounds.Max[2] > halfG+eps {
					t.Errorf("piece %s Z bounds [%.4f, %.4f] overhang [-%.2f, %.2f]", pm.Piece, pm.Bounds.Min[2], pm.Bounds.Max[2], halfG, halfG)
				}

				switch pm.Piece {
				case ModularPieceFloor:
					if math.Abs(pm.Bounds.Max[1]) > eps {
						t.Errorf("floor Max.Y = %.4f, want 0", pm.Bounds.Max[1])
					}
					if pm.Bounds.Min[1] >= -eps {
						t.Errorf("floor Min.Y = %.4f, want < 0", pm.Bounds.Min[1])
					}
				case ModularPieceCeiling:
					if math.Abs(pm.Bounds.Min[1]) > eps {
						t.Errorf("ceiling Min.Y = %.4f, want 0", pm.Bounds.Min[1])
					}
					if pm.Bounds.Max[1] <= eps {
						t.Errorf("ceiling Max.Y = %.4f, want > 0", pm.Bounds.Max[1])
					}
				default:
					if math.Abs(pm.Bounds.Min[1]) > eps {
						t.Errorf("piece %s Min.Y = %.4f, want 0", pm.Piece, pm.Bounds.Min[1])
					}
					if math.Abs(pm.Bounds.Max[1]-wallHeight) > eps {
						t.Errorf("piece %s Max.Y = %.4f, want %.2f", pm.Piece, pm.Bounds.Max[1], wallHeight)
					}
				}

				// Verify every mesh part has clean normals, UVs, and tangents.
				for _, d := range p.Scene.Built.Drawables {
					for _, part := range d.Parts {
						n := len(part.Mesh.Positions)
						if len(part.Mesh.Normals) != n || len(part.Mesh.UVs) != n || len(part.Mesh.Tangents) != n {
							t.Errorf("piece %s part %d attribute count mismatch: pos=%d nrm=%d uv=%d tan=%d",
								pm.Piece, part.MeshID, n, len(part.Mesh.Normals), len(part.Mesh.UVs), len(part.Mesh.Tangents))
						}
					}
				}

				for _, conn := range pm.Connectors {
					seenConnectorTypes[conn.ConnectorType] = true
					nLen := math.Sqrt(conn.Normal[0]*conn.Normal[0] + conn.Normal[1]*conn.Normal[1] + conn.Normal[2]*conn.Normal[2])
					if math.Abs(nLen-1.0) > 1e-5 {
						t.Errorf("piece %s connector %s normal length = %.6f, want 1", pm.Piece, conn.Name, nLen)
					}
				}
			}

			for _, ct := range ModularConnectorTypes() {
				if !seenConnectorTypes[ct] {
					t.Errorf("theme %s kit did not emit any connector of type %q", theme, ct)
				}
			}
		})
	}
}

func TestModularKitSnapConnectorSymmetry(t *testing.T) {
	kit, err := BuildModularKit(ModularKitSpec{Theme: ModularThemeSciFi, Grid: 4.0, WallHeight: 3.0})
	if err != nil {
		t.Fatalf("BuildModularKit: %v", err)
	}

	byPiece := make(map[string]map[string]ModularSnapConnector)
	for _, pm := range kit.Manifest.Pieces {
		cm := make(map[string]ModularSnapConnector)
		for _, c := range pm.Connectors {
			cm[c.Name] = c
		}
		byPiece[pm.Piece] = cm
	}

	assertOppositePair := func(piece, aName, bName, wantType string) {
		t.Helper()
		cm := byPiece[piece]
		a, okA := cm[aName]
		b, okB := cm[bName]
		if !okA || !okB {
			t.Fatalf("%s missing connector pair (%q=%v, %q=%v)", piece, aName, okA, bName, okB)
		}
		if a.ConnectorType != wantType || b.ConnectorType != wantType {
			t.Errorf("%s pair (%s,%s) types = (%q,%q), want %q", piece, aName, bName, a.ConnectorType, b.ConnectorType, wantType)
		}
		for axis := range 3 {
			if math.Abs(a.Normal[axis]+b.Normal[axis]) > 1e-6 {
				t.Errorf("%s pair (%s,%s) normals not opposite: %v vs %v", piece, aName, bName, a.Normal, b.Normal)
			}
			if math.Abs(a.Position[axis]+b.Position[axis]) > 1e-6 {
				t.Errorf("%s pair (%s,%s) positions not symmetric around origin: %v vs %v", piece, aName, bName, a.Position, b.Position)
			}
		}
	}

	assertOppositePair(ModularPieceWall, "wall_left", "wall_right", ModularConnectorWallEdge)
	assertOppositePair(ModularPieceWallDoor, "wall_left", "wall_right", ModularConnectorWallEdge)
	assertOppositePair(ModularPieceWallDoor, "door_front", "door_back", ModularConnectorDoorFrame)
	assertOppositePair(ModularPieceWallWindow, "wall_left", "wall_right", ModularConnectorWallEdge)
	assertOppositePair(ModularPieceFloor, "floor_north", "floor_south", ModularConnectorFloorEdge)
	assertOppositePair(ModularPieceFloor, "floor_west", "floor_east", ModularConnectorFloorEdge)
	assertOppositePair(ModularPieceCeiling, "ceiling_north", "ceiling_south", ModularConnectorFloorEdge)
	assertOppositePair(ModularPieceCeiling, "ceiling_west", "ceiling_east", ModularConnectorFloorEdge)
	assertOppositePair(ModularPiecePillar, "pillar_east", "pillar_west", ModularConnectorWallEdge)
	assertOppositePair(ModularPiecePillar, "pillar_north", "pillar_south", ModularConnectorWallEdge)

	// Verify pillar_top has connectorType pillar_top at (0, wallHeight, 0).
	pt, ok := byPiece[ModularPiecePillar]["pillar_top"]
	if !ok {
		t.Fatalf("pillar missing pillar_top connector")
	}
	if pt.ConnectorType != ModularConnectorPillarTop || math.Abs(pt.Position[1]-3.0) > 1e-6 || pt.Normal != [3]float64{0, 1, 0} {
		t.Errorf("unexpected pillar_top connector: %+v", pt)
	}
}

func TestModularKitDeterminism(t *testing.T) {
	spec := ModularKitSpec{Theme: ModularThemeIndustrial, Grid: 4.0, WallHeight: 3.0}
	kitA, err := BuildModularKit(spec)
	if err != nil {
		t.Fatalf("BuildModularKit A: %v", err)
	}
	kitB, err := BuildModularKit(spec)
	if err != nil {
		t.Fatalf("BuildModularKit B: %v", err)
	}

	mA, err := json.Marshal(kitA.Manifest)
	if err != nil {
		t.Fatalf("marshal manifest A: %v", err)
	}
	mB, err := json.Marshal(kitB.Manifest)
	if err != nil {
		t.Fatalf("marshal manifest B: %v", err)
	}
	if !bytes.Equal(mA, mB) {
		t.Fatalf("kit.json manifest is not deterministic")
	}

	for i := range kitA.Pieces {
		glbA, _, err := sceneexportglb.ExportGLB(kitA.Pieces[i].Scene.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB A[%d]: %v", i, err)
		}
		glbB, _, err := sceneexportglb.ExportGLB(kitB.Pieces[i].Scene.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB B[%d]: %v", i, err)
		}
		if !bytes.Equal(glbA, glbB) {
			t.Fatalf("piece %s GLB output is not deterministic", kitA.Pieces[i].Manifest.Piece)
		}
	}
}

func TestValidateModularKitPassAndFail(t *testing.T) {
	dir := t.TempDir()
	kit, err := BuildModularKit(ModularKitSpec{Theme: ModularThemeCastle, Grid: 4.0, WallHeight: 3.0})
	if err != nil {
		t.Fatalf("BuildModularKit: %v", err)
	}
	for _, p := range kit.Pieces {
		glb, _, err := sceneexportglb.ExportGLB(p.Scene.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(%s): %v", p.Manifest.Piece, err)
		}
		if err := os.WriteFile(filepath.Join(dir, p.Manifest.File), glb, 0o644); err != nil {
			t.Fatalf("write %s: %v", p.Manifest.File, err)
		}
	}
	mBytes, err := json.MarshalIndent(kit.Manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kit.json"), mBytes, 0o644); err != nil {
		t.Fatalf("write kit.json: %v", err)
	}

	// 1. Validate entire directory -> must pass.
	rep, err := ValidateModularKit(dir, ModularValidateOptions{Grid: 4.0, WallHeight: 3.0, Tolerance: 0.01})
	if err != nil {
		t.Fatalf("ValidateModularKit(dir): %v", err)
	}
	if !rep.Passed || rep.Errors != 0 || rep.Checked != 8 {
		t.Fatalf("expected PASS with 8 checked and 0 errors, got passed=%v checked=%d errors=%d issues=%+v",
			rep.Passed, rep.Checked, rep.Errors, rep.Issues)
	}

	// 2. Validate a single generated GLB -> must pass.
	singleRep, err := ValidateModularKit(filepath.Join(dir, "wall.glb"), ModularValidateOptions{Grid: 4.0, WallHeight: 3.0, Tolerance: 0.01})
	if err != nil {
		t.Fatalf("ValidateModularKit(wall.glb): %v", err)
	}
	if !singleRep.Passed || singleRep.Checked != 1 {
		t.Fatalf("expected single wall.glb PASS, got passed=%v issues=%+v", singleRep.Passed, singleRep.Issues)
	}

	// 3. Create an intentionally misaligned wall GLB (overhanging X, shifted pivot, wrong height) -> must fail.
	badPath := filepath.Join(t.TempDir(), "wall.glb")
	writeCustomBoxGLB(t, badPath, -1.5, 2.6, 0.2, 3.8, -0.16, 0.16)

	failRep, err := ValidateModularKit(badPath, ModularValidateOptions{Grid: 4.0, WallHeight: 3.0, Tolerance: 0.01})
	if err != nil {
		t.Fatalf("ValidateModularKit(bad): %v", err)
	}
	if failRep.Passed {
		t.Fatalf("expected intentionally misaligned GLB to FAIL validation")
	}
	codes := make(map[string]bool)
	for _, iss := range failRep.Issues {
		codes[iss.Code] = true
	}
	for _, want := range []string{"grid_overhang_x", "pivot_misaligned", "pivot_y_misaligned", "height_mismatch"} {
		if !codes[want] {
			t.Errorf("expected issue code %q in %+v", want, failRep.Issues)
		}
	}
}

func writeCustomBoxGLB(t *testing.T, path string, x0, x1, y0, y1, z0, z1 float64) {
	t.Helper()
	var b sceneprop.ArchMeshBuilder
	b.AddBox(x0, x1, y0, y1, z0, z1)
	mesh := render3d.Mesh{
		Positions: b.Pos,
		Normals:   b.Nrm,
		UVs:       b.Uv,
		Indices:   b.Idx,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		t.Fatalf("regeneratePartTangents: %v", err)
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bad_wall")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bad_wall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bad_wall",
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "wall", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}
