package scenevertex

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// RoadNetFormat describes the *.roadnet.yaml file, reflected from the Go types ParseRoadNet decodes, for kiln spec roadnet.
func RoadNetFormat() (*formspec.Format, error) {
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	point := formspec.AnyOf(formspec.Vec(formspec.Num(), 2), formspec.Vec(formspec.Num(), 3)).Labeled("p")
	lanes := "1.." + strconv.Itoa(roadNetMaxLanes) + " per direction"
	names := map[string]string{"RoadNetSpec": "File", "RoadNetDefaults": "Defaults", "RoadNetNode": "Node", "RoadNetEdge": "Edge"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[RoadNetSpec](), formspec.StructOptions{
		Name: func(n string) string { return names[n] },
		Notes: map[string]formspec.Note{
			"RoadNetSpec.nodes":            {Required: true, Doc: "at least one"},
			"RoadNetSpec.edges":            {Required: true, Doc: "at least one"},
			"RoadNetDefaults.lanes":        {Default: strconv.Itoa(DefaultRoadNetLanes), Doc: lanes},
			"RoadNetDefaults.laneWidth":    {Default: num(DefaultRoadNetLaneWidth), Unit: "m"},
			"RoadNetDefaults.filletRadius": {Default: num(DefaultRoadNetFilletRadius), Unit: "m", Doc: "curb return radius at junction corners"},
			"RoadNetDefaults.crosswalks":   {Doc: "zebra across every junction arm"},
			"RoadNetDefaults.stopLines":    {Doc: "across the lanes arriving at every junction"},
			"RoadNetDefaults.uTurns":       {Doc: "in the lane graph, at every node"},
			"RoadNetNode.id":               {Required: true, Doc: "unique"},
			"RoadNetNode.pos":              {Required: true, Type: point, Unit: "m"},
			"RoadNetNode.junction":         {Default: RoadNetJunctionAuto, Enum: []string{RoadNetJunctionAuto, RoadNetJunctionRoundabout}, Doc: "three or more edges make a junction, two a bend, one a dead end"},
			"RoadNetNode.radius":           {Unit: "m", Doc: "roundabout ring's outer radius; default from its widest arm"},
			"RoadNetNode.island":           {Unit: "m", Doc: "roundabout island radius"},
			"RoadNetNode.filletRadius":     {Unit: "m", Doc: "default the defaults'"},
			"RoadNetEdge.id":               {Doc: "unique; default e<N>, N from 1"},
			"RoadNetEdge.from":             {Required: true, Doc: "node id"},
			"RoadNetEdge.to":               {Required: true, Doc: "another node id"},
			"RoadNetEdge.points":           {Type: formspec.List(point), Unit: "m", Doc: "spline control points between from and to"},
			"RoadNetEdge.lanes":            {Doc: lanes + "; default the defaults'"},
			"RoadNetEdge.width":            {Unit: "m", Doc: "carriageway; default lanes x 2 x laneWidth"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "roadnet",
		Title: "kiln roadnet: *.roadnet.yaml, two-way roads between nodes, with the junctions, roundabouts and lane graph between them; build with kiln roadnet <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, p [x, z] or [x, y, z], [t] list. ! required, =default. Metres, +Y up.",
			"kiln roadnet's -lanes, -lane-width, -fillet, -crosswalks, -stop-lines and -u-turns, when given, override defaults.",
		},
		Root:    root,
		Example: roadNetExample,
	}, nil
}

const roadNetExample = `defaults: {lanes: 1, crosswalks: true}
nodes:
  - {id: square, pos: [0, 0]}
  - {id: circus, pos: [80, 0], junction: roundabout}
  - {id: west, pos: [-50, 0]}
  - {id: north, pos: [0, -50]}
edges:
  - {from: square, to: circus, lanes: 2}
  - {from: west, to: square}
  - {from: north, to: square, points: [[5, -25]]}
`
