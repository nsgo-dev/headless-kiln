package meshn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshnavmeshCommand = &clikit.Command{
	Name:    "meshnavmesh",
	Args:    "<input.glb>",
	Summary: "Extract a walkable AI navigation mesh from a level GLB using slope, ceiling clearance, and region-area filters",
	Define:  mnvmDefine,
}

type mnvmResult struct {
	clikit.Result
	authormeshobservatory.MeshNavMeshReport
}

func mnvmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshNavMeshOptions()
	var (
		outPath      string
		maxSlope     float64
		agentHeight  float64
		minArea      float64
		minY         float64
		maxY         float64
		yOffset      float64
		color        string
		materialName string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output NavMesh GLB `file` (required)")
	fs.Float64Var(&maxSlope, "max-slope", defaults.MaxSlope, "maximum walkable surface slope angle from +Y in `degrees` ([0, 89.9])")
	fs.Float64Var(&agentHeight, "agent-height", defaults.AgentHeight, "minimum vertical +Y overhead clearance in `metres` (>= 0, 0 disables ceiling raycast)")
	fs.Float64Var(&minArea, "min-area", defaults.MinArea, "minimum connected walkable region area in `square-metres` (>= 0)")
	fs.Float64Var(&minY, "min-y", 0, "optional minimum world-Y elevation in `metres`")
	fs.Float64Var(&maxY, "max-y", 0, "optional maximum world-Y elevation in `metres`")
	fs.Float64Var(&yOffset, "y-offset", defaults.YOffset, "upward +Y overlay lift in `metres` (>= 0)")
	fs.StringVar(&color, "color", defaults.Color, "NavMesh material `#RRGGBB` hex color")
	fs.StringVar(&materialName, "material", defaults.MaterialName, "NavMesh material `name` inside the exported GLB")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshnavmesh takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshnavmesh needs -o <output.glb>")
		}

		var hasMinY, hasMaxY bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "min-y":
				hasMinY = true
			case "max-y":
				hasMaxY = true
			}
		})

		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope > 89.9 {
			return clikit.Usagef("-max-slope must be finite and in [0, 89.9], got %v", maxSlope)
		}
		if math.IsNaN(agentHeight) || math.IsInf(agentHeight, 0) || agentHeight < 0 {
			return clikit.Usagef("-agent-height must be finite and >= 0, got %v", agentHeight)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return clikit.Usagef("-min-area must be finite and >= 0, got %v", minArea)
		}
		if hasMinY && (math.IsNaN(minY) || math.IsInf(minY, 0)) {
			return clikit.Usagef("-min-y must be finite, got %v", minY)
		}
		if hasMaxY && (math.IsNaN(maxY) || math.IsInf(maxY, 0)) {
			return clikit.Usagef("-max-y must be finite, got %v", maxY)
		}
		if hasMinY && hasMaxY && minY > maxY {
			return clikit.Usagef("-min-y (%v) must be <= -max-y (%v)", minY, maxY)
		}
		if math.IsNaN(yOffset) || math.IsInf(yOffset, 0) || yOffset < 0 {
			return clikit.Usagef("-y-offset must be finite and >= 0, got %v", yOffset)
		}

		opts := authormeshobservatory.MeshNavMeshOptions{
			MaxSlope:     maxSlope,
			AgentHeight:  agentHeight,
			MinArea:      minArea,
			MinY:         minY,
			HasMinY:      hasMinY,
			MaxY:         maxY,
			HasMaxY:      hasMaxY,
			YOffset:      yOffset,
			Color:        color,
			MaterialName: materialName,
		}

		rep, err := authormeshobservatory.BuildMeshNavMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mnvmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshnavmesh"},
			MeshNavMeshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (walkable %d/%d tris, regions=%d, area=%.4g m^2, max-slope=%.4g deg)\n",
				rep.Output, rep.WalkableTriangles, rep.InputTriangles,
				rep.RegionCount, rep.WalkableArea, rep.MaxSlope)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
