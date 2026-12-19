package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepyramid"
)

var probesCommand = &command{
	name:    "probes",
	args:    "<level.glb|.gltf|.obj|.stl|.scene.yaml>",
	summary: "Place a 3D GI light-probe grid over a level and bake deterministic L2 SH9 irradiance (.json and optional debug .glb); with -reflection, also place and bake reflection probes into scene data",
	define:  defineProbes,
}

type probesResult struct {
	result
	Input     string                      `json:"input"`
	Output    string                      `json:"output,omitempty"`
	DebugGLB  string                      `json:"debugGlb,omitempty"`
	SkyPreset string                      `json:"skyPreset,omitempty"`
	Probes    int                         `json:"probes"`
	Grid      [3]int                      `json:"grid"`
	Spacing   float64                     `json:"spacing"`
	Samples   int                         `json:"samples"`
	Bounces   int                         `json:"bounces"`
	Stats     scenepyramid.ProbeGridStats `json:"stats"`
	ProbeGrid *scenepyramid.ProbeGridData `json:"probeGrid,omitempty"`
	// Reflection is the -reflection placement that ran: rooms or cells.
	Reflection       string                 `json:"reflection,omitempty"`
	ReflectionProbes []bakedReflectionProbe `json:"reflectionProbes,omitempty"`
	// LightProbeData is the baked light probe YAML written for the scene's lightProbeGrid.
	LightProbeData string `json:"lightProbeData,omitempty"`
	// Scene is the scene file -write-scene rewrote.
	Scene string `json:"scene,omitempty"`
}

type bakedReflectionProbe struct {
	scenelighting.ReflectionProbePlacement
	// File is the baked cubemap written for the probe.
	File string `json:"file"`
	Size int    `json:"size"`
}

