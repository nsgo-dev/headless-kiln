package scene

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// The MaterialX writer builds one network per material and serializes it as a MaterialX 1.39 document or as UsdShade prims in the mtlx render context.
//
// Verified against the MaterialX 1.39.4 data libraries: every node definition name, input name, type and default in mtlxDefs (stdlib_defs.mtlx, pbrlib_defs.mtlx, bxdf/open_pbr_surface.mtlx, whose ND_open_pbr_surface_surfaceshader is OpenPBR 1.1, and bxdf/standard_surface.mtlx); place2d's SRT order, out = rotate((uv - pivot) / scale) - offset + pivot (stdlib_ng.mtlx NG_place2d_vector2); ifgreatereq's in1 when value1 >= value2; and roughness_anisotropy squaring the roughness, as glTF squares its perceptual roughness (pbrlib genglsl). usdMtlx 0.26's translation of such a document fixed the USD spelling: float3 for vector3, float2 for vector2, color4f, int, bool as 1 or 0, and file inputs as assets with colorSpace metadata.
//
// Inferred from the glTF extension and OpenPBR specifications, not checked against their text: thin-walled transmission when the glTF material has no volume thickness, tinted by the base colour, and a volume's attenuation colour and distance as transmission_color and transmission_depth; sheen as fuzz (standard_surface sheen) at weight 1 with the sheen colour; KHR_materials_specular's factor and colour as specular_weight and specular_color; anisotropy strength as specular_roughness_anisotropy (standard_surface specular_anisotropy), whose aspect ratio differs from glTF's; the clear coat at IOR 1.5; emission split into a colour no brighter than 1 and its brightest channel as emission_luminance (standard_surface emission), which OpenPBR reads in nits; an unlit material as emission of its base colour with no base or specular lobe; and subsurface scattering as the widest channel's mean free path in subsurface_radius (standard_surface subsurface_scale) with each channel's share of it in subsurface_radius_scale (standard_surface subsurface_radius).

// USD material modes of SolidOptions.USDMaterial.
const (
	USDMaterialPreview   = "preview"
	USDMaterialMaterialX = "materialx"
	USDMaterialBoth      = "both"
)

// USDMaterialModes lists the USD material modes.
var USDMaterialModes = []string{USDMaterialPreview, USDMaterialMaterialX, USDMaterialBoth}

// MaterialX surface shaders of SolidOptions.MtlxShader and EncodeMaterialX.
const (
	MtlxOpenPBR         = "openpbr"
	MtlxStandardSurface = "standard_surface"
)

// MtlxShaders lists the MaterialX surface shaders.
var MtlxShaders = []string{MtlxOpenPBR, MtlxStandardSurface}

// MtlxTexture is an image a MaterialX material samples.
type MtlxTexture struct {
	// File is the image path as the document names it.
	File string
	// TexCoord is the UV set.
	TexCoord int
	// Scale and Offset are the glTF texture transform uv*Scale+Offset, with V running down the image; a zero Scale is the identity.
	Scale, Offset [2]float64
	// WrapU and WrapV are MaterialX address modes: periodic (or empty), clamp or mirror.
	WrapU, WrapV string
}

// MtlxMaterial is a glTF metallic-roughness material and its extensions in linear units, as the MaterialX writer maps it.
type MtlxMaterial struct {
	Name  string
	Unlit bool
	// BaseColor and Alpha multiply BaseColorTex, an sRGB image whose alpha is the opacity.
	BaseColor    [3]float64
	Alpha        float64
	BaseColorTex *MtlxTexture
	// VertexColor reads the base colour and opacity from the displayColor and displayOpacity primvars when there is no BaseColorTex.
	VertexColor bool
	// Metallic and Roughness multiply the blue and green of MetallicRoughnessTex, or Roughness the red of RoughnessTex.
	Metallic, Roughness  float64
	MetallicRoughnessTex *MtlxTexture
	RoughnessTex         *MtlxTexture
	NormalTex            *MtlxTexture
	NormalScale          float64
	// Emissive is the linear emission, its strength included, multiplying the sRGB EmissiveTex.
	Emissive    [3]float64
	EmissiveTex *MtlxTexture
	// AlphaMode is opaque, mask or blend.
	AlphaMode   string
	AlphaCutoff float64
	// Coat and CoatRoughness multiply the red of CoatTex and the green of CoatRoughnessTex; zero Coat has no coat.
	Coat, CoatRoughness float64
	CoatTex             *MtlxTexture
	CoatRoughnessTex    *MtlxTexture
	CoatNormalTex       *MtlxTexture
	CoatNormalScale     float64
	// CoatIOR is the coat's index of refraction; 0 is 1.5.
	CoatIOR float64
	// Subsurface is the weight of light scattered under the surface, with SubsurfaceColor its linear colour and SubsurfaceRadius each channel's mean free path in scene units; zero Subsurface has none.
	Subsurface       float64
	SubsurfaceColor  [3]float64
	SubsurfaceRadius [3]float64
	// SheenColor multiplies the sRGB SheenColorTex and SheenRoughness the alpha of SheenRoughnessTex; a black SheenColor has no sheen.
	SheenColor        [3]float64
	SheenRoughness    float64
	SheenColorTex     *MtlxTexture
	SheenRoughnessTex *MtlxTexture
	// Transmission multiplies the red of TransmissionTex.
	Transmission    float64
	TransmissionTex *MtlxTexture
	// IOR is the index of refraction; 0 is 1.5.
	IOR float64
	// Thickness is the volume thickness, zero for a thin-walled surface; AttenuationDistance, 0 or +Inf for none, is how far light travels inside before it takes AttenuationColor.
	Thickness           float64
	AttenuationDistance float64
	AttenuationColor    [3]float64
	// Specular reports KHR_materials_specular: SpecularWeight multiplies the alpha of SpecularTex and SpecularColor the sRGB SpecularColorTex.
	Specular         bool
	SpecularWeight   float64
	SpecularColor    [3]float64
	SpecularTex      *MtlxTexture
	SpecularColorTex *MtlxTexture
	// Anisotropy is the anisotropy strength from 0 to 1.
	Anisotropy float64
}

