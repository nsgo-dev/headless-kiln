package authornormal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// ---- NSGo Game ----
//
// The nsgo target writes each material as an NSGo Game material resource (pkg/resource/material.go of v0.7.0), encoded with resource.Encode and parsed back with resource.ParseAs before it is written. Its texture paths are slash-separated from the project root, as NSGo Game resolves a material file's textures (scenemodel.ImageResolver): the nearest directory at or above OutDir holding game.yaml, else OutDir. A scene draws a model with one of the files through the object's material, which replaces every material of the model, or with materialOverlay lays the file's shading, toon, outline and rim over the model's own materials (sceneformat ObjectDoc.Material, format.go:1244).
//
// The fields map as NSGo Game's own glTF loader maps them (scenemodel gltfMaterial, build.go:2792), so a material file draws what the model draws: the base colour, metalness, roughness, emission, alpha mode and cutoff, double-sidedness, unlit, clear coat, transmission, IOR, sheen, anisotropy and diffuse transmission as subsurface scattering, and the base colour, normal, occlusion-roughness-metallic and emission maps, with the parallax height map MaterialExportOptions.HeightMap gives a lit material, since glTF has no height slot. A material with a toon look in its extras (kiln mesh -toon) shades as Kiln draws it (scenefbx.ToonLook.Apply): shading toon with the look's bands, threshold, softness, shadow colour, rim, highlight, face shadow map and outline. In the toon mode every other material takes the toon pack's bands, threshold, softness, highlight and outline, with NSGo Game's rim at the strength nsgoPackRim fits to the pack's rim LUT.

// nsgoMaterialExt is the extension of the material files.
const nsgoMaterialExt = ".material.yaml"

// writeNSGo writes an NSGo Game material file per material.
func (x *matxExport) writeNSGo() ([]MatExportAsset, error) {
	dir := filepath.Join(x.outDir, MatExportNSGo)
	root, err := nsgoProjectRoot(x.outDir)
	if err != nil {
		return nil, err
	}
	if len(x.materials) > 1 {
		x.note("nsgo: a scene object's material replaces every material of its model, so map each glTF material to its file in the model's import settings (model.materials), give each file to an object placing the mesh that uses it (modelMesh or modelNode), or lay one file's shading over the model's own materials with materialOverlay")
	}
	if x.toon != nil {
		// The pack shaders read their rim from a LUT of N·V and N·L once per light, where NSGo Game's toon rim is a ring of 1 - N·V alone (toon.rimThreshold and toon.rimSmoothness, pkg/resource/material.go:310), and their band colours from the pack's ramp at its own remap of N·L, which kiln does not resample into a toon.ramp.
		x.note("nsgo: NSGo Game's toon rim follows the view alone, so the toon materials shade with the pack's bands, threshold, softness, highlight and outline, without its ramp's band colours, and with NSGo Game's white rim at the strength closest to the pack's rim LUT, next to none for the default pack's")
	}
	var packRim float32
	if x.toon != nil {
		if packRim, err = nsgoPackRim(x.toon.rim, x.toon.params.RimStrength); err != nil {
			return nil, err
		}
	}
	var assets []MatExportAsset
	for _, m := range x.materials {
		w := nsgoWriter{x: x, m: m, root: root, packRim: packRim}
		rm, err := w.material()
		if err != nil {
			return nil, err
		}
		data, err := resource.Encode(rm)
		if err != nil {
			return nil, fmt.Errorf("material export: nsgo: %s: %w", m.name, err)
		}
		if _, err := resource.ParseAs[*resource.Material](data); err != nil {
			return nil, fmt.Errorf("material export: nsgo: %s: the written material does not load: %w", m.name, err)
		}
		p := filepath.Join(dir, m.stem+nsgoMaterialExt)
		if err := mediaexr.WriteFile(p, data); err != nil {
			return nil, err
		}
		x.written = append(x.written, p)
		shading := rm.Shading
		switch {
		case rm.Unlit:
			shading = "unlit"
		case shading == "":
			shading = "pbr"
		}
		assets = append(assets, MatExportAsset{Target: MatExportNSGo, File: x.rel(p), Shader: shading, Textures: w.bindings})
	}
	return assets, nil
}

// nsgoProjectRoot is the NSGo Game project dir belongs to: the nearest directory at or above dir holding game.yaml, else dir itself, absolute.
func nsgoProjectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return abs, nil
		}
		d = up
	}
}

// nsgoWriter builds the material file of one material.
type nsgoWriter struct {
	x        *matxExport
	m        *matxMaterial
	root     string
	bindings []MatExportBinding
	packRim  float32
	// clamp reports that the material's maps clamp, its repeat false, which a map of its own wrapping differently overrides.
	clamp bool
}

