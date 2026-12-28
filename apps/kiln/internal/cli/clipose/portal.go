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

var PortalCommand = &cliassemble2.Command{
	Name:    "portal",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Split an indoor level into rooms and doorway portals with a visibility (PVS) matrix, and optionally one occlusion proxy mesh of the level; for an occluder per large object use kiln occluder",
	Define:  definePortal,
}

type PortalResult struct {
	clicore.JSONResult
	Input         string                      `json:"input"`
	Output        string                      `json:"output,omitempty"`
	Occluder      string                      `json:"occluder,omitempty"`
	DebugMesh     string                      `json:"debugMesh,omitempty"`
	Rooms         int                         `json:"rooms"`
	Portals       int                         `json:"portals"`
	OccluderStats scenelighting.OccluderStats `json:"occluderStats"`
	Graph         *scenelighting.PortalGraph  `json:"graph,omitempty"`
}

func definePortal(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath        string
		occluderPath   string
		debugMeshPath  string
		cellSize       float64
		shrink         float64
		minPortalWidth float64
		maxPortalWidth float64
		assetRoot      string
		jsonOut        bool
	)
	fs.StringVar(&outPath, "o", "", "output room zones, doorway portals and PVS matrix JSON `file`")
	fs.StringVar(&occluderPath, "occluder", "", "export greedy-meshed conservative occluder proxy .glb `file`")
	fs.StringVar(&debugMeshPath, "debug-mesh", "", "export translucent color-coded room AABBs and glowing portal quads .glb `file`")
	fs.Float64Var(&cellSize, "cell-size", scenelighting.DefaultPortalCellSize, "voxelization cell edge size in `metres`")
	fs.Float64Var(&shrink, "shrink", scenelighting.DefaultPortalShrink, "conservative inward erosion margin for the occluder proxy in `metres`")
	fs.Float64Var(&minPortalWidth, "min-portal-width", scenelighting.DefaultPortalMinWidth, "minimum doorway/portal opening width in `metres`")
	fs.Float64Var(&maxPortalWidth, "max-portal-width", scenelighting.DefaultPortalMaxWidth, "maximum doorway/portal opening width in `metres`")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize <= 0 {
			return clicore.Usagef("-cell-size must be positive and finite, got %v", cellSize)
		}
		if math.IsNaN(shrink) || math.IsInf(shrink, 0) || shrink < 0 {
			return clicore.Usagef("-shrink must be >= 0 and finite, got %v", shrink)
		}
		if math.IsNaN(minPortalWidth) || math.IsInf(minPortalWidth, 0) || minPortalWidth <= 0 {
			return clicore.Usagef("-min-portal-width must be positive and finite, got %v", minPortalWidth)
		}
		if math.IsNaN(maxPortalWidth) || math.IsInf(maxPortalWidth, 0) || maxPortalWidth < minPortalWidth {
			return clicore.Usagef("-max-portal-width (%v) must be >= -min-portal-width (%v)", maxPortalWidth, minPortalWidth)
		}
		if occluderPath != "" && !strings.EqualFold(filepath.Ext(occluderPath), ".glb") {
			return clicore.Usagef("-occluder expects a .glb output path, got %q", occluderPath)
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
		rep := PortalResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "portal", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			Occluder:   occluderPath,
			DebugMesh:  debugMeshPath,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		pg, err := scenelighting.BuildPortalGraph(sc, scenelighting.PortalOptions{
			CellSize:       cellSize,
			Shrink:         shrink,
			MinPortalWidth: minPortalWidth,
			MaxPortalWidth: maxPortalWidth,
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(pg); err != nil {
				return fmt.Errorf("encode portal json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if occluderPath != "" {
			occBytes, err := scenelighting.EncodeOccluderGLB(pg)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(occluderPath, occBytes); err != nil {
				return err
			}
		}

		if debugMeshPath != "" {
			dbgBytes, err := scenelighting.EncodePortalDebugGLB(pg)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(debugMeshPath, dbgBytes); err != nil {
				return err
			}
		}

		rep.Rooms = len(pg.Rooms)
		rep.Portals = len(pg.Portals)
		rep.OccluderStats = pg.OccluderStats
		rep.Graph = pg

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "portal: %d room(s), %d portal(s), occluder %d -> %d tris (%.1f%% reduction, %d quads)\n",
				len(pg.Rooms), len(pg.Portals),
				pg.OccluderStats.InputTriangles, pg.OccluderStats.OccluderTriangles,
				pg.OccluderStats.TriangleReduction*100.0, pg.OccluderStats.OccluderQuads)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if occluderPath != "" {
				fmt.Fprintf(w, "wrote %s\n", occluderPath)
			}
			if debugMeshPath != "" {
				fmt.Fprintf(w, "wrote %s\n", debugMeshPath)
			}
		})
	}
}
