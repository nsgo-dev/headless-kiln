package texl

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/brush"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexletteringCommand = &clikit.Command{
	Name:    "texlettering",
	Summary: "Write words with a brush, Latin or Japanese, across or down, as a see-through PNG for a sign, lantern, banner or menu board",
	Define:  tlltDefine,
}

const (
	minLetteringEm = 16
	maxLetteringEm = 1024
	maxLettering   = 8192
)

type tlltResult struct {
	clikit.Result
	Output string `json:"output"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Aspect is the width over the height, which the panel it is laid on should have.
	Aspect float64 `json:"aspect"`
}

func tlltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out, text, align, ink, paper string
		vertical, asJSON             bool
		em                           int
		dry, margin                  float64
	)
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.StringVar(&text, "text", "", "the `words`; \\n starts a new line (required)")
	fs.BoolVar(&vertical, "vertical", false, "write down the page, with lines from right to left")
	fs.StringVar(&align, "align", "center", "the `side` on which lines of unequal length line up: left, center or right")
	fs.StringVar(&ink, "ink", "#1e1a1e", "`#RRGGBB` of the ink")
	fs.StringVar(&paper, "paper", "", "`#RRGGBB` of the ground; without it the ground is see-through")
	fs.IntVar(&em, "em", 256, fmt.Sprintf("height of a letter's square in `pixels` (%d..%d)", minLetteringEm, maxLetteringEm))
	fs.Float64Var(&dry, "dry", .35, "how far the brush runs `dry`, 0 (full and even) to 1 (streaked)")
	fs.Float64Var(&margin, "margin", .25, "ground left round the words, in letter `heights` (0..4)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex lettering takes no positional arguments, got %q: give the words as -text %q", args[0], strings.Join(args, " "))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex lettering requires -o <output.png>")
		}
		if strings.TrimSpace(text) == "" {
			return clikit.Usagef("gen tex lettering requires -text \"words\"")
		}
		switch align {
		case "left", "center", "right":
		default:
			return clikit.Usagef("-align must be left, center or right, got %q", align)
		}
		if em < minLetteringEm || em > maxLetteringEm {
			return clikit.Usagef("-em must be between %d and %d, got %d", minLetteringEm, maxLetteringEm, em)
		}
		if !(dry >= 0 && dry <= 1) {
			return clikit.Usagef("-dry must be between 0 and 1, got %v", dry)
		}
		if !(margin >= 0 && margin <= 4) {
			return clikit.Usagef("-margin must be between 0 and 4, got %v", margin)
		}
		wet, err := tlltHex("ink", ink)
		if err != nil {
			return err
		}
		ground := color.NRGBA{}
		if paper != "" {
			if ground, err = tlltHex("paper", paper); err != nil {
				return err
			}
		}
		words, err := brush.Text{Text: strings.ReplaceAll(text, `\n`, "\n"), Vertical: vertical, Align: align}.Ink()
		if err != nil {
			return clikit.Usagef("-text: %v", err)
		}
		lo, hi := words.Bounds()
		w, h := int(math.Ceil((hi.X-lo.X+2*margin)*float64(em))), int(math.Ceil((hi.Y-lo.Y+2*margin)*float64(em)))
		if long := max(w, h); long > maxLettering {
			return clikit.Usagef("the words come to %dx%d pixels, more than %d: give -em %d or break the line with \\n", w, h, maxLettering, em*maxLettering/long)
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		px := 1 / float64(em)
		for y := range h {
			for x := range w {
				p := brush.Pt{X: lo.X - margin + (float64(x)+.5)*px, Y: hi.Y + margin - (float64(y)+.5)*px}
				img.SetNRGBA(x, y, tlltOver(wet, ground, words.Paint(p, px, dry)))
			}
		}
		if err := mediaexr.WritePNG(out, img); err != nil {
			return err
		}
		doc := tlltResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "texlettering"},
			Output: out, Width: w, Height: h, Aspect: math.Round(float64(w)/float64(h)*1000) / 1000,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, width is %g of the height)\n", out, w, h, doc.Aspect)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tlltOver is ink laid over the ground with cover 0 to 1. See-through ground takes the ink's colour, so that no fringe shows at the edge of a letter.
func tlltOver(ink, ground color.NRGBA, cover float64) color.NRGBA {
	if ground.A == 0 {
		return color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: uint8(math.Round(255 * cover))}
	}
	mix := func(g, i uint8) uint8 { return uint8(math.Round(float64(g)*(1-cover) + float64(i)*cover)) }
	return color.NRGBA{R: mix(ground.R, ink.R), G: mix(ground.G, ink.G), B: mix(ground.B, ink.B), A: 255}
}

func tlltHex(name, raw string) (color.NRGBA, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return color.NRGBA{}, clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
}
