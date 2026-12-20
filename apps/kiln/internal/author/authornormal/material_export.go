package authornormal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
)

// Engines ExportMaterials writes native material assets for.
const (
	MatExportUnityURP  = "unity-urp"
	MatExportUnityHDRP = "unity-hdrp"
	MatExportGodot     = "godot"
	MatExportUnreal    = "unreal"
	MatExportMtlx      = "mtlx"
	MatExportNSGo      = "nsgo"
)

// MaterialExportTargets lists the -export targets of ExportMaterials.
var MaterialExportTargets = []string{MatExportUnityURP, MatExportUnityHDRP, MatExportGodot, MatExportUnreal, MatExportMtlx, MatExportNSGo}

// MaterialExportOptions configures ExportMaterials.
type MaterialExportOptions struct {
	// Targets are MaterialExportTargets entries; at least one.
	Targets []string
	// OutDir receives textures/, one directory per target and materials.json.
	OutDir string
	// MtlxShader is the surface shader of the mtlx target: scene.MtlxOpenPBR (or empty) or scene.MtlxStandardSurface.
	MtlxShader string
	// ShadingMap assigns character shading roles by material name ahead of extras.kiln_shading and the roles names and extensions imply.
	ShadingMap []ShadingMapRule
	// Toon, when set, exports every material as a toon material of kiln's engine toon shaders instead of the engine's lit material; the targets must be ToonExportTargets.
	Toon *ToonExportOptions
	// HeightMap gives materials, by name, the parallax height map the nsgo target writes as heightMap: glTF has no height slot, so a model carries none of its own. It needs nsgo among the targets.
	HeightMap []HeightMapRule
	// HeightDepth is the relief depth of HeightMap's maps in metres, black to white; 0 is DefaultHeightDepth.
	HeightDepth float64
}

// MaterialExportReport is the summary ExportMaterials writes to materials.json; the paths of assets and textures in it are relative to OutDir.
type MaterialExportReport struct {
	Model     string              `json:"model"`
	OutDir    string              `json:"outDir"`
	Targets   []string            `json:"targets"`
	Materials []MatExportMaterial `json:"materials"`
	// Written lists every file written, sorted, materials.json included.
	Written []string `json:"written"`
	// Notes are what an engine cannot express of the source materials.
	Notes []string `json:"notes,omitempty"`
	// Toon is the toon mode's shared parameters and lookup textures, nil outside it.
	Toon *ToonExportReport `json:"toon,omitempty"`
}

// MatExportMaterial is one glTF material and the assets written for it.
type MatExportMaterial struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	// Mode is the glTF alphaMode in lower case: opaque, mask or blend.
	Mode        string `json:"mode"`
	DoubleSided bool   `json:"doubleSided,omitempty"`
	Unlit       bool   `json:"unlit,omitempty"`
	// Features are the glTF material extensions the exporter maps: clearcoat, transmission, volume, emissive_strength, ior.
	Features []string `json:"features,omitempty"`
	// Shading is the character shading role (skin, eye or hair) and ShadingFrom where it comes from: map, extras, name or extension.
	Shading     string           `json:"shading,omitempty"`
	ShadingFrom string           `json:"shadingFrom,omitempty"`
	Assets      []MatExportAsset `json:"assets"`
}

// MatExportAsset is the asset written for one material on one target.
type MatExportAsset struct {
	Target string `json:"target"`
	File   string `json:"file"`
	// Shader is the Unity shader, the Godot resource type, the Unreal parent material instance, the MaterialX surface shader's node definition or the NSGo Game material's shading (pbr, unlit or toon).
	Shader   string             `json:"shader"`
	Keywords []string           `json:"keywords,omitempty"`
	Textures []MatExportBinding `json:"textures,omitempty"`
}

// MatExportBinding is a texture an asset samples.
type MatExportBinding struct {
	// Property is the shader property, material field or material parameter.
	Property string `json:"property"`
	File     string `json:"file"`
	// GUID is the Unity asset guid from the texture's .meta.
	GUID string `json:"guid,omitempty"`
	// Channel is the channel Godot reads.
	Channel string `json:"channel,omitempty"`
}