// path is file's slash-separated path from the project root, recorded as the texture of the material field prop.
func (w *nsgoWriter) path(prop, file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(w.root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("material export: nsgo: %s: texture %s is outside the project root %s", w.m.name, file, w.root)
	}
	w.bindings = append(w.bindings, MatExportBinding{Property: prop, File: w.x.rel(file)})
	return filepath.ToSlash(rel), nil
}

func (w *nsgoWriter) note(format string, args ...any) {
	w.x.note("nsgo: %s: "+format, append([]any{w.m.name}, args...)...)
}

// material is m as an NSGo Game material.
func (w *nsgoWriter) material() (*resource.Material, error) {
	m := w.m
	rm := &resource.Material{Header: resource.NewHeader(resource.KindMaterial), Name: m.name, BaseColor: nsgoColor([3]float64(m.baseColor[:3]), m.baseColor[3]), DoubleSided: m.doubleSided, Unlit: m.unlit}
	switch m.mode {
	case "mask":
		c := float32(min(max(m.cutoff, 0), 1))
		rm.Alpha = resource.AlphaSettings{Mode: "cutout", Cutoff: &c}
	case "blend":
		rm.Alpha.Mode = "blend"
	default:
		// Left out, NSGo Game blends a material whose base colour alpha is below 1.
		if m.baseColor[3] < 1 {
			rm.Alpha.Mode = "opaque"
		}
	}
	look, hasLook := nsgoToonLook(m)
	occ := m.occTex
	if hasLook && look.FaceShadow != nil || m.occStrength <= 0 {
		// A toon look's face shadow map rides in the occlusion texture at strength 0, which no PBR renderer draws as occlusion.
		occ = nil
	}
	w.sampling(rm, []*matxTex{m.baseTex, m.mrTex, occ}, m.normalTex, m.emissiveTex, m.ccTex, m.ccRoughTex, m.transTex, m.sheenTex, m.sheenRoughTex)
	if m.baseTex != nil {
		p, err := w.path("texture", m.baseTex.file)
		if err != nil {
			return nil, err
		}
		rm.Texture = p
	}
	if m.unlit {
		if m.height != nil {
			w.note("NSGo Game draws no height map on unlit shading (pkg/scenemodel/build.go:191), so the height map is left out")
		}
		return rm, nil
	}
	rm.Metallic = float32(min(max(m.metallic, 0), 1))
	rough := float32(min(max(m.roughness, 0), 1))
	rm.Roughness = &rough
	if err := w.orm(rm, occ); err != nil {
		return nil, err
	}
	if t := m.normalTex; t != nil {
		p, err := w.path("normalMap", t.file)
		if err != nil {
			return nil, err
		}
		rm.NormalMap = w.textureMap(p, t)
		if m.normalScale != 1 {
			s := float32(max(m.normalScale, 0))
			rm.NormalMap.Scale = &s
		}
	}
	if err := w.emission(rm); err != nil {
		return nil, err
	}
	if err := w.lobes(rm); err != nil {
		return nil, err
	}
	w.characterShading(rm)
	if err := w.height(rm, hasLook || w.x.toon != nil); err != nil {
		return nil, err
	}
	switch {
	case hasLook:
		if err := w.look(rm, look); err != nil {
			return nil, err
		}
	case w.x.toon != nil:
		nsgoPackToon(rm, w.x.toon.params, w.packRim)
	}
	return rm, nil
}

// DefaultHeightDepth is the relief depth in metres, black to white, of the height maps MaterialExportOptions.HeightMap gives materials when HeightDepth is 0: two centimetres, the mortar of a brick wall or the gaps between cobbles.
const DefaultHeightDepth = 0.02

// HeightMapRule gives the materials whose names match Glob the height map in the image File: a PNG or JPEG, its red channel white at the surface and black at the deepest, as kiln's tex* commands write their height maps.
type HeightMapRule struct {
	Glob string `json:"glob"`
	File string `json:"file"`
}

// ParseHeightMap parses glob=file pairs separated by commas, such as 'Brick*=bricks_height.png,Floor=cobble_height.png'. Globs follow path.Match and ignore case; the first that matches a material wins.
func ParseHeightMap(s string) ([]HeightMapRule, error) {
	var out []HeightMapRule
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		glob, file, ok := strings.Cut(part, "=")
		glob, file = strings.TrimSpace(glob), strings.TrimSpace(file)
		if !ok || glob == "" || file == "" {
			return nil, fmt.Errorf("%q: want glob=file", part)
		}
		if _, err := path.Match(strings.ToLower(glob), ""); err != nil {
			return nil, fmt.Errorf("%q: %w", glob, err)
		}
		out = append(out, HeightMapRule{Glob: glob, File: file})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no glob=file pairs in %q", s)
	}
	return out, nil
}

