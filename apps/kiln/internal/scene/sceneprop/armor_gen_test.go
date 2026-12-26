package sceneprop

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestArmorGenAllPiecesAndGLBRoundTrip(t *testing.T) {
	pieces := ArmorPieces()
	if len(pieces) != 8 {
		t.Fatalf("expected 8 armor pieces, got %d: %v", len(pieces), pieces)
	}

	wantSockets := map[string]string{
		ArmorPieceHelmet:     "socket_head",
		ArmorPiecePauldron:   "socket_shoulder_l",
		ArmorPieceChestplate: "socket_chest",
		ArmorPieceGauntlet:   "socket_forearm_l",
		ArmorPieceGreaves:    "socket_shin_l",
		ArmorPieceShield:     "socket_hand_l",
		ArmorPieceCape:       "socket_back",
		ArmorPieceBackpack:   "socket_back",
	}

	for _, piece := range pieces {
		t.Run(piece, func(t *testing.T) {
			sc, stats, err := BuildArmor(ArmorSpec{
				Piece:    piece,
				Material: ArmorMaterialSteel,
				Ornate:   0.6,
				Seed:     1,
			})
			if err != nil {
				t.Fatalf("BuildArmor(%s): %v", piece, err)
			}
			if stats.Piece != piece {
				t.Fatalf("piece = %q, want %q", stats.Piece, piece)
			}
			if stats.Socket != wantSockets[piece] {
				t.Errorf("socket = %q, want %q", stats.Socket, wantSockets[piece])
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", piece)
			}
			if len(stats.Materials) == 0 {
				t.Fatalf("expected at least one material on %s", piece)
			}
			if stats.HasVertexColors {
				t.Errorf("%s has vertex colors by default", piece)
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
			}
			for i, p := range parts {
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

			// Valid GLB export and round-trip parse.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", piece, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
			gdoc, err := gltf.LoadFS(fstest.MapFS{"armor.glb": {Data: glb}}, "armor.glb")
			if err != nil {
				t.Fatalf("gltf.LoadFS(%s): %v", piece, err)
			}
			if len(gdoc.Meshes) == 0 || len(gdoc.Materials) != len(parts) {
				t.Fatalf("round-trip GLB meshes=%d materials=%d (want %d)", len(gdoc.Meshes), len(gdoc.Materials), len(parts))
			}
			rtTris := 0
			for _, m := range gdoc.Meshes {
				for _, prim := range m.Primitives {
					if len(prim.Positions) == 0 || len(prim.Normals) != len(prim.Positions) || len(prim.TexCoords0) != len(prim.Positions) {
						t.Errorf("round-trip primitive missing attributes: pos=%d nrm=%d uv=%d", len(prim.Positions), len(prim.Normals), len(prim.TexCoords0))
					}
					rtTris += len(prim.Indices) / 3
				}
			}
			if rtTris != stats.Triangles {
				t.Errorf("round-trip triangles = %d, want %d", rtTris, stats.Triangles)
			}
		})
	}
}

func TestArmorGenAllMaterialsDistinctPBR(t *testing.T) {
	mats := ArmorMaterials()
	if len(mats) != 6 {
		t.Fatalf("expected 6 armor materials, got %d: %v", len(mats), mats)
	}

	type sig struct {
		r, g, b, met, rough float32
	}
	seen := make(map[sig]string, len(mats))

	for _, matName := range mats {
		sc, stats, err := BuildArmor(ArmorSpec{
			Piece:    ArmorPieceChestplate,
			Material: matName,
			Ornate:   0.5,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("BuildArmor(material=%s): %v", matName, err)
		}
		if stats.Material != matName {
			t.Errorf("material = %q, want %q", stats.Material, matName)
		}
		parts := sc.Built.Drawables[0].Parts
		plate := parts[0].Material
		if plate.Name != "plate" {
			t.Fatalf("first part material = %q, want plate", plate.Name)
		}
		s := sig{plate.BaseColor.X, plate.BaseColor.Y, plate.BaseColor.Z, plate.Metallic, plate.Roughness}
		if prev, dup := seen[s]; dup {
			t.Errorf("material %q shares identical plate PBR with %q", matName, prev)
		}
		seen[s] = matName

		// Verify metallic vs dielectric presets.
		switch matName {
		case ArmorMaterialIron, ArmorMaterialSteel, ArmorMaterialGold:
			if plate.Metallic < 0.8 {
				t.Errorf("%s plate metallic = %v, want >= 0.8", matName, plate.Metallic)
			}
		case ArmorMaterialLeather:
			if plate.Metallic > 0.2 || plate.Roughness < 0.6 {
				t.Errorf("leather plate metallic=%v roughness=%v, want dielectric rough", plate.Metallic, plate.Roughness)
			}
		case ArmorMaterialObsidian, ArmorMaterialScifiComposite:
			// Verify trim carries emissive accent.
			foundEmissive := false
			for _, p := range parts {
				if p.Material.Name == "trim" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Errorf("%s expected emissive accent on trim material", matName)
			}
		}
	}
}

func TestArmorGenSideMirroringAndPairs(t *testing.T) {
	pairedPieces := []struct {
		piece       string
		leftSocket  string
		rightSocket string
		pairSocket  string
	}{
		{ArmorPiecePauldron, "socket_shoulder_l", "socket_shoulder_r", "socket_shoulders"},
		{ArmorPieceGauntlet, "socket_forearm_l", "socket_forearm_r", "socket_forearms"},
		{ArmorPieceGreaves, "socket_shin_l", "socket_shin_r", "socket_shins"},
	}

	for _, tc := range pairedPieces {
		t.Run(tc.piece, func(t *testing.T) {
			_, leftSt, err := BuildArmor(ArmorSpec{Piece: tc.piece, Side: ArmorSideLeft, Ornate: 0.5, Seed: 3})
			if err != nil {
				t.Fatalf("left: %v", err)
			}
			_, rightSt, err := BuildArmor(ArmorSpec{Piece: tc.piece, Side: ArmorSideRight, Ornate: 0.5, Seed: 3})
			if err != nil {
				t.Fatalf("right: %v", err)
			}
			_, pairSt, err := BuildArmor(ArmorSpec{Piece: tc.piece, Side: ArmorSidePair, Ornate: 0.5, Seed: 3})
			if err != nil {
				t.Fatalf("pair: %v", err)
			}

			if leftSt.Socket != tc.leftSocket || rightSt.Socket != tc.rightSocket || pairSt.Socket != tc.pairSocket {
				t.Errorf("sockets = (%q, %q, %q), want (%q, %q, %q)",
					leftSt.Socket, rightSt.Socket, pairSt.Socket, tc.leftSocket, tc.rightSocket, tc.pairSocket)
			}
			if leftSt.Vertices != rightSt.Vertices || leftSt.Triangles != rightSt.Triangles {
				t.Errorf("left/right counts mismatch: (%d,%d) vs (%d,%d)", leftSt.Vertices, leftSt.Triangles, rightSt.Vertices, rightSt.Triangles)
			}
			if pairSt.Vertices != 2*leftSt.Vertices || pairSt.Triangles != 2*leftSt.Triangles {
				t.Errorf("pair counts (%d,%d) != 2*left (%d,%d)", pairSt.Vertices, pairSt.Triangles, 2*leftSt.Vertices, 2*leftSt.Triangles)
			}

			// Right X bounds must be exact reflection of left X bounds.
			if math.Abs(rightSt.Bounds.Min[0]+leftSt.Bounds.Max[0]) > 1e-4 || math.Abs(rightSt.Bounds.Max[0]+leftSt.Bounds.Min[0]) > 1e-4 {
				t.Errorf("X mirror bounds mismatch: left=[%.4f, %.4f] right=[%.4f, %.4f]",
					leftSt.Bounds.Min[0], leftSt.Bounds.Max[0], rightSt.Bounds.Min[0], rightSt.Bounds.Max[0])
			}
			// Pair X bounds must be symmetric around 0.
			if math.Abs(pairSt.Bounds.Min[0]+pairSt.Bounds.Max[0]) > 1e-4 {
				t.Errorf("pair X bounds not symmetric: [%.4f, %.4f]", pairSt.Bounds.Min[0], pairSt.Bounds.Max[0])
			}
		})
	}

	// Shield supports left and right mirroring with socket_hand_l / socket_hand_r.
	_, shL, err := BuildArmor(ArmorSpec{Piece: ArmorPieceShield, Side: ArmorSideLeft, Ornate: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("shield left: %v", err)
	}
	_, shR, err := BuildArmor(ArmorSpec{Piece: ArmorPieceShield, Side: ArmorSideRight, Ornate: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("shield right: %v", err)
	}
	if shL.Socket != "socket_hand_l" || shR.Socket != "socket_hand_r" {
		t.Errorf("shield sockets = (%q, %q), want (socket_hand_l, socket_hand_r)", shL.Socket, shR.Socket)
	}
	if math.Abs(shR.Bounds.Min[0]+shL.Bounds.Max[0]) > 1e-4 || math.Abs(shR.Bounds.Max[0]+shL.Bounds.Min[0]) > 1e-4 {
		t.Errorf("shield X mirror bounds mismatch: left=[%.4f, %.4f] right=[%.4f, %.4f]",
			shL.Bounds.Min[0], shL.Bounds.Max[0], shR.Bounds.Min[0], shR.Bounds.Max[0])
	}
}

func TestArmorGenCapeVertexColorPinWeights(t *testing.T) {
	sc, stats, err := BuildArmor(ArmorSpec{
		Piece:      ArmorPieceCape,
		Material:   ArmorMaterialSteel,
		Ornate:     0.5,
		Seed:       2,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildArmor(cape): %v", err)
	}
	if !stats.HasVertexColors {
		t.Fatalf("expected HasVertexColors=true for cape")
	}

	var clothPartIdx = -1
	for i, p := range sc.Built.Drawables[0].Parts {
		if p.Material.Name == "cloth" {
			clothPartIdx = i
			break
		}
	}
	if clothPartIdx < 0 {
		t.Fatalf("cape missing cloth part")
	}
	cp := sc.Built.Drawables[0].Parts[clothPartIdx]
	if !cp.Material.DoubleSided {
		t.Errorf("expected cape cloth material to be DoubleSided")
	}
	if len(cp.VertexColors) != len(cp.Mesh.Positions) || len(cp.Mesh.LinearColors) != len(cp.Mesh.Positions) {
		t.Fatalf("cape vertex colors mismatch: vc=%d lc=%d pos=%d", len(cp.VertexColors), len(cp.Mesh.LinearColors), len(cp.Mesh.Positions))
	}

	// Find min Y (hem) and max Y (shoulders) and verify R=0 at shoulders, R=1 at hem.
	minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, pos := range cp.Mesh.Positions {
		if pos.Y < minY {
			minY = pos.Y
		}
		if pos.Y > maxY {
			maxY = pos.Y
		}
	}
	shoulderCount, hemCount := 0, 0
	for i, pos := range cp.Mesh.Positions {
		r := cp.VertexColors[i].X
		if r < -1e-5 || r > 1+1e-5 {
			t.Fatalf("vertex %d pin weight R=%v out of [0, 1]", i, r)
		}
		if math.Abs(float64(pos.Y-maxY)) < 1e-4 {
			shoulderCount++
			if math.Abs(float64(r)) > 1e-5 {
				t.Errorf("shoulder vertex %d (y=%.4f): R=%v, want 0", i, pos.Y, r)
			}
		}
		if math.Abs(float64(pos.Y-minY)) < 1e-4 {
			hemCount++
			if math.Abs(float64(r-1.0)) > 1e-5 {
				t.Errorf("hem vertex %d (y=%.4f): R=%v, want 1", i, pos.Y, r)
			}
		}
	}
	if shoulderCount == 0 || hemCount == 0 {
		t.Fatalf("expected shoulder (%d) and hem (%d) vertices", shoulderCount, hemCount)
	}

	// Verify COLOR_0 pin weights survive GLB export round-trip.
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(cape): %v", err)
	}
	gdoc, err := gltf.LoadFS(fstest.MapFS{"cape.glb": {Data: glb}}, "cape.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS(cape): %v", err)
	}
	foundColor0 := false
	for _, m := range gdoc.Meshes {
		for _, prim := range m.Primitives {
			if len(prim.Colors0) > 0 {
				foundColor0 = true
				hasZero, hasOne := false, false
				for _, c := range prim.Colors0 {
					if c.X <= 1e-4 {
						hasZero = true
					}
					if c.X >= 1.0-1e-4 {
						hasOne = true
					}
				}
				if !hasZero || !hasOne {
					t.Errorf("round-trip COLOR_0 missing R=0 (%v) or R=1 (%v)", hasZero, hasOne)
				}
			}
		}
	}
	if !foundColor0 {
		t.Errorf("round-trip cape GLB missing COLOR_0 attribute")
	}
}

func TestArmorGenDeterminismOrnateSeedAndScale(t *testing.T) {
	spec := ArmorSpec{
		Piece:    ArmorPieceHelmet,
		Material: ArmorMaterialGold,
		Scale:    1.2,
		Ornate:   0.8,
		Seed:     17,
	}
	sc1, st1, err := BuildArmor(spec)
	if err != nil {
		t.Fatalf("BuildArmor 1: %v", err)
	}
	sc2, st2, err := BuildArmor(spec)
	if err != nil {
		t.Fatalf("BuildArmor 2: %v", err)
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

	// Higher ornate produces more detail triangles than plain ornate=0.
	_, plainSt, err := BuildArmor(ArmorSpec{Piece: ArmorPieceHelmet, Ornate: 0, Seed: 1})
	if err != nil {
		t.Fatalf("plain helmet: %v", err)
	}
	_, ornateSt, err := BuildArmor(ArmorSpec{Piece: ArmorPieceHelmet, Ornate: 1.0, Seed: 1})
	if err != nil {
		t.Fatalf("ornate helmet: %v", err)
	}
	if ornateSt.Triangles <= plainSt.Triangles {
		t.Errorf("expected ornate=1 triangles (%d) > ornate=0 triangles (%d)", ornateSt.Triangles, plainSt.Triangles)
	}

	// Different seeds produce distinct variants for shield and helmet.
	for _, piece := range []string{ArmorPieceHelmet, ArmorPieceShield, ArmorPieceCape} {
		var first []byte
		differs := false
		for seed := int64(1); seed <= 6; seed++ {
			sc, _, err := BuildArmor(ArmorSpec{Piece: piece, Ornate: 0.5, Seed: seed})
			if err != nil {
				t.Fatalf("BuildArmor(%s, seed=%d): %v", piece, seed, err)
			}
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s, seed=%d): %v", piece, seed, err)
			}
			if first == nil {
				first = glb
			} else if !bytes.Equal(first, glb) {
				differs = true
				break
			}
		}
		if !differs {
			t.Errorf("expected different seeds to produce distinct %s geometry", piece)
		}
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildArmor(ArmorSpec{Piece: ArmorPieceChestplate, Scale: 1.0, Ornate: 0.5, Seed: 5})
	if err != nil {
		t.Fatalf("chestplate 1x: %v", err)
	}
	_, stTwo, err := BuildArmor(ArmorSpec{Piece: ArmorPieceChestplate, Scale: 2.0, Ornate: 0.5, Seed: 5})
	if err != nil {
		t.Fatalf("chestplate 2x: %v", err)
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

func TestArmorGenValidation(t *testing.T) {
	badCases := []ArmorSpec{
		{Piece: "boots"},
		{Piece: ArmorPieceHelmet, Material: "mithril"},
		{Piece: ArmorPieceHelmet, Side: ArmorSideLeft},
		{Piece: ArmorPieceShield, Side: ArmorSidePair},
		{Piece: ArmorPiecePauldron, Side: "top"},
		{Piece: ArmorPieceHelmet, Scale: -1},
		{Piece: ArmorPieceHelmet, Scale: math.NaN()},
		{Piece: ArmorPieceHelmet, Scale: math.Inf(1)},
		{Piece: ArmorPieceHelmet, Ornate: -0.1},
		{Piece: ArmorPieceHelmet, Ornate: 1.2},
		{Piece: ArmorPieceHelmet, Ornate: math.NaN()},
		{Piece: ArmorPieceHelmet, WindColors: true},
	}
	for i, bad := range badCases {
		if _, _, err := BuildArmor(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
