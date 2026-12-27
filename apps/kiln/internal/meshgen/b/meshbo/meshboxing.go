package meshbo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshboxingCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshboxing",
	Summary: "Generate procedural boxing ring, MMA octagon cage, and gym bag GLBs (ring, octagon, gymbag, vintage, cyber, championship, gym, wooden vintage), and octagon fight cages with a gate that opens: an MMA cage, an underground pit and a cyberpunk energy cage",
	Define:  mbxgDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"championship", "championship"}, {"gym", "gym"}, {"wooden-vintage", "vintage"}},
	Command: mbxrgCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"mma", "mma"}, {"underground", "underground"}, {"cyber-octagon", "cyber"}},
	Command: moctgCommand,
})

type mbxgResult struct {
	clikit.Result
	authormeshcatapult.MeshBoxingReport
}

func mbxgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshBoxingOptions()
	var (
		outPath     string
		preset      string
		size        float64
		deckHeight  float64
		postHeight  float64
		ropes       int
		stairs      bool
		stools      bool
		segments    int
		seed        int64
		canvasColor string
		skirtColor  string
		redColor    string
		blueColor   string
		whiteColor  string
		metalColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "arena `style`: ring, octagon, gymbag, vintage, or cyber; kiln gen mesh punchingbag is the full version of gymbag; kiln gen kit boxing makes the props of a boxing gym")
	fs.Float64Var(&size, "size", defaults.Size, "ring or arena `width` in meters (> 0)")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "platform deck `elevation` in meters (> 0)")
	fs.Float64Var(&postHeight, "post-height", defaults.PostHeight, "corner post or cage `height` above deck in meters (> 0)")
	fs.IntVar(&ropes, "ropes", defaults.Ropes, "horizontal perimeter rope `count` (2..8)")
	fs.BoolVar(&stairs, "stairs", defaults.Stairs, "include entry stairs or conditioning step box")
	fs.BoolVar(&stools, "stools", defaults.Stools, "include corner fighter stools and ringside bell")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle prop variation")
	fs.StringVar(&canvasColor, "canvas-color", defaults.CanvasColor, "taut canvas mat or combat deck `color` in #RRGGBB hex")
	fs.StringVar(&skirtColor, "skirt-color", defaults.SkirtColor, "platform apron skirt or timber base `color` in #RRGGBB hex")
	fs.StringVar(&redColor, "red-color", defaults.RedColor, "red corner pad, leather bag, or magenta beam `color` in #RRGGBB hex")
	fs.StringVar(&blueColor, "blue-color", defaults.BlueColor, "blue corner pad, speed bag, or cyan beam `color` in #RRGGBB hex")
	fs.StringVar(&whiteColor, "white-color", defaults.WhiteColor, "neutral corner pad, rope, or strap `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "brushed steel posts, turnbuckles, cage, and chains `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boxing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boxing needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ring", "octagon", "gymbag", "vintage", "cyber":
		default:
			return clikit.Usagef("-style must be ring, octagon, gymbag, vintage, or cyber, got %q", preset)
		}

		if math.IsNaN(size) || math.IsInf(size, 0) || size <= 0 {
			return clikit.Usagef("-size must be finite and > 0, got %v", size)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight <= 0 {
			return clikit.Usagef("-deck-height must be finite and > 0, got %v", deckHeight)
		}
		if math.IsNaN(postHeight) || math.IsInf(postHeight, 0) || postHeight <= 0 {
			return clikit.Usagef("-post-height must be finite and > 0, got %v", postHeight)
		}
		if ropes < 2 || ropes > 8 {
			return clikit.Usagef("-ropes must be in [2, 8], got %d", ropes)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshcatapult.MeshBoxingOptions{
			Preset:      preset,
			Size:        size,
			DeckHeight:  deckHeight,
			PostHeight:  postHeight,
			Ropes:       ropes,
			Stairs:      stairs,
			Stools:      stools,
			Segments:    segments,
			Seed:        seed,
			CanvasColor: canvasColor,
			SkirtColor:  skirtColor,
			RedColor:    redColor,
			BlueColor:   blueColor,
			WhiteColor:  whiteColor,
			MetalColor:  metalColor,
		}

		rep, err := authormeshcatapult.WriteMeshBoxingGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbxgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshboxing"},
			MeshBoxingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2f, deck=%.2f, post=%.2f, ropes=%d, stairs=%t, stools=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Size, rep.DeckHeight, rep.PostHeight, rep.Ropes, rep.Stairs, rep.Stools, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
