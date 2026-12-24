package authornormal

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// matxNSGoLook is the toon look of the ink material of matxNSGoGLB.
var matxNSGoLook = map[string]any{
	"toon":        map[string]any{"bands": 3, "threshold": 0.2, "shadowColor": "#806080", "smoothness": 0.05, "rim": 0.4, "specular": "#FFEECC", "specularSize": 0.25, "specularSmoothness": 0.1},
	"outline":     map[string]any{"color": "#203040", "width": 2},
	"outlineMask": map[string]any{"max": 1.5},
	"rimColor":    "#ff8800",
}

// matxNSGoGLB writes a GLB whose materials exercise every field the nsgo target maps.
func matxNSGoGLB(t *testing.T, dir string) string {
	t.Helper()
	ref := matxRef
	return matxPackGLB(t, dir, "nsgo.glb", []matxImage{
		{"albedo", color.NRGBA{200, 150, 100, 255}},
		{"normal", color.NRGBA{128, 128, 255, 255}},
		{"orm", color.NRGBA{200, 100, 50, 255}},
		{"glow", color.NRGBA{255, 255, 255, 255}},
		{"leaf", color.NRGBA{40, 160, 40, 128}},
		{"ao", color.NRGBA{100, 0, 0, 255}},
		{"face", color.NRGBA{128, 0, 0, 255}},
	}, map[string]any{
		"extensionsUsed": []string{"KHR_materials_unlit", "KHR_materials_emissive_strength", "KHR_materials_transmission", "KHR_materials_ior", "KHR_materials_clearcoat", "KHR_materials_sheen", "KHR_materials_diffuse_transmission", "KHR_materials_volume", "KHR_materials_anisotropy", "KHR_texture_transform"},
		"samplers":       []any{map[string]any{"wrapS": 33071, "wrapT": 33071}},
		"textures":       []any{map[string]any{"source": 0}, map[string]any{"source": 1}, map[string]any{"source": 2}, map[string]any{"source": 3}, map[string]any{"source": 4, "sampler": 0}, map[string]any{"source": 5}, map[string]any{"source": 6}, map[string]any{"source": 2, "sampler": 0}},
		"materials": []any{
			map[string]any{"name": "body", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0), "metallicRoughnessTexture": ref(2), "metallicFactor": 0.9, "roughnessFactor": 0.6}, "normalTexture": map[string]any{"index": 1, "scale": 0.8}, "occlusionTexture": ref(2), "emissiveTexture": ref(3), "emissiveFactor": []float64{1, 0.5, 0.25}},
			map[string]any{"name": "lamp", "emissiveFactor": []float64{1, 0.5, 0}, "extensions": map[string]any{"KHR_materials_emissive_strength": map[string]any{"emissiveStrength": 4}}},
			map[string]any{"name": "leaves", "alphaMode": "MASK", "alphaCutoff": 0.4, "doubleSided": true, "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 4, "extensions": map[string]any{"KHR_texture_transform": map[string]any{"offset": []float64{0.25, 0.5}, "scale": []float64{2, 3}}}}, "metallicFactor": 0, "roughnessFactor": 0.7}},
			map[string]any{"name": "dented", "pbrMetallicRoughness": map[string]any{"metallicRoughnessTexture": ref(2), "metallicFactor": 1, "roughnessFactor": 1}, "occlusionTexture": map[string]any{"index": 5, "strength": 0.5}},
			map[string]any{"name": "glass", "alphaMode": "BLEND", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.2, 0.4, 0.8, 0.5}, "metallicFactor": 0, "roughnessFactor": 0.1}, "extensions": map[string]any{
				"KHR_materials_transmission": map[string]any{"transmissionFactor": 0.9},
				"KHR_materials_ior":          map[string]any{"ior": 1.45},
				"KHR_materials_clearcoat":    map[string]any{"clearcoatFactor": 0.3, "clearcoatRoughnessFactor": 0.2},
				"KHR_materials_sheen":        map[string]any{"sheenColorFactor": []float64{0.5, 0.5, 1}, "sheenRoughnessFactor": 0.3},
				"KHR_materials_anisotropy":   map[string]any{"anisotropyStrength": 0.6, "anisotropyRotation": 0.5},
			}},
			map[string]any{"name": "wax", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.9, 0.8, 0.6, 1}, "metallicFactor": 0, "roughnessFactor": 0.5}, "extensions": map[string]any{
				"KHR_materials_diffuse_transmission": map[string]any{"diffuseTransmissionFactor": 0.6, "diffuseTransmissionColorFactor": []float64{1, 0.5, 0.3}},
				"KHR_materials_volume":               map[string]any{"thicknessFactor": 0.01, "attenuationDistance": 0.002, "attenuationColor": []float64{0.8, 0.3, 0.1}},
			}},
			map[string]any{"name": "paint", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0)}, "extensions": map[string]any{
				"KHR_materials_clearcoat":    map[string]any{"clearcoatFactor": 1, "clearcoatTexture": ref(7), "clearcoatRoughnessTexture": ref(2), "clearcoatNormalTexture": ref(1)},
				"KHR_materials_transmission": map[string]any{"transmissionFactor": 0.5, "transmissionTexture": ref(5)},
				"KHR_materials_sheen":        map[string]any{"sheenColorFactor": []float64{1, 1, 1}, "sheenColorTexture": ref(0), "sheenRoughnessTexture": ref(2)},
			}},
			map[string]any{"name": "flat", "alphaMode": "BLEND", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0)}, "extensions": map[string]any{"KHR_materials_unlit": map[string]any{}}},
			map[string]any{"name": "ink", "extras": map[string]any{scenefbx.ToonExtrasKey: matxNSGoLook}, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.3, 0.2, 1}, "metallicFactor": 0}},
			map[string]any{"name": "face", "extras": map[string]any{scenefbx.ToonExtrasKey: map[string]any{"toon": map[string]any{"bands": 2, "threshold": 0}, "faceShadow": map[string]any{"forward": []float64{0, 0, 1}, "right": []float64{-1, 0, 0}, "node": "head", "smoothness": 0.1}}}, "occlusionTexture": map[string]any{"index": 6, "strength": 0}, "pbrMetallicRoughness": map[string]any{"metallicFactor": 0}},
		},
	})
}