// matxTex is a texture slot of a glTF material resolved to an image file.
type matxTex struct {
	image    int
	file     string
	texCoord int
	// transform reports a KHR_texture_transform, which only the mtlx target applies: offset and scale, and rotation, which it does not.
	transform     bool
	offset, scale [2]float64
	rotation      float64
	wrapS, wrapT  int
}

// matxMaterial is a glTF material with every factor resolved to its default.
type matxMaterial struct {
	index                        int
	name, stem                   string
	mode                         string
	cutoff                       float64
	doubleSided, unlit           bool
	baseColor                    [4]float64
	baseTex                      *matxTex
	metallic, roughness          float64
	mrTex                        *matxTex
	normalTex                    *matxTex
	normalScale                  float64
	occTex                       *matxTex
	occStrength                  float64
	emissive                     [3]float64
	emissiveStrength             float64
	emissiveTex                  *matxTex
	clearcoat                    bool
	ccFactor, ccRough            float64
	ccTex, ccRoughTex, ccNormTex *matxTex
	ccNormScale                  float64
	sheenColor                   [3]float64
	sheenRough                   float64
	sheenTex, sheenRoughTex      *matxTex
	specular                     bool
	specFactor                   float64
	specColor                    [3]float64
	specTex, specColorTex        *matxTex
	anisotropy, anisoRotation    float64
	anisoTex                     *matxTex
	transmission                 bool
	transFactor                  float64
	transTex                     *matxTex
	volume                       bool
	thickness, attDistance       float64
	attColor                     [3]float64
	thickTex                     *matxTex
	ior                          float64
	hasIOR, hasStrength          bool
	// shading is the character shading, nil for none.
	shading *matxShading
	// extras are the glTF material's extras, where a toon look rides (scenefbx.ToonExtrasKey).
	extras json.RawMessage
	// diffuse is the KHR_materials_diffuse_transmission, nil for none.
	diffuse *matxDiffuseTransmission
	// height is the parallax height map MaterialExportOptions.HeightMap gives the material, nil for none.
	height *matxHeight
}

func (m *matxMaterial) features() []string {
	var f []string
	for _, c := range []struct {
		on   bool
		name string
	}{{m.clearcoat, "clearcoat"}, {m.transmission, "transmission"}, {m.volume, "volume"}, {m.hasStrength, "emissive_strength"}, {m.hasIOR, "ior"}} {
		if c.on {
			f = append(f, c.name)
		}
	}
	return f
}

// emits reports whether the material emits light: glTF multiplies the emissive texture by emissiveFactor, which defaults to black.
func (m *matxMaterial) emits() bool {
	return m.emissive != [3]float64{} && m.emissiveStrength > 0
}

// matxExport carries the state of one ExportMaterials run.
type matxExport struct {
	outDir, texDir string
	materials      []*matxMaterial
	uses           []scenecore2.GLBImageUse
	targets        []authorglb.TexTarget
	// settings are the texture settings of every file an asset references, by absolute path.
	settings map[string]authorglb.TexSettingsTexture
	images   map[string]image.Image
	written  []string
	notes    []string
	// engines reports a target other than mtlx and nsgo, whose writers neither apply texture transforms nor read a second UV set.
	engines bool
	// shadingMap is MaterialExportOptions.ShadingMap; profiles are the guids of the HDRP diffusion profiles written, by matxShading.profileKey.
	shadingMap []ShadingMapRule
	profiles   map[string]string
	// toon is the toon mode's state, nil outside it.
	toon *matxToon
	// heightDepth is MaterialExportOptions.HeightDepth, its default filled in.
	heightDepth float64
}

