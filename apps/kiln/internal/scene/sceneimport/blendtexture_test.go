package sceneimport

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/mesh3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBlendTexturesKeepTheirJPEG holds a JPEG image a .blend material reads to reaching the GLB as the same JPEG bytes, as Blender's glTF exporter writes it, rather than as a PNG of its decoded pixels.
func TestBlendTexturesKeepTheirJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	img.Set(0, 0, color.RGBA{R: 200, G: 30, B: 90, A: 255})
	var enc bytes.Buffer
	if err := jpeg.Encode(&enc, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	var rep Report
	tex := (&textures{fsys: fstest.MapFS{"wood.jpg": {Data: enc.Bytes()}}, dir: ".", cache: map[string]*scenemodel.Texture{}, keepEncoded: true, report: &rep, drop: func(kind, target, detail string) { t.Errorf("%s %s: %s", kind, target, detail) }}).load("wood.jpg", "Wood")
	if tex == nil || tex.Encoded == nil || tex.Encoded.MimeType != "image/jpeg" {
		t.Fatalf("texture %+v", tex)
	}
	mesh, err := mesh3d.BoxMesh(1, 1, 1, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	node := scene3d.NewNode("cube")
	scene3d.NewScene().Root().AddChild(node)
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "cube", Node: node, Parts: []scenemodel.Part{{
		Mesh: mesh, MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{Name: "Wood", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, BaseColorTexture: tex},
	}}}}}
	var glb bytes.Buffer
	if err := scenemodel.ExportGLB(b, &glb, scenemodel.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Images) != 1 || doc.Images[0].MimeType != "image/jpeg" || !bytes.Contains(glb.Bytes(), enc.Bytes()) {
		t.Errorf("images %+v; the GLB holds the JPEG's bytes: %v", doc.Images, bytes.Contains(glb.Bytes(), enc.Bytes()))
	}
}
