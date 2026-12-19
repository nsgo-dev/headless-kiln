package authorcrowd

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// makeTestCrowdCharacterGLB builds a valid binary glTF with:
// - 4 materials: Skin, Eyes, Tunic, Cloak
// - UVs (TEXCOORD_0) on the body mesh
// - optional rigged skeleton + skin + animation clip
// - attachment socket node (socket_hand_r)
// - optional accessory subtrees: Hat (with HatFeather child), Cape, Backpack
func makeTestCrowdCharacterGLB(t *testing.T, minY, maxY float32, rigged bool) []byte {
	t.Helper()

	minP := [3]float32{-0.35, minY, -0.20}
	maxP := [3]float32{0.35, maxY, 0.20}
	verts := [][3]float32{
		{minP[0], minP[1], minP[2]},
		{maxP[0], minP[1], minP[2]},
		{maxP[0], maxP[1], minP[2]},
		{minP[0], maxP[1], minP[2]},
		{minP[0], minP[1], maxP[2]},
		{maxP[0], minP[1], maxP[2]},
		{maxP[0], maxP[1], maxP[2]},
		{minP[0], maxP[1], maxP[2]},
	}
	uvs := [][2]float32{
		{0, 0}, {1, 0}, {1, 1}, {0, 1},
		{0, 0}, {1, 0}, {1, 1}, {0, 1},
	}
	indices := []uint16{
		0, 1, 2, 0, 2, 3,
		4, 6, 5, 4, 7, 6,
		0, 4, 5, 0, 5, 1,
		2, 6, 7, 2, 7, 3,
	}

	var bin []byte
	posOff := 0
	for _, v := range verts {
		for _, c := range v {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
		}
	}
	posLen := len(bin) - posOff

	uvOff := len(bin)
	for _, uv := range uvs {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(uv[0]))
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(uv[1]))
	}
	uvLen := len(bin) - uvOff

	idxOff := len(bin)
	for _, idx := range indices {
		bin = binary.LittleEndian.AppendUint16(bin, idx)
	}
	idxLen := len(bin) - idxOff
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	bufferViews := []map[string]any{
		{"buffer": 0, "byteOffset": posOff, "byteLength": posLen, "target": 34962},
		{"buffer": 0, "byteOffset": uvOff, "byteLength": uvLen, "target": 34962},
		{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen, "target": 34963},
	}
	accessors := []map[string]any{
		{
			"bufferView":    0,
			"componentType": 5126,
			"count":         len(verts),
			"type":          "VEC3",
			"min":           []float32{minP[0], minP[1], minP[2]},
			"max":           []float32{maxP[0], maxP[1], maxP[2]},
		},
		{
			"bufferView":    1,
			"componentType": 5126,
			"count":         len(uvs),
			"type":          "VEC2",
		},
		{
			"bufferView":    2,
			"componentType": 5123,
			"count":         len(indices),
			"type":          "SCALAR",
		},
	}

	materials := []map[string]any{
		{
			"name": "Character_Skin",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.72, 0.50, 0.38, 1.0},
				"roughnessFactor": 0.62,
				"metallicFactor":  0.0,
			},
		},
		{
			"name": "Eyes",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.15, 0.35, 0.65, 1.0},
				"roughnessFactor": 0.12,
				"metallicFactor":  0.0,
			},
		},
		{
			"name": "Tunic",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.25, 0.45, 0.30, 1.0},
				"roughnessFactor": 0.80,
				"metallicFactor":  0.05,
			},
		},
		{
			"name": "Cloak",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float64{0.55, 0.18, 0.18, 1.0},
				"roughnessFactor": 0.75,
				"metallicFactor":  0.02,
			},
		},
	}

	meshes := []map[string]any{
		{
			"name": "BodyMesh",
			"primitives": []map[string]any{
				{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "indices": 2, "material": 0},
				{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "indices": 2, "material": 1},
				{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "indices": 2, "material": 2},
			},
		},
		{
			"name": "AccessoryMesh",
			"primitives": []map[string]any{
				{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "indices": 2, "material": 3},
			},
		},
	}

	// Nodes:
	// 0: BodyMesh
	// 1: Hat (children: [2])
	// 2: HatFeather
	// 3: Cape
	// 4: Backpack
	// 5: socket_hand_r (empty attachment socket)
	nodes := []map[string]any{
		{"name": "BodyMesh", "mesh": 0},
		{"name": "Hat", "mesh": 1, "children": []int{2}},
		{"name": "HatFeather", "mesh": 1},
		{"name": "Cape", "mesh": 1},
		{"name": "Backpack", "mesh": 1},
		{"name": "socket_hand_r", "translation": []float64{0.3, 1.0, 0.0}},
	}
	sceneNodes := []int{0, 1, 3, 4, 5}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0", "generator": "kiln-crowd-test"},
		"materials":   materials,
		"meshes":      meshes,
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	if rigged {
		// Append 3 bone joints (indices 6, 7, 8): Hips -> Spine -> Head
		hipsIdx := len(nodes)
		spineIdx := hipsIdx + 1
		headIdx := hipsIdx + 2
		nodes = append(nodes,
			map[string]any{"name": "Hips", "translation": []float64{0, float64(minY) + 0.9, 0}, "children": []int{spineIdx}},
			map[string]any{"name": "Spine", "translation": []float64{0, 0.35, 0}, "children": []int{headIdx}},
			map[string]any{"name": "Head", "translation": []float64{0, 0.35, 0}},
		)
		sceneNodes = append(sceneNodes, hipsIdx)
		nodes[0]["skin"] = 0

		// Add identity inverseBindMatrices for the 3 joints.
		ibmOff := len(bin)
		ident := [16]float32{
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		}
		for range 3 {
			for _, f := range ident {
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
			}
		}
		ibmLen := len(bin) - ibmOff
		ibmBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{"buffer": 0, "byteOffset": ibmOff, "byteLength": ibmLen})
		ibmAccIdx := len(accessors)
		accessors = append(accessors, map[string]any{"bufferView": ibmBVIdx, "componentType": 5126, "count": 3, "type": "MAT4"})

		// Add simple 2-keyframe idle animation on Spine.
		tOff := len(bin)
		for _, v := range []float32{0, 1} {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		tLen := len(bin) - tOff
		rOff := len(bin)
		for _, q := range [][4]float32{{0, 0, 0, 1}, {0, 0.1, 0, 0.9949874}} {
			for _, f := range q {
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
			}
		}
		rLen := len(bin) - rOff

		tBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{"buffer": 0, "byteOffset": tOff, "byteLength": tLen})
		rBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{"buffer": 0, "byteOffset": rOff, "byteLength": rLen})

		tAccIdx := len(accessors)
		accessors = append(accessors, map[string]any{"bufferView": tBVIdx, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}})
		rAccIdx := len(accessors)
		accessors = append(accessors, map[string]any{"bufferView": rBVIdx, "componentType": 5126, "count": 2, "type": "VEC4"})

		doc["bufferViews"] = bufferViews
		doc["accessors"] = accessors
		doc["skins"] = []map[string]any{
			{
				"name":                "HeroRig",
				"joints":              []int{hipsIdx, spineIdx, headIdx},
				"skeleton":            hipsIdx,
				"inverseBindMatrices": ibmAccIdx,
			},
		}
		doc["animations"] = []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": tAccIdx, "output": rAccIdx, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": spineIdx, "path": "rotation"}},
				},
			},
		}
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["nodes"] = nodes
	doc["scenes"] = []map[string]any{{"name": "Scene", "nodes": sceneNodes}}
	doc["scene"] = 0

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test GLB JSON: %v", err)
	}
	return authormeshislands.PackGLBBytes(jb, bin)
}

