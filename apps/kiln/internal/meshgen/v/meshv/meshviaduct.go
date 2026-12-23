package meshv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshviaductCommand = &clikit.Command{
	Name:    "meshviaduct",
	Summary: "Generate procedural modular viaduct and elevated guideway GLBs (railway, highway, truss, ruined, maglev)",
	Define:  mvdcDefine,
}

type mvdcResult struct {
	clikit.Result
	authormeshweld.MeshViaductReport
}

func mvdcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshViaductOptions()
	var (
		outPath     string
		preset      string
		spans       int
		spanLength  float64
		height      float64
		deckWidth   float64
		curveAngle  float64
		damage      float64
		segments    int
		seed        int64
		stoneColor  string
		deckColor   string
		metalColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "viaduct `preset`: railway, highway, truss, ruined, or maglev")
	fs.IntVar(&spans, "spans", defaults.Spans, "number of modular `spans` (1..12)")
	fs.Float64Var(&spanLength, "span-length", defaults.SpanLength, "length of each span in `meters` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "viaduct deck `height` above ground in meters (> 0)")
	fs.Float64Var(&deckWidth, "deck-width", defaults.DeckWidth, "deck `width` in meters (> 0)")
	fs.Float64Var(&curveAngle, "curve-angle", defaults.CurveAngle, "total horizontal curve `angle` in degrees (-120..120)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "weathering and fracture `intensity` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch and curve tessellation `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "masonry or concrete structure `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "asphalt, ballast, or composite deck `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "steel rails, trusses, guardrails, and poles `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive lamp or maglev track `color` in #RRGGBB hex (preset default if empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh viaduct takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh viaduct needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "railway", "highway", "truss", "ruined", "maglev":
		default:
			return clikit.Usagef("-preset must be railway, highway, truss, ruined, or maglev, got %q", preset)
		}

		if spans < 1 || spans > 12 {
			return clikit.Usagef("-spans must be in [1, 12], got %d", spans)
		}
		if math.IsNaN(spanLength) || math.IsInf(spanLength, 0) || spanLength <= 0 {
			return clikit.Usagef("-span-length must be finite and > 0, got %v", spanLength)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(deckWidth) || math.IsInf(deckWidth, 0) || deckWidth <= 0 {
			return clikit.Usagef("-deck-width must be finite and > 0, got %v", deckWidth)
		}
		if math.IsNaN(curveAngle) || math.IsInf(curveAngle, 0) || curveAngle < -120 || curveAngle > 120 {
			return clikit.Usagef("-curve-angle must be in [-120, 120], got %v", curveAngle)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return clikit.Usagef("-damage must be in [0, 1], got %v", damage)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshweld.MeshViaductOptions{
			Preset:      preset,
			Spans:       spans,
			SpanLength:  spanLength,
			Height:      height,
			DeckWidth:   deckWidth,
			CurveAngle:  curveAngle,
			Damage:      damage,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			DeckColor:   deckColor,
			MetalColor:  metalColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshweld.WriteMeshViaductGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvdcResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshviaduct"},
			MeshViaductReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, spans=%d, spanLength=%.2f, height=%.2f, deckWidth=%.2f, curve=%.1f, damage=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Spans, rep.SpanLength, rep.Height, rep.DeckWidth, rep.CurveAngle, rep.Damage, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
