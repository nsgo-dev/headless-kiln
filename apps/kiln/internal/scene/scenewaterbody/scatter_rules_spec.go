package scenewaterbody

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// ScatterRulesFormat describes the `kiln scatter -rules` file, reflected from the Go types ParseScatterRules decodes, for kiln spec scatter.
func ScatterRulesFormat() (*formspec.Format, error) {
	names := map[string]string{"ScatterRules": "File", "ScatterLayerSpec": "Layer", "ScatterZone": "Zone"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[ScatterRules](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"ScatterRules.keepOut":              {Doc: "zones every layer keeps out of; no layer zones"},
			"ScatterRules.layers":               {Required: true, Doc: "placed in order"},
			"ScatterLayerSpec.name":             {Required: true, Doc: "unique; seeds the layer with -seed"},
			"ScatterLayerSpec.assets":           {Doc: "model paths relative to the rules file; needed unless -points-only"},
			"ScatterLayerSpec.weights":          {Doc: "one per asset; default equal"},
			"ScatterLayerSpec.count":            {Doc: "instances; default " + strconv.Itoa(scenescatter.DefaultScatterCount) + " when density is not set"},
			"ScatterLayerSpec.density":          {Unit: "/m^2", Doc: "of the area the zones leave open; excludes count"},
			"ScatterLayerSpec.minDist":          {Unit: "m", Doc: "Poisson-disk spacing within the layer"},
			"ScatterLayerSpec.footprint":        {Unit: "m", Doc: "radius at scale 1 a later layer's layer zone grows each instance by"},
			"ScatterLayerSpec.minSlope":         {Unit: "deg"},
			"ScatterLayerSpec.maxSlope":         {Unit: "deg", Default: "90"},
			"ScatterLayerSpec.minHeight":        {Unit: "m", Doc: "surface Y"},
			"ScatterLayerSpec.maxHeight":        {Unit: "m", Doc: "surface Y"},
			"ScatterLayerSpec.scale":            {Default: "[1, 1]", Doc: "[min, max] or [scale]"},
			"ScatterLayerSpec.yawRandom":        {Default: "true"},
			"ScatterLayerSpec.tiltMax":          {Unit: "deg"},
			"ScatterLayerSpec.normalAlign":      {Doc: "up axis from +Y (0) to the surface normal (1)"},
			"ScatterLayerSpec.sink":             {Unit: "m"},
			"ScatterLayerSpec.densityAttr":      {Doc: "color:<r|g|b|a>, weight:<joint>, texture:<r|g|b|a> or formula:<expression> of kiln meshformula, such as formula:slope < 25"},
			"ScatterLayerSpec.densityTexture":   {Doc: "image for densityAttr texture:<channel>"},
			"ScatterLayerSpec.densityThreshold": {Doc: "drop points whose densityAttr factor is below it, 0..1"},
			"ScatterLayerSpec.keepOut":          {Doc: "zones this layer keeps out of"},
			"ScatterLayerSpec.near":             {Doc: "zones this layer places only inside"},
			"ScatterZone":                       {Doc: "Exactly one of layer, node, spline, mesh, navmesh or polygon."},
			"ScatterZone.distance":              {Unit: "m", Doc: "grows the zone"},
			"ScatterZone.layer":                 {Doc: "an earlier layer's instances"},
			"ScatterZone.node":                  {Doc: "glob on the surface's object names"},
			"ScatterZone.spline":                {Doc: "control points [x, z] or [x, y, z], as kiln road -points"},
			"ScatterZone.closed":                {Doc: "spline loops"},
			"ScatterZone.width":                 {Unit: "m", Doc: "spline width"},
			"ScatterZone.mesh":                  {Doc: "model file whose triangles make the zone"},
			"ScatterZone.navmesh":               {Doc: "kiln navmesh JSON file"},
			"ScatterZone.areas":                 {Doc: "navmesh polygons by area type; unwalkable for its left-out outlines; default every polygon"},
			"ScatterZone.polygon":               {Doc: "outline of [x, z] or [x, y, z] points"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "scatter",
		Title: "kiln scatter: -rules files of ordered prop layers and the zones they keep out of or stay near; place with kiln scatter <surface> -rules <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Metres; zones are measured top-down in XZ.",
			"A zone names only an earlier layer. Each layer's random sequence comes from -seed and its name, so editing a later layer leaves earlier ones in place.",
		},
		Root:    root,
		Example: scatterRulesExample,
	}, nil
}

const scatterRulesExample = `keepOut:
  - {mesh: road.glb, distance: 1.5}
layers:
  - name: trees
    assets: [oak.glb, birch.glb]
    weights: [3, 1]
    density: 0.02
    minDist: 4
    maxSlope: 30
    footprint: 0.6
  - name: rocks
    assets: [rock.glb]
    count: 40
    near:
      - {layer: trees, distance: 4}
`
