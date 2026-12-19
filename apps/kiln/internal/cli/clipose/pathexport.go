package clipose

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

	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/pathexport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

var PathexportCommand = &cliassemble2.Command{
	Name:    "pathexport",
	Args:    "[curve.yaml | waypoints.json | lanes.json | patrol.json | cam.cutscene.yaml | scene.yaml | model]",
	Summary: "Export curves, roads, lane graphs, racing lines, patrol routes, camera rails and scene marker chains as Godot Path3D, Unity Splines, Unreal spline and NSGo Game path3d files",
	Define:  definePathexport,
}

type pathexportPath struct {
	Name   string  `json:"name"`
	Points int     `json:"points"`
	Closed bool    `json:"closed"`
	Length float64 `json:"length"`
}

type PathexportResult struct {
	clicore.JSONResult
	Input  string           `json:"input,omitempty"`
	From   string           `json:"from"`
	Name   string           `json:"name"`
	OutDir string           `json:"outDir"`
	Files  []string         `json:"files"`
	Paths  []pathexportPath `json:"paths"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func definePathexport(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		from, engines, outDir, name, points, markers, spline, assetRoot string
		closed, asJSON                                                  bool
		width                                                           float64
		unity                                                           clikit.UnityPackage
	)
	fs.StringVar(&from, "from", "", "source `kind`: "+strings.Join(pathexport.Sources, ", ")+" (default from the file: *.curve.yaml, kiln track -waypoints, kiln roadnet -lane-graph or kiln patrol -o JSON, *.cutscene.yaml, or a scene or model; curve with -points alone)")
	fs.StringVar(&engines, "engine", strings.Join(pathexport.Engines, ","), "comma-separated `engines`: godot (<name>.paths.tscn of Path3D nodes), unity (<name>.paths.unity.json and .cs building Splines package containers), unreal (<name>.paths.unreal.json and .py placing spline actors) or nsgo (<name>.paths.scene.yaml of path3d objects)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` (required)")
	fs.StringVar(&name, "name", "", "output file and single-path `name` (default the input's stem, or path)")
	fs.StringVar(&points, "points", "", "semicolon-separated `x,y,z` control points of a curve, or x,z or x,y,z of a road, instead of a file")
	fs.StringVar(&markers, "markers", "", "with -from scene, the comma-separated node `names` the path runs through in order; a name with * or ? matches nodes, in natural name order")
	fs.StringVar(&spline, "spline", scenescatter.CurveSplineCatmullRom, "with -from scene or camtrack, the `kind`: catmull-rom through the points or polyline between them")
	fs.BoolVar(&closed, "closed", false, "close a curve, road, scene or camtrack path into a loop")
	fs.Float64Var(&width, "width", 0, "path width in `metres` at points whose source has none (a road's default is kiln road's)")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	unity.Define(fs, "-engine unity: also pack the Unity paths and their editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("pathexport takes at most one source file, got %d", len(args))
		}
		if outDir == "" {
			return clicore.Usagef("pathexport needs -out-dir <dir>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		input := ""
		if len(args) == 1 {
			input = args[0]
		}
		if input == "" && points == "" {
			return clicore.Usagef("pathexport needs a source file or -points")
		}
		if input != "" && points != "" {
			return clicore.Usagef("pathexport takes a source file or -points, not both")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clicore.Usagef("-width must be >= 0, got %v", width)
		}
		if spline != scenescatter.CurveSplineCatmullRom && spline != scenescatter.CurveSplinePolyline {
			return clicore.Usagef("-spline must be catmull-rom or polyline, got %q", spline)
		}
		var engineList []string
		for _, e := range clicore.SplitClipList(engines) {
			if !slices.Contains(pathexport.Engines, e) {
				return clicore.Usagef("-engine %q: want %s", e, strings.Join(pathexport.Engines, ", "))
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		if len(engineList) == 0 {
			return clicore.Usagef("-engine names no engine")
		}
		if from == "" {
			var err error
			if from, err = detectPathSource(input); err != nil {
				return err
			}
		}
		if !slices.Contains(pathexport.Sources, from) {
			return clicore.Usagef("-from %q: want %s", from, strings.Join(pathexport.Sources, ", "))
		}
		if points != "" && from != "curve" && from != "road" {
			return clicore.Usagef("-points is for -from curve or road")
		}
		if from == "road" && input != "" {
			return clicore.Usagef("-from road reads -points, as kiln road does")
		}
		if set["closed"] && !slices.Contains([]string{"curve", "road", "scene", "camtrack"}, from) {
			return clicore.Usagef("-closed is for curve, road, scene and camtrack sources; %s paths say whether they loop", from)
		}
		if set["spline"] && from != "scene" && from != "camtrack" {
			return clicore.Usagef("-spline is for -from scene or camtrack")
		}
		if (markers != "") != (from == "scene") {
			return clicore.Usagef("-markers goes with -from scene, which needs it")
		}
		if name == "" {
			name = pathSourceStem(input)
		}
		if err := unity.Check(slices.Contains(engineList, "unity"), "unity among the -engine names", "Assets/Kiln/"+name); err != nil {
			return err
		}

		doc := PathexportResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "pathexport", Diagnostics: []diag.Diagnostic{}},
			Input:      input, From: from, Name: name, OutDir: outDir, Files: []string{}, Paths: []pathexportPath{},
		}
		roadWidth := scenewaterbody.DefaultRoadWidth
		if set["width"] {
			roadWidth = width
		}
		paths, ds, err := readPathSource(from, input, pathSourceOptions{name: name, points: points, markers: markers, closed: closed, linear: spline == scenescatter.CurveSplinePolyline, assetRoot: assetRoot, roadWidth: roadWidth})
		if err != nil {
			return err
		}
		if ds != nil {
			doc.Diagnostics = ds
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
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
			return clicore.Usagef("%v", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		var unityFiles []string
		for _, e := range engineList {
			files, err := pathexport.Files(ps, e)
			if err != nil {
				return err
			}
			for _, f := range files {
				out := filepath.Join(outDir, f.Name)
				if err := mediaexr.WriteFile(out, f.Data); err != nil {
					return err
				}
				doc.Files = append(doc.Files, out)
				if e == "unity" {
					unityFiles = append(unityFiles, f.Name)
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, unityFiles); err != nil {
				return fmt.Errorf("pathexport: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		for i := range ps.Paths {
			p := &ps.Paths[i]
			doc.Paths = append(doc.Paths, pathexportPath{Name: p.Name, Points: len(p.Points), Closed: p.Closed, Length: math.Round(pathexport.Length(p)*1e3) / 1e3})
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "exported %d %s path(s) for %s -> %s\n", len(doc.Paths), from, strings.Join(engineList, ", "), outDir)
			for _, f := range doc.Files {
				fmt.Fprintf(w, "  %s\n", f)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintf(w, "unitypackage: %s\n", doc.UnityPackage)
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
	case strings.HasSuffix(low, ".scene.yaml") || clispatial.IsModelFile(input):
		return "scene", nil
	case strings.HasSuffix(low, ".json"):
		data, err := os.ReadFile(input)
		if err != nil {
			return "", err
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(data, &keys); err != nil {
			return "", clicore.Usagef("%s: %v", input, err)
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
	return "", clicore.Usagef("cannot tell what kind of path %s holds; name it with -from %s", input, strings.Join(pathexport.Sources, "|"))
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
			return clicore.Usagef("%s: %v", input, err)
		}
		return nil
	}
	switch from {
	case "curve":
		var spec scenescatter.CurveMeshSpec
		if input != "" {
			var err error
			if spec, err = scenescatter.ParseCurveSpec(data); err != nil {
				return nil, nil, clicore.Usagef("%s: %v", input, err)
			}
		} else {
			pts, err := scenescatter.ParseCurvePointsFlag(o.points)
			if err != nil {
				return nil, nil, clicore.Usagef("-points: %v", err)
			}
			spec.Points = pts
		}
		spec.Name = o.name
		if o.closed {
			spec.Closed = true
		}
		p, err := pathexport.FromCurve(spec)
		if err != nil {
			return nil, nil, clicore.Usagef("%v", err)
		}
		return []pathexport.Path{p}, nil, nil
	case "road":
		pts, err := scenewaterbody.ParseRoadPointsFlag(o.points)
		if err != nil {
			return nil, nil, clicore.Usagef("-points: %v", err)
		}
		return []pathexport.Path{pathexport.FromRoad(o.name, pts, o.closed, o.roadWidth)}, nil, nil
	case "track":
		var f scenespline.TrackWaypointsFile
		if err := decode(&f); err != nil {
			return nil, nil, err
		}
		return []pathexport.Path{pathexport.FromTrack(o.name, f)}, nil, nil
	case "roadnet":
		var g scenevertex.RoadLaneGraph
		if err := decode(&g); err != nil {
			return nil, nil, err
		}
		return pathexport.FromLaneGraph(g), nil, nil
	case "patrol":
		var d scenelighting.TacticalAIData
		if err := decode(&d); err != nil {
			return nil, nil, err
		}
		paths, err := pathexport.FromPatrol(d)
		if err != nil {
			return nil, nil, clicore.Usagef("%s: %v", input, err)
		}
		return paths, nil, nil
	case "camtrack":
		cs, err := cutscene.Parse(data)
		if err != nil {
			return nil, nil, clicore.Usagef("%s: %v", input, err)
		}
		paths, err := pathexport.FromCutscene(cs, o.closed, o.linear)
		if err != nil {
			return nil, nil, clicore.Usagef("%s: %v", input, err)
		}
		return paths, nil, nil
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if clispatial.IsModelFile(input) {
		sc, ds, _, err = clispatial.LoadModelFile(input, clicore.ModelVars{})
	} else {
		sc, ds, err = climesh.LoadProjectScene(input, "", o.assetRoot)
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
func sceneMarkers(sc *sceneclothedit1.Scene, markers string) ([]pathexport.Marker, error) {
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
	for _, m := range clicore.SplitClipList(markers) {
		if !strings.ContainsAny(m, "*?[") {
			if byName[m] == nil {
				return nil, clicore.Usagef("-markers: no node is named %q", m)
			}
			picked = append(picked, m)
			continue
		}
		var match []string
		for _, n := range names {
			if ok, err := path.Match(m, n); err != nil {
				return nil, clicore.Usagef("-markers %q: %v", m, err)
			} else if ok {
				match = append(match, n)
			}
		}
		if len(match) == 0 {
			return nil, clicore.Usagef("-markers: no node matches %q", m)
		}
		slices.SortFunc(match, animconstraints.NaturalCompare)
		picked = append(picked, match...)
	}
	ms := make([]pathexport.Marker, 0, len(picked))
	for _, name := range picked {
		if len(byName[name]) > 1 {
			return nil, clicore.Usagef("-markers: %d nodes are named %q", len(byName[name]), name)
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
		return nil, clicore.Usagef("-markers names %d node(s); a path needs at least 2", len(ms))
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