func TestGenerateCrowdVariantsDistinctValidAndPreservesRigAnimUVSockets(t *testing.T) {
	src := makeTestCrowdCharacterGLB(t, 0.0, 1.8, true)

	manifest, arts, err := GenerateCrowdVariants(src, "hero.glb", CrowdOptions{
		Count:        6,
		Seed:         42,
		HueJitterDeg: 25,
		SatJitter:    0.15,
		ValJitter:    0.15,
		RoughJitter:  0.10,
		MetalJitter:  0.05,
		HeightRange:  CrowdRange{Min: 0.92, Max: 1.08},
		WidthRange:   CrowdRange{Min: 0.94, Max: 1.06},
	})
	if err != nil {
		t.Fatalf("GenerateCrowdVariants: %v", err)
	}
	if len(arts) != 6 || len(manifest.Variants) != 6 {
		t.Fatalf("expected 6 variants, got %d artifacts / %d manifest entries", len(arts), len(manifest.Variants))
	}
	if manifest.SharedSkeletonHash == "" || manifest.SkeletonBoneCount != 3 {
		t.Fatalf("expected shared skeleton hash with 3 bones, got hash=%q bones=%d", manifest.SharedSkeletonHash, manifest.SkeletonBoneCount)
	}

	seenColors := map[string]bool{}
	seenHeights := map[float64]bool{}
	for i, art := range arts {
		parsed, err := gltf.Load(art.GLB, nil)
		if err != nil {
			t.Fatalf("variant %d invalid GLB: %v", i, err)
		}
		if len(parsed.Skins) != 1 || len(parsed.Skins[0].Joints) != 3 {
			t.Fatalf("variant %d lost skinning: skins=%d", i, len(parsed.Skins))
		}
		if len(parsed.Animations) != 1 {
			t.Fatalf("variant %d lost animations: anims=%d", i, len(parsed.Animations))
		}
		if _, hasUV := parsed.Meshes[0].Primitives[0].Attributes["TEXCOORD_0"]; !hasUV {
			t.Fatalf("variant %d lost TEXCOORD_0 UVs", i)
		}
		socks, err := ListSockets(art.GLB)
		if err != nil || len(socks) != 1 || socks[0].Name != "socket_hand_r" {
			t.Fatalf("variant %d lost socket_hand_r: err=%v sockets=%+v", i, err, socks)
		}
		if art.Record.SkeletonHash != manifest.SharedSkeletonHash {
			t.Fatalf("variant %d skeleton hash %q != shared %q", i, art.Record.SkeletonHash, manifest.SharedSkeletonHash)
		}
		if art.Record.HeightScale < 0.92 || art.Record.HeightScale > 1.08 {
			t.Fatalf("variant %d heightScale %v out of [0.92, 1.08]", i, art.Record.HeightScale)
		}
		if art.Record.WidthScale < 0.94 || art.Record.WidthScale > 1.06 {
			t.Fatalf("variant %d widthScale %v out of [0.94, 1.06]", i, art.Record.WidthScale)
		}
		seenHeights[art.Record.HeightScale] = true
		seenColors[art.Record.Materials[2].BaseColorHex] = true
	}
	if len(seenColors) < 4 {
		t.Fatalf("expected distinct tunic colors across variants, got %d unique", len(seenColors))
	}
	if len(seenHeights) < 4 {
		t.Fatalf("expected distinct height scales across variants, got %d unique", len(seenHeights))
	}
}

