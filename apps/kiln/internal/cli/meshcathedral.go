package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcathedralCommand = &command{
	name:    "meshcathedral",
	summary: "Generate procedural cathedral and abbey landmark GLBs (gothic, romanesque, byzantine, ruined, sanctum)",
	define:  mcthDefine,
}

type mcthResult struct {
	result
	author.MeshCathedralReport
}

func mcthDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCathedralOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		naveHeight  float64
		spireHeight float64
		bays        int
		buttresses  bool
		segments    int
		stoneColor  string
		roofColor   string
		glassColor  string
		trimColor   string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "cathedral `preset`: gothic, romanesque, byzantine, ruined, or sanctum")
	fs.Float64Var(&length, "length", defaults.Length, "overall nave `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "nave and aisle `width` in meters (> 0)")
	fs.Float64Var(&naveHeight, "nave-height", defaults.NaveHeight, "main nave wall `height` in meters (> 0)")
	fs.Float64Var(&spireHeight, "spire-height", defaults.SpireHeight, "tallest spire or dome finial `height` in meters (>= nave-height)")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of nave structural `bays` (2..12)")
	fs.BoolVar(&buttresses, "buttresses", defaults.Buttresses, "add lateral flying buttresses or wall pilasters")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` for arches, domes, and rose windows (8..48)")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "masonry stone `color` in #RRGGBB hex (empty uses preset palette)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "pitched roof and spire `color` in #RRGGBB hex (empty uses preset palette)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "stained-glass window `color` in #RRGGBB hex (empty uses preset palette)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "timber door and iron finial `color` in #RRGGBB hex (empty uses preset palette)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering, rubble, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcathedral takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcathedral needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "gothic", "romanesque", "byzantine", "ruined", "sanctum":
		default:
			return usagef("-preset must be gothic, romanesque, byzantine, ruined, or sanctum, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(naveHeight) || math.IsInf(naveHeight, 0) || naveHeight <= 0 {
			return usagef("-nave-height must be finite and > 0, got %v", naveHeight)
		}
		if math.IsNaN(spireHeight) || math.IsInf(spireHeight, 0) || spireHeight <= 0 {
			return usagef("-spire-height must be finite and > 0, got %v", spireHeight)
		}
		if spireHeight < naveHeight {
			return usagef("-spire-height (%v) must be >= -nave-height (%v)", spireHeight, naveHeight)
		}
		if bays < 2 || bays > 12 {
			return usagef("-bays must be in [2, 12], got %d", bays)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshCathedralOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			NaveHeight:  naveHeight,
			SpireHeight: spireHeight,
			Bays:        bays,
			Buttresses:  buttresses,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			GlassColor:  glassColor,
			TrimColor:   trimColor,
		}

		rep, err := author.WriteMeshCathedralGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcthResult{
			result:              result{Version: jsonVersion, Command: "meshcathedral"},
			MeshCathedralReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, length=%.1f, width=%.1f, naveHeight=%.1f, spireHeight=%.1f, bays=%d, buttresses=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.NaveHeight, rep.SpireHeight, rep.Bays, rep.Buttresses, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
