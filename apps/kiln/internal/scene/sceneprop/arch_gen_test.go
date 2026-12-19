package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestArchGenAllPiecesAndGLBExport(t *testing.T) {
	pieces := ArchKitPieces()
	if len(pieces) != 10 {
		t.Fatalf("expected 10 kit pieces, got %d: %v", len(pieces), pieces)
	}

	for _, piece := range pieces {
		t.Run(piece, func(t *testing.T) {
			sc, stats, err := BuildArchPiece(ArchSpec{Piece: piece})
			if err != nil {
				t.Fatalf("BuildArchPiece(%s): %v", piece, err)
			}
			if stats.Piece != piece {
				t.Fatalf("piece = %q, want %q", stats.Piece, piece)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", piece)
			}
			if len(stats.Materials) == 0 {
				t.Fatalf("expected named material slots on %s", piece)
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
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", piece, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestArchGenGridSnappingAndCornerAlignment(t *testing.T) {
	const grid = 2.0
	const height = 3.0
	const thick = 0.25
	const eps = 1e-4

	assertNear := func(label string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > eps {
			t.Errorf("%s = %.6f, want %.6f", label, got, want)
		}
	}

	// Wall spans exact [-grid/2, +grid/2] in X and [0, height] in Y.
	_, wallStats, err := BuildArchPiece(ArchSpec{
		Piece: ArchPieceWall, Grid: grid, Height: height, Thickness: thick, NoTrim: true,
	})
	if err != nil {
		t.Fatalf("wall: %v", err)
	}
	assertNear("wall.MinX", wallStats.Bounds.Min[0], -grid/2)
	assertNear("wall.MaxX", wallStats.Bounds.Max[0], grid/2)
	assertNear("wall.MinY", wallStats.Bounds.Min[1], 0)
	assertNear("wall.MaxY", wallStats.Bounds.Max[1], height)
	assertNear("wall.MinZ", wallStats.Bounds.Min[2], -thick/2)
	assertNear("wall.MaxZ", wallStats.Bounds.Max[2], thick/2)

	// Corner L-shape connects flush to wall at X=-grid/2 (Z in [-thick/2, +thick/2])
	// and to 90-deg rotated wall at Z=+grid/2 (X in [-thick/2, +thick/2]).
	_, cornerStats, err := BuildArchPiece(ArchSpec{
		Piece: ArchPieceCorner, Grid: grid, Height: height, Thickness: thick, NoTrim: true,
	})
	if err != nil {
		t.Fatalf("corner: %v", err)
	}
	assertNear("corner.MinX", cornerStats.Bounds.Min[0], -grid/2)
	assertNear("corner.MaxX", cornerStats.Bounds.Max[0], thick/2)
	assertNear("corner.MinY", cornerStats.Bounds.Min[1], 0)
	assertNear("corner.MaxY", cornerStats.Bounds.Max[1], height)
	assertNear("corner.MinZ", cornerStats.Bounds.Min[2], -thick/2)
	assertNear("corner.MaxZ", cornerStats.Bounds.Max[2], grid/2)

	// Floor tile has exact grid x grid x thickness with top surface at Y=0.
	_, floorStats, err := BuildArchPiece(ArchSpec{
		Piece: ArchPieceFloor, Grid: grid, Height: height, Thickness: thick,
	})
	if err != nil {
		t.Fatalf("floor: %v", err)
	}
	assertNear("floor.MinX", floorStats.Bounds.Min[0], -grid/2)
	assertNear("floor.MaxX", floorStats.Bounds.Max[0], grid/2)
	assertNear("floor.MinY", floorStats.Bounds.Min[1], -thick)
	assertNear("floor.MaxY", floorStats.Bounds.Max[1], 0)
	assertNear("floor.MinZ", floorStats.Bounds.Min[2], -grid/2)
	assertNear("floor.MaxZ", floorStats.Bounds.Max[2], grid/2)

	// Stairs span exact [-grid/2, grid/2] in X and Z, and [0, height] in Y.
	_, stairStats, err := BuildArchPiece(ArchSpec{
		Piece: ArchPieceStairs, Grid: grid, Height: height, Thickness: thick, Steps: 10,
	})
	if err != nil {
		t.Fatalf("stairs: %v", err)
	}
	assertNear("stairs.MinX", stairStats.Bounds.Min[0], -grid/2)
	assertNear("stairs.MaxX", stairStats.Bounds.Max[0], grid/2)
	assertNear("stairs.MinY", stairStats.Bounds.Min[1], 0)
	assertNear("stairs.MaxY", stairStats.Bounds.Max[1], height)
	assertNear("stairs.MinZ", stairStats.Bounds.Min[2], -grid/2)
	assertNear("stairs.MaxZ", stairStats.Bounds.Max[2], grid/2)
}

func TestArchGenWorldScalePlanarUVs(t *testing.T) {
	// On a 2.5m x 3.2m wall without trim, front face UVs must span exactly 2.5 x 3.2.
	sc, _, err := BuildArchPiece(ArchSpec{
		Piece: ArchPieceWall, Grid: 2.5, Height: 3.2, Thickness: 0.3, NoTrim: true,
	})
	if err != nil {
		t.Fatalf("wall: %v", err)
	}
	mesh := sc.Built.Drawables[0].Parts[0].Mesh
	minU, maxU := math.Inf(1), math.Inf(-1)
	minV, maxV := math.Inf(1), math.Inf(-1)
	foundFront := false
	for i, n := range mesh.Normals {
		if n.Z > 0.99 {
			foundFront = true
			uv := mesh.UVs[i]
			minU = min(minU, float64(uv.X))
			maxU = max(maxU, float64(uv.X))
			minV = min(minV, float64(uv.Y))
			maxV = max(maxV, float64(uv.Y))
		}
	}
	if !foundFront {
		t.Fatalf("expected +Z front face vertices")
	}
	if math.Abs((maxU-minU)-2.5) > 1e-4 {
		t.Errorf("wall front UV width = %.6f, want 2.500000", maxU-minU)
	}
	if math.Abs((maxV-minV)-3.2) > 1e-4 {
		t.Errorf("wall front UV height = %.6f, want 3.200000", maxV-minV)
	}
}

func TestArchGenDeterminismAndOptions(t *testing.T) {
	spec := ArchSpec{
		Piece:      ArchPieceArchway,
		Grid:       2.4,
		Height:     3.2,
		Thickness:  0.30,
		DoorWidth:  1.2,
		DoorHeight: 2.4,
		Segments:   16,
		WallColor:  "#cccccc",
		TrimColor:  "#665544",
	}
	sc1, st1, err := BuildArchPiece(spec)
	if err != nil {
		t.Fatalf("BuildArchPiece 1: %v", err)
	}
	sc2, st2, err := BuildArchPiece(spec)
	if err != nil {
		t.Fatalf("BuildArchPiece 2: %v", err)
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

	// NoTrim removes the trim material slot on wall.
	_, noTrimStats, err := BuildArchPiece(ArchSpec{Piece: ArchPieceWall, NoTrim: true})
	if err != nil {
		t.Fatalf("wall NoTrim: %v", err)
	}
	if slices.Contains(noTrimStats.Materials, "trim") {
		t.Errorf("expected no trim material with NoTrim=true, got %v", noTrimStats.Materials)
	}

	// Roof pitch changes ridge height.
	_, shallowRoof, err := BuildArchPiece(ArchSpec{Piece: ArchPieceRoofGable, RoofPitchDeg: 20})
	if err != nil {
		t.Fatalf("shallow roof: %v", err)
	}
	_, steepRoof, err := BuildArchPiece(ArchSpec{Piece: ArchPieceRoofGable, RoofPitchDeg: 55})
	if err != nil {
		t.Fatalf("steep roof: %v", err)
	}
	if steepRoof.Bounds.Max[1] <= shallowRoof.Bounds.Max[1]+0.5 {
		t.Errorf("expected steeper pitch to raise ridge height: shallow=%.3f steep=%.3f",
			shallowRoof.Bounds.Max[1], steepRoof.Bounds.Max[1])
	}

	// Pillar segments count changes geometry (octagonal vs smooth cylinder).
	_, octPillar, err := BuildArchPiece(ArchSpec{Piece: ArchPiecePillar, Segments: 8})
	if err != nil {
		t.Fatalf("oct pillar: %v", err)
	}
	_, smoothPillar, err := BuildArchPiece(ArchSpec{Piece: ArchPiecePillar, Segments: 16})
	if err != nil {
		t.Fatalf("smooth pillar: %v", err)
	}
	if smoothPillar.Triangles <= octPillar.Triangles {
		t.Errorf("expected 16-segment pillar (%d tris) > 8-segment pillar (%d tris)",
			smoothPillar.Triangles, octPillar.Triangles)
	}
}

func TestArchGenValidation(t *testing.T) {
	badCases := []ArchSpec{
		{Piece: "bridge"},
		{Piece: ArchPieceWall, Grid: -1},
		{Piece: ArchPieceWall, Height: -2},
		{Piece: ArchPieceWall, Thickness: -0.1},
		{Piece: ArchPieceWall, Grid: 1.0, Thickness: 1.2},
		{Piece: ArchPieceWallDoor, Grid: 2.0, DoorWidth: 2.0},
		{Piece: ArchPieceWallDoor, Height: 3.0, DoorHeight: 3.0},
		{Piece: ArchPieceWallWindow, Grid: 2.0, WindowWidth: 2.0},
		{Piece: ArchPieceWallWindow, Height: 2.0, SillHeight: 1.0, WindowHeight: 1.0},
		{Piece: ArchPieceArchway, DoorWidth: 1.6, DoorHeight: 0.7},
		{Piece: ArchPieceStairs, Steps: 1},
		{Piece: ArchPieceStairs, Steps: 100},
		{Piece: ArchPieceArchway, Segments: 2},
		{Piece: ArchPieceRoofGable, RoofPitchDeg: 85},
		{Piece: ArchPieceWall, WallColor: "invalid"},
		{Piece: ArchPieceWall, TrimColor: "#12"},
		{Piece: ArchPieceFloor, FloorColor: "nothex"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildArchPiece(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
