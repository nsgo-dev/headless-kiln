package meshth

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtheaterCommand = &clikit.Command{
	Name:    "meshtheater",
	Summary: "Generate procedural theater landmark GLBs (opera, globe, proscenium, broadway, concert)",
	Define:  mthtDefine,
}

type mthtResult struct {
	clikit.Result
	authormeshuvcopy.MeshTheaterReport
}

func mthtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTheaterOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		tiers        int
		columns      int
		curtainOpen  float64
		segments     int
		seed         int64
		stoneColor   string
		roofColor    string
		curtainColor string
		goldColor    string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "theater `preset`: opera, globe, proscenium, broadway, or concert")
	fs.Float64Var(&length, "length", defaults.Length, "overall theater `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall theater `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall theater `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "number of gallery, balcony, or shell `tiers` (1..6)")
	fs.IntVar(&columns, "columns", defaults.Columns, "number of facade `columns` or structural bays (2..16)")
	fs.Float64Var(&curtainOpen, "curtain-open", defaults.CurtainOpen, "stage curtain opening `fraction` in [0, 1]")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve, dome, and column `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "primary stone, plaster, brick, or shell `color` in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "copper dome, thatch, deck, or plaza `color` in #RRGGBB hex")
	fs.StringVar(&curtainColor, "curtain-color", defaults.CurtainColor, "velvet curtain and seating `color` in #RRGGBB hex")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "gilded bronze trim, arch, and marquee `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive footlight, marquee, and foyer `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh theater takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh theater needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "opera", "globe", "proscenium", "broadway", "concert":
		default:
			return clikit.Usagef("-preset must be opera, globe, proscenium, broadway, or concert, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if tiers < 1 || tiers > 6 {
			return clikit.Usagef("-tiers must be in [1, 6], got %d", tiers)
		}
		if columns < 2 || columns > 16 {
			return clikit.Usagef("-columns must be in [2, 16], got %d", columns)
		}
		if math.IsNaN(curtainOpen) || math.IsInf(curtainOpen, 0) || curtainOpen < 0 || curtainOpen > 1 {
			return clikit.Usagef("-curtain-open must be in [0, 1], got %v", curtainOpen)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTheaterOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			Tiers:        tiers,
			Columns:      columns,
			CurtainOpen:  curtainOpen,
			Segments:     segments,
			Seed:         seed,
			StoneColor:   stoneColor,
			RoofColor:    roofColor,
			CurtainColor: curtainColor,
			GoldColor:    goldColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTheaterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mthtResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshtheater"},
			MeshTheaterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, tiers=%d, columns=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Tiers, rep.Columns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
