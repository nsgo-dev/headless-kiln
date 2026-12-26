package cmdg

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func gtexTestWriteGLB(t *testing.T, dir string) string {
	t.Helper()

	makePNG := func(w, h int, c color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode png: %v", err)
		}
		return buf.Bytes()
	}

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.5, Y: 0, Z: 0}, {X: 0.5, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	n0 := scene3d.NewNode("mesh")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"mesh": n0}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "mesh",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "mat0",
							BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
							Roughness: 0.5,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}

	baseGLB, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}

	jsonLen := int(binary.LittleEndian.Uint32(baseGLB[12:16]))
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(baseGLB[20:20+jsonLen], &doc); err != nil {
		t.Fatalf("unmarshal json chunk: %v", err)
	}
	binOff := 20 + jsonLen
	binLen := int(binary.LittleEndian.Uint32(baseGLB[binOff : binOff+4]))
	bin := append([]byte(nil), baseGLB[binOff+8:binOff+8+binLen]...)

	var bvs []map[string]json.RawMessage
	_ = json.Unmarshal(doc["bufferViews"], &bvs)
	addBV := func(data []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0x00)
		}
		off := len(bin)
		bin = append(bin, data...)
		idx := len(bvs)
		rawOff, _ := json.Marshal(off)
		rawLen, _ := json.Marshal(len(data))
		bvs = append(bvs, map[string]json.RawMessage{
			"buffer":     json.RawMessage("0"),
			"byteOffset": rawOff,
			"byteLength": rawLen,
		})
		return idx
	}
	bv0 := addBV(makePNG(16, 16, color.NRGBA{R: 200, G: 50, B: 50, A: 255}))
	bv1 := addBV(makePNG(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	for len(bin)%4 != 0 {
		bin = append(bin, 0x00)
	}

	doc["bufferViews"], _ = json.Marshal(bvs)
	var buffers []map[string]json.RawMessage
	_ = json.Unmarshal(doc["buffers"], &buffers)
	buffers[0]["byteLength"], _ = json.Marshal(len(bin))
	doc["buffers"], _ = json.Marshal(buffers)
	doc["images"], _ = json.Marshal([]any{
		map[string]any{"name": "albedo", "mimeType": "image/png", "bufferView": bv0},
		map[string]any{"name": "normal", "mimeType": "image/png", "bufferView": bv1},
	})
	doc["textures"], _ = json.Marshal([]any{
		map[string]any{"source": 0},
		map[string]any{"source": 1},
	})
	var mats []map[string]json.RawMessage
	_ = json.Unmarshal(doc["materials"], &mats)
	mats[0]["pbrMetallicRoughness"], _ = json.Marshal(map[string]any{
		"baseColorTexture": map[string]any{"index": 0},
	})
	mats[0]["normalTexture"], _ = json.Marshal(map[string]any{"index": 1})
	doc["materials"], _ = json.Marshal(mats)

	jsonChunk, _ := json.Marshal(doc)
	for len(jsonChunk)%4 != 0 {
		jsonChunk = append(jsonChunk, 0x20)
	}
	totalLen := 12 + 8 + len(jsonChunk) + 8 + len(bin)
	glb := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(glb[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(glb[4:8], 2)
	binary.LittleEndian.PutUint32(glb[8:12], uint32(totalLen))
	binary.LittleEndian.PutUint32(glb[12:16], uint32(len(jsonChunk)))
	binary.LittleEndian.PutUint32(glb[16:20], 0x4E4F534A)
	copy(glb[20:20+len(jsonChunk)], jsonChunk)
	p := 20 + len(jsonChunk)
	binary.LittleEndian.PutUint32(glb[p:p+4], uint32(len(bin)))
	binary.LittleEndian.PutUint32(glb[p+4:p+8], 0x004E4942)
	copy(glb[p+8:], bin)

	inPath := filepath.Join(dir, "input.glb")
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}
	return inPath
}

func TestGLBTexCLIUnpackAndPack(t *testing.T) {
	dir := t.TempDir()
	inPath := gtexTestWriteGLB(t, dir)
	texDir := filepath.Join(dir, "unpacked")
	outGLB := filepath.Join(dir, "repacked.glb")

	// 1. Unpack with -json.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"glbtex", "-mode", "unpack", "-tex-dir", texDir, "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("unpack exit = %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var unpackDoc gtexResult
	if err := json.Unmarshal(stdout.Bytes(), &unpackDoc); err != nil {
		t.Fatalf("unmarshal unpack json: %v\n%s", err, stdout.String())
	}
	if !unpackDoc.OK || unpackDoc.Command != "glbtex" || unpackDoc.Mode != "unpack" || unpackDoc.Manifest == nil {
		t.Fatalf("unexpected unpack json: %+v", unpackDoc)
	}
	if unpackDoc.Manifest.TextureCount != 2 {
		t.Fatalf("TextureCount = %d, want 2", unpackDoc.Manifest.TextureCount)
	}

	// Modify tex_00_albedo.png.
	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 180, B: 90, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode edited png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(texDir, unpackDoc.Manifest.Textures[0].File), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("write edited png: %v", err)
	}

	// 2. Pack with -json.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbtex", "-mode", "pack", "-tex-dir", texDir, "-o", outGLB, "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("pack exit = %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var packDoc gtexResult
	if err := json.Unmarshal(stdout.Bytes(), &packDoc); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !packDoc.OK || packDoc.Command != "glbtex" || packDoc.Mode != "pack" || packDoc.Pack == nil {
		t.Fatalf("unexpected pack json: %+v", packDoc)
	}
	if packDoc.Pack.ReplacedCount != 2 {
		t.Fatalf("ReplacedCount = %d, want 2", packDoc.Pack.ReplacedCount)
	}

	outBytes, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read packed GLB: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load packed GLB: %v", err)
	}
}

func TestGLBTexCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := gtexTestWriteGLB(t, dir)

	cases := []struct {
		name string
		args []string
	}{
		{"missing_input", []string{"glbtex"}},
		{"bad_mode", []string{"glbtex", "-mode", "bogus", inPath}},
		{"pack_missing_dir", []string{"glbtex", "-mode", "pack", "-o", filepath.Join(dir, "out.glb"), inPath}},
		{"pack_missing_out", []string{"glbtex", "-mode", "pack", "-tex-dir", dir, inPath}},
		{"unpack_out", []string{"glbtex", "-o", filepath.Join(dir, "sub", "out.glb"), inPath}},
		{"pack_bad_ext", []string{"glbtex", "-mode", "pack", "-tex-dir", dir, "-o", filepath.Join(dir, "out.png"), inPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("exit = %d, want %d; stderr=%s", code, ExitUsage, stderr.String())
			}
		})
	}
	// A wrong call leaves no folder behind.
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("%s holds %v after the wrong calls (%v), want only the input", dir, left, err)
	}
}
