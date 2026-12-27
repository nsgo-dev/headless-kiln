package cmdo

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// oceanCommand bakes a Blender Ocean modifier style Tessendorf FFT ocean into tileable, optionally looping map sequences and a displaced grid. kiln gen mesh water sums a few Gerstner waves and kiln gen tex causticloop draws stylised flipbooks; this simulates a full wave spectrum.
var OceanCommand = &clikit.Command{
	Name:    "ocean",
	Summary: "Bake a Blender Ocean-style Tessendorf FFT ocean into tileable, loopable displacement, normal and foam map sequences and a displaced grid .glb; for one water mesh with caustics and flow maps use kiln gen mesh water, and for a single water texture or ripple normal map kiln gen tex water",
	Define:  defineOcean,
}

var oceanMapNames = []string{"displacement", "normal", "foam"}

// oceanManifest is written as ocean.json beside the maps and embedded in the -json result.
type oceanManifest struct {
	Resolution    int      `json:"resolution"`
	Spectrum      string   `json:"spectrum"`
	SpatialSize   float64  `json:"spatialSize"`
	Size          float64  `json:"size"`
	TileLength    float64  `json:"tileLength"`
	WindVelocity  float64  `json:"windVelocity"`
	WaveAlignment float64  `json:"waveAlignment"`
	WaveDirection float64  `json:"waveDirection"`
	Choppiness    float64  `json:"choppiness"`
	Depth         float64  `json:"depth"`
	Damping       float64  `json:"damping"`
	WaveScale     float64  `json:"waveScale"`
	Seed          int64    `json:"seed"`
	Time          float64  `json:"time"`
	Frames        int      `json:"frames,omitempty"`
	FPS           float64  `json:"fps,omitempty"`
	LoopPeriod    float64  `json:"loopPeriod,omitempty"`
	Maps          []string `json:"maps,omitempty"`
	// Displacement is "xyz" (RGB = x, height, z offsets) or "height" (grayscale); both are 16-bit and decode as (v - 0.5) * 2 * DisplacementRange metres.
	Displacement      string            `json:"displacement,omitempty"`
	DisplacementRange float64           `json:"displacementRange,omitempty"`
	FoamCoverage      float64           `json:"foamCoverage,omitempty"`
	Files             map[string]string `json:"files,omitempty"`
}

type oceanResult struct {
	clikit.Result
	oceanManifest
	OutDir   string                      `json:"outDir,omitempty"`
	Manifest string                      `json:"manifest,omitempty"`
	Mesh     string                      `json:"mesh,omitempty"`
	Bytes    int                         `json:"bytes,omitempty"`
	Stats    *scenevertex.OceanMeshStats `json:"stats,omitempty"`
}