// matxHeight is a material's height map: the copy in the texture directory, its larger side in texels, and the metres of the model's surface one unit of the material's TEXCOORD_0 spans, 0 when no textured triangle draws the material.
type matxHeight struct {
	file        string
	size        int
	metresPerUV float64
}

// resolveHeights gives each material the first of rules matching its name, copying the map into the texture directory and measuring the material's texel scale on the model.
func (x *matxExport) resolveHeights(model string, targets []string, rules []HeightMapRule, depth float64) error {
	if !slices.Contains(targets, MatExportNSGo) {
		return fmt.Errorf("material export: height maps are written for %s, which is not among the targets", MatExportNSGo)
	}
	switch {
	case depth == 0:
		depth = DefaultHeightDepth
	case !(depth > 0) || math.IsInf(depth, 0):
		return fmt.Errorf("material export: height depth %g must be a positive number of metres", depth)
	}
	x.heightDepth = depth
	if len(targets) > 1 {
		x.note("height maps are written for %s only; the other targets' materials go without them", MatExportNSGo)
	}
	glb, err := os.ReadFile(model)
	if err != nil {
		return err
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return fmt.Errorf("material export: %s: %w", model, err)
	}
	used := make([]bool, len(rules))
	copied := map[string]*matxHeight{}
	for _, m := range x.materials {
		lower := strings.ToLower(m.name)
		ri := slices.IndexFunc(rules, func(r HeightMapRule) bool {
			ok, _ := path.Match(strings.ToLower(r.Glob), lower)
			return ok
		})
		if ri < 0 {
			continue
		}
		used[ri] = true
		h, ok := copied[rules[ri].File]
		if !ok {
			if h, err = x.copyHeight(rules[ri].File); err != nil {
				return err
			}
			copied[rules[ri].File] = h
		}
		hm := *h
		hm.metresPerUV = nsgoMetresPerUV(doc, m.index)
		m.height = &hm
	}
	for i, r := range rules {
		if !used[i] {
			x.note("height map %s=%s matches no material", r.Glob, r.File)
		}
	}
	return nil
}

// copyHeight copies the height map file into the texture directory, as height_<name> beside the model's own textures.
func (x *matxExport) copyHeight(file string) (*matxHeight, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("material export: height map: %w", err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" && format != "jpeg" {
		return nil, fmt.Errorf("material export: height map %s: want a PNG or JPEG image", file)
	}
	base := filepath.Base(file)
	dst := filepath.Join(x.texDir, "height_"+authorglb.GtexSanitizeName(strings.TrimSuffix(base, filepath.Ext(base)))+strings.ToLower(filepath.Ext(base)))
	if err := mediaexr.WriteFile(dst, data); err != nil {
		return nil, err
	}
	x.written = append(x.written, dst)
	return &matxHeight{file: dst, size: max(cfg.Width, cfg.Height)}, nil
}

// nsgoMetresPerUV is the metres of the model's surface one unit of TEXCOORD_0 spans on the triangles drawing material mat, in the default scene's world space: the square root of their world area over their UV area, so a stretched or non-square chart counts by its mean. It is 0 when no textured triangle draws mat.
func nsgoMetresPerUV(doc *gltf.Document, mat int) float64 {
	var world, uv float64
	for _, ni := range doc.DrawableNodes() {
		n := doc.Nodes[ni]
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			if p.Material != mat || p.Mode != gltf.ModeTriangles || len(p.TexCoords0) != len(p.Positions) {
				continue
			}
			idx := p.Indices
			if idx == nil {
				idx = make([]uint32, len(p.Positions))
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				a, b, c := int(idx[t]), int(idx[t+1]), int(idx[t+2])
				if a >= len(p.Positions) || b >= len(p.Positions) || c >= len(p.Positions) {
					continue
				}
				pa, pb, pc := n.WorldMatrix.TransformPoint(p.Positions[a]), n.WorldMatrix.TransformPoint(p.Positions[b]), n.WorldMatrix.TransformPoint(p.Positions[c])
				world += float64(pb.Sub(pa).Cross(pc.Sub(pa)).Len()) / 2
				ua, ub, uc := p.TexCoords0[a], p.TexCoords0[b], p.TexCoords0[c]
				uv += math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(uc.X-ua.X)*(ub.Y-ua.Y))) / 2
			}
		}
	}
	if !(world > 0) || !(uv > 0) || math.IsInf(world/uv, 0) {
		return 0
	}
	return math.Sqrt(world / uv)
}

