package authornormal

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"go.yaml.in/yaml/v3"
)

// matxSolidPNG is a 4x4 PNG of one color.
func matxSolidPNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// matxImage is a named solid image of a test model.
type matxImage struct {
	name string
	c    color.NRGBA
}

// matxPackGLB writes a GLB named file in dir whose images are pix, one texture each, and whose other top-level properties are doc's.
func matxPackGLB(t *testing.T, dir, file string, pix []matxImage, doc map[string]any) string {
	t.Helper()
	var bin []byte
	var images, textures, views []map[string]any
	for i, p := range pix {
		data := matxSolidPNG(t, p.c)
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)})
		bin = append(bin, data...)
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		images = append(images, map[string]any{"name": p.name, "mimeType": "image/png", "bufferView": i})
		textures = append(textures, map[string]any{"source": i})
	}
	doc["asset"] = map[string]any{"version": "2.0"}
	doc["buffers"] = []any{map[string]any{"byteLength": len(bin)}}
	doc["bufferViews"] = views
	doc["images"] = images
	if _, ok := doc["textures"]; !ok {
		doc["textures"] = textures
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	var glb bytes.Buffer
	le := func(v uint32) { glb.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}) }
	glb.WriteString("glTF")
	le(2)
	le(uint32(12 + 8 + len(jb) + 8 + len(bin)))
	le(uint32(len(jb)))
	glb.WriteString("JSON")
	glb.Write(jb)
	le(uint32(len(bin)))
	glb.Write([]byte{'B', 'I', 'N', 0})
	glb.Write(bin)
	p := filepath.Join(dir, file)
	if err := os.WriteFile(p, glb.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func matxRef(i int) map[string]any { return map[string]any{"index": i} }

// matxTestGLB writes a GLB with four materials: body (opaque PBR with base color, normal, ORM and emissive maps), leaves (alpha-masked, double-sided), coat (clear coat with one texture holding mask and roughness) and flat (unlit, blended).
func matxTestGLB(t *testing.T, dir string) string {
	t.Helper()
	ref := matxRef
	return matxPackGLB(t, dir, "props.glb", []matxImage{
		{"albedo", color.NRGBA{200, 150, 100, 255}},
		{"normal", color.NRGBA{128, 128, 255, 255}},
		{"orm", color.NRGBA{200, 100, 50, 255}},
		{"glow", color.NRGBA{255, 255, 255, 255}},
		{"leaf", color.NRGBA{40, 160, 40, 128}},
		{"coat", color.NRGBA{180, 60, 0, 255}},
	}, map[string]any{
		"extensionsUsed": []string{"KHR_materials_clearcoat", "KHR_materials_unlit"},
		"materials": []any{
			map[string]any{"name": "body", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0), "metallicRoughnessTexture": ref(2)}, "normalTexture": map[string]any{"index": 1, "scale": 0.8}, "occlusionTexture": ref(2), "emissiveTexture": ref(3), "emissiveFactor": []float64{1, 0.5, 0.25}},
			map[string]any{"name": "leaves", "alphaMode": "MASK", "alphaCutoff": 0.4, "doubleSided": true, "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(4), "metallicFactor": 0, "roughnessFactor": 0.7}},
			map[string]any{"name": "coat", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.1, 0.1, 1}, "metallicFactor": 0.2, "roughnessFactor": 0.4}, "extensions": map[string]any{"KHR_materials_clearcoat": map[string]any{"clearcoatFactor": 0.8, "clearcoatTexture": ref(5), "clearcoatRoughnessFactor": 0.5, "clearcoatRoughnessTexture": ref(5)}}},
			map[string]any{"name": "flat", "alphaMode": "BLEND", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0)}, "extensions": map[string]any{"KHR_materials_unlit": map[string]any{}}},
		},
	})
}

func matxExportAll(t *testing.T, model, out string) MaterialExportReport {
	t.Helper()
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: MaterialExportTargets, OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func matxAsset(t *testing.T, rep MaterialExportReport, material, target string) MatExportAsset {
	t.Helper()
	for _, m := range rep.Materials {
		if m.Name != material {
			continue
		}
		for _, a := range m.Assets {
			if a.Target == target {
				return a
			}
		}
	}
	t.Fatalf("no %s asset for %s", target, material)
	return MatExportAsset{}
}

func matxPixel(t *testing.T, path string) color.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return color.NRGBAModel.Convert(img.At(1, 1)).(color.NRGBA)
}

