package authorglb

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func gtexTestSolidPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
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

func gtexTestSolidJPEG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func gtexTestBuildGLB(t *testing.T, albedoPNG, normalPNG []byte, useDataURIForSecond bool) []byte {
	t.Helper()

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1},
			{Z: 1},
			{Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 0.5, Y: 1},
		},
		Indices: []uint32{0, 1, 2},
	}

	n0 := scene3d.NewNode("tri")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"tri": n0}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "tri",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "hero",
							BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
							Metallic:  0.1,
							Roughness: 0.6,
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

	c, err := GtexUnpackGLB(baseGLB)
	if err != nil {
		t.Fatalf("unpack base GLB: %v", err)
	}

	bvs, err := GtexParseObjectArray(c.Doc, "bufferViews")
	if err != nil {
		t.Fatalf("parse bufferViews: %v", err)
	}

	bin := make([]byte, len(c.binData))
	copy(bin, c.binData)

	appendImageBV := func(data []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0x00)
		}
		off := len(bin)
		bin = append(bin, data...)
		bvIdx := len(bvs)
		rawOff, _ := json.Marshal(off)
		rawLen, _ := json.Marshal(len(data))
		bvs = append(bvs, map[string]json.RawMessage{
			"buffer":     json.RawMessage("0"),
			"byteOffset": rawOff,
			"byteLength": rawLen,
		})
		return bvIdx
	}

	bv0 := appendImageBV(albedoPNG)
	var img1 map[string]any
	if useDataURIForSecond {
		img1 = map[string]any{
			"name":     "normal",
			"mimeType": "image/png",
			"uri":      "data:image/png;base64," + base64.StdEncoding.EncodeToString(normalPNG),
		}
	} else {
		bv1 := appendImageBV(normalPNG)
		img1 = map[string]any{
			"name":       "normal",
			"mimeType":   "image/png",
			"bufferView": bv1,
		}
	}

	for len(bin)%4 != 0 {
		bin = append(bin, 0x00)
	}

	c.binData = bin
	c.extraChunks[c.binChunkIdx].Data = bin

	rawBVs, _ := json.Marshal(bvs)
	c.Doc["bufferViews"] = rawBVs

	buffers, _ := GtexParseObjectArray(c.Doc, "buffers")
	buffers[0]["byteLength"], _ = json.Marshal(len(bin))
	c.Doc["buffers"], _ = json.Marshal(buffers)

	c.Doc["images"], _ = json.Marshal([]any{
		map[string]any{
			"name":       "albedo",
			"mimeType":   "image/png",
			"bufferView": bv0,
		},
		img1,
	})
	c.Doc["textures"], _ = json.Marshal([]any{
		map[string]any{"source": 0},
		map[string]any{"source": 1},
	})

	mats, _ := GtexParseObjectArray(c.Doc, "materials")
	pbr := map[string]any{
		"baseColorTexture": map[string]any{"index": 0},
	}
	mats[0]["pbrMetallicRoughness"], _ = json.Marshal(pbr)
	mats[0]["normalTexture"], _ = json.Marshal(map[string]any{"index": 1})
	c.Doc["materials"], _ = json.Marshal(mats)

	out, err := GtexPackGLB(c)
	if err != nil {
		t.Fatalf("pack fixture GLB: %v", err)
	}
	return out
}

