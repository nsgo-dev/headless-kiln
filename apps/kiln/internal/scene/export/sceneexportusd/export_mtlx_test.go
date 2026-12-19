package sceneexportusd

import (
	"bytes"
	"encoding/xml"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
)

// mtlxTestMaterials covers every layer the writer maps.
func mtlxTestMaterials() []sceneexportmtlx.MtlxMaterial {
	tex := func(name string) *sceneexportmtlx.MtlxTexture {
		return &sceneexportmtlx.MtlxTexture{File: "textures/" + name + ".png"}
	}
	return []sceneexportmtlx.MtlxMaterial{
		{Name: "body", BaseColor: [3]float64{1, 1, 1}, Alpha: 1, BaseColorTex: &sceneexportmtlx.MtlxTexture{File: "textures/albedo.png", Scale: [2]float64{2, 3}, Offset: [2]float64{0.5, 0.25}, WrapU: "clamp"},
			Metallic: 1, Roughness: 1, MetallicRoughnessTex: tex("orm"), NormalTex: tex("normal"), NormalScale: 0.8,
			Emissive: [3]float64{4, 2, 1}, EmissiveTex: tex("glow"), AlphaMode: "opaque",
			Specular: true, SpecularWeight: 0.5, SpecularColor: [3]float64{1, 0.9, 0.8}, SpecularColorTex: tex("spec")},
		{Name: "coat", BaseColor: [3]float64{0.8, 0.1, 0.1}, Alpha: 1, Metallic: 0.2, Roughness: 0.4, AlphaMode: "opaque",
			Coat: 0.8, CoatRoughness: 0.5, CoatTex: tex("coat"), CoatRoughnessTex: tex("coat"), CoatNormalTex: tex("coat_normal"), CoatNormalScale: 1, Anisotropy: 0.3},
		{Name: "velvet", BaseColor: [3]float64{0.3, 0.1, 0.2}, Alpha: 1, Roughness: 0.9, AlphaMode: "opaque",
			SheenColor: [3]float64{0.9, 0.3, 0.5}, SheenRoughness: 0.6, SheenRoughnessTex: tex("sheen")},
		{Name: "glass", BaseColor: [3]float64{1, 1, 1}, Alpha: 1, Roughness: 0.05, AlphaMode: "opaque", IOR: 1.45,
			Transmission: 1, TransmissionTex: tex("trans"), Thickness: 0.1, AttenuationDistance: 0.5, AttenuationColor: [3]float64{0.9, 0.6, 0.3}},
		{Name: "film", BaseColor: [3]float64{0.2, 0.8, 0.2}, Alpha: 1, Roughness: 0.1, AlphaMode: "opaque", Transmission: 0.7, AttenuationDistance: math.Inf(1)},
		{Name: "leaves", BaseColor: [3]float64{1, 1, 1}, Alpha: 1, Roughness: 0.7, BaseColorTex: tex("leaf"), AlphaMode: "mask", AlphaCutoff: 0.4},
		{Name: "veil", BaseColor: [3]float64{1, 1, 1}, Alpha: 0.3, Roughness: 0.5, AlphaMode: "blend"},
		{Name: "flat", BaseColor: [3]float64{1, 1, 1}, Alpha: 1, BaseColorTex: tex("albedo"), AlphaMode: "blend", Unlit: true},
	}
}

// mtlxDoc is a parsed MaterialX document: its elements by name, nodes inside node graphs prefixed with the graph name and a slash.
func mtlxDoc(t *testing.T, data []byte) map[string]*sceneexportmtlx.MtlxElem {
	t.Helper()
	var root sceneexportmtlx.MtlxElem
	if err := xml.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	out := map[string]*sceneexportmtlx.MtlxElem{}
	for i := range root.Kids {
		k := &root.Kids[i]
		name, _ := k.Attr("name")
		out[name] = k
		for j := range k.Kids {
			if n := &k.Kids[j]; n.XMLName.Local != "input" {
				child, _ := n.Attr("name")
				out[name+"/"+child] = n
			}
		}
	}
	return out
}

