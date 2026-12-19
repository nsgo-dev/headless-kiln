package sceneperf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type perfTestGLBSpec struct {
	MeshName    string
	Triangles   int
	Instances   int
	AlphaMode   string
	DoubleSided bool
	TexWidth    int
	TexHeight   int
	Bones       int
	ExtraPrims  int
}

func perfMakeTestGLB(t *testing.T, spec perfTestGLBSpec) []byte {
	t.Helper()
	if spec.Triangles <= 0 {
		spec.Triangles = 4
	}
	if spec.Instances <= 0 {
		spec.Instances = 1
	}
	if spec.MeshName == "" {
		spec.MeshName = "test_mesh"
	}

	var bin bytes.Buffer
	pad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}

	// Build vertex positions (3 vertices per triangle) and uint32 indices.
	vertCount := spec.Triangles * 3
	posOffset := bin.Len()
	for i := 0; i < vertCount; i++ {
		_ = binary.Write(&bin, binary.LittleEndian, float32(i%3))
		_ = binary.Write(&bin, binary.LittleEndian, float32(i/3))
		_ = binary.Write(&bin, binary.LittleEndian, float32(0))
	}
	posLen := bin.Len() - posOffset
	pad4()

	idxOffset := bin.Len()
	for i := 0; i < vertCount; i++ {
		_ = binary.Write(&bin, binary.LittleEndian, uint32(i))
	}
	idxLen := bin.Len() - idxOffset
	pad4()

	bufferViews := []map[string]any{
		{"buffer": 0, "byteOffset": posOffset, "byteLength": posLen},
		{"buffer": 0, "byteOffset": idxOffset, "byteLength": idxLen},
	}
	accessors := []map[string]any{
		{
			"bufferView":    0,
			"componentType": 5126,
			"count":         vertCount,
			"type":          "VEC3",
			"min":           []float32{0, 0, 0},
			"max":           []float32{2, float32(spec.Triangles), 0},
		},
		{
			"bufferView":    1,
			"componentType": 5125,
			"count":         vertCount,
			"type":          "SCALAR",
		},
	}

	var images []map[string]any
	var textures []map[string]any
	if spec.TexWidth > 0 && spec.TexHeight > 0 {
		img := image.NewRGBA(image.Rect(0, 0, spec.TexWidth, spec.TexHeight))
		img.SetRGBA(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		var pngBuf bytes.Buffer
		if err := png.Encode(&pngBuf, img); err != nil {
			t.Fatalf("encode png: %v", err)
		}
		imgOffset := bin.Len()
		bin.Write(pngBuf.Bytes())
		imgLen := pngBuf.Len()
		pad4()

		imgBV := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": imgOffset,
			"byteLength": imgLen,
		})
		images = append(images, map[string]any{
			"name":       spec.MeshName + "_albedo",
			"mimeType":   "image/png",
			"bufferView": imgBV,
		})
		textures = append(textures, map[string]any{"source": 0})
	}

	mat := map[string]any{
		"name": spec.MeshName + "_mat",
	}
	if spec.AlphaMode != "" {
		mat["alphaMode"] = spec.AlphaMode
	}
	if spec.DoubleSided {
		mat["doubleSided"] = true
	}
	if len(textures) > 0 {
		mat["pbrMetallicRoughness"] = map[string]any{
			"baseColorTexture": map[string]any{"index": 0},
		}
	}

	prims := []map[string]any{
		{
			"attributes": map[string]any{"POSITION": 0},
			"indices":    1,
			"material":   0,
		},
	}
	for i := 0; i < spec.ExtraPrims; i++ {
		prims = append(prims, map[string]any{
			"attributes": map[string]any{"POSITION": 0},
			"indices":    1,
			"material":   0,
		})
	}

	var nodes []map[string]any
	var rootNodes []int
	var skins []map[string]any

	skinIdx := -1
	if spec.Bones > 0 {
		joints := make([]int, spec.Bones)
		for b := 0; b < spec.Bones; b++ {
			joints[b] = len(nodes)
			nodes = append(nodes, map[string]any{"name": "joint"})
		}
		skinIdx = 0
		skins = append(skins, map[string]any{
			"name":   spec.MeshName + "_rig",
			"joints": joints,
		})
	}

	for i := 0; i < spec.Instances; i++ {
		n := map[string]any{
			"name": spec.MeshName,
			"mesh": 0,
		}
		if skinIdx >= 0 {
			n["skin"] = skinIdx
		}
		rootNodes = append(rootNodes, len(nodes))
		nodes = append(nodes, n)
	}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": rootNodes}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"name": spec.MeshName, "primitives": prims}},
		"materials":   []map[string]any{mat},
		"accessors":   accessors,
		"bufferViews": bufferViews,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}
	if len(images) > 0 {
		doc["images"] = images
		doc["textures"] = textures
	}
	if len(skins) > 0 {
		doc["skins"] = skins
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glTF JSON: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	binBytes := bin.Bytes()

	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(binBytes)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(perfGLBMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(perfGLBChunkJSON))
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(perfGLBChunkBIN))
	out.Write(binBytes)
	return out.Bytes()
}

