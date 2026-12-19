package authornormal

import (
	"bytes"
	"encoding/xml"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mtlxTestGLB writes a GLB with paint (opaque PBR with a placed, clamped base color map, ORM, normal and emissive maps and emissive strength), lacquer (clear coat with mask, roughness and normal maps), velvet (sheen), glass (transmission with IOR, volume and specular) and leaves (alpha-masked).
func mtlxTestGLB(t *testing.T, dir string) string {
	t.Helper()
	ref := matxRef
	return matxPackGLB(t, dir, "lobes.glb", []matxImage{
		{"albedo", color.NRGBA{200, 150, 100, 255}},
		{"normal", color.NRGBA{128, 128, 255, 255}},
		{"orm", color.NRGBA{200, 100, 50, 255}},
		{"glow", color.NRGBA{255, 255, 255, 255}},
		{"leaf", color.NRGBA{40, 160, 40, 128}},
		{"coat", color.NRGBA{180, 60, 0, 255}},
		{"sheen", color.NRGBA{0, 0, 0, 200}},
		{"trans", color.NRGBA{230, 0, 0, 255}},
	}, map[string]any{
		"extensionsUsed": []string{"KHR_materials_clearcoat", "KHR_materials_sheen", "KHR_materials_transmission", "KHR_materials_volume", "KHR_materials_ior", "KHR_materials_specular", "KHR_materials_emissive_strength", "KHR_texture_transform"},
		"samplers":       []any{map[string]any{"wrapS": 33071, "wrapT": 33648}},
		"textures": []any{
			map[string]any{"source": 0, "sampler": 0}, map[string]any{"source": 1}, map[string]any{"source": 2}, map[string]any{"source": 3},
			map[string]any{"source": 4}, map[string]any{"source": 5}, map[string]any{"source": 6}, map[string]any{"source": 7},
		},
		"materials": []any{
			map[string]any{"name": "paint",
				"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "extensions": map[string]any{"KHR_texture_transform": map[string]any{"offset": []float64{0.5, 0.25}, "scale": []float64{2, 3}}}}, "metallicRoughnessTexture": ref(2)},
				"normalTexture":        map[string]any{"index": 1, "scale": 0.8}, "occlusionTexture": ref(2), "emissiveTexture": ref(3), "emissiveFactor": []float64{1, 0.5, 0.25},
				"extensions": map[string]any{"KHR_materials_emissive_strength": map[string]any{"emissiveStrength": 4}}},
			map[string]any{"name": "lacquer", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.1, 0.2, 0.7, 1}, "metallicFactor": 0, "roughnessFactor": 0.4},
				"extensions": map[string]any{"KHR_materials_clearcoat": map[string]any{"clearcoatFactor": 0.8, "clearcoatTexture": ref(5), "clearcoatRoughnessFactor": 0.5, "clearcoatRoughnessTexture": ref(5), "clearcoatNormalTexture": map[string]any{"index": 1, "scale": 0.7}}}},
			map[string]any{"name": "velvet", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.5, 0.1, 0.2, 1}, "metallicFactor": 0, "roughnessFactor": 0.9},
				"extensions": map[string]any{"KHR_materials_sheen": map[string]any{"sheenColorFactor": []float64{0.9, 0.3, 0.5}, "sheenRoughnessFactor": 0.6, "sheenRoughnessTexture": ref(6)}}},
			map[string]any{"name": "glass", "pbrMetallicRoughness": map[string]any{"metallicFactor": 0, "roughnessFactor": 0.05},
				"extensions": map[string]any{
					"KHR_materials_transmission": map[string]any{"transmissionFactor": 1, "transmissionTexture": ref(7)},
					"KHR_materials_ior":          map[string]any{"ior": 1.45},
					"KHR_materials_volume":       map[string]any{"thicknessFactor": 0.1, "attenuationDistance": 0.5, "attenuationColor": []float64{0.9, 0.6, 0.3}},
					"KHR_materials_specular":     map[string]any{"specularFactor": 0.5, "specularColorFactor": []float64{1, 0.9, 0.8}},
				}},
			map[string]any{"name": "leaves", "alphaMode": "MASK", "alphaCutoff": 0.4, "doubleSided": true, "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(4), "metallicFactor": 0, "roughnessFactor": 0.7}},
		},
	})
}

