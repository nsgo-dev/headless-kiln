package cliassemble3

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var ProbesCommand = &cliassemble2.Command{
	Name:    "probes",
	OutExts: []string{".json", ""},
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Place a 3D GI light-probe grid over a level and bake deterministic L2 SH9 irradiance (.json and optional debug .glb); with -reflection, also place and bake reflection probes into scene data; kiln bake makes lightmaps and a light-probe grid together",
	Define:  defineProbes,
}

func defineProbes(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		debugGLB    string
		spacing     float64
		gridRaw     string
		minRaw      string
		maxRaw      string
		pruneInside bool
		floorOffset float64
		samples     int
		bounces     int
		skyPreset   string
		probeRadius float64
		assetRoot   string
		jsonOut     bool
		reflection  string
		roomsFrom   string
		cell        float64
		boxProj     bool
		cubeSize    int
		cubeFormat  string
		writeScene  bool
	)
	fs.StringVar(&outPath, "o", "", "output engine-ready probe grid JSON `file`; with -reflection, the directory of the baked cubemaps and light probe data")
	fs.StringVar(&debugGLB, "debug-glb", "", "export a visual debug `.glb` placing SH9-tinted spheres at every probe location")
	fs.Float64Var(&spacing, "spacing", scenepyramid.DefaultProbeSpacing, "3D probe grid spacing in `metres`")
	fs.StringVar(&gridRaw, "grid", "", "explicit probe grid counts `nx,ny,nz` (overrides -spacing)")
	fs.StringVar(&minRaw, "min", "", "explicit minimum world-space volume corner `x,y,z` (defaults to scene bounds)")
	fs.StringVar(&maxRaw, "max", "", "explicit maximum world-space volume corner `x,y,z` (defaults to scene bounds)")
	fs.BoolVar(&pruneInside, "prune-inside", true, "prune probes buried inside solid walls or beneath terrain")
	fs.Float64Var(&floorOffset, "floor-offset", 0, "snap probes to this height in `metres` above walkable floors (0 disables floor snapping)")
	fs.IntVar(&samples, "samples", scenepyramid.DefaultProbeSamples, "deterministic Fibonacci-sphere rays traced per probe")
	fs.IntVar(&bounces, "bounces", scenepyramid.DefaultProbeBounces, "indirect diffuse GI bounce count (0=sky+emissive, 1=direct lit albedo bounce, >=2=multi-bounce radiosity)")
	fs.StringVar(&skyPreset, "sky-preset", "", "Nishita physical sky `preset` (noon, golden-hour, sunset, overcast or twilight) for sky rays and sun bounce")
	fs.Float64Var(&probeRadius, "probe-radius", 0, "debug sphere radius in `metres` for -debug-glb (0 auto-scales from spacing)")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&reflection, "reflection", "", "also place and bake reflection probes: `placement` rooms (one per kiln portal room), cells (a -cell grid over the level, skipping cells without geometry) or auto (rooms with -rooms-from, else cells)")
	fs.StringVar(&roomsFrom, "rooms-from", "", "kiln portal -o graph `file` whose rooms place the reflection probes (rooms without it builds the graph with kiln portal's defaults)")
	fs.Float64Var(&cell, "cell", scenelighting.DefaultReflectionCell, "reflection probe cell edge in `metres` for cells placement")
	fs.BoolVar(&boxProj, "box-projection", false, "parallax-correct cells placement reflections against their cell box (rooms placement always does)")
	fs.IntVar(&cubeSize, "size", 128, "reflection cubemap face edge in `texels`, 1 to 1024")
	fs.StringVar(&cubeFormat, "format", "hdr", "reflection cubemap `format`: hdr (Radiance 6x1 strip the scene's reflectionProbe names; NSGo Game prefilters it on load) or ktx2 (RGBA16F cube of the prefiltered mips)")
	fs.BoolVar(&writeScene, "write-scene", false, "add a reflectionProbe object per baked probe and the light probe grid as lightProbeGrid data to the scene file, replacing the objects an earlier run added")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if reflection == "" {
			var needs []string
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "rooms-from", "cell", "box-projection", "size", "format", "write-scene":
					needs = append(needs, "-"+f.Name)
				}
			})
			if len(needs) > 0 {
				return clicore.Usagef("%s needs -reflection", strings.Join(needs, ", "))
			}
		} else {
			switch reflection {
			case "auto", "rooms", "cells":
			default:
				return clicore.Usagef("-reflection must be auto, rooms or cells, got %q", reflection)
			}
			if outPath == "" {
				return clicore.Usagef("-reflection needs -o, the directory of the baked cubemaps")
			}
			if err := clikit.CheckFolderFlag("o", outPath); err != nil {
				return err
			}
			if cubeSize < 1 || cubeSize > sceneformat.MaxReflectionProbeResolution {
				return clicore.Usagef("-size must be between 1 and %d, got %d", sceneformat.MaxReflectionProbeResolution, cubeSize)
			}
			if cubeFormat != "hdr" && cubeFormat != "ktx2" {
				return clicore.Usagef("-format must be hdr or ktx2, got %q", cubeFormat)
			}
			if math.IsNaN(cell) || math.IsInf(cell, 0) || cell <= 0 {
				return clicore.Usagef("-cell must be > 0, got %v", cell)
			}
			if roomsFrom != "" && reflection == "cells" {
				return clicore.Usagef("-rooms-from places rooms; drop it or use -reflection rooms or auto")
			}
			if floorOffset > 0 {
				return clicore.Usagef("-floor-offset moves probes off the lattice a scene's lightProbeGrid needs; drop it with -reflection")
			}
			if writeScene && cubeFormat != "hdr" {
				return clicore.Usagef("-write-scene needs -format hdr: a scene's reflectionProbe cubemap is a Radiance .hdr strip")
			}
			if writeScene && clispatial.IsModelFile(args[0]) {
				return clicore.Usagef("-write-scene needs a scene, not a model")
			}
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing <= 0 {
			return clicore.Usagef("-spacing must be > 0, got %v", spacing)
		}
		if math.IsNaN(floorOffset) || math.IsInf(floorOffset, 0) || floorOffset < 0 {
			return clicore.Usagef("-floor-offset must be >= 0, got %v", floorOffset)
		}
		if samples < 1 || samples > scenepyramid.MaxProbeSamples {
			return clicore.Usagef("-samples must be between 1 and %d, got %d", scenepyramid.MaxProbeSamples, samples)
		}
		if bounces < 0 || bounces > scenepyramid.MaxProbeBounces {
			return clicore.Usagef("-bounces must be between 0 and %d, got %d", scenepyramid.MaxProbeBounces, bounces)
		}
		if math.IsNaN(probeRadius) || math.IsInf(probeRadius, 0) || probeRadius < 0 {
			return clicore.Usagef("-probe-radius must be >= 0, got %v", probeRadius)
		}
		if debugGLB != "" && !strings.EqualFold(filepath.Ext(debugGLB), ".glb") {
			return clicore.Usagef("-debug-glb expects a .glb output path, got %q", debugGLB)
		}

		if outPath != "" && reflection == "" && !strings.EqualFold(filepath.Ext(outPath), ".json") {
			return clicore.Usagef("-o %q must end with .json", outPath)
		}

		opts := scenepyramid.ProbeGridOptions{
			Spacing:     spacing,
			PruneInside: pruneInside,
			FloorOffset: floorOffset,
			Samples:     samples,
			Bounces:     bounces,
		}
		if strings.TrimSpace(gridRaw) != "" {
			g, err := climesh.ParseProbeGrid3Flag("-grid", gridRaw)
			if err != nil {
				return err
			}
			opts.Grid = g
		}
		if strings.TrimSpace(minRaw) != "" {
			v, err := climesh.ParseVec3Flag("-min", minRaw)
			if err != nil {
				return err
			}
			opts.Min = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			opts.HasMin = true
		}
		if strings.TrimSpace(maxRaw) != "" {
			v, err := climesh.ParseVec3Flag("-max", maxRaw)
			if err != nil {
				return err
			}
			opts.Max = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			opts.HasMax = true
		}

		normPreset := ""
		if strings.TrimSpace(skyPreset) != "" {
			p, err := renderpasses.ParseNishitaPreset(skyPreset)
			if err != nil {
				return clicore.Usagef("-sky-preset: %v", err)
			}
			normPreset = p
			nOpts, err := renderpasses.NishitaPresetOptions(p)
			if err != nil {
				return clicore.Usagef("-sky-preset: %v", err)
			}
			skyRes, err := renderpasses.GenerateNishitaSky(nOpts, 128, 64)
			if err != nil {
				return err
			}
			opts.SkySampler = climesh.MakeEquirectSkySampler(skyRes.Image)
			if skyRes.SunIntensity > 0 {
				opts.ExtraDirectionalLights = append(opts.ExtraDirectionalLights, scenepyramid.ProbeDirectionalLight{
					Direction: [3]float64{
						float64(skyRes.LightDirection[0]),
						float64(skyRes.LightDirection[1]),
						float64(skyRes.LightDirection[2]),
					},
					Color: [3]float64{
						float64(skyRes.SunColor[0]),
						float64(skyRes.SunColor[1]),
						float64(skyRes.SunColor[2]),
					},
					Intensity: float64(skyRes.SunIntensity),
				})
			}
		}

		inPath := args[0]
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			err error
		)
		if clispatial.IsModelFile(inPath) {
			sc, ds, _, err = clispatial.LoadModelFile(inPath, clicore.ModelVars{})
		} else {
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := climesh.ProbesResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "probes", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			DebugGLB:   debugGLB,
			SkyPreset:  normPreset,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		pg, err := sceneprop.BuildProbeGrid(sc, opts)
		if err != nil {
			return err
		}

		if outPath != "" && reflection == "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(pg); err != nil {
				return fmt.Errorf("encode probes json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if debugGLB != "" {
			glbBytes, err := sceneprop.EncodeProbeGridGLB(pg, probeRadius)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(debugGLB, glbBytes); err != nil {
				return err
			}
		}

		rep.Probes = len(pg.Probes)
		rep.Grid = pg.Grid
		rep.Spacing = pg.Spacing
		rep.Samples = pg.Samples
		rep.Bounces = pg.Bounces
		rep.Stats = pg.Stats
		rep.ProbeGrid = pg

		if reflection != "" {
			if err := a.BakeReflectionProbes(&rep, sc, pg, inPath, assetRoot, climesh.ReflectionRun{
				Mode: reflection, RoomsFrom: roomsFrom, Cell: cell, BoxProjection: boxProj,
				Size: cubeSize, Format: cubeFormat, Dir: outPath, WriteScene: writeScene,
			}); err != nil {
				return err
			}
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "probes: %d baked (%d candidates, %d pruned inside, grid %dx%dx%d, spacing %.2fm, %d samples, %d bounce(s))\n",
				len(pg.Probes), pg.Stats.Candidates, pg.Stats.PrunedInside,
				pg.Grid[0], pg.Grid[1], pg.Grid[2], pg.Spacing, pg.Samples, pg.Bounces)
			if outPath != "" && reflection == "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if debugGLB != "" {
				fmt.Fprintf(w, "wrote %s\n", debugGLB)
			}
			if reflection != "" {
				fmt.Fprintf(w, "reflection probes: %d placed by %s, %dpx %s\n", len(rep.ReflectionProbes), rep.Reflection, cubeSize, cubeFormat)
				for _, p := range rep.ReflectionProbes {
					fmt.Fprintf(w, "wrote %s (%s)\n", p.File, p.Source)
				}
				fmt.Fprintf(w, "wrote %s\n", rep.LightProbeData)
				if rep.Scene != "" {
					fmt.Fprintf(w, "wrote %s\n", rep.Scene)
				}
			}
		})
	}
}
