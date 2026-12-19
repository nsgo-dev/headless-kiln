package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

var patrolCommand = &command{
	name:    "patrol",
	args:    "<level.glb|.gltf|.obj|.stl|.scene.yaml>",
	summary: "Analyze level tactical AI features (low/high cover, vantage points, choke points, patrol waypoint loops) and export JSON or debug .glb",
	define:  definePatrol,
}

type patrolResult struct {
	result
	Input         string                        `json:"input"`
	Output        string                        `json:"output,omitempty"`
	DebugMesh     string                        `json:"debugMesh,omitempty"`
	CoverPoints   int                           `json:"coverPoints"`
	VantagePoints int                           `json:"vantagePoints"`
	ChokePoints   int                           `json:"chokePoints"`
	Waypoints     int                           `json:"waypoints"`
	PatrolRoutes  int                           `json:"patrolRoutes"`
	Stats         scenelighting.TacticalAIStats `json:"stats"`
	Tactical      *scenelighting.TacticalAIData `json:"tactical,omitempty"`
}

func definePatrol(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath         string
		debugMeshPath   string
		cellSize        float64
		maxSlope        float64
		agentHeight     float64
		maxStep         float64
		waypointSpacing float64
		assetRoot       string
		jsonOut         bool
	)
	fs.StringVar(&outPath, "o", "", "output engine-ready tactical AI manifest JSON `file`")
	fs.StringVar(&debugMeshPath, "debug-mesh", "", "export color-coded 3D tactical debug `.glb` (blue=low-cover, cyan=high-cover, gold=vantage, red=choke, green=patrol)")
	fs.Float64Var(&cellSize, "cell-size", scenelighting.DefaultTacticalCellSize, "walkable floor sampling cell size in `metres`")
	fs.Float64Var(&maxSlope, "max-slope", scenelighting.DefaultTacticalMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scenelighting.DefaultTacticalAgentHeight, "minimum vertical headroom clearance in `metres` (0 disables headroom check)")
	fs.Float64Var(&maxStep, "max-step", scenelighting.DefaultTacticalMaxStep, "maximum vertical step height between adjacent walkable cells in `metres`")
	fs.Float64Var(&waypointSpacing, "waypoint-spacing", scenelighting.DefaultTacticalWaypointSpacing, "target spacing between patrol graph waypoints in `metres`")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize <= 0 {
			return usagef("-cell-size must be positive and finite, got %v", cellSize)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope >= 90 {
			return usagef("-max-slope must be in [0, 90), got %v", maxSlope)
		}
		if math.IsNaN(agentHeight) || math.IsInf(agentHeight, 0) || agentHeight < 0 {
			return usagef("-agent-height must be >= 0, got %v", agentHeight)
		}
		if math.IsNaN(maxStep) || math.IsInf(maxStep, 0) || maxStep < 0 {
			return usagef("-max-step must be >= 0, got %v", maxStep)
		}
		if math.IsNaN(waypointSpacing) || math.IsInf(waypointSpacing, 0) || waypointSpacing <= 0 {
			return usagef("-waypoint-spacing must be positive and finite, got %v", waypointSpacing)
		}
		if debugMeshPath != "" && !strings.EqualFold(filepath.Ext(debugMeshPath), ".glb") {
			return usagef("-debug-mesh expects a .glb output path, got %q", debugMeshPath)
		}

		inPath := args[0]
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			err error
		)
		if isModelFile(inPath) {
			sc, ds, _, err = loadModelFile(inPath, modelVars{})
		} else {
			sc, ds, err = loadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := patrolResult{
			result:    result{Version: jsonVersion, Command: "patrol", Diagnostics: ds},
			Input:     inPath,
			Output:    outPath,
			DebugMesh: debugMeshPath,
		}
		if diag.HasErrors(ds) {
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
		}

		data, err := scenelighting.AnalyzeTacticalAI(sc, scenelighting.TacticalAIOptions{
			CellSize:        cellSize,
			MaxSlopeDeg:     maxSlope,
			AgentHeight:     agentHeight,
			MaxStep:         maxStep,
			WaypointSpacing: waypointSpacing,
		})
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

		rep.CoverPoints = len(data.CoverPoints)
		rep.VantagePoints = len(data.VantagePoints)
		rep.ChokePoints = len(data.ChokePoints)
		rep.Waypoints = len(data.Waypoints)
		rep.PatrolRoutes = len(data.PatrolRoutes)
		rep.Stats = data.Stats
		rep.Tactical = data

		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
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
		})
	}
}
