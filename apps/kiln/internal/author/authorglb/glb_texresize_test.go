package authorglb

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func txrszTestMakeColorPNG(t *testing.T, w, h int, withAlpha bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8(((x ^ y) * 3) & 0xff)
			a := uint8(255)
			if withAlpha && x < w/4 && y < h/4 {
				a = 96
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode color png: %v", err)
	}
	return buf.Bytes()
}

func txrszTestMakeNormalPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Checkerboard of steeply tilted unit normals so naive box averaging would shorten |N| well below 1.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			nx := 0.7
			ny := 0.0
			nz := math.Sqrt(1.0 - nx*nx)
			if (x+y)%2 == 1 {
				nx = -0.5
				ny = 0.5
				nz = math.Sqrt(1.0 - nx*nx - ny*ny)
			}
			r := uint8(math.Round((nx*0.5 + 0.5) * 255.0))
			g := uint8(math.Round((ny*0.5 + 0.5) * 255.0))
			b := uint8(math.Round((nz*0.5 + 0.5) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode normal png: %v", err)
	}
	return buf.Bytes()
}

func txrszTestBuildGLBWithTextures(t *testing.T, colorPNG, normalPNG []byte) []byte {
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

	n0 := scene3d.NewNode("quad")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"quad": n0}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "quad",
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
		t.Fatalf("ExportGLB fixture: %v", err)
	}

	c, err := txrszUnpackGLB(baseGLB)
	if err != nil {
		t.Fatalf("unpack base GLB: %v", err)
	}

	bvs, err := txrszParseObjectArray(c.doc, "bufferViews")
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

	bvColor := appendImageBV(colorPNG)
	bvNormal := appendImageBV(normalPNG)
	for len(bin)%4 != 0 {
		bin = append(bin, 0x00)
	}

	c.binData = bin
	c.extraChunks[c.binChunkIdx].Data = bin

	rawBVs, _ := json.Marshal(bvs)
	c.doc["bufferViews"] = rawBVs

	buffers, _ := txrszParseObjectArray(c.doc, "buffers")
	rawBufLen, _ := json.Marshal(len(bin))
	buffers[0]["byteLength"] = rawBufLen
	rawBuffers, _ := json.Marshal(buffers)
	c.doc["buffers"] = rawBuffers

	imagesJSON, _ := json.Marshal([]map[string]any{
		{"bufferView": bvColor, "mimeType": "image/png", "name": "albedo"},
		{"bufferView": bvNormal, "mimeType": "image/png", "name": "normal"},
	})
	c.doc["images"] = imagesJSON

	texturesJSON, _ := json.Marshal([]map[string]any{
		{"source": 0},
		{"source": 1},
	})
	c.doc["textures"] = texturesJSON

	mats, _ := txrszParseObjectArray(c.doc, "materials")
	pbr := map[string]json.RawMessage{}
	if rawPBR, ok := mats[0]["pbrMetallicRoughness"]; ok {
		_ = json.Unmarshal(rawPBR, &pbr)
	}
	pbr["baseColorTexture"] = json.RawMessage(`{"index":0}`)
	rawPBR, _ := json.Marshal(pbr)
	mats[0]["pbrMetallicRoughness"] = rawPBR
	mats[0]["normalTexture"] = json.RawMessage(`{"index":1}`)
	rawMats, _ := json.Marshal(mats)
	c.doc["materials"] = rawMats

	out, err := txrszPackGLB(c)
	if err != nil {
		t.Fatalf("pack fixture GLB: %v", err)
	}
	return out
}