func TestGenerateCrowdVariantsLockMaterials(t *testing.T) {
	src := makeTestCrowdCharacterGLB(t, 0.0, 1.8, false)

	manifest, arts, err := GenerateCrowdVariants(src, "hero.glb", CrowdOptions{
		Count:         4,
		Seed:          7,
		Palette:       CrowdPaletteCyberpunk,
		HueJitterDeg:  30,
		SatJitter:     0.2,
		ValJitter:     0.2,
		RoughJitter:   0.15,
		LockMaterials: []string{"skin", "eyes"},
	})
	if err != nil {
		t.Fatalf("GenerateCrowdVariants: %v", err)
	}

	origParsed, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	origSkin := origParsed.Materials[0].BaseColorFactor
	origEyes := origParsed.Materials[1].BaseColorFactor

	for i, art := range arts {
		rec := manifest.Variants[i]
		if !rec.Materials[0].Locked || !rec.Materials[1].Locked {
			t.Fatalf("variant %d expected Skin and Eyes to be locked: %+v", i, rec.Materials[:2])
		}
		if rec.Materials[2].Locked || rec.Materials[3].Locked {
			t.Fatalf("variant %d expected Tunic and Cloak to be unlocked", i)
		}
		parsed, err := gltf.Load(art.GLB, nil)
		if err != nil {
			t.Fatalf("variant %d parse: %v", i, err)
		}
		gotSkin := parsed.Materials[0].BaseColorFactor
		gotEyes := parsed.Materials[1].BaseColorFactor
		if gotSkin != origSkin {
			t.Fatalf("variant %d Skin material mutated: got %v, want %v", i, gotSkin, origSkin)
		}
		if gotEyes != origEyes {
			t.Fatalf("variant %d Eyes material mutated: got %v, want %v", i, gotEyes, origEyes)
		}
	}
}

func TestGenerateCrowdVariantsFeetGroundedAtZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		minY float32
		maxY float32
	}{
		{name: "already_grounded", minY: 0.0, maxY: 1.8},
		{name: "floating_above_ground", minY: 0.35, maxY: 2.15},
		{name: "sunk_below_ground", minY: -0.5, maxY: 1.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := makeTestCrowdCharacterGLB(t, tc.minY, tc.maxY, false)
			_, arts, err := GenerateCrowdVariants(src, "prop.glb", CrowdOptions{
				Count:       5,
				Seed:        99,
				HeightRange: CrowdRange{Min: 0.85, Max: 1.20},
				WidthRange:  CrowdRange{Min: 0.90, Max: 1.15},
			})
			if err != nil {
				t.Fatalf("GenerateCrowdVariants: %v", err)
			}
			origHeight := float64(tc.maxY - tc.minY)
			for i, art := range arts {
				g, err := DecodeGLBSocketDoc(art.GLB)
				if err != nil {
					t.Fatalf("decode variant %d: %v", i, err)
				}
				b := g.worldBounds()
				if math.Abs(b.Min[1]) > 1e-4 {
					t.Fatalf("variant %d feet not grounded at y=0: minY=%v", i, b.Min[1])
				}
				wantHeight := origHeight * art.Record.HeightScale
				gotHeight := b.Max[1] - b.Min[1]
				if math.Abs(gotHeight-wantHeight) > 1e-3 {
					t.Fatalf("variant %d height=%v, want %v", i, gotHeight, wantHeight)
				}
			}
		})
	}
}