// matxNSGoLoad parses a written material file with NSGo Game and converts it as a scene build does.
func matxNSGoLoad(t *testing.T, out string, a MatExportAsset) (*resource.Material, scenemodel.Material) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(a.File)))
	if err != nil {
		t.Fatal(err)
	}
	rm, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatalf("%s: %v\n%s", a.File, err, data)
	}
	again, err := resource.Encode(rm)
	if err != nil || string(again) != string(data) {
		t.Errorf("%s does not encode back to itself: %v", a.File, err)
	}
	return rm, scenemodel.MaterialFromFile(rm)
}

// near8 reports whether a linear colour channel came back within one 8-bit sRGB step.
func near8(got float32, want float64) bool {
	return math.Abs(authorcrowd.LinearToSRGB(float64(got))-authorcrowd.LinearToSRGB(want)) <= 0.6/255
}

func TestExportMaterialsNSGo(t *testing.T) {
	dir := t.TempDir()
	model := matxNSGoGLB(t, dir)
	out := filepath.Join(dir, "out")
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportNSGo}, OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range rep.Materials {
		if a := matxAsset(t, rep, m.Name, MatExportNSGo); a.File != "nsgo/"+m.Name+".material.yaml" {
			t.Errorf("%s: file %s", m.Name, a.File)
		}
	}

	tex := func(a MatExportAsset, prop string) string {
		for _, b := range a.Textures {
			if b.Property == prop {
				return b.File
			}
		}
		return ""
	}

	// body: the metallic-roughness texture holds the occlusion at full strength, so it is the ORM map as it is.
	body := matxAsset(t, rep, "body", MatExportNSGo)
	rm, sm := matxNSGoLoad(t, out, body)
	if body.Shader != "pbr" || rm.Texture != tex(body, "texture") || rm.ORMMap != tex(body, "ormMap") || !strings.HasPrefix(rm.ORMMap, "textures/tex_02_") || rm.NormalMap == nil || *rm.NormalMap.Scale != 0.8 {
		t.Errorf("body = %+v, asset %+v", rm, body)
	}
	if sm.Metallic != 0.9 || sm.Roughness != 0.6 || sm.AlphaMode != render3d.AlphaOpaque || sm.DoubleSided {
		t.Errorf("body draws %+v", sm)
	}
	if rm.EmissiveMap == nil || rm.EmissiveMap.Texture != tex(body, "emissiveMap") || rm.EmissiveMap.Strength != nil || !near8(sm.Emissive.X, 1) || !near8(sm.Emissive.Y, 0.5) || !near8(sm.Emissive.Z, 0.25) {
		t.Errorf("body emission %+v draws %v", rm.EmissiveMap, sm.Emissive)
	}

	// lamp: an emission brighter than 1 is its colour at its brightest channel's emissiveStrength, without a map.
	lamp := matxAsset(t, rep, "lamp", MatExportNSGo)
	rm, sm = matxNSGoLoad(t, out, lamp)
	if rm.EmissiveMap != nil || rm.EmissiveStrength == nil || *rm.EmissiveStrength != 4 || tex(lamp, "emissiveMap") != "" {
		t.Errorf("lamp emission %v, map %+v", rm.EmissiveStrength, rm.EmissiveMap)
	}
	if e := sm.Emissive; math.Abs(float64(e.X)-4) > 1e-3 || math.Abs(float64(e.Y)-2) > 0.02 || e.Z != 0 {
		t.Errorf("lamp draws emission %v, want (4, 2, 0)", e)
	}

	// leaves: cutout at the glTF cutoff, double-sided, clamped and transformed as the texture is.
	rm, sm = matxNSGoLoad(t, out, matxAsset(t, rep, "leaves", MatExportNSGo))
	if sm.AlphaMode != render3d.AlphaMask || sm.AlphaCutoff != 0.4 || !sm.DoubleSided || rm.Repeat == nil || *rm.Repeat || rm.UV.Scale != [2]float32{2, 3} || rm.UV.Offset != [2]float32{0.25, 0.5} || sm.Metallic != 0 || sm.Roughness != 0.7 {
		t.Errorf("leaves = %+v, draws %+v", rm, sm)
	}

	// dented: the occlusion texture at half strength is packed into the ORM map's red channel.
	dented := matxAsset(t, rep, "dented", MatExportNSGo)
	rm, _ = matxNSGoLoad(t, out, dented)
	if p := matxPixel(t, filepath.Join(out, filepath.FromSlash(rm.ORMMap))); !strings.HasSuffix(rm.ORMMap, "dented_nsgo_orm.png") || math.Abs(float64(p.R)-(255+0.5*(100-255))) > 1 || p.G != 100 || p.B != 50 {
		t.Errorf("dented ORM %s = %v", rm.ORMMap, p)
	}

	// glass: blended, with its transmission, IOR, clear coat, sheen and anisotropy.
	rm, sm = matxNSGoLoad(t, out, matxAsset(t, rep, "glass", MatExportNSGo))
	if sm.AlphaMode != render3d.AlphaBlend || math.Abs(float64(sm.BaseColor.W)-0.5) > 0.6/255 || !near8(sm.BaseColor.X, 0.2) || !near8(sm.BaseColor.Y, 0.4) || !near8(sm.BaseColor.Z, 0.8) {
		t.Errorf("glass base %v mode %v", sm.BaseColor, sm.AlphaMode)
	}
	if sm.Transmission != 0.9 || sm.IOR != 1.45 || sm.Clearcoat != 0.3 || sm.ClearcoatRoughness != 0.2 || sm.Sheen.Roughness != 0.3 || !near8(sm.Sheen.Color[0], 0.5) || !near8(sm.Sheen.Color[2], 1) || sm.Anisotropy.Strength != 0.6 || sm.Anisotropy.Rotation != 0.5 {
		t.Errorf("glass draws %+v", sm)
	}

	// paint: its clear coat, transmission and sheen maps, the clamped clear coat map clamping on its own under the repeating base colour.
	paint := matxAsset(t, rep, "paint", MatExportNSGo)
	rm, _ = matxNSGoLoad(t, out, paint)
	for _, c := range []struct {
		prop  string
		m     *resource.TextureMap
		clamp bool
	}{{"clearcoatMap", rm.ClearcoatMap, true}, {"clearcoatRoughnessMap", rm.ClearcoatRoughnessMap, false}, {"transmissionMap", rm.TransmissionMap, false}, {"sheen.colorMap", rm.Sheen.ColorMap, false}, {"sheen.roughnessMap", rm.Sheen.RoughnessMap, false}} {
		if c.m == nil || c.m.Texture != tex(paint, c.prop) || (c.m.Repeat != nil) != c.clamp || c.clamp && *c.m.Repeat {
			t.Errorf("paint %s = %+v, want clamped %t", c.prop, c.m, c.clamp)
		}
	}
	if rm.Repeat != nil {
		t.Errorf("paint repeat %v, want the default", *rm.Repeat)
	}

	// wax: diffuse transmission is subsurface scattering at the volume's attenuation distance, as NSGo Game's glTF loader reads it.
	_, sm = matxNSGoLoad(t, out, matxAsset(t, rep, "wax", MatExportNSGo))
	if sm.Subsurface.Amount != 0.6 || sm.Subsurface.Radius != 0.002 || !near8(sm.Subsurface.Color[1], 0.5) || !near8(sm.Subsurface.Color[2], 0.3) {
		t.Errorf("wax subsurface %+v", sm.Subsurface)
	}

	// flat: unlit and blended, without PBR fields.
	flat := matxAsset(t, rep, "flat", MatExportNSGo)
	rm, sm = matxNSGoLoad(t, out, flat)
	if flat.Shader != "unlit" || !sm.Unlit || sm.AlphaMode != render3d.AlphaBlend || rm.Roughness != nil || rm.Texture == "" {
		t.Errorf("flat = %+v", rm)
	}

	// ink: the toon look shades as Kiln draws it, the outline mask on the vertex colour's alpha.
	ink := matxAsset(t, rep, "ink", MatExportNSGo)
	rm, sm = matxNSGoLoad(t, out, ink)
	extras, err := json.Marshal(map[string]any{scenefbx.ToonExtrasKey: matxNSGoLook})
	if err != nil {
		t.Fatal(err)
	}
	look, ok := nsgoToonLook(&matxMaterial{extras: extras})
	if !ok {
		t.Fatal("the ink look does not parse")
	}
	if ink.Shader != "toon" || !matxDrawsLook(sm, look) || rm.Outline == nil || rm.Outline.Width != 3 || rm.Outline.WidthVertexChannel != "a" || rm.Toon.ShadowColor != "#806080" || rm.Toon.Specular != "#ffeecc" || rm.Toon.RimColor != "#ff8800" || sm.Toon.CelRimColor == (math3d.Vec3{}) {
		t.Errorf("ink = %+v outline %+v, draws %+v", rm.Toon, rm.Outline, sm.Toon)
	}
	if !near8(sm.BaseColor.X, 0.8) || !near8(sm.BaseColor.Y, 0.3) || !near8(sm.BaseColor.Z, 0.2) {
		t.Errorf("ink base %v", sm.BaseColor)
	}

	// face: the face shadow map rides in the occlusion texture, which is no occlusion.
	face := matxAsset(t, rep, "face", MatExportNSGo)
	rm, sm = matxNSGoLoad(t, out, face)
	if f := rm.Toon.FaceShadow; f == nil || f.Texture != tex(face, "toon.faceShadow.texture") || f.Node != "head" || *f.Forward != [3]float32{0, 0, 1} || *f.Right != [3]float32{-1, 0, 0} || f.Smoothness != 0.1 || rm.ORMMap != "" {
		t.Errorf("face = %+v", rm)
	}
	if sm.Toon.Threshold == nil || *sm.Toon.Threshold != 0 || sm.Toon.Bands != 2 {
		t.Errorf("face draws %+v", sm.Toon)
	}

	for _, want := range []string{"nsgo: a scene object's material replaces every material of its model", "nsgo: paint: NSGo Game's material file has no clear coat normal map"} {
		if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.HasPrefix(n, want) }) {
			t.Errorf("notes lack %q: %q", want, rep.Notes)
		}
	}
}

