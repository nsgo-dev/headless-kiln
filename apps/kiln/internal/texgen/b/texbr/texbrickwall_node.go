package texbr

import (
	"flag"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// tbkwNodeBond is the -bond of gen tex brickwall that draws Blender's Brick Texture node, the generator kiln gen tex brick ran before it was merged into brickwall.
const tbkwNodeBond = "node"

// tbkwNodeOnly are the flags that only -bond node reads.
var tbkwNodeOnly = []string{"offset-freq", "squash", "squash-freq", "mortar-smooth", "bias"}

// tbkwNodeFlags are the Brick Texture node's own flags.
type tbkwNodeFlags struct {
	offsetFreq   int
	squash       float64
	squashFreq   int
	mortarSmooth float64
	bias         float64
}

func (n *tbkwNodeFlags) define(fs *flag.FlagSet) {
	fs.IntVar(&n.offsetFreq, "offset-freq", mediaexr.DefaultTexBrickOffsetFreq, fmt.Sprintf("with -bond node, apply the row stagger every `N` rows (%d..%d)", mediaexr.MinTexBrickOffsetFreq, mediaexr.MaxTexBrickOffsetFreq))
	fs.Float64Var(&n.squash, "squash", mediaexr.DefaultTexBrickSquash, fmt.Sprintf("with -bond node, horizontal brick width `multiplier` on squash rows (%g..%g)", mediaexr.MinTexBrickSquash, mediaexr.MaxTexBrickSquash))
	fs.IntVar(&n.squashFreq, "squash-freq", mediaexr.DefaultTexBrickSquashFreq, fmt.Sprintf("with -bond node, apply the squash every `N` rows (%d..%d)", mediaexr.MinTexBrickSquashFreq, mediaexr.MaxTexBrickSquashFreq))
	fs.Float64Var(&n.mortarSmooth, "mortar-smooth", mediaexr.DefaultTexBrickMortarSmooth, fmt.Sprintf("with -bond node, mortar bevel smoothstep `falloff` (%g..%g)", mediaexr.MinTexBrickMortarSmooth, mediaexr.MaxTexBrickMortarSmooth))
	fs.Float64Var(&n.bias, "bias", mediaexr.DefaultTexBrickBias, fmt.Sprintf("with -bond node, per-brick color `bias` toward -color1 or -color2 (%g..%g)", mediaexr.MinTexBrickBias, mediaexr.MaxTexBrickBias))
}

// tbkwNodeArgs are the brickwall flags -bond node reads besides its own.
type tbkwNodeArgs struct {
	mode                        string
	width, height, cols, rows   int
	offset, mortar, wear        float64
	color1, color2, mortarColor string
	seed                        int64
	out                         string
	asJSON                      bool
	node                        tbkwNodeFlags
}

type tbkwNodeResult struct {
	clikit.Result
	mediaexr.TexBrickReport
}

// tbkwRunNode draws -bond node: the Brick Texture node with the node's own defaults for every flag left unset, which differ from brickwall's for -mode, -cols, -rows, -color1, -color2 and -wear.
func tbkwRunNode(a *clikit.IO, set map[string]bool, v tbkwNodeArgs) error {
	for _, name := range []string{"bevel", "out-height", "out-roughness", "out-mask"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -bond %s, which writes one map at a time", name, tbkwNodeBond)
		}
	}
	d := mediaexr.DefaultTexBrickOptions()
	pick := func(name string, flagValue, nodeDefault string) string {
		if set[name] {
			return flagValue
		}
		return nodeDefault
	}
	pickInt := func(name string, flagValue, nodeDefault int) int {
		if set[name] {
			return flagValue
		}
		return nodeDefault
	}
	pickFloat := func(name string, flagValue, nodeDefault float64) float64 {
		if set[name] {
			return flagValue
		}
		return nodeDefault
	}
	mode, err := mediaexr.ParseTexBrickMode(pick("mode", v.mode, string(d.Mode)))
	if err != nil {
		return clikit.Usagef("-mode: %v", err)
	}
	opts := mediaexr.TexBrickOptions{
		Mode:         mode,
		Width:        pickInt("width", v.width, d.Width),
		Height:       pickInt("height", v.height, d.Height),
		Cols:         pickInt("cols", v.cols, d.Cols),
		Rows:         pickInt("rows", v.rows, d.Rows),
		Offset:       pickFloat("offset", v.offset, d.Offset),
		OffsetFreq:   v.node.offsetFreq,
		Squash:       v.node.squash,
		SquashFreq:   v.node.squashFreq,
		Mortar:       pickFloat("mortar", v.mortar, d.Mortar),
		MortarSmooth: v.node.mortarSmooth,
		Bias:         v.node.bias,
		Color1:       pick("color1", v.color1, d.Color1),
		Color2:       pick("color2", v.color2, d.Color2),
		MortarColor:  pick("mortar-color", v.mortarColor, d.MortarColor),
		Wear:         pickFloat("wear", v.wear, d.Wear),
		Seed:         v.seed,
	}
	ints := []struct {
		name      string
		v, lo, hi int
	}{
		{"width", opts.Width, mediaexr.MinTexBrickDim, mediaexr.MaxTexBrickDim},
		{"height", opts.Height, mediaexr.MinTexBrickDim, mediaexr.MaxTexBrickDim},
		{"cols", opts.Cols, mediaexr.MinTexBrickCols, mediaexr.MaxTexBrickCols},
		{"rows", opts.Rows, mediaexr.MinTexBrickRows, mediaexr.MaxTexBrickRows},
		{"offset-freq", opts.OffsetFreq, mediaexr.MinTexBrickOffsetFreq, mediaexr.MaxTexBrickOffsetFreq},
		{"squash-freq", opts.SquashFreq, mediaexr.MinTexBrickSquashFreq, mediaexr.MaxTexBrickSquashFreq},
	}
	for _, c := range ints {
		if err := tbkwCheckIntRange(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}
	floats := []struct {
		name      string
		v, lo, hi float64
	}{
		{"offset", opts.Offset, mediaexr.MinTexBrickOffset, mediaexr.MaxTexBrickOffset},
		{"squash", opts.Squash, mediaexr.MinTexBrickSquash, mediaexr.MaxTexBrickSquash},
		{"mortar", opts.Mortar, mediaexr.MinTexBrickMortar, mediaexr.MaxTexBrickMortar},
		{"mortar-smooth", opts.MortarSmooth, mediaexr.MinTexBrickMortarSmooth, mediaexr.MaxTexBrickMortarSmooth},
		{"bias", opts.Bias, mediaexr.MinTexBrickBias, mediaexr.MaxTexBrickBias},
		{"wear", opts.Wear, mediaexr.MinTexBrickWear, mediaexr.MaxTexBrickWear},
	}
	for _, c := range floats {
		if err := tbkwCheckFloatRange(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}

	report, err := mediaexr.GenerateTexBrickFile(v.out, opts)
	if err != nil {
		return err
	}
	doc := tbkwNodeResult{
		Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texbrickwall"},
		TexBrickReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, bond=%s, mode=%s, grid=%dx%d, mortar=%.3f, seam=%.4f/%.4f)\n",
			report.Output, report.Width, report.Height, tbkwNodeBond, report.Mode, report.Cols, report.Rows,
			report.MortarFraction, report.HorizSeamMAE, report.VertSeamMAE)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
