package sceneexportcamera

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestEncodeGLBToonLeavesOutPBRMapsAndBakesTheOutlineMask(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:                math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		BaseColorTexture:         solidTexture("albedo"),
		MetallicRoughnessTexture: solidTexture("mr"),
		NormalTexture:            solidTexture("normal"),
		NormalScale:              1,
	}
	look := scenefbx.ToonLook{Part: "hair", Toon: scenefbx.ToonBands{Bands: 2, ShadowColor: "#a9b2dc", Rim: 0.5}, RimColor: "#ffffff", Ramp: &scenefbx.ToonRamp{Row: 3, Stops: []scenefbx.ToonRampStop{{At: 0, Color: "#a9b2dc"}}}, Outline: &scenefbx.ToonOutline{Color: "#2a404d", Width: 2}, OutlineMask: &scenefbx.ToonOutlineMask{Max: 1.5}}
	// The part draws the look, as -toon leaves it.
	look.Apply(&mat)
	colors := []math3d.Vec4{{X: 1, Y: 1, Z: 1, W: 0}, {X: 1, Y: 1, Z: 1, W: 1}, {X: 1, Y: 1, Z: 1, W: 0.5}}
	b := fullGLBTestScene(mat, colors)
	p := &b.Drawables[0].Parts[0]
	p.Mesh.Tangents = []math3d.Vec4{{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}}
	glb, err := scenetoonmaterial.EncodeGLBToon(b, map[uint32]scenefbx.ToonLook{1: look}, func() ([]byte, error) { return sceneexportglb.EncodeGLBFull(b, nil) })
	if err != nil {
		t.Fatal(err)
	}
	// The scene keeps its maps and tangents for whatever draws it next.
	if p.Material.NormalTexture == nil || p.Material.MetallicRoughnessTexture == nil || len(p.Mesh.Tangents) != 3 {
		t.Error("EncodeGLBToon did not give the part back its maps and tangents")
	}
	doc := glbJSON(t, glb)
	var mats []struct {
		PBR struct {
			MR json.RawMessage `json:"metallicRoughnessTexture"`
		} `json:"pbrMetallicRoughness"`
		Normal     json.RawMessage            `json:"normalTexture"`
		Extras     map[string]json.RawMessage `json:"extras"`
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(doc["materials"], &mats); err != nil || len(mats) != 1 {
		t.Fatalf("materials %s (%v)", doc["materials"], err)
	}
	if mats[0].PBR.MR != nil || mats[0].Normal != nil {
		t.Errorf("toon material kept metal-roughness %s or normal %s map", mats[0].PBR.MR, mats[0].Normal)
	}
	var meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	}
	_ = json.Unmarshal(doc["meshes"], &meshes)
	if _, ok := meshes[0].Primitives[0].Attributes["TANGENT"]; ok {
		t.Error("toon part exported its tangents")
	}
	ci, ok := meshes[0].Primitives[0].Attributes["COLOR_0"]
	if !ok {
		t.Fatal("toon part lost the vertex colours its outline mask lives in")
	}
	// The white colours that only carry the mask are stored as normalized bytes, and read back as they were.
	gd, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("the shrunk file does not load: %v", err)
	}
	if a := gd.Accessors[ci]; a.ComponentType != 5121 || !a.Normalized {
		t.Errorf("COLOR_0 component type %d normalized %v, want normalized unsigned bytes", a.ComponentType, a.Normalized)
	}
	if got, err := gd.ReadVec4(ci); err != nil || len(got) != 3 || got[1] != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || math.Abs(float64(got[2].W)-0.5) > 1.0/255 || got[0].W != 0 {
		t.Errorf("COLOR_0 read back = %v (%v)", got, err)
	}
	var back scenefbx.ToonLook
	if err := json.Unmarshal(mats[0].Extras[scenefbx.ToonExtrasKey], &back); err != nil || back.RimColor != "#ffffff" || back.Ramp == nil || back.Ramp.Row != 3 || back.OutlineMask == nil || back.OutlineMask.Max != 1.5 {
		t.Errorf("look in the extras = %+v (%v)", back, err)
	}
	var mt struct {
		Rim       []float64 `json:"parametricRimColorFactor"`
		Width     float64   `json:"outlineWidthFactor"`
		WidthMask *struct {
			Index int `json:"index"`
		} `json:"outlineWidthMultiplyTexture"`
	}
	if err := json.Unmarshal(mats[0].Extensions[scenefbx.ExtMToon], &mt); err != nil {
		t.Fatal(err)
	}
	if len(mt.Rim) != 3 || math.Abs(mt.Rim[0]-0.5) > 1e-6 {
		t.Errorf("rim colour = %v, want white at the look's rim 0.5", mt.Rim)
	}
	if math.Abs(mt.Width-2*1.5/1080) > 1e-6 {
		t.Errorf("outline width = %v, want the look's width times the mask's Max", mt.Width)
	}
	if mt.WidthMask == nil {
		t.Fatal("no outlineWidthMultiplyTexture")
	}
	mask := glbTextureImage(t, glb, doc, mt.WidthMask.Index)
	if mask.Bounds().Dx() != scenefbx.OutlineMaskSize {
		t.Errorf("mask is %v, want %d texels square", mask.Bounds(), scenefbx.OutlineMaskSize)
	}
	// The triangle's corner at UV (1, 0) has alpha 1, the one at (0, 0) none.
	g := func(u, v float64) uint32 {
		_, gr, _, _ := mask.At(int(u*scenefbx.OutlineMaskSize), int(v*scenefbx.OutlineMaskSize)).RGBA()
		return gr >> 8
	}
	if hi, lo := g(0.9, 0.02), g(0.02, 0.02); hi < 200 || lo > 40 {
		t.Errorf("mask near the wide corner %d, near the none corner %d", hi, lo)
	}
}

// glbTextureImage decodes the PNG image texture ti of glb, whose JSON chunk is doc.
func glbTextureImage(t *testing.T, glb []byte, doc map[string]json.RawMessage, ti int) image.Image {
	t.Helper()
	var texs []struct {
		Source int `json:"source"`
	}
	var imgs []struct {
		BufferView int `json:"bufferView"`
	}
	var views []struct {
		Offset int `json:"byteOffset"`
		Length int `json:"byteLength"`
	}
	_ = json.Unmarshal(doc["textures"], &texs)
	_ = json.Unmarshal(doc["images"], &imgs)
	_ = json.Unmarshal(doc["bufferViews"], &views)
	if ti >= len(texs) || texs[ti].Source >= len(imgs) || imgs[texs[ti].Source].BufferView >= len(views) {
		t.Fatalf("texture %d does not lead to an image", ti)
	}
	jl := int(binary.LittleEndian.Uint32(glb[12:16]))
	binStart := 20 + jl + 8
	if bl := int(binary.LittleEndian.Uint32(glb[20+jl:])); binStart+bl > len(glb) {
		t.Fatalf("binary chunk of %d bytes runs past the file", bl)
	}
	v := views[imgs[texs[ti].Source].BufferView]
	img, err := png.Decode(bytes.NewReader(glb[binStart+v.Offset : binStart+v.Offset+v.Length]))
	if err != nil {
		t.Fatal(err)
	}
	return img
}