// matxDrawsLook reports whether m shades as Kiln draws l, its colours within float rounding of the sRGB conversions: scenefbx and scenemodel each convert the hex colours.
func matxDrawsLook(m scenemodel.Material, l scenefbx.ToonLook) bool {
	want := m
	l.Apply(&want)
	vec := func(a, b []float32) bool {
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > 1e-4 {
				return false
			}
		}
		return true
	}
	a, w := m.Toon, want.Toon
	if (a.Threshold == nil) != (w.Threshold == nil) || a.Threshold != nil && *a.Threshold != *w.Threshold {
		return false
	}
	if !vec([]float32{a.ShadowColor.X, a.ShadowColor.Y, a.ShadowColor.Z, a.Specular.X, a.Specular.Y, a.Specular.Z, a.CelRimColor.X, a.CelRimColor.Y, a.CelRimColor.Z}, []float32{w.ShadowColor.X, w.ShadowColor.Y, w.ShadowColor.Z, w.Specular.X, w.Specular.Y, w.Specular.Z, w.CelRimColor.X, w.CelRimColor.Y, w.CelRimColor.Z}) {
		return false
	}
	if !vec([]float32{m.OutlineColor.X, m.OutlineColor.Y, m.OutlineColor.Z, m.OutlineColor.W}, []float32{want.OutlineColor.X, want.OutlineColor.Y, want.OutlineColor.Z, want.OutlineColor.W}) {
		return false
	}
	a.Threshold, w.Threshold, a.ShadowColor, a.Specular, a.CelRimColor = nil, nil, w.ShadowColor, w.Specular, w.CelRimColor
	return m.Shading == want.Shading && a == w && m.OutlineWidth == want.OutlineWidth && m.OutlineScreen == want.OutlineScreen && m.OutlineWidthSource == want.OutlineWidthSource
}