// ExportMaterials writes the materials of the binary glTF model as engine-native assets: a Unity material (.mat) per material for URP and HDRP with the texture .meta files whose guids they reference, a Godot StandardMaterial3D (.tres) per material, and an Unreal editor Python script that imports the textures and creates a Material Instance per material, and an NSGo Game material file (.material.yaml) per material. Embedded images are unpacked to OutDir/textures as glbtex does, maps an engine packs differently (Unity's metallic-smoothness, mask and clear coat maps, HDRP's thickness map, Godot's clear coat map) are packed there with texpack's channel packer, and materials.json records which asset uses which texture. A material with a character shading role, from ShadingMap, extras.kiln_shading, a role word in its name or, for skin, diffuse transmission through a volume, takes each engine's skin, eye or hair shading instead of its standard lit model.
func ExportMaterials(model string, opts MaterialExportOptions) (MaterialExportReport, error) {
	var targets []string
	for _, t := range MaterialExportTargets {
		if slices.Contains(opts.Targets, t) {
			targets = append(targets, t)
		}
	}
	for _, t := range opts.Targets {
		if !slices.Contains(MaterialExportTargets, t) {
			return MaterialExportReport{}, fmt.Errorf("material export: target %q must be one of %s", t, strings.Join(MaterialExportTargets, ", "))
		}
	}
	if len(targets) == 0 {
		return MaterialExportReport{}, fmt.Errorf("material export: no targets")
	}
	if opts.Toon != nil {
		for _, t := range targets {
			if !slices.Contains(ToonExportTargets, t) {
				return MaterialExportReport{}, fmt.Errorf("material export: toon materials are written for %s, not %s", strings.Join(ToonExportTargets, ", "), t)
			}
		}
	}
	if opts.OutDir == "" {
		return MaterialExportReport{}, fmt.Errorf("material export: no output directory")
	}
	if sceneexportmtlx.MtlxShaderDef(opts.MtlxShader) == "" {
		return MaterialExportReport{}, fmt.Errorf("material export: MaterialX shader %q must be one of %s", opts.MtlxShader, strings.Join(sceneexportmtlx.MtlxShaders, ", "))
	}
	texTargets, err := authorglb.ParseTexTargets(authorglb.DefaultTexTargets)
	if err != nil {
		return MaterialExportReport{}, err
	}
	x := &matxExport{outDir: opts.OutDir, texDir: filepath.Join(opts.OutDir, "textures"), targets: texTargets, settings: map[string]authorglb.TexSettingsTexture{}, images: map[string]image.Image{}, shadingMap: opts.ShadingMap, profiles: map[string]string{}, engines: slices.ContainsFunc(targets, func(t string) bool { return t != MatExportMtlx && t != MatExportNSGo })}
	for _, d := range append([]string{x.texDir}, targets...) {
		if err := os.MkdirAll(filepath.Join(opts.OutDir, filepath.Base(d)), 0o755); err != nil {
			return MaterialExportReport{}, err
		}
	}
	if err := x.load(model); err != nil {
		return MaterialExportReport{}, err
	}
	if len(opts.HeightMap) > 0 {
		if err := x.resolveHeights(model, targets, opts.HeightMap, opts.HeightDepth); err != nil {
			return MaterialExportReport{}, err
		}
	}
	rep := MaterialExportReport{Model: model, OutDir: opts.OutDir, Targets: targets, Materials: []MatExportMaterial{}}
	if opts.Toon != nil {
		if err := x.prepareToon(*opts.Toon); err != nil {
			return MaterialExportReport{}, err
		}
		rep.Toon = &ToonExportReport{Parameters: x.toon.params, ToonRamp: x.rel(x.toon.ramp), RimLUT: x.rel(x.toon.rim)}
	}
	for _, m := range x.materials {
		mm := MatExportMaterial{Index: m.index, Name: m.name, Mode: m.mode, DoubleSided: m.doubleSided, Unlit: m.unlit, Features: m.features()}
		if m.shading != nil {
			mm.Shading, mm.ShadingFrom = m.shading.role, m.shading.from
		}
		rep.Materials = append(rep.Materials, mm)
	}
	for _, target := range targets {
		var assets []MatExportAsset
		switch {
		case x.toon != nil && target == MatExportUnityURP:
			assets, err = x.writeToonUnity()
		case x.toon != nil && target == MatExportGodot:
			assets, err = x.writeToonGodot()
		case x.toon != nil && target == MatExportUnreal:
			assets, err = x.writeToonUnreal(model)
		case target == MatExportUnityURP, target == MatExportUnityHDRP:
			assets, err = x.writeUnity(target)
		case target == MatExportGodot:
			assets, err = x.writeGodot()
		case target == MatExportUnreal:
			assets, err = x.writeUnreal(model)
		case target == MatExportMtlx:
			assets, err = x.writeMtlx(opts.MtlxShader)
		case target == MatExportNSGo:
			assets, err = x.writeNSGo()
		}
		if err != nil {
			return rep, err
		}
		for i := range assets {
			rep.Materials[i].Assets = append(rep.Materials[i].Assets, assets[i])
		}
	}
	summary := filepath.Join(opts.OutDir, "materials.json")
	x.written = append(x.written, summary)
	for _, p := range x.written {
		rep.Written = append(rep.Written, x.rel(p))
	}
	slices.Sort(rep.Written)
	rep.Written = slices.Compact(rep.Written)
	rep.Notes = x.notes
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return rep, err
	}
	if err := mediaexr.WriteFile(summary, append(data, '\n')); err != nil {
		return rep, err
	}
	return rep, nil
}

