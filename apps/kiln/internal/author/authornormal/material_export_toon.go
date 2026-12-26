package authornormal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// ---- Toon ----
//
// The toon mode writes each material as a material of the toon shaders toonshader generates (the ones kiln gen tex shader -engine writes for a pack), binding its base colour, base colour texture and alpha cutoff, and, for a material carrying a toon look in its extras (kiln mesh -toon), the look's bands, edge, softness, specular, rim and outline. The band colours come from one toon ramp all materials share.

// ToonExportTargets are the targets ExportMaterials writes toon materials for.
var ToonExportTargets = []string{MatExportUnityURP, MatExportGodot, MatExportUnreal, MatExportNSGo}

// ToonExportOptions configures the toon mode of ExportMaterials.
type ToonExportOptions struct {
	// Pack is the directory of a kiln gen tex shader -type pack whose toon ramp, rim LUT and shader_pack.json parameters the materials use; empty makes the default pack's.
	Pack string
}

// ToonExportReport is the toon mode's part of materials.json: the shared parameters each material starts from and the lookup textures, relative to OutDir.
type ToonExportReport struct {
	Parameters toonshader.Parameters `json:"parameters"`
	ToonRamp   string                `json:"toonRamp"`
	RimLUT     string                `json:"rimLut"`
}

// matxToon is the toon mode's state: the shared parameters and the lookup textures in the texture directory.
type matxToon struct {
	params    toonshader.Parameters
	ramp, rim string
}

const (
	toonRampFile = "kiln_toon_ramp.png"
	toonRimFile  = "kiln_rim_lut.png"
)