// TestExportMaterialsNSGoToon checks the toon mode: a material without a look takes the toon pack's shading, one with a look keeps the look's.
func TestExportMaterialsNSGoToon(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rep := matxToonExport(t, matxToonGLB(t, dir), out, ToonExportOptions{})
	p := rep.Toon.Parameters
	body := matxAsset(t, rep, "body", MatExportNSGo)
	rm, sm := matxNSGoLoad(t, out, body)
	if body.Shader != "toon" || rm.Toon.Bands != float32(p.Bands) || *rm.Toon.Threshold != float32(p.Threshold) || rm.Toon.Smoothness != float32(p.Softness) || rm.Toon.Rim > 0.02 || rm.Outline == nil || rm.Outline.Width != float32(p.OutlineWidth) || rm.Outline.Color != p.OutlineColor || rm.Texture == "" {
		t.Errorf("body = %+v outline %+v, pack %+v", rm.Toon, rm.Outline, p)
	}
	if sm.Shading != scenemodel.MaterialToon || sm.Toon.Bands != p.Bands {
		t.Errorf("body draws %+v", sm.Toon)
	}
	rm, _ = matxNSGoLoad(t, out, matxAsset(t, rep, "hair", MatExportNSGo))
	if rm.Toon.Bands != 2 || *rm.Toon.Threshold != 0.1 || rm.Toon.Rim != 0.4 || rm.Toon.ShadowColor != "#806080" || rm.Outline == nil || rm.Outline.Width != 3 || rm.Outline.Color != "#203040" {
		t.Errorf("hair = %+v outline %+v", rm.Toon, rm.Outline)
	}
	const rampNote = "nsgo: NSGo Game's toon rim follows the view alone"
	if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.HasPrefix(n, rampNote) }) {
		t.Errorf("notes lack the toon pack's ramp: %q", rep.Notes)
	}
}

