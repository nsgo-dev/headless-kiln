package clirestored

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// clothsimCommand simulates draped cloth and wind-blown flags or banners with Position-Based Dynamics
// and exports either a static draped GLB or a morph-target animated GLB.
var ClothsimCommand = &cliassemble2.Command{
	Name:    "clothsim",
	Args:    "[input]",
	Summary: "Simulate draped cloth, wind-blown flags or banners and cloth that follows an animated body with PBD, as a static or morph-animated GLB, a Vertex Animation Texture (VAT) bundle, an Alembic cache or a skinned simbones mesh",
	Define:  defineClothSim,
}

type ClothSimResult struct {
	clicore.JSONResult
	Input   string                         `json:"input,omitempty"`
	Collide string                         `json:"collide,omitempty"`
	File    string                         `json:"file,omitempty"`
	Bytes   int                            `json:"bytes,omitempty"`
	Stats   *sceneclothproxy.ClothSimStats `json:"stats,omitempty"`
	// Format is set for -format vat and abc; OutDir and MetadataFile for vat.
	Format       string                           `json:"format,omitempty"`
	OutDir       string                           `json:"outDir,omitempty"`
	MetadataFile string                           `json:"metadataFile,omitempty"`
	VAT          *sceneclothproxy.VATMetadata     `json:"vat,omitempty"`
	Alembic      *authorbuild.AlembicExportReport `json:"alembic,omitempty"`
	SimBones     *sceneclothproxy.SimBonesReport  `json:"simbones,omitempty"`
	// DeviceDoc is where the solver ran (-device).
	clicore.DeviceDoc
}

// Output formats of kiln clothsim.
const (
	clothSimFormatGLB = "glb"
	clothSimFormatVAT = "vat"
	clothSimFormatABC = "abc"
)

// clothStretchWarn is the mean stretch from which clothsim warns.
const clothStretchWarn = 0.05

