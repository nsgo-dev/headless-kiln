package scene

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// mtlxScene is the cube drawn five times with an opaque textured PBR paint, a clear-coated anisotropic lacquer, a sheen velvet, a transmissive glass with a volume and an alpha-masked leaf material.
func mtlxScene() (*scenemodel.Built, map[uint32]string) {
	paint := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.1, W: 1}, Metallic: 0.3, Roughness: 0.6,
		BaseColorTexture: solidTexture("base"), MetallicRoughnessTexture: solidTexture("mr"),
		NormalTexture: solidTexture("normal"), NormalScale: 0.8,
		EmissiveTexture: solidTexture("glow"), Emissive: math3d.Vec3{X: 2, Y: 1, Z: 0.5},
		UVTransform: render3d.UVTransform{Scale: [2]float32{2, 2}, Offset: [2]float32{0.25, 0}},
	}
	lacquer := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.7, W: 1}, Roughness: 0.4,
		Clearcoat: 0.8, ClearcoatRoughness: 0.1, Anisotropy: render3d.AnisotropyFeature{Strength: 0.5, Rotation: 0.25},
	}
	velvet := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.1, Z: 0.2, W: 1}, Roughness: 0.9,
		Sheen: render3d.SheenFeature{Color: [3]float32{0.9, 0.3, 0.5}, Roughness: 0.6}, SheenColorTexture: solidTexture("sheen"),
	}
	glass := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.05, IOR: 1.45,
		Transmission: 1, TransmissionTexture: solidTexture("trans"),
		Volume: scenemodel.MaterialVolume{ThicknessFactor: 0.1, AttenuationDistance: 0.5, AttenuationColor: math3d.Vec3{X: 0.9, Y: 0.6, Z: 0.3}},
	}
	leaves := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.7, BaseColorTexture: solidTexture("leaf"),
		AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.4, DoubleSided: true,
	}
	b := usdCubeScene(paint)
	d := b.Drawables[0]
	for i, m := range []scenemodel.Material{lacquer, velvet, glass, leaves} {
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: usdCubeMesh(), MeshID: uint32(i + 2), Material: m, MaterialID: uint32(i + 2)})
	}
	return b, map[uint32]string{1: "paint", 2: "lacquer", 3: "velvet", 4: "glass", 5: "leaves"}
}

