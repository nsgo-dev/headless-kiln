package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// celQuad is a drawable whose one part is a quad over the whole texture, its two triangles both of part k.
func celQuad(tex *image.NRGBA, k uint8) ([]toonSrc, []toonTri) {
	p := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2, 1, 3, 2},
	}}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{p}}
	srcs := []toonSrc{{d: d, tex: tex, wpos: p.Mesh.Positions}}
	return srcs, []toonTri{{v: [3]uint32{0, 1, 2}, part: k}, {v: [3]uint32{1, 3, 2}, part: k}}
}

func lumaAt(img *image.NRGBA, x, y int) float64 {
	c := img.NRGBAAt(x, y)
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

func TestFlattenToonImageKeepsStripesAndFlattensShading(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			// Pale blue cloth with shading painted across it, and a teal stripe three texels wide.
			v := uint8(200 + x/4 + (x*7+y*13)%3)
			c := color.NRGBA{R: v - 20, G: v - 5, B: v, A: 255}
			if y >= 30 && y < 33 {
				c = color.NRGBA{R: 40, G: 170, B: 180, A: 255}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	srcs, tris := celQuad(tex, toonCloth)
	flat, colors := flattenToonTextures(srcs, tris, flatShares(1))
	out := flat[tex]
	if out == nil || len(colors[toonCloth]) < 2 {
		t.Fatalf("flat %v, cloth colours %v: want a texture and the cloth's own and the stripe's colour", out != nil, colors[toonCloth])
	}
	spread := func(img *image.NRGBA) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for x := 4; x < n-4; x++ {
			l := lumaAt(img, x, 10)
			lo, hi = min(lo, l), max(hi, l)
		}
		return hi - lo
	}
	if before, after := spread(tex), spread(out); after > before/2 {
		t.Errorf("painted shading across the cloth spans %.1f, was %.1f: want it flattened", after, before)
	}
	if c := out.NRGBAAt(n/2, 31); c.G < c.R+80 || c.B < c.R+80 {
		t.Errorf("stripe = %v, want it kept teal", c)
	}
	// The result depends only on the inputs.
	again, _ := flattenToonTextures(srcs, tris, flatShares(1))
	if !bytes.Equal(again[tex].Pix, out.Pix) {
		t.Error("a second flatten gave other texels")
	}
	// Strength 0 changes nothing.
	if none, _ := flattenToonTextures(srcs, tris, flatShares(0)); len(none) != 0 {
		t.Error("strength 0 flattened")
	}
}

func TestFlattenToonImageDelightsSkinAndKeepsFeatures(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	eye := color.NRGBA{R: 30, G: 60, B: 140, A: 255}
	for y := range n {
		for x := range n {
			// Skin with a shadow painted along it, darkening by a third, and a dark painted eye.
			d := uint8(x)
			c := color.NRGBA{R: 250 - d, G: 214 - d, B: 196 - d, A: 255}
			if x >= 40 && x < 48 && y >= 20 && y < 28 {
				c = eye
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	srcs, tris := celQuad(tex, toonSkin)
	flat, _ := flattenToonTextures(srcs, tris, flatShares(1))
	out := flat[tex]
	if before, after := lumaAt(tex, 4, 50)-lumaAt(tex, 58, 50), lumaAt(out, 4, 50)-lumaAt(out, 58, 50); math.Abs(after) > before/4 {
		t.Errorf("skin across the painted shadow differs by %.1f, was %.1f: want the shadow divided out", after, before)
	}
	// Every step along the shadow is small, so no edge follows its lightness.
	for x := 1; x < n; x++ {
		if d := math.Abs(lumaAt(out, x, 50) - lumaAt(out, x-1, 50)); d > 4 {
			t.Fatalf("skin steps by %.1f at x %d", d, x)
		}
	}
	if c := out.NRGBAAt(44, 24); c.B < c.R+60 || lumaAt(out, 44, 24) > 120 {
		t.Errorf("painted eye = %v, want it kept dark blue", c)
	}
}

func TestToonOutlineAlpha(t *testing.T) {
	// One source: a hair strip from the crown (y 2) to its ends (y 1), and a face from the chin (y 1.5) up, with one triangle of painted ink.
	pos := []math3d.Vec3{{Y: 2}, {X: 1, Y: 2}, {Y: 1}, {Y: 1.5}, {X: 1, Y: 1.5}, {Y: 1.8}, {X: 2, Y: 1.8}, {X: 2.5, Y: 1.8}, {X: 2, Y: 1.9}}
	srcs := []toonSrc{{wpos: pos}}
	tris := []toonTri{
		{v: [3]uint32{0, 1, 2}, part: toonHair, color: [3]float32{0.6, 0.7, 0.8}},
		{v: [3]uint32{3, 4, 5}, part: toonFace, color: [3]float32{0.95, 0.8, 0.72}},
		{v: [3]uint32{6, 7, 8}, part: toonFace, color: [3]float32{0.05, 0.05, 0.08}},
	}
	head := toonHeadShape{center: math3d.Vec3{Y: 1.8}, chinY: 1.5}
	a := toonOutlineAlpha(srcs, tris, head, nil)
	hair, face := a[toonHair][0], a[toonFace][0]
	hairMax, faceMax := toonPresets[toonHair].OutlineMask.Max, toonPresets[toonFace].OutlineMask.Max
	if crown, end := hair[0]*hairMax, hair[2]*hairMax; math.Abs(float64(crown-1)) > 1e-6 || math.Abs(float64(end-toonHairTipOutline)) > 1e-6 {
		t.Errorf("hair widths crown %v, end %v: want 1 and %v", crown, end, toonHairTipOutline)
	}
	if chin, brow := face[3]*faceMax, face[5]*faceMax; math.Abs(float64(chin-toonChinOutline)) > 1e-6 || math.Abs(float64(brow-1)) > 1e-6 {
		t.Errorf("face widths chin %v, brow %v: want %v and 1", chin, brow, toonChinOutline)
	}
	if face[6] != 0 || face[8] != 0 {
		t.Errorf("ink widths = %v, want none", face[6:9])
	}
	if a[toonCloth] != nil {
		t.Error("cloth, which has no outline mask, got widths")
	}
	if skin := a[toonSkin][0]; slices.ContainsFunc(skin, func(w float32) bool { return w != 1 }) {
		t.Errorf("skin widths = %v, want all whole", skin)
	}
}

func TestToonOutlineAlphaClearsTheFeatures(t *testing.T) {
	// A face facing +Z with an eye painted about (0.3, 1.8): its vertices on the eye draw no outline, those well clear of it all of theirs, and so does the back of the head behind it.
	pos := []math3d.Vec3{{X: 0.3, Y: 1.8, Z: 1}, {X: 0.32, Y: 1.82, Z: 1}, {X: 0.3, Y: 1.83, Z: 1}, {X: -0.8, Y: 1.8, Z: 0.5}, {X: -0.8, Y: 1.9, Z: 0.5}, {X: -0.7, Y: 1.8, Z: 0.5}, {X: 0.3, Y: 1.8, Z: -1}, {X: 0.32, Y: 1.82, Z: -1}, {X: 0.3, Y: 1.83, Z: -1}}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Z: 1}
		if pos[i].Z < 0 {
			nrm[i] = math3d.Vec3{Z: -1}
		}
	}
	srcs := []toonSrc{{wpos: pos, wnrm: nrm}}
	skin := [3]float32{0.95, 0.8, 0.72}
	tris := []toonTri{{v: [3]uint32{0, 1, 2}, part: toonFace, color: skin}, {v: [3]uint32{3, 4, 5}, part: toonFace, color: skin}, {v: [3]uint32{6, 7, 8}, part: toonFace, color: skin}}
	head := toonHeadShape{center: math3d.Vec3{Y: 1.8}, facing: math3d.Vec3{Z: 1}, chinY: 1.2}
	face := toonOutlineAlpha(srcs, tris, head, []toonFeature{{cx: 0.3, cy: 1.8, hw: 0.1, hh: 0.05}})[toonFace][0]
	if face[0] != 0 || face[1] != 0 {
		t.Errorf("eye widths = %v, want none", face[0:3])
	}
	for _, v := range []int{3, 4, 5, 6, 7, 8} {
		if w := face[v] * toonPresets[toonFace].OutlineMask.Max; math.Abs(float64(w-1)) > 1e-6 {
			t.Errorf("width of vertex %d away from the eye = %v, want 1", v, w)
		}
	}
}

func TestEncodeGLBToonLeavesOutPBRMapsAndBakesTheOutlineMask(t *testing.T) {
	mat := scenemodel.Material{
		BaseColor:                math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		BaseColorTexture:         solidTexture("albedo"),
		MetallicRoughnessTexture: solidTexture("mr"),
		NormalTexture:            solidTexture("normal"),
		NormalScale:              1,
	}
	look := ToonLook{Part: "hair", Toon: ToonBands{Bands: 2, ShadowColor: "#a9b2dc", Rim: 0.5}, RimColor: "#ffffff", Ramp: &ToonRamp{Row: 3, Stops: []ToonRampStop{{At: 0, Color: "#a9b2dc"}}}, Outline: &ToonOutline{Color: "#2a404d", Width: 2}, OutlineMask: &ToonOutlineMask{Max: 1.5}}
	// The part draws the look, as -toon leaves it.
	look.apply(&mat)
	colors := []math3d.Vec4{{X: 1, Y: 1, Z: 1, W: 0}, {X: 1, Y: 1, Z: 1, W: 1}, {X: 1, Y: 1, Z: 1, W: 0.5}}
	b := fullGLBTestScene(mat, colors)
	p := &b.Drawables[0].Parts[0]
	p.Mesh.Tangents = []math3d.Vec4{{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}}
	glb, err := EncodeGLBToon(b, map[uint32]ToonLook{1: look}, func() ([]byte, error) { return EncodeGLBFull(b, nil) })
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
	var back ToonLook
	if err := json.Unmarshal(mats[0].Extras[ToonExtrasKey], &back); err != nil || back.RimColor != "#ffffff" || back.Ramp == nil || back.Ramp.Row != 3 || back.OutlineMask == nil || back.OutlineMask.Max != 1.5 {
		t.Errorf("look in the extras = %+v (%v)", back, err)
	}
	var mt struct {
		Rim       []float64 `json:"parametricRimColorFactor"`
		Width     float64   `json:"outlineWidthFactor"`
		WidthMask *struct {
			Index int `json:"index"`
		} `json:"outlineWidthMultiplyTexture"`
	}
	if err := json.Unmarshal(mats[0].Extensions[extMToon], &mt); err != nil {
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
	if mask.Bounds().Dx() != outlineMaskSize {
		t.Errorf("mask is %v, want %d texels square", mask.Bounds(), outlineMaskSize)
	}
	// The triangle's corner at UV (1, 0) has alpha 1, the one at (0, 0) none.
	g := func(u, v float64) uint32 {
		_, gr, _, _ := mask.At(int(u*outlineMaskSize), int(v*outlineMaskSize)).RGBA()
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

func TestDecimateJoinedKeepsColoursToTheirParts(t *testing.T) {
	grid := func(x0 float32) render3d.Mesh {
		var m render3d.Mesh
		const n = 6
		for y := range n {
			for x := range n {
				m.Positions = append(m.Positions, math3d.Vec3{X: x0 + float32(x), Y: float32(y)})
				m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(x) / n, Y: float32(y) / n})
			}
		}
		for y := range n - 1 {
			for x := range n - 1 {
				i := uint32(y*n + x)
				m.Indices = append(m.Indices, i, i+1, i+n, i+1, i+n+1, i+n)
			}
		}
		return m
	}
	cloth, hair := grid(0), grid(5)
	alpha := make([]math3d.Vec4, len(hair.Positions))
	for i := range alpha {
		alpha[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 0.5}
	}
	b := colorBuilt(cloth, nil)
	d := b.Drawables[0]
	d.Parts = append(d.Parts, scenemodel.Part{Mesh: hair, MeshID: 2, MaterialID: 2, VertexColors: alpha})
	// The outline width mask on one part leaves the parts one surface to decimate.
	if !joinable(d) {
		t.Fatal("a part with vertex colours beside one without is not joinable")
	}
	mm := &meshMutator{next: 3}
	if err := decimateJoined(d, render3d.SimplifyOptions{TargetTriangles: 60}, mm, "test"); err != nil {
		t.Fatal(err)
	}
	if c := d.Parts[0].VertexColors; c != nil {
		t.Errorf("the part without colours came back with %d", len(c))
	}
	if c := d.Parts[1].VertexColors; len(c) != len(d.Parts[1].Mesh.Positions) || c[0].W != 0.5 {
		t.Errorf("the masked part's colours = %d for %d vertices", len(c), len(d.Parts[1].Mesh.Positions))
	}
}

// flatShares gives every part the same flatten strength.
func flatShares(s float32) [toonPartCount]float32 {
	var out [toonPartCount]float32
	for k := range out {
		out[k] = s
	}
	return out
}

func TestFlattenToonImageLeavesKeptPartsPainted(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			// Shaded cloth in the upper half, shaded skin in the lower, each with a gradient the delighting would take out.
			v := uint8(x)
			c := color.NRGBA{R: 180 - v, G: 200 - v, B: 240 - v, A: 255}
			if y >= n/2 {
				c = color.NRGBA{R: 250 - v, G: 214 - v, B: 196 - v, A: 255}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	// Two triangles over the upper half's texels are cloth, two over the lower half's are skin.
	p := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 0.5}, {X: 1, Y: 0.5}, {Y: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 0.5}, {X: 1, Y: 0.5}, {Y: 1}, {X: 1, Y: 1}},
	}}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{p}}
	srcs := []toonSrc{{d: d, tex: tex, wpos: p.Mesh.Positions}}
	tris := []toonTri{
		{v: [3]uint32{0, 1, 2}, part: toonCloth}, {v: [3]uint32{1, 3, 2}, part: toonCloth},
		{v: [3]uint32{2, 3, 4}, part: toonSkin}, {v: [3]uint32{3, 5, 4}, part: toonSkin},
	}
	all, _ := flattenToonTextures(srcs, tris, flatShares(1))
	share := flatShares(1)
	share[toonSkin] = 0
	kept, colors := flattenToonTextures(srcs, tris, share)
	if kept[tex] == nil {
		t.Fatal("no texture with the cloth delit")
	}
	if colors[toonSkin] != nil || len(colors[toonCloth]) == 0 {
		t.Errorf("colours skin %v, cloth %v: want the cloth's alone", colors[toonSkin], colors[toonCloth])
	}
	for _, y := range []int{4, 20} {
		for x := range n {
			if got, want := kept[tex].NRGBAAt(x, y), all[tex].NRGBAAt(x, y); got != want {
				t.Fatalf("cloth texel (%d, %d) = %v, want %v as with every part delit", x, y, got, want)
			}
		}
	}
	for _, y := range []int{44, 60} {
		for x := range n {
			if got, want := kept[tex].NRGBAAt(x, y), tex.NRGBAAt(x, y); got != want {
				t.Fatalf("kept skin texel (%d, %d) = %v, want it as painted, %v", x, y, got, want)
			}
		}
	}
	if lumaAt(all[tex], 4, 60)-lumaAt(all[tex], 58, 60) > (lumaAt(tex, 4, 60)-lumaAt(tex, 58, 60))/2 {
		t.Error("the skin's gradient survived delighting every part, so keeping it proves nothing")
	}
}

func TestToonCharacterRefusesUnknownFlatKeep(t *testing.T) {
	b := colorBuilt(render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}, nil)
	if _, _, err := ToonCharacter(b, ToonOptions{Flat: 1, FlatKeep: []string{"cape"}}); err == nil || !strings.Contains(err.Error(), `"cape"`) {
		t.Errorf("err = %v, want the unknown part named", err)
	}
	if !IsToonPart("hair") || IsToonPart("cape") {
		t.Error("IsToonPart does not know the parts")
	}
}
