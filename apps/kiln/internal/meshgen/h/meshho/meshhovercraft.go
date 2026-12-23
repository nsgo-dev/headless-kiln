package meshho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhovercraftCommand = &clikit.Command{
	Name:    "meshhovercraft",
	Summary: "Generate procedural amphibious hovercraft and repulsor skiff GLBs (military, rescue, swamp, ferry, scifi, patrol, landing-craft, passenger-ferry)",
	Define:  mhvcDefine,
}

type mhvcResult struct {
	clikit.Result
	authormeshhydrant.MeshHovercraftReport
}

func mhvcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHovercraftOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		skirtHeight float64
		fanCount    int
		segments    int
		seed        int64
		hullColor   string
		skirtColor  string
		glassColor  string
		accentColor string
		asJSON      bool
		own         mhvcrFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "hovercraft `preset`: military, rescue, swamp, ferry, scifi, or one of "+strings.Join(mhvcrPresetNames, ", ")+", the coast-guard patrol hovercraft, the olive-drab assault landing craft and the civilian passenger ferry")
	fs.Float64Var(&length, "length", defaults.Length, "overall `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (0 uses preset default)")
	fs.Float64Var(&skirtHeight, "skirt-height", defaults.SkirtHeight, "air-cushion skirt `height` in meters (0 uses preset default)")
	fs.IntVar(&fanCount, "fan-count", defaults.FanCount, "number of rear propulsion `fans` or thrusters (1..4, 0 uses preset default)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for shrouds and skirt (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "painted hull and superstructure `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&skirtColor, "skirt-color", defaults.SkirtColor, "pleated rubber skirt `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted cabin glass `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "trim stripe and emissive accent `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hovercraft takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hovercraft needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mhvcrPresets[preset]; ok {
			return mhvcrRun(a, set, mhvcrArgs{preset: preset, width: width, length: length, height: height, seed: seed, out: outPath, asJSON: asJSON, own: own})
		}
		for _, name := range mhvcrOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset %s only", name, strings.Join(mhvcrPresetNames, ", "))
			}
		}
		switch preset {
		case "military", "rescue", "swamp", "ferry", "scifi":
		default:
			return clikit.Usagef("-preset must be military, rescue, swamp, ferry, scifi, or %s, got %q", strings.Join(mhvcrPresetNames, ", "), preset)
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
		if math.IsNaN(skirtHeight) || math.IsInf(skirtHeight, 0) || skirtHeight < 0 {
			return clikit.Usagef("-skirt-height must be finite and >= 0, got %v", skirtHeight)
		}
		if fanCount < 0 || fanCount > 4 {
			return clikit.Usagef("-fan-count must be 0 or in [1, 4], got %d", fanCount)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshHovercraftOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			SkirtHeight: skirtHeight,
			FanCount:    fanCount,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			SkirtColor:  skirtColor,
			GlassColor:  glassColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshhydrant.WriteMeshHovercraftGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhvcResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshhovercraft"},
			MeshHovercraftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, skirt=%.2fm, fans=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.SkirtHeight,
				rep.FanCount, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
