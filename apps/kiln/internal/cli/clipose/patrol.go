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
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/patrolnsgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

var PatrolCommand = &cliassemble2.Command{
	Name:    "patrol",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Analyze level tactical AI features (low/high cover, vantage points, choke points, patrol waypoint loops) and export JSON, a debug .glb or an NSGo Game scene",
	Define:  definePatrol,
}

type PatrolResult struct {
	clicore.JSONResult
	Input         string                        `json:"input"`
	Output        string                        `json:"output,omitempty"`
	DebugMesh     string                        `json:"debugMesh,omitempty"`
	Scene         string                        `json:"scene,omitempty"`
	NavMesh       string                        `json:"navMesh,omitempty"`
	CoverPoints   int                           `json:"coverPoints"`
	VantagePoints int                           `json:"vantagePoints"`
	ChokePoints   int                           `json:"chokePoints"`
	Waypoints     int                           `json:"waypoints"`
	PatrolRoutes  int                           `json:"patrolRoutes"`
	Stats         scenelighting.TacticalAIStats `json:"stats"`
	Tactical      *scenelighting.TacticalAIData `json:"tactical,omitempty"`
}

func definePatrol(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath         string
		debugMeshPath   string
		cellSize        float64
		maxSlope        float64
		agentHeight     float64
		maxStep         float64
		waypointSpacing float64
		areaMap         clispatial.AreaMap
		assetRoot       string
		engine          string
		jsonOut         bool
	)
	fs.StringVar(&outPath, "o", "", "output engine-ready tactical AI manifest JSON `file`")
	fs.StringVar(&debugMeshPath, "debug-mesh", "", "export color-coded 3D tactical debug `.glb` (blue=low-cover, cyan=high-cover, gold=vantage, red=choke, green=patrol)")
	fs.Float64Var(&cellSize, "cell-size", scenelighting.DefaultTacticalCellSize, "walkable floor sampling cell size in `metres`")
	fs.Float64Var(&maxSlope, "max-slope", scenelighting.DefaultTacticalMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scenelighting.DefaultTacticalAgentHeight, "minimum vertical headroom clearance in `metres` (0 disables headroom check)")
	fs.Float64Var(&maxStep, "max-step", scenelighting.DefaultTacticalMaxStep, "maximum vertical step height between adjacent walkable cells in `metres`")
	fs.Float64Var(&waypointSpacing, "waypoint-spacing", scenelighting.DefaultTacticalWaypointSpacing, "target spacing between patrol graph waypoints in `metres`")
	areaMap.Define(fs)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.StringVar(&engine, "engine", "", "`engine` to write the cover points and patrol loops for: nsgo writes the NSGo Game 3D scene <level>.patrol.scene.yaml beside -o (default out/) with cover_point objects and a path3d loop and a path_agent guard patrolling it per patrol route, and the navigation mesh <level>.patrol.navmesh.yaml its navMesh names")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize <= 0 {
			return clicore.Usagef("-cell-size must be positive and finite, got %v", cellSize)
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
		if math.IsNaN(waypointSpacing) || math.IsInf(waypointSpacing, 0) || waypointSpacing <= 0 {
			return clicore.Usagef("-waypoint-spacing must be positive and finite, got %v", waypointSpacing)
		}
		if debugMeshPath != "" && !strings.EqualFold(filepath.Ext(debugMeshPath), ".glb") {
			return clicore.Usagef("-debug-mesh expects a .glb output path, got %q", debugMeshPath)
		}

		if engine != "" && engine != "nsgo" {
			return clicore.Usagef("-engine must be nsgo, got %q", engine)
		}
		rules, err := areaMap.Rules()
		if err != nil {
			return err
		}

		inPath := args[0]
		var (
			sc *sceneclothedit1.Scene
			ds []diag.Diagnostic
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
		rep := PatrolResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "patrol", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			DebugMesh:  debugMeshPath,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		tactical := scenelighting.TacticalAIOptions{
			CellSize:        cellSize,
			MaxSlopeDeg:     maxSlope,
			AgentHeight:     agentHeight,
			MaxStep:         maxStep,
			WaypointSpacing: waypointSpacing,
		}
		in, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			return err
		}
		kinds, liquids := navarea.Ground(in, rules)
		rep.Diagnostics = append(rep.Diagnostics, clispatial.LiquidDiagnostics(inPath, liquids)...)
		data, err := scenelighting.AnalyzeTacticalAIGround(in.Tris, kinds, tactical)
		if err != nil {
			return err
		}

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(data); err != nil {
				return fmt.Errorf("encode patrol json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if debugMeshPath != "" {
			dbgBytes, err := scenelighting.EncodeTacticalDebugGLB(data)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(debugMeshPath, dbgBytes); err != nil {
				return err
			}
		}

		if engine == "nsgo" {
			stem := filepath.Base(inPath)
			stem = strings.TrimSuffix(stem, filepath.Ext(stem))
			stem = strings.TrimSuffix(stem, ".scene")
			dir := "out"
			if outPath != "" {
				dir = filepath.Dir(outPath)
			}
			sceneBytes, err := patrolnsgo.Encode(patrolnsgo.Scene(stem, data))
			if err != nil {
				return err
			}
			rep.Scene = filepath.Join(dir, stem+".patrol.scene.yaml")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(rep.Scene, sceneBytes); err != nil {
				return err
			}
			navBytes, nds, err := patrolnsgo.NavMesh(stem, in.Tris, kinds, tactical)
			if err != nil {
				return err
			}
			rep.Diagnostics = append(rep.Diagnostics, nds...)
			rep.NavMesh = filepath.Join(dir, patrolnsgo.NavMeshFile(stem))
			if err := mediaexr.WriteFile(rep.NavMesh, navBytes); err != nil {
				return err
			}
		}

		rep.CoverPoints = len(data.CoverPoints)
		rep.VantagePoints = len(data.VantagePoints)
		rep.ChokePoints = len(data.ChokePoints)
		rep.Waypoints = len(data.Waypoints)
		rep.PatrolRoutes = len(data.PatrolRoutes)
		rep.Stats = data.Stats
		rep.Tactical = data

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "patrol: %d walkable cells (%.1f m^2), %d cover (%d low, %d high), %d vantage, %d choke, %d waypoints, %d patrol route(s) (%d closed loop(s))\n",
				data.Stats.WalkableCells, data.Stats.WalkableArea,
				len(data.CoverPoints), data.Stats.LowCoverCount, data.Stats.HighCoverCount,
				len(data.VantagePoints), len(data.ChokePoints),
				len(data.Waypoints), len(data.PatrolRoutes), data.Stats.ClosedLoopCount)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if debugMeshPath != "" {
				fmt.Fprintf(w, "wrote %s\n", debugMeshPath)
			}
			if rep.Scene != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.Scene)
				fmt.Fprintf(w, "wrote %s\n", rep.NavMesh)
			}
		})
	}
}
