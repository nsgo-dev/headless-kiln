package authornormal

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// matxToonGLB writes a GLB with a textured material, an alpha-masked one and one carrying a toon look in its extras, as kiln mesh -toon writes it.
func matxToonGLB(t *testing.T, dir string) string {
	t.Helper()
	look := map[string]any{
		"toon":    map[string]any{"bands": 2, "threshold": 0.1, "shadowColor": "#806080", "smoothness": 0.05, "rim": 0.4, "specular": "#FFEECC", "specularSize": 0.25},
		"outline": map[string]any{"color": "#203040", "width": 3},
	}
	return matxPackGLB(t, dir, "toon.glb", []matxImage{
		{"albedo", color.NRGBA{200, 150, 100, 255}},
		{"leaf", color.NRGBA{40, 160, 40, 128}},
	}, map[string]any{
		"materials": []any{
			map[string]any{"name": "body", "pbrMetallicRoughness": map[string]any{"baseColorTexture": matxRef(0), "baseColorFactor": []float64{0.5, 0.25, 1, 1}}},
			map[string]any{"name": "leaves", "alphaMode": "MASK", "alphaCutoff": 0.4, "pbrMetallicRoughness": map[string]any{"baseColorTexture": matxRef(1)}},
			map[string]any{"name": "hair", "extras": map[string]any{scenefbx.ToonExtrasKey: look}, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.2, 0.1, 0.05, 1}}},
		},
	})
}

func matxToonExport(t *testing.T, model, out string, toon ToonExportOptions) MaterialExportReport {
	t.Helper()
	rep, err := ExportMaterials(model, MaterialExportOptions{Targets: ToonExportTargets, OutDir: out, Toon: &toon})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func matxRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExportMaterialsToon(t *testing.T) {
	dir := t.TempDir()
	model := matxToonGLB(t, dir)
	out := filepath.Join(dir, "out")
	rep := matxToonExport(t, model, out, ToonExportOptions{})
	if rep.Toon == nil || rep.Toon.ToonRamp != "textures/kiln_toon_ramp.png" || rep.Toon.RimLUT != "textures/kiln_rim_lut.png" || rep.Toon.Parameters.Bands != 3 {
		t.Fatalf("toon report = %+v", rep.Toon)
	}
	for _, f := range []string{"godot/kiln_toon.gdshader", "godot/kiln_toon_outline.gdshader", "unity-urp/KilnToon.shader", "unity-urp/KilnToon.shader.meta", "unreal/KilnToon.hlsl", "unreal/KilnToonMask.hlsl", "unreal/KilnToonOutline.hlsl", "textures/kiln_toon_ramp.png", "textures/kiln_rim_lut.png", "textures/kiln_toon_ramp.png.import", "textures/kiln_toon_ramp.png.meta"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}

	// Godot: a ShaderMaterial of the toon shader with the outline as its next pass, binding the base colour and texture.
	g := matxAsset(t, rep, "body", MatExportGodot)
	if g.Shader != toonshader.GodotShader || len(g.Textures) != 3 || g.Textures[0].Property != "kiln_base_texture" {
		t.Fatalf("godot asset = %+v", g)
	}
	tres := matxRead(t, filepath.Join(out, g.File))
	for _, want := range []string{`[gd_resource type="ShaderMaterial" load_steps=7 format=3]`, `path="kiln_toon.gdshader"`, `path="../textures/kiln_toon_ramp.png"`, `path="../` + g.Textures[0].File + `"`, `shader_parameter/kiln_base_texture = ExtResource("5_base")`, `next_pass = SubResource("ShaderMaterial_outline")`, `shader_parameter/kiln_base_color = Color(0.735357, 0.537099, 1.0, 1.0)`} {
		if !strings.Contains(tres, want) {
			t.Errorf("body.tres lacks %s:\n%s", want, tres)
		}
	}
	if leaves := matxRead(t, filepath.Join(out, "godot", "leaves.tres")); !strings.Contains(leaves, "shader_parameter/kiln_alpha_cutoff = 0.4") {
		t.Errorf("leaves.tres has no alpha cutoff:\n%s", leaves)
	}
	hair := matxRead(t, filepath.Join(out, "godot", "hair.tres"))
	for _, want := range []string{`[gd_resource type="ShaderMaterial" load_steps=6 format=3]`, "kiln_bands = 2.0", "kiln_threshold = 0.1", "kiln_rim_strength = 0.4", "kiln_specular_size = 0.25", "kiln_outline_width = 3.0", "kiln_softness = 0.05"} {
		if !strings.Contains(hair, want) {
			t.Errorf("hair.tres lacks %s:\n%s", want, hair)
		}
	}

	// Unity: a .mat of the generated shader, by the guid of its .meta, with the textures by theirs.
	u := matxAsset(t, rep, "leaves", MatExportUnityURP)
	if u.Shader != toonshader.UnityShaderName {
		t.Fatalf("unity asset = %+v", u)
	}
	mat, texGUIDs, _ := unityDoc(t, filepath.Join(out, u.File))
	shader := matxRead(t, filepath.Join(out, "unity-urp", toonshader.UnityShader))
	if !strings.Contains(matxRead(t, filepath.Join(out, u.File)), "guid: "+toonshader.UnityShaderGUID([]byte(shader))+", type: 3}") {
		t.Error("leaves.mat does not reference KilnToon.shader's guid")
	}
	for _, prop := range []string{"kiln_base_texture", "kiln_toon_ramp", "kiln_rim_lut"} {
		if texGUIDs[prop] == "" {
			t.Errorf("leaves.mat binds no %s", prop)
		}
	}
	if got := unityFloat(t, mat, "kiln_alpha_cutoff"); !near(got, 0.4) {
		t.Errorf("kiln_alpha_cutoff = %v", got)
	}
	if !strings.Contains(matxRead(t, filepath.Join(out, u.File)), "m_CustomRenderQueue: 2450") {
		t.Error("the masked material is not in the alpha-test queue")
	}
	hairMat, _, _ := unityDoc(t, filepath.Join(out, matxAsset(t, rep, "hair", MatExportUnityURP).File))
	if c := unityColor(t, hairMat, "kiln_outline_color"); !near(c[0], 0x20/255.0) || !near(c[2], 0x40/255.0) {
		t.Errorf("hair outline colour = %v", c)
	}

	// Unreal: one script building the parent materials and an instance per material.
	ue := matxAsset(t, rep, "body", MatExportUnreal)
	if ue.Shader != "M_KilnToon" || !strings.HasSuffix(ue.File, "#MI_body") {
		t.Fatalf("unreal asset = %+v", ue)
	}
	script := matxRead(t, filepath.Join(out, "unreal", "import_materials.py"))
	for _, want := range []string{"def build_kiln_toon(", `"name": "MI_body"`, `"name": "MI_hair"`, `"kiln_base_texture": "T_`, `"kiln_alpha_cutoff": 0.4`, `"T_kiln_toon_ramp": "../textures/kiln_toon_ramp.png"`, `"MI_toon_Outline"`, `DEST = "/Game/Kiln/toon"`} {
		if !strings.Contains(script, want) {
			t.Errorf("import_materials.py lacks %s", want)
		}
	}

	var notes = strings.Join(rep.Notes, "\n")
	for _, want := range []string{"hair: its toon look's shadow colour", "a mesh has one Overlay Material"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q:\n%s", want, notes)
		}
	}

	// The same model exports byte for byte the same.
	again := filepath.Join(dir, "again")
	matxToonExport(t, model, again, ToonExportOptions{})
	if a, b := matxTreeDigest(matxReadTree(t, out)), matxTreeDigest(matxReadTree(t, again)); a != b {
		t.Error("two toon exports differ")
	}
}

