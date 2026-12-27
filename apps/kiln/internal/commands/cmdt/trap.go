package cmdt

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// trapCommand generates procedural articulated game dungeon traps and interactive mechanisms.
var TrapCommand = &clikit.Command{
	Name:    "trap",
	Summary: "Generate procedural articulated game dungeon traps and interactive mechanisms",
	Define:  defineTrap,
}

type trapResult struct {
	clikit.Result
	Type        string                      `json:"type"`
	Theme       string                      `json:"theme"`
	Armed       float64                     `json:"armed"`
	Scale       float64                     `json:"scale"`
	Seed        int64                       `json:"seed"`
	File        string                      `json:"file"`
	Bytes       int                         `json:"bytes"`
	Meshes      int                         `json:"meshes"`
	Materials   []string                    `json:"materials"`
	Vertices    int                         `json:"vertices"`
	Triangles   int                         `json:"triangles"`
	Bounds      *scenecore4.Box             `json:"bounds"`
	HasTangents bool                        `json:"hasTangents"`
	Nodes       []sceneprop.TrapNodeInfo    `json:"nodes"`
	Mechanism   sceneprop.TrapMechanismInfo `json:"mechanism"`
	Sockets     []string                    `json:"sockets,omitempty"`
}

func defineTrap(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		trapType string
		theme    string
		armed    float64
		scale    float64
		seed     int64
		out      string
		asJSON   bool
	)
	fs.StringVar(&trapType, "type", sceneprop.DefaultTrapType, "trap `type`: spike-trap, pendulum-axe, pressure-plate, portcullis, lever-switch, dart-wall, flame-grate, or spinning-blade; kiln gen mesh darttrap is the full version of dart-wall, kiln gen mesh spikewall of spike-trap, kiln gen mesh pendulumtrap of pendulum-axe and kiln gen mesh portcullis of portcullis")
	fs.StringVar(&theme, "theme", sceneprop.DefaultTrapTheme, "material `theme`: dungeon, temple, scifi, or industrial")
	fs.Float64Var(&armed, "armed", sceneprop.DefaultTrapArmed, "mechanism preview `state` in [0, 1] driving the movable glTF node transform")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultTrapScale, "uniform scale `factor` applied to the trap")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultTrapSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("trap takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("trap needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		armedExplicit := false
		scaleExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "armed":
				armedExplicit = true
			case "scale":
				scaleExplicit = true
			}
		})

		spec := sceneprop.TrapSpec{
			Type:          trapType,
			Theme:         theme,
			Armed:         armed,
			ArmedExplicit: armedExplicit,
			Scale:         scale,
			ScaleExplicit: scaleExplicit,
			Seed:          seed,
		}
		builtScene, stats, err := sceneprop.BuildTrap(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneprop.ExportTrapGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := trapResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "trap",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Theme:       stats.Theme,
			Armed:       stats.Armed,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
			Nodes:       stats.Nodes,
			Mechanism:   stats.Mechanism,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated trap %s (%s, armed %.2f, scale %.2f, seed %d, %d tris, movable %s [%s %.2f%s]) -> %s (%d bytes)\n",
				stats.Type, stats.Theme, stats.Armed, stats.Scale, stats.Seed, stats.Triangles,
				stats.Mechanism.Node, stats.Mechanism.Motion, stats.Mechanism.Current, stats.Mechanism.Units, out, len(glbBytes))
		})
	}
}
