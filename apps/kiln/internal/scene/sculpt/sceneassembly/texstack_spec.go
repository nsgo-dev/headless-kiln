package sceneassembly

import (
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

var textureFormat = sync.OnceValues(func() (*formspec.Format, error) {
	outputs := func(pat texPattern, def string) formspec.Param {
		return formspec.Param{Name: "output", Default: def, Type: formspec.Enum(texOutputs[pat]...)}
	}
	grid := func(period, offset, gap string) []formspec.Param {
		ps := []formspec.Param{formspec.P("period", period)}
		if offset != "" {
			ps = append(ps, formspec.P("offset", offset))
		}
		return append(ps, formspec.P("gap", gap), formspec.P("bevel", "0.1"), formspec.P("jitter", "0"))
	}
	fractal := func() []formspec.Param {
		return []formspec.Param{formspec.P("period", "8"), formspec.P("octaves", "4"), formspec.P("lacunarity", "2"), formspec.P("gain", "0.5")}
	}
	colorStopObj := &formspec.Object{
		Name: "ColorStop",
		Fields: []formspec.Field{
			formspec.Key("pos", formspec.Num()),
			formspec.Key("color", formspec.Str()).Req(),
		},
	}
	root, objs, err := formspec.FromStruct(reflect.TypeFor[TextureDoc](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "TextureDoc" {
				return "File"
			}
			return strings.TrimPrefix(n, "Texture")
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[scenecore3.TexPair](): formspec.AnyOf(formspec.Int(), formspec.Vec(formspec.Int(), 2)),
			reflect.TypeFor[TexValues]():          formspec.AnyOf(formspec.Num(), formspec.List(formspec.Num())),
			reflect.TypeFor[TexColors]():          formspec.AnyOf(formspec.Str(), formspec.List(formspec.AnyOf(formspec.Str(), formspec.Ref(colorStopObj)))),
		},
		Notes: map[string]formspec.Note{
			"TextureDoc.version":              {Required: true, Doc: "1"},
			"TextureDoc.size":                 {Default: "512", Doc: "N or [w,h], powers of two 64..4096"},
			"TextureDoc.seed":                 {Doc: "added to -seed"},
			"TextureDoc.palette":              {Doc: ".hex file every colour must be from"},
			"TextureDoc.layers":               {Doc: "! unless strips or graph"},
			"TextureDoc.graph":                {Doc: "in place of layers"},
			"TextureGraph":                    {Doc: "Nodes read each other by name in any order; paint steps paint fields as layers do, in order; height names the field the normal map and occlusion derive from."},
			"TextureGraph.nodes":              {Required: true},
			"TextureNode":                     {Doc: "A field, shaped as a layer's is, or a vector."},
			"TextureNode.name":                {Required: true},
			"TextureNode.node":                {Required: true},
			"TextureNode.space":               {Enum: texSpaces},
			"TextureNode.op":                  {Enum: texVOps},
			"TexturePaint":                    {Doc: "A layer's channel keys, painting field."},
			"TexturePaint.field":              {Required: true},
			"TextureDoc.strips":               {Doc: "trim sheet bands, top first, in place of layers"},
			"TextureStrip.name":               {Required: true},
			"TextureStrip.height":             {Required: true, Unit: "px", Doc: "power of two >= 64; heights add up to the sheet's"},
			"TextureStrip.preset":             {Doc: "or texture"},
			"TextureStrip.texture":            {Doc: "*.texture.yaml path"},
			"TextureDoc.color":                {Default: "'#808080'"},
			"TextureDoc.roughness":            {Default: "0.5"},
			"TextureDoc.metallic":             {Default: "0"},
			"TextureDoc.bump":                 {Default: "1", Doc: "normal strength"},
			"TextureDoc.occlusion":            {Default: "0", Doc: "AO from cavity"},
			"TextureDoc.tone":                 {Doc: "layer or node shading a -basecolor input"},
			"TextureWear":                     {Doc: "Convex edges of a -curvature input."},
			"TextureWear.roughness":           {Default: "0.3"},
			"TextureWear.metallic":            {Doc: "file's"},
			"TextureWear.chip":                {Doc: "recessed chips"},
			"TextureGrime":                    {Doc: "Hollows of -ao and -curvature inputs."},
			"TextureLayer":                    {Doc: "Its field (0..1 from pattern, then levels, mapRange, math, pow, steps, invert) paints the channels it sets with coverage opacity*mask; a single value covers opacity*mask*field, so fbm, near 0.5, half fills the mask and solid fills it."},
			"TextureLayer.name":               {Doc: "for of, mask, warp, mathWith and tone"},
			"TextureLayer.pattern":            {Required: true},
			"TextureLayer.seed":               {Default: "0", Doc: "added to the file's"},
			"TextureLayer.angle":              {Unit: "rad"},
			"TextureLayer.warpAmount":         {Default: "1", Doc: "cells"},
			"TextureLayer.levels":             {Type: formspec.Vec(formspec.Num(), 2)},
			"TextureLayer.mapRange":           {Type: formspec.Vec(formspec.Num(), 4), Doc: "[fromMin,fromMax,toMin,toMax]"},
			"TextureLayer.mapClamp":           {Default: "true"},
			"TextureLayer.mapInterp":          {Enum: texMapInterps, Default: "linear"},
			"TextureLayer.math":               {Enum: texMathOps},
			"TextureLayer.mathValue":          {Default: "0.5"},
			"TextureLayer.mathWith":           {Doc: "layer or derived field for binary math"},
			"TextureLayer.opacity":            {Default: "1"},
			"TextureLayer.blend":              {Enum: TexBlends, Default: "mix", Doc: "color, emissive"},
			"TextureLayer.rampInterp":         {Enum: texRampInterps, Default: "linear"},
			"TextureLayer.color":              {Doc: "one paints where high, list is a ramp"},
			"TextureLayer.hsv":                {Type: formspec.Vec(formspec.Num(), 3), Doc: "[hueShift,satMul,valMul]"},
			"TextureLayer.brightnessContrast": {Type: formspec.Vec(formspec.Num(), 2), Doc: "[brightness,contrast]"},
			"TextureLayer.height":             {Doc: "adds height*field"},
		},
	})
	if err != nil {
		return nil, err
	}
	layer := objs["TextureLayer"]
	layer.Tag = "pattern"
	layer.Variants = []formspec.Variant{
		{Name: "noise", Params: []formspec.Param{formspec.P("period", "8")}},
		{Name: "fbm", Params: fractal()},
		{Name: "perlin", Params: fractal()},
		{Name: "musgrave", Params: fractal()},
		{Name: "ridged", Params: fractal()},
		{Name: "hetero_terrain", Params: fractal()},
		{Name: "voronoi", Aliases: []string{"cells"}, Params: []formspec.Param{formspec.P("period", "8"), outputs(PatVoronoi, "f1"), {Name: "metric", Default: "euclidean", Type: formspec.Enum(TexMetrics...)}, formspec.P("smoothness", "0.25")}},
		{Name: "bricks", Params: append(grid("[4,8]", "0.5", "0.05"), outputs(PatBricks, "height")), Doc: "gap, bevel of the shorter side"},
		{Name: "tiles", Params: append(grid("4", "0", "0.05"), outputs(PatTiles, "height"))},
		{Name: "planks", Params: append(grid("[2,6]", "", "0.03"), outputs(PatPlanks, "height")), Doc: "rows staggered at random"},
		{Name: "hexes", Params: append(grid("[7,4]", "", "0.05"), outputs(PatHexes, "height")), Doc: "rows of two staggered hexagons, regular at 1.73 columns a row; gap, bevel of the width"},
		{Name: "stripes", Params: []formspec.Param{formspec.P("period", "[8,0]"), {Name: "wave", Default: "sine", Type: formspec.Enum(texWaves...)}, formspec.Param{Name: "width", Default: "0.5", Doc: "square"}}},
		{Name: "wave", Params: []formspec.Param{formspec.P("period", "8"), outputs(PatWave, "bands"), {Name: "wave", Default: "sine", Type: formspec.Enum("sine", "triangle", "saw")}, formspec.P("distortion", "0"), formspec.P("detail", "2"), formspec.P("angle", "0")}},
		{Name: "checker", Params: []formspec.Param{formspec.P("period", "4"), formspec.P("scale", ""), formspec.P("scaleY", "")}},
		{Name: "gradient", Params: []formspec.Param{formspec.P("period", "4")}, Doc: "radial, 1 at cell centres"},
		{Name: "linear_gradient", Params: []formspec.Param{formspec.P("period", "1"), formspec.P("angle", "0")}},
		{Name: "spherical_gradient", Params: []formspec.Param{formspec.P("period", "1")}},
		{Name: "diagonal_gradient", Params: []formspec.Param{formspec.P("period", "1")}},
		{Name: "scratches", Params: []formspec.Param{formspec.P("period", "4"), formspec.P("count", "3"), formspec.P("length", "0.8"), formspec.P("width", "0.02"), formspec.P("angle", "0"), formspec.Param{Name: "jitter", Default: "1", Doc: "half-turns"}}},
		{Name: "weave", Params: []formspec.Param{formspec.P("period", "32"), outputs(PatWeave, "height")}},
		{Name: "solid", Doc: "1 everywhere: one value fills the layer's mask"},
		{Name: "sum", Params: []formspec.Param{formspec.PReq("of"), formspec.P("weights", "1s"), formspec.P("bias", "0")}, Doc: "bias+weights.of"},
		{Name: "product", Params: []formspec.Param{formspec.PReq("of")}},
	}
	node := objs["TextureNode"]
	node.Tag = "node"
	node.Variants = []formspec.Variant{
		{Name: texPatternNames[0], Aliases: append(slices.Clone(texPatternNames[1:]), "cells"), Doc: "a layer pattern and its keys; vector replaces its UV"},
		{Name: "height", Aliases: []string{"slope", "curvature", "cavity"}, Params: []formspec.Param{formspec.PReq("of")}, Doc: "map of one field over the flat tile"},
		{Name: "uv", Doc: "texture UV"},
		{Name: "position", Aliases: []string{"normal"}, Params: []formspec.Param{formspec.P("space", "object")}},
		{Name: "vector", Params: []formspec.Param{formspec.PReq("value")}},
		{Name: "combine", Params: []formspec.Param{formspec.PReq("of")}, Doc: "three fields"},
		{Name: "separate", Params: []formspec.Param{formspec.PReq("of"), {Name: "output", Default: "x", Type: formspec.Enum(texOutputs[PatSeparate]...)}}},
		{Name: "vmath", Params: []formspec.Param{formspec.PReq("op"), formspec.PReq("of"), formspec.P("factor", "1")}, Doc: "dot, length, distance give a field"},
		{Name: "noise3d", Aliases: []string{"fbm3d", "voronoi3d"}, Params: []formspec.Param{formspec.P("vector", "position"), formspec.P("frequency", "1"), {Name: "output", Default: "f1", Type: formspec.Enum(texOutputs[PatVoronoi3D]...), Doc: "voronoi3d"}}, Doc: "fbm3d takes octaves, lacunarity, gain"},
	}
	return &formspec.Format{
		Name:  "texture",
		Title: "kiln texture: *.texture.yaml, tileable procedural PBR layer stacks; make maps and a material with kiln texture <file> -o dir",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, v2 [n,n], colours '#rrggbb'. ! required, =default, a|b choice.",
			"Layers apply in order. of, mask and warp name earlier layers, or height, slope, curvature and cavity: maps of the height the layers above left. period counts cells per tile; warp shifts by (field-0.5)*warpAmount.",
		},
		Root: root,
		Example: `version: 1
color: '#8a3b2a'
occlusion: 0.6
layers:
  - {name: brick, pattern: bricks, height: 1}
  - {pattern: bricks, output: cell, color: ['#6e2d20', '#a8543a']}
  - {pattern: bricks, output: mask, invert: true, color: '#b8b0a0', roughness: 0.95}
  - {pattern: fbm, period: 16, height: 0.1, color: '#000000', blend: multiply, opacity: 0.3}
`,
	}, nil
})

// TextureFormat returns the description of the *.texture.yaml format, read from the Go types ParseTexture decodes.
func TextureFormat() (*formspec.Format, error) { return textureFormat() }