// TestNSGoPackRim checks the fitted rim: next to none for the default pack's LUT, whose lit-side line NSGo Game's white ring cannot draw, and the strength back for a LUT drawing NSGo Game's own rim.
func TestNSGoPackRim(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, img image.Image) string {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		return p
	}
	def, err := mediatrimsheet.GenerateRimLUT(mediatrimsheet.RimLUTOptions{Power: mediatrimsheet.DefaultRimPower, Threshold: mediatrimsheet.DefaultRimThreshold, Softness: mediatrimsheet.DefaultRimSoftness})
	if err != nil {
		t.Fatal(err)
	}
	own := image.NewNRGBA(image.Rect(0, 0, 256, 16))
	for x := range 256 {
		u := 1 - (float64(x)+0.5)/256
		r := min(max((u-0.61)/0.08, 0), 1)
		v := uint8(math.Round(authorcrowd.LinearToSRGB(r*r*(3-2*r)) * 255))
		for y := range 16 {
			own.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	for _, c := range []struct {
		name     string
		lut      image.Image
		strength float64
		want     float32
	}{{"default", def.Image, 1, 0.01}, {"default-off", def.Image, 0, 0}, {"own", own, 1, 1}, {"own-half", own, 0.5, 0.5}} {
		got, err := nsgoPackRim(write(c.name+".png", c.lut), c.strength)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(float64(got-c.want)) > 0.011 {
			t.Errorf("%s at strength %g: toon.rim %g, want %g", c.name, c.strength, got, c.want)
		}
	}
}

// TestExportMaterialsNSGoProjectRoot checks the texture paths are from the project root, the nearest directory above the output holding game.yaml.
func TestExportMaterialsNSGoProjectRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "assets", "props")
	rep, err := ExportMaterials(matxTestGLB(t, dir), MaterialExportOptions{Targets: []string{MatExportNSGo}, OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	rm, _ := matxNSGoLoad(t, out, matxAsset(t, rep, "body", MatExportNSGo))
	if !strings.HasPrefix(rm.Texture, "assets/props/textures/") || !strings.HasPrefix(rm.NormalMap.Texture, "assets/props/textures/") {
		t.Errorf("body textures %q, %q are not from the project root", rm.Texture, rm.NormalMap.Texture)
	}
}

// matxHeightGLB writes heights.glb beside a 4x4 albedo.png: one unit quad, 1 m square with UVs over [0, 1], drawn by three nodes with their own materials: wall scaled by 2 with its texture repeated 4 times by KHR_texture_transform, floor as it is, and ink, a toon look; spare draws nothing.
func matxHeightGLB(t *testing.T, dir string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "albedo.png"), matxSolidPNG(t, color.NRGBA{200, 150, 100, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	var bin bytes.Buffer
	for _, part := range []any{
		[]float32{-0.5, -0.5, 0, 0.5, -0.5, 0, 0.5, 0.5, 0, -0.5, 0.5, 0},
		[]float32{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1},
		[]float32{0, 1, 1, 1, 1, 0, 0, 0},
		[]uint16{0, 1, 2, 0, 2, 3},
	} {
		if err := binary.Write(&bin, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}
	prim := func(mat int) map[string]any {
		return map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3, "material": mat}}}
	}
	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0"},
		"extensionsUsed": []string{"KHR_texture_transform"},
		"scene":          0,
		"scenes":         []any{map[string]any{"nodes": []int{0, 1, 2}}},
		"nodes":          []any{map[string]any{"name": "wall", "mesh": 0, "scale": []float64{2, 2, 2}}, map[string]any{"name": "floor", "mesh": 1, "translation": []float64{3, 0, 0}}, map[string]any{"name": "ink", "mesh": 2, "translation": []float64{-3, 0, 0}}},
		"meshes":         []any{prim(0), prim(1), prim(2)},
		"images":         []any{map[string]any{"uri": "albedo.png"}},
		"textures":       []any{map[string]any{"source": 0}},
		"materials": []any{
			map[string]any{"name": "wall", "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "extensions": map[string]any{"KHR_texture_transform": map[string]any{"scale": []float64{4, 4}}}}, "metallicFactor": 0}},
			map[string]any{"name": "floor", "pbrMetallicRoughness": map[string]any{"baseColorTexture": matxRef(0), "metallicFactor": 0}},
			map[string]any{"name": "ink", "extras": map[string]any{scenefbx.ToonExtrasKey: matxNSGoLook}, "pbrMetallicRoughness": map[string]any{"baseColorTexture": matxRef(0), "metallicFactor": 0}},
			map[string]any{"name": "spare", "pbrMetallicRoughness": map[string]any{"metallicFactor": 0}},
		},
		"buffers":     []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 48}, map[string]any{"buffer": 0, "byteOffset": 48, "byteLength": 48}, map[string]any{"buffer": 0, "byteOffset": 96, "byteLength": 32}, map[string]any{"buffer": 0, "byteOffset": 128, "byteLength": 12}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 4, "type": "VEC3", "min": []float32{-0.5, -0.5, 0}, "max": []float32{0.5, 0.5, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 4, "type": "VEC2"},
			map[string]any{"bufferView": 3, "componentType": 5123, "count": 6, "type": "SCALAR"},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	var glb bytes.Buffer
	le := func(v int) { _ = binary.Write(&glb, binary.LittleEndian, uint32(v)) }
	glb.WriteString("glTF")
	le(2)
	le(12 + 8 + len(jb) + 8 + bin.Len())
	le(len(jb))
	glb.WriteString("JSON")
	glb.Write(jb)
	le(bin.Len())
	glb.Write([]byte{'B', 'I', 'N', 0})
	glb.Write(bin.Bytes())
	p := filepath.Join(dir, "heights.glb")
	if err := os.WriteFile(p, glb.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestExportMaterialsNSGoHeight exports height maps with the nsgo target and reads them back with NSGo Game: each lit material's heightMap.scale is the 5 cm depth over the metres one texture repeat spans on the model, and its layer counts one per texel of that depth in the 1024-texel map.
func TestExportMaterialsNSGoHeight(t *testing.T) {
	dir := t.TempDir()
	model := matxHeightGLB(t, dir)
	img := image.NewGray(image.Rect(0, 0, 1024, 16))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	heights := filepath.Join(dir, "bricks height.png")
	if err := os.WriteFile(heights, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rules, err := ParseHeightMap("wall=" + heights + ", Floor=" + heights + ",ink=" + heights + ",spare=" + heights + ",roof*=" + filepath.Join(dir, "missing.png"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportNSGo}, OutDir: out, HeightMap: rules, HeightDepth: 0.05})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name               string
		scale              float64
		minLayers, maxLyrs int
	}{{"wall", 0.05 * 4 / 2, 25, 103}, {"floor", 0.05, 13, 52}} {
		a := matxAsset(t, rep, c.name, MatExportNSGo)
		rm, _ := matxNSGoLoad(t, out, a)
		h := rm.HeightMap
		if h == nil || h.Scale == nil {
			t.Fatalf("%s: heightMap %+v", c.name, h)
		}
		if h.Texture != "textures/height_bricks_height.png" || !slices.Contains(a.Textures, MatExportBinding{Property: "heightMap", File: h.Texture}) {
			t.Errorf("%s: heightMap texture %q, bindings %+v", c.name, h.Texture, a.Textures)
		}
		if math.Abs(float64(*h.Scale)-c.scale) > 1e-6 || h.MinLayers != c.minLayers || h.MaxLayers != c.maxLyrs {
			t.Errorf("%s: heightMap scale %g, layers %d..%d, want %g, %d..%d", c.name, *h.Scale, h.MinLayers, h.MaxLayers, c.scale, c.minLayers, c.maxLyrs)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "textures", "height_bricks_height.png")); err != nil {
		t.Error(err)
	}
	if rm, _ := matxNSGoLoad(t, out, matxAsset(t, rep, "ink", MatExportNSGo)); rm.HeightMap != nil || rm.Shading != "toon" {
		t.Errorf("ink, a toon material NSGo Game draws no height map on, has heightMap %+v", rm.HeightMap)
	}
	if rm, _ := matxNSGoLoad(t, out, matxAsset(t, rep, "spare", MatExportNSGo)); rm.HeightMap == nil || rm.HeightMap.Scale != nil || rm.HeightMap.EffectiveScale() != resource.DefaultHeightScale {
		t.Errorf("spare, which no triangle draws, has heightMap %+v, want NSGo Game's default depth", rm.HeightMap)
	}
	for _, want := range []string{"nsgo: ink: NSGo Game draws no height map on toon shading", "nsgo: spare: no textured triangle draws the material", "height map roof*=" + filepath.Join(dir, "missing.png") + " matches no material"} {
		if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.HasPrefix(n, want) }) {
			t.Errorf("no note %q in %q", want, rep.Notes)
		}
	}

	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportGodot}, OutDir: filepath.Join(dir, "godot"), HeightMap: rules}); err == nil || !strings.Contains(err.Error(), "height maps are written for nsgo") {
		t.Errorf("height maps without the nsgo target: %v", err)
	}
	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportNSGo}, OutDir: filepath.Join(dir, "bad"), HeightMap: []HeightMapRule{{Glob: "wall", File: filepath.Join(dir, "albedo.png")}}, HeightDepth: -1}); err == nil {
		t.Error("a negative height depth exports")
	}
	for _, bad := range []string{"", "wall", "=h.png", "wall=", "[=h.png"} {
		if _, err := ParseHeightMap(bad); err == nil {
			t.Errorf("ParseHeightMap(%q) parses", bad)
		}
	}
}