// mtlxXML is an element of a MaterialX document.
type mtlxXML struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Kids    []mtlxXML  `xml:",any"`
}

func (e mtlxXML) attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// mtlxRead parses a MaterialX file into its elements by name, the nodes of a node graph as graph/node.
func mtlxRead(t *testing.T, path string) map[string]mtlxXML {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneexportmtlx.ValidateMaterialX(data); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	var root mtlxXML
	if err := xml.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	out := map[string]mtlxXML{}
	for _, k := range root.Kids {
		out[k.attr("name")] = k
		for _, n := range k.Kids {
			if n.XMLName.Local != "input" {
				out[k.attr("name")+"/"+n.attr("name")] = n
			}
		}
	}
	return out
}

// mtlxIn is input name of e as "attr=value" pairs after its name and type.
func mtlxIn(e mtlxXML, name string) string {
	for _, in := range e.Kids {
		if in.attr("name") == name {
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

func TestExportMaterialsMtlx(t *testing.T) {
	dir := t.TempDir()
	model := mtlxTestGLB(t, dir)
	out := filepath.Join(dir, "out")
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportMtlx}, OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Materials) != 5 {
		t.Fatalf("%d materials", len(rep.Materials))
	}
	docs := map[string]map[string]mtlxXML{}
	for _, m := range rep.Materials {
		a := matxAsset(t, rep, m.Name, MatExportMtlx)
		if a.File != "mtlx/"+m.Name+".mtlx" || a.Shader != "ND_open_pbr_surface_surfaceshader" {
			t.Fatalf("%s: asset %+v", m.Name, a)
		}
		path := filepath.Join(out, a.File)
		docs[m.Name] = mtlxRead(t, path)
		for _, b := range a.Textures {
			if _, err := os.Stat(filepath.Join(out, b.File)); err != nil {
				t.Errorf("%s: %s: %v", m.Name, b.Property, err)
			}
		}
		// Every image a document names resolves from the document's directory.
		for name, e := range docs[m.Name] {
			if e.XMLName.Local != "image" {
				continue
			}
			file := strings.TrimPrefix(strings.Fields(mtlxIn(e, "file"))[0], "value=")
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(file))); err != nil {
				t.Errorf("%s %s: %v", m.Name, name, err)
			}
		}
	}
	in := func(material, elem, input string) string { return mtlxIn(docs[material][elem], input) }
	file := func(material, node string) string {
		f := in(material, "NG_"+material+"/"+node, "file")
		if !strings.HasPrefix(f, "value=../textures/") {
			t.Errorf("%s %s reads %s, not an image in textures/", material, node, f)
		}
		return f[strings.LastIndex(f, " ")+1:]
	}
	for _, c := range []struct{ got, want string }{
		{file("paint", "base_image"), "colorspace=srgb_texture"},
		{file("paint", "emissive_image"), "colorspace=srgb_texture"},
		{file("paint", "normal_image"), "colorspace=lin_rec709"},
		{file("paint", "metallic_roughness_image"), "colorspace=lin_rec709"},
		{in("paint", "NG_paint/base_image", "uaddressmode"), "value=clamp"},
		{in("paint", "NG_paint/base_image", "vaddressmode"), "value=mirror"},
		{in("paint", "NG_paint/base_image", "texcoord"), "nodename=place2d"},
		{in("paint", "NG_paint/place2d", "scale"), "value=0.5, 0.33333334"},
		{in("paint", "NG_paint/place2d", "offset"), "value=-0.5, 2.25"},
		{in("paint", "NG_paint/normal_map", "scale"), "value=0.8"},
		{in("paint", "NG_paint/emission_color_mul", "in2"), "value=1, 0.5, 0.25"},
		{in("paint", "SR_paint", "emission_luminance"), "value=4"},
		{in("paint", "SR_paint", "base_metalness"), "nodegraph=NG_paint output=base_metalness"},
		{in("paint", "SR_paint", "geometry_normal"), "nodegraph=NG_paint output=geometry_normal"},
		{in("lacquer", "SR_lacquer", "coat_weight"), "nodegraph=NG_lacquer output=coat_weight"},
		{in("lacquer", "SR_lacquer", "coat_ior"), "value=1.5"},
		{in("lacquer", "SR_lacquer", "geometry_coat_normal"), "nodegraph=NG_lacquer output=geometry_coat_normal"},
		{in("lacquer", "NG_lacquer/coat_normal_map", "scale"), "value=0.7"},
		{in("lacquer", "NG_lacquer/coat_roughness_mul", "in2"), "value=0.5"},
		{in("velvet", "SR_velvet", "fuzz_weight"), "value=1"},
		{in("velvet", "SR_velvet", "fuzz_color"), "value=0.9, 0.3, 0.5"},
		{in("velvet", "NG_velvet/sheen_roughness_a", "index"), "value=3"},
		{in("velvet", "NG_velvet/fuzz_roughness_mul", "in2"), "value=0.6"},
		{in("glass", "SR_glass", "transmission_weight"), "nodegraph=NG_glass output=transmission_weight"},
		{in("glass", "SR_glass", "specular_ior"), "value=1.45"},
		{in("glass", "SR_glass", "transmission_color"), "value=0.9, 0.6, 0.3"},
		{in("glass", "SR_glass", "transmission_depth"), "value=0.5"},
		{in("glass", "SR_glass", "geometry_thin_walled"), ""},
		{in("glass", "SR_glass", "specular_weight"), "value=0.5"},
		{in("glass", "SR_glass", "specular_color"), "value=1, 0.9, 0.8"},
		{in("leaves", "SR_leaves", "geometry_opacity"), "nodegraph=NG_leaves output=geometry_opacity"},
		{in("leaves", "NG_leaves/opacity_mask", "value2"), "value=0.4"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if !slices.ContainsFunc(rep.Notes, func(n string) bool {
		return strings.Contains(n, "paint: MaterialX surface shaders have no ambient occlusion")
	}) {
		t.Errorf("no occlusion note in %v", rep.Notes)
	}
	if slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, "KHR_texture_transform is not applied") }) {
		t.Errorf("an mtlx-only export notes unapplied texture transforms: %v", rep.Notes)
	}

	again := filepath.Join(dir, "again")
	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportMtlx}, OutDir: again}); err != nil {
		t.Fatal(err)
	}
	for _, m := range rep.Materials {
		a, _ := os.ReadFile(filepath.Join(out, "mtlx", m.Name+".mtlx"))
		b, _ := os.ReadFile(filepath.Join(again, "mtlx", m.Name+".mtlx"))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", m.Name)
		}
	}

	std := filepath.Join(dir, "std")
	srep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportMtlx}, OutDir: std, MtlxShader: sceneexportmtlx.MtlxStandardSurface})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range srep.Materials {
		a := matxAsset(t, srep, m.Name, MatExportMtlx)
		if a.Shader != "ND_standard_surface_surfaceshader" {
			t.Fatalf("%s: shader %s", m.Name, a.Shader)
		}
		d := mtlxRead(t, filepath.Join(std, a.File))
		if d["SR_"+m.Name].XMLName.Local != "standard_surface" {
			t.Fatalf("%s: SR_%s is <%s>", m.Name, m.Name, d["SR_"+m.Name].XMLName.Local)
		}
	}
	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportMtlx}, OutDir: std, MtlxShader: "mdl"}); err == nil {
		t.Error("an unknown MaterialX shader exports")
	}
}