// mtlxPort is an input or output of a node definition.
type mtlxPort struct{ name, typ string }

// mtlxDef is a MaterialX node definition: its node category, output type and inputs in library order.
type mtlxDef struct {
	node, out string
	ins       []mtlxPort
}

func mtlxPorts(spec ...string) []mtlxPort {
	ps := make([]mtlxPort, len(spec))
	for i, s := range spec {
		name, typ, _ := strings.Cut(s, " ")
		ps[i] = mtlxPort{name, typ}
	}
	return ps
}

func mtlxImageDef(typ string) mtlxDef {
	return mtlxDef{node: "image", out: typ, ins: mtlxPorts("file filename", "layer string", "default "+typ, "texcoord vector2", "uaddressmode string", "vaddressmode string", "filtertype string", "framerange string", "frameoffset integer", "frameendaction string")}
}

// mtlxDefs are the node definitions the writer uses, as MaterialX 1.39 declares them.
var mtlxDefs = map[string]mtlxDef{
	"ND_open_pbr_surface_surfaceshader": {node: "open_pbr_surface", out: "surfaceshader", ins: mtlxPorts(
		"base_weight float", "base_color color3", "base_diffuse_roughness float", "base_metalness float",
		"specular_weight float", "specular_color color3", "specular_roughness float", "specular_ior float", "specular_roughness_anisotropy float",
		"transmission_weight float", "transmission_color color3", "transmission_depth float", "transmission_scatter color3", "transmission_scatter_anisotropy float", "transmission_dispersion_scale float", "transmission_dispersion_abbe_number float",
		"subsurface_weight float", "subsurface_color color3", "subsurface_radius float", "subsurface_radius_scale color3", "subsurface_scatter_anisotropy float",
		"fuzz_weight float", "fuzz_color color3", "fuzz_roughness float",
		"coat_weight float", "coat_color color3", "coat_roughness float", "coat_roughness_anisotropy float", "coat_ior float", "coat_darkening float",
		"thin_film_weight float", "thin_film_thickness float", "thin_film_ior float",
		"emission_luminance float", "emission_color color3",
		"geometry_opacity float", "geometry_thin_walled boolean", "geometry_normal vector3", "geometry_coat_normal vector3", "geometry_tangent vector3", "geometry_coat_tangent vector3")},
	"ND_standard_surface_surfaceshader": {node: "standard_surface", out: "surfaceshader", ins: mtlxPorts(
		"base float", "base_color color3", "diffuse_roughness float", "metalness float",
		"specular float", "specular_color color3", "specular_roughness float", "specular_IOR float", "specular_anisotropy float", "specular_rotation float",
		"transmission float", "transmission_color color3", "transmission_depth float", "transmission_scatter color3", "transmission_scatter_anisotropy float", "transmission_dispersion float", "transmission_extra_roughness float",
		"subsurface float", "subsurface_color color3", "subsurface_radius color3", "subsurface_scale float", "subsurface_anisotropy float",
		"sheen float", "sheen_color color3", "sheen_roughness float",
		"coat float", "coat_color color3", "coat_roughness float", "coat_anisotropy float", "coat_rotation float", "coat_IOR float", "coat_normal vector3", "coat_affect_color float", "coat_affect_roughness float",
		"thin_film_thickness float", "thin_film_IOR float",
		"emission float", "emission_color color3", "opacity color3", "thin_walled boolean", "normal vector3", "tangent vector3")},
	"ND_surfacematerial":       {node: "surfacematerial", out: "material", ins: mtlxPorts("surfaceshader surfaceshader", "backsurfaceshader surfaceshader", "displacementshader displacementshader")},
	"ND_image_float":           mtlxImageDef("float"),
	"ND_image_color3":          mtlxImageDef("color3"),
	"ND_image_color4":          mtlxImageDef("color4"),
	"ND_image_vector3":         mtlxImageDef("vector3"),
	"ND_image_vector4":         mtlxImageDef("vector4"),
	"ND_texcoord_vector2":      {node: "texcoord", out: "vector2", ins: mtlxPorts("index integer")},
	"ND_place2d_vector2":       {node: "place2d", out: "vector2", ins: mtlxPorts("texcoord vector2", "pivot vector2", "scale vector2", "rotate float", "offset vector2", "operationorder integer")},
	"ND_normalmap_float":       {node: "normalmap", out: "vector3", ins: mtlxPorts("in vector3", "scale float", "normal vector3", "tangent vector3", "bitangent vector3")},
	"ND_convert_color4_color3": {node: "convert", out: "color3", ins: mtlxPorts("in color4")},
	"ND_convert_float_color3":  {node: "convert", out: "color3", ins: mtlxPorts("in float")},
	"ND_extract_color4":        {node: "extract", out: "float", ins: mtlxPorts("in color4", "index integer")},
	"ND_extract_vector4":       {node: "extract", out: "float", ins: mtlxPorts("in vector4", "index integer")},
	"ND_multiply_float":        {node: "multiply", out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_multiply_color3":       {node: "multiply", out: "color3", ins: mtlxPorts("in1 color3", "in2 color3")},
	"ND_ifgreatereq_float":     {node: "ifgreatereq", out: "float", ins: mtlxPorts("value1 float", "value2 float", "in1 float", "in2 float")},
	"ND_geompropvalue_color3":  {node: "geompropvalue", out: "color3", ins: mtlxPorts("geomprop string", "default color3")},
	"ND_geompropvalue_float":   {node: "geompropvalue", out: "float", ins: mtlxPorts("geomprop string", "default float")},
}

// mtlxPortType is the type of input name of definition def, or "" when it has none.
func mtlxPortType(def, name string) string {
	for _, p := range mtlxDefs[def].ins {
		if p.name == name {
			return p.typ
		}
	}
	return ""
}

// mtlxIn is a node input: a value, or a connection to the graph node (or, on the shader, the graph output) from.
type mtlxIn struct {
	name       string
	nums       []float64
	str        string
	from       string
	colorspace string
}

type mtlxNode struct {
	name, def string
	ins       []mtlxIn
}

// mtlxGraph is one material's network: the texture nodes of its node graph, the graph outputs (named after the shader inputs they feed) and the surface shader.
type mtlxGraph struct {
	nodes  []mtlxNode
	outs   []mtlxIn // name is the output, from its node
	shader mtlxNode
}

type mtlxBuilder struct {
	g     mtlxGraph
	used  map[string]bool
	cache map[string]string
	sh    map[string]mtlxIn
}

func mtlxNum(name string, v ...float64) mtlxIn { return mtlxIn{name: name, nums: v} }
func mtlxStr(name, s string) mtlxIn            { return mtlxIn{name: name, str: s} }
func mtlxLink(name, node string) mtlxIn        { return mtlxIn{name: name, from: node} }

func (b *mtlxBuilder) add(name, def string, ins ...mtlxIn) string {
	name = uniqueName(b.used, name, "node")
	b.g.nodes = append(b.g.nodes, mtlxNode{name: name, def: def, ins: ins})
	return name
}

// cached returns the node key names, adding it with make the first time.
func (b *mtlxBuilder) cached(key string, make func() string) string {
	if n, ok := b.cache[key]; ok {
		return n
	}
	n := make()
	b.cache[key] = n
	return n
}

// uv is the node of t's placed texture coordinates, or "" for the first UV set untransformed.
func (b *mtlxBuilder) uv(t *MtlxTexture) string {
	sx, sy, ox, oy := t.Scale[0], t.Scale[1], t.Offset[0], t.Offset[1]
	placed := sx != 0 && sy != 0 && (sx != 1 || sy != 1 || ox != 0 || oy != 0)
	if t.TexCoord == 0 && !placed {
		return ""
	}
	set := strconv.Itoa(t.TexCoord)
	tc := b.cached("texcoord"+set, func() string {
		return b.add("texcoord"+set, "ND_texcoord_vector2", mtlxNum("index", float64(t.TexCoord)))
	})
	if !placed {
		return tc
	}
	return b.cached(fmt.Sprint("place", set, t.Scale, t.Offset), func() string {
		// glTF's uv*s+o, V down, is (u*sx + ox, v*sy + 1 - sy - oy) in MaterialX's V-up texture space; place2d computes uv/scale - offset.
		return b.add("place2d", "ND_place2d_vector2", mtlxLink("texcoord", tc), mtlxNum("scale", 1/sx, 1/sy), mtlxNum("offset", -ox, -(1-sy-oy)))
	})
}

// image reads t as typ ("float", "color3", "color4", "vector3" or "vector4"); color images are sRGB, every other one linear data.
func (b *mtlxBuilder) image(slot string, t *MtlxTexture, typ string, color bool) string {
	cs := "lin_rec709"
	if color {
		cs = "srgb_texture"
	}
	uv := b.uv(t)
	return b.cached(strings.Join([]string{"image", typ, cs, t.File, uv, t.WrapU, t.WrapV}, "\x00"), func() string {
		ins := []mtlxIn{{name: "file", str: t.File, colorspace: cs}}
		if uv != "" {
			ins = append(ins, mtlxLink("texcoord", uv))
		}
		if t.WrapU != "" && t.WrapU != "periodic" {
			ins = append(ins, mtlxStr("uaddressmode", t.WrapU))
		}
		if t.WrapV != "" && t.WrapV != "periodic" {
			ins = append(ins, mtlxStr("vaddressmode", t.WrapV))
		}
		return b.add(slot+"_image", "ND_image_"+typ, ins...)
	})
}

// channel is channel ch (0 red to 3 alpha) of the linear image t; red reads the image as a float, which takes its first channel whatever it holds.
func (b *mtlxBuilder) channel(slot string, t *MtlxTexture, ch int) string {
	if ch == 0 {
		return b.image(slot, t, "float", false)
	}
	img := b.image(slot, t, "vector4", false)
	return b.cached(fmt.Sprint("extract", img, ch), func() string {
		return b.add(slot+"_"+string("rgba"[ch]), "ND_extract_vector4", mtlxLink("in", img), mtlxNum("index", float64(ch)))
	})
}

// colorRGB is the RGB of the sRGB image t.
func (b *mtlxBuilder) colorRGB(slot string, t *MtlxTexture) string {
	return b.image(slot, t, "color3", true)
}

// mulF is node times f, a node named after name unless f is 1; graph outputs take the shader input names, so the node names differ from them.
func (b *mtlxBuilder) mulF(name, node string, f float64) string {
	if f == 1 {
		return node
	}
	return b.add(name+"_mul", "ND_multiply_float", mtlxLink("in1", node), mtlxNum("in2", f))
}

func (b *mtlxBuilder) mulC(name, node string, c [3]float64) string {
	if c == [3]float64{1, 1, 1} {
		return node
	}
	return b.add(name+"_mul", "ND_multiply_color3", mtlxLink("in1", node), mtlxNum("in2", c[:]...))
}

// set gives shader input name a value; an empty name is an input the shader lacks.
func (b *mtlxBuilder) set(name string, v ...float64) {
	if name != "" {
		b.sh[name] = mtlxNum(name, v...)
	}
}

// connect feeds shader input name from node through a graph output of the same name.
func (b *mtlxBuilder) connect(name, node string) {
	b.g.outs = append(b.g.outs, mtlxLink(name, node))
	b.sh[name] = mtlxLink(name, name)
}

// float sets shader input name to f times channel ch of t, or to f without t.
func (b *mtlxBuilder) float(name string, f float64, slot string, t *MtlxTexture, ch int) {
	if t == nil {
		b.set(name, f)
		return
	}
	b.connect(name, b.mulF(name, b.channel(slot, t, ch), f))
}

// color sets shader input name to c times the sRGB image t, or to c without t.
func (b *mtlxBuilder) color(name string, c [3]float64, slot string, t *MtlxTexture) {
	if t == nil {
		b.set(name, c[:]...)
		return
	}
	b.connect(name, b.mulC(name, b.colorRGB(slot, t), c))
}

// mtlxModel names the inputs of a surface shader; an empty name is one the shader lacks. subDist holds the widest subsurface mean free path and subShape, a colour, each channel's share of it.
type mtlxModel struct {
	def                                                string
	base, baseColor, metalness                         string
	specWeight, specColor, roughness, ior, aniso       string
	transWeight, transColor, transDepth                string
	fuzzWeight, fuzzColor, fuzzRough                   string
	coatWeight, coatRough, coatIOR, coatNormal         string
	subWeight, subColor, subDist, subShape             string
	emitAmount, emitColor, opacity, thinWalled, normal string
	opacityColor                                       bool
}

var mtlxModels = map[string]mtlxModel{
	MtlxOpenPBR: {
		def: "ND_open_pbr_surface_surfaceshader", base: "base_weight", baseColor: "base_color", metalness: "base_metalness",
		specWeight: "specular_weight", specColor: "specular_color", roughness: "specular_roughness", ior: "specular_ior", aniso: "specular_roughness_anisotropy",
		transWeight: "transmission_weight", transColor: "transmission_color", transDepth: "transmission_depth",
		fuzzWeight: "fuzz_weight", fuzzColor: "fuzz_color", fuzzRough: "fuzz_roughness",
		coatWeight: "coat_weight", coatRough: "coat_roughness", coatIOR: "coat_ior", coatNormal: "geometry_coat_normal",
		subWeight: "subsurface_weight", subColor: "subsurface_color", subDist: "subsurface_radius", subShape: "subsurface_radius_scale",
		emitAmount: "emission_luminance", emitColor: "emission_color", opacity: "geometry_opacity", thinWalled: "geometry_thin_walled", normal: "geometry_normal",
	},
	MtlxStandardSurface: {
		def: "ND_standard_surface_surfaceshader", base: "base", baseColor: "base_color", metalness: "metalness",
		specWeight: "specular", specColor: "specular_color", roughness: "specular_roughness", ior: "specular_IOR", aniso: "specular_anisotropy",
		transWeight: "transmission", transColor: "transmission_color", transDepth: "transmission_depth",
		fuzzWeight: "sheen", fuzzColor: "sheen_color", fuzzRough: "sheen_roughness",
		coatWeight: "coat", coatRough: "coat_roughness", coatIOR: "coat_IOR", coatNormal: "coat_normal",
		subWeight: "subsurface", subColor: "subsurface_color", subDist: "subsurface_scale", subShape: "subsurface_radius",
		emitAmount: "emission", emitColor: "emission_color", opacity: "opacity", thinWalled: "thin_walled", normal: "normal", opacityColor: true,
	},
}

// MtlxShaderDef is the node definition of a MaterialX surface shader, or "" for one the writer does not know.
func MtlxShaderDef(shader string) string { return mtlxModels[mtlxShader(shader)].def }

func mtlxShader(shader string) string {
	if shader == "" {
		return MtlxOpenPBR
	}
	return shader
}

// buildMtlx maps m onto the surface shader of model md.
func buildMtlx(m *MtlxMaterial, md mtlxModel) mtlxGraph {
	b := &mtlxBuilder{used: map[string]bool{}, cache: map[string]string{}, sh: map[string]mtlxIn{}}
	cut := m.AlphaMode != "" && m.AlphaMode != "opaque"

	// Base colour and alpha.
	baseRGB, alpha := "", ""
	switch {
	case m.BaseColorTex != nil:
		img := b.image("base", m.BaseColorTex, "color4", true)
		baseRGB = b.mulC("base_color", b.add("base_rgb", "ND_convert_color4_color3", mtlxLink("in", img)), m.BaseColor)
		if cut {
			alpha = b.mulF("alpha", b.add("base_alpha", "ND_extract_color4", mtlxLink("in", img), mtlxNum("index", 3)), m.Alpha)
		}
	case m.VertexColor:
		baseRGB = b.add("vertex_color", "ND_geompropvalue_color3", mtlxStr("geomprop", "displayColor"))
		if cut {
			alpha = b.add("vertex_opacity", "ND_geompropvalue_float", mtlxStr("geomprop", "displayOpacity"))
		}
	}
	setBase := func(name string) {
		if baseRGB != "" {
			b.connect(name, baseRGB)
		} else {
			b.set(name, m.BaseColor[:]...)
		}
	}

	if m.Unlit {
		b.set(md.base, 0)
		b.set(md.specWeight, 0)
		setBase(md.emitColor)
		b.set(md.emitAmount, 1)
	} else {
		b.set(md.base, 1)
		setBase(md.baseColor)
		b.float(md.metalness, m.Metallic, "metallic_roughness", m.MetallicRoughnessTex, 2)
		if m.MetallicRoughnessTex != nil {
			b.float(md.roughness, m.Roughness, "metallic_roughness", m.MetallicRoughnessTex, 1)
		} else {
			b.float(md.roughness, m.Roughness, "roughness", m.RoughnessTex, 0)
		}
		ior := m.IOR
		if ior == 0 {
			ior = 1.5
		}
		b.set(md.ior, ior)
		if m.Specular {
			b.float(md.specWeight, m.SpecularWeight, "specular", m.SpecularTex, 3)
			b.color(md.specColor, m.SpecularColor, "specular_color", m.SpecularColorTex)
		}
		if m.Anisotropy != 0 {
			b.set(md.aniso, m.Anisotropy)
		}
		if m.NormalTex != nil {
			img := b.image("normal", m.NormalTex, "vector3", false)
			b.connect(md.normal, b.add("normal_map", "ND_normalmap_float", mtlxLink("in", img), mtlxNum("scale", m.NormalScale)))
		}
		if e := m.Emissive; e != [3]float64{} {
			k := max(1, e[0], e[1], e[2])
			b.color(md.emitColor, [3]float64{e[0] / k, e[1] / k, e[2] / k}, "emissive", m.EmissiveTex)
			b.set(md.emitAmount, k)
		}
		if m.Coat > 0 {
			b.float(md.coatWeight, m.Coat, "coat", m.CoatTex, 0)
			b.float(md.coatRough, m.CoatRoughness, "coat_roughness", m.CoatRoughnessTex, 1)
			coatIOR := m.CoatIOR
			if coatIOR == 0 {
				coatIOR = 1.5
			}
			b.set(md.coatIOR, coatIOR)
			if m.CoatNormalTex != nil {
				img := b.image("coat_normal", m.CoatNormalTex, "vector3", false)
				b.connect(md.coatNormal, b.add("coat_normal_map", "ND_normalmap_float", mtlxLink("in", img), mtlxNum("scale", m.CoatNormalScale)))
			}
		}
		if m.Subsurface > 0 {
			r := m.SubsurfaceRadius
			k := max(r[0], r[1], r[2])
			b.set(md.subWeight, m.Subsurface)
			b.set(md.subColor, m.SubsurfaceColor[:]...)
			if k > 0 {
				b.set(md.subDist, k)
				b.set(md.subShape, r[0]/k, r[1]/k, r[2]/k)
			}
		}
		if m.SheenColor != [3]float64{} {
			b.set(md.fuzzWeight, 1)
			b.color(md.fuzzColor, m.SheenColor, "sheen_color", m.SheenColorTex)
			b.float(md.fuzzRough, m.SheenRoughness, "sheen_roughness", m.SheenRoughnessTex, 3)
		}
		if m.Transmission > 0 {
			b.float(md.transWeight, m.Transmission, "transmission", m.TransmissionTex, 0)
			if d := m.AttenuationDistance; m.Thickness > 0 && d > 0 && !math.IsInf(d, 0) {
				b.set(md.transColor, m.AttenuationColor[:]...)
				b.set(md.transDepth, d)
			} else {
				setBase(md.transColor)
			}
			if m.Thickness == 0 {
				b.set(md.thinWalled, 1)
			}
		}
	}

	if cut {
		opacity, constant := alpha, m.Alpha
		if m.AlphaMode == "mask" {
			if opacity != "" {
				opacity = b.add("opacity_mask", "ND_ifgreatereq_float", mtlxLink("value1", opacity), mtlxNum("value2", m.AlphaCutoff), mtlxNum("in1", 1), mtlxNum("in2", 0))
			} else if constant >= m.AlphaCutoff {
				constant = 1
			} else {
				constant = 0
			}
		}
		switch {
		case opacity == "" && md.opacityColor:
			b.set(md.opacity, constant, constant, constant)
		case opacity == "":
			b.set(md.opacity, constant)
		case md.opacityColor:
			b.connect(md.opacity, b.add("opacity_color", "ND_convert_float_color3", mtlxLink("in", opacity)))
		default:
			b.connect(md.opacity, opacity)
		}
	}

	b.g.shader.def = md.def
	for _, p := range mtlxDefs[md.def].ins {
		if in, ok := b.sh[p.name]; ok {
			b.g.shader.ins = append(b.g.shader.ins, in)
		}
	}
	// Graph outputs follow the shader's input order, so a material reads the same whichever input it sets first.
	slices.SortStableFunc(b.g.outs, func(x, y mtlxIn) int {
		return slices.IndexFunc(b.g.shader.ins, func(in mtlxIn) bool { return in.name == x.name }) - slices.IndexFunc(b.g.shader.ins, func(in mtlxIn) bool { return in.name == y.name })
	})
	return b.g
}

// mtlxValue is in's value as MaterialX writes a value of type typ.
func mtlxValue(typ string, in mtlxIn) string {
	switch typ {
	case "string", "filename":
		return in.str
	case "boolean":
		if in.nums[0] != 0 {
			return "true"
		}
		return "false"
	case "integer":
		return strconv.Itoa(int(in.nums[0]))
	}
	parts := make([]string, len(in.nums))
	for i, v := range in.nums {
		parts[i] = usdFloat(float32(v))
	}
	return strings.Join(parts, ", ")
}

// mtlxUSDType is the USD value type of MaterialX type typ, as usdMtlx translates it.
func mtlxUSDType(typ string) string {
	switch typ {
	case "float":
		return "float"
	case "integer":
		return "int"
	case "boolean":
		return "bool"
	case "string":
		return "string"
	case "filename":
		return "asset"
	case "color3":
		return "color3f"
	case "color4":
		return "color4f"
	case "vector2":
		return "float2"
	case "vector3":
		return "float3"
	case "vector4":
		return "float4"
	}
	return "token"
}

// mtlxUSDValue is in's value as a USD layer writes a value of MaterialX type typ.
func mtlxUSDValue(typ string, in mtlxIn) string {
	switch typ {
	case "string":
		return strconv.Quote(in.str)
	case "filename":
		return "@" + in.str + "@"
	case "boolean", "integer":
		return strconv.Itoa(int(in.nums[0]))
	case "float":
		return usdFloat(float32(in.nums[0]))
	}
	return "(" + mtlxValue(typ, in) + ")"
}

func xmlAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// EncodeMaterialX writes mats as one MaterialX 1.39 document in linear Rec. 709: per material a node graph NG_<name> of the images and arithmetic it samples, a surface shader SR_<name> of shader (MtlxOpenPBR when empty, or MtlxStandardSurface) and a surfacematerial <name>.
func EncodeMaterialX(mats []MtlxMaterial, shader string) ([]byte, error) {
	md, ok := mtlxModels[mtlxShader(shader)]
	if !ok {
		return nil, fmt.Errorf("scene: MaterialX shader %q must be one of %s", shader, strings.Join(MtlxShaders, ", "))
	}
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\"?>\n<materialx version=\"1.39\" colorspace=\"lin_rec709\">\n")
	writeNode := func(indent string, n mtlxNode, conn func(in mtlxIn) string) {
		def := mtlxDefs[n.def]
		fmt.Fprintf(&buf, "%s<%s name=\"%s\" type=\"%s\" nodedef=\"%s\">\n", indent, def.node, n.name, def.out, n.def)
		for _, in := range n.ins {
			typ := mtlxPortType(n.def, in.name)
			fmt.Fprintf(&buf, "%s  <input name=\"%s\" type=\"%s\"", indent, in.name, typ)
			if in.from != "" {
				buf.WriteString(conn(in))
			} else {
				fmt.Fprintf(&buf, " value=\"%s\"", xmlAttr(mtlxValue(typ, in)))
			}
			if in.colorspace != "" {
				fmt.Fprintf(&buf, " colorspace=\"%s\"", in.colorspace)
			}
			buf.WriteString(" />\n")
		}
		fmt.Fprintf(&buf, "%s</%s>\n", indent, def.node)
	}
	used := map[string]bool{}
	for i := range mats {
		m := &mats[i]
		name := uniqueName(used, usdIdent(m.Name), "material_"+strconv.Itoa(i+1))
		ng, sr := uniqueName(used, "NG_"+name, ""), uniqueName(used, "SR_"+name, "")
		g := buildMtlx(m, md)
		g.shader.name = sr
		if len(g.nodes) > 0 {
			fmt.Fprintf(&buf, "  <nodegraph name=\"%s\">\n", ng)
			for _, n := range g.nodes {
				writeNode("    ", n, func(in mtlxIn) string { return fmt.Sprintf(" nodename=\"%s\"", in.from) })
			}
			for _, o := range g.outs {
				fmt.Fprintf(&buf, "    <output name=\"%s\" type=\"%s\" nodename=\"%s\" />\n", o.name, mtlxDefs[g.nodeDef(o.from)].out, o.from)
			}
			buf.WriteString("  </nodegraph>\n")
		}
		writeNode("  ", g.shader, func(in mtlxIn) string { return fmt.Sprintf(" nodegraph=\"%s\" output=\"%s\"", ng, in.from) })
		writeNode("  ", mtlxNode{name: name, def: "ND_surfacematerial", ins: []mtlxIn{mtlxLink("surfaceshader", sr)}}, func(in mtlxIn) string {
			return fmt.Sprintf(" nodename=\"%s\"", in.from)
		})
	}
	buf.WriteString("</materialx>\n")
	return buf.Bytes(), nil
}