func defineClothSim(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		preset     string
		sizeStr    string
		resStr     string
		colorHex   string
		stiffness  float64
		damping    float64
		substeps   int
		gravity    float64
		pin        string
		windStr    string
		turbulence float64
		seed       int64
		collide    string
		floorYStr  string
		thickness  float64
		frames     int
		fps        int
		animate    bool
		loop       bool
		out        string
		asJSON     bool

		pressure       float64
		pressureScale  float64
		pressureFactor float64
		targetVolume   float64
		fluidDensity   float64
		pressureVGroup string
		internal       bool
		internalMaxLen float64
		internalMaxDiv float64
		shrinkMin      float64

		tearThreshold float64
		tearMax       int

		selfCollide  bool
		selfDistance float64
		selfFriction float64
		selfClamp    float64
		selfVGroup   string

		warmup   int
		bodyPath string
		clipName string
		pinJoint string
		format   string
		outDir   string
		simBones int
		device   string
	)

	fs.StringVar(&preset, "preset", "", fmt.Sprintf("built-in cloth sheet `preset`: %s (default %s when no input mesh is given)", strings.Join(sceneclothproxy.ClothPresets(), ", "), sceneclothproxy.DefaultClothPreset))
	fs.StringVar(&sizeStr, "size", "", "cloth sheet `W,H` in metres for built-in presets (empty uses preset default)")
	fs.StringVar(&resStr, "resolution", fmt.Sprintf("%d,%d", sceneclothproxy.DefaultClothResX, sceneclothproxy.DefaultClothResY), fmt.Sprintf("grid subdivisions `NX,NY` (%d-%d per axis) for built-in presets", sceneclothproxy.MinClothRes, sceneclothproxy.MaxClothRes))
	fs.StringVar(&colorHex, "color", "", "double-sided PBR base color `#rrggbb` (empty uses preset default or input material)")
	fs.Float64Var(&stiffness, "stiffness", sceneclothproxy.DefaultClothStiffness, "PBD constraint `stiffness` in [0, 1]")
	fs.Float64Var(&damping, "damping", sceneclothproxy.DefaultClothDamping, fmt.Sprintf("per-frame velocity `damping` in [%g, %g]", sceneclothproxy.MinClothDamping, sceneclothproxy.MaxClothDamping))
	fs.IntVar(&substeps, "substeps", 0, fmt.Sprintf("PBD solver `substeps` per frame (1-%d), each sweeping the springs six times; 0 takes 0.4 per edge along the cloth's longest side at 24 fps, at least 10, of one sweep each, so fine cloth stretches no more than coarse", sceneclothproxy.MaxClothSubsteps))
	fs.Float64Var(&gravity, "gravity", sceneclothproxy.DefaultClothGravity, "vertical `gravity` acceleration in m/s^2")
	fs.StringVar(&pin, "pin", "", fmt.Sprintf("pinned vertices `mode`: %s (empty uses preset default, or top for an input mesh); vcolor pins the input mesh's vertices whose COLOR_0 red is 0 and weighs down those between 0 and 1, and auto is vcolor when some red is below 0.5, else the default", strings.Join(sceneclothproxy.ClothPinModes(), ", ")))
	fs.StringVar(&windStr, "wind", "0,0,0", "wind velocity vector `vx,vy,vz` in m/s")
	fs.Float64Var(&turbulence, "turbulence", sceneclothproxy.DefaultClothTurbulence, "Perlin wind `turbulence` intensity (>= 0, relative to wind speed)")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for wind Perlin turbulence")
	fs.StringVar(&collide, "collide", "", "optional collision obstacle mesh `file` ("+clicore.ModelArgExts+")")
	fs.StringVar(&floorYStr, "floor-y", "", "optional horizontal floor plane `Y` coordinate in metres")
	fs.Float64Var(&thickness, "thickness", sceneclothproxy.DefaultClothThickness, "collision surface offset `thickness` in metres (>= 0), also the clearance from the -body's capsules")
	fs.IntVar(&frames, "frames", 0, fmt.Sprintf("simulation `frames` (0 uses %d static or %d with -animate; max %d)", sceneclothproxy.DefaultClothStaticFrames, sceneclothproxy.DefaultClothAnimFrames, sceneclothproxy.MaxClothFrames))
	fs.IntVar(&fps, "fps", sceneclothproxy.DefaultClothFPS, fmt.Sprintf("simulation and animation `fps` (1-%d)", sceneclothproxy.MaxClothFPS))
	fs.BoolVar(&animate, "animate", false, "bake frames as morph-target keyframe animation with a glTF weights channel")
	fs.BoolVar(&loop, "loop", false, "smoothly blend the last 25% of frames into frame 0 for a seamless loop (needs -animate)")
	fs.StringVar(&out, "o", "", "output `file`: the .glb, or the .abc of -format abc (required except for -format vat)")
	fs.IntVar(&warmup, "warmup", 0, fmt.Sprintf("settle `frames` (0-%d) simulated before the first captured frame; with -body they move it from its rest pose to the clip's first frame", sceneclothproxy.MaxClothWarmup))
	fs.StringVar(&bodyPath, "body", "", "skinned body `file` (.glb, .gltf or scene.yaml) the cloth follows through -clip, turning on -animate: it collides with capsules fitted to the body's bones, kept -thickness clear of them, its pinned vertices follow their joints, and one frame is captured per clip frame at -fps")
	fs.StringVar(&clipName, "clip", "", "-body: embedded clip `name` or 0-based index to play (the only clip when omitted; required when the body has several)")
	fs.StringVar(&pinJoint, "pin-joint", "", "-body: joint `name` every pinned vertex follows (default each the heaviest joint of the nearest body vertex)")
	fs.StringVar(&format, "format", clothSimFormatGLB, "output `format`: glb writes -o; vat and abc turn on -animate, vat writing a soft Vertex Animation Texture bundle into -out-dir as kiln vat does and abc an Alembic geometry cache sampled at -fps to -o")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` of -format vat: textures, mesh.glb and vat.json")
	fs.IntVar(&simBones, "simbones", 0, fmt.Sprintf("convert the animation into a skinned mesh of `N` fitted bones (1-%d), as kiln simbones does, for engines without vertex animation, turning on -animate (0 is off, -format glb only)", sceneclothproxy.MaxSimBonesBones))
	fs.Float64Var(&pressure, "pressure", 0, "uniform internal air `pressure` of a closed mesh, positive inflates; any pressure flag turns pressure on, which also holds the rest (or -target-volume) volume")
	fs.Float64Var(&pressureScale, "pressure-scale", scenevertex.DefaultClothPressureScale, "Blender's Pressure Scale `factor` (>= 0) on the volume term and -pressure")
	fs.Float64Var(&pressureFactor, "pressure-factor", scenevertex.DefaultClothPressureScale, "Blender's pressure_factor, the same `factor` as -pressure-scale under its Python name")
	fs.Float64Var(&targetVolume, "target-volume", 0, "`volume` in cubic metres the pressure holds (0 is the rest volume)")
	fs.Float64Var(&fluidDensity, "fluid-density", 0, "`density` in kg/l of fluid inside (positive, weighing the bottom down) or outside (negative, buoyancy) for a hydrostatic pressure gradient")
	fs.StringVar(&pressureVGroup, "pressure-vgroup", "", "weight the pressure per vertex of the input mesh by a `channel`: joint:<name> (that joint's skin weights) or color:r|g|b|a (a COLOR_0 channel)")
	fs.BoolVar(&internal, "internal-springs", false, "tie each vertex to the opposite side of a closed mesh along its inward normal, as Blender's Internal Springs")
	fs.Float64Var(&internalMaxLen, "internal-spring-max-length", 0, "longest internal spring `length` in metres (0 is unlimited)")
	fs.Float64Var(&internalMaxDiv, "internal-spring-max-diversion", scenevertex.DefaultClothInternalSpringMaxDiversion, fmt.Sprintf("cone half-angle in `degrees` [0, %g) by which internal spring rays may stray from the inward normal", scenevertex.MaxClothInternalSpringMaxDiversion))
	fs.Float64Var(&shrinkMin, "shrink-min", 0, fmt.Sprintf("Blender's Shrinking Factor: springs rest at 1 - `factor` of their modelled length, in [%g, %g)", scenevertex.MinClothShrink, scenevertex.MaxClothShrink))
	fs.Float64Var(&tearThreshold, "tear-threshold", 0, "stretch `ratio` (> 1) past which a spring breaks; the mesh splits along edges whose spring broke, and pinned cloth may stretch that far from its pins (0 is off)")
	fs.IntVar(&tearMax, "tear-max", 0, "at most `n` springs break per frame, for stable tears (0 is unlimited; needs -tear-threshold)")
	fs.BoolVar(&selfCollide, "self-collision", false, "keep the cloth from passing through itself with vertex-face and edge-edge contacts, as Blender's Self Collisions")
	fs.Float64Var(&selfDistance, "self-distance", scenevertex.DefaultClothSelfDistance, fmt.Sprintf("Blender's Self Collision Distance: `metres` [%g, %g] the cloth keeps between its own layers", scenevertex.MinClothSelfDistance, scenevertex.MaxClothSelfDistance))
	fs.Float64Var(&selfFriction, "self-friction", scenevertex.DefaultClothSelfFriction, fmt.Sprintf("Blender's Self Collision Friction `factor` in [0, %g]", scenevertex.MaxClothSelfFriction))
	fs.Float64Var(&selfClamp, "self-impulse-clamp", 0, "Blender's Impulse Clamping: the largest separation `speed` in m/s one self contact may add (0 is off)")
	fs.StringVar(&selfVGroup, "self-vgroup", "", "leave input-mesh vertices with a positive weight in a `channel` out of self collision: joint:<name> or color:r|g|b|a")
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` the solver's frames run on: cpu (float64 Gauss-Seidel PBD, bit-exact per GOARCH, so the cloth is the same on every machine), gpu (NSGo Game's gpuxpbd float32 compute solver on the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster on fine sheets; on a 24x24 sheet its vertices follow the cpu's within 0.25% of the sheet's size on average; fails where there is none and with -wind, -collide, pressure, -self-collision, -tear-threshold or -body, which it cannot simulate) or auto (gpu when there is one and the cloth needs none of those, else cpu, recorded as deviceFallback)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("clothsim takes at most one input mesh file, got %d", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		format = strings.ToLower(strings.TrimSpace(format))
		switch format {
		case clothSimFormatGLB:
			if out == "" {
				return clicore.Usagef("clothsim needs -o <out.glb>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
		case clothSimFormatABC:
			if out == "" || !strings.EqualFold(filepath.Ext(out), ".abc") {
				return clicore.Usagef("clothsim -format abc needs -o <out.abc>")
			}
		case clothSimFormatVAT:
			if outDir == "" {
				return clicore.Usagef("clothsim -format vat needs -out-dir <dir>")
			}
			if out != "" {
				return clicore.Usagef("-o does not apply to -format vat, which writes into -out-dir")
			}
		default:
			return clicore.Usagef("-format must be glb, vat or abc, got %q", format)
		}
		if outDir != "" && format != clothSimFormatVAT {
			return clicore.Usagef("-out-dir needs -format vat")
		}
		if simBones < 0 || simBones > sceneclothproxy.MaxSimBonesBones {
			return clicore.Usagef("-simbones must be between 0 and %d, got %d", sceneclothproxy.MaxSimBonesBones, simBones)
		}
		if simBones > 0 && format != clothSimFormatGLB {
			return clicore.Usagef("-simbones needs -format glb")
		}
		if bodyPath == "" {
			for _, name := range []string{"clip", "pin-joint"} {
				if set[name] {
					return clicore.Usagef("-%s needs -body", name)
				}
			}
		} else if set["frames"] {
			return clicore.Usagef("-frames does not apply with -body: one frame is captured per clip frame at -fps")
		} else if fps < 1 || fps > sceneclothproxy.MaxClothFPS {
			// Checked before the body is sampled, which poses the whole clip at -fps.
			return clicore.Usagef("-fps must be between 1 and %d, got %d", sceneclothproxy.MaxClothFPS, fps)
		}
		if warmup < 0 || warmup > sceneclothproxy.MaxClothWarmup {
			return clicore.Usagef("-warmup must be between 0 and %d, got %d", sceneclothproxy.MaxClothWarmup, warmup)
		}
		// The animated outputs and a body need the frames captured.
		if format != clothSimFormatGLB || simBones > 0 || bodyPath != "" {
			animate = true
		}
		if loop && !animate {
			return clicore.Usagef("-loop requires -animate")
		}
		dev, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		var tearOpts *sceneclothproxy.ClothTear
		switch {
		case tearThreshold != 0 && !(tearThreshold > 1 && !math.IsInf(tearThreshold, 0)):
			return clicore.Usagef("-tear-threshold must be a stretch ratio > 1 (0 is off), got %g", tearThreshold)
		case tearMax < 0:
			return clicore.Usagef("-tear-max must be >= 0 (0 is unlimited), got %d", tearMax)
		case tearMax > 0 && tearThreshold == 0:
			return clicore.Usagef("-tear-max needs -tear-threshold")
		case tearThreshold != 0 && loop:
			return clicore.Usagef("-tear-threshold cannot be combined with -loop: the loop would close the tears again")
		case tearThreshold != 0 && bodyPath != "":
			return clicore.Usagef("-tear-threshold cannot be combined with -body")
		case tearThreshold != 0:
			tearOpts = &sceneclothproxy.ClothTear{Threshold: tearThreshold, MaxPerFrame: tearMax}
		}

		if set["pressure-scale"] && set["pressure-factor"] {
			return clicore.Usagef("-pressure-scale and -pressure-factor are the same setting; give one")
		}
		if set["pressure-factor"] {
			pressureScale = pressureFactor
		}
		var pressureOpts *scenevertex.ClothPressure
		for _, name := range []string{"pressure", "pressure-scale", "pressure-factor", "target-volume", "fluid-density", "pressure-vgroup"} {
			if set[name] {
				pressureOpts = &scenevertex.ClothPressure{Uniform: pressure, Scale: &pressureScale, TargetVolume: targetVolume, FluidDensity: fluidDensity, VGroup: pressureVGroup}
				break
			}
		}
		if pressureOpts != nil && tearOpts != nil {
			return clicore.Usagef("-tear-threshold cannot be combined with pressure flags: a torn mesh no longer holds air")
		}
		if pressureOpts != nil && strings.TrimSpace(pressureVGroup) != "" && len(args) == 0 {
			return clicore.Usagef("-pressure-vgroup needs an input mesh")
		}
		switch {
		case pressureScale < 0:
			return clicore.Usagef("-pressure-scale must be >= 0, got %g", pressureScale)
		case targetVolume < 0:
			return clicore.Usagef("-target-volume must be >= 0 (0 is the rest volume), got %g", targetVolume)
		case internalMaxLen < 0:
			return clicore.Usagef("-internal-spring-max-length must be >= 0 (0 is unlimited), got %g", internalMaxLen)
		case !(internalMaxDiv >= 0 && internalMaxDiv < scenevertex.MaxClothInternalSpringMaxDiversion):
			return clicore.Usagef("-internal-spring-max-diversion must be in [0, %g) degrees, got %g", scenevertex.MaxClothInternalSpringMaxDiversion, internalMaxDiv)
		case !(shrinkMin >= scenevertex.MinClothShrink && shrinkMin < scenevertex.MaxClothShrink):
			return clicore.Usagef("-shrink-min must be in [%g, %g), got %g", scenevertex.MinClothShrink, scenevertex.MaxClothShrink, shrinkMin)
		}
		if pressureOpts != nil && pressureOpts.VGroup != "" {
			if err := scenevertex.ValidateClothPressureVGroup(pressureOpts.VGroup); err != nil {
				return clicore.Usagef("-pressure-vgroup: %v", err)
			}
		}
		var internalOpts *scenevertex.ClothInternalSprings
		if internal {
			internalOpts = &scenevertex.ClothInternalSprings{MaxLength: internalMaxLen, MaxDiversion: &internalMaxDiv}
		} else if set["internal-spring-max-length"] || set["internal-spring-max-diversion"] {
			return clicore.Usagef("-internal-spring-max-length and -internal-spring-max-diversion need -internal-springs")
		}

		var selfOpts *scenevertex.ClothSelfCollision
		if selfCollide {
			switch {
			case !(selfDistance >= scenevertex.MinClothSelfDistance && selfDistance <= scenevertex.MaxClothSelfDistance):
				return clicore.Usagef("-self-distance must be in [%g, %g] metres, got %g", scenevertex.MinClothSelfDistance, scenevertex.MaxClothSelfDistance, selfDistance)
			case !(selfFriction >= 0 && selfFriction <= scenevertex.MaxClothSelfFriction):
				return clicore.Usagef("-self-friction must be in [0, %g], got %g", scenevertex.MaxClothSelfFriction, selfFriction)
			case !(selfClamp >= 0) || math.IsInf(selfClamp, 0):
				return clicore.Usagef("-self-impulse-clamp must be >= 0 (0 is off), got %g", selfClamp)
			case strings.TrimSpace(selfVGroup) != "" && len(args) == 0:
				return clicore.Usagef("-self-vgroup needs an input mesh")
			}
			if strings.TrimSpace(selfVGroup) != "" {
				if err := scenevertex.ValidateClothSelfVGroup(selfVGroup); err != nil {
					return clicore.Usagef("-self-vgroup: %v", err)
				}
			}
			selfOpts = &scenevertex.ClothSelfCollision{Distance: selfDistance, Friction: &selfFriction, ImpulseClamp: selfClamp, VGroup: selfVGroup}
		} else {
			for _, name := range []string{"self-distance", "self-friction", "self-impulse-clamp", "self-vgroup"} {
				if set[name] {
					return clicore.Usagef("-%s needs -self-collision", name)
				}
			}
		}

		if strings.TrimSpace(preset) != "" {
			if err := clikit.CheckValue("preset", preset, sceneclothproxy.ClothPresets()...); err != nil {
				return err
			}
		}
		if strings.TrimSpace(pin) != "" {
			if err := clikit.CheckValue("pin", pin, sceneclothproxy.ClothPinModes()...); err != nil {
				return err
			}
		}

		var inputPath string
		if len(args) == 1 {
			inputPath = args[0]
			if strings.TrimSpace(preset) != "" {
				return clicore.Usagef("-preset cannot be combined with an input mesh file")
			}
		}

		resX, resY, err := parseClothPairInt(resStr)
		if err != nil {
			return clicore.Usagef("-resolution: %v", err)
		}
		var sizeW, sizeH float64
		if strings.TrimSpace(sizeStr) != "" {
			sizeW, sizeH, err = parseClothPairFloat(sizeStr)
			if err != nil {
				return clicore.Usagef("-size: %v", err)
			}
		}
		wind, err := clispatial.ParseVec3CSV(windStr)
		if err != nil {
			return clicore.Usagef("-wind: %v", err)
		}
		var hasFloorY bool
		var floorY float64
		if strings.TrimSpace(floorYStr) != "" {
			v, perr := strconv.ParseFloat(strings.TrimSpace(floorYStr), 64)
			if perr != nil {
				return clicore.Usagef("-floor-y: want a number in metres, got %q", floorYStr)
			}
			hasFloorY = true
			floorY = v
		}

		doc := ClothSimResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "clothsim",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:   inputPath,
			Collide: collide,
			File:    out,
		}
		if format != clothSimFormatGLB {
			doc.Format = format
		}
		// name is the cloth's node: the output's stem, or for -format vat the bundle directory's.
		name := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		if format == clothSimFormatVAT {
			name = filepath.Base(filepath.Clean(outDir))
		}

		var inputScene *sceneclothedit1.Scene
		if inputPath != "" {
			sc, ds, _, err := clibakemaps.LoadBakeInput(inputPath)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			if sc != nil {
				doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(inputPath, "clothsim", "the output is the simulated cloth alone; kiln clothproxy keeps the rigged model")...)
			}
			inputScene = sc
		}

		var collideScene *sceneclothedit1.Scene
		if strings.TrimSpace(collide) != "" {
			sc, ds, _, err := clibakemaps.LoadBakeInput(collide)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			collideScene = sc
		}

		var body *sceneclothproxy.ClothBody
		if bodyPath != "" {
			bsc, bds, _, err := clibakemaps.LoadBakeInput(bodyPath)
			if err != nil {
				return fmt.Errorf("-body: %w", err)
			}
			if diag.HasErrors(bds) {
				doc.Diagnostics = append(doc.Diagnostics, bds...)
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			if body, err = sceneclothproxy.SampleClothBody(bsc.Built, strings.TrimSpace(clipName), fps); err != nil {
				return fmt.Errorf("-body: %w", err)
			}
		}

		simOpts := sceneclothproxy.ClothSimOptions{
			Name:         name,
			InputScene:   inputScene,
			Preset:       sceneclothproxy.ClothPreset(preset),
			SizeW:        sizeW,
			SizeH:        sizeH,
			ResX:         resX,
			ResY:         resY,
			Color:        colorHex,
			Stiffness:    &stiffness,
			Damping:      &damping,
			Substeps:     substeps,
			Gravity:      &gravity,
			Pin:          sceneclothproxy.ClothPinMode(pin),
			Wind:         wind,
			Turbulence:   &turbulence,
			Seed:         seed,
			CollideScene: collideScene,
			HasFloorY:    hasFloorY,
			FloorY:       floorY,
			Thickness:    &thickness,
			Frames:       frames,
			FPS:          fps,
			Animate:      animate,
			Loop:         loop,

			Pressure:        pressureOpts,
			InternalSprings: internalOpts,
			ShrinkMin:       shrinkMin,
			Tear:            tearOpts,
			SelfCollision:   selfOpts,
			Warmup:          warmup,
			Body:            body,
			BodyPinJoint:    pinJoint,
		}
		if gap := sceneclothproxy.ClothGPUGap(simOpts); gap != "" && dev != rendercore.DeviceCPU {
			reason := "NSGo Game's GPU cloth solver has no " + gap
			if dev == rendercore.DeviceGPU {
				return clicore.Usagef("-device gpu: %s", reason)
			}
			doc.DeviceDoc = clicore.DeviceDocOf(rendercore.CPUDeviceInfo(rendercore.DeviceAuto, reason))
		} else {
			hw, info, err := rendercore.OpenComputeDevice(dev)
			if err != nil {
				return err
			}
			if hw != nil {
				defer hw.Close()
			}
			doc.DeviceDoc = clicore.DeviceDocOf(info)
			simOpts.Hardware = hw
		}
		simRes, err := sceneclothproxy.SimulateCloth(simOpts)
		if err != nil {
			return err
		}

		statsCopy := simRes.Stats
		doc.Stats = &statsCopy
		// Pressure, tearing and a low stiffness are asked to stretch the cloth.
		if statsCopy.MeanStretch > clothStretchWarn && pressureOpts == nil && tearOpts == nil && stiffness >= sceneclothproxy.DefaultClothStiffness {
			fix := "raise -substeps or leave it out"
			if !set["substeps"] {
				fix = "raise -stiffness or -substeps"
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeClothStretched, Stage: diag.StageBake, File: inputPath,
				Message: fmt.Sprintf("the cloth ends %.1f%% longer than at rest on average and %.0f%% at most, like rubber", 100*statsCopy.MeanStretch, 100*statsCopy.MaxStretch),
				Fix:     fix,
			})
		}
		data, err := writeClothSimOutput(simRes, body, name, format, out, outDir, simBones, &doc)
		if err != nil {
			return err
		}
		doc.Bytes = len(data)

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			mode := "static"
			if simRes.Stats.Animated {
				if simRes.Stats.Loop {
					mode = fmt.Sprintf("animated loop (%d morph targets @ %d fps)", simRes.Stats.MorphTargets, simRes.Stats.FPS)
				} else {
					mode = fmt.Sprintf("animated (%d morph targets @ %d fps)", simRes.Stats.MorphTargets, simRes.Stats.FPS)
				}
			}
			switch {
			case doc.VAT != nil:
				mode = fmt.Sprintf("VAT bundle, %dx%d %s", doc.VAT.TexWidth, doc.VAT.TexHeight, doc.VAT.Format)
			case doc.Alembic != nil:
				mode = fmt.Sprintf("abc, %d frames @ %d fps", doc.Alembic.Frames, doc.Alembic.FPS)
			case doc.SimBones != nil:
				mode = fmt.Sprintf("simbones, %d bones, rms %.4g", doc.SimBones.Bones, doc.SimBones.RMSError)
			}
			written := out
			if doc.OutDir != "" {
				written = doc.OutDir
			}
			fmt.Fprintf(w, "clothsim: wrote %s (%d bytes, %s, %d verts, %d tris, %d frames, pin=%s)\n",
				written, len(data), mode, simRes.Stats.Vertices, simRes.Stats.Triangles, simRes.Stats.Frames, simRes.Stats.Pin)
			fmt.Fprintf(w, "clothsim: stretched %.2f%% on average, %.1f%% at most, in %d substeps per frame\n", 100*simRes.Stats.MeanStretch, 100*simRes.Stats.MaxStretch, simRes.Stats.Substeps)
			if b := simRes.Stats.Body; b != nil {
				fmt.Fprintf(w, "clothsim: followed clip %q of the body (%d capsules, pins on %s, max penetration %.4g m, skin outside capsules %.4g m)\n",
					b.Clip, b.Capsules, strings.Join(b.PinJoints, ","), b.MaxPenetration, b.SkinOutside)
			}
			if p := simRes.Stats.Pressure; p != nil {
				open := ""
				if !p.Closed {
					open = "; open mesh, volume measured from its centroid is approximate"
				}
				fmt.Fprintf(w, "clothsim: pressure volume %g -> %g m^3 (target %g%s)\n", p.RestVolume, p.FinalVolume, p.TargetVolume, open)
			}
			if n := simRes.Stats.InternalSprings; n > 0 {
				fmt.Fprintf(w, "clothsim: %d internal springs\n", n)
			}
			if t := simRes.Stats.Tear; t != nil {
				fmt.Fprintf(w, "clothsim: tear broke %d springs, tore %d edges, split %d vertices\n", t.BrokenSprings, t.TornEdges, t.SplitVertices)
			}
			if sc := simRes.Stats.SelfCollision; sc != nil {
				fmt.Fprintf(w, "clothsim: self collision %d vertex-face and %d edge-edge contacts\n", sc.VertexFaceContacts, sc.EdgeEdgeContacts)
			}
		})
	}
}

