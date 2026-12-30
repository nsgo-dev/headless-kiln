package scenefbx

import (
	"bytes"
	"fmt"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// material converts an FBX Lambert or Phong material to glTF's metallic-roughness model, as Blender's importer approximates it and Kiln's FBX writer writes it:
//   - base colour is DiffuseColor × DiffuseFactor, multiplied by the DiffuseColor map where there is one, as glTF multiplies a texture by its factor;
//   - alpha is Opacity, else 1 − TransparencyFactor × the brightest channel of TransparentColor; below 1 the material blends;
//   - emissive is EmissiveColor × EmissiveFactor, white under an emissive map whose colour is black;
//   - roughness is 1 − √ShininessExponent / 10 for Phong (shininess 0 to 100), 1 for Lambert, or the ShininessExponent map read as roughness, as Kiln writes it;
//   - metallic is ReflectionFactor where ReflectionColor is not black, else 0;
//   - the NormalMap map is the normal map, BumpFactor its scale; a Bump height map and the remaining slots are reported and left out.
//
// The second result is where the file reads each map (placed).
func (g *fbxGraph) Material(id int64) (scenemodel.Material, []sceneuvsets.Placed) {
	o := g.objects[id]
	name := fbxObjectName(o)
	m := scenemodel.Material{Name: name, NormalScale: 1, OcclusionStrength: 1}
	color := func(prop, legacy string, def [3]float64) [3]float64 {
		if g.Has(o, prop) || legacy == "" || !g.Has(o, legacy) {
			return g.vec(o, prop, def)
		}
		return g.vec(o, legacy, def)
	}
	diffuse := color("DiffuseColor", "Diffuse", [3]float64{0.8, 0.8, 0.8})
	df := g.num(o, "DiffuseFactor", 1)
	m.BaseColor = math3d.Vec4{X: float32(diffuse[0] * df), Y: float32(diffuse[1] * df), Z: float32(diffuse[2] * df), W: 1}
	alpha := 1.0
	if g.Has(o, "Opacity") {
		alpha = g.num(o, "Opacity", 1)
	} else {
		tc := color("TransparentColor", "", [3]float64{})
		alpha = 1 - g.num(o, "TransparencyFactor", 0)*math.Max(tc[0], math.Max(tc[1], tc[2]))
	}
	alpha = scenecore1.Clamp01(alpha)
	if alpha <= 0 {
		g.Drop("opacity", name, "opacity 0 read as opaque, as exporters write it for materials that never set it")
		alpha = 1
	}
	m.BaseColor.W = float32(alpha)
	if alpha < 1 {
		m.AlphaMode = render3d.AlphaBlend
	}
	em := color("EmissiveColor", "Emissive", [3]float64{})
	ef := g.num(o, "EmissiveFactor", 1)
	m.Emissive = math3d.Vec3{X: float32(em[0] * ef), Y: float32(em[1] * ef), Z: float32(em[2] * ef)}
	shading := strings.ToLower(fbxString(o.first("ShadingModel").prop(0)))
	m.Roughness = 1
	if shading != "lambert" {
		shin := g.num(o, "ShininessExponent", g.num(o, "Shininess", 20))
		m.Roughness = float32(1 - math.Sqrt(scenecore1.Clamp01(shin/100)*100)/10)
	}
	if rc := color("ReflectionColor", "", [3]float64{}); rc != ([3]float64{}) {
		m.Metallic = float32(scenecore1.Clamp01(g.num(o, "ReflectionFactor", 0)))
	}
	if bf := g.num(o, "BumpFactor", 1); bf > 0 {
		m.NormalScale = float32(bf)
	}
	var at []sceneuvsets.Placed
	for _, e := range g.children[id] {
		to := g.objects[e.id]
		if to == nil || to.Name != "Texture" || e.prop == "" {
			continue
		}
		tex := g.Texture(e.id)
		if tex == nil {
			continue
		}
		switch e.prop {
		case "DiffuseColor", "Diffuse":
			m.BaseColorTexture = tex
			at = append(at, g.placed(e.id, sceneuvsets.BaseColor))
		case "NormalMap":
			m.NormalTexture = tex
			at = append(at, g.placed(e.id, sceneuvsets.Normal))
		case "EmissiveColor", "Emissive", "EmissiveFactor":
			m.EmissiveTexture = tex
			at = append(at, g.placed(e.id, sceneuvsets.Emissive))
			if m.Emissive == (math3d.Vec3{}) {
				m.Emissive = math3d.Vec3{X: 1, Y: 1, Z: 1}
			}
		case "ShininessExponent":
			m.RoughnessTexture = tex
			at = append(at, g.placed(e.id, sceneuvsets.MetallicRoughness))
		case "specular_roughness": // Kiln writes it beside ShininessExponent
			if m.RoughnessTexture == nil {
				m.RoughnessTexture = tex
				at = append(at, g.placed(e.id, sceneuvsets.MetallicRoughness))
			}
		case "Bump":
			g.Drop("bump_map", name, "a Bump height map is left out; glTF takes a normal map")
		default:
			g.Drop("texture_slot", name, fmt.Sprintf("the %s map is left out", e.prop))
		}
	}
	return m, at
}

// placed returns where Texture id reads map s: the UV set it names, and its Scaling, Rotation about the axis across the image, and Translation, applied to the coordinates in that order.
func (g *fbxGraph) placed(id int64, s sceneuvsets.Map) sceneuvsets.Placed {
	o := g.objects[id]
	name := fbxObjectName(o)
	zero := [3]float64{}
	move, turn, scale := g.vec(o, "Translation", zero), g.vec(o, "Rotation", zero), g.vec(o, "Scaling", [3]float64{1, 1, 1})
	at := sceneuvsets.Placed{Map: s, Placement: sceneuvsets.Placement{Scale: [2]float64{scale[0], scale[1]}, Rotation: turn[2], Offset: [2]float64{move[0], move[1]}}}
	if v := g.prop70(o, "UVSet"); len(v) > 0 {
		at.Set = fbxString(v[0])
	}
	if scale[0] == 0 || scale[1] == 0 {
		g.Drop("uv_transform", name, "the texture's UV scaling is 0 and is left out")
		at.Placement.Scale = [2]float64{1, 1}
	}
	if turn[0] != 0 || turn[1] != 0 {
		g.Drop("uv_transform", name, "the texture's rotation out of its plane is left out")
	}
	if g.vec(o, "TextureRotationPivot", zero) != zero || g.vec(o, "TextureScalingPivot", zero) != zero {
		g.Drop("uv_transform", name, "the pivots of the texture's UV rotation and scaling are left out")
	}
	if tr, sc := o.array("ModelUVTranslation"), o.array("ModelUVScaling"); at.Placement.IsIdentity() && ((len(tr) == 2 && (tr[0] != 0 || tr[1] != 0)) || (len(sc) == 2 && (sc[0] != 1 || sc[1] != 1))) {
		g.Drop("uv_transform", name, "the texture's UV translation and scaling are left out")
	}
	return at
}

// texture returns the image of Texture id, decoded once: embedded in its Video's Content, else the file its RelativeFilename or FileName names, looked up relative to the FBX and then by base name beside it. Nil, reported, when it cannot be read.
func (g *fbxGraph) Texture(id int64) *scenemodel.Texture {
	if g.textures == nil {
		g.textures = map[int64]*scenemodel.Texture{}
	}
	if t, ok := g.textures[id]; ok {
		return t
	}
	g.textures[id] = nil
	o := g.objects[id]
	name := fbxObjectName(o)
	var data []byte
	var files []string
	for _, k := range []string{"RelativeFilename", "FileName"} {
		if s := fbxString(o.first(k).prop(0)); s != "" {
			files = append(files, s)
		}
	}
	for _, vid := range g.linked(id, "Video", "") {
		v := g.objects[vid]
		if c, ok := v.first("Content").prop(0).([]byte); ok && len(c) > 0 {
			data = c
		}
		for _, k := range []string{"RelativeFilename", "Filename"} {
			if s := fbxString(v.first(k).prop(0)); s != "" {
				files = append(files, s)
			}
		}
	}
	label := name
	if data == nil {
		var err error
		data, label, err = g.readTextureFile(files)
		if err != nil {
			g.Drop("texture_file", name, err.Error())
			return nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		g.Drop("texture_format", name, fmt.Sprintf("%s: not a PNG, JPEG, BMP, TIFF or WebP image the reader decodes", label))
		return nil
	}
	sampler := render3d.SamplerLinearRepeat()
	if g.num(o, "WrapModeU", 0) == 1 {
		sampler.AddressU = render3d.SamplerLinearClamp().AddressU
	}
	if g.num(o, "WrapModeV", 0) == 1 {
		sampler.AddressV = render3d.SamplerLinearClamp().AddressV
	}
	t := &scenemodel.Texture{Name: label, Image: img, Sampler: sampler, Mipmaps: true}
	g.textures[id] = t
	g.rep.Textures++
	return t
}

// readTextureFile reads the first of files found: its path relative to the FBX's directory, then its base name there. Paths leaving the directory tree are tried by base name only.
func (g *fbxGraph) readTextureFile(files []string) ([]byte, string, error) {
	if len(files) == 0 {
		return nil, "", fmt.Errorf("names no file and embeds no image")
	}
	if g.fsys == nil {
		return nil, "", fmt.Errorf("%s is not embedded and no directory was given to read it from", files[0])
	}
	var tried []string
	try := func(rel string) ([]byte, string, bool) {
		p := path.Clean(path.Join(g.dir, rel))
		if !fs.ValidPath(p) || strings.HasPrefix(p, "../") {
			return nil, "", false
		}
		tried = append(tried, p)
		data, err := fs.ReadFile(g.fsys, p)
		return data, p, err == nil
	}
	for _, f := range files {
		f = strings.ReplaceAll(f, "\\", "/")
		if !path.IsAbs(f) && !strings.Contains(f, ":") {
			if data, p, ok := try(f); ok {
				return data, p, nil
			}
		}
	}
	for _, f := range files {
		f = strings.ReplaceAll(f, "\\", "/")
		if data, p, ok := try(path.Base(f)); ok {
			return data, p, nil
		}
	}
	return nil, "", fmt.Errorf("%s is not embedded and was not found (tried %s)", files[0], strings.Join(tried, ", "))
}