// unityDoc parses a .mat with a YAML parser and returns its Material document and the guid of each texture property.
func unityDoc(t *testing.T, path string) (mat map[string]any, texGUIDs map[string]string, docs int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Unity declares the !u! tag handle once for every document of a file, where YAML scopes directives to one document, so repeat it before each.
	const header = "%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n"
	if !bytes.HasPrefix(data, []byte(header)) {
		t.Fatalf("%s lacks Unity's YAML header", path)
	}
	body := strings.ReplaceAll(string(data[len(header):]), "\n--- ", "\n...\n"+header+"--- ")
	dec := yaml.NewDecoder(strings.NewReader(header + body))
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v\n%s", path, err, data)
		}
		docs++
		if m, ok := doc["Material"].(map[string]any); ok {
			mat = m
		}
	}
	if mat == nil {
		t.Fatalf("%s has no Material document", path)
	}
	texGUIDs = map[string]string{}
	saved := mat["m_SavedProperties"].(map[string]any)
	envs, _ := saved["m_TexEnvs"].([]any)
	for _, e := range envs {
		for k, v := range e.(map[string]any) {
			texGUIDs[k] = v.(map[string]any)["m_Texture"].(map[string]any)["guid"].(string)
		}
	}
	return mat, texGUIDs, docs
}

func unityFloat(t *testing.T, mat map[string]any, name string) float64 {
	t.Helper()
	for _, f := range mat["m_SavedProperties"].(map[string]any)["m_Floats"].([]any) {
		if v, ok := f.(map[string]any)[name]; ok {
			switch n := v.(type) {
			case int:
				return float64(n)
			case float64:
				return n
			}
		}
	}
	t.Fatalf("no float %s", name)
	return 0
}

func unityKeywords(mat map[string]any) []string {
	var out []string
	if kws, ok := mat["m_ValidKeywords"].([]any); ok {
		for _, k := range kws {
			out = append(out, k.(string))
		}
	}
	return out
}

var metaGUID = regexp.MustCompile(`(?m)^guid: ([0-9a-f]{32})$`)

