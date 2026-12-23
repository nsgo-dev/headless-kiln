package mesho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshoilrigCommand = &clikit.Command{
	Name:    "meshoilrig",
	Summary: "Generate procedural offshore oil platform, pumpjack, semi-submersible, jack-up, and ocean fortress rig GLBs",
	Define:  moilDefine,
}

type moilResult struct {
	clikit.Result
	authormeshpotion.MeshOilrigReport
}

func moilDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshOilrigOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		deckHeight    float64
		derrickHeight float64
		legs          int
		flare         bool
		helipad       bool
		segments      int
		seed          int64
		steelColor    string
		hullColor     string
		deckColor     string
		warningColor  string
		flameColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset,
		fmt.Sprintf("oil rig `preset`: %s (pumpjack builds the classic pumpjack of kiln gen mesh oilpumpjack, which takes only -length, -width and -seed here)", strings.Join(authormeshpotion.MeshOilrigPresets(), ", ")))
	fs.Float64Var(&length, "length", defaults.Length, "platform length along X in `meters` (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "platform width along Z in `meters` (0 uses preset default)")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "main deck elevation above Y=0 in `meters` (0 uses preset default)")
	fs.Float64Var(&derrickHeight, "derrick-height", defaults.DerrickHeight, "derrick or superstructure height above main deck in `meters` (0 uses preset default)")
	fs.IntVar(&legs, "legs", defaults.Legs, "support leg or column `count` (0 uses preset default, or 3..8)")
	fs.BoolVar(&flare, "flare", defaults.Flare, "include angled flare boom or vent stack with emissive gas flame")
	fs.BoolVar(&helipad, "helipad", defaults.Helipad, "include cantilevered octagonal helipad with safety-yellow H marking")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical legs, silos, and flames (6..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for crane, armor, and flame variation")
	fs.StringVar(&steelColor, "steel-color", "", "structural steel jacket and derrick `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&hullColor, "hull-color", "", "hull, pontoon, quarters, and tank `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&deckColor, "deck-color", "", "concrete or anti-slip deck `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&warningColor, "warning-color", "", "safety-yellow cranes, railings, and markings `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&flameColor, "flame-color", "", "emissive flare flame and beacon `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh oilrig takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh oilrig needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "offshore", "pumpjack", "semisub", "jackup", "fortress":
		default:
			return clikit.Usagef("-preset must be offshore, pumpjack, semisub, jackup, or fortress, got %q", preset)
		}
		if preset == "pumpjack" {
			return moilRunPumpjack(a, fs, outPath, length, width, seed, asJSON)
		}

		checkDim := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
			}
			return nil
		}
		if err := checkDim("length", length); err != nil {
			return err
		}
		if err := checkDim("width", width); err != nil {
			return err
		}
		if err := checkDim("deck-height", deckHeight); err != nil {
			return err
		}
		if err := checkDim("derrick-height", derrickHeight); err != nil {
			return err
		}
		if legs != 0 && (legs < 3 || legs > 8) {
			return clikit.Usagef("-legs must be 0 or in [3, 8], got %d", legs)
		}
		if segments < 6 || segments > 32 {
			return clikit.Usagef("-segments must be in [6, 32], got %d", segments)
		}

		opts := authormeshpotion.MeshOilrigOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			DeckHeight:    deckHeight,
			DerrickHeight: derrickHeight,
			Legs:          legs,
			Flare:         flare,
			Helipad:       helipad,
			Segments:      segments,
			Seed:          seed,
			SteelColor:    steelColor,
			HullColor:     hullColor,
			DeckColor:     deckColor,
			WarningColor:  warningColor,
			FlameColor:    flameColor,
		}

		rep, err := authormeshpotion.WriteMeshOilrigGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := moilResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshoilrig"},
			MeshOilrigReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.1fx%.1fm, deck=%.1fm, derrick=%.1fm, legs=%d, flare=%t, helipad=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.DeckHeight, rep.DerrickHeight, rep.Legs, rep.Flare, rep.Helipad, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// moilRunPumpjack forwards -preset pumpjack to the classic pumpjack of kiln gen mesh oilpumpjack, which has the fuller nodding-donkey model, passing -length, -width and -seed and that command's own defaults for the flags left unset.
func moilRunPumpjack(a *clikit.IO, fs *flag.FlagSet, outPath string, length, width float64, seed int64, asJSON bool) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for _, name := range []string{"deck-height", "derrick-height", "legs", "flare", "helipad", "segments", "steel-color", "hull-color", "deck-color", "warning-color", "flame-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -preset pumpjack, which builds kiln gen mesh oilpumpjack -style classic; run that command for its other flags", name)
		}
	}
	if !set["seed"] {
		seed = mojpkDefaultSeed
	}
	return RunClassicPumpjack(a, "meshoilrig", outPath, length, width, seed, asJSON)
}
