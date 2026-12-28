package clitexpack

import (
	"cmp"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterrainfoliage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// terrainCommand generates a procedural or heightmap-driven 3D game terrain mesh with
// deterministic hydraulic droplet erosion, vertex colors, optional border skirt,
// and automatic RGBA splatmap and 16-bit heightmap PNG export.
var TerrainCommand = &cliassemble2.Command{
	Name:    "terrain",
	Summary: "Generate procedural terrain, from mountains to a crater, or terrain from a heightmap, with hydraulic erosion and game splatmap export",
	Define:  defineTerrain,
}

type TerrainResult struct {
	clicore.JSONResult
	File         string                         `json:"file,omitempty"`
	Bytes        int                            `json:"bytes,omitempty"`
	Meshes       int                            `json:"meshes"`
	Materials    int                            `json:"materials"`
	Splatmap     string                         `json:"splatmap,omitempty"`
	HeightmapOut string                         `json:"heightOut,omitempty"`
	Stats        sceneterraingen.TerrainStats   `json:"stats"`
	OutDir       string                         `json:"outDir,omitempty"`
	Export       *sceneterraingen.TerrainExport `json:"export,omitempty"`
	// HeightmapSource describes a -heightmap read as an elevation grid.
	HeightmapSource *sceneterraingen.TerrainHeightSource `json:"heightmapSource,omitempty"`
	// Maps lists the -maps files and how each was normalized.
	Maps []sceneterraingen.TerrainErosionMapStats `json:"maps,omitempty"`
	// Foliage describes the -foliage layers added to the export.
	Foliage *sceneterrainfoliage.Report `json:"foliage,omitempty"`
}

func defineTerrain(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		preset        string
		heightmapPath string
		heightmapRes  string
		seed          int64
		octaves       int
		scale         float64
		height        float64
		sizeStr       string
		resStr        string
		erode         int
		erodeRadius   int
		thermal       int
		talus         float64
		flattenSpec   string
		flattenBlend  float64
		skirt         float64
		skirtFlat     bool
		vertexColors  string
		uvScale       float64
		splatmapOut   string
		heightOut     string
		out           string
		exportFormat  string
		layerArray    bool
		outDir        string
		layerBiome    string
		layerRules    string
		weightMaps    bool
		collider      string
		mapsSpec      string
		mapsOut       string
		foliageSpec   string
		foliageBudget int
		asJSON        bool
	)

	fs.StringVar(&preset, "style", string(sceneterraingen.DefaultTerrainPreset),
		fmt.Sprintf("procedural terrain `style`: %s", strings.Join(sceneterraingen.TerrainPresets(), ", ")))
	fs.StringVar(&heightmapPath, "heightmap", "", terrainHeightmapUsage+" (overrides -style)")
	fs.StringVar(&heightmapRes, "heightmap-res", "", "samples `C` or CxR of a -heightmap .r16, .raw or .r32 file that is not square")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for noise and hydraulic erosion")
	fs.IntVar(&octaves, "octaves", sceneterraingen.DefaultTerrainOctaves, fmt.Sprintf("noise octave count `N` (1-%d)", sceneterraingen.MaxTerrainOctaves))
	fs.Float64Var(&scale, "scale", sceneterraingen.DefaultTerrainScale, "procedural noise frequency `scale` (> 0)")
	fs.Float64Var(&height, "height", sceneterraingen.DefaultTerrainHeight, "maximum terrain elevation in `metres` (> 0)")
	fs.StringVar(&sizeStr, "size", strconv.FormatFloat(sceneterraingen.DefaultTerrainSize, 'f', -1, 64), "world footprint `W` or WxD in metres (e.g. 64 or 64x32)")
	fs.StringVar(&resStr, "resolution", strconv.Itoa(sceneterraingen.DefaultTerrainRes), fmt.Sprintf("grid vertex resolution `N` or NxN (%d-%d per axis)", sceneterraingen.MinTerrainRes, sceneterraingen.MaxTerrainRes))
	fs.IntVar(&erode, "erode", 0, fmt.Sprintf("deterministic hydraulic erosion water droplets `N` (0-%d)", sceneterraingen.MaxTerrainErodeDroplets))
	fs.IntVar(&erodeRadius, "erode-radius", sceneterraingen.DefaultTerrainErodeRadius, fmt.Sprintf("Gaussian hydraulic erosion brush radius in `cells` (1-%d)", sceneterraingen.MaxTerrainErodeRadius))
	fs.IntVar(&thermal, "thermal", 0, fmt.Sprintf("thermal erosion passes `N` (0-%d) that slump slopes steeper than -talus into scree", sceneterraingen.MaxTerrainThermalIterations))
	fs.Float64Var(&talus, "talus", sceneterraingen.DefaultTerrainTalusAngle, fmt.Sprintf("steepest stable slope in `degrees` for -thermal (%g-%g)", sceneterraingen.MinTerrainTalusAngle, sceneterraingen.MaxTerrainTalusAngle))
	fs.StringVar(&flattenSpec, "flatten", "", "level gameplay pads `x,z,radius[,height]` in metres, separated by ';' (no height = mean elevation inside the pad)")
	fs.Float64Var(&flattenBlend, "flatten-blend", sceneterraingen.DefaultTerrainFlattenBlend, "smoothstep blend ring width in `metres` (>= 0) around each -flatten pad")
	fs.Float64Var(&skirt, "skirt", 0, "vertical border skirt wall depth in `metres` (>= 0) to hide chunk seams")
	fs.BoolVar(&skirtFlat, "skirt-flat", false, "end the skirt level, -skirt metres below height 0, instead of -skirt metres below the border, with UVs that run down it")
	fs.StringVar(&vertexColors, "vertex-colors", string(sceneterraingen.TerrainVertexColorsSplat), fmt.Sprintf("COLOR_0 `content`: splat (preview colours of the splat layers), biome (sand to snow by height within the terrain's relief, bare rock on slopes) or none; the splat weights are in %s either way", sceneterraingen.TerrainSplatAttribute))
	fs.Float64Var(&uvScale, "uv-scale", sceneterraingen.DefaultTerrainUVScale, "UV0 scale `factor` across the terrain (> 0; 1 maps [0,1] 1:1 to splatmap)")
	fs.StringVar(&splatmapOut, "splatmap", "", "optional output RGBA splatmap `.png` (R=grass, G=rock, B=sand, A=snow)")
	fs.StringVar(&heightOut, "height-out", "", "optional output 16-bit grayscale heightmap `.png`")
	fs.StringVar(&mapsSpec, "maps", "", fmt.Sprintf("also write erosion data maps as 16-bit grayscale PNGs at heightmap resolution: comma-separated `names` from %s, or all (flow, wear and deposition need -erode, talus -thermal)", strings.Join(sceneterraingen.TerrainErosionMapNames(), ", ")))
	fs.StringVar(&mapsOut, "maps-out", "", "path `prefix` for -maps files, written as <prefix>.<map>.png (default: -o without .glb, else <out-dir>/terrain)")
	fs.StringVar(&out, "o", "", "output `.glb` terrain file (required unless -engine is set)")
	fs.StringVar(&exportFormat, "engine", "", fmt.Sprintf("also export the terrain for an engine terrain system into -out-dir: `format` %s", strings.Join(sceneterraingen.TerrainExportFormats(), ", ")))
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -engine files")
	fs.StringVar(&layerBiome, "layer-biome", "", fmt.Sprintf("export layers from this kiln splat biome `preset` instead of grass, rock, sand and snow: %s", strings.Join(mediasprite.SplatBiomes(), ", ")))
	fs.StringVar(&layerRules, "layer-rules", "", "export layers from kiln splat rules, up to 8 (see kiln splat -rules), which may test this terrain's erosion maps: `[name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t|:map<t...]`")
	fs.BoolVar(&weightMaps, "weightmaps", false, "with -engine nsgo, write one grayscale weight map per layer instead of RGBA splat maps")
	fs.BoolVar(&layerArray, "layer-array", false, "with -engine, also write the layers' albedo, normal and ORM as texture array sheets (see kiln texarray), slice i for weight channel i; needs -layer-biome or -layer-rules with at most 4 layers")
	fs.StringVar(&foliageSpec, "foliage", "", fmt.Sprintf("with -engine nsgo, add NSGo Game foliage layers to the terrain file, each with a density map from its splat layers and erosion maps: a `preset` (%s) or a rules file (see kiln spec foliagerules); also writes a scene placing the terrain", strings.Join(sceneterrainfoliage.Presets(), ", ")))
	fs.IntVar(&foliageBudget, "foliage-budget", sceneterrainfoliage.DefaultBudget, "warn when -foliage places more than `N` instances at full density, counted with NSGo Game's own scatter")
	fs.StringVar(&collider, "collider", "", "with -engine nsgo, also write a scene whose terrain object has a collider3d of this `shape`: heightfield")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	noiseControls := defineTerrainNoiseFlags(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("terrain takes no positional arguments, got %d", len(args))
		}
		if out == "" && exportFormat == "" {
			return clicore.Usagef("terrain needs -o <out.glb> or -engine <format>")
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		exportOpts, err := parseTerrainExport(exportFormat, outDir, layerBiome, layerRules, weightMaps, collider, layerArray, foliageSpec)
		if err != nil {
			return err
		}
		foliage, err := parseTerrainFoliage(foliageSpec, foliageBudget, seed)
		if err != nil {
			return err
		}
		var foliageMaps []sceneterraingen.TerrainErosionMap
		if foliage != nil {
			foliageMaps = foliage.rules.Maps()
		}
		name := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		if out == "" {
			name = "terrain"
		}
		mapsPlan, err := parseTerrainMaps(mapsSpec, mapsOut, out, outDir, name, layerBiome, layerRules, foliageMaps, erode, thermal)
		if err != nil {
			return err
		}
		if splatmapOut != "" && !strings.EqualFold(filepath.Ext(splatmapOut), ".png") {
			return clicore.Usagef("-splatmap must end in .png, got %q", splatmapOut)
		}
		if heightOut != "" && !strings.EqualFold(filepath.Ext(heightOut), ".png") {
			return clicore.Usagef("-height-out must end in .png, got %q", heightOut)
		}

		resX, resZ, err := parseTerrainRes(resStr)
		if err != nil {
			return clicore.Usagef("-resolution: %v", err)
		}
		sizeX, sizeZ, err := parseTerrainSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-size: %v", err)
		}

		pads, err := sceneterraingen.ParseTerrainFlattenPads(flattenSpec)
		if err != nil {
			return clicore.Usagef("-flatten: %v", err)
		}

		if skirtFlat && skirt == 0 {
			return clicore.Usagef("-skirt-flat needs -skirt")
		}

		noise, err := noiseControls()
		if err != nil {
			return err
		}
		if err := clikit.CheckValue("vertex-colors", cmp.Or(vertexColors, string(sceneterraingen.TerrainVertexColorsSplat)), sceneterraingen.TerrainVertexColorModes()...); err != nil {
			return err
		}
		opts := sceneterraingen.TerrainOptions{
			Noise:         noise,
			Name:          name,
			Preset:        sceneterraingen.TerrainPreset(preset),
			ResX:          resX,
			ResZ:          resZ,
			SizeX:         sizeX,
			SizeZ:         sizeZ,
			Height:        height,
			Seed:          seed,
			Octaves:       octaves,
			Scale:         scale,
			ErodeDroplets: erode,
			ErodeRadius:   erodeRadius,
			SkirtDepth:    skirt,
			SkirtFlat:     skirtFlat,
			VertexColors:  sceneterraingen.TerrainVertexColors(vertexColors),
			UVScale:       uvScale,

			ThermalIterations: thermal,
			TalusAngle:        talus,
			FlattenPads:       pads,
			FlattenBlend:      flattenBlend,
			ErosionMaps:       mapsPlan.record,
		}

		var heightSource *sceneterraingen.TerrainHeightSource
		if heightmapPath != "" || heightmapRes != "" {
			hm, src, err := loadTerrainHeightmap(fs, heightmapPath, heightmapRes, &opts.Height, &opts.SizeX, &opts.SizeZ)
			if err != nil {
				return err
			}
			opts.Heightmap = hm
			opts.HeightmapPath = heightmapPath
			heightSource = src
		}

		res, err := sceneterraingen.BuildTerrain(opts)
		if err != nil {
			return err
		}

		var glbBytes []byte
		var meshes, materials int
		if out != "" {
			b, report, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
			if err != nil {
				return err
			}
			glbBytes, meshes, materials = b, report.Meshes, report.Materials
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}
		}
		var export *sceneterraingen.TerrainExport
		var foliageReport *sceneterrainfoliage.Report
		ds := []diag.Diagnostic{}
		if exportOpts != nil {
			exportOpts.Name = name
			var fds []diag.Diagnostic
			export, foliageReport, fds, err = writeTerrainExport(res, *exportOpts, outDir, layerBiome, layerRules, layerArray, foliage)
			if err != nil {
				return err
			}
			ds = append(ds, fds...)
		}

		if splatmapOut != "" {
			if err := os.MkdirAll(filepath.Dir(splatmapOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(splatmapOut, res.Splatmap); err != nil {
				return err
			}
		}
		if heightOut != "" {
			if err := os.MkdirAll(filepath.Dir(heightOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(heightOut, res.HeightImage); err != nil {
				return err
			}
		}

		mapStats, err := writeTerrainMaps(res.ErosionMaps, mapsPlan)
		if err != nil {
			return err
		}

		doc := TerrainResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "terrain",
				Diagnostics: ds,
			},
			File:         out,
			Bytes:        len(glbBytes),
			Meshes:       meshes,
			Materials:    materials,
			Splatmap:     splatmapOut,
			HeightmapOut: heightOut,
			Stats:        res.Stats,
			Export:       export,
			Maps:         mapStats,
			Foliage:      foliageReport,

			HeightmapSource: heightSource,
		}
		if export != nil {
			doc.OutDir = outDir
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s terrain (%dx%d, %.1fx%.1fx%.1f m, %d verts, %d tris",
				res.Stats.Preset, res.Stats.ResX, res.Stats.ResZ, res.Stats.SizeX, res.Stats.SizeZ, res.Stats.Height,
				res.Stats.Vertices, res.Stats.Triangles)
			if res.Stats.ErodeDroplets > 0 {
				fmt.Fprintf(w, ", %d droplets", res.Stats.ErodeDroplets)
			}
			if res.Stats.ThermalIterations > 0 {
				fmt.Fprintf(w, ", %d thermal passes at %g°", res.Stats.ThermalIterations, res.Stats.TalusAngle)
			}
			if n := len(res.Stats.FlattenPads); n > 0 {
				fmt.Fprintf(w, ", %d flatten pads", n)
			}
			if res.Stats.HasSkirt {
				fmt.Fprintf(w, ", skirt %.1f m", res.Stats.SkirtDepth)
			}
			if out != "" {
				fmt.Fprintf(w, ") -> %s (%d bytes)\n", out, len(glbBytes))
			} else {
				fmt.Fprintln(w, ")")
			}
			printTerrainHeightSource(w, heightSource)
			if splatmapOut != "" {
				fmt.Fprintf(w, "  splatmap -> %s\n", splatmapOut)
			}
			if heightOut != "" {
				fmt.Fprintf(w, "  heightmap -> %s\n", heightOut)
			}
			for _, m := range mapStats {
				fmt.Fprintf(w, "  %s map (%s, max %g %s) -> %s\n", m.Name, m.Normalization, m.Max, m.Unit, m.File)
			}
			if export != nil {
				fmt.Fprintf(w, "  %s export (%dx%d heightmap", export.Format, export.Resolution[0], export.Resolution[1])
				if export.Resampled {
					fmt.Fprintf(w, ", resampled from %dx%d", export.SourceResolution[0], export.SourceResolution[1])
				}
				fmt.Fprintf(w, ", %d layers) -> %s\n", len(export.Layers), outDir)
				for _, f := range export.Files {
					fmt.Fprintf(w, "    %s\n", f.Name)
				}
				if la := export.LayerArray; la != nil {
					fmt.Fprintf(w, "    layer array slices: %s\n", strings.Join(la.Layers, ", "))
				}
				if fr := foliageReport; fr != nil {
					fmt.Fprintf(w, "  %s foliage: %d instances (budget %d)\n", fr.Rules, fr.Instances, fr.Budget)
					for _, l := range fr.Layers {
						fmt.Fprintf(w, "    %s: %d instances of %s, density map coverage %.3f\n", l.Name, l.Instances+l.Placed, l.Mesh, l.Coverage)
					}
				}
			}
		})
	}
}

