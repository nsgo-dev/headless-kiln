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

// turretCommand generates procedural articulated game turrets and defense emplacements
// with hierarchical turret_base -> turret_yaw -> turret_pitch -> socket_* glTF nodes.
var TurretCommand = &clikit.Command{
	Name:    "turret",
	Summary: "Generate procedural articulated game turrets and defense emplacements with yaw/pitch/muzzle glTF hierarchy",
	Define:  defineTurret,
}

type turretResult struct {
	clikit.Result
	Type        string                            `json:"type"`
	Theme       string                            `json:"theme"`
	YawDeg      float64                           `json:"yawDeg"`
	PitchDeg    float64                           `json:"pitchDeg"`
	Scale       float64                           `json:"scale"`
	Seed        int64                             `json:"seed"`
	File        string                            `json:"file"`
	Bytes       int                               `json:"bytes"`
	NodesCount  int                               `json:"nodeCount"`
	Meshes      int                               `json:"meshes"`
	Materials   []string                          `json:"materials"`
	Vertices    int                               `json:"vertices"`
	Triangles   int                               `json:"triangles"`
	Bounds      scenecore4.Box                    `json:"bounds"`
	HasTangents bool                              `json:"hasTangents"`
	YawPivot    [3]float64                        `json:"yawPivot"`
	PitchPivot  [3]float64                        `json:"pitchPivot"`
	Nodes       []scenewaterbody.TurretNodeInfo   `json:"nodes"`
	Sockets     []scenewaterbody.TurretSocketInfo `json:"sockets"`
}

func defineTurret(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		turretType string
		theme      string
		yawDeg     float64
		pitchDeg   float64
		scale      float64
		seed       int64
		out        string
		asJSON     bool
	)
	fs.StringVar(&turretType, "type", scenewaterbody.DefaultTurretType, "turret `type`: "+strings.Join(scenewaterbody.TurretTypes(), ", "))
	fs.StringVar(&theme, "theme", scenewaterbody.DefaultTurretTheme, "faction material `theme`: "+strings.Join(scenewaterbody.TurretThemes(), ", "))
	fs.Float64Var(&yawDeg, "yaw", scenewaterbody.DefaultTurretYaw, "preview yaw aiming angle in `degrees` applied to turret_yaw around +Y")
	fs.Float64Var(&pitchDeg, "pitch", scenewaterbody.DefaultTurretPitch, "preview pitch aiming angle in `degrees` applied to turret_pitch (positive pitches upward)")
	fs.Float64Var(&scale, "scale", scenewaterbody.DefaultTurretScale, "uniform scale `factor` applied to the turret")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultTurretSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("turret takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("turret needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := scenewaterbody.TurretSpec{
			Type:     turretType,
			Theme:    theme,
			YawDeg:   yawDeg,
			PitchDeg: pitchDeg,
			Scale:    scale,
			Seed:     seed,
		}
		builtScene, stats, err := scenewaterbody.BuildTurret(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scenewaterbody.ExportTurretGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := turretResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "turret",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Theme:       stats.Theme,
			YawDeg:      stats.YawDeg,
			PitchDeg:    stats.PitchDeg,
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
			YawPivot:    stats.YawPivot,
			PitchPivot:  stats.PitchPivot,
			Nodes:       stats.Nodes,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated turret %s [%s] (yaw %.1f deg, pitch %.1f deg, scale %.2f, seed %d, %d tris, %d sockets) -> %s (%d bytes)\n",
				stats.Type, stats.Theme, stats.YawDeg, stats.PitchDeg, stats.Scale, stats.Seed, stats.Triangles, len(stats.Sockets), out, len(glbBytes))
		})
	}
}