func TestGLBTexUnpackAndPackRoundTrip(t *testing.T) {
	dir := t.TempDir()
	albedoOrig := gtexTestSolidPNG(t, 16, 12, color.NRGBA{R: 220, G: 40, B: 30, A: 255})
	normalOrig := gtexTestSolidPNG(t, 8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	glbBytes := gtexTestBuildGLB(t, albedoOrig, normalOrig, false)

	inPath := filepath.Join(dir, "model.glb")
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	texDir := filepath.Join(dir, "textures")
	manifest, err := UnpackGLBTextures(inPath, texDir)
	if err != nil {
		t.Fatalf("UnpackGLBTextures: %v", err)
	}

	if manifest.TextureCount != 2 {
		t.Fatalf("TextureCount = %d, want 2", manifest.TextureCount)
	}
	if manifest.TotalBytes != len(albedoOrig)+len(normalOrig) {
		t.Fatalf("TotalBytes = %d, want %d", manifest.TotalBytes, len(albedoOrig)+len(normalOrig))
	}

	// Verify manifest.json on disk matches returned struct.
	rawManifest, err := os.ReadFile(filepath.Join(texDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var diskManifest GLBTexManifest
	if err := json.Unmarshal(rawManifest, &diskManifest); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	if !reflect.DeepEqual(diskManifest, manifest) {
		t.Fatalf("disk manifest differs from returned manifest:\ngot:  %+v\nwant: %+v", diskManifest, manifest)
	}

	e0 := manifest.Textures[0]
	if e0.Index != 0 || e0.Name != "albedo" || e0.File != "tex_00_albedo.png" || e0.Width != 16 || e0.Height != 12 || e0.MimeType != "image/png" {
		t.Fatalf("unexpected entry 0: %+v", e0)
	}
	if !reflect.DeepEqual(e0.Usages, []string{"material[0].baseColorTexture"}) {
		t.Fatalf("entry 0 usages = %v, want [material[0].baseColorTexture]", e0.Usages)
	}

	e1 := manifest.Textures[1]
	if e1.Index != 1 || e1.Name != "normal" || e1.File != "tex_01_normal.png" || e1.Width != 8 || e1.Height != 8 || e1.MimeType != "image/png" {
		t.Fatalf("unexpected entry 1: %+v", e1)
	}
	if !reflect.DeepEqual(e1.Usages, []string{"material[0].normalTexture"}) {
		t.Fatalf("entry 1 usages = %v, want [material[0].normalTexture]", e1.Usages)
	}

	got0, err := os.ReadFile(filepath.Join(texDir, e0.File))
	if err != nil || !bytes.Equal(got0, albedoOrig) {
		t.Fatalf("extracted albedo bytes mismatch (err=%v)", err)
	}
	got1, err := os.ReadFile(filepath.Join(texDir, e1.File))
	if err != nil || !bytes.Equal(got1, normalOrig) {
		t.Fatalf("extracted normal bytes mismatch (err=%v)", err)
	}

	// Modify tex_00_albedo.png with a different color and dimensions (32x24).
	albedoEdited := gtexTestSolidPNG(t, 32, 24, color.NRGBA{R: 20, G: 210, B: 60, A: 255})
	if err := os.WriteFile(filepath.Join(texDir, e0.File), albedoEdited, 0o644); err != nil {
		t.Fatalf("write edited albedo: %v", err)
	}

	outPath1 := filepath.Join(dir, "packed1.glb")
	rep1, err := PackGLBTextures(inPath, texDir, outPath1)
	if err != nil {
		t.Fatalf("PackGLBTextures 1: %v", err)
	}
	if rep1.ReplacedCount != 2 {
		t.Fatalf("ReplacedCount = %d, want 2", rep1.ReplacedCount)
	}
	if rep1.BytesBefore != len(glbBytes) || rep1.BytesAfter <= 0 {
		t.Fatalf("unexpected byte counts: %+v", rep1)
	}

	// Pack a second time to verify byte-for-byte determinism.
	outPath2 := filepath.Join(dir, "packed2.glb")
	if _, err := PackGLBTextures(inPath, texDir, outPath2); err != nil {
		t.Fatalf("PackGLBTextures 2: %v", err)
	}
	packed1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read packed1: %v", err)
	}
	packed2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read packed2: %v", err)
	}
	if !bytes.Equal(packed1, packed2) {
		t.Fatalf("PackGLBTextures is not byte-deterministic")
	}

	// Verify resulting GLB reloads cleanly via gltf.Load.
	doc, err := gltf.Load(packed1, nil)
	if err != nil {
		t.Fatalf("gltf.Load packed GLB: %v", err)
	}
	if len(doc.Images) != 2 {
		t.Fatalf("reloaded doc.Images = %d, want 2", len(doc.Images))
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("reloaded geometry corrupted: meshes=%d", len(doc.Meshes))
	}

	// Unpack the packed GLB to verify image 0 has the new dimensions and bytes.
	verifyDir := filepath.Join(dir, "verify")
	vManifest, err := UnpackGLBTextures(outPath1, verifyDir)
	if err != nil {
		t.Fatalf("UnpackGLBTextures packed: %v", err)
	}
	if vManifest.Textures[0].Width != 32 || vManifest.Textures[0].Height != 24 {
		t.Fatalf("packed image 0 dimensions = %dx%d, want 32x24", vManifest.Textures[0].Width, vManifest.Textures[0].Height)
	}
	vGot0, err := os.ReadFile(filepath.Join(verifyDir, vManifest.Textures[0].File))
	if err != nil || !bytes.Equal(vGot0, albedoEdited) {
		t.Fatalf("packed image 0 bytes do not match edited PNG (err=%v)", err)
	}
	vGot1, err := os.ReadFile(filepath.Join(verifyDir, vManifest.Textures[1].File))
	if err != nil || !bytes.Equal(vGot1, normalOrig) {
		t.Fatalf("packed image 1 bytes changed unexpectedly (err=%v)", err)
	}
}

func TestGLBTexDataURIAndNoManifestFallbackAndMIMEUpdate(t *testing.T) {
	dir := t.TempDir()
	albedoOrig := gtexTestSolidPNG(t, 16, 16, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	normalOrig := gtexTestSolidPNG(t, 8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	glbBytes := gtexTestBuildGLB(t, albedoOrig, normalOrig, true)

	inPath := filepath.Join(dir, "model_datauri.glb")
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	texDir := filepath.Join(dir, "tex")
	manifest, err := UnpackGLBTextures(inPath, texDir)
	if err != nil {
		t.Fatalf("UnpackGLBTextures: %v", err)
	}
	if manifest.TextureCount != 2 {
		t.Fatalf("TextureCount = %d, want 2", manifest.TextureCount)
	}

	// Remove manifest.json to test tex_%02d* fallback and replace image 0 with JPEG.
	if err := os.Remove(filepath.Join(texDir, "manifest.json")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	if err := os.Remove(filepath.Join(texDir, manifest.Textures[0].File)); err != nil {
		t.Fatalf("remove original png: %v", err)
	}
	albedoJPG := gtexTestSolidJPEG(t, 24, 16, color.NRGBA{R: 10, G: 80, B: 220, A: 255})
	if err := os.WriteFile(filepath.Join(texDir, "tex_00_albedo.jpg"), albedoJPG, 0o644); err != nil {
		t.Fatalf("write replacement jpg: %v", err)
	}

	outPath := filepath.Join(dir, "repacked.glb")
	rep, err := PackGLBTextures(inPath, texDir, outPath)
	if err != nil {
		t.Fatalf("PackGLBTextures: %v", err)
	}
	if rep.ReplacedCount != 2 {
		t.Fatalf("ReplacedCount = %d, want 2", rep.ReplacedCount)
	}

	repackedBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read repacked GLB: %v", err)
	}
	if _, err := gltf.Load(repackedBytes, nil); err != nil {
		t.Fatalf("gltf.Load repacked GLB: %v", err)
	}

	checkDir := filepath.Join(dir, "check")
	m2, err := UnpackGLBTextures(outPath, checkDir)
	if err != nil {
		t.Fatalf("UnpackGLBTextures repacked: %v", err)
	}
	if m2.Textures[0].MimeType != "image/jpeg" || m2.Textures[0].Width != 24 || m2.Textures[0].Height != 16 {
		t.Fatalf("expected updated JPEG 24x16, got %+v", m2.Textures[0])
	}
	if m2.Textures[1].MimeType != "image/png" || m2.Textures[1].Width != 8 || m2.Textures[1].Height != 8 {
		t.Fatalf("expected data-URI image 1 intact, got %+v", m2.Textures[1])
	}
}