func parseTerrainRes(s string) (int, int, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if a, b, ok := strings.Cut(s, "x"); ok {
		rx, err1 := strconv.Atoi(strings.TrimSpace(a))
		rz, err2 := strconv.Atoi(strings.TrimSpace(b))
		if err1 != nil || err2 != nil {
			return 0, 0, fmt.Errorf("want N or NxN with integers, got %q", s)
		}
		return rx, rz, nil
	}
	r, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want N or NxN with integers, got %q", s)
	}
	return r, r, nil
}

func parseTerrainSize(s string) (float64, float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if a, b, ok := strings.Cut(s, "x"); ok {
		sx, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
		sz, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if err1 != nil || err2 != nil {
			return 0, 0, fmt.Errorf("want W or WxD with numbers, got %q", s)
		}
		return sx, sz, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("want W or WxD with numbers, got %q", s)
	}
	return v, v, nil
}

// terrainHeightmapUsage describes the -heightmap files kiln terrain and kiln terraintile read.
const terrainHeightmapUsage = "external heightmap `file`: 8/16-bit grayscale .png, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr"

// loadTerrainHeightmap reads -heightmap. An elevation grid in metres sets the height to its relief unless -height is given, and the footprint to its cell size times its samples unless -size is given, so a DEM keeps its real proportions.
func loadTerrainHeightmap(fs *flag.FlagSet, path, resFlag string, height, sizeX, sizeZ *float64) (image.Image, *sceneterraingen.TerrainHeightSource, error) {
	if path == "" {
		return nil, nil, clicore.Usagef("-heightmap-res needs -heightmap")
	}
	cols, rows, err := sceneterraingen.ParseTerrainHeightmapRes(path, resFlag)
	if err != nil {
		return nil, nil, clicore.Usagef("%v", err)
	}
	img, src, err := sceneterraingen.LoadTerrainHeightmap(path, cols, rows)
	if err != nil {
		return nil, nil, err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if r := src.Relief(); r > 0 && !set["height"] {
		*height = r
	}
	if x, z, ok := src.Footprint(); ok && src.Metric && !set["size"] {
		*sizeX, *sizeZ = x, z
	}
	return img, src, nil
}

func printTerrainHeightSource(w io.Writer, src *sceneterraingen.TerrainHeightSource) {
	if src == nil {
		return
	}
	fmt.Fprintf(w, "  heightmap %s %dx%d", src.Format, src.Resolution[0], src.Resolution[1])
	if src.Metric {
		fmt.Fprintf(w, ", %g to %g m", src.MinHeight, src.MaxHeight)
	}
	if len(src.CellSize) == 2 {
		fmt.Fprintf(w, ", cells %g x %g m", src.CellSize[0], src.CellSize[1])
	}
	if src.FilledVoids > 0 {
		fmt.Fprintf(w, ", %d voids filled", src.FilledVoids)
	}
	fmt.Fprintln(w)
}
