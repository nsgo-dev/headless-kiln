package meshdr

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// meshdroneCommand generates procedural sci-fi and modern flying UAVs and drones
// (quadcopter, hover orb, cargo hexacopter, combat gun-drone, stealth wing) as GLB assets.
var MeshdroneCommand = &clikit.Command{
	Name:    "meshdrone",
	Summary: "Generate procedural quadcopter, hover orb, cargo hexacopter, combat gun-drone, stealth wing, cinema quadcopter, recon quadcopter and parcel hexacopter UAVs as GLB",
	Define:  mdrnDefine,
}

type mdrnResult struct {
	clikit.Result
	Style       string         `json:"style"`
	Span        float64        `json:"span"`
	RotorAngle  float64        `json:"rotorAngle"`
	Glow        bool           `json:"glow"`
	Rotors      int            `json:"rotors"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

func mdrnDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out        string
		style      string
		span       float64
		rotorAngle float64
		glow       bool
		hullColor  string
		trimColor  string
		glowColor  string
		seed       int64
		asJSON     bool
		quad       mdrnqFlags
	)

	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", string(authormeshfiretruck.DefaultDroneStyle),
		fmt.Sprintf("drone `style`: %s, or cinema, recon, or cargo for the cinema heavy-lift quadcopter, tactical recon quadcopter and parcel delivery hexacopter, which take -width, -depth and -height instead of -span", strings.Join(authormeshfiretruck.DroneStyleNames(), ", ")))
	fs.Float64Var(&span, "span", authormeshfiretruck.DefaultDroneSpan,
		fmt.Sprintf("overall wing or rotor-tip span in `metres` (%v..%v)", authormeshfiretruck.MinDroneSpan, authormeshfiretruck.MaxDroneSpan))
	fs.Float64Var(&rotorAngle, "rotor-angle", 0,
		"propeller blade rotation `degrees` for baking spinning frames")
	fs.BoolVar(&glow, "glow", true,
		"enable emissive glow on camera scanner eyes and navigation LEDs")
	fs.StringVar(&hullColor, "hull-color", "",
		"optional `#RRGGBB` sRGB override for the painted composite hull material")
	fs.StringVar(&trimColor, "trim-color", "",
		"optional `#RRGGBB` sRGB override for carbon/metal arms, rotors and hardware")
	fs.StringVar(&glowColor, "glow-color", "",
		"optional `#RRGGBB` sRGB override for emissive sensor eyes and navigation LEDs")
	fs.Int64Var(&seed, "seed", authormeshfiretruck.DefaultDroneSeed,
		"deterministic RNG `seed` for subtle mechanical variation")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")
	quad.define(fs)

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh drone takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh drone needs -o <out.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if s := strings.ToLower(strings.TrimSpace(style)); slices.Contains(mdrnqStyles, s) {
			return mdrnqRun(a, set, mdrnqArgs{
				style: s, spin: rotorAngle, lit: glow, seed: seed, out: strings.TrimSpace(out), asJSON: asJSON, flags: quad,
			})
		}
		for _, name := range mdrnqOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style cinema, recon, or cargo only", name)
			}
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spanExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "span" {
				spanExplicit = true
			}
		})
		if spanExplicit && span <= 0 {
			return clikit.Usagef("-span must be positive, got %v", span)
		}

		opts := authormeshfiretruck.DroneOptions{
			Style:      authormeshfiretruck.DroneStyle(style),
			Span:       span,
			RotorAngle: rotorAngle,
			Glow:       glow,
			HullColor:  hullColor,
			TrimColor:  trimColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}

		rep, err := authormeshfiretruck.WriteMeshDroneGLB(out, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh drone:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mdrnResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshdrone",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       string(rep.Style),
			Span:        rep.Span,
			RotorAngle:  rep.RotorAngle,
			Glow:        rep.Glow,
			Rotors:      rep.Rotors,
			Seed:        rep.Seed,
			File:        rep.File,
			Bytes:       rep.Bytes,
			Meshes:      rep.Meshes,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Materials:   rep.Materials,
			Bounds:      rep.Bounds,
			HasUVs:      rep.HasUVs,
			HasTangents: rep.HasTangents,
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s drone (span %.2fm, rotor-angle %.1fdeg, %d verts, %d tris, glow=%v) -> %s (%d bytes)\n",
				rep.Style, rep.Span, rep.RotorAngle, rep.Vertices, rep.Triangles, rep.Glow, rep.File, rep.Bytes)
		})
	}
}
