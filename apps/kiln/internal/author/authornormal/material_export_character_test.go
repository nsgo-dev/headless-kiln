package authornormal

import (
	"bytes"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"go.yaml.in/yaml/v3"
)

// matxCharacterGLB writes a GLB whose materials take each way to a shading role: Body_Skin by name, Lens by extras.kiln_shading, Eye_Lash by name (hair wins over eye), Wax by diffuse transmission through a volume, Scalp by the map, Iris_Prop mapped to none, and Steel with no role.
func matxCharacterGLB(t *testing.T, dir string) string {
	t.Helper()
	ref := matxRef
	return matxPackGLB(t, dir, "character.glb", []matxImage{
		{"albedo", color.NRGBA{200, 150, 120, 255}},
		{"normal", color.NRGBA{128, 128, 255, 255}},
		{"lash", color.NRGBA{30, 20, 10, 128}},
	}, map[string]any{
		"extensionsUsed": []string{"KHR_materials_volume", "KHR_materials_diffuse_transmission", "KHR_materials_ior"},
		"materials": []any{
			map[string]any{"name": "Body_Skin", "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0), "metallicFactor": 0, "roughnessFactor": 0.45}, "normalTexture": ref(1)},
			map[string]any{"name": "Lens", "extras": map[string]any{"kiln_shading": "eye", "note": "kept"}, "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0), "metallicFactor": 0, "roughnessFactor": 0.3}, "extensions": map[string]any{"KHR_materials_ior": map[string]any{"ior": 1.38}}},
			map[string]any{"name": "Eye_Lash", "alphaMode": "MASK", "alphaCutoff": 0.3, "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(2), "metallicFactor": 0, "roughnessFactor": 0.4}},
			map[string]any{"name": "Wax", "normalTexture": ref(1), "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.9, 0.8, 0.6, 1}, "metallicFactor": 0, "roughnessFactor": 0.5}, "extensions": map[string]any{
				"KHR_materials_diffuse_transmission": map[string]any{"diffuseTransmissionFactor": 0.6, "diffuseTransmissionColorFactor": []float64{1, 0.5, 0.3}},
				"KHR_materials_volume":               map[string]any{"thicknessFactor": 0.01, "attenuationDistance": 0.002, "attenuationColor": []float64{0.8, 0.3, 0.1}},
			}},
			map[string]any{"name": "Scalp", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.1, 0.05, 0.03, 1}, "metallicFactor": 0}},
			map[string]any{"name": "Iris_Prop", "pbrMetallicRoughness": map[string]any{"metallicFactor": 0}},
			map[string]any{"name": "Steel", "normalTexture": ref(1), "pbrMetallicRoughness": map[string]any{"metallicFactor": 1, "roughnessFactor": 0.3}},
		},
	})
}

var matxCharacterMap = []ShadingMapRule{{Glob: "iris*", Role: ShadingNone}, {Glob: "Scalp", Role: ShadingHair}}

