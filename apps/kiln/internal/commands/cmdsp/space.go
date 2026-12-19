package cmdsp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// spaceCommand generates procedural sci-fi space stations, orbital props, jump-gates,
// cratered asteroids, and spacecraft interior kits with faction themes and glTF sockets.
var SpaceCommand = &clikit.Command{
	Name:    "space",
	Summary: "Generate procedural sci-fi space stations, orbital props, jump-gates, asteroids and spacecraft interiors",
	Define:  defineSpace,
}

type spaceResult struct {
	clikit.Result
	Type        string                           `json:"type"`
	Faction     string                           `json:"faction"`
	Emissive    float64                          `json:"emissive"`
	Scale       float64                          `json:"scale"`
	Seed        int64                            `json:"seed"`
	File        string                           `json:"file"`
	Bytes       int                              `json:"bytes"`
	NodeCount   int                              `json:"nodeCount"`
	Meshes      int                              `json:"meshes"`
	Materials   []string                         `json:"materials"`
	Vertices    int                              `json:"vertices"`
	Triangles   int                              `json:"triangles"`
	Bounds      scenecore4.Box                   `json:"bounds"`
	HasTangents bool                             `json:"hasTangents"`
	Sockets     []scenewaterbody.SpaceSocketInfo `json:"sockets"`
}

func defineSpace(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		spaceType string
		faction   string
		emissive  float64
		scale     float64
		seed      int64
		out       string
		asJSON    bool
	)
	fs.StringVar(&spaceType, "type", scenewaterbody.DefaultSpaceType, "space asset `type`: "+strings.Join(scenewaterbody.SpaceTypes(), ", "))
	fs.StringVar(&faction, "faction", scenewaterbody.DefaultSpaceFaction, "faction hull `theme`: "+strings.Join(scenewaterbody.SpaceFactions(), ", "))
	fs.Float64Var(&emissive, "emissive", scenewaterbody.DefaultSpaceEmissive, "emissive intensity `multiplier` (0 disables glow and asteroid ore veins)")
	fs.Float64Var(&scale, "scale", scenewaterbody.DefaultSpaceScale, "uniform scale `factor` applied to the asset")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultSpaceSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("space takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("space needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if scale <= 0 {
			return clikit.Usagef("-scale must be positive, got %v", scale)
		}

		emVal := emissive
		spec := scenewaterbody.SpaceSpec{
			Type:     spaceType,
			Faction:  faction,
			Emissive: &emVal,
			Scale:    scale,
			Seed:     seed,
		}
		builtScene, stats, err := scenewaterbody.BuildSpace(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scenewaterbody.ExportSpaceGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := spaceResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "space",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Faction:     stats.Faction,
			Emissive:    stats.Emissive,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			NodeCount:   report.Nodes,
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasTangents: stats.HasTangents,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated space %s [%s] (emissive %.2f, scale %.2f, seed %d, %d tris, %d sockets) -> %s (%d bytes)\n",
				stats.Type, stats.Faction, stats.Emissive, stats.Scale, stats.Seed, stats.Triangles, len(stats.Sockets), out, len(glbBytes))
		})
	}
}
