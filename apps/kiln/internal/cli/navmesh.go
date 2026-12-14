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
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var navmeshCommand = &command{
	name:    "navmesh",
	args:    "<level.glb|.gltf|.obj|.stl|.scene.yaml>",
	summary: "Extract a walkable navigation mesh (slope, headroom, connected regions, convex polygons) and export its pathfinding graph or overlay .glb",
	define:  defineNavmesh,
}

type navmeshResult struct {
	result
	Input     string             `json:"input"`
	Output    string             `json:"output,omitempty"`
	GLB       string             `json:"glb,omitempty"`
	Polys     int                `json:"polys"`
	Vertices  int                `json:"vertices"`
	Regions   int                `json:"regions"`
	TotalArea float64            `json:"totalArea"`
	Stats     scene.NavMeshStats `json:"stats"`
	NavMesh   *scene.NavMeshData `json:"navmesh,omitempty"`
}

func defineNavmesh(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		glbPath     string
		maxSlope    float64
		agentHeight float64
		maxStep     float64
		minArea     float64
		noMerge     bool
		assetRoot   string
		jsonOut     bool
	)
	fs.StringVar(&outPath, "o", "", "output navigation polygon and adjacency graph JSON `file`")
	fs.StringVar(&glbPath, "glb", "", "export a translucent visual walkable NavMesh `.glb` lifted by 0.02 m")
	fs.Float64Var(&maxSlope, "max-slope", scene.DefaultNavMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scene.DefaultNavAgentHeight, "minimum vertical headroom clearance in `metres` (0 disables headroom raycasts)")
	fs.Float64Var(&maxStep, "max-step", scene.DefaultNavMaxStep, "maximum vertical step height between adjacent walkable ledges in `metres`")
	fs.Float64Var(&minArea, "min-area", scene.DefaultNavMinArea, "minimum connected walkable region area in `m2`; smaller islands are pruned")
	fs.BoolVar(&noMerge, "no-merge", false, "keep raw walkable triangles instead of merging coplanar faces into convex polygons")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("expected one level or model path, got %d", len(args))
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
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return usagef("-min-area must be >= 0, got %v", minArea)
		}
		if glbPath != "" && !strings.EqualFold(filepath.Ext(glbPath), ".glb") {
			return usagef("-glb expects a .glb output path, got %q", glbPath)
		}

		inPath := args[0]
		var (
			sc  *scene.Scene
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
		rep := navmeshResult{
			result: result{Version: jsonVersion, Command: "navmesh", Diagnostics: ds},
			Input:  inPath,
			Output: outPath,
			GLB:    glbPath,
		}
		if diag.HasErrors(ds) {
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
		}

		opts := scene.NavMeshOptions{
			MaxSlopeDeg:      maxSlope,
			AgentHeight:      agentHeight,
			MaxStep:          maxStep,
			MinArea:          minArea,
			NoMerge:          noMerge,
			MaxPolyVerts:     scene.DefaultNavMaxPolyVerts,
			MergeMaxAngleDeg: scene.DefaultNavMergeMaxAngleDeg,
		}
		nm, err := scene.BuildNavMesh(sc, opts)
		if err != nil {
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
			if err := media.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if glbPath != "" {
			glbBytes, err := scene.EncodeNavMeshGLB(nm, scene.DefaultNavVisualLift)
			if err != nil {
				return err
			}
			if err := media.WriteFile(glbPath, glbBytes); err != nil {
				return err
			}
		}

		rep.Polys = len(nm.Polys)
		rep.Vertices = len(nm.Vertices)
		rep.Regions = len(nm.Regions)
		rep.TotalArea = nm.TotalArea
		rep.Stats = nm.Stats
		rep.NavMesh = nm

		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
			fmt.Fprintf(w, "navmesh: %d polys, %d vertices, %d regions, %.2f m^2 walkable (%d step links, %d pruned islands)\n",
				len(nm.Polys), len(nm.Vertices), len(nm.Regions), nm.TotalArea, nm.Stats.StepConnections, nm.Stats.PrunedIslands)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if glbPath != "" {
				fmt.Fprintf(w, "wrote %s\n", glbPath)
			}
		})
	}
}