func TestParseShadingMap(t *testing.T) {
	rules, err := ParseShadingMap(" Body*=Skin , Eye*=eye,Teeth=none,")
	if err != nil {
		t.Fatal(err)
	}
	want := []ShadingMapRule{{"Body*", "skin"}, {"Eye*", "eye"}, {"Teeth", "none"}}
	if !slices.Equal(rules, want) {
		t.Fatalf("rules %+v, want %+v", rules, want)
	}
	for _, bad := range []string{"", "Body*", "Body*=metal", "=skin", "[=skin"} {
		if _, err := ParseShadingMap(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestShadingRoleDetection(t *testing.T) {
	dir := t.TempDir()
	rep, err := ExportMaterials(matxCharacterGLB(t, dir), MaterialExportOptions{Targets: []string{MatExportGodot}, OutDir: filepath.Join(dir, "out"), ShadingMap: matxCharacterMap})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"Body_Skin": {ShadingSkin, ShadingFromName},
		"Lens":      {ShadingEye, ShadingFromExtras},
		"Eye_Lash":  {ShadingHair, ShadingFromName},
		"Wax":       {ShadingSkin, ShadingFromExtension},
		"Scalp":     {ShadingHair, ShadingFromMap},
		"Iris_Prop": {"", ""},
		"Steel":     {"", ""},
	}
	for _, m := range rep.Materials {
		if got := [2]string{m.Shading, m.ShadingFrom}; got != want[m.Name] {
			t.Errorf("%s: shading %v, want %v", m.Name, got, want[m.Name])
		}
	}
	for _, c := range []struct {
		name string
		want []string
	}{
		{"Skin.001", []string{"skin"}},
		{"EyeLash2", []string{"eye", "lash"}},
		{"hairCard_01", []string{"hair", "card"}},
	} {
		if got := shadingWords(c.name); !slices.Equal(got, c.want) {
			t.Errorf("shadingWords(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestExportMaterialsShadingNone holds a model whose materials would take roles, exported with every role mapped to none, to the bytes the exporter on main wrote for it.
func TestExportMaterialsShadingNone(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	if _, err := ExportMaterials(matxCharacterGLB(t, dir), MaterialExportOptions{Targets: MaterialExportTargets, OutDir: out, ShadingMap: []ShadingMapRule{{Glob: "*", Role: ShadingNone}}}); err != nil {
		t.Fatal(err)
	}
	files := matxReadTree(t, out)
	const want = "a2bb9b82ff4a2fd8ce847d0201d0ee74d7c13c68d727c28c88e0635176a432c5"
	if got := matxTreeDigest(files); got != want {
		t.Errorf("export with every role off differs from main: digest %s, want %s (%d files)", got, want, len(files))
	}
}

// unityYAMLDocs parses a Unity YAML file into its documents.
func unityYAMLDocs(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const header = "%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n"
	body := strings.ReplaceAll(string(data[len(header):]), "\n--- ", "\n...\n"+header+"--- ")
	dec := yaml.NewDecoder(strings.NewReader(header + body))
	var docs []map[string]any
	for {
		var doc map[string]any
		if err := dec.Decode(&doc); err != nil {
			break
		}
		docs = append(docs, doc)
	}
	return docs
}

func unityColor(t *testing.T, mat map[string]any, name string) [4]float64 {
	t.Helper()
	for _, f := range mat["m_SavedProperties"].(map[string]any)["m_Colors"].([]any) {
		if v, ok := f.(map[string]any)[name]; ok {
			c := v.(map[string]any)
			var out [4]float64
			for i, k := range []string{"r", "g", "b", "a"} {
				out[i] = toFloat(c[k])
			}
			return out
		}
	}
	t.Fatalf("no color %s", name)
	return [4]float64{}
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case float64:
		return n
	}
	return math.NaN()
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-4*max(1, math.Abs(b)) }

func TestExportMaterialsCharacterShading(t *testing.T) {
	dir := t.TempDir()
	model := matxCharacterGLB(t, dir)
	out := filepath.Join(dir, "out")
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: MaterialExportTargets, OutDir: out, ShadingMap: matxCharacterMap})
	if err != nil {
		t.Fatal(err)
	}

	// HDRP: skin is Lit with subsurface scattering and a diffusion profile; eye and hair are HDRP's Shader Graphs.
	hdrp := func(name string) (map[string]any, MatExportAsset) {
		a := matxAsset(t, rep, name, MatExportUnityHDRP)
		mat, _, _ := unityDoc(t, filepath.Join(out, a.File))
		return mat, a
	}
	skin, a := hdrp("Body_Skin")
	if a.Shader != "HDRP/Lit" || unityFloat(t, skin, "_MaterialID") != 0 || unityFloat(t, skin, "_TransmissionEnable") != 1 || unityFloat(t, skin, "_SubsurfaceMask") != 1 {
		t.Errorf("skin: shader %s, material id %v", a.Shader, unityFloat(t, skin, "_MaterialID"))
	}
	for _, k := range []string{"_MATERIAL_FEATURE_SUBSURFACE_SCATTERING", "_MATERIAL_FEATURE_TRANSMISSION"} {
		if !slices.Contains(unityKeywords(skin), k) {
			t.Errorf("skin lacks %s: %v", k, unityKeywords(skin))
		}
	}
	if unityFloat(t, skin, "_StencilRefGBuffer") != 14 || unityFloat(t, skin, "_StencilRef") != 4 {
		t.Errorf("skin stencil %v %v", unityFloat(t, skin, "_StencilRefGBuffer"), unityFloat(t, skin, "_StencilRef"))
	}
	profile := func(file string) (map[string]any, string) {
		meta, err := os.ReadFile(filepath.Join(out, MatExportUnityHDRP, file+".meta"))
		if err != nil {
			t.Fatal(err)
		}
		docs := unityYAMLDocs(t, filepath.Join(out, MatExportUnityHDRP, file))
		if len(docs) != 1 {
			t.Fatalf("%s: %d documents", file, len(docs))
		}
		mb := docs[0]["MonoBehaviour"].(map[string]any)
		if g := mb["m_Script"].(map[string]any)["guid"]; g != unityHDRPDiffusion || mb["m_Version"] != 2 {
			t.Errorf("%s: script %v, version %v", file, g, mb["m_Version"])
		}
		return mb["profile"].(map[string]any), string(metaGUID.FindSubmatch(meta)[1])
	}
	p, guid := profile("Body_Skin_diffusion.asset")
	if !near(toFloat(p["scatteringDistanceMultiplier"]), 3.67) || !near(toFloat(p["ior"]), 1.4) {
		t.Errorf("skin profile %v", p)
	}
	sd := p["scatteringDistance"].(map[string]any)
	if !near(toFloat(sd["r"]), 1) || !near(toFloat(sd["g"]), 1.37/3.67) || !near(toFloat(sd["b"]), 0.68/3.67) {
		t.Errorf("skin scattering distance %v", sd)
	}
	hash := uint32(p["hash"].(int))
	if hash != unityDiffusionHash(guid) || math.Float32bits(float32(unityFloat(t, skin, "_DiffusionProfileHash"))) != hash {
		t.Errorf("skin profile hash %d, material hash %v, guid hash %d", hash, unityFloat(t, skin, "_DiffusionProfileHash"), unityDiffusionHash(guid))
	}
	if v, want := unityColor(t, skin, "_DiffusionProfileAsset"), unityGUIDVector(guid); !slices.EqualFunc(v[:], want[:], func(a, b float64) bool { return float32(a) == float32(b) }) {
		t.Errorf("skin profile asset vector %v, want %v", v, want)
	}
	// Wax scatters as its volume says: each channel's mean free path is attenuationDistance / -ln(attenuationColor).
	p, _ = profile("Wax_diffusion.asset")
	if mm := toFloat(p["scatteringDistanceMultiplier"]); !near(mm, 2/-math.Log(0.8)) {
		t.Errorf("wax mean free path %v mm, want %v", mm, 2/-math.Log(0.8))
	}
	wax, _ := hdrp("Wax")
	if !near(unityFloat(t, wax, "_SubsurfaceMask"), 0.6) {
		t.Errorf("wax subsurface mask %v", unityFloat(t, wax, "_SubsurfaceMask"))
	}
	shaderRef := func(mat map[string]any) (string, int) {
		s := mat["m_Shader"].(map[string]any)
		return s["guid"].(string), s["fileID"].(int)
	}
	eye, a := hdrp("Lens")
	if g, id := shaderRef(eye); a.Shader != "HDRP/Eye" || g != unityHDRPEyeGraph || id != unityShaderGraphFileID {
		t.Errorf("eye shader %s %s %d", a.Shader, g, id)
	}
	if !near(unityFloat(t, eye, "Vector1_8F0D1174"), 0.98) || !near(unityFloat(t, eye, "Vector1_F084AE9E"), 0.7) {
		t.Errorf("eye smoothness: cornea %v, sclera %v", unityFloat(t, eye, "Vector1_8F0D1174"), unityFloat(t, eye, "Vector1_F084AE9E"))
	}
	hair, a := hdrp("Eye_Lash")
	if g, _ := shaderRef(hair); a.Shader != "HDRP/Hair" || g != unityHDRPHairGraph {
		t.Errorf("hair shader %s %s", a.Shader, g)
	}
	if !near(unityFloat(t, hair, "_SpecularShift"), math.Tan(-5*math.Pi/180)) || !near(unityFloat(t, hair, "_SecondarySpecularShift"), math.Tan(7.5*math.Pi/180)) || !near(unityFloat(t, hair, "_AlphaClipThreshold"), 0.3) {
		t.Errorf("hair shifts %v %v", unityFloat(t, hair, "_SpecularShift"), unityFloat(t, hair, "_SecondarySpecularShift"))
	}
	if steel, a := hdrp("Steel"); a.Shader != "HDRP/Lit" || unityFloat(t, steel, "_MaterialID") != 1 {
		t.Errorf("steel became %s", a.Shader)
	}

	// Godot.
	tres := func(name string) string {
		data, err := os.ReadFile(filepath.Join(out, matxAsset(t, rep, name, MatExportGodot).File))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, c := range []struct {
		name string
		want []string
	}{
		{"Body_Skin", []string{"subsurf_scatter_enabled = true\n", "subsurf_scatter_strength = 1\n", "subsurf_scatter_skin_mode = true\n", "subsurf_scatter_transmittance_enabled = true\n"}},
		{"Wax", []string{"subsurf_scatter_strength = 0.6\n", "subsurf_scatter_transmittance_depth = 0.01\n"}},
		{"Lens", []string{"clearcoat_enabled = true\n", "clearcoat_roughness = 0.02\n"}},
		{"Eye_Lash", []string{"anisotropy_enabled = true\n", "anisotropy = 0.8\n", "alpha_antialiasing_mode = 2\n"}},
	} {
		got := tres(c.name)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s.tres lacks %q:\n%s", c.name, w, got)
			}
		}
	}
	if n := strings.Count(tres("Eye_Lash"), "cull_mode = 2\n"); n != 1 {
		t.Errorf("hair sets cull_mode %d times", n)
	}
	if strings.Contains(tres("Steel"), "subsurf") || strings.Contains(tres("Steel"), "anisotropy") {
		t.Error("steel took character settings")
	}

	// Unreal: shading model overrides and one Subsurface Profile per distinct scatter.
	script, err := os.ReadFile(filepath.Join(out, MatExportUnreal, "import_materials.py"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{
		`("MI_Body_Skin", unreal.MaterialShadingModel.MSM_SUBSURFACE_PROFILE, "SP_Body_Skin"),`,
		`("MI_Wax", unreal.MaterialShadingModel.MSM_SUBSURFACE_PROFILE, "SP_Wax"),`,
		`("MI_Lens", unreal.MaterialShadingModel.MSM_EYE, None),`,
		`("MI_Eye_Lash", unreal.MaterialShadingModel.MSM_HAIR, None),`,
		`"SP_Body_Skin": {"enable_burley": True, "enable_mean_free_path": True, "surface_albedo": unreal.LinearColor(1, 1, 1, 1), "mean_free_path_color": unreal.LinearColor(1, 0.3732`,
		`"mean_free_path_distance": 0.367, "world_unit_scale": 1, "ior": 1.4}`,
		"unreal.SubsurfaceProfileFactory()",
		"\ncreate_materials(import_textures())\napply_shading(create_profiles())\n",
	} {
		if !strings.Contains(string(script), w) {
			t.Errorf("unreal script lacks %s", w)
		}
	}
	if strings.Contains(string(script), "MI_Steel\", unreal.MaterialShadingModel") || strings.Contains(string(script), "MI_Iris_Prop\", unreal.MaterialShadingModel") {
		t.Error("a material without a role has a shading override")
	}
	if py, err := exec.LookPath("python3"); err == nil {
		check := exec.Command(py, "-c", "import ast, sys; ast.parse(open(sys.argv[1]).read())", filepath.Join(out, MatExportUnreal, "import_materials.py"))
		if msg, err := check.CombinedOutput(); err != nil {
			t.Errorf("the unreal script is not valid Python: %v\n%s", err, msg)
		}
	}

	// MaterialX.
	mtlx := func(name, input string) string {
		a := matxAsset(t, rep, name, MatExportMtlx)
		return mtlxIn(mtlxRead(t, filepath.Join(out, a.File))["SR_"+name], input)
	}
	for _, c := range []struct{ got, want string }{
		{mtlx("Body_Skin", "subsurface_weight"), "value=1"},
		{mtlx("Body_Skin", "subsurface_radius"), "value=0.00367"},
		{mtlx("Body_Skin", "subsurface_radius_scale"), "value=1, 0.3732"},
		{mtlx("Wax", "subsurface_color"), "value=1, 0.5, 0.3"},
		{mtlx("Lens", "coat_weight"), "value=1"},
		{mtlx("Lens", "coat_ior"), "value=1.38"},
		{mtlx("Eye_Lash", "specular_roughness_anisotropy"), "value=0.8"},
		{mtlx("Eye_Lash", "fuzz_weight"), "value=1"},
		{mtlx("Steel", "subsurface_weight"), ""},
	} {
		if !strings.HasPrefix(c.got, c.want) || c.want == "" && c.got != "" {
			t.Errorf("mtlx input %q, want %q", c.got, c.want)
		}
	}

	// The files written are those on disk, and a second run writes the same bytes.
	first := matxReadTree(t, out)
	if len(rep.Written) != len(first) {
		t.Errorf("report lists %d files, %d on disk", len(rep.Written), len(first))
	}
	again := filepath.Join(dir, "again")
	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: MaterialExportTargets, OutDir: again, ShadingMap: matxCharacterMap}); err != nil {
		t.Fatal(err)
	}
	second := matxReadTree(t, again)
	for k, v := range first {
		if !bytes.Equal(second[k], v) {
			t.Errorf("%s differs between runs", k)
		}
	}
}

func TestUnityDiffusionHash(t *testing.T) {
	// The guids and hashes of HDRP's SkinDiffusionProfile and FoliageDiffusionProfile (Runtime/RenderPipelineResources).
	for guid, want := range map[string]uint32{"404820c4cf36ad944862fa59c56064f0": 1075477546, "2384dbf2c1c420f45a792fbc315fbfb1": 1081692787} {
		if got := unityDiffusionHash(guid); got != want {
			t.Errorf("hash of %s = %d, want %d", guid, got, want)
		}
	}
}

func TestCharacterPresetsTagExport(t *testing.T) {
	dir := t.TempDir()
	for _, role := range ShadingRoles {
		preset, ok := LookupMaterialPreset(role)
		if !ok || preset.Shading == nil || preset.Shading.Role != role || preset.Category != MaterialCategoryCharacter {
			t.Fatalf("preset %s: %+v", role, preset)
		}
		built, _, err := BuildMaterialSwatch(role, MaterialAdjustOptions{})
		if err != nil {
			t.Fatal(err)
		}
		glb, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			t.Fatal(err)
		}
		if glb, err = TagShadingGLB(glb, []string{role}, role); err != nil {
			t.Fatal(err)
		}
		model := filepath.Join(dir, role+".glb")
		if err := os.WriteFile(model, glb, 0o644); err != nil {
			t.Fatal(err)
		}
		rep, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{MatExportMtlx}, OutDir: filepath.Join(dir, role)})
		if err != nil {
			t.Fatal(err)
		}
		if m := rep.Materials[0]; m.Name != role || m.Shading != role || m.ShadingFrom != ShadingFromExtras {
			t.Errorf("%s swatch exported as %+v", role, m)
		}
	}
	eye, _ := LookupMaterialPreset("eye")
	if eye.IOR != eye.Shading.CorneaIOR || eye.ClearcoatRoughness != eye.Shading.CorneaRoughness {
		t.Errorf("eye preset's cornea %v/%v differs from its glTF IOR and clear coat %v/%v", eye.Shading.CorneaIOR, eye.Shading.CorneaRoughness, eye.IOR, eye.ClearcoatRoughness)
	}
	if r := DefaultCharacterShading(ShadingSkin).ScatterRadiusMM; !(r[0] > r[1] && r[1] > r[2]) {
		t.Errorf("skin should scatter red furthest: %v", r)
	}
	// Jensen et al.'s skin1 coefficients give the default mean free path.
	for i, c := range [][2]float64{{0.032, 0.74}, {0.17, 0.88}, {0.48, 1.01}} {
		mfp := 1 / math.Sqrt(3*c[0]*(c[0]+c[1]))
		if got := DefaultCharacterShading(ShadingSkin).ScatterRadiusMM[i]; math.Abs(got-mfp) > 0.005 {
			t.Errorf("skin mean free path %d = %v, want %v", i, got, strconv.FormatFloat(mfp, 'f', 3, 64))
		}
	}
}
