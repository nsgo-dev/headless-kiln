package authorglb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func glbbTestPackGLB(t *testing.T, doc map[string]any, bin []byte) []byte {
	t.Helper()
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, 0x20)
	}
	binPadded := append([]byte(nil), bin...)
	for len(binPadded)%4 != 0 {
		binPadded = append(binPadded, 0x00)
	}

	totalLen := 12 + 8 + len(jsonBytes)
	if len(binPadded) > 0 {
		totalLen += 8 + len(binPadded)
	}

	buf := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(buf[0:4], glbbGLBMagic)
	binary.LittleEndian.PutUint32(buf[4:8], glbbGLBVersion)
	binary.LittleEndian.PutUint32(buf[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(jsonBytes)))
	binary.LittleEndian.PutUint32(buf[pos+4:pos+8], glbbChunkJSON)
	pos += 8
	copy(buf[pos:], jsonBytes)
	pos += len(jsonBytes)

	if len(binPadded) > 0 {
		binary.LittleEndian.PutUint32(buf[pos:pos+4], uint32(len(binPadded)))
		binary.LittleEndian.PutUint32(buf[pos+4:pos+8], glbbChunkBIN)
		pos += 8
		copy(buf[pos:], binPadded)
	}
	return buf
}

func glbbTestEncodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png %dx%d: %v", w, h, err)
	}
	return buf.Bytes()
}

func glbbTestWriteBoxGLB(t *testing.T, dir, name string, primCount, texW, texH, jointCount, animCount, morphCount int) string {
	t.Helper()
	// 8 vertices * 3 float32 = 96 bytes; 36 uint16 indices (12 tris) = 72 bytes.
	posBytes := make([]byte, 8*12)
	idxBytes := make([]byte, 36*2)

	bin := make([]byte, 0, len(posBytes)+len(idxBytes))
	posOffset := 0
	bin = append(bin, posBytes...)
	idxOffset := len(bin)
	bin = append(bin, idxBytes...)

	bufferViews := []map[string]any{
		{"buffer": 0, "byteOffset": posOffset, "byteLength": len(posBytes)},
		{"buffer": 0, "byteOffset": idxOffset, "byteLength": len(idxBytes)},
	}
	accessors := []map[string]any{
		{"bufferView": 0, "componentType": 5126, "count": 8, "type": "VEC3"},
		{"bufferView": 1, "componentType": 5123, "count": 36, "type": "SCALAR"},
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
	}

	if texW > 0 && texH > 0 {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		pngBytes := glbbTestEncodePNG(t, texW, texH)
		imgOffset := len(bin)
		bin = append(bin, pngBytes...)
		imgBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": imgOffset,
			"byteLength": len(pngBytes),
		})
		doc["images"] = []map[string]any{
			{"bufferView": imgBVIdx, "mimeType": "image/png"},
		}
		doc["textures"] = []map[string]any{
			{"source": 0},
		}
	}

	prims := make([]map[string]any, 0, primCount)
	for i := 0; i < primCount; i++ {
		prim := map[string]any{
			"attributes": map[string]any{"POSITION": 0},
			"indices":    1,
			"material":   0,
		}
		if i == 0 && morphCount > 0 {
			targets := make([]map[string]any, 0, morphCount)
			for m := 0; m < morphCount; m++ {
				targets = append(targets, map[string]any{"POSITION": 0})
			}
			prim["targets"] = targets
		}
		prims = append(prims, prim)
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors
	doc["meshes"] = []map[string]any{{"name": "Box", "primitives": prims}}
	doc["materials"] = []map[string]any{{"name": "Default"}}

	if jointCount > 0 {
		joints := make([]int, jointCount)
		for i := range joints {
			joints[i] = i
		}
		doc["skins"] = []map[string]any{{"joints": joints}}
	}
	if animCount > 0 {
		anims := make([]map[string]any, animCount)
		for i := range anims {
			anims[i] = map[string]any{"name": "Clip", "channels": []any{}, "samplers": []any{}}
		}
		doc["animations"] = anims
	}

	glb := glbbTestPackGLB(t, doc, bin)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	return p
}

