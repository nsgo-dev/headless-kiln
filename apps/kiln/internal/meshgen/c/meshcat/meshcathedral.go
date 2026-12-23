package meshcat

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcathedralCommand = &clikit.Command{
	Name:    "meshcathedral",
	Summary: "Generate procedural cathedral and abbey landmark GLBs (gothic, romanesque, byzantine, ruined, sanctum)",
	Define:  mcthDefine,
}

type mcthResult struct {
	clikit.Result
	authormeshchest.MeshCathedralReport
}

func mcthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshCathedralOptions()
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
			return clikit.Usagef("gen mesh cathedral takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cathedral needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "gothic", "romanesque", "byzantine", "ruined", "sanctum":
		default:
			return clikit.Usagef("-preset must be gothic, romanesque, byzantine, ruined, or sanctum, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(naveHeight) || math.IsInf(naveHeight, 0) || naveHeight <= 0 {
			return clikit.Usagef("-nave-height must be finite and > 0, got %v", naveHeight)
		}
		if math.IsNaN(spireHeight) || math.IsInf(spireHeight, 0) || spireHeight <= 0 {
			return clikit.Usagef("-spire-height must be finite and > 0, got %v", spireHeight)
		}
		if spireHeight < naveHeight {
			return clikit.Usagef("-spire-height (%v) must be >= -nave-height (%v)", spireHeight, naveHeight)
		}
		if bays < 2 || bays > 12 {
			return clikit.Usagef("-bays must be in [2, 12], got %d", bays)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshchest.MeshCathedralOptions{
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

		rep, err := authormeshchest.WriteMeshCathedralGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcthResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshcathedral"},
			MeshCathedralReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.1f, width=%.1f, naveHeight=%.1f, spireHeight=%.1f, bays=%d, buttresses=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.NaveHeight, rep.SpireHeight, rep.Bays, rep.Buttresses, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
