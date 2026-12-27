package meshpi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpianoCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpiano",
	Summary: "Generate procedural concert grand, saloon upright, Baroque harpsichord, Rhodes electric, and synth workstation piano GLBs, and detailed concert, salon and antique grand pianos",
	Define:  mpnoDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"concert", "concert"}, {"salon", "salon"}, {"antique", "antique"}},
	Command: mgrdpCommand,
})

type mpnoResult struct {
	clikit.Result
	authormeshpotion.MeshPianoReport
}

func mpnoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPianoOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		lidAngle      float64
		bench         bool
		octaves       int
		segments      int
		seed          int64
		bodyColor     string
		whiteKeyColor string
		blackKeyColor string
		brassColor    string
		feltColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "piano `style`: grand, upright, harpsichord, electric, or synth; kiln gen mesh harpsichord is the full version of harpsichord and kiln gen mesh synth of synth")
	fs.Float64Var(&length, "length", defaults.Length, "front-to-back case `length` in meters (0 uses style default)")
	fs.Float64Var(&width, "width", defaults.Width, "left-to-right case `width` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "closed case `height` in meters (0 uses style default)")
	fs.Float64Var(&lidAngle, "lid-angle", defaults.LidAngle, "propped lid opening `angle` in degrees (0..75)")
	fs.BoolVar(&bench, "bench", defaults.Bench, "include matching tufted bench or wooden swivel stool")
	fs.IntVar(&octaves, "octaves", defaults.Octaves, "keyboard `octaves` (2..8, 0 uses style default)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "piano case `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&whiteKeyColor, "white-key-color", defaults.WhiteKeyColor, "ivory white key `color` in #RRGGBB hex")
	fs.StringVar(&blackKeyColor, "black-key-color", defaults.BlackKeyColor, "ebony black key `color` in #RRGGBB hex")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "brass harp, pedal, hinge, or chrome hardware `color` in #RRGGBB hex")
	fs.StringVar(&feltColor, "felt-color", defaults.FeltColor, "soundboard felt, bench cushion, or emissive synth LCD `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh piano takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh piano needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "grand", "upright", "harpsichord", "electric", "synth":
		default:
			return clikit.Usagef("-style must be grand, upright, harpsichord, electric, or synth, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(lidAngle) || math.IsInf(lidAngle, 0) || lidAngle < 0 || lidAngle > 75 {
			return clikit.Usagef("-lid-angle must be finite and in [0, 75], got %v", lidAngle)
		}
		if octaves != 0 && (octaves < 2 || octaves > 8) {
			return clikit.Usagef("-octaves must be 0 or in [2, 8], got %d", octaves)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshpotion.MeshPianoOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			LidAngle:      lidAngle,
			Bench:         bench,
			Octaves:       octaves,
			Segments:      segments,
			Seed:          seed,
			BodyColor:     bodyColor,
			WhiteKeyColor: whiteKeyColor,
			BlackKeyColor: blackKeyColor,
			BrassColor:    brassColor,
			FeltColor:     feltColor,
		}

		rep, err := authormeshpotion.WriteMeshPianoGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpnoResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshpiano"},
			MeshPianoReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, lid=%.0fdeg, octaves=%d, bench=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Length, rep.Height, rep.LidAngle, rep.Octaves, rep.Bench,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
