package meshma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmailboxCommand = &clikit.Command{
	Name:    "meshmailbox",
	Summary: "Generate grounded procedural mailbox and postbox props (suburban, pillar, street, japanese, wall, victorian-pillar, navy-collection, retro-twin-slot, american, british, twin-slot)",
	Define:  mmlbDefine,
}

type mmlbResult struct {
	clikit.Result
	authormeshobservatory.MeshMailboxReport
}

func mmlbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMailboxOptions()
	var (
		outPath   string
		style     string
		height    float64
		flagUp    bool
		openAngle float64
		bodyColor string
		postColor string
		flagColor string
		seed      int64
		asJSON    bool
		maildrop  mmdrFlags
		postbox   mpstbFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "mailbox `style`: suburban, pillar, street, japanese, or wall; victorian-pillar, navy-collection or retro-twin-slot for the Victorian pillar postbox, navy-blue street collection box and retro twin-slot Japanese postbox, which take -width and -depth and -open-angle 0 to 65, and default to their own size, -open-angle 0 and -seed 1; or american, british or twin-slot for the American collection mailbox, British royal pillar postbox and Japanese twin-slot pedestal postbox, which take -width, -depth and -material and -open-angle up to 58, 54 and 55 degrees, and default to their own size, a closed chute and -seed 1")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (> 0)")
	fs.BoolVar(&flagUp, "flag-up", defaults.FlagUp, "raise the outgoing-mail signal flag vertically on suburban mailboxes")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "front mail door, chute, or lid opening `angle` in degrees (0..110)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "mailbox body material `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&postColor, "post-color", defaults.PostColor, "post, plinth, or mount material `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&flagColor, "flag-color", defaults.FlagColor, "flag, handle, or trim material `color` in #RRGGBB hex (default depends on style)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed` (0 disables variation)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	maildrop.define(fs)
	postbox.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mailbox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mailbox needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mmdrStyles[style]; ok {
			return mmdrRun(a, set, mmdrArgs{style: style, height: height, openAngle: openAngle, seed: seed, out: outPath, asJSON: asJSON, flags: maildrop})
		}
		if _, ok := mpstbStyles[style]; ok {
			return mpstbRun(a, set, mpstbArgs{style: style, width: maildrop.width, depth: maildrop.depth, height: height, openAngle: openAngle, seed: seed, out: outPath, asJSON: asJSON, flags: postbox})
		}
		switch style {
		case "suburban", "pillar", "street", "japanese", "wall":
		default:
			return clikit.Usagef("-style must be suburban, pillar, street, japanese, wall, victorian-pillar, navy-collection, retro-twin-slot, american, british, or twin-slot, got %q", style)
		}
		for _, name := range append([]string{"material"}, mmdrOnly...) {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, style)
			}
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 110 {
			return clikit.Usagef("-open-angle must be in [0, 110], got %v", openAngle)
		}

		opts := authormeshobservatory.MeshMailboxOptions{
			Style:     style,
			Height:    height,
			FlagUp:    flagUp,
			OpenAngle: openAngle,
			BodyColor: bodyColor,
			PostColor: postColor,
			FlagColor: flagColor,
			Seed:      seed,
		}
		rep, err := authormeshobservatory.WriteMeshMailboxGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmlbResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshmailbox"},
			MeshMailboxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, flag-up=%t, open=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.FlagUp, rep.OpenAngle,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
