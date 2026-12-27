package meshst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mcrypCommand builds the stasis-tube, hypersleep, medtank, specimen-vat and capsule styles of kiln gen mesh stasis, the models kiln gen mesh cryopod made before it was merged into stasis.
var mcrypCommand = &clikit.Command{
	Name:   "meshstasis",
	Define: mcrypDefine,
}

type mcrypResult struct {
	clikit.Result
	authormeshdam.MeshCryopodReport
}

func mcrypDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCryopodOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		height       float64
		length       float64
		lidOpen      float64
		pipeCount    int
		segments     int
		seed         int64
		chassisColor string
		glassColor   string
		fluidColor   string
		accentColor  string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "cryopod `style`: stasis, hypersleep, medtank, specimen, or capsule")
	fs.Float64Var(&radius, "radius", defaults.Radius, "chamber `radius` / half-width in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (> 0)")
	fs.Float64Var(&length, "length", defaults.Length, "horizontal chamber `length` in meters (> 0, used by hypersleep)")
	fs.Float64Var(&lidOpen, "open", defaults.LidOpen, "canopy or hatch opening `factor` in [0, 1]")
	fs.IntVar(&pipeCount, "pipe-count", defaults.PipeCount, "number of coolant hoses, neural cables, or thruster vents (0..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial subdivision `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for bubbles, hoses, and bio-core variation")
	fs.StringVar(&chassisColor, "hull-color", defaults.ChassisColor, "armored alloy shell `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted glass canopy `color` in #RRGGBB hex")
	fs.StringVar(&fluidColor, "fluid-color", defaults.FluidColor, "emissive cryo-fluid and interior glow `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "glow-color", defaults.AccentColor, "warning trim and console accent `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stasis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stasis needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "stasis", "hypersleep", "medtank", "specimen", "capsule":
		default:
			return clikit.Usagef("-style must be stasis, hypersleep, medtank, specimen, or capsule, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(lidOpen) || math.IsInf(lidOpen, 0) || lidOpen < 0 || lidOpen > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", lidOpen)
		}
		if pipeCount < 0 || pipeCount > 12 {
			return clikit.Usagef("-pipe-count must be in [0, 12], got %d", pipeCount)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshdam.MeshCryopodOptions{
			Preset:       preset,
			Radius:       radius,
			Height:       height,
			Length:       length,
			LidOpen:      lidOpen,
			PipeCount:    pipeCount,
			Segments:     segments,
			Seed:         seed,
			ChassisColor: chassisColor,
			GlassColor:   glassColor,
			FluidColor:   fluidColor,
			AccentColor:  accentColor,
		}

		rep, err := authormeshdam.WriteMeshCryopodGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrypResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshstasis"},
			MeshCryopodReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2f, height=%.2f, length=%.2f, lidOpen=%.2f, pipes=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Height, rep.Length, rep.LidOpen, rep.PipeCount, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