func TestGLBBudgetProfiles(t *testing.T) {
	profiles := ListGLBBudgetProfiles()
	if len(profiles) != len(scenepreflight.PlatformProfiles()) {
		t.Fatalf("expected %d profiles, got %d", len(scenepreflight.PlatformProfiles()), len(profiles))
	}
	for _, p := range profiles {
		parsed, err := ParseGLBBudgetProfile(string(p))
		if err != nil {
			t.Fatalf("ParseGLBBudgetProfile(%q) error: %v", p, err)
		}
		if parsed != p {
			t.Fatalf("ParseGLBBudgetProfile(%q) = %q", p, parsed)
		}
		limits := GLBBudgetLimitsForProfile(p)
		if limits.MaxFileBytes <= 0 || limits.MaxVRAMBytes <= 0 || limits.MaxTriangles <= 0 {
			t.Fatalf("profile %q has non-positive limits: %+v", p, limits)
		}
	}
	if _, err := ParseGLBBudgetProfile("invalid-tier"); err == nil {
		t.Fatal("expected error for invalid profile")
	}
}

func TestGLBBudgetSmallBoxPassesMobile(t *testing.T) {
	dir := t.TempDir()
	path := glbbTestWriteBoxGLB(t, dir, "box.glb", 1, 256, 256, 12, 2, 3)

	rep, err := AuditGLBBudget(path, GLBBudgetOptions{Profile: GLBBudgetProfileMobile})
	if err != nil {
		t.Fatalf("AuditGLBBudget failed: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true on mobile, got violations: %+v", rep.Violations)
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("expected 0 violations, got %d", len(rep.Violations))
	}
	if rep.Profile != GLBBudgetProfileMobile {
		t.Fatalf("profile = %q, want mobile", rep.Profile)
	}
	if rep.Triangles != 12 {
		t.Fatalf("triangles = %d, want 12", rep.Triangles)
	}
	if rep.Vertices != 8 {
		t.Fatalf("vertices = %d, want 8", rep.Vertices)
	}
	if rep.DrawCalls != 1 {
		t.Fatalf("drawCalls = %d, want 1", rep.DrawCalls)
	}
	if rep.Meshes != 1 || rep.Materials != 1 || rep.Textures != 1 {
		t.Fatalf("unexpected counts: meshes=%d mats=%d tex=%d", rep.Meshes, rep.Materials, rep.Textures)
	}
	if rep.MaxTextureDim != 256 {
		t.Fatalf("maxTextureDim = %d, want 256", rep.MaxTextureDim)
	}
	wantTexVRAM := int64(256) * int64(256) * 4 * 4 / 3
	if rep.TextureVRAMBytes != wantTexVRAM {
		t.Fatalf("textureVramBytes = %d, want %d", rep.TextureVRAMBytes, wantTexVRAM)
	}
	wantGeomVRAM := int64(96 + 72)
	if rep.GeometryVRAMBytes != wantGeomVRAM {
		t.Fatalf("geometryVramBytes = %d, want %d", rep.GeometryVRAMBytes, wantGeomVRAM)
	}
	if rep.TotalVRAMBytes != wantGeomVRAM+wantTexVRAM {
		t.Fatalf("totalVramBytes = %d, want %d", rep.TotalVRAMBytes, wantGeomVRAM+wantTexVRAM)
	}
	if rep.Skins != 1 || rep.MaxSkinJoints != 12 {
		t.Fatalf("skins=%d maxSkinJoints=%d, want 1, 12", rep.Skins, rep.MaxSkinJoints)
	}
	if rep.Animations != 2 || rep.MorphTargets != 3 {
		t.Fatalf("animations=%d morphTargets=%d, want 2, 3", rep.Animations, rep.MorphTargets)
	}
	if rep.JSONChunkBytes <= 0 || rep.BinChunkBytes <= 0 || rep.FileBytes <= rep.JSONChunkBytes+rep.BinChunkBytes {
		t.Fatalf("unexpected chunk sizes: file=%d json=%d bin=%d", rep.FileBytes, rep.JSONChunkBytes, rep.BinChunkBytes)
	}
}

