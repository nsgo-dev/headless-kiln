package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildChessboardAllPresets(t *testing.T) {
	presets := []string{"staunton", "table", "marble", "holo", "medieval"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshChessboardOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshChessboard(opts)
			if err != nil {
				t.Fatalf("BuildMeshChessboard(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.Height {
				t.Fatalf("%s pieces should rise above board height %v: boundsMax=%v", preset, rep.Height, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildChessboardOptions(t *testing.T) {
	base := DefaultMeshChessboardOptions()
	base.Preset = "staunton"
	_, repFull, err := BuildMeshChessboard(base)
	if err != nil {
		t.Fatalf("full staunton: %v", err)
	}

	noClock := base
	noClock.Clock = false
	_, repNoClock, err := BuildMeshChessboard(noClock)
	if err != nil {
		t.Fatalf("no clock: %v", err)
	}
	if repFull.Triangles <= repNoClock.Triangles {
		t.Fatalf("expected clock to add triangles: with=%d without=%d", repFull.Triangles, repNoClock.Triangles)
	}

	noPieces := noClock
	noPieces.Pieces = false
	_, repEmpty, err := BuildMeshChessboard(noPieces)
	if err != nil {
		t.Fatalf("no pieces: %v", err)
	}
	if repEmpty.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes for empty board without clock, got %d", repEmpty.Submeshes)
	}
	if repNoClock.Triangles <= repEmpty.Triangles {
		t.Fatalf("expected pieces to add triangles: with=%d without=%d", repNoClock.Triangles, repEmpty.Triangles)
	}

	tallPieces := base
	tallPieces.PieceScale = 1.4
	_, repTall, err := BuildMeshChessboard(tallPieces)
	if err != nil {
		t.Fatalf("tall pieces: %v", err)
	}
	if repTall.BoundsMax[1] <= repFull.BoundsMax[1] {
		t.Fatalf("expected pieceScale=1.4 to raise BoundsMax.Y: got %v vs %v", repTall.BoundsMax[1], repFull.BoundsMax[1])
	}

	customTable := DefaultMeshChessboardOptions()
	customTable.Preset = "table"
	customTable.Height = 0.85
	customTable.BoardSize = 0.60
	customTable.Segments = 24
	_, repTable, err := BuildMeshChessboard(customTable)
	if err != nil {
		t.Fatalf("custom table: %v", err)
	}
	if math.Abs(repTable.Height-0.85) > 1e-6 || repTable.BoundsMax[1] <= 0.85 {
		t.Fatalf("unexpected custom table height/bounds: height=%v max=%v", repTable.Height, repTable.BoundsMax)
	}

	coarse := customTable
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshChessboard(coarse)
	if err != nil {
		t.Fatalf("coarse table: %v", err)
	}
	if repTable.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg24=%d seg8=%d", repTable.Triangles, repCoarse.Triangles)
	}
}

func TestBuildChessboardDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "chess_a.glb")
	outB := filepath.Join(dir, "chess_b.glb")
	outC := filepath.Join(dir, "chess_c.glb")

	opts := DefaultMeshChessboardOptions()
	opts.Preset = "marble"
	opts.LightSquareColor = "#f0eee8"
	opts.DarkSquareColor = "#1a1c20"
	opts.FrameColor = "#d4af37"
	opts.LightPieceColor = "#eae6dc"
	opts.DarkPieceColor = "#1e2026"
	opts.Seed = 42

	repA, err := WriteMeshChessboardGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshChessboardGLB A: %v", err)
	}
	repB, err := WriteMeshChessboardGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshChessboardGLB B: %v", err)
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
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshChessboardGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshChessboardGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildChessboardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshChessboardOptions)
	}{
		{"bad preset", func(o *MeshChessboardOptions) { o.Preset = "checkers" }},
		{"zero boardSize", func(o *MeshChessboardOptions) { o.BoardSize = 0 }},
		{"neg boardSize", func(o *MeshChessboardOptions) { o.BoardSize = -0.5 }},
		{"nan boardSize", func(o *MeshChessboardOptions) { o.BoardSize = math.NaN() }},
		{"neg height", func(o *MeshChessboardOptions) { o.Height = -0.1 }},
		{"inf height", func(o *MeshChessboardOptions) { o.Height = math.Inf(1) }},
		{"zero pieceScale", func(o *MeshChessboardOptions) { o.PieceScale = 0 }},
		{"low segments", func(o *MeshChessboardOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshChessboardOptions) { o.Segments = 65 }},
		{"bad light square color", func(o *MeshChessboardOptions) { o.LightSquareColor = "white" }},
		{"bad dark square color", func(o *MeshChessboardOptions) { o.DarkSquareColor = "#12345" }},
		{"bad frame color", func(o *MeshChessboardOptions) { o.FrameColor = "#gggggg" }},
		{"bad light piece color", func(o *MeshChessboardOptions) { o.LightPieceColor = "ivory" }},
		{"bad dark piece color", func(o *MeshChessboardOptions) { o.DarkPieceColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChessboardOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshChessboard(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshChessboardGLB("   ", DefaultMeshChessboardOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