// rel is p relative to the output directory, with forward slashes.
func (x *matxExport) rel(p string) string {
	r, err := filepath.Rel(x.outDir, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

func (x *matxExport) note(format string, args ...any) {
	n := fmt.Sprintf(format, args...)
	if !slices.Contains(x.notes, n) {
		x.notes = append(x.notes, n)
	}
}

// load unpacks the model's images to the texture directory and resolves its materials.
func (x *matxExport) load(model string) error {
	glb, err := os.ReadFile(model)
	if err != nil {
		return err
	}
	c, err := authorglb.GtexUnpackGLB(glb)
	if err != nil {
		return fmt.Errorf("material export: %s: %w", model, err)
	}
	images, err := authorglb.GtexParseObjectArray(c.Doc, "images")
	if err != nil {
		return fmt.Errorf("material export: %s: images: %w", model, err)
	}
	x.uses = scenecore4.GLBImageUses(c.Doc, len(images))
	files := make([]string, len(images))
	embedded := false
	for i, im := range images {
		uri := authorglb.RawString(im, "uri")
		switch {
		case uri == "" || strings.HasPrefix(uri, "data:"):
			embedded = true
		case strings.Contains(uri, "://") || strings.HasPrefix(uri, "/"):
			x.note("image %d is not a file beside the model, so materials sampling it go without it", i)
		default:
			if u, err := url.PathUnescape(uri); err == nil {
				uri = u
			}
			src, err := os.ReadFile(filepath.Join(filepath.Dir(model), filepath.FromSlash(uri)))
			if err != nil {
				return fmt.Errorf("material export: image %d: %w", i, err)
			}
			base := filepath.Base(uri)
			dst := filepath.Join(x.texDir, fmt.Sprintf("tex_%02d_%s%s", i, authorglb.GtexSanitizeName(strings.TrimSuffix(base, filepath.Ext(base))), strings.ToLower(filepath.Ext(base))))
			if err := mediaexr.WriteFile(dst, src); err != nil {
				return err
			}
			files[i] = dst
			x.written = append(x.written, dst)
		}
	}
	if embedded {
		manifest, err := authorglb.UnpackGLBTextures(model, x.texDir)
		if err != nil {
			return fmt.Errorf("material export: %w", err)
		}
		for _, e := range manifest.Textures {
			files[e.Index] = filepath.Join(x.texDir, e.File)
			x.written = append(x.written, files[e.Index])
		}
		x.written = append(x.written, filepath.Join(x.texDir, "manifest.json"))
	}
	return x.resolveMaterials(c.Doc, files)
}

type matxTexRef struct {
	Index      *int                       `json:"index"`
	TexCoord   int                        `json:"texCoord"`
	Scale      *float64                   `json:"scale"`
	Strength   *float64                   `json:"strength"`
	Extensions map[string]json.RawMessage `json:"extensions"`
}

func (x *matxExport) resolveMaterials(doc map[string]json.RawMessage, files []string) error {
	var textures []struct {
		Source  *int `json:"source"`
		Sampler *int `json:"sampler"`
	}
	if raw, ok := doc["textures"]; ok {
		if err := json.Unmarshal(raw, &textures); err != nil {
			return fmt.Errorf("material export: textures: %w", err)
		}
	}
	var samplers []struct {
		WrapS *int `json:"wrapS"`
		WrapT *int `json:"wrapT"`
	}
	if raw, ok := doc["samplers"]; ok {
		if err := json.Unmarshal(raw, &samplers); err != nil {
			return fmt.Errorf("material export: samplers: %w", err)
		}
	}
	var mats []struct {
		Name string `json:"name"`
		PBR  *struct {
			BaseColorFactor          []float64   `json:"baseColorFactor"`
			BaseColorTexture         *matxTexRef `json:"baseColorTexture"`
			MetallicFactor           *float64    `json:"metallicFactor"`
			RoughnessFactor          *float64    `json:"roughnessFactor"`
			MetallicRoughnessTexture *matxTexRef `json:"metallicRoughnessTexture"`
		} `json:"pbrMetallicRoughness"`
		NormalTexture    *matxTexRef                `json:"normalTexture"`
		OcclusionTexture *matxTexRef                `json:"occlusionTexture"`
		EmissiveTexture  *matxTexRef                `json:"emissiveTexture"`
		EmissiveFactor   []float64                  `json:"emissiveFactor"`
		AlphaMode        string                     `json:"alphaMode"`
		AlphaCutoff      *float64                   `json:"alphaCutoff"`
		DoubleSided      bool                       `json:"doubleSided"`
		Extensions       map[string]json.RawMessage `json:"extensions"`
		Extras           json.RawMessage            `json:"extras"`
	}
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &mats); err != nil {
			return fmt.Errorf("material export: materials: %w", err)
		}
	}
	if len(mats) == 0 {
		return fmt.Errorf("material export: the model has no materials")
	}
	tex := func(r *matxTexRef) *matxTex {
		if r == nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(textures) {
			return nil
		}
		src := textures[*r.Index].Source
		if src == nil || *src < 0 || *src >= len(files) || files[*src] == "" {
			return nil
		}
		t := &matxTex{image: *src, file: files[*src], texCoord: r.TexCoord, scale: [2]float64{1, 1}, wrapS: 10497, wrapT: 10497}
		if s := textures[*r.Index].Sampler; s != nil && *s >= 0 && *s < len(samplers) {
			if w := samplers[*s].WrapS; w != nil {
				t.wrapS = *w
			}
			if w := samplers[*s].WrapT; w != nil {
				t.wrapT = *w
			}
		}
		if raw, ok := r.Extensions["KHR_texture_transform"]; ok {
			t.transform = true
			var tt struct {
				Offset   []float64 `json:"offset"`
				Scale    []float64 `json:"scale"`
				Rotation float64   `json:"rotation"`
				TexCoord *int      `json:"texCoord"`
			}
			_ = json.Unmarshal(raw, &tt)
			if len(tt.Offset) == 2 {
				copy(t.offset[:], tt.Offset)
			}
			if len(tt.Scale) == 2 {
				copy(t.scale[:], tt.Scale)
			}
			t.rotation = tt.Rotation
			if tt.TexCoord != nil {
				t.texCoord = *tt.TexCoord
			}
		}
		return t
	}
	orDefault := func(p *float64, d float64) float64 {
		if p == nil {
			return d
		}
		return *p
	}
	stems := map[string]int{}
	for i, src := range mats {
		m := &matxMaterial{index: i, name: src.Name, baseColor: [4]float64{1, 1, 1, 1}, metallic: 1, roughness: 1, normalScale: 1, occStrength: 1, emissiveStrength: 1, cutoff: orDefault(src.AlphaCutoff, 0.5), doubleSided: src.DoubleSided, ior: 1.5}
		if m.name == "" {
			m.name = fmt.Sprintf("material_%d", i)
		}
		m.stem = authorglb.GtexSanitizeName(m.name)
		if n := stems[strings.ToLower(m.stem)]; n > 0 {
			m.stem = fmt.Sprintf("%s_%d", m.stem, i)
		}
		stems[strings.ToLower(m.stem)]++
		switch src.AlphaMode {
		case "MASK":
			m.mode = "mask"
		case "BLEND":
			m.mode = "blend"
		default:
			m.mode = "opaque"
		}
		if p := src.PBR; p != nil {
			if len(p.BaseColorFactor) == 4 {
				copy(m.baseColor[:], p.BaseColorFactor)
			}
			m.baseTex = tex(p.BaseColorTexture)
			m.metallic = orDefault(p.MetallicFactor, 1)
			m.roughness = orDefault(p.RoughnessFactor, 1)
			m.mrTex = tex(p.MetallicRoughnessTexture)
		}
		if m.normalTex = tex(src.NormalTexture); m.normalTex != nil {
			m.normalScale = orDefault(src.NormalTexture.Scale, 1)
		}
		if m.occTex = tex(src.OcclusionTexture); m.occTex != nil {
			m.occStrength = orDefault(src.OcclusionTexture.Strength, 1)
		}
		m.emissiveTex = tex(src.EmissiveTexture)
		if len(src.EmissiveFactor) == 3 {
			copy(m.emissive[:], src.EmissiveFactor)
		}
		ext := func(name string, v any) bool {
			raw, ok := src.Extensions[name]
			if ok && v != nil {
				_ = json.Unmarshal(raw, v)
			}
			return ok
		}
		m.unlit = ext("KHR_materials_unlit", nil)
		var es struct {
			EmissiveStrength *float64 `json:"emissiveStrength"`
		}
		if m.hasStrength = ext("KHR_materials_emissive_strength", &es); m.hasStrength {
			m.emissiveStrength = orDefault(es.EmissiveStrength, 1)
		}
		var cc struct {
			Factor        *float64    `json:"clearcoatFactor"`
			Texture       *matxTexRef `json:"clearcoatTexture"`
			Rough         *float64    `json:"clearcoatRoughnessFactor"`
			RoughTexture  *matxTexRef `json:"clearcoatRoughnessTexture"`
			NormalTexture *matxTexRef `json:"clearcoatNormalTexture"`
		}
		if m.clearcoat = ext("KHR_materials_clearcoat", &cc); m.clearcoat {
			m.ccFactor, m.ccRough = orDefault(cc.Factor, 0), orDefault(cc.Rough, 0)
			m.ccTex, m.ccRoughTex, m.ccNormTex = tex(cc.Texture), tex(cc.RoughTexture), tex(cc.NormalTexture)
			if m.ccNormTex != nil {
				m.ccNormScale = orDefault(cc.NormalTexture.Scale, 1)
			}
		}
		var sh struct {
			Color        []float64   `json:"sheenColorFactor"`
			ColorTexture *matxTexRef `json:"sheenColorTexture"`
			Rough        *float64    `json:"sheenRoughnessFactor"`
			RoughTexture *matxTexRef `json:"sheenRoughnessTexture"`
		}
		if ext("KHR_materials_sheen", &sh) {
			if len(sh.Color) == 3 {
				copy(m.sheenColor[:], sh.Color)
			}
			m.sheenRough, m.sheenTex, m.sheenRoughTex = orDefault(sh.Rough, 0), tex(sh.ColorTexture), tex(sh.RoughTexture)
		}
		var sp struct {
			Factor       *float64    `json:"specularFactor"`
			Texture      *matxTexRef `json:"specularTexture"`
			Color        []float64   `json:"specularColorFactor"`
			ColorTexture *matxTexRef `json:"specularColorTexture"`
		}
		m.specColor = [3]float64{1, 1, 1}
		if m.specular = ext("KHR_materials_specular", &sp); m.specular {
			m.specFactor, m.specTex, m.specColorTex = orDefault(sp.Factor, 1), tex(sp.Texture), tex(sp.ColorTexture)
			if len(sp.Color) == 3 {
				copy(m.specColor[:], sp.Color)
			}
		}
		var an struct {
			Strength *float64    `json:"anisotropyStrength"`
			Rotation *float64    `json:"anisotropyRotation"`
			Texture  *matxTexRef `json:"anisotropyTexture"`
		}
		if ext("KHR_materials_anisotropy", &an) {
			m.anisotropy, m.anisoRotation, m.anisoTex = orDefault(an.Strength, 0), orDefault(an.Rotation, 0), tex(an.Texture)
		}
		var tr struct {
			Factor  *float64    `json:"transmissionFactor"`
			Texture *matxTexRef `json:"transmissionTexture"`
		}
		if m.transmission = ext("KHR_materials_transmission", &tr); m.transmission {
			m.transFactor, m.transTex = orDefault(tr.Factor, 0), tex(tr.Texture)
		}
		var vol struct {
			Thickness   *float64    `json:"thicknessFactor"`
			Texture     *matxTexRef `json:"thicknessTexture"`
			Distance    *float64    `json:"attenuationDistance"`
			AttenuColor []float64   `json:"attenuationColor"`
		}
		m.attColor = [3]float64{1, 1, 1}
		if m.volume = ext("KHR_materials_volume", &vol); m.volume {
			m.thickness, m.thickTex, m.attDistance = orDefault(vol.Thickness, 0), tex(vol.Texture), orDefault(vol.Distance, 0)
			if len(vol.AttenuColor) == 3 {
				copy(m.attColor[:], vol.AttenuColor)
			}
		}
		var ior struct {
			IOR *float64 `json:"ior"`
		}
		if m.hasIOR = ext("KHR_materials_ior", &ior); m.hasIOR {
			m.ior = orDefault(ior.IOR, 1.5)
		}
		var dtx struct {
			Factor       *float64    `json:"diffuseTransmissionFactor"`
			Texture      *matxTexRef `json:"diffuseTransmissionTexture"`
			Color        []float64   `json:"diffuseTransmissionColorFactor"`
			ColorTexture *matxTexRef `json:"diffuseTransmissionColorTexture"`
		}
		var dt *matxDiffuseTransmission
		if ext("KHR_materials_diffuse_transmission", &dtx) {
			dt = &matxDiffuseTransmission{factor: orDefault(dtx.Factor, 0), color: [3]float64{1, 1, 1}, tex: dtx.Texture != nil || dtx.ColorTexture != nil}
			if len(dtx.Color) == 3 {
				copy(dt.color[:], dtx.Color)
			}
		}
		m.shading = x.assignShading(m, src.Extras, dt)
		m.extras, m.diffuse = src.Extras, dt
		for _, t := range []*matxTex{m.baseTex, m.mrTex, m.normalTex, m.occTex, m.emissiveTex, m.ccTex, m.ccRoughTex, m.ccNormTex, m.transTex, m.thickTex} {
			if t == nil {
				continue
			}
			if t.transform && x.engines {
				x.note("%s: KHR_texture_transform is not applied; set the tiling and offset by hand", m.name)
			}
			if t.texCoord != 0 && x.engines {
				x.note("%s: a texture samples TEXCOORD_%d; Unity Lit and Godot's StandardMaterial3D sample the first UV set", m.name, t.texCoord)
			}
		}
		x.materials = append(x.materials, m)
	}
	return nil
}

