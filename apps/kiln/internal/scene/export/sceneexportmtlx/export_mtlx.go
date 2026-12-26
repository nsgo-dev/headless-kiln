package sceneexportmtlx

import (
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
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
	// Primvar, when set, is the geometry property the UV set is read as. USD needs it for a set after the first: its renderers read a texcoord node at st whatever its index is.
	Primvar string
	// Scale and Offset are the glTF texture transform uv*Scale+Offset, with V running down the image; a zero Scale is the identity.
	Scale, Offset [2]float64
	// Rotation is the glTF texture rotation in radians, applied between Scale and Offset.
	Rotation float64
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
	Node, Out string `json:"-" yaml:"-" xml:"-"`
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
	return mtlxDef{Node: "image", Out: typ, ins: mtlxPorts("file filename", "layer string", "default "+typ, "texcoord vector2", "uaddressmode string", "vaddressmode string", "filtertype string", "framerange string", "frameoffset integer", "frameendaction string")}
}

// mtlxDefs are the node definitions the writer uses, as MaterialX 1.39 declares them.
var MtlxDefs = map[string]mtlxDef{
	"ND_open_pbr_surface_surfaceshader": {Node: "open_pbr_surface", Out: "surfaceshader", ins: mtlxPorts(
		"base_weight float", "base_color color3", "base_diffuse_roughness float", "base_metalness float",
		"specular_weight float", "specular_color color3", "specular_roughness float", "specular_ior float", "specular_roughness_anisotropy float",
		"transmission_weight float", "transmission_color color3", "transmission_depth float", "transmission_scatter color3", "transmission_scatter_anisotropy float", "transmission_dispersion_scale float", "transmission_dispersion_abbe_number float",
		"subsurface_weight float", "subsurface_color color3", "subsurface_radius float", "subsurface_radius_scale color3", "subsurface_scatter_anisotropy float",
		"fuzz_weight float", "fuzz_color color3", "fuzz_roughness float",
		"coat_weight float", "coat_color color3", "coat_roughness float", "coat_roughness_anisotropy float", "coat_ior float", "coat_darkening float",
		"thin_film_weight float", "thin_film_thickness float", "thin_film_ior float",
		"emission_luminance float", "emission_color color3",
		"geometry_opacity float", "geometry_thin_walled boolean", "geometry_normal vector3", "geometry_coat_normal vector3", "geometry_tangent vector3", "geometry_coat_tangent vector3")},
	"ND_standard_surface_surfaceshader": {Node: "standard_surface", Out: "surfaceshader", ins: mtlxPorts(
		"base float", "base_color color3", "diffuse_roughness float", "metalness float",
		"specular float", "specular_color color3", "specular_roughness float", "specular_IOR float", "specular_anisotropy float", "specular_rotation float",
		"transmission float", "transmission_color color3", "transmission_depth float", "transmission_scatter color3", "transmission_scatter_anisotropy float", "transmission_dispersion float", "transmission_extra_roughness float",
		"subsurface float", "subsurface_color color3", "subsurface_radius color3", "subsurface_scale float", "subsurface_anisotropy float",
		"sheen float", "sheen_color color3", "sheen_roughness float",
		"coat float", "coat_color color3", "coat_roughness float", "coat_anisotropy float", "coat_rotation float", "coat_IOR float", "coat_normal vector3", "coat_affect_color float", "coat_affect_roughness float",
		"thin_film_thickness float", "thin_film_IOR float",
		"emission float", "emission_color color3", "opacity color3", "thin_walled boolean", "normal vector3", "tangent vector3")},
	"ND_surfacematerial":       {Node: "surfacematerial", Out: "material", ins: mtlxPorts("surfaceshader surfaceshader", "backsurfaceshader surfaceshader", "displacementshader displacementshader")},
	"ND_image_float":           mtlxImageDef("float"),
	"ND_image_color3":          mtlxImageDef("color3"),
	"ND_image_color4":          mtlxImageDef("color4"),
	"ND_image_vector3":         mtlxImageDef("vector3"),
	"ND_image_vector4":         mtlxImageDef("vector4"),
	"ND_texcoord_vector2":      {Node: "texcoord", Out: "vector2", ins: mtlxPorts("index integer")},
	"ND_geompropvalue_vector2": {Node: "geompropvalue", Out: "vector2", ins: mtlxPorts("geomprop string", "default vector2")},
	"ND_place2d_vector2":       {Node: "place2d", Out: "vector2", ins: mtlxPorts("texcoord vector2", "pivot vector2", "scale vector2", "rotate float", "offset vector2", "operationorder integer")},
	"ND_normalmap_float":       {Node: "normalmap", Out: "vector3", ins: mtlxPorts("in vector3", "scale float", "normal vector3", "tangent vector3", "bitangent vector3")},
	"ND_convert_color4_color3": {Node: "convert", Out: "color3", ins: mtlxPorts("in color4")},
	"ND_convert_float_color3":  {Node: "convert", Out: "color3", ins: mtlxPorts("in float")},
	"ND_extract_color4":        {Node: "extract", Out: "float", ins: mtlxPorts("in color4", "index integer")},
	"ND_extract_vector4":       {Node: "extract", Out: "float", ins: mtlxPorts("in vector4", "index integer")},
	"ND_multiply_float":        {Node: "multiply", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_multiply_color3":       {Node: "multiply", Out: "color3", ins: mtlxPorts("in1 color3", "in2 color3")},
	"ND_ifgreatereq_float":     {Node: "ifgreatereq", Out: "float", ins: mtlxPorts("value1 float", "value2 float", "in1 float", "in2 float")},
	"ND_geompropvalue_color3":  {Node: "geompropvalue", Out: "color3", ins: mtlxPorts("geomprop string", "default color3")},
	"ND_geompropvalue_float":   {Node: "geompropvalue", Out: "float", ins: mtlxPorts("geomprop string", "default float")},

	// The procedural nodes texture graphs export to (TextureGraphMtlx).
	"ND_position_vector3":        {Node: "position", Out: "vector3", ins: mtlxPorts("space string")},
	"ND_normal_vector3":          {Node: "normal", Out: "vector3", ins: mtlxPorts("space string")},
	"ND_convert_vector2_vector3": {Node: "convert", Out: "vector3", ins: mtlxPorts("in vector2")},
	"ND_combine3_vector3":        {Node: "combine3", Out: "vector3", ins: mtlxPorts("in1 float", "in2 float", "in3 float")},
	"ND_extract_vector2":         {Node: "extract", Out: "float", ins: mtlxPorts("in vector2", "index integer")},
	"ND_extract_vector3":         {Node: "extract", Out: "float", ins: mtlxPorts("in vector3", "index integer")},
	"ND_add_vector3":             {Node: "add", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_subtract_vector3":        {Node: "subtract", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_multiply_vector3":        {Node: "multiply", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_multiply_vector3FA":      {Node: "multiply", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 float")},
	"ND_divide_vector3":          {Node: "divide", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_crossproduct_vector3":    {Node: "crossproduct", Out: "vector3", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_normalize_vector3":       {Node: "normalize", Out: "vector3", ins: mtlxPorts("in vector3")},
	"ND_absval_vector3":          {Node: "absval", Out: "vector3", ins: mtlxPorts("in vector3")},
	"ND_dotproduct_vector3":      {Node: "dotproduct", Out: "float", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_magnitude_vector3":       {Node: "magnitude", Out: "float", ins: mtlxPorts("in vector3")},
	"ND_distance_vector3":        {Node: "distance", Out: "float", ins: mtlxPorts("in1 vector3", "in2 vector3")},
	"ND_noise3d_float":           {Node: "noise3d", Out: "float", ins: mtlxPorts("amplitude float", "pivot float", "position vector3")},
	"ND_fractal3d_float":         {Node: "fractal3d", Out: "float", ins: mtlxPorts("amplitude float", "octaves integer", "lacunarity float", "diminish float", "position vector3")},
	"ND_worleynoise3d_float":     {Node: "worleynoise3d", Out: "float", ins: mtlxPorts("position vector3", "jitter float", "style integer")},
	"ND_worleynoise3d_vector2":   {Node: "worleynoise3d", Out: "vector2", ins: mtlxPorts("position vector3", "jitter float", "style integer")},
	"ND_add_float":               {Node: "add", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_subtract_float":          {Node: "subtract", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_divide_float":            {Node: "divide", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_modulo_float":            {Node: "modulo", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_min_float":               {Node: "min", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_max_float":               {Node: "max", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_power_float":             {Node: "power", Out: "float", ins: mtlxPorts("in1 float", "in2 float")},
	"ND_absval_float":            {Node: "absval", Out: "float", ins: mtlxPorts("in float")},
	"ND_sin_float":               {Node: "sin", Out: "float", ins: mtlxPorts("in float")},
	"ND_cos_float":               {Node: "cos", Out: "float", ins: mtlxPorts("in float")},
	"ND_floor_float":             {Node: "floor", Out: "float", ins: mtlxPorts("in float")},
	"ND_ifequal_float":           {Node: "ifequal", Out: "float", ins: mtlxPorts("value1 float", "value2 float", "in1 float", "in2 float")},
	"ND_clamp_float":             {Node: "clamp", Out: "float", ins: mtlxPorts("in float", "low float", "high float")},
	"ND_smoothstep_float":        {Node: "smoothstep", Out: "float", ins: mtlxPorts("in float", "low float", "high float")},
	"ND_remap_float":             {Node: "remap", Out: "float", ins: mtlxPorts("in float", "inlow float", "inhigh float", "outlow float", "outhigh float")},
	"ND_mix_float":               {Node: "mix", Out: "float", ins: mtlxPorts("fg float", "bg float", "mix float")},
	"ND_mix_color3":              {Node: "mix", Out: "color3", ins: mtlxPorts("fg color3", "bg color3", "mix float")},
	"ND_add_color3":              {Node: "add", Out: "color3", ins: mtlxPorts("in1 color3", "in2 color3")},
	"ND_multiply_color3FA":       {Node: "multiply", Out: "color3", ins: mtlxPorts("in1 color3", "in2 float")},
	"ND_min_color3":              {Node: "min", Out: "color3", ins: mtlxPorts("in1 color3", "in2 color3")},
	"ND_max_color3":              {Node: "max", Out: "color3", ins: mtlxPorts("in1 color3", "in2 color3")},
	"ND_screen_color3":           {Node: "screen", Out: "color3", ins: mtlxPorts("fg color3", "bg color3", "mix float")},
	"ND_difference_color3":       {Node: "difference", Out: "color3", ins: mtlxPorts("fg color3", "bg color3", "mix float")},
	"ND_clamp_color3FA":          {Node: "clamp", Out: "color3", ins: mtlxPorts("in color3", "low float", "high float")},
	"ND_heighttonormal_vector3":  {Node: "heighttonormal", Out: "vector3", ins: mtlxPorts("in float", "scale float", "texcoord vector2")},
}

// mtlxPortType is the type of input name of definition def, or "" when it has none.
func MtlxPortType(def, name string) string {
	for _, p := range MtlxDefs[def].ins {
		if p.name == name {
			return p.typ
		}
	}
	return ""
}

// mtlxIn is a node input: a value, or a connection to the graph node (or, on the shader, the graph output) from.
type MtlxIn struct {
	Name       string `json:"-" yaml:"-" xml:"-"`
	nums       []float64
	str        string
	From       string `json:"-" yaml:"-" xml:"-"`
	Colorspace string `json:"-" yaml:"-" xml:"-"`
}

type MtlxNode struct {
	Name, Def string `json:"-" yaml:"-" xml:"-"`
	Ins       []MtlxIn
}

// mtlxGraph is one material's network: the texture nodes of its node graph, the graph outputs (named after the shader inputs they feed) and the surface shader.
type MtlxGraph struct {
	Nodes  []MtlxNode `json:"-" yaml:"-" xml:"-"`
	Outs   []MtlxIn   // name is the output, from its node
	Shader MtlxNode   `json:"-" yaml:"-" xml:"-"`
}

type mtlxBuilder struct {
	g     MtlxGraph
	used  map[string]bool
	cache map[string]string
	sh    map[string]MtlxIn
}

// mtlxIdent makes s a valid MaterialX element name, replacing each character other than an ASCII letter, digit or underscore with an underscore.
func mtlxIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 && (r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// mtlxValidName reports whether s is a name MaterialX's isValidName accepts: ASCII letters, digits, underscores and the namespace separator ':'.
func mtlxValidName(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c == ':' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func mtlxNum(name string, v ...float64) MtlxIn { return MtlxIn{Name: name, nums: v} }

func mtlxStr(name, s string) MtlxIn { return MtlxIn{Name: name, str: s} }

func MtlxLink(name, node string) MtlxIn { return MtlxIn{Name: name, From: node} }

// Add adds a node of definition def, named after name made a valid MaterialX name and unique among the builder's names.
func (b *mtlxBuilder) Add(name, def string, ins ...MtlxIn) string {
	name = scenecore.UniqueName(b.used, mtlxIdent(name), "node")
	b.g.Nodes = append(b.g.Nodes, MtlxNode{Name: name, Def: def, Ins: ins})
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
	placed := sx != 0 && sy != 0 && (sx != 1 || sy != 1 || ox != 0 || oy != 0 || t.Rotation != 0)
	if t.TexCoord == 0 && !placed {
		return ""
	}
	set := strconv.Itoa(t.TexCoord)
	tc := b.cached("texcoord"+set, func() string {
		if t.Primvar != "" {
			return b.Add(t.Primvar, "ND_geompropvalue_vector2", mtlxStr("geomprop", t.Primvar))
		}
		return b.Add("texcoord"+set, "ND_texcoord_vector2", mtlxNum("index", float64(t.TexCoord)))
	})
	if !placed {
		return tc
	}
	return b.cached(fmt.Sprint("place", set, t.Scale, t.Offset, t.Rotation), func() string {
		// glTF's uv*s+o, V down, is (u*sx + ox, v*sy + 1 - sy - oy) in MaterialX's V-up texture space; place2d computes rotate(uv/scale) - offset.
		ins := []MtlxIn{MtlxLink("texcoord", tc), mtlxNum("scale", 1/sx, 1/sy), mtlxNum("offset", -ox, -(1 - sy - oy))}
		if t.Rotation != 0 {
			// place2d turns clockwise by its degrees.
			sin, cos := math.Sincos(t.Rotation)
			ins = []MtlxIn{ins[0], ins[1], mtlxNum("rotate", -t.Rotation*180/math.Pi), mtlxNum("offset", -(ox + sin*sy), -(1 - cos*sy - oy))}
		}
		return b.Add("place2d", "ND_place2d_vector2", ins...)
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
		ins := []MtlxIn{{Name: "file", str: t.File, Colorspace: cs}}
		if uv != "" {
			ins = append(ins, MtlxLink("texcoord", uv))
		}
		if t.WrapU != "" && t.WrapU != "periodic" {
			ins = append(ins, mtlxStr("uaddressmode", t.WrapU))
		}
		if t.WrapV != "" && t.WrapV != "periodic" {
			ins = append(ins, mtlxStr("vaddressmode", t.WrapV))
		}
		return b.Add(slot+"_image", "ND_image_"+typ, ins...)
	})
}

// channel is channel ch (0 red to 3 alpha) of the linear image t; red reads the image as a float, which takes its first channel whatever it holds.
func (b *mtlxBuilder) channel(slot string, t *MtlxTexture, ch int) string {
	if ch == 0 {
		return b.image(slot, t, "float", false)
	}
	img := b.image(slot, t, "vector4", false)
	return b.cached(fmt.Sprint("extract", img, ch), func() string {
		return b.Add(slot+"_"+string("rgba"[ch]), "ND_extract_vector4", MtlxLink("in", img), mtlxNum("index", float64(ch)))
	})
}

// colorRGB is the RGB of the sRGB image t.
func (b *mtlxBuilder) ColorRGB(slot string, t *MtlxTexture) string {
	return b.image(slot, t, "color3", true)
}

// mulF is node times f, a node named after name unless f is 1; graph outputs take the shader input names, so the node names differ from them.
func (b *mtlxBuilder) mulF(name, node string, f float64) string {
	if f == 1 {
		return node
	}
	return b.Add(name+"_mul", "ND_multiply_float", MtlxLink("in1", node), mtlxNum("in2", f))
}

func (b *mtlxBuilder) mulC(name, node string, c [3]float64) string {
	if c == [3]float64{1, 1, 1} {
		return node
	}
	return b.Add(name+"_mul", "ND_multiply_color3", MtlxLink("in1", node), mtlxNum("in2", c[:]...))
}

// set gives shader input name a value; an empty name is an input the shader lacks.
func (b *mtlxBuilder) Set(name string, v ...float64) {
	if name != "" {
		b.sh[name] = mtlxNum(name, v...)
	}
}

// connect feeds shader input name from node through a graph output of the same name.
func (b *mtlxBuilder) connect(name, node string) {
	b.g.Outs = append(b.g.Outs, MtlxLink(name, node))
	b.sh[name] = MtlxLink(name, name)
}

// float sets shader input name to f times channel ch of t, or to f without t.
func (b *mtlxBuilder) Float(name string, f float64, slot string, t *MtlxTexture, ch int) {
	if t == nil {
		b.Set(name, f)
		return
	}
	b.connect(name, b.mulF(name, b.channel(slot, t, ch), f))
}

// color sets shader input name to c times the sRGB image t, or to c without t.
func (b *mtlxBuilder) Color(name string, c [3]float64, slot string, t *MtlxTexture) {
	if t == nil {
		b.Set(name, c[:]...)
		return
	}
	b.connect(name, b.mulC(name, b.ColorRGB(slot, t), c))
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

var MtlxModels = map[string]mtlxModel{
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
func MtlxShaderDef(shader string) string { return MtlxModels[MtlxShader(shader)].def }

func MtlxShader(shader string) string {
	if shader == "" {
		return MtlxOpenPBR
	}
	return shader
}

// buildMtlx maps m onto the surface shader of model md.
func BuildMtlx(m *MtlxMaterial, md mtlxModel) MtlxGraph {
	b := &mtlxBuilder{used: map[string]bool{}, cache: map[string]string{}, sh: map[string]MtlxIn{}}
	cut := m.AlphaMode != "" && m.AlphaMode != "opaque"

	// Base colour and alpha.
	baseRGB, alpha := "", ""
	switch {
	case m.BaseColorTex != nil:
		img := b.image("base", m.BaseColorTex, "color4", true)
		baseRGB = b.mulC("base_color", b.Add("base_rgb", "ND_convert_color4_color3", MtlxLink("in", img)), m.BaseColor)
		if cut {
			alpha = b.mulF("alpha", b.Add("base_alpha", "ND_extract_color4", MtlxLink("in", img), mtlxNum("index", 3)), m.Alpha)
		}
	case m.VertexColor:
		baseRGB = b.Add("vertex_color", "ND_geompropvalue_color3", mtlxStr("geomprop", "displayColor"))
		if cut {
			alpha = b.Add("vertex_opacity", "ND_geompropvalue_float", mtlxStr("geomprop", "displayOpacity"))
		}
	}
	setBase := func(name string) {
		if baseRGB != "" {
			b.connect(name, baseRGB)
		} else {
			b.Set(name, m.BaseColor[:]...)
		}
	}

	if m.Unlit {
		b.Set(md.base, 0)
		b.Set(md.specWeight, 0)
		setBase(md.emitColor)
		b.Set(md.emitAmount, 1)
	} else {
		b.Set(md.base, 1)
		setBase(md.baseColor)
		b.Float(md.metalness, m.Metallic, "metallic_roughness", m.MetallicRoughnessTex, 2)
		if m.MetallicRoughnessTex != nil {
			b.Float(md.roughness, m.Roughness, "metallic_roughness", m.MetallicRoughnessTex, 1)
		} else {
			b.Float(md.roughness, m.Roughness, "roughness", m.RoughnessTex, 0)
		}
		ior := m.IOR
		if ior == 0 {
			ior = 1.5
		}
		b.Set(md.ior, ior)
		if m.Specular {
			b.Float(md.specWeight, m.SpecularWeight, "specular", m.SpecularTex, 3)
			b.Color(md.specColor, m.SpecularColor, "specular_color", m.SpecularColorTex)
		}
		if m.Anisotropy != 0 {
			b.Set(md.aniso, m.Anisotropy)
		}
		if m.NormalTex != nil {
			img := b.image("normal", m.NormalTex, "vector3", false)
			b.connect(md.normal, b.Add("normal_map", "ND_normalmap_float", MtlxLink("in", img), mtlxNum("scale", m.NormalScale)))
		}
		if e := m.Emissive; e != [3]float64{} {
			k := max(1, e[0], e[1], e[2])
			b.Color(md.emitColor, [3]float64{e[0] / k, e[1] / k, e[2] / k}, "emissive", m.EmissiveTex)
			b.Set(md.emitAmount, k)
		}
		if m.Coat > 0 {
			b.Float(md.coatWeight, m.Coat, "coat", m.CoatTex, 0)
			b.Float(md.coatRough, m.CoatRoughness, "coat_roughness", m.CoatRoughnessTex, 1)
			coatIOR := m.CoatIOR
			if coatIOR == 0 {
				coatIOR = 1.5
			}
			b.Set(md.coatIOR, coatIOR)
			if m.CoatNormalTex != nil {
				img := b.image("coat_normal", m.CoatNormalTex, "vector3", false)
				b.connect(md.coatNormal, b.Add("coat_normal_map", "ND_normalmap_float", MtlxLink("in", img), mtlxNum("scale", m.CoatNormalScale)))
			}
		}
		if m.Subsurface > 0 {
			r := m.SubsurfaceRadius
			k := max(r[0], r[1], r[2])
			b.Set(md.subWeight, m.Subsurface)
			b.Set(md.subColor, m.SubsurfaceColor[:]...)
			if k > 0 {
				b.Set(md.subDist, k)
				b.Set(md.subShape, r[0]/k, r[1]/k, r[2]/k)
			}
		}
		if m.SheenColor != [3]float64{} {
			b.Set(md.fuzzWeight, 1)
			b.Color(md.fuzzColor, m.SheenColor, "sheen_color", m.SheenColorTex)
			b.Float(md.fuzzRough, m.SheenRoughness, "sheen_roughness", m.SheenRoughnessTex, 3)
		}
		if m.Transmission > 0 {
			b.Float(md.transWeight, m.Transmission, "transmission", m.TransmissionTex, 0)
			if d := m.AttenuationDistance; m.Thickness > 0 && d > 0 && !math.IsInf(d, 0) {
				b.Set(md.transColor, m.AttenuationColor[:]...)
				b.Set(md.transDepth, d)
			} else {
				setBase(md.transColor)
			}
			if m.Thickness == 0 {
				b.Set(md.thinWalled, 1)
			}
		}
	}

	if cut {
		opacity, constant := alpha, m.Alpha
		if m.AlphaMode == "mask" {
			if opacity != "" {
				opacity = b.Add("opacity_mask", "ND_ifgreatereq_float", MtlxLink("value1", opacity), mtlxNum("value2", m.AlphaCutoff), mtlxNum("in1", 1), mtlxNum("in2", 0))
			} else if constant >= m.AlphaCutoff {
				constant = 1
			} else {
				constant = 0
			}
		}
		switch {
		case opacity == "" && md.opacityColor:
			b.Set(md.opacity, constant, constant, constant)
		case opacity == "":
			b.Set(md.opacity, constant)
		case md.opacityColor:
			b.connect(md.opacity, b.Add("opacity_color", "ND_convert_float_color3", MtlxLink("in", opacity)))
		default:
			b.connect(md.opacity, opacity)
		}
	}

	b.g.Shader.Def = md.def
	for _, p := range MtlxDefs[md.def].ins {
		if in, ok := b.sh[p.name]; ok {
			b.g.Shader.Ins = append(b.g.Shader.Ins, in)
		}
	}
	// Graph outputs follow the shader's input order, so a material reads the same whichever input it sets first.
	slices.SortStableFunc(b.g.Outs, func(x, y MtlxIn) int {
		return slices.IndexFunc(b.g.Shader.Ins, func(in MtlxIn) bool { return in.Name == x.Name }) - slices.IndexFunc(b.g.Shader.Ins, func(in MtlxIn) bool { return in.Name == y.Name })
	})
	return b.g
}

// mtlxValue is in's value as MaterialX writes a value of type typ.
func MtlxValue(typ string, in MtlxIn) string {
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
		parts[i] = scenecore.UsdFloat(float32(v))
	}
	return strings.Join(parts, ", ")
}

// mtlxUSDType is the USD value type of MaterialX type typ, as usdMtlx translates it.
func MtlxUSDType(typ string) string {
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
func MtlxUSDValue(typ string, in MtlxIn) string {
	switch typ {
	case "string":
		return strconv.Quote(in.str)
	case "filename":
		return "@" + in.str + "@"
	case "boolean", "integer":
		return strconv.Itoa(int(in.nums[0]))
	case "float":
		return scenecore.UsdFloat(float32(in.nums[0]))
	}
	return "(" + MtlxValue(typ, in) + ")"
}

func XmlAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// nodeDef is the definition of graph node name.
func (g *MtlxGraph) NodeDef(name string) string {
	for _, n := range g.Nodes {
		if n.Name == name {
			return n.Def
		}
	}
	return ""
}

func MtlxWrap(m gpu.AddressMode) string {
	switch m {
	case gpu.AddressClampToEdge:
		return "clamp"
	case gpu.AddressMirrorRepeat:
		return "mirror"
	}
	return "periodic"
}

// mtlxElem is an element of a parsed MaterialX document.
type MtlxElem struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Kids    []MtlxElem `xml:",any"`
}

func (e *MtlxElem) Attr(name string) (string, bool) {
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

// ValidateMaterialX checks a document the MaterialX writer produced without a MaterialX library: version 1.39; every node names a definition the writer knows whose category and output type it matches; every input is one of that definition's, typed as it declares, and holds either a well-formed value or a connection to a node, or a node graph output, of its type; colour spaces are srgb_texture or lin_rec709 and only on file names; names are valid MaterialX names, unique in their scope and every graph node feeds something.
func ValidateMaterialX(data []byte) error {
	var root MtlxElem
	if err := xml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("materialx: %w", err)
	}
	if root.XMLName.Local != "materialx" {
		return fmt.Errorf("materialx: root element is <%s>", root.XMLName.Local)
	}
	if v, _ := root.Attr("version"); v != "1.39" {
		return fmt.Errorf("materialx: version %q, want 1.39", v)
	}
	type scope struct {
		nodes map[string]*MtlxElem
		outs  map[string]string // node graph output name to type
		used  map[string]bool
	}
	newScope := func() *scope {
		return &scope{nodes: map[string]*MtlxElem{}, outs: map[string]string{}, used: map[string]bool{}}
	}
	doc := newScope()
	graphs := map[string]*scope{}
	collect := func(sc *scope, kids []MtlxElem, where string) error {
		for i := range kids {
			k := &kids[i]
			name, _ := k.Attr("name")
			if name == "" {
				return fmt.Errorf("materialx: %s: <%s> has no name", where, k.XMLName.Local)
			}
			if !mtlxValidName(name) {
				return fmt.Errorf("materialx: %s: %q is not a valid element name", where, name)
			}
			_, node := sc.nodes[name]
			if _, out := sc.outs[name]; node || out {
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
				typ, _ := k.Attr("type")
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
			name, _ := g.Attr("name")
			if err := collect(graphs[name], g.Kids, "node graph "+name); err != nil {
				return err
			}
		}
	}
	checkNode := func(sc *scope, n *MtlxElem, where string) error {
		name, _ := n.Attr("name")
		where += " node " + name
		defName, _ := n.Attr("nodedef")
		def, ok := MtlxDefs[defName]
		if !ok {
			return fmt.Errorf("materialx: %s: unknown nodedef %q", where, defName)
		}
		if typ, _ := n.Attr("type"); def.Node != n.XMLName.Local || def.Out != typ {
			return fmt.Errorf("materialx: %s: <%s type=%q> does not match %s (<%s type=%q>)", where, n.XMLName.Local, typ, defName, def.Node, def.Out)
		}
		seen := map[string]bool{}
		for _, in := range n.Kids {
			iname, _ := in.Attr("name")
			if in.XMLName.Local != "input" {
				return fmt.Errorf("materialx: %s: unexpected <%s>", where, in.XMLName.Local)
			}
			want := MtlxPortType(defName, iname)
			if want == "" {
				return fmt.Errorf("materialx: %s: %s has no input %q", where, defName, iname)
			}
			if seen[iname] {
				return fmt.Errorf("materialx: %s: input %q is set twice", where, iname)
			}
			seen[iname] = true
			if typ, _ := in.Attr("type"); typ != want {
				return fmt.Errorf("materialx: %s: input %s has type %q, want %q", where, iname, typ, want)
			}
			if cs, ok := in.Attr("colorspace"); ok && (want != "filename" || cs != "srgb_texture" && cs != "lin_rec709") {
				return fmt.Errorf("materialx: %s: input %s has colorspace %q", where, iname, cs)
			}
			value, hasValue := in.Attr("value")
			node, hasNode := in.Attr("nodename")
			graph, hasGraph := in.Attr("nodegraph")
			out, _ := in.Attr("output")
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
				if typ, _ := src.Attr("type"); typ != want {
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
		gname, _ := k.Attr("name")
		g := graphs[gname]
		for j := range k.Kids {
			n := &k.Kids[j]
			if n.XMLName.Local != "output" {
				if err := checkNode(g, n, "node graph "+gname); err != nil {
					return err
				}
				continue
			}
			oname, _ := n.Attr("name")
			node, _ := n.Attr("nodename")
			src, ok := g.nodes[node]
			if !ok {
				return fmt.Errorf("materialx: node graph %s: output %s reads missing node %q", gname, oname, node)
			}
			if typ, _ := src.Attr("type"); typ != g.outs[oname] {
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