// prepareToon writes the lookup textures into the texture directory, from o.Pack or made with the default pack's settings, and records the parameters the materials start from.
func (x *matxExport) prepareToon(o ToonExportOptions) error {
	t := &matxToon{ramp: filepath.Join(x.texDir, toonRampFile), rim: filepath.Join(x.texDir, toonRimFile)}
	if o.Pack == "" {
		ramp, err := mediatrimsheet.GenerateToonRamp(mediatrimsheet.ToonRampOptions{Bands: mediatrimsheet.DefaultToonBands, Softness: mediatrimsheet.DefaultToonSoftness})
		if err != nil {
			return fmt.Errorf("material export: toon ramp: %w", err)
		}
		rim, err := mediatrimsheet.GenerateRimLUT(mediatrimsheet.RimLUTOptions{Power: mediatrimsheet.DefaultRimPower, Threshold: mediatrimsheet.DefaultRimThreshold, Softness: mediatrimsheet.DefaultRimSoftness})
		if err != nil {
			return fmt.Errorf("material export: rim LUT: %w", err)
		}
		if err := mediaexr.WritePNG(t.ramp, ramp.Image); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(t.rim, rim.Image); err != nil {
			return err
		}
		t.params = toonshader.PackParameters(ramp.Bands, ramp.Softness, ramp.SpecularColor, toonshader.DefaultOutlineColor, toonshader.DefaultOutlineWidth)
	} else {
		data, err := os.ReadFile(filepath.Join(o.Pack, "shader_pack.json"))
		if err != nil {
			return fmt.Errorf("material export: toon pack: %w", err)
		}
		var manifest struct {
			ToonRamp struct {
				File          string  `json:"file"`
				Bands         int     `json:"bands"`
				Softness      float64 `json:"softness"`
				SpecularColor string  `json:"specularColor"`
			} `json:"toonRamp"`
			RimLUT struct {
				File string `json:"file"`
			} `json:"rimLut"`
			Parameters *toonshader.Parameters `json:"parameters"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return fmt.Errorf("material export: toon pack: shader_pack.json: %w", err)
		}
		if manifest.Parameters != nil {
			t.params = *manifest.Parameters
		} else {
			// A pack written before shader_pack.json carried the parameters.
			t.params = toonshader.PackParameters(manifest.ToonRamp.Bands, manifest.ToonRamp.Softness, manifest.ToonRamp.SpecularColor, toonshader.DefaultOutlineColor, toonshader.DefaultOutlineWidth)
			t.params.ToonRamp, t.params.RimLUT = manifest.ToonRamp.File, manifest.RimLUT.File
		}
		for _, c := range []struct{ src, dst string }{{t.params.ToonRamp, t.ramp}, {t.params.RimLUT, t.rim}} {
			if c.src == "" || filepath.Base(c.src) != c.src {
				return fmt.Errorf("material export: toon pack: texture %q must be a file beside shader_pack.json", c.src)
			}
			b, err := os.ReadFile(filepath.Join(o.Pack, c.src))
			if err != nil {
				return fmt.Errorf("material export: toon pack: %w", err)
			}
			if err := mediaexr.WriteFile(c.dst, b); err != nil {
				return err
			}
		}
	}
	t.params.ToonRamp, t.params.RimLUT, t.params.BaseTexture = toonRampFile, toonRimFile, ""
	if err := t.params.Validate(); err != nil {
		return fmt.Errorf("material export: toon pack: %w", err)
	}
	for _, f := range []string{t.ramp, t.rim} {
		// The lookup textures hold colours, so they import as sRGB as a base colour map does.
		if err := x.settingsFor(f, []string{"baseColorTexture"}, false); err != nil {
			return err
		}
		x.written = append(x.written, f)
	}
	x.toon = t
	return nil
}

// toonParams returns the parameters of m's toon material: the shared ones, m's alpha cutoff, and what m's toon look sets.
func (x *matxExport) toonParams(m *matxMaterial) toonshader.Parameters {
	p := x.toon.params
	switch m.mode {
	case "mask":
		p.AlphaCutoff = min(max(m.cutoff, 0), 1)
	case "blend":
		x.note("%s: the toon shaders draw opaque or alpha-tested surfaces, so the blended material is drawn opaque", m.name)
	}
	if m.doubleSided {
		x.note("%s: the toon materials cull back faces; make a double-sided material two-sided by hand", m.name)
	}
	var extras map[string]json.RawMessage
	if json.Unmarshal(m.extras, &extras) != nil || extras[scenefbx.ToonExtrasKey] == nil {
		return p
	}
	var look scenefbx.ToonLook
	if err := json.Unmarshal(extras[scenefbx.ToonExtrasKey], &look); err != nil {
		x.note("%s: extras.%s is not a toon look, so it is ignored: %v", m.name, scenefbx.ToonExtrasKey, err)
		return p
	}
	clamp := func(v float32, lo, hi float64) float64 { return min(max(float64(v), lo), hi) }
	if look.Toon.Bands >= toonshader.MinBands && look.Toon.Bands <= toonshader.MaxBands {
		p.Bands = look.Toon.Bands
	}
	p.Threshold = clamp(look.Toon.Threshold, -1, 0.999)
	p.Softness = clamp(look.Toon.Smoothness, 0, 0.5)
	p.RimStrength = clamp(look.Toon.Rim, 0, 1)
	p.SpecularColor = "#000000"
	if _, err := toonshader.ParseHex(look.Toon.Specular); err == nil {
		p.SpecularColor = strings.ToLower(look.Toon.Specular)
		p.SpecularSize = toonshader.DefaultSpecularSize
		if look.Toon.SpecularSize > 0 {
			p.SpecularSize = clamp(look.Toon.SpecularSize, 0, 1)
		}
		p.SpecularSmoothness = clamp(look.Toon.SpecularSmoothness, 0, 0.5)
	}
	p.OutlineWidth = 0
	if o := look.Outline; o != nil {
		if _, err := toonshader.ParseHex(o.Color); err == nil {
			p.OutlineColor = strings.ToLower(o.Color)
		}
		p.OutlineWidth = clamp(o.Width, 0, toonshader.MaxOutlineWidth)
	}
	if look.Toon.ShadowColor != "" || look.Ramp != nil || look.RimColor != "" {
		x.note("%s: its toon look's shadow colour, ramp and rim colour come from the shared toon ramp and rim LUT instead", m.name)
	}
	if look.FaceShadow != nil || look.OutlineMask != nil || look.Toon.SpecularStrands {
		x.note("%s: the toon shaders draw no face shadow map, outline width mask or strand highlight", m.name)
	}
	return p
}

// writeToonShaders writes target's toon shaders into its directory and returns the directory.
func (x *matxExport) writeToonShaders(target string) (string, error) {
	dir := filepath.Join(x.outDir, target)
	files, err := toonshader.Shaders(target, x.toon.params)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		p := filepath.Join(dir, f.Name)
		if err := mediaexr.WriteFile(p, f.Data); err != nil {
			return "", err
		}
		x.written = append(x.written, p)
	}
	return dir, nil
}

// writeToonUnity writes KilnToon.shader and a .mat of it per material.
func (x *matxExport) writeToonUnity() ([]MatExportAsset, error) {
	dir, err := x.writeToonShaders(MatExportUnityURP)
	if err != nil {
		return nil, err
	}
	shader, err := os.ReadFile(filepath.Join(dir, toonshader.UnityShader))
	if err != nil {
		return nil, err
	}
	guid := toonshader.UnityShaderGUID(shader)
	return x.writeUnityMats(MatExportUnityURP, func(m *matxMaterial) (*unityMat, error) {
		u := newUnityMat(m.name)
		u.shaderName, u.shader = toonshader.UnityShaderName, guid
		base, err := x.imageSettings(m.baseTex)
		if err != nil {
			return nil, err
		}
		if base != "" {
			u.texs["kiln_base_texture"] = base
		}
		u.texs["kiln_toon_ramp"], u.texs["kiln_rim_lut"] = x.toon.ramp, x.toon.rim
		p := x.toonParams(m)
		u.colors["kiln_base_color"] = srgbColor([3]float64(m.baseColor[:3]), m.baseColor[3])
		for name, hex := range map[string]string{"kiln_specular_color": p.SpecularColor, "kiln_outline_color": p.OutlineColor} {
			c, _ := toonshader.ParseHex(hex)
			u.colors[name] = [4]float64{c[0], c[1], c[2], 1}
		}
		for name, v := range toonFloats(p) {
			u.floats[name] = v
		}
		if p.AlphaCutoff > 0 {
			u.queue, u.renderType = 2450, "TransparentCutout"
		}
		return u, nil
	})
}

// toonFloats are p's float parameters by name.
func toonFloats(p toonshader.Parameters) map[string]float64 {
	return map[string]float64{
		"kiln_bands":               float64(p.Bands),
		"kiln_threshold":           p.Threshold,
		"kiln_softness":            p.Softness,
		"kiln_ramp_v":              p.RampV,
		"kiln_specular_size":       p.SpecularSize,
		"kiln_specular_smoothness": p.SpecularSmoothness,
		"kiln_rim_strength":        p.RimStrength,
		"kiln_outline_width":       p.OutlineWidth,
		"kiln_alpha_cutoff":        p.AlphaCutoff,
	}
}

// writeToonGodot writes kiln_toon.gdshader, kiln_toon_outline.gdshader and a ShaderMaterial .tres of them per material, and the .import of every texture the materials reference.
func (x *matxExport) writeToonGodot() ([]MatExportAsset, error) {
	dir, err := x.writeToonShaders(MatExportGodot)
	if err != nil {
		return nil, err
	}
	rel := func(file string) (string, error) {
		r, err := filepath.Rel(dir, file)
		return filepath.ToSlash(r), err
	}
	ramp, err := rel(x.toon.ramp)
	if err != nil {
		return nil, err
	}
	rim, err := rel(x.toon.rim)
	if err != nil {
		return nil, err
	}
	imports := map[string]bool{x.toon.ramp: true, x.toon.rim: true}
	var assets []MatExportAsset
	for _, m := range x.materials {
		bindings := []MatExportBinding{{Property: "kiln_toon_ramp", File: x.rel(x.toon.ramp)}, {Property: "kiln_rim_lut", File: x.rel(x.toon.rim)}}
		gm := toonshader.GodotMaterial{Name: m.name, Shader: toonshader.GodotShader, Outline: toonshader.GodotOutline, Ramp: ramp, Rim: rim, Base: srgbColor([3]float64(m.baseColor[:3]), m.baseColor[3]), P: x.toonParams(m)}
		base, err := x.imageSettings(m.baseTex)
		if err != nil {
			return nil, err
		}
		if base != "" {
			if gm.BaseTexture, err = rel(base); err != nil {
				return nil, err
			}
			imports[base] = true
			bindings = append([]MatExportBinding{{Property: "kiln_base_texture", File: x.rel(base)}}, bindings...)
		}
		data, err := gm.Resource()
		if err != nil {
			return nil, err
		}
		p := filepath.Join(dir, m.stem+".tres")
		if err := mediaexr.WriteFile(p, data); err != nil {
			return nil, err
		}
		x.written = append(x.written, p)
		assets = append(assets, MatExportAsset{Target: MatExportGodot, File: x.rel(p), Shader: toonshader.GodotShader, Textures: bindings})
	}
	for _, file := range authorglb.SortedKeys(imports) {
		imp := file + ".import"
		if err := mediaexr.WriteFile(imp, authorglb.GodotTexImport(x.engineSettings(file, authorglb.TexEngineGodot), x.targets)); err != nil {
			return nil, err
		}
		x.written = append(x.written, imp)
	}
	return assets, nil
}

// writeToonUnreal writes the Custom expression code and one editor Python script that imports the textures, builds M_KilnToon and M_KilnToonOutline and creates a Material Instance of M_KilnToon per material and one outline instance for the model.
func (x *matxExport) writeToonUnreal(model string) ([]MatExportAsset, error) {
	dir, err := x.writeToonShaders(MatExportUnreal)
	if err != nil {
		return nil, err
	}
	script := filepath.Join(dir, "import_materials.py")
	stem := authorglb.GtexSanitizeName(strings.TrimSuffix(filepath.Base(model), filepath.Ext(model)))
	lib, err := toonshader.UnrealLibrary(x.toon.params)
	if err != nil {
		return nil, err
	}
	py := authorglb.TexJSONString
	vec := func(c [4]float64) string {
		return fmt.Sprintf("(%s, %s, %s, %s)", matxFloat(c[0]), matxFloat(c[1]), matxFloat(c[2]), matxFloat(c[3]))
	}
	lin := func(hex string) [4]float64 {
		c := toonshader.LinearHex(hex)
		return [4]float64{c[0], c[1], c[2], 1}
	}
	files := map[string]bool{}
	var assets []MatExportAsset
	var mats strings.Builder
	outlines := map[string]bool{}
	for _, m := range x.materials {
		p := x.toonParams(m)
		outlines[fmt.Sprintf("%s %v", p.OutlineColor, p.OutlineWidth)] = true
		bindings := []MatExportBinding{{Property: "kiln_toon_ramp", File: x.rel(x.toon.ramp)}, {Property: "kiln_rim_lut", File: x.rel(x.toon.rim)}}
		var texs []string
		base, err := x.imageSettings(m.baseTex)
		if err != nil {
			return nil, err
		}
		if base != "" {
			files[base] = true
			bindings = append([]MatExportBinding{{Property: "kiln_base_texture", File: x.rel(base)}}, bindings...)
			texs = append(texs, fmt.Sprintf("%s: %s", py("kiln_base_texture"), py(unrealAssetName(base))))
		}
		var scalars []string
		for _, name := range authorglb.SortedKeys(toonFloats(p)) {
			if name != "kiln_outline_width" {
				scalars = append(scalars, fmt.Sprintf("%s: %s", py(name), matxFloat(toonFloats(p)[name])))
			}
		}
		vectors := []string{fmt.Sprintf("%s: %s", py("kiln_base_color"), vec(m.baseColor)), fmt.Sprintf("%s: %s", py("kiln_specular_color"), vec(lin(p.SpecularColor)))}
		name := "MI_" + m.stem
		fmt.Fprintf(&mats, "    {\n        \"name\": %s,\n        \"textures\": {%s},\n        \"scalars\": {%s},\n        \"vectors\": {%s},\n    },\n", py(name), strings.Join(texs, ", "), strings.Join(scalars, ", "), strings.Join(vectors, ", "))
		assets = append(assets, MatExportAsset{Target: MatExportUnreal, File: x.rel(script) + "#" + name, Shader: "M_KilnToon", Textures: bindings})
	}
	if len(outlines) > 1 {
		x.note("unreal: a mesh has one Overlay Material, so every material shares MI_%s_Outline, with the toon pack's outline", stem)
	}
	rampRel, err := filepath.Rel(dir, x.toon.ramp)
	if err != nil {
		return nil, err
	}
	rimRel, err := filepath.Rel(dir, x.toon.rim)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Toon materials of %s, written by kiln material -engine unreal -toon.\n", filepath.Base(model))
	b.WriteString("# Run in the Unreal Editor (Tools > Execute Python Script): it imports the textures beside this script into DEST, builds M_KilnToon and M_KilnToonOutline from the Custom expression code beside it and creates a Material Instance of M_KilnToon per material and one of M_KilnToonOutline for the model.\n")
	b.WriteString("# Left to do by hand: assigning the instances to the mesh's material slots and the outline instance as its Overlay Material, and driving kiln_light_direction, kiln_light_color and kiln_ambient_color from the scene's key light.\n")
	fmt.Fprintf(&b, "import os\n\nimport unreal\n\nDEST = %s\n\n", py("/Game/Kiln/"+stem))
	b.WriteString(lib)
	b.WriteString("\n# base colour texture asset name: file relative to this script, sRGB, compression settings\nTEXTURES = {\n")
	for _, file := range authorglb.SortedKeys(files) {
		t := x.engineSettings(file, authorglb.TexEngineUnreal)
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "    %s: (%s, %s, unreal.TextureCompressionSettings.%s),\n", py(unrealAssetName(file)), py(filepath.ToSlash(rel)), map[bool]string{true: "True", false: "False"}[t.SRGB], authorglb.UnrealTexCompression(t, x.targets))
	}
	b.WriteString("}\n\nMATERIALS = [\n")
	b.WriteString(mats.String())
	b.WriteString("]\n")
	oc := lin(x.toon.params.OutlineColor)
	fmt.Fprintf(&b, `

def import_textures():
    tasks = []
    for name, (rel, _, _) in TEXTURES.items():
        task = unreal.AssetImportTask()
        task.filename = os.path.normpath(os.path.join(HERE, rel))
        task.destination_path = DEST + "/Textures"
        task.destination_name = name
        task.automated = True
        task.replace_existing = True
        task.save = False
        tasks.append(task)
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)
    textures = {}
    for name, (_, srgb, compression) in TEXTURES.items():
        tex = unreal.EditorAssetLibrary.load_asset(DEST + "/Textures/" + name)
        if tex is None:
            raise RuntimeError("kiln: texture %%s did not import" %% name)
        tex.set_editor_property("srgb", srgb)
        tex.set_editor_property("compression_settings", compression)
        unreal.EditorAssetLibrary.save_loaded_asset(tex)
        textures[name] = tex
    return textures


luts = kiln_import_textures(DEST + "/Textures", {"T_kiln_toon_ramp": %s, "T_kiln_rim_lut": %s})
textures = import_textures()
parent, outline_parent = build_kiln_toon(DEST, luts["T_kiln_toon_ramp"], luts["T_kiln_rim_lut"])
for spec in MATERIALS:
    kiln_instance(DEST, spec["name"], parent, {param: textures[name] for param, name in spec["textures"].items()}, spec["scalars"], spec["vectors"])
kiln_instance(DEST, %s, outline_parent, {}, {"kiln_outline_width": %s}, {"kiln_outline_color": %s})
unreal.log("kiln: created %%d toon material instance(s) in %%s" %% (len(MATERIALS), DEST))
`, py(filepath.ToSlash(rampRel)), py(filepath.ToSlash(rimRel)), py("MI_"+stem+"_Outline"), matxFloat(x.toon.params.OutlineWidth), vec(oc))
	if err := mediaexr.WriteFile(script, []byte(b.String())); err != nil {
		return nil, err
	}
	x.written = append(x.written, script)
	return assets, nil
}