// usdDigest hashes a layer and its files in order.
func usdDigest(layer []byte, files []MeshFile) string {
	h := sha256.New()
	h.Write(layer)
	for _, f := range files {
		h.Write([]byte(f.Name))
		h.Write(f.Data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// mtlxPreviewDigest is usdDigest of mtlxScene's USDA as Kiln wrote it before -usd-material existed.
const mtlxPreviewDigest = "c8679afcf51544e8ef7e02d5bec34255ffb964640966c11370ea26d2549cc9e5"

// TestEncodeUSDAPreviewUnchanged holds the UsdPreviewSurface output byte-identical to the layer written before MaterialX export, with the mode unset and set to preview.
func TestEncodeUSDAPreviewUnchanged(t *testing.T) {
	b, names := mtlxScene()
	for _, opts := range []SolidOptions{{Name: "props", Sidecar: "props", MaterialNames: names}, {Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: USDMaterialPreview, MtlxShader: MtlxStandardSurface}} {
		layer, files, _, err := EncodeUSDA(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := usdDigest(layer, files); got != mtlxPreviewDigest {
			t.Fatalf("preview digest %s, want %s\n%s", got, mtlxPreviewDigest, layer)
		}
	}
}

var (
	usdDefLine  = regexp.MustCompile(`^def (?:\w+ )?"(\w+)"`)
	usdAttrLine = regexp.MustCompile(`^(?:uniform )?([\w\[\]]+) ([\w:]+)(\.connect|\.timeSamples)?(?: = (.*))?$`)
	usdTarget   = regexp.MustCompile(`<([^>]+)>`)
)

// usdPrim is a prim of a parsed layer: its type and attribute declarations, by name, with their type and value.
type usdPrim struct {
	attrs map[string][2]string
	order []string
}

// usdPrims parses the prims and attributes of a layer Kiln writes, one statement per line.
func usdPrims(t *testing.T, layer string) map[string]*usdPrim {
	t.Helper()
	prims := map[string]*usdPrim{"": {attrs: map[string][2]string{}}}
	var stack []string // prim paths, "" for a value block
	pending, path := "", ""
	for _, raw := range strings.Split(layer, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "{":
			stack = append(stack, path)
			path = pending
			prims[path] = &usdPrim{attrs: map[string][2]string{}}
		case line == "}":
			path, stack = stack[len(stack)-1], stack[:len(stack)-1]
		case usdDefLine.MatchString(line):
			pending = path + "/" + usdDefLine.FindStringSubmatch(line)[1]
		case strings.HasSuffix(line, "{"):
			stack = append(stack, path)
		default:
			if m := usdAttrLine.FindStringSubmatch(line); m != nil && len(stack) > 0 {
				p := prims[path]
				if _, ok := p.attrs[m[2]]; !ok {
					p.order = append(p.order, m[2])
				}
				p.attrs[m[2]] = [2]string{m[1], strings.TrimSuffix(m[4], " (")}
				if m[3] == ".connect" {
					p.attrs[m[2]] = [2]string{m[1], "connect " + m[4]}
				}
			}
		}
	}
	if len(stack) != 0 {
		t.Fatalf("layer leaves %d blocks open", len(stack))
	}
	return prims
}

// checkUSDMaterialX checks every connection of the layer reaches an attribute the layer declares, of its type for MaterialX networks, every MaterialX shader names a known definition with inputs of its declared types, and returns the prims.
func checkUSDMaterialX(t *testing.T, layer string) map[string]*usdPrim {
	t.Helper()
	prims := usdPrims(t, layer)
	for path, p := range prims {
		for name, a := range p.attrs {
			if v, ok := strings.CutPrefix(a[1], "connect "); ok {
				target := usdTarget.FindStringSubmatch(v)[1]
				prim, attr, _ := strings.Cut(target, ".")
				if tp, ok := prims[prim]; !ok || tp.attrs[attr] == [2]string{} {
					t.Fatalf("%s.%s connects to %s, which the layer does not declare", path, name, target)
				}
				// UsdPreviewSurface reads its textures' float3 outputs as colours, so only MaterialX connections must match in type.
				if tp := prims[prim].attrs[attr]; tp[0] != a[0] && strings.Contains(target, "/Mtlx") {
					t.Fatalf("%s.%s (%s) connects to %s of type %s", path, name, a[0], target, tp[0])
				}
			}
		}
		id := strings.Trim(p.attrs["info:id"][1], `"`)
		if !strings.HasPrefix(id, "ND_") {
			continue
		}
		def, ok := mtlxDefs[id]
		if !ok {
			t.Fatalf("%s names unknown definition %s", path, id)
		}
		for name, a := range p.attrs {
			if in, ok := strings.CutPrefix(name, "inputs:"); ok {
				if typ := mtlxPortType(id, in); typ == "" || mtlxUSDType(typ) != a[0] {
					t.Fatalf("%s: %s %s is not an input of %s (%s)", path, a[0], name, id, typ)
				}
			}
		}
		if out := p.attrs["outputs:out"]; out[0] != mtlxUSDType(def.out) {
			t.Fatalf("%s: output %v, want %s", path, out, mtlxUSDType(def.out))
		}
	}
	return prims
}

// stripMtlx removes the MaterialX prims and outputs from a layer.
func stripMtlx(layer string) string {
	lines := strings.Split(layer, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "token outputs:mtlx:surface") {
			continue
		}
		if line == `def Shader "MtlxSurface"` || line == `def NodeGraph "MtlxGraph"` {
			out = out[:len(out)-1] // the blank line before the prim
			depth := 0
			for i++; i < len(lines); i++ {
				switch strings.TrimSpace(lines[i]) {
				case "{":
					depth++
				case "}":
					depth--
				}
				if depth == 0 {
					break
				}
			}
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

func usdValue(t *testing.T, prims map[string]*usdPrim, path, attr string) string {
	t.Helper()
	p, ok := prims[path]
	if !ok {
		t.Fatalf("no prim %s", path)
	}
	a, ok := p.attrs[attr]
	if !ok {
		t.Fatalf("%s declares no %s (has %v)", path, attr, p.order)
	}
	return a[1]
}

func TestEncodeUSDAMaterialX(t *testing.T) {
	b, names := mtlxScene()
	base := SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names}
	preview, previewFiles, _, err := EncodeUSDA(b, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, shader := range MtlxShaders {
		for _, mode := range []string{USDMaterialMaterialX, USDMaterialBoth} {
			opts := base
			opts.USDMaterial, opts.MtlxShader = mode, shader
			data, files, _, err := EncodeUSDA(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			layer := string(data)
			prims := checkUSDMaterialX(t, layer)
			mat := func(name string) string { return "/props/Materials/" + name }
			for _, name := range []string{"paint", "lacquer", "velvet", "glass", "leaves"} {
				if got := usdValue(t, prims, mat(name), "outputs:mtlx:surface"); got != "connect <"+mat(name)+"/MtlxSurface.outputs:out>" {
					t.Fatalf("%s %s: mtlx surface %s", shader, name, got)
				}
				_, hasPreview := prims[mat(name)].attrs["outputs:surface"]
				if hasPreview != (mode == USDMaterialBoth) {
					t.Fatalf("%s %s %s: preview surface %v", mode, shader, name, hasPreview)
				}
				if got := usdValue(t, prims, mat(name)+"/MtlxSurface", "info:id"); got != `"`+MtlxShaderDef(shader)+`"` {
					t.Fatalf("%s: shader %s", name, got)
				}
			}
			if mode == USDMaterialBoth {
				if stripMtlx(layer) != string(preview) {
					t.Fatalf("%s: the preview networks of -usd-material both differ from preview alone", shader)
				}
				byName := map[string][]byte{}
				for _, f := range files {
					byName[f.Name] = f.Data
				}
				for _, f := range previewFiles {
					if !bytes.Equal(byName[f.Name], f.Data) {
						t.Fatalf("%s: the preview map %s is not written as it is alone", shader, f.Name)
					}
				}
			} else if strings.Contains(layer, "UsdPreviewSurface") {
				t.Fatalf("%s: -usd-material materialx writes a preview surface", shader)
			}
			if shader != MtlxOpenPBR {
				continue
			}
			surf := func(name, input string) string { return usdValue(t, prims, mat(name)+"/MtlxSurface", "inputs:"+input) }
			graph := func(name, node, attr string) string { return usdValue(t, prims, mat(name)+"/MtlxGraph/"+node, attr) }
			for _, c := range []struct{ got, want string }{
				{surf("paint", "base_color"), "connect <" + mat("paint") + "/MtlxGraph.outputs:base_color>"},
				{surf("paint", "geometry_normal"), "connect <" + mat("paint") + "/MtlxGraph.outputs:geometry_normal>"},
				{surf("paint", "emission_luminance"), "2"},
				{graph("paint", "base_image", "inputs:file"), "@props_paint_baseColor.png@"},
				{graph("paint", "normal_image", "inputs:file"), "@props_paint_normal.png@"},
				{graph("paint", "normal_map", "inputs:scale"), "0.8"},
				{graph("paint", "place2d", "inputs:scale"), "(0.5, 0.5)"},
				{graph("paint", "place2d", "inputs:offset"), "(-0.25, 1)"},
				{graph("paint", "metallic_roughness_b", "inputs:index"), "2"},
				{surf("lacquer", "coat_weight"), "0.8"},
				{surf("lacquer", "coat_roughness"), "0.1"},
				{surf("lacquer", "coat_ior"), "1.5"},
				{surf("lacquer", "specular_roughness_anisotropy"), "0.5"},
				{surf("velvet", "fuzz_weight"), "1"},
				{graph("velvet", "fuzz_color_mul", "inputs:in2"), "(0.9, 0.3, 0.5)"},
				{surf("velvet", "fuzz_roughness"), "0.6"},
				{surf("glass", "transmission_weight"), "connect <" + mat("glass") + "/MtlxGraph.outputs:transmission_weight>"},
				{surf("glass", "specular_ior"), "1.45"},
				{surf("glass", "transmission_color"), "(0.9, 0.6, 0.3)"},
				{surf("glass", "transmission_depth"), "0.5"},
				{graph("leaves", "opacity_mask", "inputs:value2"), "0.4"},
				{surf("leaves", "geometry_opacity"), "connect <" + mat("leaves") + "/MtlxGraph.outputs:geometry_opacity>"},
			} {
				if c.got != c.want {
					t.Fatalf("%s: got %s, want %s\n%s", mode, c.got, c.want, layer)
				}
			}
			for node, cs := range map[string]string{"base_image": "srgb_texture", "glow_image": "", "emissive_image": "srgb_texture", "normal_image": "lin_rec709", "metallic_roughness_image": "lin_rec709"} {
				if cs == "" {
					continue
				}
				head := `def Shader "` + node + `"`
				i := strings.Index(layer, head)
				if i < 0 || !strings.Contains(layer[i:i+strings.Index(layer[i:], "}")], `colorSpace = "`+cs+`"`) {
					t.Fatalf("%s: %s is not read as %s", mode, node, cs)
				}
			}
		}
	}
}

func TestEncodeUSDAMaterialXDeterministic(t *testing.T) {
	b, names := mtlxScene()
	opts := SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: USDMaterialBoth}
	first, files, _, err := EncodeUSDA(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, files2, _, err := EncodeUSDA(b, opts)
		if err != nil || usdDigest(again, files2) != usdDigest(first, files) {
			t.Fatalf("export differs between runs (err %v)", err)
		}
	}
	pkg1, _, err1 := EncodeUSDZ(b, opts)
	pkg2, _, err2 := EncodeUSDZ(b, opts)
	if err1 != nil || err2 != nil || !bytes.Equal(pkg1, pkg2) {
		t.Fatalf("USDZ differs between runs (%v, %v)", err1, err2)
	}
}

func TestEncodeUSDARejectsUnknownMaterialModes(t *testing.T) {
	b, _ := mtlxScene()
	for _, opts := range []SolidOptions{{USDMaterial: "mdl"}, {USDMaterial: USDMaterialBoth, MtlxShader: "autodesk"}} {
		if _, _, _, err := EncodeUSDA(b, opts); err == nil {
			t.Fatalf("%+v: no error", opts)
		}
	}
}

// mtlxTestMaterials covers every layer the writer maps.
func mtlxTestMaterials() []MtlxMaterial {
	tex := func(name string) *MtlxTexture { return &MtlxTexture{File: "textures/" + name + ".png"} }
	return []MtlxMaterial{
		{Name: "body", BaseColor: [3]float64{1, 1, 1}, Alpha: 1, BaseColorTex: &MtlxTexture{File: "textures/albedo.png", Scale: [2]float64{2, 3}, Offset: [2]float64{0.5, 0.25}, WrapU: "clamp"},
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
func mtlxDoc(t *testing.T, data []byte) map[string]*mtlxElem {
	t.Helper()
	var root mtlxElem
	if err := xml.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	out := map[string]*mtlxElem{}
	for i := range root.Kids {
		k := &root.Kids[i]
		name, _ := k.attr("name")
		out[name] = k
		for j := range k.Kids {
			if n := &k.Kids[j]; n.XMLName.Local != "input" {
				child, _ := n.attr("name")
				out[name+"/"+child] = n
			}
		}
	}
	return out
}

// mtlxInput is the attributes of input name of element e, joined as attr=value in document order.
func mtlxInput(t *testing.T, e *mtlxElem, name string) string {
	t.Helper()
	if e == nil {
		t.Fatalf("no element for input %s", name)
	}
	for _, in := range e.Kids {
		if n, _ := in.attr("name"); n == name {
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
	if err := ValidateMaterialX(data); err != nil {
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

	std, err := EncodeMaterialX(mtlxTestMaterials(), MtlxStandardSurface)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateMaterialX(std); err != nil {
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
		if err := ValidateMaterialX([]byte(broken)); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}
}

// TestMtlxDefsMatchLibrary compares mtlxDefs with the MaterialX data libraries in $MATERIALX_LIBRARIES (the libraries directory of a MaterialX 1.39 install), when it is set.
func TestMtlxDefsMatchLibrary(t *testing.T) {
	dir := os.Getenv("MATERIALX_LIBRARIES")
	if dir == "" {
		t.Skip("MATERIALX_LIBRARIES is not set")
	}
	lib := map[string]mtlxElem{}
	for _, f := range []string{"stdlib/stdlib_defs.mtlx", "pbrlib/pbrlib_defs.mtlx", "bxdf/open_pbr_surface.mtlx", "bxdf/standard_surface.mtlx"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		var root mtlxElem
		if err := xml.Unmarshal(data, &root); err != nil {
			t.Fatal(err)
		}
		for _, k := range root.Kids {
			if k.XMLName.Local == "nodedef" {
				name, _ := k.attr("name")
				lib[name] = k
			}
		}
	}
	for name, def := range mtlxDefs {
		nd, ok := lib[name]
		if !ok {
			t.Errorf("%s is not in the library", name)
			continue
		}
		if node, _ := nd.attr("node"); node != def.node {
			t.Errorf("%s: node %s, want %s", name, node, def.node)
		}
		// A definition that inherits another takes its ports, overriding those it declares again.
		var ins []mtlxPort
		var out string
		chain := []mtlxElem{nd}
		for parent, ok := nd.attr("inherit"); ok; {
			p := lib[parent]
			chain = append([]mtlxElem{p}, chain...)
			parent, ok = p.attr("inherit")
		}
		for _, d := range chain {
			for _, p := range d.Kids {
				pn, _ := p.attr("name")
				pt, _ := p.attr("type")
				switch p.XMLName.Local {
				case "input":
					if i := slices.IndexFunc(ins, func(q mtlxPort) bool { return q.name == pn }); i >= 0 {
						ins[i].typ = pt
					} else {
						ins = append(ins, mtlxPort{pn, pt})
					}
				case "output":
					out = pt
				}
			}
		}
		if out != def.out || !slices.Equal(ins, def.ins) {
			t.Errorf("%s: library declares %v -> %s, mtlxDefs %v -> %s", name, ins, out, def.ins, def.out)
		}
	}
}

// TestUSDCheckerAcceptsMaterialX runs OpenUSD's usdchecker, where it is installed, over a layer and package with both material networks.
func TestUSDCheckerAcceptsMaterialX(t *testing.T) {
	checker, err := exec.LookPath("usdchecker")
	if err != nil {
		t.Skip("usdchecker is not installed")
	}
	b, names := mtlxScene()
	opts := SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: USDMaterialBoth}
	dir := t.TempDir()
	layer, files, _, err := EncodeUSDA(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	pkg, _, err := EncodeUSDZ(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, MeshFile{Name: "props.usda", Data: layer}, MeshFile{Name: "props.usdz", Data: pkg}) {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"props.usda", "props.usdz"} {
		if out, err := exec.Command(checker, filepath.Join(dir, name)).CombinedOutput(); err != nil {
			// A usdchecker built without MaterialX has no ND_* shader definitions to resolve, which says nothing about the layer.
			if bytes.Contains(out, []byte("not found in sdrRegistry")) {
				t.Skipf("usdchecker %s has no MaterialX node definitions:\n%s", checker, out)
			}
			t.Fatalf("usdchecker %s: %v\n%s", name, err, out)
		}
	}
}
