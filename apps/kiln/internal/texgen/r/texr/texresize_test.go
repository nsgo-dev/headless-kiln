package texr

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTexResizeTestGLB(t *testing.T, dir string) string {
	t.Helper()

	makePNG := func(w, h int, normal bool) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if normal {
					img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{
						R: uint8((x * 255) / max(1, w-1)),
						G: uint8((y * 255) / max(1, h-1)),
						B: 160,
						A: 255,
					})
				}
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

	// Inject two 128x128 embedded PNGs (baseColor + normal) into the GLB container.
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
	bv0 := addBV(makePNG(128, 128, false))
	bv1 := addBV(makePNG(128, 128, true))
	for len(bin)%4 != 0 {
		bin = append(bin, 0x00)
	}

	doc["bufferViews"], _ = json.Marshal(bvs)
	var bufs []map[string]json.RawMessage
	_ = json.Unmarshal(doc["buffers"], &bufs)
	bufs[0]["byteLength"], _ = json.Marshal(len(bin))
	doc["buffers"], _ = json.Marshal(bufs)
	doc["images"], _ = json.Marshal([]map[string]any{
		{"bufferView": bv0, "mimeType": "image/png"},
		{"bufferView": bv1, "mimeType": "image/png"},
	})
	doc["textures"], _ = json.Marshal([]map[string]any{
		{"source": 0},
		{"source": 1},
	})
	var mats []map[string]json.RawMessage
	_ = json.Unmarshal(doc["materials"], &mats)
	var pbr map[string]json.RawMessage
	_ = json.Unmarshal(mats[0]["pbrMetallicRoughness"], &pbr)
	pbr["baseColorTexture"] = json.RawMessage(`{"index":0}`)
	mats[0]["pbrMetallicRoughness"], _ = json.Marshal(pbr)
	mats[0]["normalTexture"] = json.RawMessage(`{"index":1}`)
	doc["materials"], _ = json.Marshal(mats)

	jb, _ := json.Marshal(doc)
	for len(jb)%4 != 0 {
		jb = append(jb, 0x20)
	}
	total := 12 + 8 + len(jb) + 8 + len(bin)
	out := make([]byte, total)
	binary.LittleEndian.PutUint32(out[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(out[4:8], 2)
	binary.LittleEndian.PutUint32(out[8:12], uint32(total))
	binary.LittleEndian.PutUint32(out[12:16], uint32(len(jb)))
	binary.LittleEndian.PutUint32(out[16:20], 0x4E4F534A)
	copy(out[20:20+len(jb)], jb)
	pos := 20 + len(jb)
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(bin)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], 0x004E4942)
	copy(out[pos+8:], bin)

	p := filepath.Join(dir, "textured.glb")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return p
}

func TestTexResizeCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTexResizeTestGLB(t, dir)
	outKeep := filepath.Join(dir, "keep.glb")

	var out, errOut bytes.Buffer
	code := Run([]string{"texresize", inPath, "-max-size", "64", "-o", outKeep}, nil, &out, &errOut)
	if code != ExitOK {
		t.Fatalf("texresize keep exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "resized 2/2") {
		t.Errorf("expected summary to report resized 2/2, got:\n%s", out.String())
	}
	rawKeep, err := os.ReadFile(outKeep)
	if err != nil {
		t.Fatalf("read keep output: %v", err)
	}
	if _, err := gltf.Load(rawKeep, nil); err != nil {
		t.Fatalf("gltf.Load keep output: %v", err)
	}

	// -format auto -json
	outAuto := filepath.Join(dir, "auto.glb")
	out.Reset()
	errOut.Reset()
	code = Run([]string{"texresize", inPath, "-max-size", "64", "-format", "auto", "-jpeg-quality", "80", "-o", outAuto, "-json"}, nil, &out, &errOut)
	if code != ExitOK {
		t.Fatalf("texresize auto -json exit=%d stderr=%s", code, errOut.String())
	}
	var doc texresizeResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, out.String())
	}
	if !doc.OK || doc.Command != "texresize" || doc.ImagesTotal != 2 || doc.ImagesResized != 2 || doc.ImagesConverted != 1 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if doc.Images[0].MimeAfter != "image/jpeg" || doc.Images[1].MimeAfter != "image/png" {
		t.Errorf("unexpected output mimes: %+v", doc.Images)
	}
	rawAuto, err := os.ReadFile(outAuto)
	if err != nil {
		t.Fatalf("read auto output: %v", err)
	}
	if _, err := gltf.Load(rawAuto, nil); err != nil {
		t.Fatalf("gltf.Load auto output: %v", err)
	}
}

func TestTexResizeCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTexResizeTestGLB(t, dir)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing input", []string{"texresize", "-o", outPath}, ExitUsage},
		{"missing -o", []string{"texresize", inPath}, ExitUsage},
		{"non-glb -o", []string{"texresize", inPath, "-o", filepath.Join(dir, "out.png")}, ExitUsage},
		{"invalid max-size 0", []string{"texresize", inPath, "-max-size", "0", "-o", outPath}, ExitUsage},
		{"invalid max-size negative", []string{"texresize", inPath, "-max-size", "-16", "-o", outPath}, ExitUsage},
		{"invalid format", []string{"texresize", inPath, "-format", "webp", "-o", outPath}, ExitUsage},
		{"invalid jpeg-quality 0", []string{"texresize", inPath, "-jpeg-quality", "0", "-o", outPath}, ExitUsage},
		{"invalid jpeg-quality 101", []string{"texresize", inPath, "-jpeg-quality", "101", "-o", outPath}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := Run(tc.args, nil, &out, &errOut)
			if code != tc.want {
				t.Errorf("args=%v exit=%d want=%d stderr=%s", tc.args, code, tc.want, errOut.String())
			}
		})
	}
}
