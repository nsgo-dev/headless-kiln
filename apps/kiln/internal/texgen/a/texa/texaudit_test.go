package texa

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"hash/crc32"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func encodeOpaqueRGBA6PNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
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
	ihdr[8] = 8
	ihdr[9] = 6 // RGBA
	writeChunk("IHDR", ihdr[:])

	var raw bytes.Buffer
	row := make([]byte, w*4)
	for x := range w {
		row[x*4+0] = c.R
		row[x*4+1] = c.G
		row[x*4+2] = c.B
		row[x*4+3] = c.A
	}
	for range h {
		raw.WriteByte(0)
		raw.Write(row)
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

func makeMinimalGLBWithPNG(t *testing.T, name string, pngData []byte) []byte {
	t.Helper()
	var bin bytes.Buffer
	bin.Write(pngData)
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	bvIdx := 0
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"images": []map[string]any{
			{"name": name, "mimeType": "image/png", "bufferView": bvIdx},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": len(pngData)},
		},
		"buffers": []map[string]any{{"byteLength": bin.Len()}},
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glb json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	totalLen := 12 + 8 + len(jsonBytes) + 8 + bin.Len()
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin.Bytes())
	return out.Bytes()
}

func TestTexAuditBudgetPassAndFail(t *testing.T) {
	dir := t.TempDir()
	texPath := filepath.Join(dir, "diffuse.png")
	// 512x512 BC7 without mipmaps = 262,144 bytes = 0.25 MB.
	clikittest.WriteNRGBA(t, texPath, clikittest.SolidNRGBA(512, 512, color.NRGBA{R: 120, G: 130, B: 140, A: 255}))

	// Pass when budget >= 0.25 MB.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texaudit", texPath, "-format", "bc7", "-mipmaps=false", "-budget-mb", "0.5", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc texauditResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || !doc.Passed || doc.OverBudget || doc.TargetVRAMBytes != 262144 {
		t.Fatalf("unexpected pass doc: ok=%v passed=%v overBudget=%v bytes=%d", doc.OK, doc.Passed, doc.OverBudget, doc.TargetVRAMBytes)
	}

	// Fail when budget < 0.25 MB.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"texaudit", texPath, "-format", "bc7", "-mipmaps=false", "-budget-mb", "0.1", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed, got %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var failDoc texauditResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Passed || !failDoc.OverBudget || failDoc.Error == "" {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}
}

func TestTexAuditStrictAndFix(t *testing.T) {
	inDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "fixed")

	// 300x150 RGBA6 PNG with wasted opaque alpha.
	if err := os.WriteFile(filepath.Join(inDir, "brick.png"), encodeOpaqueRGBA6PNG(t, 300, 150, color.NRGBA{R: 180, G: 90, B: 60, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	// Strict audit must fail.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texaudit", inDir, "-max-size", "256", "-strict", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed for strict non-Po2/oversized, got %d", code)
	}
	var strictDoc texauditResult
	if err := json.Unmarshal(stdout.Bytes(), &strictDoc); err != nil {
		t.Fatalf("unmarshal strict json: %v", err)
	}
	if strictDoc.Passed || strictDoc.NonPOTCount != 1 || strictDoc.OversizedCount != 1 || strictDoc.WastedAlphaCount != 1 {
		t.Fatalf("unexpected strict doc: %+v", strictDoc)
	}

	// Fix with -pow2 and -strip-alpha must pass strict after resizing to 256x128.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"texaudit", inDir,
		"-fix", "-out-dir", outDir,
		"-max-size", "256", "-pow2", "-strip-alpha", "-strict",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK after fix, got %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var fixDoc texauditFixResult
	if err := json.Unmarshal(stdout.Bytes(), &fixDoc); err != nil {
		t.Fatalf("unmarshal fix json: %v\n%s", err, stdout.String())
	}
	if !fixDoc.OK || !fixDoc.Passed || fixDoc.ModifiedCount != 1 || fixDoc.SavedVRAMBytes <= 0 {
		t.Fatalf("unexpected fix doc: %+v", fixDoc)
	}
	gotImg := clikittest.ReadNRGBA(t, filepath.Join(outDir, "brick.png"))
	if gotImg.Bounds().Dx() != 256 || gotImg.Bounds().Dy() != 128 {
		t.Fatalf("fixed image size = %dx%d, want 256x128", gotImg.Bounds().Dx(), gotImg.Bounds().Dy())
	}
	if fixDoc.After.WastedAlphaCount != 0 {
		t.Fatalf("expected wasted alpha stripped, got %d", fixDoc.After.WastedAlphaCount)
	}
}

func TestTexAuditGLBAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "crate.glb")
	pngData := encodeOpaqueRGBA6PNG(t, 96, 64, color.NRGBA{R: 100, G: 80, B: 60, A: 255})
	if err := os.WriteFile(glbPath, makeMinimalGLBWithPNG(t, "crate_albedo", pngData), 0o644); err != nil {
		t.Fatal(err)
	}

	var out1, err1, out2, err2 bytes.Buffer
	code1 := Run([]string{"texaudit", glbPath, "-json"}, nil, &out1, &err1)
	code2 := Run([]string{"texaudit", glbPath, "-json"}, nil, &out2, &err2)
	if code1 != ExitOK || code2 != ExitOK {
		t.Fatalf("expected ExitOK, got %d/%d, stderr=%s", code1, code2, err1.String())
	}
	if !bytes.Equal(out1.Bytes(), out2.Bytes()) {
		t.Fatalf("non-deterministic CLI JSON output:\n%s\nvs\n%s", out1.String(), out2.String())
	}
	var doc texauditResult
	if err := json.Unmarshal(out1.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.InputKind != "glb" || doc.TextureCount != 1 || doc.NonPOTCount != 1 || doc.WastedAlphaCount != 1 {
		t.Fatalf("unexpected glb cli doc: %+v", doc)
	}

	// Text output smoke check.
	var textOut, textErr bytes.Buffer
	codeText := Run([]string{"texaudit", glbPath}, nil, &textOut, &textErr)
	if codeText != ExitOK {
		t.Fatalf("text mode failed: %d, stderr=%s", codeText, textErr.String())
	}
	if !strings.Contains(textOut.String(), "crate_albedo.png") || !strings.Contains(textOut.String(), "WASTED") {
		t.Fatalf("unexpected text output:\n%s", textOut.String())
	}
}

func TestTexAuditUsageErrors(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "a.png")
	clikittest.WriteNRGBA(t, imgPath, image.NewNRGBA(image.Rect(0, 0, 16, 16)))

	cases := [][]string{
		{"texaudit"},
		{"texaudit", imgPath, "-format", "dxt99"},
		{"texaudit", imgPath, "-fix"},
		{"texaudit", imgPath, "-out-dir", dir},
		{"texaudit", imgPath, "-pow2"},
		{"texaudit", imgPath, "-strip-alpha"},
		{"texaudit", imgPath, "-max-size", "0"},
		{"texaudit", imgPath, "-budget-mb", "-1"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (stderr=%s)", args, code, stderr.String())
		}
	}
}