func TestGenerateCrowdVariantsOptionalNodeToggling(t *testing.T) {
	src := makeTestCrowdCharacterGLB(t, 0.0, 1.8, true)

	// Chance = 0 removes all matched optional nodes (and their children), never touching skin joints.
	manifestOff, artsOff, err := GenerateCrowdVariants(src, "hero.glb", CrowdOptions{
		Count:             2,
		Seed:              11,
		OptionalNodes:     []string{"hat", "cape", "backpack", "Hips"},
		OptionalChance:    0.0,
		HasOptionalChance: true,
	})
	if err != nil {
		t.Fatalf("GenerateCrowdVariants(chance=0): %v", err)
	}
	for i, art := range artsOff {
		rec := manifestOff.Variants[i]
		if len(rec.EnabledNodes) != 0 || len(rec.DisabledNodes) != 3 {
			t.Fatalf("variant %d expected 0 enabled / 3 disabled (Hips protected), got enabled=%v disabled=%v", i, rec.EnabledNodes, rec.DisabledNodes)
		}
		parsed, err := gltf.Load(art.GLB, nil)
		if err != nil {
			t.Fatalf("variant %d invalid GLB after node removal: %v", i, err)
		}
		for _, n := range parsed.Nodes {
			if n.Name == "Hat" || n.Name == "HatFeather" || n.Name == "Cape" || n.Name == "Backpack" {
				t.Fatalf("variant %d still contains removed optional node %q", i, n.Name)
			}
		}
		if len(parsed.Skins) != 1 || len(parsed.Skins[0].Joints) != 3 {
			t.Fatalf("variant %d skin joints were damaged by optional node toggle", i)
		}
	}

	// Chance = 0.5 across 12 variants produces a mix of enabled and disabled states.
	manifestMix, _, err := GenerateCrowdVariants(src, "hero.glb", CrowdOptions{
		Count:             12,
		Seed:              123,
		OptionalNodes:     []string{"hat", "cape", "backpack"},
		OptionalChance:    0.5,
		HasOptionalChance: true,
	})
	if err != nil {
		t.Fatalf("GenerateCrowdVariants(chance=0.5): %v", err)
	}
	sawEnabled, sawDisabled := false, false
	for _, v := range manifestMix.Variants {
		if len(v.EnabledNodes) > 0 {
			sawEnabled = true
		}
		if len(v.DisabledNodes) > 0 {
			sawDisabled = true
		}
	}
	if !sawEnabled || !sawDisabled {
		t.Fatalf("expected mix of enabled and disabled optional nodes across 12 variants")
	}
}

func TestGenerateCrowdVariantsFactionPalettesAndDeterminism(t *testing.T) {
	src := makeTestCrowdCharacterGLB(t, 0.0, 1.8, false)

	for _, palName := range CrowdPalettes {
		pal, err := ParseCrowdPalette(palName)
		if err != nil {
			t.Fatalf("ParseCrowdPalette(%q): %v", palName, err)
		}
		m1, a1, err := GenerateCrowdVariants(src, "npc.glb", CrowdOptions{
			Count:        3,
			Seed:         2026,
			Palette:      pal,
			HueJitterDeg: 6,
			SatJitter:    0.05,
			ValJitter:    0.05,
			RoughJitter:  0.05,
		})
		if err != nil {
			t.Fatalf("palette %q: %v", palName, err)
		}
		m2, a2, err := GenerateCrowdVariants(src, "npc.glb", CrowdOptions{
			Count:        3,
			Seed:         2026,
			Palette:      pal,
			HueJitterDeg: 6,
			SatJitter:    0.05,
			ValJitter:    0.05,
			RoughJitter:  0.05,
		})
		if err != nil {
			t.Fatalf("palette %q rerun: %v", palName, err)
		}
		if m1.Palette != palName || m2.Palette != palName {
			t.Fatalf("palette mismatch: %q vs %q", m1.Palette, palName)
		}
		for i := range a1 {
			if !bytes.Equal(a1[i].GLB, a2[i].GLB) {
				t.Fatalf("palette %q variant %d is not deterministic", palName, i)
			}
			if a1[i].Record.Materials[2].PaletteSwatch == "" {
				t.Fatalf("palette %q variant %d missing palette swatch label", palName, i)
			}
		}
	}
}
