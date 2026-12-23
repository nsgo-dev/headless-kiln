package meshgo

import (
	"flag"
	"fmt"
	"math"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mgondLiftStyles maps the -style values of gen mesh gondolalift that build the cable cars of kiln gen mesh gondola, before it was merged into gondolalift and gondolaboat, to that generator's own preset names; its Venetian canal boat is gen mesh gondolaboat -style venetian.
var mgondLiftStyles = map[string]string{"red-alpine": "alpine", "tramway": "tramway", "vintage": "vintage", "scifi": "scifi"}

// mgondBoatStyle is the -style of gen mesh gondolaboat that builds the Venetian canal boat of kiln gen mesh gondola.
const mgondBoatStyle = "venetian"

// mgondCableOnly are the flags that only the cable car styles read.
var mgondCableOnly = []string{"hanger-height", "cable-length"}

// mgondShared are the flags that the cable car styles and -style venetian read.
var mgondShared = []string{"seats", "segments", "body-color", "trim-color", "glass-color", "metal-color", "accent-color"}

type mgondResult struct {
	clikit.Result
	authormeshhydrant.MeshGondolaReport
}

// mgondFlags are the flags only the styles of kiln gen mesh gondola read.
type mgondFlags struct {
	hangerHeight, cableLength                                 float64
	seats, segments                                           int
	bodyColor, trimColor, glassColor, metalColor, accentColor string
}

// define adds the flags of the styles named in styles; cable adds the hanger and haul rope flags the cable cars read.
func (f *mgondFlags) define(fs *flag.FlagSet, styles string, cable bool) {
	d := authormeshhydrant.DefaultMeshGondolaOptions()
	if cable {
		fs.Float64Var(&f.hangerHeight, "hanger-height", d.HangerHeight, "with -style "+styles+", suspension `height` of the hanger above the cabin roof in meters (0 uses the style's own)")
		fs.Float64Var(&f.cableLength, "cable-length", d.CableLength, "with -style "+styles+", `length` of the overhead haul rope or guideway in meters (0 uses the style's own)")
	}
	fs.IntVar(&f.seats, "seats", d.Seats, "with -style "+styles+", passenger `seats` count (0 uses the style's own, otherwise 2..32)")
	fs.IntVar(&f.segments, "segments", d.Segments, "with -style "+styles+", radial and hull curve `segments` (8..64)")
	fs.StringVar(&f.bodyColor, "body-color", d.BodyColor, "with -style "+styles+", painted cabin or lacquered hull `color` in #RRGGBB hex")
	fs.StringVar(&f.trimColor, "trim-color", d.TrimColor, "with -style "+styles+", trim, upholstery, or beltline `color` in #RRGGBB hex")
	fs.StringVar(&f.glassColor, "glass-color", d.GlassColor, "with -style "+styles+", tinted glass `color` in #RRGGBB hex")
	fs.StringVar(&f.metalColor, "metal-color", d.MetalColor, "with -style "+styles+", brushed steel hanger, ferro, or carriage `color` in #RRGGBB hex")
	fs.StringVar(&f.accentColor, "accent-color", d.AccentColor, "with -style "+styles+", emissive cabin lamp, bow lantern, or nav-strip `color` in #RRGGBB hex")
}

// mgondArgs are the values a style of kiln gen mesh gondola reads: length runs along the haul rope or the hull and width across it.
type mgondArgs struct {
	style, preset, command string
	lengthFlag, widthFlag  string
	length, width, height  float64
	seed                   int64
	out                    string
	asJSON                 bool
	flags                  mgondFlags
}

// mgondRun builds a style of kiln gen mesh gondola with its own defaults for every size flag left unset, since a size of 0 takes the style's own.
func mgondRun(a *clikit.IO, v mgondArgs) error {
	checkNonNeg := func(name string, val float64) error {
		if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
			return clikit.Usagef("-%s must be finite and >= 0 with -style %s, got %v", name, v.style, val)
		}
		return nil
	}
	for _, c := range []struct {
		name string
		val  float64
	}{
		{v.lengthFlag, v.length}, {v.widthFlag, v.width}, {"height", v.height}, {"hanger-height", v.flags.hangerHeight}, {"cable-length", v.flags.cableLength},
	} {
		if err := checkNonNeg(c.name, c.val); err != nil {
			return err
		}
	}
	if v.flags.seats != 0 && (v.flags.seats < 2 || v.flags.seats > 32) {
		return clikit.Usagef("-seats must be 0 or in [2, 32], got %d", v.flags.seats)
	}
	if v.flags.segments < 8 || v.flags.segments > 64 {
		return clikit.Usagef("-segments must be in [8, 64], got %d", v.flags.segments)
	}

	opts := authormeshhydrant.MeshGondolaOptions{
		Preset:       v.preset,
		Length:       v.length,
		Width:        v.width,
		Height:       v.height,
		HangerHeight: v.flags.hangerHeight,
		CableLength:  v.flags.cableLength,
		Seats:        v.flags.seats,
		Segments:     v.flags.segments,
		Seed:         v.seed,
		BodyColor:    v.flags.bodyColor,
		TrimColor:    v.flags.trimColor,
		GlassColor:   v.flags.glassColor,
		MetalColor:   v.flags.metalColor,
		AccentColor:  v.flags.accentColor,
	}

	rep, err := authormeshhydrant.WriteMeshGondolaGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Preset = v.style

	doc := mgondResult{
		Result:            clikit.Result{Version: clikit.JSONVersion, Command: v.command},
		MeshGondolaReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, seats=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Seats, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mgondPick returns the value of the flag name when it was set and 0, which takes the style's own size, when it was not.
func mgondPick(set map[string]bool, name string, flagValue float64) float64 {
	if set[name] {
		return flagValue
	}
	return 0
}
