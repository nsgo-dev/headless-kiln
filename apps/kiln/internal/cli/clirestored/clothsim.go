package clirestored

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// clothsimCommand simulates draped cloth and wind-blown flags or banners with Position-Based Dynamics
// and exports either a static draped GLB or a morph-target animated GLB.
var ClothsimCommand = &cliassemble2.Command{
	Name:    "clothsim",
	Args:    "[input]",
	Summary: "Simulate draped cloth and wind-blown flags or banners with PBD",
	Define:  defineClothSim,
}

type ClothSimResult struct {
	clicore.JSONResult
	Input   string                         `json:"input,omitempty"`
	Collide string                         `json:"collide,omitempty"`
	File    string                         `json:"file,omitempty"`
	Bytes   int                            `json:"bytes,omitempty"`
	Stats   *sceneclothproxy.ClothSimStats `json:"stats,omitempty"`
}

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
	)

	fs.StringVar(&preset, "preset", "", fmt.Sprintf("built-in cloth sheet `preset`: %s (default %s when no input mesh is given)", strings.Join(sceneclothproxy.ClothPresets(), ", "), sceneclothproxy.DefaultClothPreset))
	fs.StringVar(&sizeStr, "size", "", "cloth sheet `W,H` in metres for built-in presets (empty uses preset default)")
	fs.StringVar(&resStr, "res", fmt.Sprintf("%d,%d", sceneclothproxy.DefaultClothResX, sceneclothproxy.DefaultClothResY), fmt.Sprintf("grid subdivisions `NX,NY` (%d-%d per axis) for built-in presets", sceneclothproxy.MinClothRes, sceneclothproxy.MaxClothRes))
	fs.StringVar(&colorHex, "color", "", "double-sided PBR base color `#rrggbb` (empty uses preset default or input material)")
	fs.Float64Var(&stiffness, "stiffness", sceneclothproxy.DefaultClothStiffness, "PBD constraint `stiffness` in [0, 1]")
	fs.Float64Var(&damping, "damping", sceneclothproxy.DefaultClothDamping, fmt.Sprintf("per-frame velocity `damping` in [%g, %g]", sceneclothproxy.MinClothDamping, sceneclothproxy.MaxClothDamping))
	fs.IntVar(&substeps, "substeps", sceneclothproxy.DefaultClothSubsteps, fmt.Sprintf("PBD solver `substeps` per frame (1-%d)", sceneclothproxy.MaxClothSubsteps))
	fs.Float64Var(&gravity, "gravity", sceneclothproxy.DefaultClothGravity, "vertical `gravity` acceleration in m/s^2")
	fs.StringVar(&pin, "pin", "", fmt.Sprintf("pinned vertices `mode`: %s (empty uses preset default)", strings.Join(sceneclothproxy.ClothPinModes(), ", ")))
	fs.StringVar(&windStr, "wind", "0,0,0", "wind velocity vector `vx,vy,vz` in m/s")
	fs.Float64Var(&turbulence, "turbulence", sceneclothproxy.DefaultClothTurbulence, "Perlin wind `turbulence` intensity (>= 0, relative to wind speed)")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for wind Perlin turbulence")
	fs.StringVar(&collide, "collide", "", "optional collision obstacle mesh `file` (.glb, .gltf, .obj or .stl)")
	fs.StringVar(&floorYStr, "floor-y", "", "optional horizontal floor plane `Y` coordinate in metres")
	fs.Float64Var(&thickness, "thickness", sceneclothproxy.DefaultClothThickness, "collision surface offset `thickness` in metres (>= 0)")
	fs.IntVar(&frames, "frames", 0, fmt.Sprintf("simulation `frames` (0 uses %d static or %d with -animate; max %d)", sceneclothproxy.DefaultClothStaticFrames, sceneclothproxy.DefaultClothAnimFrames, sceneclothproxy.MaxClothFrames))
	fs.IntVar(&fps, "fps", sceneclothproxy.DefaultClothFPS, fmt.Sprintf("simulation and animation `fps` (1-%d)", sceneclothproxy.MaxClothFPS))
	fs.BoolVar(&animate, "animate", false, "bake frames as morph-target keyframe animation with a glTF weights channel")
	fs.BoolVar(&loop, "loop", false, "smoothly blend the last 25% of frames into frame 0 for a seamless loop (needs -animate)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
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
	fs.Float64Var(&tearThreshold, "tear-threshold", 0, "stretch `ratio` (> 1) past which a spring breaks; the mesh splits along edges whose spring broke (0 is off)")
	fs.IntVar(&tearMax, "tear-max", 0, "at most `n` springs break per frame, for stable tears (0 is unlimited; needs -tear-threshold)")
	fs.BoolVar(&selfCollide, "self-collision", false, "keep the cloth from passing through itself with vertex-face and edge-edge contacts, as Blender's Self Collisions")
	fs.Float64Var(&selfDistance, "self-distance", scenevertex.DefaultClothSelfDistance, fmt.Sprintf("Blender's Self Collision Distance: `metres` [%g, %g] the cloth keeps between its own layers", scenevertex.MinClothSelfDistance, scenevertex.MaxClothSelfDistance))
	fs.Float64Var(&selfFriction, "self-friction", scenevertex.DefaultClothSelfFriction, fmt.Sprintf("Blender's Self Collision Friction `factor` in [0, %g]", scenevertex.MaxClothSelfFriction))
	fs.Float64Var(&selfClamp, "self-impulse-clamp", 0, "Blender's Impulse Clamping: the largest separation `speed` in m/s one self contact may add (0 is off)")
	fs.StringVar(&selfVGroup, "self-vgroup", "", "leave input-mesh vertices with a positive weight in a `channel` out of self collision: joint:<name> or color:r|g|b|a")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("clothsim takes at most one input mesh file, got %d", len(args))
		}
		if out == "" {
			return clicore.Usagef("clothsim needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if loop && !animate {
			return clicore.Usagef("-loop requires -animate")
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
		case tearThreshold != 0:
			tearOpts = &sceneclothproxy.ClothTear{Threshold: tearThreshold, MaxPerFrame: tearMax}
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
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

		var inputPath string
		if len(args) == 1 {
			inputPath = args[0]
			if strings.TrimSpace(preset) != "" {
				return clicore.Usagef("-preset cannot be combined with an input mesh file")
			}
		}

		resX, resY, err := parseClothPairInt(resStr)
		if err != nil {
			return clicore.Usagef("-res: %v", err)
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

		simRes, err := sceneclothproxy.SimulateCloth(sceneclothproxy.ClothSimOptions{
			Name:         strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)),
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
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, simRes.GLB); err != nil {
			return err
		}

		statsCopy := simRes.Stats
		doc.Bytes = len(simRes.GLB)
		doc.Stats = &statsCopy

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			mode := "static"
			if simRes.Stats.Animated {
				if simRes.Stats.Loop {
					mode = fmt.Sprintf("animated loop (%d morph targets @ %d fps)", simRes.Stats.MorphTargets, simRes.Stats.FPS)
				} else {
					mode = fmt.Sprintf("animated (%d morph targets @ %d fps)", simRes.Stats.MorphTargets, simRes.Stats.FPS)
				}
			}
			fmt.Fprintf(w, "clothsim: wrote %s (%d bytes, %s, %d verts, %d tris, %d frames, pin=%s)\n",
				out, len(simRes.GLB), mode, simRes.Stats.Vertices, simRes.Stats.Triangles, simRes.Stats.Frames, simRes.Stats.Pin)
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