// height sets rm's parallax height map. NSGo Game's heightMap.scale is the relief depth in repeats of the textures it shifts, after uv.scale (pkg/resource/material.go:56): the parallax march offsets the transformed UVs by scale times the view ray's tangent-space slope (render3d.ParallaxOcclusionWGSL), so a repeat is the unit of depth. One repeat spans metresPerUV over uv.scale metres of the surface, so the depth of HeightDepth metres is HeightDepth times uv.scale over metresPerUV repeats, uv.scale taken as the geometric mean of its two axes since the depth has one. The march takes one layer per texel of relief depth, so a ray at 45° steps about a texel at a time, at least NSGo Game's defaults and a quarter of that head on. Toon, unlit and transmissive shading draw no height map (pkg/scenemodel/build.go:191), so those materials go without it.
func (w *nsgoWriter) height(rm *resource.Material, toon bool) error {
	h := w.m.height
	if h == nil {
		return nil
	}
	switch {
	case toon:
		w.note("NSGo Game draws no height map on toon shading (pkg/scenemodel/build.go:191), so the height map is left out")
		return nil
	case rm.Transmission > 0:
		w.note("NSGo Game draws no height map on transmissive shading (pkg/scenemodel/build.go:191), so the height map is left out")
		return nil
	}
	p, err := w.path("heightMap", h.file)
	if err != nil {
		return err
	}
	rm.HeightMap = &resource.HeightMap{Texture: p}
	if h.metresPerUV <= 0 {
		w.note("no textured triangle draws the material, so its height map carves NSGo Game's default depth, %s texture repeats", matxFloat(float64(resource.DefaultHeightScale)))
		return nil
	}
	uvScale := rm.UV.Scale
	if uvScale == ([2]float32{}) {
		uvScale = [2]float32{1, 1}
	}
	scale := float32(w.x.heightDepth * math.Sqrt(math.Abs(float64(uvScale[0])*float64(uvScale[1]))) / h.metresPerUV)
	rm.HeightMap.Scale = &scale
	maxLayers := min(max(int(math.Ceil(float64(scale)*float64(h.size))), resource.DefaultHeightMaxLayers), resource.MaxHeightLayers)
	rm.HeightMap.MinLayers, rm.HeightMap.MaxLayers = min(max(maxLayers/4, resource.DefaultHeightMinLayers), maxLayers), maxLayers
	return nil
}

// sampling sets rm's wrap mode and UV transform from its textures' samplers and KHR_texture_transform. The maps a material file names by path alone, the base colour and occlusion-roughness-metallic maps (owned), wrap as the material's repeat says, and a map of its own (pkg/resource/material.go:46) repeats or clamps on its own where it differs (textureMap); every map samples TEXCOORD_0 through the material's one UV transform (material.go:654).
func (w *nsgoWriter) sampling(rm *resource.Material, owned []*matxTex, maps ...*matxTex) {
	var used, base []*matxTex
	for _, t := range owned {
		if t != nil {
			base = append(base, t)
		}
	}
	used = append(used, base...)
	for _, t := range maps {
		if t != nil {
			used = append(used, t)
		}
	}
	if len(used) == 0 {
		return
	}
	if len(base) == 0 {
		base = used
	}
	first := used[0]
	mixed, mirrored, sameTransform := false, false, true
	for _, t := range used {
		for _, wrap := range []int{t.wrapS, t.wrapT} {
			if wrap == 33648 {
				mirrored = true
			}
		}
		if t.wrapS != t.wrapT {
			mixed = true
		}
		if t.transform != first.transform || t.offset != first.offset || t.scale != first.scale || t.rotation != first.rotation {
			sameTransform = false
		}
		if t.texCoord != 0 {
			w.note("a texture samples TEXCOORD_%d; a material file's maps sample the first UV set", t.texCoord)
		}
	}
	w.clamp = true
	for _, t := range base {
		w.clamp = w.clamp && nsgoClamps(t)
		if nsgoClamps(t) != nsgoClamps(base[0]) {
			mixed = true
		}
	}
	switch {
	case mirrored:
		w.note("NSGo Game's material file repeats or clamps its maps, so the mirrored repeat is drawn as a repeat")
	case mixed:
		w.note("NSGo Game's material file wraps a map alike on both axes, and the base colour and occlusion-roughness-metallic maps alike, so those maps repeat")
	}
	if w.clamp {
		repeat := false
		rm.Repeat = &repeat
	}
	switch {
	case !sameTransform:
		w.note("NSGo Game's material file transforms every map alike, so the maps' differing KHR_texture_transform are not applied; set uv by hand")
	case first.transform:
		if first.rotation != 0 {
			w.note("NSGo Game's material file has no UV rotation, so KHR_texture_transform is applied without its rotation")
		}
		rm.UV.Scale = [2]float32{float32(first.scale[0]), float32(first.scale[1])}
		rm.UV.Offset = [2]float32{float32(first.offset[0]), float32(first.offset[1])}
	}
}

