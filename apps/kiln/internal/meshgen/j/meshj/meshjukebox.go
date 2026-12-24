package meshj

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshjukeboxCommand = &clikit.Command{
	Name:    "meshjukebox",
	Summary: "Generate procedural jukebox hero prop GLBs (wurlitzer, chrome, wallbox, cyberpunk, steampunk, classic, diner, holographic)",
	Define:  mjbkDefine,
}

type mjbkResult struct {
	clikit.Result
	authormeshlightmap.MeshJukeboxReport
}

func mjbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshJukeboxOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		buttons     int
		records     int
		segments    int
		seed        int64
		woodColor   string
		chromeColor string
		grilleColor string
		neonAColor  string
		neonBColor  string
		asJSON      bool
		prop        mjkxpFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "jukebox `preset`: wurlitzer, chrome, wallbox, cyberpunk, or steampunk, or classic, diner or holographic for the 1950s arched bubble-tube, 1970s diner vinyl and cyberpunk holographic wall-mount jukeboxes, which take -material and -lit and default to their own size and material and -seed 1")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` in meters (0 = preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "cabinet `depth` in meters (0 = preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (0 = preset default)")
	fs.IntVar(&buttons, "buttons", defaults.Buttons, "selection bank push-`buttons` (4..40, 0 = preset default)")
	fs.IntVar(&records, "records", defaults.Records, "visible vinyl `records`, pages, bars, or gears (1..24, 0 = preset default)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial arch and dome `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle mechanical and light variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "cabinet wood, paint, or chassis `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "mirror chrome or brass trim `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&grilleColor, "grille-color", defaults.GrilleColor, "speaker grille cloth or baffle `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&neonAColor, "neon-a-color", defaults.NeonAColor, "primary emissive neon `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&neonBColor, "neon-b-color", defaults.NeonBColor, "secondary emissive neon or title backlight `color` in #RRGGBB hex (empty = preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	prop.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh jukebox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh jukebox needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mjkxpPresets[preset]; ok {
			return mjkxpRun(a, set, mjkxpArgs{preset: preset, width: width, depth: depth, height: height, seed: seed, out: outPath, asJSON: asJSON, flags: prop})
		}
		switch preset {
		case "wurlitzer", "chrome", "wallbox", "cyberpunk", "steampunk":
		default:
			return clikit.Usagef("-preset must be wurlitzer, chrome, wallbox, cyberpunk, steampunk, classic, diner, or holographic, got %q", preset)
		}
		for _, name := range mjkxpOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -preset %s", name, preset)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if buttons != 0 && (buttons < 4 || buttons > 40) {
			return clikit.Usagef("-buttons must be 0 or in [4, 40], got %d", buttons)
		}
		if records != 0 && (records < 1 || records > 24) {
			return clikit.Usagef("-records must be 0 or in [1, 24], got %d", records)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshlightmap.MeshJukeboxOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Buttons:     buttons,
			Records:     records,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			ChromeColor: chromeColor,
			GrilleColor: grilleColor,
			NeonAColor:  neonAColor,
			NeonBColor:  neonBColor,
		}

		rep, err := authormeshlightmap.WriteMeshJukeboxGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mjbkResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshjukebox"},
			MeshJukeboxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2f, buttons=%d, records=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height,
				rep.Buttons, rep.Records, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