func TestExportMaterialsToonPack(t *testing.T) {
	dir := t.TempDir()
	model := matxToonGLB(t, dir)
	pack := filepath.Join(dir, "pack")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	png := matxSolidPNG(t, color.NRGBA{1, 2, 3, 255})
	for _, f := range []string{"ramp.png", "rim.png"} {
		if err := os.WriteFile(filepath.Join(pack, f), png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"toonRamp": {"file": "ramp.png"}, "rimLut": {"file": "rim.png"}, "parameters": {"kiln_base_color": "#ffffff", "kiln_base_texture": "", "kiln_toon_ramp": "ramp.png", "kiln_bands": 5, "kiln_threshold": 0.2, "kiln_softness": 0.1, "kiln_ramp_v": 0.5, "kiln_specular_color": "#ffffff", "kiln_specular_size": 0.5, "kiln_specular_smoothness": 0.05, "kiln_rim_lut": "rim.png", "kiln_rim_strength": 1, "kiln_outline_color": "#000000", "kiln_outline_width": 4, "kiln_alpha_cutoff": 0}}`
	if err := os.WriteFile(filepath.Join(pack, "shader_pack.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	rep := matxToonExport(t, model, out, ToonExportOptions{Pack: pack})
	if p := rep.Toon.Parameters; p.Bands != 5 || p.RampV != 0.5 || p.OutlineWidth != 4 || p.ToonRamp != "kiln_toon_ramp.png" {
		t.Fatalf("parameters = %+v", p)
	}
	if got, want := matxRead(t, filepath.Join(out, "textures", "kiln_toon_ramp.png")), string(png); got != want {
		t.Error("the pack's ramp was not copied")
	}
	body := matxRead(t, filepath.Join(out, "godot", "body.tres"))
	if !regexp.MustCompile(`kiln_bands = 5\.0\n[\s\S]*kiln_ramp_v = 0\.5\n`).MatchString(body) {
		t.Errorf("body.tres does not take the pack's parameters:\n%s", body)
	}
	if _, err := ExportMaterials(model, MaterialExportOptions{Targets: ToonExportTargets, OutDir: filepath.Join(dir, "missing"), Toon: &ToonExportOptions{Pack: filepath.Join(dir, "nope")}}); err == nil {
		t.Error("a missing pack was accepted")
	}
}

func TestExportMaterialsToonRejectsTargets(t *testing.T) {
	dir := t.TempDir()
	model := matxToonGLB(t, dir)
	for _, target := range []string{MatExportUnityHDRP, MatExportMtlx} {
		if _, err := ExportMaterials(model, MaterialExportOptions{Targets: []string{target}, OutDir: filepath.Join(dir, target), Toon: &ToonExportOptions{}}); err == nil {
			t.Errorf("toon %s accepted", target)
		}
	}
}