func TestPerfTargets(t *testing.T) {
	targets := []PerfTarget{
		PerfTargetMobile,
		PerfTargetWeb,
		PerfTargetVR,
		PerfTargetConsole,
		PerfTargetDesktop,
	}
	prevTris := 0
	for _, tgt := range targets {
		b, err := PerfTargetBudget(tgt)
		if err != nil {
			t.Fatalf("PerfTargetBudget(%q): %v", tgt, err)
		}
		if b.Target != tgt {
			t.Fatalf("got target %q, want %q", b.Target, tgt)
		}
		if b.MaxTriangles <= prevTris {
			t.Fatalf("expected monotonically increasing triangle budgets, %q has %d <= %d", tgt, b.MaxTriangles, prevTris)
		}
		prevTris = b.MaxTriangles
	}

	if _, err := ParsePerfTarget("potato"); err == nil {
		t.Fatal("expected error for unknown perf target")
	}
}

func TestPerfGLBProfile(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "hero.glb")
	glb := perfMakeTestGLB(t, perfTestGLBSpec{
		MeshName:    "hero_body",
		Triangles:   120,
		Instances:   2,
		AlphaMode:   "BLEND",
		DoubleSided: true,
		TexWidth:    512,
		TexHeight:   512,
		Bones:       48,
	})
	if err := os.WriteFile(glbPath, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ProfilePerf(glbPath, PerfOptions{Target: PerfTargetDesktop})
	if err != nil {
		t.Fatalf("ProfilePerf: %v", err)
	}
	if rep.InputKind != "glb" {
		t.Fatalf("InputKind = %q, want glb", rep.InputKind)
	}
	if rep.Geometry.UniqueTriangles != 120 {
		t.Fatalf("UniqueTriangles = %d, want 120", rep.Geometry.UniqueTriangles)
	}
	if rep.Geometry.TotalTriangles != 240 {
		t.Fatalf("TotalTriangles = %d, want 240", rep.Geometry.TotalTriangles)
	}
	if rep.Geometry.DrawCalls != 2 || rep.Geometry.InstancedDrawCalls != 1 {
		t.Fatalf("DrawCalls=%d InstancedDrawCalls=%d, want 2 and 1", rep.Geometry.DrawCalls, rep.Geometry.InstancedDrawCalls)
	}
	if rep.Materials.BlendPrimitives != 2 || rep.Materials.DoubleSidedPrimitives != 2 {
		t.Fatalf("Blend=%d DoubleSided=%d, want 2 and 2", rep.Materials.BlendPrimitives, rep.Materials.DoubleSidedPrimitives)
	}
	if rep.Materials.BlendDrawCallPct != 100 {
		t.Fatalf("BlendDrawCallPct = %.2f, want 100", rep.Materials.BlendDrawCallPct)
	}
	if rep.Rigging.SkinnedMeshes != 2 || rep.Rigging.MaxBonesPerRig != 48 || rep.Rigging.TotalActiveBones != 96 {
		t.Fatalf("Rigging = %+v, want skinned=2 maxBones=48 active=96", rep.Rigging)
	}

	// 512*512*4*(4/3) / (1024*1024) = 1.3333 MB RGBA8, 0.3333 MB BC7/ASTC.
	wantRGBA := 512.0 * 512.0 * 4.0 * (4.0 / 3.0) / (1024.0 * 1024.0)
	if math.Abs(rep.VRAM.TextureRGBA8MB-wantRGBA) > 0.001 {
		t.Fatalf("TextureRGBA8MB = %.4f, want %.4f", rep.VRAM.TextureRGBA8MB, wantRGBA)
	}
	wantComp := wantRGBA / 4.0
	if math.Abs(rep.VRAM.TextureCompressedMB-wantComp) > 0.001 {
		t.Fatalf("TextureCompressedMB = %.4f, want %.4f", rep.VRAM.TextureCompressedMB, wantComp)
	}
	if rep.VRAM.GeometryMB <= 0 {
		t.Fatalf("expected positive GeometryMB, got %v", rep.VRAM.GeometryMB)
	}
}

