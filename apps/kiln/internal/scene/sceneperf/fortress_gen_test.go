package sceneperf

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestFortressGenAllPieces(t *testing.T) {
	for _, piece := range FortressPieces() {
		t.Run(piece, func(t *testing.T) {
			sc, stats, err := BuildFortress(FortressSpec{
				Piece: piece,
				Theme: FortressThemeStone,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildFortress(%s): %v", piece, err)
			}
			if stats.Piece != piece {
				t.Fatalf("piece = %q, want %q", stats.Piece, piece)
			}
			if stats.Vertices == 0 || stats.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("missing attributes: uv=%v tangents=%v", stats.HasUVs, stats.HasTangents)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s not grounded at Y=0: minY=%v", piece, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 3.0 {
				t.Errorf("%s unexpectedly short: maxY=%v", piece, stats.Bounds.Max[1])
			}
			if stats.RampartBounds == nil {
				t.Errorf("%s missing RampartBounds", piece)
			}
			switch piece {
			case FortressPieceFortress, FortressPieceBarbican:
				if stats.CourtyardBounds == nil {
					t.Errorf("%s missing CourtyardBounds", piece)
				}
				if stats.GateOpening == nil {
					t.Errorf("%s missing GateOpening", piece)
				}
			case FortressPieceGatehouse, FortressPieceKeep:
				if stats.GateOpening == nil {
					t.Errorf("%s missing GateOpening", piece)
				}
			}

			for pi, part := range sc.Built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d tan=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position at part %d vert %d: %+v", pi, i, p)
					}
					n := m.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("non-unit normal at part %d vert %d: len=%v", pi, i, nl)
					}
				}
			}

			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", piece, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" || rep.Meshes == 0 {
				t.Fatalf("invalid GLB for %s: bytes=%d meshes=%d", piece, len(glb), rep.Meshes)
			}
		})
	}
}

