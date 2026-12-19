package clipose

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

var NavlinkCommand = &cliassemble2.Command{
	Name:    "navlink",
	Args:    "<level.glb|.gltf|.obj|.stl|.scene.yaml>",
	Summary: "Extract Recast/Unity/Unreal off-mesh AI traversal links (jump-gap, drop-down, vault, climb-up) and optional debug arc .glb",
	Define:  defineNavlink,
}

type NavlinkResult struct {
	clicore.JSONResult
	Input     string                     `json:"input"`
	Output    string                     `json:"output,omitempty"`
	DebugMesh string                     `json:"debugMesh,omitempty"`
	Links     int                        `json:"links"`
	Stats     scenelighting.NavLinkStats `json:"stats"`
	NavLinks  *scenelighting.NavLinkSet  `json:"navLinks,omitempty"`
}

func defineNavlink(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath       string
		debugMeshPath string
		cellSize      float64
		maxDrop       float64
		maxJumpDist   float64
		maxJumpHeight float64
		maxClimb      float64
		minSpacing    float64
		maxSlope      float64
		agentHeight   float64
		assetRoot     string
		jsonOut       bool
	)
	fs.StringVar(&outPath, "o", "", "output off-mesh navigation link table JSON `file`")
	fs.StringVar(&debugMeshPath, "debug-mesh", "", "export color-coded 3D parabolic arc ribbons and endpoint markers `.glb` `file`")
	fs.Float64Var(&cellSize, "cell-size", scenelighting.DefaultNavLinkCellSize, "walkable surface sampling cell size in `metres`")
	fs.Float64Var(&maxDrop, "max-drop", scenelighting.DefaultNavLinkMaxDrop, "maximum one-way drop-down height in `metres`")
	fs.Float64Var(&maxJumpDist, "max-jump-dist", scenelighting.DefaultNavLinkMaxJumpDist, "maximum horizontal jump-gap distance in `metres`")
	fs.Float64Var(&maxJumpHeight, "max-jump-height", scenelighting.DefaultNavLinkMaxJumpHeight, "maximum vertical elevation delta for a jump-gap in `metres`")
	fs.Float64Var(&maxClimb, "max-climb", scenelighting.DefaultNavLinkMaxClimb, "maximum vertical climb-up / mantle height in `metres`")
	fs.Float64Var(&minSpacing, "min-spacing", scenelighting.DefaultNavLinkMinSpacing, "minimum spacing in `metres` between deduplicated parallel links of the same type")
	fs.Float64Var(&maxSlope, "max-slope", scenelighting.DefaultNavLinkMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scenelighting.DefaultNavLinkAgentHeight, "agent standing headroom clearance in `metres`")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize <= 0 {
			return clicore.Usagef("-cell-size must be positive and finite, got %v", cellSize)
		}
		if math.IsNaN(maxDrop) || math.IsInf(maxDrop, 0) || maxDrop < 0 {
			return clicore.Usagef("-max-drop must be >= 0 and finite, got %v", maxDrop)
		}
		if math.IsNaN(maxJumpDist) || math.IsInf(maxJumpDist, 0) || maxJumpDist < 0 {
			return clicore.Usagef("-max-jump-dist must be >= 0 and finite, got %v", maxJumpDist)
		}
		if math.IsNaN(maxJumpHeight) || math.IsInf(maxJumpHeight, 0) || maxJumpHeight < 0 {
			return clicore.Usagef("-max-jump-height must be >= 0 and finite, got %v", maxJumpHeight)
		}
		if math.IsNaN(maxClimb) || math.IsInf(maxClimb, 0) || maxClimb < 0 {
			return clicore.Usagef("-max-climb must be >= 0 and finite, got %v", maxClimb)
		}
		if math.IsNaN(minSpacing) || math.IsInf(minSpacing, 0) || minSpacing < 0 {
			return clicore.Usagef("-min-spacing must be >= 0 and finite, got %v", minSpacing)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope >= 90 {
			return clicore.Usagef("-max-slope must be in [0, 90), got %v", maxSlope)
		}
		if math.IsNaN(agentHeight) || math.IsInf(agentHeight, 0) || agentHeight < 0 {
			return clicore.Usagef("-agent-height must be >= 0 and finite, got %v", agentHeight)
		}
		if debugMeshPath != "" && !strings.EqualFold(filepath.Ext(debugMeshPath), ".glb") {
			return clicore.Usagef("-debug-mesh expects a .glb output path, got %q", debugMeshPath)
		}

		inPath := args[0]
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
		rep := NavlinkResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "navlink", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			DebugMesh:  debugMeshPath,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		set, err := scenelighting.BuildNavLinks(sc, scenelighting.NavLinkOptions{
			CellSize:      cellSize,
			MaxDrop:       maxDrop,
			MaxJumpDist:   maxJumpDist,
			MaxJumpHeight: maxJumpHeight,
			MaxClimb:      maxClimb,
			MinSpacing:    minSpacing,
			MaxSlopeDeg:   maxSlope,
			AgentHeight:   agentHeight,
			AgentRadius:   scenelighting.DefaultNavLinkAgentRadius,
			MaxStep:       scenelighting.DefaultNavLinkMaxStep,
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(set); err != nil {
				return fmt.Errorf("encode navlink json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if debugMeshPath != "" {
			glbBytes, err := scenelighting.EncodeNavLinksDebugGLB(set)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(debugMeshPath, glbBytes); err != nil {
				return err
			}
		}

		rep.Links = len(set.Links)
		rep.Stats = set.Stats
		rep.NavLinks = set

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "navlink: %d links (%d jump-gap, %d drop-down, %d vault, %d climb-up) from %d walkable cells (%d ledges)\n",
				set.Stats.TotalLinks, set.Stats.JumpGap, set.Stats.DropDown, set.Stats.Vault, set.Stats.ClimbUp,
				set.Stats.WalkableCells, set.Stats.LedgeCells)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if debugMeshPath != "" {
				fmt.Fprintf(w, "wrote %s\n", debugMeshPath)
			}
		})
	}
}
