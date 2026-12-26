package cmdp

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneplanetgen"
)

var PlanetCommand = &clikit.Command{
	Name:    "planet",
	Summary: "Generate a procedural cube-sphere planet of LOD tiles with an ocean, biome splatmaps and a scene",
	Define:  definePlanet,
}

// PlanetResult is kiln gen kit planet's -json document.
type PlanetResult struct {
	clikit.Result
	OutDir   string                  `json:"outDir"`
	Scene    string                  `json:"scene"`
	Manifest string                  `json:"manifest"`
	Planet   sceneplanetgen.Manifest `json:"planet"`
}

func definePlanet(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	o := sceneplanetgen.DefaultOptions()
	var (
		noise      string
		atmosphere string
		outDir     string
		asJSON     bool
	)
	fs.Int64Var(&o.Seed, "seed", 0, "deterministic `seed` of the relief")
	fs.Float64Var(&o.Radius, "radius", o.Radius, "distance from the centre to the deepest ocean floor in `metres`")
	fs.Float64Var(&o.MaxElevation, "max-elevation", o.MaxElevation, "height of the highest peaks above -radius in `metres`")
	fs.IntVar(&o.Level, "level", o.Level, fmt.Sprintf("quadtree `level`: 2^level tiles along each cube face edge (0-%d)", sceneplanetgen.MaxLevel))
	fs.IntVar(&o.TileRes, "tile-res", o.TileRes, fmt.Sprintf("LOD0 `cells` along each tile edge, a power of two (%d-%d)", sceneplanetgen.MinTileRes, sceneplanetgen.MaxTileRes))
	fs.IntVar(&o.LODs, "lods", o.LODs, fmt.Sprintf("LOD `count` per tile, each half the resolution of the last (1-%d)", sceneplanetgen.MaxLODs))
	fs.StringVar(&noise, "noise", string(o.Noise), "relief `basis`: fbm, or ridged for fBm continents with ridged mountain ranges")
	fs.IntVar(&o.Octaves, "octaves", o.Octaves, fmt.Sprintf("noise octave `count` (1-%d)", sceneplanetgen.MaxOctaves))
	fs.Float64Var(&o.Frequency, "frequency", o.Frequency, "noise `features` per planet radius; higher makes more, smaller continents")
	fs.Float64Var(&o.Roughness, "roughness", o.Roughness, "fBm `gain` in [0, 1]: how much each finer octave adds")
	fs.Float64Var(&o.Ocean, "ocean", o.Ocean, fmt.Sprintf("`share` of the surface under the sea (0-%v; 0 for no ocean)", sceneplanetgen.MaxOcean))
	fs.Float64Var(&o.SeaLevel, "sea-level", o.SeaLevel, fmt.Sprintf("sea level as a `fraction` of -max-elevation above -radius (above 0, at most %v)", sceneplanetgen.MaxSeaLevel))
	fs.Float64Var(&o.Skirt, "skirt", 0, "skirt depth in `metres` hiding cracks between tiles at different LODs (0 sizes it from the widest crack the LOD chain opens)")
	fs.StringVar(&o.Rules, "rules", "", "comma-separated overrides of the biome layers seabed, sand, grass, desert, rock, snow and ice in kiln splat -rules grammar, where altitude is the fraction of -max-elevation and the only data map is latitude, 0 at the equator to 1 at the poles: `[name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:latitude>t|:latitude<t]`")
	fs.StringVar(&atmosphere, "atmosphere", "", "write Nishita sky parameters from a kiln render -sky-preset `preset` (noon, golden-hour, sunset, overcast or twilight) into the scene and manifest, the atmosphere scaled to the planet")
	fs.IntVar(&o.PreviewSize, "preview-size", o.PreviewSize, "width in `pixels` of the equirectangular biome preview map preview.png; its height is half")
	fs.StringVar(&outDir, "out-dir", "out/planet", "output `directory` for planet.scene.yaml, planet.json, preview.glb, preview.png, ocean.glb and tiles/")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("planet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("-out-dir cannot be empty")
		}
		n, err := sceneplanetgen.ParseNoise(noise)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		o.Noise = n
		if atmosphere != "" {
			sky, err := renderpasses.NishitaPresetOptions(atmosphere)
			if err != nil {
				return clikit.Usagef("-atmosphere: %v", err)
			}
			preset, _ := renderpasses.ParseNishitaPreset(atmosphere)
			o.Atmosphere = &sceneplanetgen.Atmosphere{
				Preset:       preset,
				SunElevation: sky.SunElevationDeg,
				SunAzimuth:   sky.SunAzimuthDeg,
				SunIntensity: sky.SunIntensity,
				SunDisc:      sky.SunDisc,
				AirDensity:   sky.AirDensity,
				DustDensity:  sky.DustDensity,
				OzoneDensity: sky.OzoneDensity,
			}
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		res, err := sceneplanetgen.Build(o)
		if err != nil {
			return err
		}
		if err := sceneplanetgen.Write(outDir, res); err != nil {
			return err
		}
		m := res.Manifest
		doc := PlanetResult{
			Result:   clikit.Result{Version: clikit.JSONVersion, Command: "planet", Diagnostics: []diag.Diagnostic{}},
			OutDir:   outDir,
			Scene:    filepath.Join(outDir, m.Scene),
			Manifest: filepath.Join(outDir, "planet.json"),
			Planet:   m,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated planet r=%.6g m (+%.6g m), %d tiles x %d LODs, ocean %.1f%%, skirt %.4g m, %d LOD0 triangles -> %s\n",
				m.Radius, m.MaxElevation, m.TileCount, m.LODCount, m.OceanCoverage*100, m.SkirtDepth, m.TotalTriangles, doc.Scene)
		})
	}
}
