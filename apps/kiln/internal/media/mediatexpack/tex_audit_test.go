package mediatexpack

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// encodePNGColorType6 encodes an NRGBA image strictly as PNG color type 6
// (RGBA, 8-bit) even when all pixels are opaque, matching Blender/Photoshop
// exports that keep an opaque alpha channel.
func encodePNGColorType6(t *testing.T, img *image.NRGBA) []byte {
	t.Helper()
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})

	writeChunk := func(chunkType string, data []byte) {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data)))
		buf.Write(lenBuf[:])
		buf.WriteString(chunkType)
		buf.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(chunkType))
		_, _ = crc.Write(data)
		var crcBuf [4]byte
		binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
		buf.Write(crcBuf[:])
	}

	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(h))
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // color type: Truecolor + Alpha (RGBA)
	writeChunk("IHDR", ihdr[:])

	var raw bytes.Buffer
	for y := range h {
		raw.WriteByte(0) // filter type None
		off := y * img.Stride
		raw.Write(img.Pix[off : off+w*4])
	}
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	if _, err := zw.Write(raw.Bytes()); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	writeChunk("IDAT", zbuf.Bytes())
	writeChunk("IEND", nil)
	return buf.Bytes()
}

func makeSolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func buildTestGLB(t *testing.T, images []struct {
	name     string
	mimeType string
	data     []byte
	dataURI  bool
}) []byte {
	t.Helper()
	var bin bytes.Buffer
	type bvMeta struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	type imgMeta struct {
		Name       string `json:"name,omitempty"`
		MimeType   string `json:"mimeType,omitempty"`
		BufferView *int   `json:"bufferView,omitempty"`
		URI        string `json:"uri,omitempty"`
	}
	var bvs []bvMeta
	var imgs []imgMeta

	for _, im := range images {
		if im.dataURI {
			uri := "data:" + im.mimeType + ";base64," + base64.StdEncoding.EncodeToString(im.data)
			imgs = append(imgs, imgMeta{Name: im.name, MimeType: im.mimeType, URI: uri})
			continue
		}
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		bvIdx := len(bvs)
		bvs = append(bvs, bvMeta{
			Buffer:     0,
			ByteOffset: bin.Len(),
			ByteLength: len(im.data),
		})
		bin.Write(im.data)
		idxCopy := bvIdx
		imgs = append(imgs, imgMeta{
			Name:       im.name,
			MimeType:   im.mimeType,
			BufferView: &idxCopy,
		})
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"images":      imgs,
		"bufferViews": bvs,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glb json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}

	totalLen := 12 + 8 + len(jsonBytes)
	if bin.Len() > 0 {
		totalLen += 8 + bin.Len()
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(glbMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(glbVersion))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(glbChunkJSON))
	out.Write(jsonBytes)
	if bin.Len() > 0 {
		_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
		_ = binary.Write(&out, binary.LittleEndian, uint32(glbChunkBIN))
		out.Write(bin.Bytes())
	}
	return out.Bytes()
}

func TestEstimateVRAMBytesExact(t *testing.T) {
	// 1024x1024 without mipmaps.
	if got := EstimateVRAMBytes(1024, 1024, TextureFormatRGBA8, false); got != 4*1024*1024 {
		t.Fatalf("1024x1024 RGBA8 no-mip = %d, want %d", got, 4*1024*1024)
	}
	if got := EstimateVRAMBytes(1024, 1024, TextureFormatBC7, false); got != 1024*1024 {
		t.Fatalf("1024x1024 BC7 no-mip = %d, want %d", got, 1024*1024)
	}
	if got := EstimateVRAMBytes(1024, 1024, TextureFormatASTC4, false); got != 1024*1024 {
		t.Fatalf("1024x1024 ASTC4 no-mip = %d, want %d", got, 1024*1024)
	}
	if got := EstimateVRAMBytes(1024, 1024, TextureFormatBC1, false); got != 512*1024 {
		t.Fatalf("1024x1024 BC1 no-mip = %d, want %d", got, 512*1024)
	}
	// ASTC 6x6: ceil(1024/6) = 171 -> 171 * 171 * 16 = 467856 bytes (~3.56 bpp).
	if got := EstimateVRAMBytes(1024, 1024, TextureFormatASTC6, false); got != 171*171*16 {
		t.Fatalf("1024x1024 ASTC6 no-mip = %d, want %d", got, 171*171*16)
	}

	// Mipmaps: sum of 1024->512->...->1 RGBA8 = (4^11 - 1)/3 * 4 = 5592404 bytes (~1.3333x).
	rgbaMip := EstimateVRAMBytes(1024, 1024, TextureFormatRGBA8, true)
	if rgbaMip != 5592404 {
		t.Fatalf("1024x1024 RGBA8 mip = %d, want 5592404", rgbaMip)
	}
	ratio := float64(rgbaMip) / float64(4*1024*1024)
	if math.Abs(ratio-4.0/3.0) > 1e-5 {
		t.Fatalf("RGBA8 mip ratio = %.6f, want ~1.333333", ratio)
	}

	// BC7 mip chain on 1024x1024: exact block sum down to 1x1 (each 2x2 and 1x1 level takes 1 block = 16 bytes).
	bc7Mip := EstimateVRAMBytes(1024, 1024, TextureFormatBC7, true)
	if bc7Mip != 1398128 {
		t.Fatalf("1024x1024 BC7 mip = %d, want 1398128", bc7Mip)
	}
	bc1Mip := EstimateVRAMBytes(1024, 1024, TextureFormatBC1, true)
	if bc1Mip != 699064 {
		t.Fatalf("1024x1024 BC1 mip = %d, want 699064", bc1Mip)
	}
}