func TestTexResizeKeepAndNormalRenorm(t *testing.T) {
	colorPNG := txrszTestMakeColorPNG(t, 128, 128, false)
	normalPNG := txrszTestMakeNormalPNG(t, 128, 128)
	inGLB := txrszTestBuildGLBWithTextures(t, colorPNG, normalPNG)

	outGLB, rep, err := ResizeGLBTextures(inGLB, TexResizeOptions{
		MaxSize: 64,
		Format:  TexResizeFormatKeep,
	})
	if err != nil {
		t.Fatalf("ResizeGLBTextures: %v", err)
	}

	if rep.ImagesTotal != 2 || rep.ImagesResized != 2 || rep.ImagesConverted != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.VRAMMBAfter >= rep.VRAMMBBefore {
		t.Errorf("expected VRAMMBAfter < VRAMMBBefore, got %.6f -> %.6f", rep.VRAMMBBefore, rep.VRAMMBAfter)
	}
	if len(rep.Images) != 2 {
		t.Fatalf("expected 2 image reports, got %d", len(rep.Images))
	}
	for i, imgRep := range rep.Images {
		if imgRep.WidthBefore != 128 || imgRep.HeightBefore != 128 || imgRep.WidthAfter != 64 || imgRep.HeightAfter != 64 {
			t.Errorf("image %d dimensions mismatch: %+v", i, imgRep)
		}
		if imgRep.MimeBefore != "image/png" || imgRep.MimeAfter != "image/png" {
			t.Errorf("image %d mime mismatch: %+v", i, imgRep)
		}
	}
	if rep.Images[0].Role != "baseColor" || rep.Images[1].Role != "normal" {
		t.Errorf("unexpected roles: %q, %q", rep.Images[0].Role, rep.Images[1].Role)
	}

	// Verify GLB loads cleanly via gltf.Load.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load resized GLB: %v", err)
	}
	if len(doc.Images) != 2 {
		t.Fatalf("expected 2 images in loaded glTF, got %d", len(doc.Images))
	}

	// Verify resized normal map pixels stay unit length (~1.0).
	c, err := txrszUnpackGLB(outGLB)
	if err != nil {
		t.Fatalf("unpack resized GLB: %v", err)
	}
	imgs, _ := txrszParseObjectArray(c.doc, "images")
	bvs, _ := txrszParseObjectArray(c.doc, "bufferViews")
	normSrc, err := txrszExtractImageSource(imgs[1], bvs, c.binData)
	if err != nil {
		t.Fatalf("extract resized normal: %v", err)
	}
	normImg, err := png.Decode(bytes.NewReader(normSrc.rawBytes))
	if err != nil {
		t.Fatalf("decode resized normal png: %v", err)
	}
	if normImg.Bounds().Dx() != 64 || normImg.Bounds().Dy() != 64 {
		t.Fatalf("decoded normal bounds = %v, want 64x64", normImg.Bounds())
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := color.NRGBAModel.Convert(normImg.At(x, y)).(color.NRGBA)
			nx := (float64(c.R)/255.0)*2.0 - 1.0
			ny := (float64(c.G)/255.0)*2.0 - 1.0
			nz := (float64(c.B)/255.0)*2.0 - 1.0
			length := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if math.Abs(length-1.0) > 0.025 {
				t.Fatalf("normal pixel (%d,%d) not unit length: |N|=%.4f rgb=(%d,%d,%d)", x, y, length, c.R, c.G, c.B)
			}
		}
	}
}

func TestTexResizeAutoFormatConversion(t *testing.T) {
	colorPNG := txrszTestMakeColorPNG(t, 128, 128, false)
	normalPNG := txrszTestMakeNormalPNG(t, 128, 128)
	inGLB := txrszTestBuildGLBWithTextures(t, colorPNG, normalPNG)

	outGLB, rep, err := ResizeGLBTextures(inGLB, TexResizeOptions{
		MaxSize:     64,
		Format:      TexResizeFormatAuto,
		JPEGQuality: 80,
	})
	if err != nil {
		t.Fatalf("ResizeGLBTextures auto: %v", err)
	}
	if rep.ImagesResized != 2 || rep.ImagesConverted != 1 {
		t.Fatalf("expected 2 resized, 1 converted, got %+v", rep)
	}
	if rep.Images[0].MimeAfter != "image/jpeg" {
		t.Errorf("opaque baseColor should convert to image/jpeg, got %q", rep.Images[0].MimeAfter)
	}
	if rep.Images[1].MimeAfter != "image/png" {
		t.Errorf("normal map must stay image/png, got %q", rep.Images[1].MimeAfter)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load auto GLB: %v", err)
	}
	if len(doc.Images) != 2 {
		t.Fatalf("expected 2 images, got %d", len(doc.Images))
	}
}

