package author

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"image/color"
	"math"
	"testing"
)

type destructTestGLBDoc struct {
	Nodes []struct {
		Name        string    `json:"name"`
		Mesh        *int      `json:"mesh"`
		Translation []float64 `json:"translation"`
	} `json:"nodes"`
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
			Material   *int           `json:"material"`
		} `json:"primitives"`
	} `json:"meshes"`
	Materials []struct {
		Name string `json:"name"`
		PBR  *struct {
			BaseColorFactor []float64 `json:"baseColorFactor"`
			RoughnessFactor *float64  `json:"roughnessFactor"`
		} `json:"pbrMetallicRoughness"`
	} `json:"materials"`
	Accessors []struct {
		BufferView    int    `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	} `json:"accessors"`
	BufferViews []struct {
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
}

func parseTestGLB(t *testing.T, glb []byte) (destructTestGLBDoc, []byte) {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("GLB too short: %d bytes", len(glb))
	}
	if binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 {
		t.Fatalf("bad GLB magic")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		t.Fatalf("first GLB chunk is not JSON")
	}
	var doc destructTestGLBDoc
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON: %v", err)
	}
	var bin []byte
	binOff := 20 + jLen
	if binOff+8 <= len(glb) {
		bLen := int(binary.LittleEndian.Uint32(glb[binOff : binOff+4]))
		if binary.LittleEndian.Uint32(glb[binOff+4:binOff+8]) == 0x004E4942 && binOff+8+bLen <= len(glb) {
			bin = glb[binOff+8 : binOff+8+bLen]
		}
	}
	return doc, bin
}

func readTestVec2Accessor(t *testing.T, doc destructTestGLBDoc, bin []byte, accIdx int) [][2]float32 {
	t.Helper()
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC2" || acc.ComponentType != 5126 {
		t.Fatalf("accessor %d want VEC2 float32, got %s/%d", accIdx, acc.Type, acc.ComponentType)
	}
	bv := doc.BufferViews[acc.BufferView]
	stride := bv.ByteStride
	if stride == 0 {
		stride = 8
	}
	out := make([][2]float32, acc.Count)
	base := bv.ByteOffset + acc.ByteOffset
	for i := range acc.Count {
		off := base + i*stride
		u := math.Float32frombits(binary.LittleEndian.Uint32(bin[off : off+4]))
		v := math.Float32frombits(binary.LittleEndian.Uint32(bin[off+4 : off+8]))
		out[i] = [2]float32{u, v}
	}
	return out
}

func TestDestructKitAllMaterialPresets(t *testing.T) {
	box, err := cadcore.Box(1, 1, 1) // volume = 1.0 m^3
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}

	masses := make(map[string]float64, len(DestructMaterialNames))
	impulses := make(map[string]float64, len(DestructMaterialNames))

	for _, matName := range DestructMaterialNames {
		kit, err := BuildDestructibleKit(box, DestructKitOptions{
			Name:     "crate_" + matName,
			Chunks:   6,
			Material: matName,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("BuildDestructibleKit(%s): %v", matName, err)
		}
		m := kit.Manifest
		if m.MaterialPreset.Name != matName {
			t.Errorf("%s: preset name = %q", matName, m.MaterialPreset.Name)
		}
		if m.MaterialPreset.DensityKgM3 <= 0 || m.MaterialPreset.Friction <= 0 || m.MaterialPreset.BreakThreshold <= 0 {
			t.Errorf("%s: non-positive physical params: %+v", matName, m.MaterialPreset)
		}
		if m.MaterialPreset.Restitution < 0 || m.MaterialPreset.Restitution > 1 {
			t.Errorf("%s: restitution out of [0,1]: %v", matName, m.MaterialPreset.Restitution)
		}
		if math.Abs(m.TotalVolume-1.0) > 1e-3 {
			t.Errorf("%s: TotalVolume = %v, want 1.0", matName, m.TotalVolume)
		}
		wantMass := m.TotalVolume * m.MaterialPreset.DensityKgM3
		if math.Abs(m.TotalMassKg-wantMass) > 1.0 {
			t.Errorf("%s: TotalMassKg = %v, want ~%v", matName, m.TotalMassKg, wantMass)
		}
		if m.RecommendedSwapImpulse <= 0 || math.IsNaN(m.RecommendedSwapImpulse) || math.IsInf(m.RecommendedSwapImpulse, 0) {
			t.Errorf("%s: invalid RecommendedSwapImpulse = %v", matName, m.RecommendedSwapImpulse)
		}
		masses[matName] = m.TotalMassKg
		impulses[matName] = m.RecommendedSwapImpulse
	}

	// Verify realistic mass scaling across presets: wood < ceramic < concrete < glass < stone < metal.
	if !(masses["wood"] < masses["ceramic"] &&
		masses["ceramic"] < masses["concrete"] &&
		masses["concrete"] < masses["glass"] &&
		masses["glass"] < masses["stone"] &&
		masses["stone"] < masses["metal"]) {
		t.Errorf("unexpected mass scaling across presets: %+v", masses)
	}

	// Verify swap impulse scales realistically: glass < ceramic < wood < concrete < stone < metal.
	if !(impulses["glass"] < impulses["ceramic"] &&
		impulses["ceramic"] < impulses["wood"] &&
		impulses["wood"] < impulses["concrete"] &&
		impulses["concrete"] < impulses["stone"] &&
		impulses["stone"] < impulses["metal"]) {
		t.Errorf("unexpected swap impulse scaling across presets: %+v", impulses)
	}
}

func TestDestructKitChunkNodesCOMCenteringMaterialsAndPlanarUVs(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	// Shift box off-origin to verify intact.glb preserves origin while fractured chunks center at COM.
	box.Translate(cadcore.Vec3{X: 1.0, Y: 0.5, Z: -0.5})

	innerCol := color.RGBA{R: 0xd0, G: 0x60, B: 0x30, A: 0xff}
	innerRough := 0.91
	kit, err := BuildDestructibleKit(box, DestructKitOptions{
		Name:           "barrel",
		Chunks:         12,
		Material:       "wood",
		InnerColor:     &innerCol,
		InnerRoughness: &innerRough,
		Seed:           42,
	})
	if err != nil {
		t.Fatalf("BuildDestructibleKit: %v", err)
	}

	m := kit.Manifest
	if m.ChunkCount != 12 || len(m.Chunks) != 12 {
		t.Fatalf("ChunkCount = %d (len=%d), want 12", m.ChunkCount, len(m.Chunks))
	}
	if !m.Watertight {
		t.Errorf("expected watertight chunks")
	}
	if m.InnerColor != "#d06030" {
		t.Errorf("InnerColor = %q, want #d06030", m.InnerColor)
	}
	if math.Abs(m.InnerRoughness-0.91) > 1e-4 {
		t.Errorf("InnerRoughness = %v, want 0.91", m.InnerRoughness)
	}

	// Inspect intact.glb: origin preserved (no translation on intact node) and has TEXCOORD_0.
	intactDoc, intactBin := parseTestGLB(t, kit.IntactGLB)
	foundIntact := false
	for _, n := range intactDoc.Nodes {
		if n.Name == "intact" {
			foundIntact = true
			if len(n.Translation) == 3 {
				for axis := range 3 {
					if math.Abs(n.Translation[axis]) > 1e-6 {
						t.Errorf("intact node translation[%d] = %v, want 0 (origin preserved)", axis, n.Translation[axis])
					}
				}
			}
		}
	}
	if !foundIntact {
		t.Errorf("intact.glb missing 'intact' node")
	}
	if len(intactDoc.Meshes) == 0 || len(intactDoc.Meshes[0].Primitives) == 0 {
		t.Fatalf("intact.glb has no mesh primitives")
	}
	if uvIdx, ok := intactDoc.Meshes[0].Primitives[0].Attributes["TEXCOORD_0"]; !ok {
		t.Errorf("intact.glb primitive missing TEXCOORD_0")
	} else {
		uvs := readTestVec2Accessor(t, intactDoc, intactBin, uvIdx)
		if len(uvs) == 0 {
			t.Errorf("intact.glb TEXCOORD_0 is empty")
		}
	}

	// Inspect fractured.glb: chunk_000..chunk_011, COM translations, outer+inner materials, planar cut-face UVs.
	fracDoc, fracBin := parseTestGLB(t, kit.FracturedGLB)
	outerMatIdx, innerMatIdx := -1, -1
	for i, mat := range fracDoc.Materials {
		switch mat.Name {
		case DestructOuterMaterialName:
			outerMatIdx = i
		case DestructInnerMaterialName:
			innerMatIdx = i
			if mat.PBR == nil || mat.PBR.RoughnessFactor == nil || math.Abs(*mat.PBR.RoughnessFactor-0.91) > 1e-3 {
				t.Errorf("inner material roughness = %+v, want 0.91", mat.PBR)
			}
		}
	}
	if outerMatIdx < 0 || innerMatIdx < 0 {
		t.Fatalf("fractured.glb missing outer (%d) or inner (%d) material", outerMatIdx, innerMatIdx)
	}

	nodeByName := make(map[string]int, len(fracDoc.Nodes))
	for i, n := range fracDoc.Nodes {
		nodeByName[n.Name] = i
	}

	innerUVChecked := 0
	for i, ch := range m.Chunks {
		wantName := "chunk_000"
		if i > 0 {
			wantName = ch.Name
		}
		if ch.Name != wantName || len(ch.Name) != 9 || ch.Name[:6] != "chunk_" {
			t.Errorf("chunk %d unexpected name %q", i, ch.Name)
		}
		if ch.Volume <= 0 || math.IsNaN(ch.Volume) || math.IsInf(ch.Volume, 0) {
			t.Errorf("%s invalid volume: %v", ch.Name, ch.Volume)
		}
		if ch.MassKg <= 0 || math.IsNaN(ch.MassKg) || math.IsInf(ch.MassKg, 0) {
			t.Errorf("%s invalid mass: %v", ch.Name, ch.MassKg)
		}
		for axis := range 3 {
			if ch.InertiaDiag[axis] <= 0 || math.IsNaN(ch.InertiaDiag[axis]) || math.IsInf(ch.InertiaDiag[axis], 0) {
				t.Errorf("%s invalid inertiaDiag[%d]: %v", ch.Name, axis, ch.InertiaDiag[axis])
			}
			if ch.DebrisVFXAnchor[axis] < ch.AABBMin[axis]-1e-4 || ch.DebrisVFXAnchor[axis] > ch.AABBMax[axis]+1e-4 {
				t.Errorf("%s debrisVFXAnchor[%d]=%v outside AABB [%v, %v]",
					ch.Name, axis, ch.DebrisVFXAnchor[axis], ch.AABBMin[axis], ch.AABBMax[axis])
			}
		}
		dirLen := math.Sqrt(ch.ExplosionDir[0]*ch.ExplosionDir[0] + ch.ExplosionDir[1]*ch.ExplosionDir[1] + ch.ExplosionDir[2]*ch.ExplosionDir[2])
		if math.Abs(dirLen-1.0) > 1e-4 {
			t.Errorf("%s explosionDir not unit length: len=%v dir=%v", ch.Name, dirLen, ch.ExplosionDir)
		}

		ni, ok := nodeByName[ch.Name]
		if !ok {
			t.Errorf("fractured.glb missing node %q", ch.Name)
			continue
		}
		gn := fracDoc.Nodes[ni]
		if len(gn.Translation) != 3 {
			t.Errorf("node %q missing translation", ch.Name)
			continue
		}
		for axis := range 3 {
			if math.Abs(gn.Translation[axis]-ch.CenterOfMass[axis]) > 1e-4 {
				t.Errorf("node %q translation[%d]=%v, want COM %v", ch.Name, axis, gn.Translation[axis], ch.CenterOfMass[axis])
			}
		}
		if gn.Mesh == nil {
			t.Errorf("node %q has no mesh", ch.Name)
			continue
		}
		mesh := fracDoc.Meshes[*gn.Mesh]
		for _, prim := range mesh.Primitives {
			uvIdx, ok := prim.Attributes["TEXCOORD_0"]
			if !ok {
				t.Errorf("node %q primitive missing TEXCOORD_0", ch.Name)
				continue
			}
			uvs := readTestVec2Accessor(t, fracDoc, fracBin, uvIdx)
			if len(uvs) == 0 {
				t.Errorf("node %q primitive has empty UVs", ch.Name)
				continue
			}
			minU, maxU := float32(math.Inf(1)), float32(math.Inf(-1))
			minV, maxV := float32(math.Inf(1)), float32(math.Inf(-1))
			for _, uv := range uvs {
				if math.IsNaN(float64(uv[0])) || math.IsInf(float64(uv[0]), 0) ||
					math.IsNaN(float64(uv[1])) || math.IsInf(float64(uv[1]), 0) {
					t.Errorf("node %q non-finite UV %v", ch.Name, uv)
				}
				minU, maxU = min(minU, uv[0]), max(maxU, uv[0])
				minV, maxV = min(minV, uv[1]), max(maxV, uv[1])
			}
			if prim.Material != nil && *prim.Material == innerMatIdx {
				innerUVChecked++
				if maxU-minU < 1e-4 && maxV-minV < 1e-4 {
					t.Errorf("node %q inner cut face has degenerate planar UVs (span U=%v, V=%v)", ch.Name, maxU-minU, maxV-minV)
				}
			}
		}
	}
	if innerUVChecked == 0 {
		t.Errorf("expected at least one inner cross-section primitive with planar UVs")
	}
}

func TestDestructKitImpactRadialBiasAndExplosionDir(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	impact := cadcore.Vec3{X: 0.9, Y: 0.9, Z: 0.9}

	biased, err := BuildDestructibleKit(box, DestructKitOptions{
		Chunks:     16,
		Material:   "glass",
		Impact:     &impact,
		RadialBias: 0.9,
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("biased BuildDestructibleKit: %v", err)
	}
	uniform, err := BuildDestructibleKit(box, DestructKitOptions{
		Chunks:     16,
		Material:   "glass",
		Impact:     &impact,
		RadialBias: 0.0,
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("uniform BuildDestructibleKit: %v", err)
	}

	avgDist := func(chunks []DestructChunkRecord) float64 {
		var sum float64
		for _, ch := range chunks {
			d := cadcore.Vec3{X: ch.CenterOfMass[0], Y: ch.CenterOfMass[1], Z: ch.CenterOfMass[2]}.Sub(impact).Len()
			sum += d
		}
		return sum / float64(len(chunks))
	}
	if avgDist(biased.Manifest.Chunks) >= avgDist(uniform.Manifest.Chunks) {
		t.Errorf("radial bias did not cluster shards closer to impact: biased=%v uniform=%v",
			avgDist(biased.Manifest.Chunks), avgDist(uniform.Manifest.Chunks))
	}

	// Verify explosionDir points outward from impact point.
	for _, ch := range biased.Manifest.Chunks {
		delta := cadcore.Vec3{X: ch.CenterOfMass[0], Y: ch.CenterOfMass[1], Z: ch.CenterOfMass[2]}.Sub(impact)
		if delta.Len() < 1e-6 {
			continue
		}
		wantDir := delta.Norm()
		gotDir := cadcore.Vec3{X: ch.ExplosionDir[0], Y: ch.ExplosionDir[1], Z: ch.ExplosionDir[2]}
		if dot := wantDir.Dot(gotDir); dot < 0.999 {
			t.Errorf("%s explosionDir=%v does not align with outward vector from impact %v (dot=%v)",
				ch.Name, gotDir, wantDir, dot)
		}
	}
}

func TestDestructKitExplodePreview(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	const spacing = 0.5
	kit, err := BuildDestructibleKit(box, DestructKitOptions{
		Chunks:         8,
		Material:       "concrete",
		ExplodePreview: spacing,
		Seed:           5,
	})
	if err != nil {
		t.Fatalf("BuildDestructibleKit: %v", err)
	}
	fracDoc, _ := parseTestGLB(t, kit.FracturedGLB)
	nodeByName := make(map[string][]float64, len(fracDoc.Nodes))
	for _, n := range fracDoc.Nodes {
		nodeByName[n.Name] = n.Translation
	}
	for _, ch := range kit.Manifest.Chunks {
		tr := nodeByName[ch.Name]
		if len(tr) != 3 {
			t.Fatalf("node %q missing translation", ch.Name)
		}
		for axis := range 3 {
			want := ch.CenterOfMass[axis] + ch.ExplosionDir[axis]*spacing
			if math.Abs(tr[axis]-want) > 1e-4 {
				t.Errorf("%s exploded translation[%d]=%v, want %v", ch.Name, axis, tr[axis], want)
			}
			if math.Abs(ch.NodePosition[axis]-want) > 1e-4 {
				t.Errorf("%s NodePosition[%d]=%v, want %v", ch.Name, axis, ch.NodePosition[axis], want)
			}
		}
	}
}

func TestDestructKitDeterminism(t *testing.T) {
	box, err := cadcore.Box(1.5, 2.0, 1.0)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	impact := cadcore.Vec3{X: 0.2, Y: 0.4, Z: -0.1}
	opts := DestructKitOptions{
		Name:           "pillar",
		Chunks:         10,
		Material:       "stone",
		Impact:         &impact,
		RadialBias:     0.65,
		ExplodePreview: 0.15,
		Seed:           99,
	}
	a, err := BuildDestructibleKit(box, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, err := BuildDestructibleKit(box, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(a.IntactGLB, b.IntactGLB) {
		t.Errorf("IntactGLB is not deterministic")
	}
	if !bytes.Equal(a.FracturedGLB, b.FracturedGLB) {
		t.Errorf("FracturedGLB is not deterministic")
	}
	if !bytes.Equal(a.ManifestJSON, b.ManifestJSON) {
		t.Errorf("ManifestJSON is not deterministic")
	}
}

func TestDestructKitInvalidOptions(t *testing.T) {
	box, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	if _, err := BuildDestructibleKit(nil, DestructKitOptions{}); err == nil {
		t.Errorf("expected error for nil mesh")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{Chunks: -1}); err == nil {
		t.Errorf("expected error for negative chunks")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{Material: "unobtanium"}); err == nil {
		t.Errorf("expected error for unknown material")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{RadialBias: 1.5}); err == nil {
		t.Errorf("expected error for radial-bias > 1")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{ExplodePreview: -0.1}); err == nil {
		t.Errorf("expected error for negative explode-preview")
	}
	badRough := 1.2
	if _, err := BuildDestructibleKit(box, DestructKitOptions{InnerRoughness: &badRough}); err == nil {
		t.Errorf("expected error for inner-roughness > 1")
	}
}