func TestExportMaterialsUnity(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rep := matxExportAll(t, matxTestGLB(t, dir), out)
	cases := []struct {
		material, target, shader string
		keywords                 []string
		absent                   []string
		textures                 []string
		queue                    int
	}{
		{"body", MatExportUnityURP, unityURPLit, []string{"_EMISSION", "_METALLICSPECGLOSSMAP", "_NORMALMAP", "_OCCLUSIONMAP"}, []string{"_ALPHATEST_ON", "_SURFACE_TYPE_TRANSPARENT"}, []string{"_BaseMap", "_BumpMap", "_EmissionMap", "_MetallicGlossMap", "_OcclusionMap"}, 2000},
		{"leaves", MatExportUnityURP, unityURPLit, []string{"_ALPHATEST_ON"}, []string{"_SURFACE_TYPE_TRANSPARENT", "_METALLICSPECGLOSSMAP"}, []string{"_BaseMap"}, 2450},
		{"coat", MatExportUnityURP, unityURPComplexLit, []string{"_CLEARCOATMAP"}, []string{"_CLEARCOAT"}, []string{"_ClearCoatMap"}, 2000},
		{"flat", MatExportUnityURP, unityURPUnlit, []string{"_SURFACE_TYPE_TRANSPARENT"}, []string{"_ALPHAPREMULTIPLY_ON"}, []string{"_BaseMap"}, 3000},
		{"body", MatExportUnityHDRP, unityHDRPLit, []string{"_EMISSIVE_COLOR_MAP", "_MASKMAP", "_NORMALMAP", "_NORMALMAP_TANGENT_SPACE"}, []string{"_ALPHATEST_ON"}, []string{"_BaseColorMap", "_EmissiveColorMap", "_MaskMap", "_NormalMap"}, 2000},
		{"leaves", MatExportUnityHDRP, unityHDRPLit, []string{"_ALPHATEST_ON", "_DOUBLESIDED_ON"}, []string{"_MASKMAP"}, []string{"_BaseColorMap"}, 2450},
		{"coat", MatExportUnityHDRP, unityHDRPLit, []string{"_MATERIAL_FEATURE_CLEAR_COAT"}, nil, []string{"_CoatMaskMap"}, 2000},
		{"flat", MatExportUnityHDRP, unityHDRPUnlit, []string{"_SURFACE_TYPE_TRANSPARENT", "_ENABLE_FOG_ON_TRANSPARENT"}, nil, []string{"_UnlitColorMap"}, 3000},
	}
	for _, c := range cases {
		a := matxAsset(t, rep, c.material, c.target)
		mat, guids, docs := unityDoc(t, filepath.Join(out, a.File))
		if want := 1 + map[bool]int{true: 1}[c.target == MatExportUnityHDRP]; docs != want {
			t.Errorf("%s %s: %d YAML documents, want %d (HDRP carries its AssetVersion)", c.target, c.material, docs, want)
		}
		if g := mat["m_Shader"].(map[string]any)["guid"]; g != c.shader {
			t.Errorf("%s %s: shader guid %v, want %s", c.target, c.material, g, c.shader)
		}
		if q := mat["m_CustomRenderQueue"]; q != c.queue {
			t.Errorf("%s %s: render queue %v, want %d", c.target, c.material, q, c.queue)
		}
		kws := unityKeywords(mat)
		for _, k := range c.keywords {
			if !slices.Contains(kws, k) {
				t.Errorf("%s %s: keywords %v lack %s", c.target, c.material, kws, k)
			}
		}
		for _, k := range c.absent {
			if slices.Contains(kws, k) {
				t.Errorf("%s %s: keywords %v have %s", c.target, c.material, kws, k)
			}
		}
		for _, p := range c.textures {
			if guids[p] == "" {
				t.Errorf("%s %s: no texture on %s", c.target, c.material, p)
			}
		}
		// Every texture's guid is the one its .meta declares.
		for _, b := range a.Textures {
			meta, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(b.File)) + ".meta")
			if err != nil {
				t.Fatal(err)
			}
			m := metaGUID.FindSubmatch(meta)
			if m == nil || string(m[1]) != guids[b.Property] || b.GUID != guids[b.Property] {
				t.Errorf("%s %s: %s references guid %s, %s.meta says %s", c.target, c.material, b.Property, guids[b.Property], b.File, m)
			}
		}
	}
	urpBody := matxAsset(t, rep, "body", MatExportUnityURP)
	mat, guids, _ := unityDoc(t, filepath.Join(out, urpBody.File))
	if guids["_MetallicGlossMap"] != guids["_OcclusionMap"] {
		t.Errorf("URP occlusion should read G of the metallic-smoothness map")
	}
	if v := unityFloat(t, mat, "_BumpScale"); v < 0.79 || v > 0.81 {
		t.Errorf("_BumpScale %v, want 0.8", v)
	}
	leaves, _, _ := unityDoc(t, filepath.Join(out, matxAsset(t, rep, "leaves", MatExportUnityURP).File))
	if unityFloat(t, leaves, "_Cull") != 0 || unityFloat(t, leaves, "_AlphaClip") != 1 || unityFloat(t, leaves, "_Cutoff") < 0.39 {
		t.Errorf("leaves: double-sided alpha clip at 0.4 not set")
	}
	flat, _, _ := unityDoc(t, filepath.Join(out, matxAsset(t, rep, "flat", MatExportUnityURP).File))
	if unityFloat(t, flat, "_ZWrite") != 0 || unityFloat(t, flat, "_DstBlend") != ubOneMinusSrcAlpha || flat["stringTagMap"].(map[string]any)["RenderType"] != "Transparent" {
		t.Errorf("flat: not alpha-blended")
	}
	hdrpBody, _, _ := unityDoc(t, filepath.Join(out, matxAsset(t, rep, "body", MatExportUnityHDRP).File))
	if unityFloat(t, hdrpBody, "_MetallicRemapMax") != 1 || unityFloat(t, hdrpBody, "_SmoothnessRemapMin") != 0 || unityFloat(t, hdrpBody, "_AORemapMin") != 0 {
		t.Errorf("HDRP body remaps do not reproduce glTF's factors of 1")
	}
}