// nsgoClamps reports whether t clamps to the edge on both axes.
func nsgoClamps(t *matxTex) bool {
	return t.wrapS == 33071 && t.wrapT == 33071
}

// textureMap is the map of the image at path p, read through t's sampler: it repeats or clamps as t does where the material's repeat says otherwise.
func (w *nsgoWriter) textureMap(p string, t *matxTex) *resource.TextureMap {
	tm := &resource.TextureMap{Texture: p}
	if c := nsgoClamps(t); c != w.clamp {
		repeat := !c
		tm.Repeat = &repeat
	}
	return tm
}

// orm sets rm's occlusion-roughness-metallic map: the glTF metallic-roughness texture as it is when it holds the occlusion too at full strength, else one packed with texpack's channel packer. NSGo Game reads the occlusion from the map's red channel at strength 1 (pkg/scenemodel/build.go:3330), so the packed map carries the occlusion strength in its red channel, and 1 there when the material has no occlusion.
func (w *nsgoWriter) orm(rm *resource.Material, occ *matxTex) error {
	m := w.m
	file := ""
	switch {
	case m.mrTex == nil && occ == nil:
		return nil
	case m.mrTex != nil && occ != nil && occ.image == m.mrTex.image && m.occStrength == 1:
		file = m.mrTex.file
	default:
		var post func(*image.NRGBA)
		if s := m.occStrength; occ != nil && s != 1 {
			post = func(img *image.NRGBA) { matxMap(img, 0, func(v float64) float64 { return 1 + s*(v-1) }) }
		}
		var err error
		file, err = w.x.Pack(m, "nsgo_orm", []string{"occlusionTexture", "metallicRoughnessTexture"}, [4]matxChannel{texOr(occ, "r", 1), texOr(m.mrTex, "g", 1), texOr(m.mrTex, "b", 1), {constant: 1}}, post)
		if err != nil {
			return err
		}
	}
	p, err := w.path("ormMap", file)
	rm.ORMMap = p
	return err
}

// emission sets rm's emission. A material file's emissive colour is a CSS colour, at most 1, so a colour brighter than 1 (KHR_materials_emissive_strength) is written at its brightest channel's scale as emissiveStrength, which multiplies the colour and the emission map alike, as glTF's strength does.
func (w *nsgoWriter) emission(rm *resource.Material) error {
	m := w.m
	if !m.emits() {
		return nil
	}
	e := [3]float64{m.emissive[0] * m.emissiveStrength, m.emissive[1] * m.emissiveStrength, m.emissive[2] * m.emissiveStrength}
	if k := max(e[0], e[1], e[2]); k <= 1 {
		rm.Emissive = nsgoColor(e, 1)
	} else {
		rm.Emissive = nsgoColor([3]float64{e[0] / k, e[1] / k, e[2] / k}, 1)
		s := float32(k)
		rm.EmissiveStrength = &s
	}
	if m.emissiveTex == nil {
		return nil
	}
	p, err := w.path("emissiveMap", m.emissiveTex.file)
	if err != nil {
		return err
	}
	rm.EmissiveMap = w.textureMap(p, m.emissiveTex)
	return nil
}

