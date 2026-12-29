package clipose

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenenavmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

var NavmeshCommand = &cliassemble2.Command{
	Name:    "navmesh",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Extract a walkable navigation mesh (slope, headroom, connected regions, convex polygons, area types and costs, agent-radius erosion) and export its pathfinding graph, overlay .glb or Godot, Unity, Unreal and NSGo Game navigation",
	Define:  defineNavmesh,
}

type NavmeshResult struct {
	clicore.JSONResult
	Input     string                    `json:"input"`
	Output    string                    `json:"output,omitempty"`
	GLB       string                    `json:"glb,omitempty"`
	Polys     int                       `json:"polys"`
	Vertices  int                       `json:"vertices"`
	Regions   int                       `json:"regions"`
	TotalArea float64                   `json:"totalArea"`
	Stats     scenescatter.NavMeshStats `json:"stats"`
	// Materials is each material's area, on a mesh built with areas.
	Materials []navarea.Material        `json:"materials,omitempty"`
	Written   []string                  `json:"written,omitempty"`
	NavMesh   *scenescatter.NavMeshData `json:"navmesh,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineNavmesh(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		glbPath     string
		maxSlope    float64
		agentHeight float64
		maxStep     float64
		minArea     float64
		noMerge     bool
		agentRadius float64
		areas       bool
		areaMap     string
		areaCost    string
		engineStr   string
		outDir      string
		assetRoot   string
		jsonOut     bool
		unity       clikit.UnityPackage
		minY, maxY  float64
		glbLift     float64
		glbColor    string
		glbMaterial string
	)
	fs.StringVar(&outPath, "o", "", "output navigation polygon and adjacency graph JSON `file`")
	fs.StringVar(&glbPath, "debug-mesh", "", "export a translucent visual walkable NavMesh `.glb` lifted by -debug-lift")
	fs.Float64Var(&glbLift, "debug-lift", scenescatter.DefaultNavVisualLift, "-debug-mesh: lift the overlay along +Y by `metres` so it does not z-fight the level")
	fs.StringVar(&glbColor, "debug-color", "", "-debug-mesh: draw every polygon in one `#RRGGBB` colour instead of one per region or area")
	fs.StringVar(&glbMaterial, "debug-material", "", "-debug-mesh: draw every polygon in one material of this `name` (default navmesh with -debug-color) instead of one per region or area")
	fs.Float64Var(&minY, "min-y", 0, "leave out walkable triangles whose centre lies below this world height in `metres`, such as to keep one floor")
	fs.Float64Var(&maxY, "max-y", 0, "leave out walkable triangles whose centre lies above this world height in `metres`")
	fs.Float64Var(&maxSlope, "max-slope", scenescatter.DefaultNavMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scenescatter.DefaultNavAgentHeight, "minimum vertical headroom clearance in `metres` (0 disables headroom raycasts)")
	fs.Float64Var(&maxStep, "max-step", scenescatter.DefaultNavMaxStep, "maximum vertical step height between adjacent walkable ledges in `metres`")
	fs.Float64Var(&minArea, "min-area", scenescatter.DefaultNavMinArea, "minimum connected walkable region area in `m2`; smaller islands are pruned")
	fs.BoolVar(&noMerge, "no-merge", false, "keep raw walkable triangles instead of merging coplanar faces into convex polygons")
	fs.Float64Var(&agentRadius, "agent-radius", 0, "erode the walkable area by the agent radius in `metres` away from walls, drops and unwalkable areas (0 keeps the boundary)")
	fs.BoolVar(&areas, "areas", false, "tag each polygon with an area from its material's kiln surfacetype tag, else its name: walk, road (concrete, gravel), rough (sand, snow), hazard (ice), unwalkable (water, lava, magma and acid, with what lies over 0.5 m under water or at all under the others); paths weigh each metre by its area's cost. Without areas every flat surface is floor, liquids too")
	fs.StringVar(&areaMap, "area-map", "", "glob=area `pairs` separated by commas, such as 'Road*=road,Pond*=water,Hedge*=unwalkable', matched against material names ignoring case; they win over surfaces, and a new name adds an area (implies -areas)")
	fs.StringVar(&areaCost, "area-cost", "", "area=cost `pairs` overriding the cost per metre (walk 1, road 0.8, rough 1.5, water 3, hazard 5, new areas 1), such as 'road=0.5,hazard=5' (implies -areas)")
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write navigation for: godot (<stem>.navmesh.tres NavigationMesh, with areas a .tscn of one NavigationRegion3D per area), unity (JSON and an editor script that bakes NavMeshData with the areas), unreal (JSON and a Python script placing NavModifierVolumes with NavArea classes; needs areas) or nsgo (<stem>.navmesh.yaml as navbake3d.Parse reads it, with each polygon's NavArea id, the areas' names and costs and steps as off-mesh links, and a <stem>.navmesh.scene.yaml with only the navMesh line to copy into the level's scene)")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for the -engine files (default: the -o file's directory)")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	unity.Define(fs, "-engine unity: also pack the Unity navigation and its editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o or input name>)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope >= 90 {
			return clicore.Usagef("-max-slope must be in [0, 90), got %v", maxSlope)
		}
		if math.IsNaN(agentHeight) || math.IsInf(agentHeight, 0) || agentHeight < 0 {
			return clicore.Usagef("-agent-height must be >= 0, got %v", agentHeight)
		}
		if math.IsNaN(maxStep) || math.IsInf(maxStep, 0) || maxStep < 0 {
			return clicore.Usagef("-max-step must be >= 0, got %v", maxStep)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return clicore.Usagef("-min-area must be >= 0, got %v", minArea)
		}
		if glbPath != "" && !strings.EqualFold(filepath.Ext(glbPath), ".glb") {
			return clicore.Usagef("-debug-mesh expects a .glb output path, got %q", glbPath)
		}
		if math.IsNaN(agentRadius) || math.IsInf(agentRadius, 0) || agentRadius < 0 {
			return clicore.Usagef("-agent-radius must be >= 0, got %v", agentRadius)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if glbPath == "" && (set["debug-lift"] || set["debug-color"] || set["debug-material"]) {
			return clicore.Usagef("-debug-lift, -debug-color and -debug-material style the -debug-mesh overlay, so they need -debug-mesh")
		}
		if math.IsNaN(glbLift) || math.IsInf(glbLift, 0) || glbLift < 0 {
			return clicore.Usagef("-debug-lift must be >= 0, got %v", glbLift)
		}
		var style *scenenavmesh.NavMeshStyle
		if set["debug-color"] || set["debug-material"] {
			style = &scenenavmesh.NavMeshStyle{Name: strings.TrimSpace(glbMaterial)}
			if set["debug-color"] {
				c, err := sceneproctex.ParseHexColorRGB(glbColor)
				if err != nil {
					return clicore.Usagef("-debug-color: %v", err)
				}
				style.Color = &c
			}
		}
		var bandMin, bandMax *float64
		if set["min-y"] {
			bandMin = &minY
		}
		if set["max-y"] {
			bandMax = &maxY
		}
		for _, y := range []*float64{bandMin, bandMax} {
			if y != nil && (math.IsNaN(*y) || math.IsInf(*y, 0)) {
				return clicore.Usagef("-min-y and -max-y must be finite, got %v", *y)
			}
		}
		if bandMin != nil && bandMax != nil && minY > maxY {
			return clicore.Usagef("-min-y %v must not exceed -max-y %v", minY, maxY)
		}
		var areaOpts navarea.Options
		if areaMap != "" {
			rules, err := navarea.ParseMap(areaMap)
			if err != nil {
				return clicore.Usagef("-area-map: %v", err)
			}
			areaOpts.Map, areas = rules, true
		}
		if areaCost != "" {
			costs, err := navarea.ParseCosts(areaCost)
			if err != nil {
				return clicore.Usagef("-area-cost: %v", err)
			}
			areaOpts.Costs, areas = costs, true
		}
		var engines []string
		for e := range strings.SplitSeq(engineStr, ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e == "" || slices.Contains(engines, e) {
				continue
			}
			if !slices.Contains(navarea.Engines, e) {
				return clicore.Usagef("-engine %q: want %s", e, strings.Join(navarea.Engines, ", "))
			}
			if e == "unreal" && !areas {
				return clicore.Usagef("-engine unreal places area volumes over Unreal's own navmesh: give -areas, -area-map or -area-cost")
			}
			engines = append(engines, e)
		}
		if len(engines) > 0 && outDir == "" {
			if outPath == "" {
				return clicore.Usagef("-engine needs -o or -out-dir")
			}
			outDir = filepath.Dir(outPath)
		}

		inPath := args[0]
		if err := unity.Check(slices.Contains(engines, "unity"), "-engine unity", "Assets/Kiln/"+navmeshStem(inPath, outPath)); err != nil {
			return err
		}
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			err error
		)
		if clispatial.IsModelFile(inPath) {
			sc, ds, _, err = clispatial.LoadModelFile(inPath, clicore.ModelVars{})
		} else {
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := NavmeshResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "navmesh", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			GLB:        glbPath,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		opts := scenescatter.NavMeshOptions{
			MaxSlopeDeg:      maxSlope,
			AgentHeight:      agentHeight,
			MaxStep:          maxStep,
			MinArea:          minArea,
			NoMerge:          noMerge,
			MaxPolyVerts:     scenescatter.DefaultNavMaxPolyVerts,
			MergeMaxAngleDeg: scenescatter.DefaultNavMergeMaxAngleDeg,
			AgentRadius:      agentRadius,
			MinY:             bandMin,
			MaxY:             bandMax,
		}
		var nm *scenescatter.NavMeshData
		if areas {
			in, err := sceneobject.NavMeshInputOf(sc)
			if err != nil {
				return err
			}
			tags, mats, err := navarea.Resolve(in, areaOpts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			rep.Materials = mats
			if nm, err = sceneobject.BuildNavMeshAreas(in.Tris, tags, opts); err != nil {
				return err
			}
		} else if nm, err = sceneobject.BuildNavMesh(sc, opts); err != nil {
			return err
		}

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(nm); err != nil {
				return fmt.Errorf("encode navmesh json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if glbPath != "" {
			var glbBytes []byte
			var err error
			if style != nil {
				glbBytes, err = scenenavmesh.EncodeNavMeshGLBStyled(nm, glbLift, *style)
			} else {
				glbBytes, err = scenenavmesh.EncodeNavMeshGLB(nm, glbLift)
			}
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(glbPath, glbBytes); err != nil {
				return err
			}
		}

		var unityFiles []string
		if len(engines) > 0 {
			stem := navmeshStem(inPath, outPath)
			agent := navarea.Agent{Radius: agentRadius, Height: agentHeight, MaxClimb: maxStep, MaxSlope: maxSlope}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			for _, e := range engines {
				var files []navarea.File
				if e == "nsgo" {
					var nds []diag.Diagnostic
					files, nds, err = navarea.NSGoFiles(nm, agent, stem)
					rep.Diagnostics = append(rep.Diagnostics, nds...)
					rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Info, Code: diag.CodeNavmeshNSGo, Stage: diag.StageExport, File: stem + ".navmesh.scene.yaml", Message: "this scene holds only the navMesh, without the level, a camera or a light, so kiln check and render refuse it", Fix: "copy its navMesh line into the level's own scene"})
				} else {
					files, err = navarea.EngineFiles(nm, agent, stem, e)
				}
				if err != nil {
					return err
				}
				for _, f := range files {
					p := filepath.Join(outDir, f.Name)
					if err := mediaexr.WriteFile(p, f.Data); err != nil {
						return err
					}
					rep.Written = append(rep.Written, p)
					if e == "unity" {
						unityFiles = append(unityFiles, f.Name)
					}
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, unityFiles); err != nil {
				return fmt.Errorf("navmesh: %w", err)
			}
			rep.UnityPackage = unity.File
		}

		rep.Polys = len(nm.Polys)
		rep.Vertices = len(nm.Vertices)
		rep.Regions = len(nm.Regions)
		rep.TotalArea = nm.TotalArea
		rep.Stats = nm.Stats
		rep.NavMesh = nm

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "navmesh: %d polys, %d vertices, %d regions, %.2f m^2 walkable (%d step links, %d pruned islands)\n",
				len(nm.Polys), len(nm.Vertices), len(nm.Regions), nm.TotalArea, nm.Stats.StepConnections, nm.Stats.PrunedIslands)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if nm.AgentRadius > 0 {
				fmt.Fprintf(w, "eroded by a %.2f m agent radius\n", nm.AgentRadius)
			}
			for _, ar := range nm.Areas {
				fmt.Fprintf(w, "area %s: cost %g, %d polys, %.2f m^2\n", ar.Name, ar.Cost, ar.Polys, ar.Area)
			}
			if nm.Stats.HeightExcluded > 0 {
				fmt.Fprintf(w, "height band: %d triangles left out\n", nm.Stats.HeightExcluded)
			}
			if nm.Stats.AreaExcluded > 0 {
				fmt.Fprintf(w, "unwalkable: %d triangles left out\n", nm.Stats.AreaExcluded)
			}
			if glbPath != "" {
				fmt.Fprintf(w, "wrote %s\n", glbPath)
			}
			for _, p := range rep.Written {
				fmt.Fprintf(w, "wrote %s\n", p)
			}
			if rep.UnityPackage != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.UnityPackage)
			}
		})
	}
}

// navmeshStem names the -engine files: -o's file name, else the input's, without its extension.
func navmeshStem(inPath, outPath string) string {
	stem := filepath.Base(inPath)
	if outPath != "" {
		stem = filepath.Base(outPath)
	}
	for _, ext := range []string{".json", ".glb", ".gltf", ".obj", ".stl", ".yaml", ".yml", ".scene"} {
		stem = strings.TrimSuffix(stem, ext)
	}
	return stem
}
