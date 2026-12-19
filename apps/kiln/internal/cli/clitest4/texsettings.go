package clitest4

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// texsettingsTestGLB writes a GLB with a base color and a normal map, and a third image used as both.
func TexsettingsTestGLB(t *testing.T, dir string) string {
	t.Helper()
	var bin bytes.Buffer
	var views, images, textures []map[string]any
	for i := range 3 {
		start := bin.Len()
		if err := png.Encode(&bin, clitest3.SolidNRGBA(8, 8, color.NRGBA{R: uint8(40 * i), G: 128, B: 255, A: 255})); err != nil {
			t.Fatal(err)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": start, "byteLength": bin.Len() - start})
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		images = append(images, map[string]any{"mimeType": "image/png", "bufferView": i})
		textures = append(textures, map[string]any{"source": i})
	}
	ref := func(i int) map[string]any { return map[string]any{"index": i} }
	jb, err := json.Marshal(map[string]any{
		"asset": map[string]any{"version": "2.0"}, "buffers": []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": views, "images": images, "textures": textures,
		"materials": []any{
			map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0)}, "normalTexture": ref(1)},
			map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(2)}, "normalTexture": ref(2)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(jb)+8+bin.Len()))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, jb...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(bin.Len()))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin.Bytes()...)
	p := filepath.Join(dir, "models", "crate.glb")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
