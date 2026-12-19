package cli

import (
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/motionvec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/smokesim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/spritesheet"
)

// smokesimCommand bakes a Mantaflow-style smoke and fire simulation into a flipbook sprite sheet.
var smokesimCommand = &command{
	name:    "smokesim",
	summary: "Simulate Blender-style smoke and fire (Mantaflow gas domain) and bake it into a flipbook sprite sheet with an atlas, normals, motion vectors and six-way lightmaps",
	define:  defineSmokesim,
}

type smokesimResult struct {
	result
	File          string  `json:"file,omitempty"`
	Atlas         string  `json:"atlas,omitempty"`
	AtlasFormat   string  `json:"atlasFormat"`
	ImportSidecar string  `json:"importSidecar,omitempty"`
	NormalAtlas   string  `json:"normalAtlas,omitempty"`
	MotionAtlas   string  `json:"motionAtlas,omitempty"`
	MotionRange   float64 `json:"motionRange,omitempty"`
	// SixWayPositive and SixWayNegative are the six-way lightmaps -sixway wrote, described by SixWaySidecar.
	SixWayPositive string  `json:"sixWayPositive,omitempty"`
	SixWayNegative string  `json:"sixWayNegative,omitempty"`
	SixWaySidecar  string  `json:"sixWaySidecar,omitempty"`
	Flow           string  `json:"flow"`
	View           string  `json:"view"`
	Grid           [3]int  `json:"grid"`
	CellMetres     float64 `json:"cellMetres"`
	Frames         int     `json:"frames"`
	Cols           int     `json:"cols"`
	Rows           int     `json:"rows"`
	CellWidth      int     `json:"cellWidth"`
	CellHeight     int     `json:"cellHeight"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	FPS            int     `json:"fps"`
	Loop           bool    `json:"loop"`
	LoopFrames     int     `json:"loopFrames,omitempty"`
	// Steps are the simulation steps taken, warmup and loop frames included.
	Steps       int     `json:"steps"`
	PeakDensity float64 `json:"peakDensity"`
	GOARCH      string  `json:"goarch"`
	PixelSHA256 string  `json:"pixelSha256,omitempty"`
	MS          int64   `json:"ms"`
	// Volume reports the grids -volume wrote.
	Volume *smokeVolumeReport `json:"volume,omitempty"`
}

func defineSmokesim(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		out, atlasFormat                        string
		res, frames, fps, substeps, warmup      int
		cols, cellSize, pressureIters, loopN    int
		domainStr, view, flow, emitter          string
		posStr, sizeStr, velStr, lightStr       string
		smokeColor, boundary                    string
		temperature, density, flameRate, burst  float64
		buoyDensity, buoyHeat, vorticity, dissp float64
		flameSmoke, burn, ignition, maxTemp     float64
		turbulence, absorption, flameIntensity  float64
		motionRange                             float64
		volumeDir, volumeFormat                 string
		volumeEvery, volumeRes                  int
		volumeVelocity                          bool
		seed                                    int64
		selfShadow, normals, motion, loop       bool
		sixWay                                  bool
		asJSON                                  bool
	)
	fs.StringVar(&out, "o", "", "output sprite sheet `.png`; the atlas JSON, import sidecar and any _normal.png and _motion.png are written beside it (required)")
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "atlas JSON `format`: texturepacker (JSON Hash with an Aseprite frame tag, which NSGo Game's sprite.LoadAtlas reads) or kiln")
	fs.IntVar(&res, "res", 64, fmt.Sprintf("simulation cells along the domain's longest side (8-%d)", smokesim.MaxRes))
	fs.StringVar(&domainStr, "domain", "1,2,1", "domain size `x,y,z` in metres; y is up and the emitter sits on its floor")
	fs.IntVar(&frames, "frames", 32, "frames to bake (1-1024)")
	fs.IntVar(&fps, "fps", 24, "frame rate; the simulation steps 1/fps/substeps seconds at a time, fps*substeps at most 240")
	fs.IntVar(&substeps, "substeps", 1, "simulation steps per frame")
	fs.IntVar(&warmup, "warmup", 0, "frames simulated before the first baked one")
	fs.IntVar(&cols, "cols", 8, "sheet columns; frames fill rows from the top left")
	fs.IntVar(&cellSize, "cell-size", 128, "frame size in `pixels` along its longer side (8-1024); the other follows the domain's aspect")
	fs.StringVar(&view, "view", smokesim.ViewFront, "orthographic `view`: front (along -z), side (along -x) or top (down -y)")
	fs.StringVar(&flow, "type", smokesim.FlowSmoke, "flow `type`: smoke, fire, or both (Blender's Fire + Smoke)")
	fs.StringVar(&emitter, "emitter", smokesim.ShapeSphere, "emitter `shape`: sphere, box, plane or mesh:<file.glb|.gltf|.obj|.stl>")
	fs.StringVar(&posStr, "emitter-pos", "", "emitter centre `x,y,z` in metres, x and z from the domain's centre, y from its floor (default 0,0.1*height,0)")
	fs.StringVar(&sizeStr, "emitter-size", "", "emitter `size` in metres, one value or x,y,z: a sphere's diameter, a box's extent, a plane's width and depth, or a mesh's longest side (default a quarter of the narrower floor side)")
	fs.StringVar(&velStr, "emitter-vel", "0,0,0", "emitter initial velocity `x,y,z` in m/s")
	fs.Float64Var(&temperature, "temperature", 1, "heat the emitter sets (Blender's Temperature Difference)")
	fs.Float64Var(&density, "density", 1, "smoke density the emitter sets (>= 0)")
	fs.Float64Var(&flameRate, "flame-rate", 1, "fuel a fire emitter sets (Blender's Flame Rate, >= 0)")
	fs.Float64Var(&burst, "burst", 0, "stop emitting after this many `seconds`; 0 emits throughout")
	fs.Float64Var(&buoyDensity, "buoyancy-density", 1, "upward force of smoke density (Blender's Buoyancy Density; negative sinks)")
	fs.Float64Var(&buoyHeat, "buoyancy-heat", 1, "upward force of heat (Blender's Buoyancy Heat; negative sinks)")
	fs.Float64Var(&vorticity, "vorticity", 0.2, "vorticity confinement strength (>= 0)")
	fs.Float64Var(&dissp, "dissipation", 0, "rate per second at which smoke fades (>= 0)")
	fs.Float64Var(&flameSmoke, "flame-smoke", 1, "smoke given off by burning fuel (Blender's Flame Smoke, >= 0)")
	fs.Float64Var(&burn, "burn", 0.75, "fuel burnt per second (Blender's Reaction Speed, >= 0)")
	fs.Float64Var(&ignition, "flame-ignition", 1.5, "heat at a flame's edge (Blender's Flame Ignition)")
	fs.Float64Var(&maxTemp, "flame-max-temp", 3, "heat at a flame's core (Blender's Flame Maximum)")
	fs.StringVar(&boundary, "boundary", smokesim.BoundaryOpen, "domain `walls`: open (gas leaves through every side) or closed")
	fs.IntVar(&pressureIters, "pressure-iters", 64, "red-black Gauss-Seidel pressure iterations per step (1-128)")
	fs.Float64Var(&turbulence, "turbulence", 0.3, "seeded noise added to the emitter's velocity in m/s (>= 0)")
	fs.Int64Var(&seed, "seed", 0, "turbulence noise `seed`")
	fs.Float64Var(&absorption, "absorption", 12, "extinction per metre of one unit of density (> 0)")
	fs.StringVar(&lightStr, "light", "-1,1.5,1", "direction `x,y,z` toward the directional light")
	fs.BoolVar(&selfShadow, "self-shadow", true, "shadow the smoke by its own density")
	fs.StringVar(&smokeColor, "smoke-color", "#b3b3b3", "smoke albedo `#rrggbb`")
	fs.Float64Var(&flameIntensity, "flame-intensity", 5, "flame glow per metre (>= 0)")
	fs.BoolVar(&normals, "normals", false, "also write a _normal.png sheet of view-space normals from the density gradient")
	fs.BoolVar(&motion, "motion-vectors", false, "also write a _motion.png sheet of screen-space motion, R and G = 0.5 + offset right and down per frame / (2 * -motion-range)")
	fs.BoolVar(&sixWay, "sixway", false, "also write six-way lightmaps for Unity VFX Graph's Six-way Smoke Lit and Unreal: _sixway_positive.png (light from the right, top and back, opacity in A) and _sixway_negative.png (left, bottom and front, flame emission in A), self-shadowed from each side, with a _sixway.json of the channels and engine setup")
	fs.Float64Var(&motionRange, "motion-range", motionvec.DefaultRange, "per-frame offset, as a fraction of the frame, at the edge of the motion encoding (> 0)")
	fs.BoolVar(&loop, "loop", false, "simulate -loop-frames more frames and crossfade them into the first, so the sheet loops")
	fs.IntVar(&loopN, "loop-frames", 0, "frames crossfaded by -loop (default a quarter of -frames)")
	fs.StringVar(&volumeDir, "volume", "", "also write every frame's density, temperature and, for fire, flame as 3D grids into `directory`, with a volume.json of their bounds, ranges and engine axes")
	fs.StringVar(&volumeFormat, "volume-format", "slices-png", "comma-separated volume `encodings`: "+strings.Join(smokeVolumeFormats, ", ")+"; slices-png is one 16-bit atlas of the Z slices per channel and frame, in sdfbake's layout")
	fs.IntVar(&volumeEvery, "volume-every", 1, "write a volume every `N` frames of the sheet, from the first")
	fs.IntVar(&volumeRes, "volume-res", 0, "box-filter the volumes down to `N` cells along the domain's longest side (default the simulation's)")
	fs.BoolVar(&volumeVelocity, "volume-velocity", false, "also write the velocity at cell centres in m/s, which kiln vectorfield -from-smokesim reads")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		t0 := time.Now()
		if len(args) != 0 {
			return usagef("smokesim takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("smokesim needs -o <sheet.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return usagef("-o must end in .png, got %q", out)
		}
		if atlasFormat != spritesheet.FormatTexturePacker && atlasFormat != spritesheet.FormatKiln {
			return usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		}
		switch {
		case frames < 1 || frames > 1024:
			return usagef("-frames must be between 1 and 1024, got %d", frames)
		case fps < 1 || substeps < 1 || fps*substeps > 240:
			return usagef("-fps and -substeps must be >= 1 with fps*substeps at most 240, got %d and %d", fps, substeps)
		case warmup < 0:
			return usagef("-warmup must be >= 0, got %d", warmup)
		case cols < 1:
			return usagef("-cols must be >= 1, got %d", cols)
		case cellSize < 8 || cellSize > 1024:
			return usagef("-cell-size must be between 8 and 1024, got %d", cellSize)
		case !(absorption > 0) || math.IsInf(absorption, 0):
			return usagef("-absorption must be > 0, got %v", absorption)
		case !(flameIntensity >= 0) || math.IsInf(flameIntensity, 0):
			return usagef("-flame-intensity must be >= 0, got %v", flameIntensity)
		case !(motionRange > 0) || math.IsInf(motionRange, 0):
			return usagef("-motion-range must be > 0, got %v", motionRange)
		case !(burst >= 0) || math.IsInf(burst, 0):
			return usagef("-burst must be >= 0, got %v", burst)
		}
		if view != smokesim.ViewFront && view != smokesim.ViewSide && view != smokesim.ViewTop {
			return usagef("-view must be front, side or top, got %q", view)
		}
		domain, err := parseVec3CSV(domainStr)
		if err != nil {
			return usagef("-domain: %v", err)
		}
		if !(domain[0] > 0 && domain[1] > 0 && domain[2] > 0) {
			return usagef("-domain sides must be > 0, got %q", domainStr)
		}
		vel, err := parseVec3CSV(velStr)
		if err != nil {
			return usagef("-emitter-vel: %v", err)
		}
		light, err := parseVec3CSV(lightStr)
		if err != nil {
			return usagef("-light: %v", err)
		}
		if light == [3]float64{} {
			return usagef("-light must not be zero")
		}
		pos := [3]float64{0, 0.1 * domain[1], 0}
		if posStr != "" {
			if pos, err = parseVec3CSV(posStr); err != nil {
				return usagef("-emitter-pos: %v", err)
			}
		}
		s := min(domain[0], domain[2]) / 4
		size := [3]float64{s, s, s}
		if sizeStr != "" {
			if size, err = parseSmokeSize(sizeStr); err != nil {
				return usagef("-emitter-size: %v", err)
			}
		}
		col, err := parseNamedHexColor("-smoke-color", smokeColor)
		if err != nil {
			return usagef("%v", err)
		}
		loopFrames := 0
		if loop {
			loopFrames = loopN
			if loopFrames == 0 {
				loopFrames = max(1, frames/4)
			}
			if loopFrames < 1 || loopFrames > frames {
				return usagef("-loop-frames must be between 1 and -frames (%d), got %d", frames, loopFrames)
			}
		} else if loopN != 0 {
			return usagef("-loop-frames needs -loop")
		}

		em := smokesim.Emitter{Shape: emitter, Center: pos, Size: size, Velocity: vel, Temperature: temperature, Density: density, FuelAmount: flameRate, Burst: burst}
		if file, ok := strings.CutPrefix(emitter, "mesh:"); ok {
			if file == "" {
				return usagef("-emitter mesh: needs a file, as mesh:<file.glb>")
			}
			verts, tris, err := sceneclothedit3.LoadMeshTriangles(file)
			if err != nil {
				return fmt.Errorf("-emitter %s: %w", emitter, err)
			}
			if len(tris) == 0 {
				return fmt.Errorf("-emitter %s: the model has no triangles", emitter)
			}
			em.Shape, em.Mesh = smokesim.ShapeMesh, &smokesim.Mesh{Verts: verts, Tris: tris}
		} else if emitter == smokesim.ShapeMesh {
			return usagef("-emitter mesh needs a file, as mesh:<file.glb>")
		}
		var volume *smokesim.VolumeOptions
		var volumeFormats []string
		if volumeDir == "" {
			set := false
			fs.Visit(func(f *flag.Flag) { set = set || strings.HasPrefix(f.Name, "volume-") })
			if set {
				return usagef("-volume-format, -volume-every, -volume-res and -volume-velocity need -volume <dir>")
			}
		} else {
			if volumeEvery < 1 {
				return usagef("-volume-every must be >= 1, got %d", volumeEvery)
			}
			if volumeFormats, err = parseSmokeVolumeFormats(volumeFormat); err != nil {
				return usagef("%v", err)
			}
			volume = &smokesim.VolumeOptions{Every: volumeEvery, Velocity: volumeVelocity}
		}
		simOpts := smokesim.Options{
			Res: res, Domain: domain, DT: 1 / float64(fps*substeps), Flow: flow, Boundary: boundary, PressureIters: pressureIters,
			BuoyancyDensity: buoyDensity, BuoyancyHeat: buoyHeat, Vorticity: vorticity, Dissipation: dissp,
			Burn: burn, FlameSmoke: flameSmoke, IgnitionTemp: ignition, MaxTemp: maxTemp,
			Turbulence: turbulence, Seed: seed, Emitters: []smokesim.Emitter{em},
		}
		if err := simOpts.Validate(); err != nil {
			return usagef("%v", err)
		}
		cw, ch, err := smokesim.FrameSize(simOpts, view, cellSize)
		if err != nil {
			return usagef("%v", err)
		}
		if volume != nil {
			dims := smokesim.GridDims(simOpts)
			if volumeRes != 0 {
				if dims, err = smokesim.VolumeDims(simOpts, volumeRes); err != nil {
					return usagef("-volume-res: %v", err)
				}
			}
			volume.Dims = dims
			channels := 2
			if flow != smokesim.FlowSmoke {
				channels++
			}
			if volumeVelocity {
				channels += 3
			}
			count := (frames + volumeEvery - 1) / volumeEvery
			if b := count * dims[0] * dims[1] * dims[2] * channels * 4; b > smokeVolumeMaxBytes {
				return usagef("%d volumes of %dx%dx%d cells need %d MiB, more than %d MiB; raise -volume-every or lower -volume-res", count, dims[0], dims[1], dims[2], b>>20, smokeVolumeMaxBytes>>20)
			}
		}
		baked, err := smokesim.Bake(smokesim.BakeOptions{
			Sim: simOpts,
			Render: smokesim.RenderOptions{
				View: view, Width: cw, Height: ch, Absorption: absorption, Light: light, SelfShadow: selfShadow,
				SmokeColor:     [3]float64{srgbToLinear(col.R), srgbToLinear(col.G), srgbToLinear(col.B)},
				FlameIntensity: flameIntensity, Normals: normals, Motion: motion, MotionRange: motionRange, SixWay: sixWay,
			},
			Frames: frames, Warmup: warmup, Substeps: substeps, FPS: float64(fps), Loop: loop, LoopFrames: loopFrames, Volume: volume,
		})
		if err != nil {
			return usagef("%v", err)
		}
		var color, normal, mv []*image.RGBA
		for _, fr := range baked.Frames {
			color = append(color, fr.Color)
			if normals {
				normal = append(normal, fr.Normal)
			}
			if motion {
				mv = append(mv, fr.Motion)
			}
		}
		sheet := spritesheet.Flipbook(color, normal, mv, spritesheet.FlipbookOptions{
			Name: "smoke", Image: filepath.Base(out), Cols: cols, FPS: fps, Loop: loop, PivotX: baked.PivotX, PivotY: baked.PivotY, MotionRange: motionRange,
		})
		doc := smokesimResult{
			result:      result{Version: jsonVersion, Command: "smokesim", Diagnostics: []diag.Diagnostic{}},
			AtlasFormat: atlasFormat, Flow: flow, View: view, Grid: baked.Grid, CellMetres: math.Round(baked.DX*1e6) / 1e6,
			Frames: frames, Cols: min(cols, frames), Rows: (frames + min(cols, frames) - 1) / min(cols, frames),
			CellWidth: cw, CellHeight: ch, Width: sheet.Atlas.Width, Height: sheet.Atlas.Height, FPS: fps, Loop: loop, LoopFrames: loopFrames,
			Steps: baked.Steps, PeakDensity: math.Round(baked.PeakDensity*1e6) / 1e6,
			GOARCH: runtime.GOARCH, PixelSHA256: renderanime.PixelHash(sheet.Sheet),
		}
		if doc.Atlas, doc.ImportSidecar, err = sheet.Write(out, atlasFormat); err != nil {
			return err
		}
		doc.File = out
		if normals {
			doc.NormalAtlas = spritesheet.NormalAtlasPath(out)
		}
		if motion {
			doc.MotionAtlas = spritesheet.MotionAtlasPath(out)
			doc.MotionRange = motionRange
		}
		if sixWay {
			if doc.SixWayPositive, doc.SixWayNegative, doc.SixWaySidecar, err = writeSmokeSixWay(out, baked, view, cols, fps, loop); err != nil {
				return err
			}
		}
		if volume != nil {
			if doc.Volume, err = writeSmokeVolumes(volumeDir, baked, volumeFormats, volumeEvery, fps); err != nil {
				return err
			}
		}
		doc.MS = time.Since(t0).Milliseconds()
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%dx%d, %d frames of %dx%d, grid %dx%dx%d, %d steps)\n%s\n", out, doc.Width, doc.Height, frames, cw, ch,
				baked.Grid[0], baked.Grid[1], baked.Grid[2], baked.Steps, doc.Atlas)
			for _, p := range []string{doc.NormalAtlas, doc.MotionAtlas, doc.SixWayPositive, doc.SixWayNegative, doc.SixWaySidecar} {
				if p != "" {
					fmt.Fprintln(w, p)
				}
			}
			if v := doc.Volume; v != nil {
				fmt.Fprintf(w, "%s (%d volumes of %dx%dx%d cells, %d files)\n", v.Meta, v.Frames, v.Resolution[0], v.Resolution[1], v.Resolution[2], v.Files)
			}
		})
	}
}

// parseSmokeSize reads one positive size or a positive x,y,z.
func parseSmokeSize(s string) ([3]float64, error) {
	if !strings.Contains(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || !(v > 0) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want a positive size or x,y,z, got %q", s)
		}
		return [3]float64{v, v, v}, nil
	}
	v, err := parseVec3CSV(s)
	if err != nil {
		return v, err
	}
	if v[0] < 0 || v[1] < 0 || v[2] < 0 {
		return v, fmt.Errorf("sizes must be >= 0, got %q", s)
	}
	return v, nil
}

func srgbToLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}