// mtlxInput is the attributes of input name of element e, joined as attr=value in document order.
func mtlxInput(t *testing.T, e *sceneexportmtlx.MtlxElem, name string) string {
	t.Helper()
	if e == nil {
		t.Fatalf("no element for input %s", name)
	}
	for _, in := range e.Kids {
		if n, _ := in.Attr("name"); n == name {
			var parts []string
			for _, a := range in.Attrs {
				if a.Name.Local != "name" && a.Name.Local != "type" {
					parts = append(parts, a.Name.Local+"="+a.Value)
				}
			}
			return strings.Join(parts, " ")
		}
	}
	return ""
}

func TestEncodeMaterialX(t *testing.T) {
	data, err := EncodeMaterialX(mtlxTestMaterials(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneexportmtlx.ValidateMaterialX(data); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	doc := mtlxDoc(t, data)
	for _, c := range []struct{ elem, input, want string }{
		{"body", "surfaceshader", "nodename=SR_body"},
		{"SR_body", "base_color", "nodegraph=NG_body output=base_color"},
		{"SR_body", "base_metalness", "nodegraph=NG_body output=base_metalness"},
		{"SR_body", "specular_roughness", "nodegraph=NG_body output=specular_roughness"},
		{"SR_body", "specular_weight", "value=0.5"},
		{"SR_body", "specular_color", "nodegraph=NG_body output=specular_color"},
		{"SR_body", "emission_luminance", "value=4"},
		{"SR_body", "specular_ior", "value=1.5"},
		{"NG_body/base_image", "file", "value=textures/albedo.png colorspace=srgb_texture"},
		{"NG_body/base_image", "uaddressmode", "value=clamp"},
		{"NG_body/place2d", "scale", "value=0.5, 0.33333334"},
		{"NG_body/place2d", "offset", "value=-0.5, 2.25"},
		{"NG_body/metallic_roughness_image", "file", "value=textures/orm.png colorspace=lin_rec709"},
		{"NG_body/metallic_roughness_b", "index", "value=2"},
		{"NG_body/metallic_roughness_g", "index", "value=1"},
		{"NG_body/normal_image", "file", "value=textures/normal.png colorspace=lin_rec709"},
		{"NG_body/normal_map", "scale", "value=0.8"},
		{"NG_body/emissive_image", "file", "value=textures/glow.png colorspace=srgb_texture"},
		{"NG_body/emission_color_mul", "in2", "value=1, 0.5, 0.25"},
		{"NG_body/specular_color_image", "file", "value=textures/spec.png colorspace=srgb_texture"},
		{"SR_coat", "coat_weight", "nodegraph=NG_coat output=coat_weight"},
		{"SR_coat", "coat_roughness", "nodegraph=NG_coat output=coat_roughness"},
		{"SR_coat", "geometry_coat_normal", "nodegraph=NG_coat output=geometry_coat_normal"},
		{"SR_coat", "coat_ior", "value=1.5"},
		{"SR_coat", "specular_roughness_anisotropy", "value=0.3"},
		{"NG_coat/coat_image", "file", "value=textures/coat.png colorspace=lin_rec709"},
		{"NG_coat/coat_roughness_mul", "in1", "nodename=coat_roughness_g"},
		{"SR_velvet", "fuzz_weight", "value=1"},
		{"SR_velvet", "fuzz_color", "value=0.9, 0.3, 0.5"},
		{"SR_velvet", "fuzz_roughness", "nodegraph=NG_velvet output=fuzz_roughness"},
		{"NG_velvet/sheen_roughness_a", "index", "value=3"},
		{"SR_glass", "transmission_weight", "nodegraph=NG_glass output=transmission_weight"},
		{"SR_glass", "transmission_color", "value=0.9, 0.6, 0.3"},
		{"SR_glass", "transmission_depth", "value=0.5"},
		{"SR_glass", "specular_ior", "value=1.45"},
		{"SR_glass", "geometry_thin_walled", ""},
		{"SR_film", "geometry_thin_walled", "value=true"},
		{"SR_film", "transmission_color", "value=0.2, 0.8, 0.2"},
		{"SR_film", "transmission_depth", ""},
		{"SR_leaves", "geometry_opacity", "nodegraph=NG_leaves output=geometry_opacity"},
		{"NG_leaves/opacity_mask", "value1", "nodename=base_alpha"},
		{"NG_leaves/opacity_mask", "value2", "value=0.4"},
		{"NG_leaves/opacity_mask", "in1", "value=1"},
		{"NG_leaves/opacity_mask", "in2", "value=0"},
		{"NG_leaves/base_alpha", "index", "value=3"},
		{"SR_veil", "geometry_opacity", "value=0.3"},
		{"SR_flat", "base_weight", "value=0"},
		{"SR_flat", "specular_weight", "value=0"},
		{"SR_flat", "emission_color", "nodegraph=NG_flat output=emission_color"},
		{"SR_flat", "emission_luminance", "value=1"},
		{"SR_flat", "geometry_opacity", "nodegraph=NG_flat output=geometry_opacity"},
	} {
		if got := mtlxInput(t, doc[c.elem], c.input); got != c.want {
			t.Errorf("%s.%s = %q, want %q", c.elem, c.input, got, c.want)
		}
	}
	for name, cat := range map[string]string{"SR_body": "open_pbr_surface", "body": "surfacematerial", "NG_body/normal_map": "normalmap", "NG_body/place2d": "place2d", "NG_leaves/opacity_mask": "ifgreatereq"} {
		if got := doc[name].XMLName.Local; got != cat {
			t.Errorf("%s is <%s>, want <%s>", name, got, cat)
		}
	}
	if _, ok := doc["NG_veil"]; ok {
		t.Error("a material without maps has a node graph")
	}

	std, err := EncodeMaterialX(mtlxTestMaterials(), sceneexportmtlx.MtlxStandardSurface)
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneexportmtlx.ValidateMaterialX(std); err != nil {
		t.Fatalf("%v\n%s", err, std)
	}
	sdoc := mtlxDoc(t, std)
	for _, c := range []struct{ elem, input, want string }{
		{"SR_coat", "coat", "nodegraph=NG_coat output=coat"},
		{"SR_coat", "coat_normal", "nodegraph=NG_coat output=coat_normal"},
		{"SR_velvet", "sheen", "value=1"},
		{"SR_glass", "transmission", "nodegraph=NG_glass output=transmission"},
		{"SR_glass", "specular_IOR", "value=1.45"},
		{"SR_veil", "opacity", "value=0.3, 0.3, 0.3"},
		{"SR_leaves", "opacity", "nodegraph=NG_leaves output=opacity"},
		{"NG_leaves/opacity_color", "in", "nodename=opacity_mask"},
		{"SR_body", "emission", "value=4"},
	} {
		if got := mtlxInput(t, sdoc[c.elem], c.input); got != c.want {
			t.Errorf("standard_surface %s.%s = %q, want %q", c.elem, c.input, got, c.want)
		}
	}
	if got := sdoc["SR_body"].XMLName.Local; got != "standard_surface" {
		t.Errorf("SR_body is <%s>", got)
	}
	if again, _ := EncodeMaterialX(mtlxTestMaterials(), ""); !bytes.Equal(again, data) {
		t.Error("a second encoding differs")
	}
	if _, err := EncodeMaterialX(nil, "mdl"); err == nil {
		t.Error("an unknown shader encodes")
	}
}

func TestValidateMaterialXRejectsBrokenDocuments(t *testing.T) {
	data, err := EncodeMaterialX(mtlxTestMaterials()[:1], "")
	if err != nil {
		t.Fatal(err)
	}
	good := string(data)
	for _, c := range []struct{ name, from, to string }{
		{"unknown nodedef", `nodedef="ND_normalmap_float"`, `nodedef="ND_normalmap"`},
		{"mistyped input", `<input name="scale" type="float" value="0.8" />`, `<input name="scale" type="vector2" value="0.8" />`},
		{"unknown input", `<input name="scale" type="float" value="0.8" />`, `<input name="strength" type="float" value="0.8" />`},
		{"dangling connection", `nodename="normal_image"`, `nodename="missing"`},
		{"type mismatch", `<input name="in" type="vector3" nodename="normal_image" />`, `<input name="in" type="vector3" nodename="base_image" />`},
		{"bad value", `value="1.5" />`, `value="1.5, 2" />`},
		{"bad colorspace", `colorspace="srgb_texture"`, `colorspace="sRGB"`},
		{"missing graph output", `output="geometry_normal"`, `output="normal"`},
		{"version", `version="1.39"`, `version="1.38"`},
	} {
		broken := strings.Replace(good, c.from, c.to, 1)
		if broken == good {
			t.Fatalf("%s: %q is not in the document", c.name, c.from)
		}
		if err := sceneexportmtlx.ValidateMaterialX([]byte(broken)); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}
}
