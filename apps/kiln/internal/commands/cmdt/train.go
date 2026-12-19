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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// trainCommand generates procedural game rail rolling stock and mining carts
// with articulated wheel-bogie glTF nodes and coupler sockets.
var TrainCommand = &clikit.Command{
	Name:    "train",
	Summary: "Generate procedural rail rolling stock and mining carts with articulated bogies, wheel axles and coupler sockets",
	Define:  defineTrain,
}

type trainResult struct {
	clikit.Result
	Type        string                           `json:"type"`
	Theme       string                           `json:"theme"`
	Cargo       string                           `json:"cargo"`
	Gauge       float64                          `json:"gauge"`
	WheelRadius float64                          `json:"wheelRadius"`
	AxleCount   int                              `json:"axleCount"`
	Scale       float64                          `json:"scale"`
	Seed        int64                            `json:"seed"`
	File        string                           `json:"file"`
	Bytes       int                              `json:"bytes"`
	NodesCount  int                              `json:"nodeCount"`
	Meshes      int                              `json:"meshes"`
	Materials   []string                         `json:"materials"`
	Vertices    int                              `json:"vertices"`
	Triangles   int                              `json:"triangles"`
	Bounds      scenecore4.Box                   `json:"bounds"`
	HasTangents bool                             `json:"hasTangents"`
	Nodes       []scenewaterbody.TrainNodeInfo   `json:"nodes"`
	Sockets     []scenewaterbody.TrainSocketInfo `json:"sockets"`
}

func defineTrain(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		trainType string
		theme     string
		cargo     string
		gauge     float64
		scale     float64
		seed      int64
		out       string
		asJSON    bool
	)
	fs.StringVar(&trainType, "type", scenewaterbody.DefaultTrainType, "rail vehicle `type`: "+strings.Join(scenewaterbody.TrainTypes(), ", "))
	fs.StringVar(&theme, "theme", scenewaterbody.DefaultTrainTheme, "material `theme`: "+strings.Join(scenewaterbody.TrainThemes(), ", "))
	fs.StringVar(&cargo, "cargo", scenewaterbody.DefaultTrainCargo, "cargo load `mode` for minecart and flatcar: "+strings.Join(scenewaterbody.TrainCargoModes(), ", "))
	fs.Float64Var(&gauge, "gauge", 0, "track gauge in `meters` (0 = auto: 0.6m narrow mining gauge for minecart, 1.435m standard gauge for others)")
	fs.Float64Var(&scale, "scale", scenewaterbody.DefaultTrainScale, "uniform scale `factor` applied to the rail vehicle")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultTrainSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("train takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("train needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := scenewaterbody.TrainSpec{
			Type:  trainType,
			Theme: theme,
			Cargo: cargo,
			Gauge: gauge,
			Scale: scale,
			Seed:  seed,
		}
		builtScene, stats, err := scenewaterbody.BuildTrain(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scenewaterbody.ExportTrainGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := trainResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "train",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Theme:       stats.Theme,
			Cargo:       stats.Cargo,
			Gauge:       stats.Gauge,
			WheelRadius: stats.WheelRadius,
			AxleCount:   stats.AxleCount,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			NodesCount:  report.Nodes,
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasTangents: stats.HasTangents,
			Nodes:       stats.Nodes,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated train %s [%s] (gauge %.3fm, cargo %s, scale %.2f, seed %d, %d axles, %d tris, %d sockets) -> %s (%d bytes)\n",
				stats.Type, stats.Theme, stats.Gauge, stats.Cargo, stats.Scale, stats.Seed, stats.AxleCount, stats.Triangles, len(stats.Sockets), out, len(glbBytes))
		})
	}
}