// nodeDef is the definition of graph node name.
func (g *mtlxGraph) nodeDef(name string) string {
	for _, n := range g.nodes {
		if n.name == name {
			return n.def
		}
	}
	return ""
}

// writeMtlx writes g as the UsdShade prims of the Material at path: the surface shader MtlxSurface and the node graph MtlxGraph it reads.
func (s *usdStage) writeMtlx(path string, g mtlxGraph) {
	graph := path + "/MtlxGraph"
	writeIns := func(n mtlxNode, conn func(from string) string) {
		for _, in := range n.ins {
			typ := mtlxPortType(n.def, in.name)
			decl := mtlxUSDType(typ) + " inputs:" + in.name
			switch {
			case in.from != "":
				s.line("%s.connect = <%s>", decl, conn(in.from))
			case in.colorspace != "":
				s.line("%s = %s (", decl, mtlxUSDValue(typ, in))
				s.depth++
				s.line("colorSpace = %q", in.colorspace)
				s.depth--
				s.line(")")
			default:
				s.line("%s = %s", decl, mtlxUSDValue(typ, in))
			}
		}
		s.line("%s outputs:out", mtlxUSDType(mtlxDefs[n.def].out))
	}
	s.open("def Shader", "MtlxSurface")
	s.line("uniform token info:id = %q", g.shader.def)
	writeIns(g.shader, func(from string) string { return graph + ".outputs:" + from })
	s.close()
	if len(g.nodes) == 0 {
		return
	}
	s.open("def NodeGraph", "MtlxGraph")
	for _, o := range g.outs {
		s.line("%s outputs:%s.connect = <%s/%s.outputs:out>", mtlxUSDType(mtlxDefs[g.nodeDef(o.from)].out), o.name, graph, o.from)
	}
	for _, n := range g.nodes {
		s.open("def Shader", n.name)
		s.line("uniform token info:id = %q", n.def)
		writeIns(n, func(from string) string { return graph + "/" + from + ".outputs:out" })
		s.close()
	}
	s.close()
}

