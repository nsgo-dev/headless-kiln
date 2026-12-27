package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgraveyardCommand = &clikit.Command{
	Name:    "meshgraveyard",
	Summary: "Generate procedural graveyard environment diorama GLBs (gothic, medieval, haunted, japanese, memorial)",
	Define:  mgrvyDefine,
}

type mgrvyResult struct {
	clikit.Result
	authormeshhydrant.MeshGraveyardReport
}

func mgrvyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGraveyardOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		graves      int
		fence       bool
		gate        bool
		leaning     float64
		segments    int
		seed        int64
		stoneColor  string
		ironColor   string
		groundColor string
		mossColor   string
		glowColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "graveyard `style`: gothic, medieval, haunted, japanese, or memorial; kiln gen kit graveyard makes the separate headstones, crypts, fences, gates and dead trees, with an optional scene")
	fs.Float64Var(&width, "width", defaults.Width, "plot `width` along X in meters (4..60)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "plot `depth` along Z in meters (4..60)")
	fs.IntVar(&graves, "graves", defaults.Graves, "number of `graves` or headstone plots (2..64)")
	fs.BoolVar(&fence, "fence", defaults.Fence, "include perimeter wall or wrought-iron fence")
	fs.BoolVar(&gate, "gate", defaults.Gate, "include front entrance gate or archway")
	fs.Float64Var(&leaning, "leaning", defaults.Leaning, "headstone weathering tilt `factor` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve `segments` (6..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&stoneColor, "stone-color", "", "headstone and monument stone `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&ironColor, "iron-color", "", "wrought-iron fence, gate, and hardware `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&groundColor, "ground-color", "", "earth, turf, or gravel ground `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&mossColor, "moss-color", "", "moss and turf accent `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive lantern and brazier glow `color` in #RRGGBB hex (default per style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh graveyard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh graveyard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "gothic", "medieval", "haunted", "japanese", "memorial":
		default:
			return clikit.Usagef("-style must be gothic, medieval, haunted, japanese, or memorial, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 4.0 || width > 60.0 {
			return clikit.Usagef("-width must be in [4, 60], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 4.0 || depth > 60.0 {
			return clikit.Usagef("-depth must be in [4, 60], got %v", depth)
		}
		if graves < 2 || graves > 64 {
			return clikit.Usagef("-graves must be in [2, 64], got %d", graves)
		}
		if math.IsNaN(leaning) || math.IsInf(leaning, 0) || leaning < 0 || leaning > 1 {
			return clikit.Usagef("-leaning must be in [0, 1], got %v", leaning)
		}
		if segments < 6 || segments > 32 {
			return clikit.Usagef("-segments must be in [6, 32], got %d", segments)
		}

		opts := authormeshhydrant.MeshGraveyardOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Graves:      graves,
			Fence:       fence,
			Gate:        gate,
			Leaning:     leaning,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			IronColor:   ironColor,
			GroundColor: groundColor,
			MossColor:   mossColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshhydrant.WriteMeshGraveyardGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrvyResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshgraveyard"},
			MeshGraveyardReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.1fx%.1fm, graves=%d, fence=%t, gate=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Graves, rep.Fence, rep.Gate, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
