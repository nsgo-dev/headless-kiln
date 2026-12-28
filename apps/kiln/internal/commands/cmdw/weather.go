package cmdw

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// weatherCommand generates procedural game weather volume and atmospheric VFX meshes as GLB.
var WeatherCommand = &clikit.Command{
	Name:    "weather",
	Summary: "Generate procedural game weather volume and atmospheric VFX meshes",
	Define:  defineWeather,
}

type weatherResult struct {
	clikit.Result
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	Meshes    int    `json:"meshes"`
	Materials int    `json:"materials"`
	scenevfx.WeatherFXStats
}

func defineWeather(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		weatherType string
		radius      float64
		height      float64
		density     float64
		windTilt    float64
		colorHex    string
		emissive    float64
		withTexture bool
		seed        int64
		windColors  bool
		out         string
		asJSON      bool
	)

	fs.StringVar(&weatherType, "type", "", "weather VFX `type`: rain-sheets, snow-drift, sandstorm-dust, falling-leaves, ash-embers, lightning-bolt, fog-cards or god-rays (required)")
	fs.Float64Var(&radius, "radius", 0, "weather volume radius in `metres` (defaults per type)")
	fs.Float64Var(&height, "height", 0, "weather volume height in `metres` (defaults per type)")
	fs.Float64Var(&density, "density", scenevfx.DefaultWeatherDensity, "density `multiplier` (> 0)")
	fs.Float64Var(&windTilt, "wind-tilt", 0, "wind or shaft tilt angle in `degrees` in [-75, 75] (defaults per type)")
	fs.StringVar(&colorHex, "color", "", "sRGB tint color `#rrggbb` (defaults per type)")
	fs.Float64Var(&emissive, "emissive", 0, "emissive intensity `multiplier` (>= 0, defaults per type)")
	fs.BoolVar(&withTexture, "with-texture", false, "embed procedural alpha streak/flake/ray PNG texture in the GLB")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultWeatherSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&windColors, "wind-colors", false, "with -type snow-drift or falling-leaves, write each card's drift phase into COLOR_0 (B, in place of the tint's), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("weather takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(weatherType) == "" {
			return clikit.Usagef("weather needs -type rain-sheets|snow-drift|sandstorm-dust|falling-leaves|ash-embers|lightning-bolt|fog-cards|god-rays")
		}
		if err := clikit.CheckValue("type", weatherType, scenevfx.WeatherTypeRainSheets, scenevfx.WeatherTypeSnowDrift, scenevfx.WeatherTypeSandstormDust, scenevfx.WeatherTypeFallingLeaves,
			scenevfx.WeatherTypeAshEmbers, scenevfx.WeatherTypeLightningBolt, scenevfx.WeatherTypeFogCards, scenevfx.WeatherTypeGodRays); err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("weather needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scenevfx.WeatherFXSpec{
			Type:        weatherType,
			Density:     density,
			Color:       colorHex,
			WithTexture: withTexture,
			Seed:        seed,
			WindColors:  windColors,
		}
		if set["radius"] {
			spec.Radius = radius
		}
		if set["height"] {
			spec.Height = height
		}
		if set["wind-tilt"] {
			v := windTilt
			spec.WindTiltDeg = &v
		}
		if set["emissive"] {
			v := emissive
			spec.Emissive = &v
		}

		builtScene, stats, err := scenevfx.BuildWeatherFX(spec)
		if err != nil {
			return err
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := weatherResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "weather",
				Diagnostics: []diag.Diagnostic{},
			},
			File:           out,
			Bytes:          len(glbBytes),
			Meshes:         report.Meshes,
			Materials:      report.Materials,
			WeatherFXStats: stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s weather (%d verts, %d tris, blend=%s, scrollUV=[%.2f,%.2f], texture=%v) -> %s (%d bytes)\n",
				stats.Type, stats.Vertices, stats.Triangles, stats.BlendMode, stats.ScrollUV[0], stats.ScrollUV[1], stats.HasTexture, out, len(glbBytes))
		})
	}
}
