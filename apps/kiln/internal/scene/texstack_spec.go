package scene

import (
	"reflect"
	"strings"
	"sync"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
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
	root, objs, err := formspec.FromStruct(reflect.TypeFor[TextureDoc](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "TextureDoc" {
				return "File"
			}
			return strings.TrimPrefix(n, "Texture")
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[TexPair]():   formspec.AnyOf(formspec.Int(), formspec.Vec(formspec.Int(), 2)),
			reflect.TypeFor[TexValues](): formspec.AnyOf(formspec.Num(), formspec.List(formspec.Num())),
			reflect.TypeFor[TexColors](): formspec.AnyOf(formspec.Str(), formspec.List(formspec.Str())),
		},
		Notes: map[string]formspec.Note{
			"TextureDoc.version":      {Required: true, Doc: "1"},
			"TextureDoc.size":         {Default: "512", Doc: "N or [w,h], powers of two 64..4096"},
			"TextureDoc.seed":         {Doc: "added to -seed"},
			"TextureDoc.palette":      {Doc: ".hex file every colour must be from"},
			"TextureDoc.layers":       {Doc: "! unless strips"},
			"TextureDoc.strips":       {Doc: "trim sheet bands, top first, in place of layers"},
			"TextureStrip.name":       {Required: true},
			"TextureStrip.height":     {Required: true, Unit: "px", Doc: "power of two >= 64; heights add up to the sheet's"},
			"TextureStrip.preset":     {Doc: "or texture"},
			"TextureStrip.texture":    {Doc: "*.texture.yaml path"},
			"TextureDoc.color":        {Default: "'#808080'"},
			"TextureDoc.roughness":    {Default: "0.5"},
			"TextureDoc.metallic":     {Default: "0"},
			"TextureDoc.bump":         {Default: "1", Doc: "normal strength"},
			"TextureDoc.occlusion":    {Default: "0", Doc: "AO from cavity"},
			"TextureDoc.tone":         {Doc: "layer shading a -basecolor input"},
			"TextureWear":             {Doc: "Convex edges of a -curvature input."},
			"TextureWear.roughness":   {Default: "0.3"},
			"TextureWear.metallic":    {Doc: "file's"},
			"TextureWear.chip":        {Doc: "recessed chips"},
			"TextureGrime":            {Doc: "Hollows of -ao and -curvature inputs."},
			"TextureLayer":            {Doc: "Its field (0..1 from pattern, then levels smoothstep, pow, steps bands, invert) paints the channels it sets with coverage opacity*mask."},
			"TextureLayer.name":       {Doc: "for of, mask, warp and tone"},
			"TextureLayer.pattern":    {Required: true},
			"TextureLayer.seed":       {Default: "0", Doc: "added to the file's"},
			"TextureLayer.angle":      {Unit: "rad"},
			"TextureLayer.warpAmount": {Default: "1", Doc: "cells"},
			"TextureLayer.levels":     {Type: formspec.Vec(formspec.Num(), 2)},
			"TextureLayer.opacity":    {Default: "1"},
			"TextureLayer.blend":      {Enum: texBlends, Default: "mix", Doc: "color, emissive"},
			"TextureLayer.color":      {Doc: "one paints where the field is high, a list is a ramp"},
			"TextureLayer.height":     {Doc: "adds height*field"},
		},
	})
	if err != nil {
		return nil, err
	}
	layer := objs["TextureLayer"]
	layer.Tag = "pattern"
	layer.Variants = []formspec.Variant{
		{Name: "noise", Params: []formspec.Param{formspec.P("period", "8")}},
		{Name: "fbm", Params: []formspec.Param{formspec.P("period", "8"), formspec.P("octaves", "4")}},
		{Name: "voronoi", Aliases: []string{"cells"}, Params: []formspec.Param{formspec.P("period", "8"), outputs(patVoronoi, "f1")}},
		{Name: "bricks", Params: append(grid("[4,8]", "0.5", "0.05"), outputs(patBricks, "height")), Doc: "gap, bevel of the shorter side"},
		{Name: "tiles", Params: append(grid("4", "0", "0.05"), outputs(patTiles, "height"))},
		{Name: "planks", Params: append(grid("[2,6]", "", "0.03"), outputs(patPlanks, "height")), Doc: "rows staggered at random"},
		{Name: "stripes", Params: []formspec.Param{formspec.P("period", "[8,0]"), {Name: "wave", Default: "sine", Type: formspec.Enum(texWaves...)}, formspec.Param{Name: "width", Default: "0.5", Doc: "square"}}},
		{Name: "gradient", Params: []formspec.Param{formspec.P("period", "4")}, Doc: "radial, 1 at cell centres"},
		{Name: "scratches", Params: []formspec.Param{formspec.P("period", "4"), formspec.P("count", "3"), formspec.P("length", "0.8"), formspec.P("width", "0.02"), formspec.P("angle", "0"), formspec.Param{Name: "jitter", Default: "1", Doc: "half-turns"}}},
		{Name: "weave", Params: []formspec.Param{formspec.P("period", "32"), outputs(patWeave, "height")}},
		{Name: "sum", Params: []formspec.Param{formspec.PReq("of"), formspec.P("weights", "1s"), formspec.P("bias", "0")}, Doc: "bias+weights.of"},
		{Name: "product", Params: []formspec.Param{formspec.PReq("of")}},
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
