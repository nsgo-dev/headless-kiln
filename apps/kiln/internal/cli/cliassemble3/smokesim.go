package cliassemble3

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokensgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// smokesimCommand bakes a Mantaflow-style smoke and fire simulation into a flipbook sprite sheet.
var SmokesimCommand = &cliassemble2.Command{
	Name:    "smokesim",
	Summary: "Simulate Blender-style smoke and fire (Mantaflow gas domain) and bake it into a flipbook sprite sheet with an atlas, normals, motion vectors and six-way lightmaps; for a quick procedural sheet use kiln gen tex flipbook, and for one still sprite kiln gen tex smoke",
	Define:  defineSmokesim,
}

func defineSmokesim(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, atlasFormat                        string
		res, frames, fps, substeps, warmup      int
		cols, cellSize, pressureIters, loopN    int
		domainStr, view, flow, emitter          string
		posStr, sizeStr, velStr, lightStr       string
		smokeColor, boundary, solver            string
		temperature, density, flameRate, burst  float64
		buoyDensity, buoyHeat, vorticity, dissp float64
		flameSmoke, burn, ignition, maxTemp     float64
		turbulence, absorption, flameIntensity  float64
		detail                                  float64
		motionRange                             float64
		volumeDir, volumeFormat                 string
		volumeEvery, volumeRes                  int
		volumeVelocity                          bool
		seed                                    int64
		selfShadow, normals, motion, loop       bool
		sixWay, fogFit                          bool
		engine, fogFrame, device                string
		asJSON                                  bool
	)
	fs.StringVar(&out, "o", "", "output sprite sheet `.png`; the atlas JSON, import sidecar and any _normal.png and _motion.png are written beside it (required)")
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "atlas JSON `format`: texturepacker (JSON Hash with an Aseprite frame tag, which NSGo Game's sprite.LoadAtlas reads) or kiln")
	fs.IntVar(&res, "resolution", 64, fmt.Sprintf("simulation cells along the domain's longest side (8-%d)", smokesim.MaxRes))
	fs.StringVar(&domainStr, "domain", "1,2,1", "domain size `x,y,z` in metres; y is up and the emitter sits on its floor")
	fs.IntVar(&frames, "frames", 32, "frames to bake (1-1024)")
	fs.IntVar(&fps, "fps", 24, "frame rate, fps*substeps at most 240")
	fs.IntVar(&substeps, "substeps", 0, "simulation steps per frame; 0 takes as many as the speed of the gas needs, or one with -solver nsgo")
	fs.StringVar(&solver, "solver", "", "gas `solver`: sharp, kiln's own, which keeps the small eddies that make smoke billow and flames lick, or nsgo, the smoother one NSGo Game runs live, which alone runs on a GPU (default sharp, nsgo with -device gpu)")
	fs.IntVar(&warmup, "warmup", 0, "frames simulated before the first baked one (default 2 seconds with -loop and no -burst, so that the loop holds the steady gas and not its start, else 0)")
	fs.IntVar(&cols, "cols", 8, "sheet columns; frames fill rows from the top left")
	fs.IntVar(&cellSize, "cell-size", 128, "frame size in `pixels` along its longer side (8-1024); the other follows the domain's aspect")
	fs.StringVar(&view, "view", smokesim.ViewFront, "orthographic `view`: front (along -z), side (along -x) or top (down -y)")
	fs.StringVar(&flow, "type", smokesim.FlowSmoke, "flow `type`: smoke, fire, or both (Blender's Fire + Smoke)")
	fs.StringVar(&emitter, "emitter", "", "emitter `shape`: disc, a rough patch lying flat, sphere, box, plane or mesh:<file.glb|.gltf|.obj|.stl>, which burns and smokes from its surface (default disc, sphere with -solver nsgo)")
	fs.StringVar(&posStr, "emitter-pos", "", "emitter centre `x,y,z` in metres, x and z from the domain's centre, y from its floor (default on the floor for a disc, else 0,0.1*height,0)")
	fs.StringVar(&sizeStr, "emitter-size", "", "emitter `size` in metres, one value or x,y,z: a disc's width, thickness and depth, or its diameter alone, a sphere's diameter, a box's extent, a plane's width and depth, or a mesh's longest side (default a quarter of the narrower floor side, 0.4 of it for a disc)")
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
	fs.IntVar(&pressureIters, "pressure-iters", 64, "red-black Gauss-Seidel pressure iterations per step of -solver nsgo (1-128); sharp solves the pressure exactly")
	fs.Float64Var(&turbulence, "turbulence", 0.3, "speed in m/s of the seeded eddies, of several sizes, that stir the gas (>= 0); above 0 what the emitter gives off is uneven too, thinning towards its rim; with -solver nsgo it is noise added to the emitter's velocity, and only a fire's fuel is patchy")
	fs.Float64Var(&detail, "detail", 1, "strength of the eddies finer than the grid that -solver sharp gives the picture (>= 0): they ride on the gas and tear its smoke into wisps and its flames into licks at twice the resolution; 0 leaves the picture at the grid's own, at which -volume always writes")
	fs.Int64Var(&seed, "seed", 0, "turbulence noise `seed`")
	fs.Float64Var(&absorption, "absorption", 12, "extinction per metre of one unit of density (> 0)")
	fs.StringVar(&lightStr, "light", "-1,1.5,1", "direction `x,y,z` toward the directional light")
	fs.BoolVar(&selfShadow, "self-shadow", true, "shadow the smoke by its own density")
	fs.StringVar(&smokeColor, "smoke-color", "#b3b3b3", "smoke albedo `#rrggbb`")
	fs.Float64Var(&flameIntensity, "flame-intensity", 25, "flame glow per metre (>= 0); about 7 is a dim fire, 60 a glaring one")
	fs.BoolVar(&normals, "normals", false, "also write a _normal.png sheet of view-space normals from the density gradient")
	fs.BoolVar(&motion, "motion-vectors", false, "also write a _motion.png sheet of screen-space motion, R and G = 0.5 + offset right and down per frame / (2 * -motion-range)")
	fs.BoolVar(&sixWay, "sixway", false, "also write six-way lightmaps for Unity VFX Graph's Six-way Smoke Lit and Unreal: _sixway_positive.png (light from the right, top and back, opacity in A) and _sixway_negative.png (left, bottom and front, flame emission in A), self-shadowed from each side, with a _sixway.json of the channels and engine setup")
	fs.Float64Var(&motionRange, "motion-range", motionvec.DefaultRange, "per-frame offset, as a fraction of the frame, at the edge of the motion encoding (> 0)")
	fs.BoolVar(&loop, "loop", false, "simulate -loop-frames more frames and crossfade their gas into the first, so the sheet loops")
	fs.IntVar(&loopN, "loop-frames", 0, "frames crossfaded by -loop (default a quarter of -frames)")
	fs.StringVar(&volumeDir, "volume", "", "also write every frame's density, temperature and, for fire, flame as 3D grids into `directory`, with a volume.json of their bounds, ranges and engine axes")
	fs.StringVar(&volumeFormat, "volume-format", "slices-png", "comma-separated volume `encodings`: "+strings.Join(clispatial.SmokeVolumeFormats, ", ")+"; slices-png is one 16-bit atlas of the Z slices per channel and frame, in sdfbake's layout, and vdb one sparse OpenVDB file a frame with every channel, Z up, for Blender, Houdini and Unreal's Heterogeneous Volumes")
	fs.IntVar(&volumeEvery, "volume-every", 1, "write a volume every `N` frames of the sheet, from the first")
	fs.IntVar(&volumeRes, "volume-res", 0, "box-filter the volumes down to `N` cells along the domain's longest side (default the simulation's)")
	fs.BoolVar(&volumeVelocity, "volume-velocity", false, "also write the velocity at cell centres in m/s, which kiln vectorfield -from-smokesim reads")
	fs.StringVar(&engine, "engine", "", "also write the gas for an `engine` beside -o: nsgo (<stem>.scene.yaml, an NSGo Game scene whose smokeDomain object runs the simulation live, its source rate calibrated by running it, with a report of the settings it carries approximately or not at all)")
	fs.BoolVar(&fogFit, "fog-fit", false, "with -engine nsgo, also fit a fogVolume (box, ellipsoid or cylinder, whichever fits best) to the simulated density by least squares and add it to the scene hidden, a static haze for distant or low-end views")
	fs.StringVar(&fogFrame, "fog-frame", "mean", "density -fog-fit fits: mean (averaged over every frame), last, or a sheet frame `N` from 0")
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` the gas solver's steps run on: cpu (bit-exact per GOARCH, so the sheet is the same on every machine), gpu (-solver nsgo in NSGo Game's gpufluid compute shaders on the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; it reads the grids back every step it emits, which limits the gain: 1.3 to 2 times faster on an Apple M1 Max, but slower at -resolution 128 on a discrete AMD Radeon RX 6900 XT; its grids follow the cpu's within 1e-5 of their peaks; fails where there is none and with -type fire or both, -motion-vectors, -emitter-vel or a -turbulence above 0, which it cannot simulate) or auto (gpu when there is one and -solver nsgo needs none of those, else cpu, recorded as deviceFallback). Emitting and rendering stay on the CPU")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		t0 := time.Now()
		if len(args) != 0 {
			return clicore.Usagef("smokesim takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("smokesim needs -o <sheet.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		if atlasFormat != spritesheet.FormatTexturePacker && atlasFormat != spritesheet.FormatKiln {
			return clicore.Usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		}
		switch {
		case frames < 1 || frames > 1024:
			return clicore.Usagef("-frames must be between 1 and 1024, got %d", frames)
		case fps < 1 || substeps < 0 || fps*max(substeps, 1) > 240:
			return clicore.Usagef("-fps must be >= 1 and -substeps >= 0 with fps*substeps at most 240, got %d and %d", fps, substeps)
		case warmup < 0:
			return clicore.Usagef("-warmup must be >= 0, got %d", warmup)
		case cols < 1:
			return clicore.Usagef("-cols must be >= 1, got %d", cols)
		case cellSize < 8 || cellSize > 1024:
			return clicore.Usagef("-cell-size must be between 8 and 1024, got %d", cellSize)
		case !(absorption > 0) || math.IsInf(absorption, 0):
			return clicore.Usagef("-absorption must be > 0, got %v", absorption)
		case !(flameIntensity >= 0) || math.IsInf(flameIntensity, 0):
			return clicore.Usagef("-flame-intensity must be >= 0, got %v", flameIntensity)
		case !(motionRange > 0) || math.IsInf(motionRange, 0):
			return clicore.Usagef("-motion-range must be > 0, got %v", motionRange)
		case !(burst >= 0) || math.IsInf(burst, 0):
			return clicore.Usagef("-burst must be >= 0, got %v", burst)
		}
		if view != smokesim.ViewFront && view != smokesim.ViewSide && view != smokesim.ViewTop {
			return clicore.Usagef("-view must be front, side or top, got %q", view)
		}
		dev, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		itersSet := false
		fs.Visit(func(f *flag.Flag) { itersSet = itersSet || f.Name == "pressure-iters" })
		switch {
		case solver == "" && dev == rendercore.DeviceGPU:
			solver = smokesim.SolverNSGo
		case solver == "":
			solver = smokesim.SolverSharp
		case solver != smokesim.SolverSharp && solver != smokesim.SolverNSGo:
			return clicore.Usagef("-solver must be %s or %s, got %q", smokesim.SolverSharp, smokesim.SolverNSGo, solver)
		}
		domain, err := clispatial.ParseVec3CSV(domainStr)
		if err != nil {
			return clicore.Usagef("-domain: %v", err)
		}
		if !(domain[0] > 0 && domain[1] > 0 && domain[2] > 0) {
			return clicore.Usagef("-domain sides must be > 0, got %q", domainStr)
		}
		vel, err := clispatial.ParseVec3CSV(velStr)
		if err != nil {
			return clicore.Usagef("-emitter-vel: %v", err)
		}
		light, err := clispatial.ParseVec3CSV(lightStr)
		if err != nil {
			return clicore.Usagef("-light: %v", err)
		}
		if light == [3]float64{} {
			return clicore.Usagef("-light must not be zero")
		}
		if emitter == "" {
			if emitter = smokesim.ShapeDisc; solver == smokesim.SolverNSGo {
				emitter = smokesim.ShapeSphere
			}
		}
		s, disc := min(domain[0], domain[2])/4, emitter == smokesim.ShapeDisc
		if disc {
			s *= 1.6
		}
		size := [3]float64{s, s, s}
		if sizeStr != "" {
			if size, err = clispatial.ParseSmokeSize(sizeStr); err != nil {
				return clicore.Usagef("-emitter-size: %v", err)
			}
		}
		if disc && !strings.Contains(sizeStr, ",") {
			size[1] /= 6
		}
		pos := [3]float64{0, 0.1 * domain[1], 0}
		if disc {
			pos[1] = 0.03*domain[1] + size[1]/2
		}
		if posStr != "" {
			if pos, err = clispatial.ParseVec3CSV(posStr); err != nil {
				return clicore.Usagef("-emitter-pos: %v", err)
			}
		}
		col, err := climesh.ParseNamedHexColor("-smoke-color", smokeColor)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		loopFrames := 0
		if loop {
			loopFrames = loopN
			if loopFrames == 0 {
				loopFrames = max(1, frames/4)
			}
			if loopFrames < 1 || loopFrames > frames {
				return clicore.Usagef("-loop-frames must be between 1 and -frames (%d), got %d", frames, loopFrames)
			}
			if burst == 0 && !clicore.FlagSet(fs, "warmup") {
				warmup = 2 * fps
			}
		} else if loopN != 0 {
			return clicore.Usagef("-loop-frames needs -loop")
		}

		if engine != "" && engine != "nsgo" {
			return clicore.Usagef("-engine takes nsgo, got %q", engine)
		}
		if fogFit && engine == "" {
			return clicore.Usagef("-fog-fit needs -engine nsgo")
		}
		fogIndex, fogMean := frames-1, true
		fogFrameSet := false
		fs.Visit(func(f *flag.Flag) { fogFrameSet = fogFrameSet || f.Name == "fog-frame" })
		if fogFrameSet && !fogFit {
			return clicore.Usagef("-fog-frame needs -fog-fit")
		}
		switch fogFrame {
		case "mean":
		case "last":
			fogMean = false
		default:
			n, err := strconv.Atoi(fogFrame)
			if err != nil || n < 0 || n >= frames {
				return clicore.Usagef("-fog-frame takes a frame from 0 to %d, last or mean, got %q", frames-1, fogFrame)
			}
			fogIndex, fogMean = n, false
		}
		em := smokesim.Emitter{Shape: emitter, Center: pos, Size: size, Velocity: vel, Temperature: temperature, Density: density, FuelAmount: flameRate, Burst: burst}
		if file, ok := strings.CutPrefix(emitter, "mesh:"); ok {
			if file == "" {
				return clicore.Usagef("-emitter mesh: needs a file, as mesh:<file.glb>")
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
			return clicore.Usagef("-emitter mesh needs a file, as mesh:<file.glb>")
		}
		var volume *smokesim.VolumeOptions
		var volumeFormats []string
		if volumeDir == "" {
			set := false
			fs.Visit(func(f *flag.Flag) { set = set || strings.HasPrefix(f.Name, "volume-") })
			if set {
				return clicore.Usagef("-volume-format, -volume-every, -volume-res and -volume-velocity need -volume <dir>")
			}
		} else {
			if volumeEvery < 1 {
				return clicore.Usagef("-volume-every must be >= 1, got %d", volumeEvery)
			}
			if volumeFormats, err = clispatial.ParseSmokeVolumeFormats(volumeFormat); err != nil {
				return clicore.Usagef("%v", err)
			}
			volume = &smokesim.VolumeOptions{Every: volumeEvery, Velocity: volumeVelocity}
		}
		simOpts := smokesim.Options{
			Res: res, Domain: domain, DT: 1 / float64(fps*max(substeps, 1)), Solver: solver, Flow: flow, Boundary: boundary, PressureIters: pressureIters,
			BuoyancyDensity: buoyDensity, BuoyancyHeat: buoyHeat, Vorticity: vorticity, Dissipation: dissp,
			Burn: burn, FlameSmoke: flameSmoke, IgnitionTemp: ignition, MaxTemp: maxTemp,
			Turbulence: turbulence, Detail: detail, Seed: seed, Emitters: []smokesim.Emitter{em},
		}
		if err := simOpts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		cw, ch, err := smokesim.FrameSize(simOpts, view, cellSize)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if volume != nil {
			dims := smokesim.GridDims(simOpts)
			if volumeRes != 0 {
				if dims, err = smokesim.VolumeDims(simOpts, volumeRes); err != nil {
					return clicore.Usagef("-volume-res: %v", err)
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
			if b := count * dims[0] * dims[1] * dims[2] * channels * 4; b > clispatial.SmokeVolumeMaxBytes {
				return clicore.Usagef("%d volumes of %dx%dx%d cells need %d MiB, more than %d MiB; raise -volume-every or lower -volume-res", count, dims[0], dims[1], dims[2], b>>20, clispatial.SmokeVolumeMaxBytes>>20)
			}
		}
		var masses, glow, fogSum []float64
		var inspect func(int, *smokesim.Sim)
		if engine != "" {
			masses = make([]float64, frames)
			if flow != smokesim.FlowSmoke {
				glow = make([]float64, frames)
			}
			inspect = func(i int, s *smokesim.Sim) {
				d := s.Density()
				for _, x := range d {
					masses[i] += float64(x)
				}
				if glow != nil {
					glow[i] = smokensgo.FlameGlow(s.Flame)
				}
				if fogFit && (fogMean || i == fogIndex) {
					if fogSum == nil {
						fogSum = make([]float64, len(d))
					}
					for c, x := range d {
						fogSum[c] += float64(x)
					}
				}
			}
		}
		bakeOpts := smokesim.BakeOptions{
			Sim: simOpts,
			Render: smokesim.RenderOptions{
				View: view, Width: cw, Height: ch, Absorption: absorption, Light: light, SelfShadow: selfShadow,
				SmokeColor:     [3]float64{clispatial.SrgbToLinear(col.R), clispatial.SrgbToLinear(col.G), clispatial.SrgbToLinear(col.B)},
				FlameIntensity: flameIntensity, Normals: normals, Motion: motion, MotionRange: motionRange, SixWay: sixWay,
			},
			Frames: frames, Warmup: warmup, Substeps: substeps, FPS: float64(fps), Loop: loop, LoopFrames: loopFrames, Volume: volume, Inspect: inspect,
		}
		var deviceDoc clicore.DeviceDoc
		if gap := smokesim.SmokeGPUGap(bakeOpts); gap != "" && dev != rendercore.DeviceCPU {
			reason := "NSGo Game's GPU gas solver cannot run kiln's " + gap
			if dev == rendercore.DeviceGPU {
				return clicore.Usagef("-device gpu: %s", reason)
			}
			deviceDoc = clicore.DeviceDocOf(rendercore.CPUDeviceInfo(rendercore.DeviceAuto, reason))
		} else {
			hw, info, err := rendercore.OpenComputeDevice(dev)
			if err != nil {
				return err
			}
			if hw != nil {
				defer hw.Close()
			}
			deviceDoc = clicore.DeviceDocOf(info)
			bakeOpts.Hardware = hw
		}
		baked, err := smokesim.Bake(bakeOpts)
		if err != nil {
			if bakeOpts.Hardware != nil {
				return err
			}
			return clicore.Usagef("%v", err)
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
		doc := clispatial.SmokesimResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "smokesim", Diagnostics: []diag.Diagnostic{}},
			DeviceDoc:   deviceDoc,
			AtlasFormat: atlasFormat, Flow: flow, Solver: solver, View: view, Grid: baked.Grid, CellMetres: math.Round(baked.DX*1e6) / 1e6,
			Frames: frames, Cols: min(cols, frames), Rows: (frames + min(cols, frames) - 1) / min(cols, frames),
			CellWidth: cw, CellHeight: ch, Width: sheet.Atlas.Width, Height: sheet.Atlas.Height, FPS: fps, Loop: loop, LoopFrames: loopFrames,
			Steps: baked.Steps, PeakDensity: math.Round(baked.PeakDensity*1e6) / 1e6,
			GOARCH: runtime.GOARCH, PixelSHA256: renderanime.PixelHash(sheet.Sheet),
		}
		if itersSet && solver == smokesim.SolverSharp {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Info, Code: "flag-unused", Message: "-pressure-iters does nothing: the sharp solver solves the pressure exactly; only -solver nsgo iterates"})
		}
		if clicore.FlagSet(fs, "detail") && detail > 0 && solver != smokesim.SolverSharp {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Info, Code: "flag-unused", Message: "-detail does nothing with -solver nsgo"})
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
			if doc.SixWayPositive, doc.SixWayNegative, doc.SixWaySidecar, err = clispatial.WriteSmokeSixWay(out, baked, view, cols, fps, loop); err != nil {
				return err
			}
		}
		if volume != nil {
			if doc.Volume, err = clispatial.WriteSmokeVolumes(volumeDir, baked, volumeFormats, volumeEvery, fps); err != nil {
				return err
			}
		}
		if engine == "nsgo" {
			o := smokensgo.Options{
				Name: strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)), Sim: simOpts, FPS: fps, Substeps: max(substeps, 1), Frames: frames, Warmup: warmup, Loop: loop,
				Look:   smokensgo.Look{Absorption: absorption, SmokeColor: fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B), FlameIntensity: flameIntensity, SelfShadow: selfShadow, Light: light},
				Masses: masses, Glow: glow,
			}
			if fogFit {
				label := fogFrame
				if fogMean {
					for c := range fogSum {
						fogSum[c] /= float64(frames)
					}
				} else {
					label = strconv.Itoa(fogIndex)
				}
				o.Fog, o.FogFrame = &smokensgo.Grid{Dims: baked.Grid, DX: baked.DX, Density: fogSum}, label
			}
			scene, rep, err := smokensgo.Build(o)
			if err != nil {
				return err
			}
			data, err := sceneformat.Encode(scene)
			if err != nil {
				return err
			}
			rep.Scene = strings.TrimSuffix(out, filepath.Ext(out)) + ".scene.yaml"
			if err := mediaexr.WriteFile(rep.Scene, data); err != nil {
				return err
			}
			doc.NSGo = rep
		}
		doc.MS = time.Since(t0).Milliseconds()
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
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
			if r := doc.NSGo; r != nil {
				fmt.Fprintf(w, "%s (smokeDomain %q, %d cells along its longest side at %g steps/s, source density %v, smoke %gx kiln's", r.Scene, r.Domain, r.Resolution, r.StepRate, r.Densities, r.MassRatio)
				if f := r.Fog; f != nil {
					fmt.Fprintf(w, "; fogVolume %q, a %s of density %g fitted to frame %s, error %g", f.Object, f.Shape, f.Density, f.Frame, f.Error)
				}
				fmt.Fprintln(w, ")")
				for _, u := range r.Unmapped {
					fmt.Fprintf(w, "  %s %s (%s): %s\n", u.Flag, u.Value, u.Mapping, u.Note)
				}
			}
		})
	}
}
