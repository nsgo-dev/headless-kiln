package texl

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// TexLayerFormat describes the kiln texlayer spec file, reflected from the Go types ParseTexLayerSpec decodes, for kiln spec texlayer.
func TexLayerFormat() (*formspec.Format, error) {
	itoa := strconv.Itoa
	noises := []string{}
	for _, t := range []mediasprite.TexNoiseType{mediasprite.TexNoisePerlin, mediasprite.TexNoiseFBM, mediasprite.TexNoiseRidged, mediasprite.TexNoiseVoronoiF1, mediasprite.TexNoiseVoronoiEdge, mediasprite.TexNoiseVoronoiColor, mediasprite.TexNoiseMarble, mediasprite.TexNoiseWoodRings} {
		noises = append(noises, string(t))
	}
	blends := []string{}
	for _, b := range []mediasprite.TexBlendMode{mediasprite.TexBlendMix, mediasprite.TexBlendMultiply, mediasprite.TexBlendScreen, mediasprite.TexBlendOverlay, mediasprite.TexBlendSoftLight, mediasprite.TexBlendAdd, mediasprite.TexBlendSubtract, mediasprite.TexBlendDarken, mediasprite.TexBlendLighten} {
		blends = append(blends, string(b))
	}
	noiseScale := itoa(mediasprite.MinTexNoiseScale) + ".." + itoa(mediasprite.MaxTexNoiseScale)
	names := map[string]string{"TexLayerSpec": "File", "TexLayerMaterial": "Surface", "TexBump": "Bump", "TexLayerLayer": "Layer", "TexLayerMask": "Mask", "TexMaskBreakup": "Breakup"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[mediasprite.TexLayerSpec](), formspec.StructOptions{
		Name: func(n string) string { return names[n] },
		Notes: map[string]formspec.Note{
			"TexLayerSpec.version":              {Required: true, Doc: "always " + itoa(mediasprite.TexLayerVersion)},
			"TexLayerSpec.name":                 {Doc: "default the file's stem"},
			"TexLayerSpec.size":                 {Doc: "square pixels " + itoa(mediasprite.TexLayerMinSize) + ".." + itoa(mediasprite.TexLayerMaxSize) + "; default the first map's width, else " + itoa(mediasprite.TexLayerDefaultSize)},
			"TexLayerSpec.layers":               {Doc: "mixed over base bottom to top, at most " + itoa(mediasprite.TexLayerMaxLayers)},
			"TexLayerSpec.alphaMode":            {Default: "opaque", Enum: []string{"opaque", "cutout", "hash", "blend"}},
			"TexLayerSpec.alphaCutoff":          {Doc: "0..1, cutout only"},
			"TexLayerMaterial.color":            {Doc: "#rrggbb; not with colorMap"},
			"TexLayerMaterial.colorMap":         {Doc: "image path beside the file, sRGB with alpha"},
			"TexLayerMaterial.alpha":            {Default: "1", Doc: "0..1, times colorMap's"},
			"TexLayerMaterial.roughness":        {Default: "0.5", Doc: "0..1"},
			"TexLayerMaterial.metallic":         {Doc: "0..1"},
			"TexLayerMaterial.ormMap":           {Doc: "R occlusion, G roughness, B metallic; not with roughnessMap or metallicMap"},
			"TexLayerMaterial.normalStrength":   {Default: "1", Doc: "0..10"},
			"TexLayerMaterial.directx":          {Doc: "normalMap is DirectX, green down"},
			"TexLayerMaterial.height":           {Default: "0.5", Doc: "0..1; with neither height key a layer keeps the relief below"},
			"TexLayerMaterial.emissive":         {Doc: "#rrggbb; not with emissiveMap"},
			"TexLayerMaterial.emissiveStrength": {Default: "1", Doc: "0..1000"},
			"TexLayerMaterial.tile":             {Default: "1", Doc: "map repeats across the output, up to 64"},
			"TexBump.strength":                  {Default: "1", Doc: "0..1"},
			"TexBump.distance":                  {Default: "1", Doc: "0..100, scales height"},
			"TexLayerLayer.name":                {Doc: "default layer<N>, N from 0"},
			"TexLayerLayer.blend":               {Default: string(mediasprite.TexBlendMix), Enum: blends, Doc: "base colour's Mix Color mode"},
			"TexLayerLayer.opacity":             {Default: "1", Doc: "0..1"},
			"TexLayerLayer.heightBlend":         {Doc: "0..1 transition width of a height-aware mix; 0 mixes plainly"},
			"TexLayerLayer.normal":              {Default: "mix", Enum: []string{"mix", "rnm"}, Doc: "mix replaces the normals below, rnm lays the layer's over them"},
			"TexLayerMask":                      {Doc: "its source, then invert, breakup and ramp in turn."},
			"TexLayerMask.from":                 {Enum: []string{"constant", "file", "curvature", "cavity", "ao", "height", "noise"}, Doc: "curvature, cavity, ao and height read the stack below; default file with file, noise with type, else constant"},
			"TexLayerMask.value":                {Default: "1", Doc: "constant, 0..1"},
			"TexLayerMask.file":                 {Doc: "image path"},
			"TexLayerMask.channel":              {Default: "luma", Enum: []string{"luma", "r", "g", "b", "a"}},
			"TexLayerMask.radius":               {Doc: "texels: curvature and cavity " + itoa(mediasprite.TexCurvatureMinRadius) + ".." + itoa(mediasprite.TexCurvatureMaxRadius) + " (default 1), ao 1..64 (default 12)"},
			"TexLayerMask.strength":             {Default: "1", Doc: "0..16, curvature, cavity and ao"},
			"TexLayerMask.type":                 {Default: string(mediasprite.DefaultTexNoiseType), Enum: noises, Doc: "noise"},
			"TexLayerMask.scale":                {Default: itoa(mediasprite.DefaultTexNoiseScale), Doc: "noise, " + noiseScale},
			"TexLayerMask.ramp":                 {Doc: "[black, white], 0 <= black <= white <= 1"},
			"TexLayerMask.interp":               {Default: "linear", Enum: []string{"linear", "smooth", "constant"}, Doc: "needs ramp"},
			"TexMaskBreakup":                    {Doc: "multiplies the mask by noise."},
			"TexMaskBreakup.type":               {Default: string(mediasprite.DefaultTexNoiseType), Enum: noises},
			"TexMaskBreakup.scale":              {Default: itoa(mediasprite.DefaultTexNoiseScale), Doc: noiseScale},
			"TexMaskBreakup.amount":             {Doc: "0..1; 0 leaves the mask whole"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "texlayer",
		Title: "kiln texlayer: *.texlayer.yaml, texture sets mixed under masks as a Blender Mix Shader chain, baked to one glTF set and a *.material.yaml; bake with kiln texlayer <file> -out-dir <dir>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default. Every surface key is a constant or a *Map image path beside the file.",
		},
		Root:    root,
		Example: texLayerExample,
	}, nil
}

const texLayerExample = `version: 1
name: painted-plate
base: {color: '#8a8d90', roughness: 0.4, metallic: 1}
layers:
  - {name: paint, material: {color: '#2f5d3a', roughness: 0.55}, normal: rnm}
  - name: dirt
    material: {color: '#3b2c1e', roughness: 0.95}
    blend: multiply
    mask: {from: noise, type: voronoi-f1, scale: 6, breakup: {scale: 8, amount: 0.5}, ramp: [0.2, 0.6], interp: smooth}
`
