package mesho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshobservatoryCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshobservatory",
	Summary: "Generate procedural astronomical observatory landmark GLBs (modern, victorian, radio, arcane, scifi), and classic, modern and steampunk observatory domes with a slit and a telescope",
	Define:  mobsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"classic", "classic"}, {"modern-dome", "modern"}, {"steampunk", "steampunk"}},
	Command: mobdmCommand,
})

type mobsResult struct {
	clikit.Result
	authormeshobservatory.MeshObservatoryReport
}

func mobsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshObservatoryOptions()
	var (
		outPath        string
		preset         string
		radius         float64
		baseHeight     float64
		domeRadius     float64
		slitOpen       float64
		telescopePitch float64
		domeYaw        float64
		segments       int
		seed           int64
		wallColor      string
		domeColor      string
		metalColor     string
		glassColor     string
		accentColor    string
		asJSON         bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "observatory `style`: modern, victorian, radio, arcane, or scifi")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base building `radius` in meters (> 0)")
	fs.Float64Var(&baseHeight, "base-height", defaults.BaseHeight, "base drum or tower `height` in meters (> 0)")
	fs.Float64Var(&domeRadius, "dome-radius", defaults.DomeRadius, "dome, radio dish, or armillary `radius` in meters (> 0)")
	fs.Float64Var(&slitOpen, "slit-open", defaults.SlitOpen, "dome shutter slit opening `fraction` in [0, 1]")
	fs.Float64Var(&telescopePitch, "telescope-pitch", defaults.TelescopePitch, "telescope, dish, or emitter elevation `degrees` in [0, 85]")
	fs.Float64Var(&domeYaw, "dome-yaw", defaults.DomeYaw, "dome or dish azimuth rotation `degrees` in [-360, 360]")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural variation")
	fs.StringVar(&wallColor, "wall-color", "", "wall/drum base `color` override in #RRGGBB hex")
	fs.StringVar(&domeColor, "dome-color", "", "dome shell or dish `color` override in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", "", "telescope, truss, and hardware `color` override in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", "", "lens, window, and sensor core `color` override in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", "", "railing, trim, and holographic accent `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh observatory takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh observatory needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "victorian", "radio", "arcane", "scifi":
		default:
			return clikit.Usagef("-style must be modern, victorian, radio, arcane, or scifi, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(baseHeight) || math.IsInf(baseHeight, 0) || baseHeight <= 0 {
			return clikit.Usagef("-base-height must be finite and > 0, got %v", baseHeight)
		}
		if math.IsNaN(domeRadius) || math.IsInf(domeRadius, 0) || domeRadius <= 0 {
			return clikit.Usagef("-dome-radius must be finite and > 0, got %v", domeRadius)
		}
		if math.IsNaN(slitOpen) || math.IsInf(slitOpen, 0) || slitOpen < 0 || slitOpen > 1 {
			return clikit.Usagef("-slit-open must be in [0, 1], got %v", slitOpen)
		}
		if math.IsNaN(telescopePitch) || math.IsInf(telescopePitch, 0) || telescopePitch < 0 || telescopePitch > 85 {
			return clikit.Usagef("-telescope-pitch must be in [0, 85], got %v", telescopePitch)
		}
		if math.IsNaN(domeYaw) || math.IsInf(domeYaw, 0) || domeYaw < -360 || domeYaw > 360 {
			return clikit.Usagef("-dome-yaw must be in [-360, 360], got %v", domeYaw)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshobservatory.MeshObservatoryOptions{
			Preset:         preset,
			Radius:         radius,
			BaseHeight:     baseHeight,
			DomeRadius:     domeRadius,
			SlitOpen:       slitOpen,
			TelescopePitch: telescopePitch,
			DomeYaw:        domeYaw,
			Segments:       segments,
			Seed:           seed,
			WallColor:      wallColor,
			DomeColor:      domeColor,
			MetalColor:     metalColor,
			GlassColor:     glassColor,
			AccentColor:    accentColor,
		}

		rep, err := authormeshobservatory.WriteMeshObservatoryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mobsResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "meshobservatory"},
			MeshObservatoryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, baseHeight=%.2f, domeRadius=%.2f, slit=%.2f, pitch=%.1f, yaw=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.BaseHeight, rep.DomeRadius, rep.SlitOpen, rep.TelescopePitch, rep.DomeYaw, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