func TestExportMaterialsPackedChannels(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rep := matxExportAll(t, matxTestGLB(t, dir), out)
	file := func(material, target, prop string) string {
		for _, b := range matxAsset(t, rep, material, target).Textures {
			if b.Property == prop {
				return filepath.Join(out, filepath.FromSlash(b.File))
			}
		}
		t.Fatalf("%s %s has no %s", material, target, prop)
		return ""
	}
	// ORM is R=200 occlusion, G=100 roughness, B=50 metallic; the coat map is R=180 mask, G=60 roughness, with clearcoatRoughnessFactor 0.5.
	cases := []struct {
		name, file string
		want       color.NRGBA
	}{
		{"URP metallic-smoothness", file("body", MatExportUnityURP, "_MetallicGlossMap"), color.NRGBA{50, 200, 0, 155}},
		{"HDRP mask", file("body", MatExportUnityHDRP, "_MaskMap"), color.NRGBA{50, 200, 255, 155}},
		{"URP clear coat", file("coat", MatExportUnityURP, "_ClearCoatMap"), color.NRGBA{180, 225, 0, 255}},
		{"Godot clear coat", file("coat", MatExportGodot, "clearcoat_texture"), color.NRGBA{180, 60, 0, 255}},
	}
	for _, c := range cases {
		if got := matxPixel(t, c.file); got != c.want {
			t.Errorf("%s: pixel %v, want %v", c.name, got, c.want)
		}
	}
	// HDRP's coat mask reads R of the glTF clear coat texture as it is.
	if got := file("coat", MatExportUnityHDRP, "_CoatMaskMap"); !strings.Contains(filepath.Base(got), "tex_05_coat") {
		t.Errorf("HDRP coat mask is %s, want the unpacked clear coat texture", got)
	}
}

var godotLine = regexp.MustCompile(`^([a-z0-9_]+) = (.+)$`)

func TestExportMaterialsGodot(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rep := matxExportAll(t, matxTestGLB(t, dir), out)
	want := map[string]map[string]string{
		"body":   {"metallic_texture_channel": "2", "roughness_texture_channel": "1", "ao_texture_channel": "0", "normal_enabled": "true", "ao_enabled": "true", "emission_enabled": "true", "emission_operator": "1", "normal_scale": "0.8"},
		"leaves": {"transparency": "2", "alpha_scissor_threshold": "0.4", "cull_mode": "2", "metallic": "0", "roughness": "0.7"},
		"coat":   {"clearcoat_enabled": "true", "clearcoat": "0.8", "clearcoat_roughness": "0.5"},
		"flat":   {"transparency": "1", "shading_mode": "0"},
	}
	for name, props := range want {
		a := matxAsset(t, rep, name, MatExportGodot)
		path := filepath.Join(out, a.File)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		if !strings.HasPrefix(lines[0], `[gd_resource type="StandardMaterial3D" `) || !strings.HasSuffix(lines[0], "format=3]") {
			t.Fatalf("%s: header %q", name, lines[0])
		}
		ids := map[string]string{}
		got := map[string]string{}
		inResource := false
		for _, l := range lines[1:] {
			switch {
			case l == "":
			case strings.HasPrefix(l, "[ext_resource "):
				m := regexp.MustCompile(`^\[ext_resource type="Texture2D" path="([^"]+)" id="([^"]+)"\]$`).FindStringSubmatch(l)
				if m == nil {
					t.Fatalf("%s: bad ext_resource %q", name, l)
				}
				if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(m[1]))); err != nil {
					t.Errorf("%s: texture path %s does not resolve beside the .tres: %v", name, m[1], err)
				}
				ids[m[2]] = m[1]
			case l == "[resource]":
				inResource = true
			case inResource && godotLine.MatchString(l):
				m := godotLine.FindStringSubmatch(l)
				got[m[1]] = m[2]
				if r := regexp.MustCompile(`^ExtResource\("([^"]+)"\)$`).FindStringSubmatch(m[2]); r != nil && ids[r[1]] == "" {
					t.Errorf("%s: %s references undeclared %s", name, m[1], r[1])
				}
			default:
				t.Errorf("%s: unexpected line %q", name, l)
			}
		}
		for k, v := range props {
			if got[k] != v {
				t.Errorf("%s: %s = %q, want %q", name, k, got[k], v)
			}
		}
		if want := len(ids) + 1; len(ids) > 0 && !strings.Contains(lines[0], "load_steps="+strconv.Itoa(want)) {
			t.Errorf("%s: header %q, want load_steps=%d", name, lines[0], want)
		}
		for _, b := range a.Textures {
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(b.File)) + ".import"); err != nil {
				t.Errorf("%s: %s has no .import: %v", name, b.File, err)
			}
		}
	}
	body := matxAsset(t, rep, "body", MatExportGodot)
	var orm []string
	for _, b := range body.Textures {
		if b.Property == "metallic_texture" || b.Property == "roughness_texture" || b.Property == "ao_texture" {
			orm = append(orm, b.File)
		}
	}
	if len(orm) != 3 || orm[0] != orm[1] || orm[1] != orm[2] {
		t.Errorf("body: metallic, roughness and AO should read the one ORM texture by channel, got %v", orm)
	}
}