// lobes sets the clear coat, transmission, IOR, sheen, anisotropy and subsurface factors, with the clear coat, transmission and sheen maps. A material file has no clear coat normal map, anisotropy map, specular lobe or volume (pkg/resource/material.go:581), so those are left out and noted.
func (w *nsgoWriter) lobes(rm *resource.Material) error {
	m := w.m
	unit := func(v float64) float32 { return float32(min(max(v, 0), 1)) }
	var err error
	layer := func(prop string, t *matxTex) *resource.TextureMap {
		if t == nil || err != nil {
			return nil
		}
		var p string
		if p, err = w.path(prop, t.file); err != nil {
			return nil
		}
		return w.textureMap(p, t)
	}
	if m.clearcoat {
		rm.Clearcoat, rm.ClearcoatRoughness = unit(m.ccFactor), unit(m.ccRough)
		rm.ClearcoatMap, rm.ClearcoatRoughnessMap = layer("clearcoatMap", m.ccTex), layer("clearcoatRoughnessMap", m.ccRoughTex)
		if m.ccNormTex != nil {
			w.note("NSGo Game's material file has no clear coat normal map, so the clear coat takes the surface's normal")
		}
	}
	if m.transmission {
		rm.Transmission, rm.TransmissionMap = unit(m.transFactor), layer("transmissionMap", m.transTex)
	}
	if m.hasIOR && m.ior >= 1 && !math.IsInf(m.ior, 0) {
		rm.IOR = float32(m.ior)
	}
	if m.sheenColor != ([3]float64{}) {
		r := unit(m.sheenRough)
		rm.Sheen = &resource.SheenSettings{Color: nsgoColor(m.sheenColor, 1), Roughness: &r, ColorMap: layer("sheen.colorMap", m.sheenTex), RoughnessMap: layer("sheen.roughnessMap", m.sheenRoughTex)}
	}
	if err != nil {
		return err
	}
	if m.specular {
		w.note("NSGo Game's material file has no specular lobe, so KHR_materials_specular is left out")
	}
	if m.anisotropy != 0 {
		rm.Anisotropy = &resource.AnisotropySettings{Strength: float32(min(max(m.anisotropy, -1), 1)), Rotation: float32(m.anisoRotation)}
		if m.anisoTex != nil {
			w.note("NSGo Game's material file has no anisotropy map; the anisotropy is its strength and rotation")
		}
	}
	// Diffuse transmission is subsurface scattering, with the radius NSGo Game's glTF loader takes from the volume (pkg/scenemodel/build.go:2905): its attenuation distance, else its thickness.
	usesVolume := false
	if dt := m.diffuse; dt != nil && dt.factor > 0 {
		ss := &resource.SubsurfaceSettings{Amount: unit(dt.factor), Color: nsgoColor(dt.color, 1)}
		if m.volume && m.thickness > 0 {
			ss.Radius, usesVolume = float32(m.thickness), true
			if m.attDistance > 0 && !math.IsInf(m.attDistance, 0) {
				ss.Radius = float32(m.attDistance)
			}
		}
		rm.Subsurface = ss
		if dt.tex {
			w.note("NSGo Game's material file has no diffuse transmission maps; the subsurface amount and colour are the factors")
		}
	}
	if m.volume && !usesVolume {
		w.note("NSGo Game's material file has no volume, so the thickness and attenuation are left out")
	}
	return nil
}

// characterShading gives a skin material subsurface scattering, an eye a clear cornea and hair anisotropy, as the Godot material does.
func (w *nsgoWriter) characterShading(rm *resource.Material) {
	s := w.m.shading
	if s == nil {
		return
	}
	switch s.role {
	case ShadingSkin:
		if rm.Subsurface == nil {
			// The subsurface block scatters by one radius (pkg/resource/material.go:390), so the widest channel's mean free path stands for all three.
			_, mm := s.scatterShape()
			rm.Subsurface = &resource.SubsurfaceSettings{Amount: float32(min(max(s.weight, 0), 1)), Color: nsgoColor(s.color, 1), Radius: float32(mm / 1000)}
			w.note("NSGo Game scatters by one radius, so the skin scatters by its widest mean free path, %s m, in every channel", matxFloat(mm/1000))
		}
	case ShadingEye:
		if !w.m.clearcoat {
			rm.Clearcoat, rm.ClearcoatRoughness = 1, float32(s.params.CorneaRoughness)
		}
		w.note("NSGo Game has no eye model; the cornea is a clear coat over the sclera and iris")
	case ShadingHair:
		if rm.Anisotropy == nil {
			rm.Anisotropy = &resource.AnisotropySettings{Strength: float32(s.params.Anisotropy)}
		}
		w.note("NSGo Game's anisotropy follows the mesh tangents, so hair cards need tangents along the strands; it has no highlight shift")
	}
}

// nsgoToonLook is the toon look m's extras carry, as Kiln draws it: one with bands.
func nsgoToonLook(m *matxMaterial) (scenefbx.ToonLook, bool) {
	var extras map[string]json.RawMessage
	if json.Unmarshal(m.extras, &extras) != nil || extras[scenefbx.ToonExtrasKey] == nil {
		return scenefbx.ToonLook{}, false
	}
	var look scenefbx.ToonLook
	if json.Unmarshal(extras[scenefbx.ToonExtrasKey], &look) != nil || look.Toon.Bands == 0 {
		return scenefbx.ToonLook{}, false
	}
	return look, true
}

