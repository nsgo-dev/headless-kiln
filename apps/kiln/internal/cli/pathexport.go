package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/pathexport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var pathexportCommand = &command{
	name:    "pathexport",
	args:    "[curve.yaml | waypoints.json | lanes.json | patrol.json | cam.cutscene.yaml | scene.yaml | model]",
	summary: "Export curves, roads, lane graphs, racing lines, patrol routes, camera rails and scene marker chains as Godot Path3D, Unity Splines, Unreal spline and NSGo Game path3d files",
	define:  definePathexport,
}

type pathexportPath struct {
	Name   string  `json:"name"`
	Points int     `json:"points"`
	Closed bool    `json:"closed"`
	Length float64 `json:"length"`
}

type pathexportResult struct {
	result
	Input  string           `json:"input,omitempty"`
	From   string           `json:"from"`
	Name   string           `json:"name"`
	OutDir string           `json:"outDir"`
	Files  []string         `json:"files"`
	Paths  []pathexportPath `json:"paths"`
}

func definePathexport(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		from, engines, outDir, name, points, markers, spline, assetRoot string
		closed, asJSON                                                  bool
		width                                                           float64
	)
	fs.StringVar(&from, "from", "", "source `kind`: "+strings.Join(pathexport.Sources, ", ")+" (default from the file: *.curve.yaml, kiln track -waypoints, kiln roadnet -lane-graph or kiln patrol -o JSON, *.cutscene.yaml, or a scene or model; curve with -points alone)")
	fs.StringVar(&engines, "engine", strings.Join(pathexport.Engines, ","), "comma-separated `engines`: godot (<name>.paths.tscn of Path3D nodes), unity (<name>.paths.unity.json and .cs building Splines package containers), unreal (<name>.paths.unreal.json and .py placing spline actors) or nsgo (<name>.paths.scene.yaml of path3d objects)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` (required)")
	fs.StringVar(&name, "name", "", "output file and single-path `name` (default the input's stem, or path)")
	fs.StringVar(&points, "points", "", "semicolon-separated `x,y,z` control points of a curve, or x,z or x,y,z of a road, instead of a file")
	fs.StringVar(&markers, "markers", "", "with -from scene, the comma-separated node `names` the path runs through in order; a name with * or ? matches nodes, in natural name order")
	fs.StringVar(&spline, "spline", scene.CurveSplineCatmullRom, "with -from scene or camtrack, `catmull-rom` through the points or polyline between them")
	fs.BoolVar(&closed, "closed", false, "close a curve, road, scene or camtrack path into a loop")
	fs.Float64Var(&width, "width", 0, "path width in `metres` at points whose source has none (a road's default is kiln road's)")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return usagef("pathexport takes at most one source file, got %d", len(args))
		}
		if outDir == "" {
			return usagef("pathexport needs -out-dir <dir>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		input := ""
		if len(args) == 1 {
			input = args[0]
		}
		if input == "" && points == "" {
			return usagef("pathexport needs a source file or -points")
		}
		if input != "" && points != "" {
			return usagef("pathexport takes a source file or -points, not both")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return usagef("-width must be >= 0, got %v", width)
		}
		if spline != scene.CurveSplineCatmullRom && spline != scene.CurveSplinePolyline {
			return usagef("-spline must be catmull-rom or polyline, got %q", spline)
		}
		var engineList []string
		for _, e := range splitClipList(engines) {
			if !slices.Contains(pathexport.Engines, e) {
				return usagef("-engine %q: want %s", e, strings.Join(pathexport.Engines, ", "))
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		if len(engineList) == 0 {
			return usagef("-engine names no engine")
		}
		if from == "" {
			var err error
			if from, err = detectPathSource(input); err != nil {
				return err
			}
		}
		if !slices.Contains(pathexport.Sources, from) {
			return usagef("-from %q: want %s", from, strings.Join(pathexport.Sources, ", "))
		}
		if points != "" && from != "curve" && from != "road" {
			return usagef("-points is for -from curve or road")
		}
		if from == "road" && input != "" {
			return usagef("-from road reads -points, as kiln road does")
		}
		if set["closed"] && !slices.Contains([]string{"curve", "road", "scene", "camtrack"}, from) {
			return usagef("-closed is for curve, road, scene and camtrack sources; %s paths say whether they loop", from)
		}
		if set["spline"] && from != "scene" && from != "camtrack" {
			return usagef("-spline is for -from scene or camtrack")
		}
		if (markers != "") != (from == "scene") {
			return usagef("-markers goes with -from scene, which needs it")
		}
		if name == "" {
			name = pathSourceStem(input)
		}

		doc := pathexportResult{
			result: result{Version: jsonVersion, Command: "pathexport", Diagnostics: []diag.Diagnostic{}},
			Input:  input, From: from, Name: name, OutDir: outDir, Files: []string{}, Paths: []pathexportPath{},
		}
		roadWidth := scene.DefaultRoadWidth
		if set["width"] {
			roadWidth = width
		}
		paths, ds, err := readPathSource(from, input, pathSourceOptions{name: name, points: points, markers: markers, closed: closed, linear: spline == scene.CurveSplinePolyline, assetRoot: assetRoot, roadWidth: roadWidth})
		if err != nil {
			return err
		}
		if ds != nil {
			doc.Diagnostics = ds
		}
		if diag.HasErrors(ds) {
			return a.finishReport(asJSON, &doc, &doc.result, nil)
		}
		for i := range paths {
			for k := range paths[i].Points {
				if pt := &paths[i].Points[k]; pt.Width == 0 {
					pt.Width = width
				}
			}
		}
		ps := &pathexport.Set{Name: name, Source: from, Paths: paths}
		if err := ps.Validate(); err != nil {
			return usagef("%v", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for _, e := range engineList {
			files, err := pathexport.Files(ps, e)
			if err != nil {
				return err
			}
			for _, f := range files {
				out := filepath.Join(outDir, f.Name)
				if err := media.WriteFile(out, f.Data); err != nil {
					return err
				}
				doc.Files = append(doc.Files, out)
			}
		}
		for i := range ps.Paths {
			p := &ps.Paths[i]
			doc.Paths = append(doc.Paths, pathexportPath{Name: p.Name, Points: len(p.Points), Closed: p.Closed, Length: math.Round(pathexport.Length(p)*1e3) / 1e3})
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "exported %d %s path(s) for %s -> %s\n", len(doc.Paths), from, strings.Join(engineList, ", "), outDir)
			for _, f := range doc.Files {
				fmt.Fprintf(w, "  %s\n", f)
			}
		})
	}
}

// detectPathSource picks the source kind from a file's name, or for JSON from the keys kiln track, kiln roadnet and kiln patrol write.
func detectPathSource(input string) (string, error) {
	if input == "" {
		return "curve", nil
	}
	low := strings.ToLower(input)
	switch {
	case strings.HasSuffix(low, ".curve.yaml"):
		return "curve", nil
	case strings.HasSuffix(low, ".cutscene.yaml"):
		return "camtrack", nil
	case strings.HasSuffix(low, ".scene.yaml") || isModelFile(input):
		return "scene", nil
	case strings.HasSuffix(low, ".json"):
		data, err := os.ReadFile(input)
		if err != nil {
			return "", err
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(data, &keys); err != nil {
			return "", usagef("%s: %v", input, err)
		}
		switch {
		case keys["lanes"] != nil:
			return "roadnet", nil
		case keys["patrolRoutes"] != nil:
			return "patrol", nil
		case keys["lapLength"] != nil:
			return "track", nil
		}
	}
	return "", usagef("cannot tell what kind of path %s holds; name it with -from %s", input, strings.Join(pathexport.Sources, "|"))
}

// pathSourceStem is a source file's name without its directory and kind suffix, or path for -points.
func pathSourceStem(input string) string {
	if input == "" {
		return "path"
	}
	base := filepath.Base(input)
	for _, suf := range []string{".curve.yaml", ".cutscene.yaml", ".scene.yaml", ".yaml", ".json"} {
		if strings.HasSuffix(strings.ToLower(base), suf) {
			return base[:len(base)-len(suf)]
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

type pathSourceOptions struct {
	name, points, markers, assetRoot string
	closed, linear                   bool
	roadWidth                        float64
}

// readPathSource reads input as the paths of kind from.
func readPathSource(from, input string, o pathSourceOptions) ([]pathexport.Path, []diag.Diagnostic, error) {
	var data []byte
	if input != "" && from != "scene" {
		var err error
		if data, err = os.ReadFile(input); err != nil {
			return nil, nil, err
		}
	}
	decode := func(v any) error {
		if err := json.Unmarshal(data, v); err != nil {
			return usagef("%s: %v", input, err)
		}
		return nil
	}
	switch from {
	case "curve":
		var spec scene.CurveMeshSpec
		if input != "" {
			var err error
			if spec, err = scene.ParseCurveSpec(data); err != nil {
				return nil, nil, usagef("%s: %v", input, err)
			}
		} else {
			pts, err := scene.ParseCurvePointsFlag(o.points)
			if err != nil {
				return nil, nil, usagef("-points: %v", err)
			}
			spec.Points = pts
		}
		spec.Name = o.name
		if o.closed {
			spec.Closed = true
		}
		p, err := pathexport.FromCurve(spec)
		if err != nil {
			return nil, nil, usagef("%v", err)
		}
		return []pathexport.Path{p}, nil, nil
	case "road":
		pts, err := scene.ParseRoadPointsFlag(o.points)
		if err != nil {
			return nil, nil, usagef("-points: %v", err)
		}
		return []pathexport.Path{pathexport.FromRoad(o.name, pts, o.closed, o.roadWidth)}, nil, nil
	case "track":
		var f scene.TrackWaypointsFile
		if err := decode(&f); err != nil {
			return nil, nil, err
		}
		return []pathexport.Path{pathexport.FromTrack(o.name, f)}, nil, nil
	case "roadnet":
		var g scene.RoadLaneGraph
		if err := decode(&g); err != nil {
			return nil, nil, err
		}
		return pathexport.FromLaneGraph(g), nil, nil
	case "patrol":
		var d scene.TacticalAIData
		if err := decode(&d); err != nil {
			return nil, nil, err
		}
		paths, err := pathexport.FromPatrol(d)
		if err != nil {
			return nil, nil, usagef("%s: %v", input, err)
		}
		return paths, nil, nil
	case "camtrack":
		cs, err := cutscene.Parse(data)
		if err != nil {
			return nil, nil, usagef("%s: %v", input, err)
		}
		paths, err := pathexport.FromCutscene(cs, o.closed, o.linear)
		if err != nil {
			return nil, nil, usagef("%s: %v", input, err)
		}
		return paths, nil, nil
	}
	var (
		sc  *scene.Scene
		ds  []diag.Diagnostic
		err error
	)
	if isModelFile(input) {
		sc, ds, _, err = loadModelFile(input, modelVars{})
	} else {
		sc, ds, err = loadProjectScene(input, "", o.assetRoot)
	}
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	ms, err := sceneMarkers(sc, o.markers)
	if err != nil {
		return nil, ds, err
	}
	return []pathexport.Path{pathexport.FromMarkers(o.name, ms, o.closed, o.linear)}, ds, nil
}

// sceneMarkers finds the nodes markers names, in its order, a pattern's matches in natural name order, each with its world position and up and its object's numeric properties.
func sceneMarkers(sc *scene.Scene, markers string) ([]pathexport.Marker, error) {
	byName := map[string][]*scene3d.Node{}
	var names []string
	if sc != nil && sc.World != nil {
		sc.World.Walk(func(n *scene3d.Node) bool {
			if n.Name != "" {
				if byName[n.Name] == nil {
					names = append(names, n.Name)
				}
				byName[n.Name] = append(byName[n.Name], n)
			}
			return true
		})
	}
	var picked []string
	for _, m := range splitClipList(markers) {
		if !strings.ContainsAny(m, "*?[") {
			if byName[m] == nil {
				return nil, usagef("-markers: no node is named %q", m)
			}
			picked = append(picked, m)
			continue
		}
		var match []string
		for _, n := range names {
			if ok, err := path.Match(m, n); err != nil {
				return nil, usagef("-markers %q: %v", m, err)
			} else if ok {
				match = append(match, n)
			}
		}
		if len(match) == 0 {
			return nil, usagef("-markers: no node matches %q", m)
		}
		slices.SortFunc(match, anim.NaturalCompare)
		picked = append(picked, match...)
	}
	ms := make([]pathexport.Marker, 0, len(picked))
	for _, name := range picked {
		if len(byName[name]) > 1 {
			return nil, usagef("-markers: %d nodes are named %q", len(byName[name]), name)
		}
		n := byName[name][0]
		w := n.WorldMatrix()
		m := pathexport.Marker{
			Name: name,
			Pos:  [3]float64{float64(w[12]), float64(w[13]), float64(w[14])},
			Up:   [3]float64{float64(w[4]), float64(w[5]), float64(w[6])},
		}
		if o, ok := n.UserData.(*sceneformat.ObjectDoc); ok && o != nil {
			for k, v := range o.Properties {
				switch v := v.(type) {
				case float64:
					m.Data = setData(m.Data, k, v)
				case int:
					m.Data = setData(m.Data, k, float64(v))
				case bool:
					m.Data = setData(m.Data, k, map[bool]float64{false: 0, true: 1}[v])
				}
			}
		}
		ms = append(ms, m)
	}
	if len(ms) < 2 {
		return nil, usagef("-markers names %d node(s); a path needs at least 2", len(ms))
	}
	return ms, nil
}

func setData(m map[string]float64, k string, v float64) map[string]float64 {
	if m == nil {
		m = map[string]float64{}
	}
	m[k] = v
	return m
}
