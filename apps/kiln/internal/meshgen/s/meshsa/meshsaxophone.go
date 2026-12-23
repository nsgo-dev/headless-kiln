package meshsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsaxophoneCommand = &clikit.Command{
	Name:    "meshsaxophone",
	Summary: "Generate procedural saxophone musical prop GLBs (alto, tenor, baritone, soprano, stage)",
	Define:  msaxDefine,
}

type msaxResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshSaxophoneReport
}

func msaxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshSaxophoneOptions()
	var (
		outPath         string
		preset          string
		scale           float64
		bellRadius      float64
		keys            bool
		stand           bool
		segments        int
		seed            int64
		brassColor      string
		pearlColor      string
		mouthpieceColor string
		corkColor       string
		standColor      string
		asJSON          bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "saxophone `preset`: alto, tenor, baritone, soprano, or stage")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall scale `multiplier` (> 0)")
	fs.Float64Var(&bellRadius, "bell-radius", defaults.BellRadius, "acoustic bell flare radius `multiplier` (> 0)")
	fs.BoolVar(&keys, "keys", defaults.Keys, "include mother-of-pearl key cups, rod linkages, and bell key guards")
	fs.BoolVar(&stand, "stand", defaults.Stand, "include folding tubular tripod saxophone stand")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial tube `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "lacquered brass or gold keywork `color` in #RRGGBB hex")
	fs.StringVar(&pearlColor, "pearl-color", defaults.PearlColor, "iridescent mother-of-pearl key inlay `color` in #RRGGBB hex")
	fs.StringVar(&mouthpieceColor, "mouthpiece-color", defaults.MouthpieceColor, "ebonite mouthpiece and rubber pad `color` in #RRGGBB hex")
	fs.StringVar(&corkColor, "cork-color", defaults.CorkColor, "neck cork and cane reed `color` in #RRGGBB hex")
	fs.StringVar(&standColor, "stand-color", defaults.StandColor, "tubular steel tripod stand `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh saxophone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh saxophone needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "alto", "tenor", "baritone", "soprano", "stage":
		default:
			return clikit.Usagef("-preset must be alto, tenor, baritone, soprano, or stage, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(bellRadius) || math.IsInf(bellRadius, 0) || bellRadius <= 0 {
			return clikit.Usagef("-bell-radius must be finite and > 0, got %v", bellRadius)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshshrinkwrap.MeshSaxophoneOptions{
			Preset:          preset,
			Scale:           scale,
			BellRadius:      bellRadius,
			Keys:            keys,
			Stand:           stand,
			Segments:        segments,
			Seed:            seed,
			BrassColor:      brassColor,
			PearlColor:      pearlColor,
			MouthpieceColor: mouthpieceColor,
			CorkColor:       corkColor,
			StandColor:      standColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshSaxophoneGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msaxResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshsaxophone"},
			MeshSaxophoneReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, bellRadius=%.2f, keys=%t, stand=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.BellRadius, rep.Keys, rep.Stand, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