func TestTexResizeAlphaPreservedInAutoAndJPEG(t *testing.T) {
	alphaPNG := txrszTestMakeColorPNG(t, 128, 128, true)
	normalPNG := txrszTestMakeNormalPNG(t, 128, 128)
	inGLB := txrszTestBuildGLBWithTextures(t, alphaPNG, normalPNG)

	for _, format := range []TexResizeFormat{TexResizeFormatAuto, TexResizeFormatJPEG} {
		outGLB, rep, err := ResizeGLBTextures(inGLB, TexResizeOptions{
			MaxSize:     64,
			Format:      format,
			JPEGQuality: 85,
		})
		if err != nil {
			t.Fatalf("ResizeGLBTextures format=%s: %v", format, err)
		}
		if !rep.Images[0].HasAlpha {
			t.Fatalf("format=%s: expected baseColor HasAlpha=true", format)
		}
		if rep.Images[0].MimeAfter != "image/png" {
			t.Errorf("format=%s: transparent baseColor must stay image/png, got %q", format, rep.Images[0].MimeAfter)
		}
		if _, err := gltf.Load(outGLB, nil); err != nil {
			t.Fatalf("format=%s: gltf.Load failed: %v", format, err)
		}
	}
}

func TestTexResizePow2AndDataURIAndDeterminism(t *testing.T) {
	colorPNG := txrszTestMakeColorPNG(t, 150, 100, false)
	normalPNG := txrszTestMakeNormalPNG(t, 128, 128)
	inGLB := txrszTestBuildGLBWithTextures(t, colorPNG, normalPNG)

	// Convert image 0 to a data: URI to verify data URI support alongside bufferView images.
	c, err := txrszUnpackGLB(inGLB)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	imgs, _ := txrszParseObjectArray(c.doc, "images")
	delete(imgs[0], "bufferView")
	rawURI, _ := json.Marshal("data:image/png;base64," + base64.StdEncoding.EncodeToString(colorPNG))
	imgs[0]["uri"] = rawURI
	rawImgs, _ := json.Marshal(imgs)
	c.doc["images"] = rawImgs
	dataURIGLB, err := txrszPackGLB(c)
	if err != nil {
		t.Fatalf("pack data URI GLB: %v", err)
	}

	opts := TexResizeOptions{
		MaxSize:     120,
		Pow2:        true,
		Format:      TexResizeFormatAuto,
		JPEGQuality: 85,
	}
	out1, rep1, err := ResizeGLBTextures(dataURIGLB, opts)
	if err != nil {
		t.Fatalf("ResizeGLBTextures run 1: %v", err)
	}
	out2, _, err := ResizeGLBTextures(dataURIGLB, opts)
	if err != nil {
		t.Fatalf("ResizeGLBTextures run 2: %v", err)
	}

	if !bytes.Equal(out1, out2) {
		t.Fatalf("ResizeGLBTextures is not byte-deterministic")
	}
	if rep1.Images[0].WidthAfter != 64 || rep1.Images[0].HeightAfter != 64 {
		t.Errorf("expected 150x100 with maxSize=120 pow2=true to snap to 64x64, got %dx%d",
			rep1.Images[0].WidthAfter, rep1.Images[0].HeightAfter)
	}
	if rep1.Images[0].MimeAfter != "image/jpeg" {
		t.Errorf("expected data URI opaque baseColor to convert to image/jpeg, got %q", rep1.Images[0].MimeAfter)
	}
	if rep1.Images[1].WidthAfter != 64 || rep1.Images[1].HeightAfter != 64 {
		t.Errorf("expected 128x128 with maxSize=120 pow2=true to snap to 64x64, got %dx%d",
			rep1.Images[1].WidthAfter, rep1.Images[1].HeightAfter)
	}
	if _, err := gltf.Load(out1, nil); err != nil {
		t.Fatalf("gltf.Load data URI output failed: %v", err)
	}
}