func TestExportMaterialsUnreal(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rep := matxExportAll(t, matxTestGLB(t, dir), out)
	data, err := os.ReadFile(filepath.Join(out, "unreal", "import_materials.py"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	for name, parent := range map[string]string{"body": "MI_Default_Opaque", "leaves": "MI_Default_Mask_DS", "coat": "MI_ClearCoat_Opaque", "flat": "MI_Unlit_Blend"} {
		a := matxAsset(t, rep, name, MatExportUnreal)
		if want := "/Interchange/gltf/MaterialInstances/" + parent + "." + parent; a.Shader != want || !strings.Contains(script, authorglb.TexJSONString(want)) {
			t.Errorf("%s: parent %s, want %s in the script", name, a.Shader, want)
		}
		for _, b := range a.Textures {
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(b.File))); err != nil {
				t.Errorf("%s: %s: %v", name, b.File, err)
			}
			if !strings.Contains(script, authorglb.TexJSONString(b.Property)+": "+authorglb.TexJSONString(unrealAssetName(b.File))) {
				t.Errorf("%s: script does not bind %s to %s", name, b.Property, b.File)
			}
		}
	}
	for _, s := range []string{`"MetallicRoughnessTexture": "T_tex_02_orm"`, `"OcclusionTexture": "T_tex_02_orm"`, `"T_tex_01_normal": ("../textures/tex_01_normal.png", False, unreal.TextureCompressionSettings.TC_NORMALMAP)`, `"T_tex_00_albedo": ("../textures/tex_00_albedo.png", True,`, `"AlphaCutoff": 0.4`, `"ClearCoatFactor": 0.8`, "set_material_instance_parent"} {
		if !strings.Contains(script, s) {
			t.Errorf("script lacks %s", s)
		}
	}
	if strings.Contains(script, "\t") {
		t.Errorf("script indents with tabs")
	}
}

func TestExportMaterialsDeterministic(t *testing.T) {
	dir := t.TempDir()
	model := matxTestGLB(t, dir)
	read := func(out string) map[string]string {
		files := map[string]string{}
		err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			rel, _ := filepath.Rel(out, p)
			// materials.json carries the path JSON-encoded, which escapes the backslashes of a Windows path, so the path is replaced in that form too.
			quoted, _ := json.Marshal(out)
			files[filepath.ToSlash(rel)] = strings.ReplaceAll(strings.ReplaceAll(string(data), out, "<out>"), string(quoted[1:len(quoted)-1]), "<out>")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	repA := matxExportAll(t, model, a)
	first := read(a)
	matxExportAll(t, model, b)
	if second := read(b); len(first) != len(second) {
		t.Fatalf("runs wrote %d and %d files", len(first), len(second))
	} else {
		for k, v := range first {
			if second[k] != v {
				t.Errorf("%s differs between runs", k)
			}
		}
	}
	matxExportAll(t, model, a)
	for k, v := range read(a) {
		if first[k] != v {
			t.Errorf("%s changed on a second export into the same directory", k)
		}
	}
	for _, w := range repA.Written {
		if _, ok := first[w]; !ok {
			t.Errorf("report lists %s, which is not on disk", w)
		}
	}
	if len(repA.Written) != len(first) {
		t.Errorf("report lists %d files, %d on disk", len(repA.Written), len(first))
	}
}

// TestExportMaterialsUnityNoTextures parses the .mat of a material without textures, whose empty property lists Unity writes inline.
func TestExportMaterialsUnityNoTextures(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	model := matxPackGLB(t, dir, "plain.glb", []matxImage{{"unused", color.NRGBA{255, 255, 255, 255}}}, map[string]any{
		"materials": []any{map[string]any{"name": "plain", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.5, 0.5, 0.5, 1}, "metallicFactor": 0, "roughnessFactor": 0.6}}},
	})
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportUnityURP, MatExportUnityHDRP}, OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{MatExportUnityURP, MatExportUnityHDRP} {
		mat, guids, _ := unityDoc(t, filepath.Join(out, matxAsset(t, rep, "plain", target).File))
		if len(guids) != 0 {
			t.Errorf("%s: textures %v, want none", target, guids)
		}
		saved := mat["m_SavedProperties"].(map[string]any)
		for _, key := range []string{"m_TexEnvs", "m_Ints", "m_Floats", "m_Colors"} {
			if _, ok := saved[key].([]any); !ok {
				t.Errorf("%s: %s is %#v, want a sequence", target, key, saved[key])
			}
		}
		if envs, _ := saved["m_TexEnvs"].([]any); len(envs) != 0 {
			t.Errorf("%s: m_TexEnvs %v, want empty", target, envs)
		}
	}
}