// imageSettings records the texture settings of the model image i, from the material slots that sample it, as texsettings chooses them.
func (x *matxExport) imageSettings(t *matxTex) (string, error) {
	if t == nil {
		return "", nil
	}
	return t.file, x.settingsFor(t.file, x.uses[t.image].Slots, x.uses[t.image].Alpha)
}

// settingsFor records the texture settings of file, sampled by slots.
func (x *matxExport) settingsFor(file string, slots []string, alpha bool) error {
	if _, ok := x.settings[file]; ok {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	cfg, _, err := image.DecodeConfig(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("material export: %s: %w", file, err)
	}
	t := authorglb.TexSettingsTexture{File: file, Width: cfg.Width, Height: cfg.Height, Slots: slots, Alpha: alpha}
	t.Role, t.Conflict = authorglb.TexRole(slots)
	t.SRGB = t.Role == authorglb.TexRoleColor
	x.settings[file] = t
	return nil
}

// engineSettings is the texture settings of file with each target's format named for engine.
func (x *matxExport) engineSettings(file, engine string) authorglb.TexSettingsTexture {
	t := x.settings[file]
	t.Targets = nil
	for _, tg := range x.targets {
		format := authorglb.TexTargetFormat(tg.Format, t.Alpha)
		t.Targets = append(t.Targets, authorglb.TexTargetSetting{Name: tg.Name, Format: format, EngineFormat: authorglb.TexEngineFormat(engine, t, tg.Name, format, x.targets), MaxSize: tg.MaxSize})
	}
	return t
}

// matxChannel is one input of a packed map: a channel of a material texture, or a constant when tex is nil.
type matxChannel struct {
	tex      *matxTex
	channel  mediatexpack.ChannelSelect
	constant float64
	invert   bool
}

// pack writes the packed map name for m with texpack's channel packer, applies post to it and records its settings; it returns the file path.
func (x *matxExport) Pack(m *matxMaterial, name string, slots []string, ch [4]matxChannel, post func(*image.NRGBA)) (string, error) {
	var srcs [4]mediatexpack.ChannelSource
	for i, c := range ch {
		srcs[i] = mediatexpack.ChannelSource{Channel: c.channel, Constant: c.constant, Invert: c.invert}
		if c.tex == nil {
			continue
		}
		img, ok := x.images[c.tex.file]
		if !ok {
			f, err := os.Open(c.tex.file)
			if err != nil {
				return "", err
			}
			img, _, err = image.Decode(f)
			f.Close()
			if err != nil {
				return "", fmt.Errorf("material export: %s: decode %s: %w", m.name, c.tex.file, err)
			}
			x.images[c.tex.file] = img
		}
		srcs[i].Image = img
	}
	out, err := mediatexpack.PackChannels(srcs[0], srcs[1], srcs[2], srcs[3], mediatexpack.TexPackOptions{})
	if err != nil {
		return "", fmt.Errorf("material export: %s: %w", m.name, err)
	}
	if post != nil {
		post(out)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return "", err
	}
	p := filepath.Join(x.texDir, m.stem+"_"+name+".png")
	if err := mediaexr.WriteFile(p, buf.Bytes()); err != nil {
		return "", err
	}
	x.written = append(x.written, p)
	return p, x.settingsFor(p, slots, false)
}

// matxMap rewrites channel ch of every pixel of img as f of its value in [0, 1].
func matxMap(img *image.NRGBA, ch int, f func(v float64) float64) {
	for i := ch; i < len(img.Pix); i += 4 {
		v := math.Round(f(float64(img.Pix[i])/255) * 255)
		img.Pix[i] = uint8(max(0, min(255, v)))
	}
}

// texOr is the channel of t, or the constant when the material has no such texture.
func texOr(t *matxTex, ch mediatexpack.ChannelSelect, constant float64) matxChannel {
	if t == nil {
		return matxChannel{constant: constant}
	}
	return matxChannel{tex: t, channel: ch}
}

// matxSRGB encodes a linear color component in sRGB, as Unity and Godot store material colors; a component above 1 follows a 2.2 power so an HDR color keeps its intensity.
func matxSRGB(v float64) float64 {
	if v > 1 {
		return math.Pow(v, 1/2.2)
	}
	return authorcrowd.LinearToSRGB(v)
}

// matxFloat formats v as the shortest float32 decimal, as Unity and Godot write floats.
func matxFloat(v float64) string {
	s := fmt.Sprint(float32(v))
	if s == "-0" {
		return "0"
	}
	return s
}