// writeClothSimOutput writes the simulation as -format asks and returns the bytes of the file it wrote, the base mesh for vat: the GLB as it is or converted to simbones, a VAT bundle in outDir, or an Alembic cache.
func writeClothSimOutput(simRes *sceneclothproxy.ClothSimResult, body *sceneclothproxy.ClothBody, name, format, out, outDir string, simBones int, doc *ClothSimResult) ([]byte, error) {
	stats := simRes.Stats
	readBack := func() (*sceneclothedit1.Scene, error) {
		sc, err := clibakemaps.LoadGLBBytes(simRes.GLB, name)
		if err != nil {
			return nil, fmt.Errorf("clothsim: read the animation back: %w", err)
		}
		return sc, nil
	}
	switch format {
	case clothSimFormatVAT:
		sc, err := readBack()
		if err != nil {
			return nil, err
		}
		res, err := sceneclothproxy.BakeVAT(sc.Built, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeSoft, FPS: stats.FPS, Frames: stats.Frames})
		if err != nil {
			return nil, fmt.Errorf("clothsim -format vat: %w", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return nil, err
		}
		metaPath, err := clitexpack.WriteVATBundle(outDir, res)
		if err != nil {
			return nil, err
		}
		meta := res.Metadata
		doc.File, doc.OutDir, doc.MetadataFile, doc.VAT = filepath.Join(outDir, meta.MeshFile), outDir, metaPath, &meta
		return res.StaticMeshGLB, nil
	case clothSimFormatABC:
		sc, err := readBack()
		if err != nil {
			return nil, err
		}
		opts := authorbuild.AlembicExportOptions{FPS: stats.FPS, Space: "object"}
		if body != nil {
			// Alembic samples at a uniform rate, so frame i at i/fps holds the cloth's frame i, and the last frame the cloth at the clip's end.
			poser, err := sceneclothproxy.NewClipPoser(sc.Built, "")
			if err == nil && poser == nil {
				err = errors.New("it has no clip")
			}
			if err != nil {
				return nil, fmt.Errorf("clothsim: read the animation back: %w", err)
			}
			defer poser.Restore()
			opts.Duration = float64(len(body.Times)-1) / float64(stats.FPS)
			opts.Pose = func(t float64) {
				poser.Pose(body.Times[min(len(body.Times)-1, int(math.Round(t*float64(stats.FPS))))])
			}
		}
		data, rep, err := authorbuild.ExportAlembic(sc.Built, opts)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		doc.Alembic = &rep
		return data, mediaexr.WriteFile(out, data)
	}
	data := simRes.GLB
	if simBones > 0 {
		sc, err := readBack()
		if err != nil {
			return nil, err
		}
		// Without a body the clip keys frame i at i/fps, so sampling it frame for frame needs the count; with one its last frame sits at the clip's end, which simbones keys by itself.
		opts := sceneclothproxy.SimBonesOptions{Bones: simBones, FPS: stats.FPS}
		if body == nil {
			opts.Frames = stats.Frames
		}
		sb, err := sceneclothproxy.BakeSimBones(sc.Built, opts)
		if err != nil {
			return nil, fmt.Errorf("clothsim -simbones: %w", err)
		}
		rep := sb.Report
		data, doc.SimBones = sb.GLB, &rep
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	return data, mediaexr.WriteFile(out, data)
}

func parseClothPairInt(raw string) (int, int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, fmt.Errorf("empty resolution")
	}
	sep := ","
	if !strings.Contains(s, ",") && strings.ContainsAny(s, "xX") {
		s = strings.ReplaceAll(s, "X", "x")
		sep = "x"
	}
	if a, b, ok := strings.Cut(s, sep); ok {
		x, errX := strconv.Atoi(strings.TrimSpace(a))
		y, errY := strconv.Atoi(strings.TrimSpace(b))
		if errX != nil || errY != nil {
			return 0, 0, fmt.Errorf("want NX,NY integers, got %q", raw)
		}
		return x, y, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want NX,NY integers, got %q", raw)
	}
	return n, n, nil
}

func parseClothPairFloat(raw string) (float64, float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, fmt.Errorf("empty size")
	}
	sep := ","
	if !strings.Contains(s, ",") && strings.ContainsAny(s, "xX") {
		s = strings.ReplaceAll(s, "X", "x")
		sep = "x"
	}
	if a, b, ok := strings.Cut(s, sep); ok {
		w, errW := strconv.ParseFloat(strings.TrimSpace(a), 64)
		h, errH := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if errW != nil || errH != nil {
			return 0, 0, fmt.Errorf("want W,H numbers, got %q", raw)
		}
		return w, h, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("want W,H numbers, got %q", raw)
	}
	return v, v, nil
}