// look gives rm the toon shading and outline Kiln draws the look with (scenefbx.ToonLook.Apply).
func (w *nsgoWriter) look(rm *resource.Material, l scenefbx.ToonLook) error {
	clamp := func(v, lo, hi float32) float32 { return min(max(v, lo), hi) }
	rm.Shading = "toon"
	th := nsgoThreshold(float64(l.Toon.Threshold))
	rm.Toon = resource.ToonSettings{Bands: float32(min(max(l.Toon.Bands, render3d.MinToonBands), render3d.MaxToonBands)), Rim: clamp(l.Toon.Rim, 0, 1), Smoothness: clamp(l.Toon.Smoothness, 0, 0.5), Threshold: &th, ShadowColorKeyOnly: true}
	if nsgoCSS(l.Toon.ShadowColor) {
		rm.Toon.ShadowColor = strings.ToLower(l.Toon.ShadowColor)
	}
	if nsgoCSS(l.Toon.Specular) {
		rm.Toon.Specular = strings.ToLower(l.Toon.Specular)
		rm.Toon.SpecularSize, rm.Toon.SpecularSmoothness, rm.Toon.SpecularStrands = clamp(l.Toon.SpecularSize, 0, 1), clamp(l.Toon.SpecularSmoothness, 0, 0.5), l.Toon.SpecularStrands
	}
	if f := l.FaceShadow; f != nil && w.m.occTex != nil {
		p, err := w.path("toon.faceShadow.texture", w.m.occTex.file)
		if err != nil {
			return err
		}
		fw, rt := f.Forward, f.Right
		rm.Toon.FaceShadow = &resource.ToonFaceShadowSettings{Texture: p, Forward: &fw, Right: &rt, Node: f.Node, Smoothness: clamp(f.Smoothness, 0, 0.5)}
	}
	if o := l.Outline; o != nil && o.Width > 0 && nsgoCSS(o.Color) {
		rm.Outline = &resource.OutlineSettings{Color: strings.ToLower(o.Color), Width: o.Width}
		if mk := l.OutlineMask; mk != nil && mk.Max > 0 {
			rm.Outline.Width *= mk.Max
			rm.Outline.WidthVertexChannel = "a"
		}
	}
	if nsgoCSS(l.RimColor) {
		rm.Toon.RimColor = strings.ToLower(l.RimColor)
	}
	if l.Ramp != nil {
		// NSGo Game's toon.ramp is read at N·L clamped to [0, 1] (pkg/resource/material.go:314), so every colour of the look's ramp below the terminator, where its stops start, would read as one: Kiln draws the look without it too, and keeps it in the extras and VRMC_materials_mtoon.
		w.note("NSGo Game's toon ramp starts at the terminator, so the look's ramp, whose colours start on the shadowed side, is left out, as Kiln draws it")
	}
	return nil
}

// nsgoPackToon gives rm the toon pack's shading: its bands, threshold, softness, highlight and outline, and rim, the toon.rim nsgoPackRim fits to the pack's rim.
func nsgoPackToon(rm *resource.Material, p toonshader.Parameters, rim float32) {
	rm.Shading = "toon"
	th := nsgoThreshold(p.Threshold)
	rm.Toon = resource.ToonSettings{Bands: float32(min(max(p.Bands, render3d.MinToonBands), render3d.MaxToonBands)), Rim: rim, Smoothness: float32(min(max(p.Softness, 0), 0.5)), Threshold: &th}
	if c, err := toonshader.ParseHex(p.SpecularColor); err == nil && c != [3]float64{} {
		rm.Toon.Specular = strings.ToLower(p.SpecularColor)
		rm.Toon.SpecularSize, rm.Toon.SpecularSmoothness = float32(min(max(p.SpecularSize, 0), 1)), float32(min(max(p.SpecularSmoothness, 0), 0.5))
	}
	if p.OutlineWidth > 0 {
		rm.Outline = &resource.OutlineSettings{Color: strings.ToLower(p.OutlineColor), Width: float32(p.OutlineWidth)}
	}
}

// nsgoRimKeyNDotV is the cosine of the angle between the view and the key light nsgoPackRim fits the rim under, about 51°: a light at rotX -0.6 and rotY 0.7 seen head-on, cos 0.6 cos 0.7, near kiln import -look's key light at 49°.
const nsgoRimKeyNDotV = 0.63