func TestGLBBudgetFailsMobilePassesDesktop(t *testing.T) {
	dir := t.TempDir()
	// 20 draw calls (> mobile 8, <= desktop 32) and 2048x2048 texture (> mobile 1024, <= desktop 4096).
	path := glbbTestWriteBoxGLB(t, dir, "heavy.glb", 20, 2048, 2048, 0, 0, 0)

	mobileRep, err := AuditGLBBudget(path, GLBBudgetOptions{Profile: GLBBudgetProfileMobile})
	if err != nil {
		t.Fatalf("AuditGLBBudget mobile failed: %v", err)
	}
	if mobileRep.Pass {
		t.Fatal("expected mobile audit to fail")
	}
	gotMetrics := make(map[string]GLBBudgetViolation)
	for _, v := range mobileRep.Violations {
		gotMetrics[v.Metric] = v
	}
	if v, ok := gotMetrics["draw_calls"]; !ok || v.Actual != 20 || v.Limit != 8 {
		t.Fatalf("expected draw_calls violation (20 > 8), got %+v", mobileRep.Violations)
	}
	if v, ok := gotMetrics["max_texture_dim"]; !ok || v.Actual != 2048 || v.Limit != 1024 {
		t.Fatalf("expected max_texture_dim violation (2048 > 1024), got %+v", mobileRep.Violations)
	}
	// 2048*2048*4*4/3 = 22,369,621 bytes > 16 MB mobile VRAM limit as well.
	if _, ok := gotMetrics["total_vram_bytes"]; !ok {
		t.Fatalf("expected total_vram_bytes violation for 2048x2048 texture on mobile, got %+v", mobileRep.Violations)
	}

	desktopRep, err := AuditGLBBudget(path, GLBBudgetOptions{Profile: GLBBudgetProfileDesktop})
	if err != nil {
		t.Fatalf("AuditGLBBudget desktop failed: %v", err)
	}
	if !desktopRep.Pass {
		t.Fatalf("expected desktop audit to pass, got violations: %+v", desktopRep.Violations)
	}
}

func TestGLBBudgetCustomOverrideAndJSON(t *testing.T) {
	dir := t.TempDir()
	path := glbbTestWriteBoxGLB(t, dir, "box.glb", 1, 0, 0, 0, 0, 0)

	rep, err := AuditGLBBudget(path, GLBBudgetOptions{
		Profile:      GLBBudgetProfileWeb,
		MaxTriangles: 6,
	})
	if err != nil {
		t.Fatalf("AuditGLBBudget failed: %v", err)
	}
	if rep.Pass {
		t.Fatal("expected Pass=false when triangles (12) > MaxTriangles (6)")
	}
	if len(rep.Violations) != 1 || rep.Violations[0].Metric != "triangles" || rep.Violations[0].Actual != 12 || rep.Violations[0].Limit != 6 {
		t.Fatalf("unexpected violations: %+v", rep.Violations)
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("json.Marshal report: %v", err)
	}
	var decoded GLBBudgetReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal report: %v", err)
	}
	if decoded.Triangles != 12 || decoded.Pass || len(decoded.Violations) != 1 || decoded.Violations[0].Metric != "triangles" {
		t.Fatalf("round-trip mismatch: %+v", decoded)
	}
}

func TestGLBBudgetMissingAndInvalidFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := AuditGLBBudget(filepath.Join(dir, "does-not-exist.glb"), GLBBudgetOptions{}); err == nil {
		t.Fatal("expected error for missing file")
	}

	badPath := filepath.Join(dir, "bad.glb")
	if err := os.WriteFile(badPath, []byte("not a glb binary"), 0o644); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := AuditGLBBudget(badPath, GLBBudgetOptions{}); err == nil {
		t.Fatal("expected error for invalid GLB")
	}
}

func TestGLBBudgetMorphCompressedBytes(t *testing.T) {
	// 300 vertices and one target moving the first ten 1 cm up.
	const n = 300
	var bin []byte
	for i := range n {
		for _, v := range []float32{float32(i) * 0.01, 0, 0} {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
	}
	for i := range n {
		y := float32(0)
		if i < 10 {
			y = 0.01
		}
		for _, v := range []float32{0, y, 0} {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{{"buffer": 0, "byteLength": 12 * n}, {"buffer": 0, "byteOffset": 12 * n, "byteLength": 12 * n}},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{2.99, 0, 0}},
			{"bufferView": 1, "componentType": 5126, "count": n, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{0, 0.01, 0}},
		},
		"meshes": []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "mode": 0, "targets": []map[string]int{{"POSITION": 1}}}}}},
	}
	rep, err := MeasureGLBBudget(glbbTestPackGLB(t, doc, bin))
	if err != nil {
		t.Fatal(err)
	}
	// Ten uint8 indices and ten float VEC3 values.
	if rep.MorphTargetBytes != 12*n || rep.MorphCompressedBytes != 10*(1+12) {
		t.Errorf("morph bytes %d -> %d, want %d -> %d", rep.MorphTargetBytes, rep.MorphCompressedBytes, 12*n, 10*13)
	}
}
