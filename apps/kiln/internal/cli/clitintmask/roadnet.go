package clitintmask

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// roadnetCommand builds a road network with junctions, roundabouts and a lane graph from a node/edge file or from splines snapped together.
var RoadnetCommand = &cliassemble2.Command{
	Name:    "roadnet",
	Args:    "[network.yaml | network.json]",
	Summary: "Generate a road network with T, X and Y junctions, roundabouts, a terrain carve and a lane graph",
	Define:  defineRoadnet,
}

type RoadnetResult struct {
	clicore.JSONResult
	File           string                   `json:"file"`
	Bytes          int                      `json:"bytes"`
	Meshes         int                      `json:"meshes"`
	Materials      int                      `json:"materials"`
	LaneGraph      string                   `json:"laneGraph,omitempty"`
	LaneGraphBytes int                      `json:"laneGraphBytes,omitempty"`
	CarveOut       string                   `json:"carveOut,omitempty"`
	CarveBytes     int                      `json:"carveBytes,omitempty"`
	Stats          scenevertex.RoadNetStats `json:"stats"`
}

func defineRoadnet(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		points         clicore.MultiFlag
		snap           float64
		lanes          int
		laneWidth      float64
		fillet         float64
		crosswalks     bool
		stopLines      bool
		uTurns         bool
		roundabouts    bool
		terrainPath    string
		shoulder       float64
		curbHeight     float64
		lift           float64
		smoothGrade    int
		uvScale        float64
		color          string
		roughness      float64
		carveOut       string
		blendWidth     float64
		includeTerrain bool
		laneGraph      string
		out            string
		asJSON         bool
	)
	fs.Var(&points, "points", "a spline's semicolon-separated x,z or x,y,z control `points`, as kiln road reads them; repeat for each road, and roads are joined where they meet")
	fs.Float64Var(&snap, "snap", scenevertex.DefaultRoadNetSnap, "with -points, join spline ends and crossings closer than `metres`")
	fs.IntVar(&lanes, "lanes", scenevertex.DefaultRoadNetLanes, "lanes per direction `N`, unless the network file or an edge sets them")
	fs.Float64Var(&laneWidth, "lane-width", scenevertex.DefaultRoadNetLaneWidth, "lane width in `metres`")
	fs.Float64Var(&fillet, "fillet", scenevertex.DefaultRoadNetFilletRadius, "curb return radius in `metres` at junction corners and roundabout entries")
	fs.BoolVar(&crosswalks, "crosswalks", false, "paint a zebra crosswalk across every arm of every junction")
	fs.BoolVar(&stopLines, "stop-lines", false, "paint a stop line across the lanes arriving at every junction")
	fs.BoolVar(&uTurns, "u-turns", false, "allow U-turns at every node in the lane graph")
	fs.BoolVar(&roundabouts, "roundabouts", false, "make every junction of three or more roads a roundabout")
	fs.StringVar(&terrainPath, "terrain", "", "optional terrain .glb/.gltf/.obj/.stl mesh `file` the network follows and carves")
	fs.Float64Var(&shoulder, "shoulder", scenewaterbody.DefaultRoadShoulder, "shoulder width per side in `metres` (>= 0)")
	fs.Float64Var(&curbHeight, "curb-height", scenewaterbody.DefaultRoadCurbHeight, "raised curb height in `metres` (>= 0)")
	fs.Float64Var(&lift, "lift", scenewaterbody.DefaultRoadLift, "vertical lift above terrain in `metres`")
	fs.IntVar(&smoothGrade, "smooth-grade", scenewaterbody.DefaultRoadSmoothGrade, "longitudinal elevation smoothing `iterations` (>= 0)")
	fs.Float64Var(&uvScale, "uv-scale", scenewaterbody.DefaultRoadUVScale, "V texture tiling `scale` along arcLength/width (> 0)")
	fs.StringVar(&color, "color", "", "road base sRGB `#rrggbb` color")
	fs.Float64Var(&roughness, "roughness", scenewaterbody.DefaultRoadRoughness, "road material `roughness` in [0,1]")
	fs.StringVar(&carveOut, "carve-out", "", "optional output `.glb` for the terrain carved under the whole network (requires -terrain)")
	fs.Float64Var(&blendWidth, "blend-width", scenewaterbody.DefaultRoadBlendWidth, "carve blend width in `metres` beyond the roads and junctions (>= 0)")
	fs.BoolVar(&includeTerrain, "include-terrain", false, "put the carved terrain into -o with the network (requires -terrain)")
	fs.StringVar(&laneGraph, "lane-graph", "", "optional output `.json` lane graph: lane centre lines per direction and the connections through each junction")
	fs.StringVar(&out, "o", "", "output `.glb` file (required), with the cross-section mask (R centre to edge, G curb and shoulder, A edge fade) in the "+scenevertex.RoadMaskAttribute+" VEC4 attribute instead of COLOR_0")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("roadnet takes at most one network file, got %d", len(args))
		}
		if len(args) == 0 && len(points) == 0 {
			return clicore.Usagef("roadnet needs a network file, or roads given with -points")
		}
		if len(args) == 1 && len(points) > 0 {
			return clicore.Usagef("roadnet takes a network file or -points, not both")
		}
		if out == "" {
			return clicore.Usagef("roadnet needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if carveOut != "" && !strings.EqualFold(filepath.Ext(carveOut), ".glb") {
			return clicore.Usagef("-carve-out must end in .glb, got %q", carveOut)
		}
		if laneGraph != "" && !strings.EqualFold(filepath.Ext(laneGraph), ".json") {
			return clicore.Usagef("-lane-graph must end in .json, got %q", laneGraph)
		}
		if (carveOut != "" || includeTerrain) && terrainPath == "" {
			return clicore.Usagef("-carve-out and -include-terrain require -terrain <terrain.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["snap"] && len(points) == 0 {
			return clicore.Usagef("-snap is for -points")
		}

		var spec *scenevertex.RoadNetSpec
		if len(args) == 1 {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			if spec, err = scenevertex.ParseRoadNet(data, strings.EqualFold(filepath.Ext(args[0]), ".json")); err != nil {
				return clicore.Usagef("%s: %v", args[0], err)
			}
		} else {
			splines := make([][][3]float64, len(points))
			for i, p := range points {
				pts, err := scenewaterbody.ParseRoadPointsFlag(p)
				if err != nil {
					return clicore.Usagef("-points %d: %v", i+1, err)
				}
				splines[i] = pts
			}
			var err error
			if spec, err = scenevertex.RoadNetFromSplines(splines, snap); err != nil {
				return clicore.Usagef("%v", err)
			}
		}

		var terrainScene *sceneclothedit1.Scene
		if terrainPath != "" {
			var err error
			if terrainScene, err = scenespline.LoadDeformMesh(terrainPath); err != nil {
				return err
			}
		}
		opts := scenevertex.RoadNetOptions{
			Name:           strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
			Spec:           spec,
			Roundabouts:    roundabouts,
			Terrain:        terrainScene,
			UVScale:        uvScale,
			Color:          color,
			CarveTerrain:   carveOut != "",
			IncludeTerrain: includeTerrain,
		}
		if set["lanes"] {
			opts.Lanes = lanes
		}
		if set["lane-width"] {
			opts.LaneWidth = laneWidth
		}
		if set["fillet"] {
			opts.FilletRadius = fillet
		}
		if set["crosswalks"] {
			opts.Crosswalks = &crosswalks
		}
		if set["stop-lines"] {
			opts.StopLines = &stopLines
		}
		if set["u-turns"] {
			opts.UTurns = &uTurns
		}
		if set["shoulder"] {
			opts.Shoulder = &shoulder
		}
		if set["curb-height"] {
			opts.CurbHeight = &curbHeight
		}
		if set["lift"] {
			opts.Lift = &lift
		}
		if set["smooth-grade"] {
			opts.SmoothGrade = &smoothGrade
		}
		if set["roughness"] {
			opts.Roughness = &roughness
		}
		if set["blend-width"] {
			opts.BlendWidth = &blendWidth
		}

		res, err := scenevertex.BuildRoadNet(opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}
		carveBytes := 0
		if carveOut != "" && res.CarvedTerrain != nil {
			cb, _, err := sceneexportglb.ExportGLB(res.CarvedTerrain.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(carveOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(carveOut, cb); err != nil {
				return err
			}
			carveBytes = len(cb)
		}
		graphBytes := 0
		if laneGraph != "" {
			raw, err := json.MarshalIndent(res.LaneGraph, "", "  ")
			if err != nil {
				return err
			}
			raw = append(raw, '\n')
			if err := os.MkdirAll(filepath.Dir(laneGraph), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(laneGraph, raw); err != nil {
				return err
			}
			graphBytes = len(raw)
		}

		doc := RoadnetResult{
			JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "roadnet", Diagnostics: []diag.Diagnostic{}},
			File:           out,
			Bytes:          len(glbBytes),
			Meshes:         report.Meshes,
			Materials:      report.Materials,
			LaneGraph:      laneGraph,
			LaneGraphBytes: graphBytes,
			CarveOut:       carveOut,
			CarveBytes:     carveBytes,
			Stats:          res.Stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			st := res.Stats
			fmt.Fprintf(w, "generated road network (%d nodes, %d edges, len %.2f m, %d lanes, %d connections, %d verts, %d tris",
				st.Nodes, st.Edges, st.ArcLength, st.Lanes, st.Connections, st.Vertices, st.Triangles)
			if st.CarvedTerrain {
				fmt.Fprintf(w, ", carved %d terrain verts", st.CarvedVertices)
			}
			fmt.Fprintf(w, ") -> %s (%d bytes)\n", out, len(glbBytes))
			if laneGraph != "" {
				fmt.Fprintf(w, "  lane graph -> %s (%d bytes)\n", laneGraph, graphBytes)
			}
			if carveOut != "" {
				fmt.Fprintf(w, "  carved terrain -> %s (%d bytes)\n", carveOut, carveBytes)
			}
		})
	}
}