func defineOcean(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	d := scenevertex.DefaultOceanOptions()
	var (
		resolution    int
		spatialSize   float64
		size          float64
		windVelocity  float64
		waveAlignment float64
		waveDirDeg    float64
		choppiness    float64
		depth         float64
		damping       float64
		waveScale     float64
		smallestWave  float64
		spectrum      string
		fetch         float64
		sharpenPeak   float64
		seed          int64
		simTime       float64
		frames        int
		fps           float64
		loop          bool
		loopPeriod    float64
		outDir        string
		mapsRaw       string
		dispMode      string
		dispRange     float64
		foamCoverage  float64
		meshOut       string
		asJSON        bool
	)
	fs.IntVar(&resolution, "resolution", d.Resolution, fmt.Sprintf("FFT grid and map `size` per side, a power of two (%d-%d)", scenevertex.MinOceanResolution, scenevertex.MaxOceanResolution))
	fs.Float64Var(&spatialSize, "spatial-size", d.SpatialSize, "simulated tile width in `metres`; sets the longest wave")
	fs.Float64Var(&size, "size", d.Size, "horizontal scale `factor` of the surface, leaving wave height unchanged")
	fs.Float64Var(&windVelocity, "wind-velocity", d.WindVelocity, "wind speed in `m/s` (0 gives flat water)")
	fs.Float64Var(&waveAlignment, "wave-alignment", d.WaveAlignment, "`exponent` aligning waves to the wind direction (0 = all directions)")
	fs.Float64Var(&waveDirDeg, "wave-direction", 0, "wind direction in `degrees` from +x toward +z")
	fs.Float64Var(&choppiness, "choppiness", d.Choppiness, "horizontal crest-sharpening `factor` (>= 0)")
	fs.Float64Var(&depth, "depth", d.Depth, "water depth in `metres`, slowing long waves in shallow water")
	fs.Float64Var(&damping, "damping", d.Damping, "`fraction` in [0, 1] removed from waves travelling against the wind")
	fs.Float64Var(&waveScale, "wave-scale", d.WaveScale, "wave height `factor`")
	fs.Float64Var(&smallestWave, "smallest-wave", d.SmallestWave, "wavelength in `metres` below which waves are suppressed")
	fs.StringVar(&spectrum, "spectrum", string(d.Spectrum), fmt.Sprintf("wave `spectrum`: %s", strings.Join(scenevertex.OceanSpectra(), ", ")))
	fs.Float64Var(&fetch, "fetch", d.Fetch, "JONSWAP wind fetch in `km`")
	fs.Float64Var(&sharpenPeak, "sharpen-peak", d.SharpenPeak, "JONSWAP peak enhancement `gamma` in [1, 7]")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed`")
	fs.Float64Var(&simTime, "time", 0, "simulation time of the first frame and of -mesh in `seconds`")
	fs.IntVar(&frames, "frames", 1, "number of map `frames` to bake (1-10000)")
	fs.Float64Var(&fps, "fps", 24, "map sequence frame `rate`")
	fs.BoolVar(&loop, "loop", false, "quantize wave frequencies so the sequence repeats seamlessly after -loop-period")
	fs.Float64Var(&loopPeriod, "loop-period", 0, "-loop repeat period in `seconds` (default frames/fps, so frame N equals frame 0)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <map>_NNNN.png sequences and ocean.json")
	fs.StringVar(&mapsRaw, "maps", strings.Join(oceanMapNames, ","), "comma-separated `maps` to bake: displacement, normal, foam")
	fs.StringVar(&dispMode, "displacement", "xyz", "displacement map `mode`: xyz (RGB = x, height, z) or height (grayscale)")
	fs.Float64Var(&dispRange, "disp-range", 0, "displacement encoding range in `metres` (0 = largest offset across the baked frames)")
	fs.Float64Var(&foamCoverage, "foam-coverage", scenevertex.DefaultOceanFoamCoverage, "Jacobian `threshold` below which foam starts (0 = only where waves fold)")
	fs.StringVar(&meshOut, "mesh", "", "optional displaced grid `.glb` at -time")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("ocean takes no positional arguments, got %d", len(args))
		}
		if outDir == "" && meshOut == "" {
			return clikit.Usagef("ocean needs at least one output: -out-dir <dir> or -mesh <out.glb>")
		}
		if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
			return clikit.Usagef("-mesh must end in .glb, got %q", meshOut)
		}
		if frames < 1 || frames > 10000 {
			return clikit.Usagef("-frames must be between 1 and 10000, got %d", frames)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 || fps > 1000 {
			return clikit.Usagef("-fps must be in (0, 1000], got %v", fps)
		}
		if math.IsNaN(simTime) || math.IsInf(simTime, 0) {
			return clikit.Usagef("-time must be finite, got %v", simTime)
		}
		if math.IsNaN(waveDirDeg) || math.IsInf(waveDirDeg, 0) {
			return clikit.Usagef("-wave-direction must be finite, got %v", waveDirDeg)
		}
		if math.IsNaN(dispRange) || math.IsInf(dispRange, 0) || dispRange < 0 {
			return clikit.Usagef("-disp-range must be >= 0, got %v", dispRange)
		}
		if math.IsNaN(foamCoverage) || math.IsInf(foamCoverage, 0) || foamCoverage < 0 || foamCoverage > 2 {
			return clikit.Usagef("-foam-coverage must be in [0, 2], got %v", foamCoverage)
		}
		if dispMode != "xyz" && dispMode != "height" {
			return clikit.Usagef("-displacement must be xyz or height, got %q", dispMode)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["loop-period"] && !loop {
			return clikit.Usagef("-loop-period needs -loop")
		}
		var maps []string
		if outDir != "" {
			for _, m := range strings.Split(mapsRaw, ",") {
				m = strings.TrimSpace(m)
				if !slices.Contains(oceanMapNames, m) {
					return clikit.Usagef("-maps: unknown map %q (want displacement, normal or foam)", m)
				}
				if !slices.Contains(maps, m) {
					maps = append(maps, m)
				}
			}
		}
		period := 0.0
		if loop {
			period = loopPeriod
			if !set["loop-period"] {
				period = float64(frames) / fps
			}
			if math.IsNaN(period) || math.IsInf(period, 0) || period <= 0 {
				return clikit.Usagef("-loop-period must be > 0, got %v", period)
			}
		}

		opts := scenevertex.OceanOptions{
			Resolution:    resolution,
			SpatialSize:   spatialSize,
			Size:          size,
			WindVelocity:  windVelocity,
			WaveAlignment: waveAlignment,
			WaveDirection: waveDirDeg * math.Pi / 180,
			Choppiness:    choppiness,
			Depth:         depth,
			Damping:       damping,
			WaveScale:     waveScale,
			SmallestWave:  smallestWave,
			Fetch:         fetch,
			SharpenPeak:   sharpenPeak,
			Spectrum:      scenevertex.OceanSpectrum(spectrum),
			Seed:          seed,
			LoopPeriod:    period,
		}
		oc, err := scenevertex.NewOcean(opts)
		if err != nil {
			return clikit.Usagef("%s", strings.TrimPrefix(err.Error(), "ocean: "))
		}

		doc := oceanResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "ocean", Diagnostics: []diag.Diagnostic{}},
			oceanManifest: oceanManifest{
				Resolution: resolution, Spectrum: spectrum, SpatialSize: spatialSize, Size: size, TileLength: spatialSize * size,
				WindVelocity: windVelocity, WaveAlignment: waveAlignment, WaveDirection: waveDirDeg, Choppiness: choppiness,
				Depth: depth, Damping: damping, WaveScale: waveScale, Seed: seed, Time: simTime,
			},
			OutDir: outDir,
		}

		if meshOut != "" {
			name := strings.TrimSuffix(filepath.Base(meshOut), filepath.Ext(meshOut))
			sc, stats, err := scenevertex.BuildOceanMesh(name, oc.Evaluate(simTime), foamCoverage)
			if err != nil {
				return err
			}
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(meshOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(meshOut, glb); err != nil {
				return err
			}
			doc.Mesh, doc.Bytes, doc.Stats = meshOut, len(glb), &stats
		}

		if outDir != "" {
			if err := bakeOceanMaps(oc, &doc, maps, frames, fps, period, dispMode, dispRange, foamCoverage); err != nil {
				return err
			}
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if doc.Stats != nil {
				fmt.Fprintf(w, "ocean mesh %dx%d (%.1f m tile, height %.2f..%.2f m, mean foam %.3f, %d verts) -> %s (%d bytes)\n",
					doc.Stats.Resolution, doc.Stats.Resolution, doc.Stats.Length, doc.Stats.MinHeight, doc.Stats.MaxHeight, doc.Stats.MeanFoam, doc.Stats.Vertices, doc.Mesh, doc.Bytes)
			}
			if outDir != "" {
				loopNote := ""
				if period > 0 {
					loopNote = fmt.Sprintf(", loops every %.3f s", period)
				}
				fmt.Fprintf(w, "ocean maps %s, %d frames at %g fps%s, %dx%d -> %s\n", strings.Join(maps, ", "), frames, fps, loopNote, resolution, resolution, doc.Manifest)
			}
		})
	}
}

// bakeOceanMaps writes each requested map as <map>_NNNN.png per frame and the ocean.json manifest.
func bakeOceanMaps(oc *scenevertex.Ocean, doc *oceanResult, maps []string, frames int, fps, period float64, dispMode string, dispRange, foamCoverage float64) error {
	xyz := dispMode == "xyz"
	frameTime := func(f int) float64 { return doc.Time + float64(f)/fps }
	if slices.Contains(maps, "displacement") && dispRange == 0 {
		// One range for the whole sequence keeps frames comparable; a second pass beats holding every frame in memory.
		for f := range frames {
			dispRange = math.Max(dispRange, oc.Evaluate(frameTime(f)).MaxDisplacement(xyz))
		}
		if dispRange == 0 {
			dispRange = 1
		}
	}
	if err := os.MkdirAll(doc.OutDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", doc.OutDir, err)
	}
	m := &doc.oceanManifest
	m.Frames, m.FPS, m.LoopPeriod, m.Maps, m.FoamCoverage = frames, fps, period, maps, foamCoverage
	m.Files = map[string]string{}
	for _, name := range maps {
		m.Files[name] = name + "_%04d.png"
	}
	if slices.Contains(maps, "displacement") {
		m.Displacement, m.DisplacementRange = dispMode, dispRange
	}
	for f := range frames {
		field := oc.Evaluate(frameTime(f))
		for _, name := range maps {
			path := filepath.Join(doc.OutDir, fmt.Sprintf(m.Files[name], f))
			var err error
			switch name {
			case "displacement":
				err = mediaexr.WritePNG(path, field.DisplacementMap(xyz, dispRange))
			case "normal":
				err = mediaexr.WritePNG(path, field.NormalMap())
			case "foam":
				err = mediaexr.WritePNG(path, field.FoamMap(foamCoverage))
			}
			if err != nil {
				return err
			}
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return fmt.Errorf("encode ocean.json: %w", err)
	}
	doc.Manifest = filepath.Join(doc.OutDir, "ocean.json")
	return mediaexr.WriteFile(doc.Manifest, buf.Bytes())
}