func TestPerfSceneMultiInstanceDeduplication(t *testing.T) {
	dir := t.TempDir()
	modelsDir := filepath.Join(dir, "models")
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Prop: 100 tris, 2 primitives, 512x512 texture, placed 4 times.
	propGLB := perfMakeTestGLB(t, perfTestGLBSpec{
		MeshName:   "crate",
		Triangles:  50,
		ExtraPrims: 1, // 2 primitives * 50 tris = 100 tris per instance
		TexWidth:   512,
		TexHeight:  512,
	})
	if err := os.WriteFile(filepath.Join(modelsDir, "crate.glb"), propGLB, 0o644); err != nil {
		t.Fatal(err)
	}

	// Hero: 300 tris, 70 bones, 256x256 texture, placed once.
	heroGLB := perfMakeTestGLB(t, perfTestGLBSpec{
		MeshName:  "knight",
		Triangles: 300,
		TexWidth:  256,
		TexHeight: 256,
		Bones:     70,
	})
	if err := os.WriteFile(filepath.Join(modelsDir, "knight.glb"), heroGLB, 0o644); err != nil {
		t.Fatal(err)
	}

	sceneYAML := `version: 4
name: Perf test scene
layers:
  - name: main
    objects:
      - id: cam
        posZ: 5
        camera:
          fov: 45
          current: true
      - id: sun1
        light:
          kind: directional
          shadows: true
      - id: sun2
        light:
          kind: spot
          shadows: true
      - id: sun3
        light:
          kind: point
          shadows: true
      - id: crate_1
        model: models/crate.glb
      - id: crate_2
        x: 2
        model: models/crate.glb
      - id: crate_3
        x: 4
        model: models/crate.glb
      - id: crate_4
        x: 6
        model: models/crate.glb
      - id: hero
        posZ: -2
        model: models/knight.glb
`
	scenePath := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ProfilePerf(scenePath, PerfOptions{Target: PerfTargetMobile})
	if err != nil {
		t.Fatalf("ProfilePerf(scene): %v", err)
	}
	if rep.InputKind != "scene" {
		t.Fatalf("InputKind = %q, want scene", rep.InputKind)
	}
	if rep.Scene.UniqueAssets != 2 {
		t.Fatalf("UniqueAssets = %d, want 2", rep.Scene.UniqueAssets)
	}
	if rep.Scene.InstancedObjects != 5 {
		t.Fatalf("InstancedObjects = %d, want 5", rep.Scene.InstancedObjects)
	}
	if rep.Scene.Cameras != 1 {
		t.Fatalf("Cameras = %d, want 1", rep.Scene.Cameras)
	}

	// Unique tris: 100 (crate) + 300 (knight) = 400.
	// Total instanced tris: 4*100 + 300 = 700.
	if rep.Geometry.UniqueTriangles != 400 {
		t.Fatalf("UniqueTriangles = %d, want 400", rep.Geometry.UniqueTriangles)
	}
	if rep.Geometry.TotalTriangles != 700 {
		t.Fatalf("TotalTriangles = %d, want 700", rep.Geometry.TotalTriangles)
	}
	// DrawCalls: 4*2 + 1 = 9; InstancedDrawCalls: 2 (crate) + 1 (knight) = 3.
	if rep.Geometry.DrawCalls != 9 {
		t.Fatalf("DrawCalls = %d, want 9", rep.Geometry.DrawCalls)
	}
	if rep.Geometry.InstancedDrawCalls != 3 {
		t.Fatalf("InstancedDrawCalls = %d, want 3", rep.Geometry.InstancedDrawCalls)
	}

	// Texture VRAM must be deduplicated: 1x 512x512 + 1x 256x256, NOT 4x 512x512!
	if rep.VRAM.TextureCount != 2 {
		t.Fatalf("TextureCount = %d, want 2", rep.VRAM.TextureCount)
	}
	wantTexMB := (512.0*512.0 + 256.0*256.0) * 4.0 * (4.0 / 3.0) / (1024.0 * 1024.0)
	if math.Abs(rep.VRAM.TextureRGBA8MB-wantTexMB) > 0.002 {
		t.Fatalf("TextureRGBA8MB = %.4f, want %.4f (deduplicated)", rep.VRAM.TextureRGBA8MB, wantTexMB)
	}

	// Rigging & Lighting violations on mobile (max 64 bones, max 2 shadow lights).
	if rep.Rigging.MaxBonesPerRig != 70 {
		t.Fatalf("MaxBonesPerRig = %d, want 70", rep.Rigging.MaxBonesPerRig)
	}
	if rep.Lighting.ShadowCastingLights != 3 {
		t.Fatalf("ShadowCastingLights = %d, want 3", rep.Lighting.ShadowCastingLights)
	}
	if rep.Status != PerfStatusFail || rep.Passed {
		t.Fatalf("expected mobile budget fail (bones=70>64, shadows=3>2), got status=%q passed=%v", rep.Status, rep.Passed)
	}

	// Top offender by triangles should be crate.glb (400 tris across 4 instances > 300 tris knight).
	if len(rep.TopOffenders.ByTriangles) < 2 || rep.TopOffenders.ByTriangles[0].Name != "crate.glb" {
		t.Fatalf("unexpected TopOffenders.ByTriangles: %+v", rep.TopOffenders.ByTriangles)
	}

	// Recommendations should include GPU instancing for crate.glb.
	foundInstancing := false
	for _, r := range rep.Recommendations {
		if strings.Contains(r, "GPU instancing") && strings.Contains(r, "crate.glb") {
			foundInstancing = true
			break
		}
	}
	if !foundInstancing {
		t.Fatalf("expected GPU instancing recommendation for crate.glb, got %v", rep.Recommendations)
	}

	// Determinism: a second run must produce byte-identical JSON.
	rep2, err := ProfilePerf(scenePath, PerfOptions{Target: PerfTargetMobile})
	if err != nil {
		t.Fatalf("second ProfilePerf: %v", err)
	}
	b1, _ := json.Marshal(rep)
	b2, _ := json.Marshal(rep2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic ProfilePerf output:\n1: %s\n2: %s", b1, b2)
	}
}

func TestPerfOverridesAndTopN(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "prop.glb")
	if err := os.WriteFile(glbPath, perfMakeTestGLB(t, perfTestGLBSpec{
		MeshName:  "prop",
		Triangles: 500,
		TexWidth:  256,
		TexHeight: 256,
	}), 0o644); err != nil {
		t.Fatal(err)
	}

	// Desktop passes by default.
	rep, err := ProfilePerf(glbPath, PerfOptions{Target: PerfTargetDesktop})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Passed || rep.Status != PerfStatusOK {
		t.Fatalf("expected OK on desktop, got %q", rep.Status)
	}

	// Override max triangles below 500 -> fail.
	repFail, err := ProfilePerf(glbPath, PerfOptions{
		Target:       PerfTargetDesktop,
		MaxTriangles: 100,
		TopN:         1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repFail.Passed || repFail.Status != PerfStatusFail {
		t.Fatalf("expected fail with MaxTriangles=100, got status=%q passed=%v", repFail.Status, repFail.Passed)
	}
	if len(repFail.TopOffenders.ByTriangles) != 1 {
		t.Fatalf("expected TopN=1 offender, got %d", len(repFail.TopOffenders.ByTriangles))
	}
}