func defineProbes(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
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
			return usagef("expected one level or model path, got %d", len(args))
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
				return usagef("%s needs -reflection", strings.Join(needs, ", "))
			}
		} else {
			switch reflection {
			case "auto", "rooms", "cells":
			default:
				return usagef("-reflection must be auto, rooms or cells, got %q", reflection)
			}
			if outPath == "" {
				return usagef("-reflection needs -o, the directory of the baked cubemaps")
			}
			if cubeSize < 1 || cubeSize > sceneformat.MaxReflectionProbeResolution {
				return usagef("-size must be between 1 and %d, got %d", sceneformat.MaxReflectionProbeResolution, cubeSize)
			}
			if cubeFormat != "hdr" && cubeFormat != "ktx2" {
				return usagef("-format must be hdr or ktx2, got %q", cubeFormat)
			}
			if math.IsNaN(cell) || math.IsInf(cell, 0) || cell <= 0 {
				return usagef("-cell must be > 0, got %v", cell)
			}
			if roomsFrom != "" && reflection == "cells" {
				return usagef("-rooms-from places rooms; drop it or use -reflection rooms or auto")
			}
			if floorOffset > 0 {
				return usagef("-floor-offset moves probes off the lattice a scene's lightProbeGrid needs; drop it with -reflection")
			}
			if writeScene && cubeFormat != "hdr" {
				return usagef("-write-scene needs -format hdr: a scene's reflectionProbe cubemap is a Radiance .hdr strip")
			}
			if writeScene && isModelFile(args[0]) {
				return usagef("-write-scene needs a scene, not a model")
			}
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing <= 0 {
			return usagef("-spacing must be > 0, got %v", spacing)
		}
		if math.IsNaN(floorOffset) || math.IsInf(floorOffset, 0) || floorOffset < 0 {
			return usagef("-floor-offset must be >= 0, got %v", floorOffset)
		}
		if samples < 1 || samples > scenepyramid.MaxProbeSamples {
			return usagef("-samples must be between 1 and %d, got %d", scenepyramid.MaxProbeSamples, samples)
		}
		if bounces < 0 || bounces > scenepyramid.MaxProbeBounces {
			return usagef("-bounces must be between 0 and %d, got %d", scenepyramid.MaxProbeBounces, bounces)
		}
		if math.IsNaN(probeRadius) || math.IsInf(probeRadius, 0) || probeRadius < 0 {
			return usagef("-probe-radius must be >= 0, got %v", probeRadius)
		}
		if debugGLB != "" && !strings.EqualFold(filepath.Ext(debugGLB), ".glb") {
			return usagef("-debug-glb expects a .glb output path, got %q", debugGLB)
		}

		opts := scenepyramid.ProbeGridOptions{
			Spacing:     spacing,
			PruneInside: pruneInside,
			FloorOffset: floorOffset,
			Samples:     samples,
			Bounces:     bounces,
		}
		if strings.TrimSpace(gridRaw) != "" {
			g, err := parseProbeGrid3Flag("-grid", gridRaw)
			if err != nil {
				return err
			}
			opts.Grid = g
		}
		if strings.TrimSpace(minRaw) != "" {
			v, err := parseVec3Flag("-min", minRaw)
			if err != nil {
				return err
			}
			opts.Min = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			opts.HasMin = true
		}
		if strings.TrimSpace(maxRaw) != "" {
			v, err := parseVec3Flag("-max", maxRaw)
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
				return usagef("-%v", err)
			}
			normPreset = p
			nOpts, err := renderpasses.NishitaPresetOptions(p)
			if err != nil {
				return usagef("-%v", err)
			}
			skyRes, err := renderpasses.GenerateNishitaSky(nOpts, 128, 64)
			if err != nil {
				return err
			}
			opts.SkySampler = makeEquirectSkySampler(skyRes.Image)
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
		if isModelFile(inPath) {
			sc, ds, _, err = loadModelFile(inPath, modelVars{})
		} else {
			sc, ds, err = loadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := probesResult{
			result:    result{Version: jsonVersion, Command: "probes", Diagnostics: ds},
			Input:     inPath,
			Output:    outPath,
			DebugGLB:  debugGLB,
			SkyPreset: normPreset,
		}
		if diag.HasErrors(ds) {
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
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
			if err := a.bakeReflectionProbes(&rep, sc, pg, inPath, assetRoot, reflectionRun{
				mode: reflection, roomsFrom: roomsFrom, cell: cell, boxProjection: boxProj,
				size: cubeSize, format: cubeFormat, dir: outPath, writeScene: writeScene,
			}); err != nil {
				return err
			}
		}

		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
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

func parseProbeGrid3Flag(flagName, raw string) ([3]int, error) {
	parts := strings.Split(raw, ",")
	if len(parts) != 3 {
		return [3]int{}, usagef("%s expects nx,ny,nz (3 positive integers), got %q", flagName, raw)
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return [3]int{}, usagef("%s expects positive integers, got %q", flagName, raw)
		}
		out[i] = n
	}
	return out, nil
}

// makeEquirectSkySampler bilinearly samples a linear HDR equirectangular skybox matching
// render.GenerateNishitaSky's parameterization: u = 0.5 + atan2(z,x)/(2*pi), v = acos(y)/pi.
func makeEquirectSkySampler(env *renderpasses.LinearImage) func([3]float64) [3]float64 {
	if env == nil || env.Width <= 0 || env.Height <= 0 {
		return nil
	}
	w, h := env.Width, env.Height
	return func(dir [3]float64) [3]float64 {
		dy := max(-1.0, min(1.0, dir[1]))
		phi := math.Atan2(dir[2], dir[0])
		u := 0.5 + phi/(2.0*math.Pi)
		v := math.Acos(dy) / math.Pi

		fx := u*float64(w) - 0.5
		fy := v*float64(h) - 0.5

		x0 := int(math.Floor(fx))
		tx := fx - float64(x0)
		x0 = ((x0 % w) + w) % w
		x1 := (x0 + 1) % w

		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		if y0 < 0 {
			y0 = 0
			ty = 0
		} else if y0 >= h-1 {
			y0 = h - 1
			ty = 0
		}
		y1 := min(y0+1, h-1)

		i00 := (y0*w + x0) * 4
		i10 := (y0*w + x1) * 4
		i01 := (y1*w + x0) * 4
		i11 := (y1*w + x1) * 4

		w00 := (1.0 - tx) * (1.0 - ty)
		w10 := tx * (1.0 - ty)
		w01 := (1.0 - tx) * ty
		w11 := tx * ty

		return [3]float64{
			max(0.0, float64(env.Pix[i00+0])*w00+float64(env.Pix[i10+0])*w10+float64(env.Pix[i01+0])*w01+float64(env.Pix[i11+0])*w11),
			max(0.0, float64(env.Pix[i00+1])*w00+float64(env.Pix[i10+1])*w10+float64(env.Pix[i01+1])*w01+float64(env.Pix[i11+1])*w11),
			max(0.0, float64(env.Pix[i00+2])*w00+float64(env.Pix[i10+2])*w10+float64(env.Pix[i01+2])*w01+float64(env.Pix[i11+2])*w11),
		}
	}
}