func TestPowerOfTwoHelpers(t *testing.T) {
	if !IsPowerOfTwo(1) || !IsPowerOfTwo(64) || !IsPowerOfTwo(2048) {
		t.Fatalf("expected powers of two to return true")
	}
	if IsPowerOfTwo(0) || IsPowerOfTwo(-4) || IsPowerOfTwo(300) || IsPowerOfTwo(1000) {
		t.Fatalf("expected non-powers of two to return false")
	}

	cases := []struct {
		n, maxSize, want int
	}{
		{300, 2048, 256},
		{400, 2048, 512},
		{192, 2048, 128}, // exact midpoint -> tie breaks down to save VRAM
		{3000, 2048, 2048},
		{1800, 1024, 1024},
		{1500, 1500, 1024}, // maxSize non-Po2 -> must stay <= maxSize
		{64, 2048, 64},
	}
	for _, tc := range cases {
		if got := NearestPowerOfTwoCapped(tc.n, tc.maxSize); got != tc.want {
			t.Errorf("NearestPowerOfTwoCapped(%d, %d) = %d, want %d", tc.n, tc.maxSize, got, tc.want)
		}
	}
}

func TestAuditDirectoryChecksAndWastedAlpha(t *testing.T) {
	dir := t.TempDir()

	// 1. Valid Po2 RGB PNG (no alpha channel).
	rgbImg := makeSolidNRGBA(64, 64, color.NRGBA{R: 120, G: 80, B: 40, A: 255})
	if err := mediaexr.WritePNG(filepath.Join(dir, "albedo_rgb.png"), rgbImg); err != nil {
		t.Fatal(err)
	}

	// 2. Wasted-alpha RGBA PNG (colorType=6, all A=255) + non-Po2 (100x64).
	wastedImg := makeSolidNRGBA(100, 64, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	if err := os.WriteFile(filepath.Join(dir, "wasted_nonpot.png"), encodePNGColorType6(t, wastedImg), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Real-alpha RGBA PNG (colorType=6, one pixel A=128) + oversized (> 128).
	usedAlpha := makeSolidNRGBA(256, 128, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	usedAlpha.SetNRGBA(5, 5, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	if err := os.WriteFile(filepath.Join(dir, "foliage_alpha.png"), encodePNGColorType6(t, usedAlpha), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. JPEG texture (never has alpha).
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, makeSolidNRGBA(64, 64, color.NRGBA{R: 90, G: 90, B: 90, A: 255}), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wall.jpg"), jpgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := AuditTexturePath(dir, TextureAuditOptions{
		MaxSize: 128,
		Mipmaps: true,
		Format:  TextureFormatBC7,
		Strict:  true,
	})
	if err != nil {
		t.Fatalf("AuditTexturePath: %v", err)
	}
	if rep.TextureCount != 4 {
		t.Fatalf("TextureCount = %d, want 4", rep.TextureCount)
	}
	if rep.NonPOTCount != 1 {
		t.Fatalf("NonPOTCount = %d, want 1", rep.NonPOTCount)
	}
	if rep.OversizedCount != 1 {
		t.Fatalf("OversizedCount = %d, want 1", rep.OversizedCount)
	}
	if rep.WastedAlphaCount != 1 {
		t.Fatalf("WastedAlphaCount = %d, want 1", rep.WastedAlphaCount)
	}
	if rep.Passed {
		t.Fatalf("expected strict audit to fail, got passed=true")
	}

	byName := map[string]TextureAuditEntry{}
	for _, e := range rep.Textures {
		byName[e.Name] = e
	}
	if byName["albedo_rgb.png"].HasAlphaChannel || byName["albedo_rgb.png"].WastedAlpha {
		t.Fatalf("albedo_rgb.png should not report alpha: %+v", byName["albedo_rgb.png"])
	}
	if !byName["wasted_nonpot.png"].HasAlphaChannel || !byName["wasted_nonpot.png"].WastedAlpha || byName["wasted_nonpot.png"].IsPowerOfTwo {
		t.Fatalf("wasted_nonpot.png unexpected flags: %+v", byName["wasted_nonpot.png"])
	}
	if !byName["foliage_alpha.png"].HasAlphaChannel || byName["foliage_alpha.png"].WastedAlpha || !byName["foliage_alpha.png"].Oversized {
		t.Fatalf("foliage_alpha.png unexpected flags: %+v", byName["foliage_alpha.png"])
	}
	if byName["wall.jpg"].HasAlphaChannel || byName["wall.jpg"].WastedAlpha {
		t.Fatalf("wall.jpg should not report alpha: %+v", byName["wall.jpg"])
	}

	// Determinism check.
	rep2, err := AuditTexturePath(dir, TextureAuditOptions{
		MaxSize: 128,
		Mipmaps: true,
		Format:  TextureFormatBC7,
		Strict:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := json.Marshal(rep)
	b2, _ := json.Marshal(rep2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic audit output")
	}
}

func TestAuditGLBEmbeddedTextures(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "prop.glb")

	pngBytes := encodePNGColorType6(t, makeSolidNRGBA(120, 120, color.NRGBA{R: 50, G: 100, B: 150, A: 255}))
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, makeSolidNRGBA(64, 64, color.NRGBA{R: 200, G: 180, B: 160, A: 255}), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}

	glbBytes := buildTestGLB(t, []struct {
		name     string
		mimeType string
		data     []byte
		dataURI  bool
	}{
		{name: "hero_albedo", mimeType: "image/png", data: pngBytes},
		{name: "hero_rough", mimeType: "image/jpeg", data: jpgBuf.Bytes(), dataURI: true},
	})
	if err := os.WriteFile(glbPath, glbBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := AuditTexturePath(glbPath, TextureAuditOptions{
		MaxSize: 2048,
		Mipmaps: true,
		Format:  TextureFormatBC7,
	})
	if err != nil {
		t.Fatalf("AuditTexturePath(glb): %v", err)
	}
	if rep.InputKind != "glb" || rep.TextureCount != 2 {
		t.Fatalf("unexpected glb report header: kind=%s count=%d", rep.InputKind, rep.TextureCount)
	}
	if rep.NonPOTCount != 1 || rep.WastedAlphaCount != 1 {
		t.Fatalf("expected 1 non-Po2 and 1 wasted alpha in glb, got nonPOT=%d wastedAlpha=%d", rep.NonPOTCount, rep.WastedAlphaCount)
	}
	if rep.Textures[0].Name != "hero_albedo.png" || rep.Textures[0].Source != "glb" {
		t.Fatalf("unexpected first glb texture: %+v", rep.Textures[0])
	}
	if rep.Textures[1].Name != "hero_rough.jpg" || rep.Textures[1].Source != "glb" {
		t.Fatalf("unexpected second glb texture: %+v", rep.Textures[1])
	}
}

func TestFixTexturePathPow2AndStripAlpha(t *testing.T) {
	inDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "fixed")

	// 300x160 RGBA PNG with wasted alpha -> should snap to 256x128 (nearest Po2 <= 256) and strip alpha.
	img := makeSolidNRGBA(300, 160, color.NRGBA{R: 80, G: 160, B: 240, A: 255})
	if err := os.WriteFile(filepath.Join(inDir, "panel.png"), encodePNGColorType6(t, img), 0o644); err != nil {
		t.Fatal(err)
	}

	fixRep, err := FixTexturePath(inDir, TextureFixOptions{
		Audit: TextureAuditOptions{
			MaxSize: 256,
			Mipmaps: true,
			Format:  TextureFormatBC7,
			Strict:  true,
		},
		OutDir:     outDir,
		Pow2:       true,
		StripAlpha: true,
	})
	if err != nil {
		t.Fatalf("FixTexturePath: %v", err)
	}
	if fixRep.Before.Passed {
		t.Fatalf("expected before audit to fail strict")
	}
	if !fixRep.After.Passed {
		t.Fatalf("expected after audit to pass strict, reasons=%v", fixRep.After.FailureReasons)
	}
	if fixRep.ModifiedCount != 1 || len(fixRep.Entries) != 1 {
		t.Fatalf("unexpected fix counts: modified=%d entries=%d", fixRep.ModifiedCount, len(fixRep.Entries))
	}
	e := fixRep.Entries[0]
	if e.AfterWidth != 256 || e.AfterHeight != 128 || !e.Resized || !e.StrippedAlpha {
		t.Fatalf("unexpected fix entry: %+v", e)
	}
	if fixRep.SavedVRAMBytes <= 0 || fixRep.SavedVRAMPercent <= 0 {
		t.Fatalf("expected positive VRAM savings, got bytes=%d pct=%.2f", fixRep.SavedVRAMBytes, fixRep.SavedVRAMPercent)
	}
	if fixRep.After.WastedAlphaCount != 0 || fixRep.After.Textures[0].HasAlphaChannel {
		t.Fatalf("expected stripped alpha after fix, got %+v", fixRep.After.Textures[0])
	}
}

func TestResizeTextureNRGBABoxFilterAverage(t *testing.T) {
	// 4x4 image: left half red (200,0,0), right half blue (0,0,200).
	// Box-downscaling to 1x1 must produce the exact average (100,0,100,255).
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if x < 2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
			}
		}
	}
	dst := ResizeTextureNRGBA(src, 1, 1)
	p := dst.NRGBAAt(0, 0)
	if p != (color.NRGBA{R: 100, G: 0, B: 100, A: 255}) {
		t.Fatalf("box-filtered 1x1 pixel = %+v, want {100 0 100 255}", p)
	}
}