// mtlxMaterial is material um in the MaterialX writer's terms, its maps written beside the layer as the preview surface writes them. NSGo Game's scenemodel.Material carries no KHR_materials_specular, clear coat texture or clear coat normal map, so a USD export writes no specular lobe and an untextured coat, where material -export mtlx, reading the glTF, writes both: https://github.com/nsgo-dev/nsgo-game/issues/4088.
func (s *usdStage) mtlxMaterial(um usdMaterial) MtlxMaterial {
	m := um.mat
	uv := m.UVTransform
	if uv == (render3d.UVTransform{}) {
		uv = render3d.IdentityUVTransform()
	}
	tex := func(slot string, t *scenemodel.Texture) *MtlxTexture {
		if t == nil || t.Image == nil {
			return nil
		}
		return &MtlxTexture{
			File:  s.texture(um.name, slot, t),
			Scale: [2]float64{float64(uv.Scale[0]), float64(uv.Scale[1])}, Offset: [2]float64{float64(uv.Offset[0]), float64(uv.Offset[1])},
			WrapU: mtlxWrap(t.Sampler.AddressU), WrapV: mtlxWrap(t.Sampler.AddressV),
		}
	}
	f := func(v float32) float64 { return float64(v) }
	out := MtlxMaterial{
		Name: um.name, Unlit: m.Unlit,
		BaseColor: [3]float64{f(m.BaseColor.X), f(m.BaseColor.Y), f(m.BaseColor.Z)}, Alpha: f(m.BaseColor.W),
		BaseColorTex: tex("baseColor", m.BaseColorTexture),
		Metallic:     f(m.Metallic), Roughness: f(m.Roughness),
		MetallicRoughnessTex: tex("metallicRoughness", m.MetallicRoughnessTexture),
		NormalTex:            tex("normal", m.NormalTexture), NormalScale: f(m.NormalScale),
		Emissive:    [3]float64{f(m.Emissive.X), f(m.Emissive.Y), f(m.Emissive.Z)},
		EmissiveTex: tex("emissive", m.EmissiveTexture),
		AlphaCutoff: f(m.AlphaCutoff),
		Coat:        f(m.Clearcoat), CoatRoughness: f(m.ClearcoatRoughness),
		SheenColor: [3]float64{f(m.Sheen.Color[0]), f(m.Sheen.Color[1]), f(m.Sheen.Color[2])}, SheenRoughness: f(m.Sheen.Roughness),
		Transmission: f(m.Transmission), IOR: f(m.IOR),
		Thickness: f(m.Volume.ThicknessFactor), AttenuationDistance: f(m.Volume.AttenuationDistance),
		AttenuationColor: [3]float64{f(m.Volume.AttenuationColor.X), f(m.Volume.AttenuationColor.Y), f(m.Volume.AttenuationColor.Z)},
		Anisotropy:       f(m.Anisotropy.Strength),
	}
	out.VertexColor = out.BaseColorTex == nil && s.vcMats[um.id]
	if out.MetallicRoughnessTex == nil {
		out.RoughnessTex = tex("roughness", m.RoughnessTexture)
	}
	if out.SheenColor != [3]float64{} {
		out.SheenColorTex = tex("sheenColor", m.SheenColorTexture)
		out.SheenRoughnessTex = tex("sheenRoughness", m.SheenRoughnessTexture)
	}
	if out.Transmission > 0 {
		out.TransmissionTex = tex("transmission", m.TransmissionTexture)
	}
	switch m.AlphaMode {
	case render3d.AlphaMask:
		out.AlphaMode = "mask"
	case render3d.AlphaBlend:
		out.AlphaMode = "blend"
	default:
		out.AlphaMode = "opaque"
	}
	return out
}