// nsgoPackRim is the toon.rim whose rim NSGo Game draws closest to the pack's: the rim LUT at lutPath times strength, as the pack shaders add it.
//
// The two rims cannot agree. The pack shaders add rim_lut(N·V, 1 - N·L) times kiln_rim_strength once per directional light (toonshader's templates), so their rim follows the light: the default LUT (mediatrimsheet.GenerateRimLUT) is #88ddff where (1 - N·V)^3 (0.25 + 0.75 N·L) passes 0.5, a thin line where 1 - N·V passes 0.79 on the lit side and none on the shadowed side. NSGo Game adds toon.rim times toon.rimColor and smoothstep across toon.rimThreshold, by default smoothstep(0.61, 0.69, 1 - N·V), after lighting, whatever the light (pkg/resource/material.go:306-313), a ring about twice as wide all round the silhouette with no light mask; the fit keeps its default white ring. Copying the strength across drew the default pack's thin cyan line as a bright white ring.
//
// So the strength is fitted: the one, in steps of 0.01, that minimises the squared difference of the two rims in sRGB over a unit sphere seen head-on under a key light nsgoRimKeyNDotV off the view, over black so the rest of the shading stays out of it. For the default pack's LUT that is 0.01, next to no rim, and a LUT drawing NSGo Game's own rim gives back its strength.
func nsgoPackRim(lutPath string, strength float64) (float32, error) {
	if !(strength > 0) {
		return 0, nil
	}
	f, err := os.Open(lutPath)
	if err != nil {
		return 0, fmt.Errorf("material export: nsgo: rim LUT: %w", err)
	}
	defer f.Close()
	lut, err := png.Decode(f)
	if err != nil {
		return 0, fmt.Errorf("material export: nsgo: rim LUT: %w", err)
	}
	b := lut.Bounds()
	at := func(x, y int) [3]float64 {
		r, g, bl, _ := lut.At(b.Min.X+min(max(x, 0), b.Dx()-1), b.Min.Y+min(max(y, 0), b.Dy()-1)).RGBA()
		return [3]float64{toonshader.SRGBToLinear(float64(r) / 0xffff), toonshader.SRGBToLinear(float64(g) / 0xffff), toonshader.SRGBToLinear(float64(bl) / 0xffff)}
	}
	// texel is the LUT's linear colour at (u, v), filtered between texel centres and clamped at the edges, as the pack shaders read the sRGB texture.
	texel := func(u, v float64) [3]float64 {
		fx, fy := u*float64(b.Dx())-0.5, v*float64(b.Dy())-0.5
		x, y := int(math.Floor(fx)), int(math.Floor(fy))
		tx, ty := fx-math.Floor(fx), fy-math.Floor(fy)
		c00, c10, c01, c11 := at(x, y), at(x+1, y), at(x, y+1), at(x+1, y+1)
		var out [3]float64
		for c := range out {
			out[c] = (c00[c]*(1-tx)+c10[c]*tx)*(1-ty) + (c01[c]*(1-tx)+c11[c]*tx)*ty
		}
		return out
	}
	smoothstep := func(e0, e1, x float64) float64 {
		t := min(max((x-e0)/(e1-e0), 0), 1)
		return t * t * (3 - 2*t)
	}
	const n = 64
	type sample struct {
		pack [3]float64
		ring float64
	}
	var samples []sample
	sinKey := math.Sqrt(1 - nsgoRimKeyNDotV*nsgoRimKeyNDotV)
	for i := range n {
		for j := range n {
			x, y := (float64(i)+0.5)/n*2-1, (float64(j)+0.5)/n*2-1
			if x*x+y*y >= 1 {
				continue
			}
			ndv := math.Sqrt(1 - x*x - y*y)
			ndl := min(max(x*sinKey+ndv*nsgoRimKeyNDotV, 0), 1)
			s := sample{pack: texel(ndv, 1-ndl), ring: smoothstep(0.61, 0.69, 1-ndv)}
			for c := range s.pack {
				s.pack[c] = authorcrowd.LinearToSRGB(s.pack[c] * strength)
			}
			samples = append(samples, s)
		}
	}
	best, bestCost := 0, math.Inf(1)
	for k := range 101 {
		e := 0.0
		for _, s := range samples {
			d := authorcrowd.LinearToSRGB(float64(k) / 100 * s.ring)
			for _, p := range s.pack {
				e += (p - d) * (p - d)
			}
		}
		if e < bestCost {
			best, bestCost = k, e
		}
	}
	return float32(best) / 100, nil
}

// nsgoThreshold is t in the range a material file's toon.threshold takes, [-1, 1).
func nsgoThreshold(t float64) float32 {
	return min(max(float32(t), -1), math.Nextafter32(1, 0))
}

// nsgoCSS reports whether s is a colour colora11y.ParseCSS reads.
func nsgoCSS(s string) bool {
	if s == "" {
		return false
	}
	_, err := colora11y.ParseCSS(s)
	return err == nil
}

// nsgoColor writes a linear colour and its alpha as the sRGB CSS colour a material file reads, #rrggbb, or #rrggbbaa when alpha is below 1.
func nsgoColor(c [3]float64, a float64) string {
	b := func(v float64) int { return int(math.Round(authorcrowd.LinearToSRGB(v) * 255)) }
	s := fmt.Sprintf("#%02x%02x%02x", b(c[0]), b(c[1]), b(c[2]))
	if a < 1 {
		s += fmt.Sprintf("%02x", int(math.Round(max(a, 0)*255)))
	}
	return s
}
