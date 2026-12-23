package meshgl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgliderCommand = &clikit.Command{
	Name:    "meshglider",
	Summary: "Generate procedural sailplane, hang glider, RPG wind paraglider, Da Vinci ornithopter, sci-fi exo-glider, competition sailplane, vintage primary glider, or hang-glider trike GLBs",
	Define:  mgldDefine,
}

type mgldResult struct {
	clikit.Result
	authormeshglobe.MeshGliderReport
}

func mgldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGliderOptions()
	var (
		outPath     string
		preset      string
		wingspan    float64
		length      float64
		dihedral    float64
		sweepAngle  float64
		winglets    bool
		segments    int
		seed        int64
		wingColor   string
		accentColor string
		frameColor  string
		glassColor  string
		glowColor   string
		asJSON      bool
		plane       mgldpFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "glider `preset`: sailplane, hangglider, rpg, davinci, or scifi, or competition, vintage, or trike for the fiberglass competition sailplane, 1930s wooden primary glider and flex-wing hang-glider trike, which take -height and -bank")
	fs.Float64Var(&wingspan, "wingspan", defaults.Wingspan, "overall wingspan in `meters` (0 uses preset default, otherwise 0.5..40.0)")
	fs.Float64Var(&length, "length", defaults.Length, "overall length in `meters` (0 uses preset default, otherwise 0.3..25.0)")
	fs.Float64Var(&dihedral, "dihedral", defaults.Dihedral, "wing dihedral angle in `degrees` (-20..40)")
	fs.Float64Var(&sweepAngle, "sweep-angle", defaults.SweepAngle, "wing sweep angle in `degrees` (-15..55)")
	fs.BoolVar(&winglets, "winglets", defaults.Winglets, "add upturned winglets, tip fins, or wingtip flourishes")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and airfoil subdivision `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle aerodynamic and cloth variation")
	fs.StringVar(&wingColor, "wing-color", defaults.WingColor, "primary wing or armor `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent stripe, trim, ribbon, or brass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "structural frame, spar, or wood `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted canopy or visor glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive sci-fi plasma wing and thruster `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	plane.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh glider takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh glider needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mgldpStyles[preset]; ok {
			return mgldpRun(a, set, mgldpArgs{
				preset: preset, wingspan: wingspan, length: length, seed: seed, out: outPath, asJSON: asJSON, flags: plane,
			})
		}
		switch preset {
		case "sailplane", "hangglider", "rpg", "davinci", "scifi":
		default:
			return clikit.Usagef("-preset must be sailplane, hangglider, rpg, davinci, scifi, competition, vintage, or trike, got %q", preset)
		}
		for _, name := range mgldpOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset competition, vintage, or trike only", name)
			}
		}

		if math.IsNaN(wingspan) || math.IsInf(wingspan, 0) || (wingspan != 0 && (wingspan < 0.5 || wingspan > 40.0)) {
			return clikit.Usagef("-wingspan must be 0 or in [0.5, 40.0], got %v", wingspan)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 0.3 || length > 25.0)) {
			return clikit.Usagef("-length must be 0 or in [0.3, 25.0], got %v", length)
		}
		if math.IsNaN(dihedral) || math.IsInf(dihedral, 0) || dihedral < -20 || dihedral > 40 {
			return clikit.Usagef("-dihedral must be finite and in [-20, 40], got %v", dihedral)
		}
		if math.IsNaN(sweepAngle) || math.IsInf(sweepAngle, 0) || sweepAngle < -15 || sweepAngle > 55 {
			return clikit.Usagef("-sweep-angle must be finite and in [-15, 55], got %v", sweepAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshglobe.MeshGliderOptions{
			Preset:      preset,
			Wingspan:    wingspan,
			Length:      length,
			Dihedral:    dihedral,
			SweepAngle:  sweepAngle,
			Winglets:    winglets,
			Segments:    segments,
			Seed:        seed,
			WingColor:   wingColor,
			AccentColor: accentColor,
			FrameColor:  frameColor,
			GlassColor:  glassColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshglobe.WriteMeshGliderGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgldResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshglider"},
			MeshGliderReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, wingspan=%.2f, length=%.2f, dihedral=%.1f, sweep=%.1f, winglets=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Wingspan, rep.Length, rep.Dihedral, rep.SweepAngle, rep.Winglets, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