func mtlxWrap(m gpu.AddressMode) string {
	switch m {
	case gpu.AddressClampToEdge:
		return "clamp"
	case gpu.AddressMirrorRepeat:
		return "mirror"
	}
	return "periodic"
}

// mtlxElem is an element of a parsed MaterialX document.
type mtlxElem struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Kids    []mtlxElem `xml:",any"`
}

func (e *mtlxElem) attr(name string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// mtlxArity is how many numbers a value of type typ holds, or 0 for a type that is not numeric.
func mtlxArity(typ string) int {
	switch typ {
	case "float", "integer":
		return 1
	case "vector2":
		return 2
	case "color3", "vector3":
		return 3
	case "color4", "vector4":
		return 4
	}
	return 0
}

// ValidateMaterialX checks a document the MaterialX writer produced without a MaterialX library: version 1.39; every node names a definition the writer knows whose category and output type it matches; every input is one of that definition's, typed as it declares, and holds either a well-formed value or a connection to a node, or a node graph output, of its type; colour spaces are srgb_texture or lin_rec709 and only on file names; names are unique in their scope and every graph node feeds something.
func ValidateMaterialX(data []byte) error {
	var root mtlxElem
	if err := xml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("materialx: %w", err)
	}
	if root.XMLName.Local != "materialx" {
		return fmt.Errorf("materialx: root element is <%s>", root.XMLName.Local)
	}
	if v, _ := root.attr("version"); v != "1.39" {
		return fmt.Errorf("materialx: version %q, want 1.39", v)
	}
	type scope struct {
		nodes map[string]*mtlxElem
		outs  map[string]string // node graph output name to type
		used  map[string]bool
	}
	newScope := func() *scope {
		return &scope{nodes: map[string]*mtlxElem{}, outs: map[string]string{}, used: map[string]bool{}}
	}
	doc := newScope()
	graphs := map[string]*scope{}
	collect := func(sc *scope, kids []mtlxElem, where string) error {
		for i := range kids {
			k := &kids[i]
			name, _ := k.attr("name")
			if name == "" {
				return fmt.Errorf("materialx: %s: <%s> has no name", where, k.XMLName.Local)
			}
			if _, dup := sc.nodes[name]; dup {
				return fmt.Errorf("materialx: %s: two elements are named %q", where, name)
			}
			if _, dup := graphs[name]; dup && sc == doc {
				return fmt.Errorf("materialx: two elements are named %q", name)
			}
			switch k.XMLName.Local {
			case "nodegraph":
				if sc != doc {
					return fmt.Errorf("materialx: %s: nested node graph %q", where, name)
				}
				graphs[name] = newScope()
			case "output":
				typ, _ := k.attr("type")
				sc.outs[name] = typ
			default:
				sc.nodes[name] = k
			}
		}
		return nil
	}
	if err := collect(doc, root.Kids, "document"); err != nil {
		return err
	}
	for i := range root.Kids {
		if g := &root.Kids[i]; g.XMLName.Local == "nodegraph" {
			name, _ := g.attr("name")
			if err := collect(graphs[name], g.Kids, "node graph "+name); err != nil {
				return err
			}
		}
	}
	checkNode := func(sc *scope, n *mtlxElem, where string) error {
		name, _ := n.attr("name")
		where += " node " + name
		defName, _ := n.attr("nodedef")
		def, ok := mtlxDefs[defName]
		if !ok {
			return fmt.Errorf("materialx: %s: unknown nodedef %q", where, defName)
		}
		if typ, _ := n.attr("type"); def.node != n.XMLName.Local || def.out != typ {
			return fmt.Errorf("materialx: %s: <%s type=%q> does not match %s (<%s type=%q>)", where, n.XMLName.Local, typ, defName, def.node, def.out)
		}
		seen := map[string]bool{}
		for _, in := range n.Kids {
			iname, _ := in.attr("name")
			if in.XMLName.Local != "input" {
				return fmt.Errorf("materialx: %s: unexpected <%s>", where, in.XMLName.Local)
			}
			want := mtlxPortType(defName, iname)
			if want == "" {
				return fmt.Errorf("materialx: %s: %s has no input %q", where, defName, iname)
			}
			if seen[iname] {
				return fmt.Errorf("materialx: %s: input %q is set twice", where, iname)
			}
			seen[iname] = true
			if typ, _ := in.attr("type"); typ != want {
				return fmt.Errorf("materialx: %s: input %s has type %q, want %q", where, iname, typ, want)
			}
			if cs, ok := in.attr("colorspace"); ok && (want != "filename" || cs != "srgb_texture" && cs != "lin_rec709") {
				return fmt.Errorf("materialx: %s: input %s has colorspace %q", where, iname, cs)
			}
			value, hasValue := in.attr("value")
			node, hasNode := in.attr("nodename")
			graph, hasGraph := in.attr("nodegraph")
			out, _ := in.attr("output")
			switch {
			case hasValue && !hasNode && !hasGraph:
				if err := mtlxCheckValue(want, value); err != nil {
					return fmt.Errorf("materialx: %s: input %s: %w", where, iname, err)
				}
			case hasNode && !hasValue && !hasGraph:
				src, ok := sc.nodes[node]
				if !ok {
					return fmt.Errorf("materialx: %s: input %s connects to missing node %q", where, iname, node)
				}
				if typ, _ := src.attr("type"); typ != want {
					return fmt.Errorf("materialx: %s: input %s (%s) connects to %s of type %s", where, iname, want, node, typ)
				}
				sc.used[node] = true
			case hasGraph && !hasValue && !hasNode && sc == doc:
				g, ok := graphs[graph]
				if !ok {
					return fmt.Errorf("materialx: %s: input %s connects to missing node graph %q", where, iname, graph)
				}
				typ, ok := g.outs[out]
				if !ok || typ != want {
					return fmt.Errorf("materialx: %s: input %s (%s) connects to %s output %q of type %q", where, iname, want, graph, out, typ)
				}
				g.used["output "+out] = true
			default:
				return fmt.Errorf("materialx: %s: input %s needs exactly one of a value, a nodename or a nodegraph output", where, iname)
			}
		}
		return nil
	}
	for i := range root.Kids {
		k := &root.Kids[i]
		if k.XMLName.Local != "nodegraph" {
			if err := checkNode(doc, k, "document"); err != nil {
				return err
			}
			continue
		}
		gname, _ := k.attr("name")
		g := graphs[gname]
		for j := range k.Kids {
			n := &k.Kids[j]
			if n.XMLName.Local != "output" {
				if err := checkNode(g, n, "node graph "+gname); err != nil {
					return err
				}
				continue
			}
			oname, _ := n.attr("name")
			node, _ := n.attr("nodename")
			src, ok := g.nodes[node]
			if !ok {
				return fmt.Errorf("materialx: node graph %s: output %s reads missing node %q", gname, oname, node)
			}
			if typ, _ := src.attr("type"); typ != g.outs[oname] {
				return fmt.Errorf("materialx: node graph %s: output %s (%s) reads %s of type %s", gname, oname, g.outs[oname], node, typ)
			}
			g.used[node] = true
		}
	}
	for gname, g := range graphs {
		for name := range g.nodes {
			if !g.used[name] {
				return fmt.Errorf("materialx: node graph %s: node %s feeds nothing", gname, name)
			}
		}
		for name := range g.outs {
			if !g.used["output "+name] {
				return fmt.Errorf("materialx: node graph %s: output %s feeds nothing", gname, name)
			}
		}
	}
	return nil
}

// mtlxCheckValue checks that value is well formed for type typ.
func mtlxCheckValue(typ, value string) error {
	switch typ {
	case "boolean":
		if value != "true" && value != "false" {
			return fmt.Errorf("boolean %q", value)
		}
		return nil
	case "string", "filename":
		return nil
	case "integer":
		_, err := strconv.Atoi(value)
		return err
	}
	n := mtlxArity(typ)
	if n == 0 {
		return fmt.Errorf("type %s takes no value", typ)
	}
	parts := strings.Split(value, ",")
	if len(parts) != n {
		return fmt.Errorf("%s %q has %d components, want %d", typ, value, len(parts), n)
	}
	for _, p := range parts {
		if _, err := strconv.ParseFloat(strings.TrimSpace(p), 64); err != nil {
			return fmt.Errorf("%s %q: %w", typ, value, err)
		}
	}
	return nil
}
