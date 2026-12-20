package sceneterrainfoliage

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Format describes the kiln terrain -foliage rules file, reflected from the Go types ParseRules decodes, for kiln spec foliagerules.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[Rules](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Rules" {
				return "File"
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Rules.layers":        {Required: true, Doc: "written in order to the terrain's foliage list"},
			"Layer.name":          {Required: true, Doc: "unique; letters, digits, _ and -"},
			"Layer.mesh":          {Required: true, Doc: "tree:, grass: or rock:<preset>, built beside the terrain; or a model path from the export directory, or box, capsule, cylinder, plane or sphere"},
			"Layer.material":      {Doc: "NSGo Game material path overriding the mesh's"},
			"Layer.density":       {Unit: "/m^2", Doc: "candidates before the density map; excludes spacing"},
			"Layer.spacing":       {Unit: "m", Doc: "density = 1/spacing^2"},
			"Layer.splat":         {Doc: "terrain layers whose summed weight is the density map; names the export lacks are skipped"},
			"Layer.maps":          {Doc: "erosion map conditions flow, wear, deposition or talus >t or <t, multiplying the density map"},
			"Layer.slope":         {Unit: "deg", Doc: "[min, max] terrain slope, max > 0"},
			"Layer.altitude":      {Doc: "[min, max] fractions of the terrain height, max > 0"},
			"Layer.scale":         {Default: "[1, 1]", Doc: "[min, max] or [scale], uniform"},
			"Layer.alignToNormal": {Doc: "up axis from +Y (0) to the terrain normal (1)"},
			"Layer.drawDistance":  {Unit: "m", Doc: "NSGo Game's baseMaxDistance; 0 leaves it to the quality profile"},
			"Layer.seed":          {Doc: "default from -seed and the name"},
			"Layer.budget":        {Doc: "instances before a warning; 0 for none"},
			"Instance.position":   {Required: true, Unit: "m", Doc: "world [x, z]; y is the terrain height"},
			"Instance.yaw":        {Unit: "rad"},
			"Instance.scale":      {Default: "1"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "foliagerules",
		Title: "kiln foliagerules: *.foliagerules.yaml, NSGo Game foliage layers scattered over an exported terrain; write them with kiln terrain -export nsgo -out-dir <dir> -foliage <file>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Metres.",
			"Each layer becomes one foliage.v1 layer of <name>.terrain.yaml with its density map <name>.<layer>.density.png on the heightmap's grid; NSGo Game draws a candidate where a uniform draw falls below the map, then applies slope and height.",
			"The whole export warns above -foliage-budget instances (default " + strconv.Itoa(DefaultBudget) + ").",
		},
		Root:    root,
		Example: rulesExample,
	}, nil
}

const rulesExample = `layers:
  - name: grass
    mesh: grass:tuft
    density: 1.2
    splat: [grass]
    maps: [flow<0.5]
    slope: [0, 35]
    scale: [0.8, 1.3]
    alignToNormal: 0.7
    drawDistance: 45
  - name: pines
    mesh: tree:pine
    spacing: 6
    splat: [grass]
    slope: [0, 30]
    altitude: [0, 0.6]
    drawDistance: 350
    budget: 400
    instances:
      - {position: [4, -2], yaw: 1.2}
`
