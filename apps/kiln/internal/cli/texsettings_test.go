package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/importsettings"
)

// texsettingsTestGLB writes a GLB with a base color and a normal map, and a third image used as both.
func texsettingsTestGLB(t *testing.T, dir string) string {
	t.Helper()
	var bin bytes.Buffer
	var views, images, textures []map[string]any
	for i := range 3 {
		start := bin.Len()
		if err := png.Encode(&bin, solidNRGBA(8, 8, color.NRGBA{R: uint8(40 * i), G: 128, B: 255, A: 255})); err != nil {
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

func TestTexsettingsCLI(t *testing.T) {
	dir := t.TempDir()
	glb := texsettingsTestGLB(t, dir)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsettings", "-targets", "mobile=astc4x4:512,desktop=bc7:1024", "-preview", "-json", dir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc texsettingsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Engine != "nsgo" || len(doc.Models) != 1 || doc.Models[0] != glb || len(doc.Textures) != 3 || doc.Conflicts != 1 {
		t.Fatalf("doc = %s", stdout.String())
	}
	if doc.Textures[0].Role != "color" || doc.Textures[1].Role != "normal" || doc.Textures[2].Conflict == "" {
		t.Fatalf("roles = %s", stdout.String())
	}
	for _, tex := range doc.Textures {
		if tex.Targets[0].PSNR == nil || tex.Targets[1].PSNR == nil {
			t.Fatalf("%s: no preview", tex.File)
		}
		data, err := os.ReadFile(tex.File + importsettings.Suffix)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := importsettings.Parse(data); err != nil {
			t.Fatalf("%s: %v", tex.File, err)
		}
	}

	stdout.Reset()
	if code := Run([]string{"texsettings", "-engine", "godot", glb}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("godot exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("conflict: ")) || !bytes.Contains(stdout.Bytes(), []byte("RGTC")) {
		t.Fatalf("text output:\n%s", stdout.String())
	}
}

func TestTexsettingsUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := texsettingsTestGLB(t, dir)
	for _, args := range [][]string{
		{"texsettings"},
		{"texsettings", "-engine", "blender", glb},
		{"texsettings", "-targets", "console=bc7", glb},
		{"texsettings", "-targets", "desktop=bc5", glb},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsettings", filepath.Join(dir, "missing.glb")}, nil, &stdout, &stderr); code != ExitFailed {
		t.Errorf("missing file: exit %d, want ExitFailed", code)
	}
}