func TestFortressGenAllThemes(t *testing.T) {
	stoneColors := make(map[string]struct{})
	for _, theme := range FortressThemes() {
		t.Run(theme, func(t *testing.T) {
			sc, stats, err := BuildFortress(FortressSpec{
				Piece: FortressPieceFortress,
				Theme: theme,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildFortress(theme=%s): %v", theme, err)
			}
			if stats.Theme != theme {
				t.Fatalf("theme = %q, want %q", stats.Theme, theme)
			}
			if len(sc.Built.Drawables[0].Parts) == 0 {
				t.Fatal("expected at least one mesh part")
			}

			hasMat := func(name string) bool {
				for _, m := range stats.Materials {
					if m == name {
						return true
					}
				}
				return false
			}
			if !hasMat("stone") || !hasMat("trim") || !hasMat("iron") || !hasMat("banner") {
				t.Errorf("theme %s missing core fortress materials: %v", theme, stats.Materials)
			}
			if theme == FortressThemeObsidian && !hasMat("emissive") {
				t.Error("obsidian theme expected emissive glowing braziers material")
			}
			if theme == FortressThemeSnow && !hasMat("snow") {
				t.Error("snow theme expected snow cap material")
			}

			c := sc.Built.Drawables[0].Parts[0].Material.BaseColor
			key := string(rune(int(c.X*255))) + ":" + string(rune(int(c.Y*255))) + ":" + string(rune(int(c.Z*255)))
			stoneColors[key] = struct{}{}
		})
	}
	if len(stoneColors) < len(FortressThemes()) {
		t.Errorf("expected distinct primary stone colors across themes, got %d unique", len(stoneColors))
	}
}

func TestFortressGenGatehouseArchwayBounds(t *testing.T) {
	sc, stats, err := BuildFortress(FortressSpec{
		Piece:       FortressPieceGatehouse,
		Theme:       FortressThemeStone,
		Size:        12.0,
		WallHeight:  6.5,
		TowerHeight: 11.0,
		Seed:        1,
	})
	if err != nil {
		t.Fatalf("BuildFortress(gatehouse): %v", err)
	}
	if stats.GateOpening == nil {
		t.Fatal("gatehouse missing GateOpening")
	}
	goOpen := stats.GateOpening
	if goOpen.Width < 2.5 || goOpen.Height < 3.0 || goOpen.Depth < 2.5 {
		t.Fatalf("gatehouse opening too small: %+v", goOpen)
	}
	if math.Abs(goOpen.Bounds.Min[1]) > 1e-6 {
		t.Errorf("gate opening not grounded at Y=0: %+v", goOpen.Bounds)
	}
	if math.Abs((goOpen.Bounds.Max[0]-goOpen.Bounds.Min[0])-goOpen.Width) > 1e-6 {
		t.Errorf("gate opening width mismatch: width=%v bounds=%+v", goOpen.Width, goOpen.Bounds)
	}
	if math.Abs((goOpen.Bounds.Max[1]-goOpen.Bounds.Min[1])-goOpen.Height) > 1e-6 {
		t.Errorf("gate opening height mismatch: height=%v bounds=%+v", goOpen.Height, goOpen.Bounds)
	}

	// Verify the lower tunnel passage centerline is genuinely open (no stone mesh vertices inside the clear throat).
	halfClearW := goOpen.Width*0.5 - 0.15
	clearH := goOpen.Height * 0.30
	for _, part := range sc.Built.Drawables[0].Parts {
		if part.Material.Name != "stone" {
			continue
		}
		for _, p := range part.Mesh.Positions {
			if math.Abs(float64(p.X)) < halfClearW &&
				float64(p.Y) > 0.05 && float64(p.Y) < clearH &&
				float64(p.Z) > goOpen.Bounds.Min[2]+0.05 && float64(p.Z) < goOpen.Bounds.Max[2]-0.05 {
				t.Fatalf("stone vertex blocks gatehouse tunnel passage at %+v (opening=%+v)", p, goOpen.Bounds)
			}
		}
	}
}

func TestFortressGenScaleAndGrounding(t *testing.T) {
	_, s1, err := BuildFortress(FortressSpec{Piece: FortressPieceFortress, Scale: 1.0, Seed: 5})
	if err != nil {
		t.Fatalf("BuildFortress scale=1: %v", err)
	}
	_, s2, err := BuildFortress(FortressSpec{Piece: FortressPieceFortress, Scale: 1.5, Seed: 5})
	if err != nil {
		t.Fatalf("BuildFortress scale=1.5: %v", err)
	}
	if math.Abs(s2.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled fortress not grounded at Y=0: minY=%v", s2.Bounds.Min[1])
	}
	if math.Abs(s2.Bounds.Max[1]-s1.Bounds.Max[1]*1.5) > 1e-2 {
		t.Errorf("scaled height = %v, want ~%v", s2.Bounds.Max[1], s1.Bounds.Max[1]*1.5)
	}
	if math.Abs(s2.GateOpening.Width-s1.GateOpening.Width*1.5) > 1e-3 {
		t.Errorf("scaled gate width = %v, want %v", s2.GateOpening.Width, s1.GateOpening.Width*1.5)
	}
}

func TestFortressGenDeterminismAndGLBRoundTrip(t *testing.T) {
	spec := FortressSpec{
		Piece:       FortressPieceFortress,
		Theme:       FortressThemeSnow,
		Size:        30.0,
		WallHeight:  6.0,
		TowerHeight: 12.0,
		Seed:        42,
	}
	sc1, stats1, err := BuildFortress(spec)
	if err != nil {
		t.Fatalf("BuildFortress 1: %v", err)
	}
	sc2, _, err := BuildFortress(spec)
	if err != nil {
		t.Fatalf("BuildFortress 2: %v", err)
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
		t.Fatal("identical FortressSpec should produce byte-identical GLB")
	}

	// Reload exported GLB via LoadModelFS to verify full round-trip.
	fsys := fstest.MapFS{"fortress.glb": {Data: glb1}}
	reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "fortress.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS round-trip: %v", err)
	}
	reloadedVerts := 0
	for _, d := range reloaded.Built.Drawables {
		for _, p := range d.Parts {
			reloadedVerts += len(p.Mesh.Positions)
		}
	}
	if reloadedVerts != stats1.Vertices {
		t.Errorf("round-trip vertex count = %d, want %d", reloadedVerts, stats1.Vertices)
	}

	// Different seed on corner-tower should vary geometry (cylindrical vs octagonal / roof).
	scA, _, err := BuildFortress(FortressSpec{Piece: FortressPieceCornerTower, Seed: 1})
	if err != nil {
		t.Fatalf("BuildFortress tower seed=1: %v", err)
	}
	scB, _, err := BuildFortress(FortressSpec{Piece: FortressPieceCornerTower, Seed: 2})
	if err != nil {
		t.Fatalf("BuildFortress tower seed=2: %v", err)
	}
	glbA, _, _ := sceneexportglb.ExportGLB(scA.Built, nil)
	glbB, _, _ := sceneexportglb.ExportGLB(scB.Built, nil)
	if bytes.Equal(glbA, glbB) {
		t.Fatal("different corner-tower seeds should produce distinct GLB output")
	}
}

func TestFortressGenValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec FortressSpec
	}{
		{"bad piece", FortressSpec{Piece: "moat"}},
		{"bad theme", FortressSpec{Theme: "neon"}},
		{"tiny size", FortressSpec{Size: 1.0}},
		{"huge size", FortressSpec{Size: 500.0}},
		{"tiny wall height", FortressSpec{WallHeight: 1.0}},
		{"tiny tower height", FortressSpec{TowerHeight: 1.5}},
		{"negative scale", FortressSpec{Scale: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildFortress(tc.spec); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
