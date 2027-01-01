package meshso

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsofaCommand = &clikit.Command{
	Name:    "meshsofa",
	Summary: "Generate procedural modern, chesterfield, sectional, loveseat, and daybed sofa GLBs",
	Define:  msfaDefine,
}

type msfaResult struct {
	clikit.Result
	authormeshsplit.MeshSofaReport
}

func msfaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSofaOptions()
	var (
		outPath     string
		style       string
		length      float64
		depth       float64
		height      float64
		seats       int
		pillows     int
		fabric      string
		fabricColor string
		pillowColor string
		legColor    string
		pattern     string
		throw       string
		throwColor  string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "sofa `style`: modern, chesterfield, sectional, loveseat, or daybed")
	fs.Float64Var(&length, "length", defaults.Length, "overall sofa `length` in meters (1.0..5.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall sofa `depth` in meters (0.6..2.5)")
	fs.Float64Var(&height, "height", defaults.Height, "overall sofa `height` in meters (0.55..1.4)")
	fs.IntVar(&seats, "seats", defaults.Seats, "number of cushion `seats` divisions (2..4)")
	fs.IntVar(&pillows, "pillows", defaults.Pillows, "number of angled accent throw `pillows` (0..4)")
	fs.StringVar(&fabric, "fabric", authormeshsplit.MeshSofaFabrics[0], "`look` of the upholstery and the plain pillows: "+strings.Join(authormeshsplit.MeshSofaFabrics, ", ")+"; velvet has a brushed pile, plain takes a weave from -textured")
	fs.StringVar(&fabricColor, "fabric-color", "", "upholstery base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&pillowColor, "pillow-color", "", "throw pillow `color` in #RRGGBB hex, or up to four with commas between them, which the pillows take in turn (empty uses style default)")
	fs.StringVar(&pattern, "pillow-pattern", authormeshsplit.MeshSofaPillowPatterns[0], "`weave` of every second pillow, in its own and the next pillow's colour: "+strings.Join(authormeshsplit.MeshSofaPillowPatterns, ", "))
	fs.StringVar(&throw, "throw", "", "blanket over an arm, with folds and a fringe, `side`: "+strings.Join(authormeshsplit.MeshSofaThrows, ", ")+" (default none, right with -throw-color)")
	fs.StringVar(&throwColor, "throw-color", "", "`color` of the blanket in #RRGGBB hex, and after a comma that of the bands at its ends")
	fs.StringVar(&legColor, "leg-color", "", "leg/trim base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle cushion and pillow angle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sofa takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sofa needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "modern", "chesterfield", "sectional", "loveseat", "daybed":
		default:
			return clikit.Usagef("-style must be modern, chesterfield, sectional, loveseat, or daybed, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.0 || length > 5.0 {
			return clikit.Usagef("-length must be in [1.0, 5.0], got %v", length)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.6 || depth > 2.5 {
			return clikit.Usagef("-depth must be in [0.6, 2.5], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.55 || height > 1.4 {
			return clikit.Usagef("-height must be in [0.55, 1.4], got %v", height)
		}
		if seats < 2 || seats > 4 {
			return clikit.Usagef("-seats must be in [2, 4], got %d", seats)
		}
		if pillows < 0 || pillows > 4 {
			return clikit.Usagef("-pillows must be in [0, 4], got %d", pillows)
		}

		opts := authormeshsplit.MeshSofaOptions{
			Style:         style,
			Length:        length,
			Depth:         depth,
			Height:        height,
			Seats:         seats,
			Pillows:       pillows,
			Fabric:        fabric,
			FabricColor:   fabricColor,
			PillowColor:   pillowColor,
			LegColor:      legColor,
			PillowPattern: pattern,
			Throw:         throw,
			ThrowColor:    throwColor,
			Seed:          seed,
		}

		rep, err := authormeshsplit.WriteMeshSofaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msfaResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshsofa"},
			MeshSofaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, depth=%.2fm, height=%.2fm, seats=%d, pillows=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Depth, rep.Height, rep.Seats, rep.Pillows, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
