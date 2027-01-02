package cliassemble3

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// liquidFineGrid is the finest -resolution whose surface is meshed finer than its cells by default: past it the .glb would grow by gigabytes for detail no picture shows.
const liquidFineGrid = 128

var LiquidsimCommand = &cliassemble2.Command{
	Name:    "liquidsim",
	Args:    "<scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Simulate a Blender-style Mantaflow liquid domain with FLIP and bake its surface into a flipbook GLB",
	Define:  defineLiquidsim,
}

type LiquidsimResult struct {
	clicore.JSONResult
	// DeviceDoc is where the solver ran (-device).
	clicore.DeviceDoc
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	Clip  string `json:"clip,omitempty"`
	// Moved names the clips or the cutscene that moved the obstacles.
	Moved string                     `json:"moved,omitempty"`
	Stats *sceneboids.LiquidSimStats `json:"stats,omitempty"`
	// Sheet is the picture of the liquid over time -sheet wrote.
	Sheet string `json:"sheet,omitempty"`
	// ParticleFiles lists the per-frame point clouds written with -particles.
	ParticleFiles []string `json:"particleFiles,omitempty"`
	// VolumeFiles lists the per-frame level sets written with -volume.
	VolumeFiles []string `json:"volumeFiles,omitempty"`
}

func defineLiquidsim(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, particlesDir, volumeDir           string
		domain, liquid, inflow, obstacle       string
		resolution, frames, fps                int
		gravityStr, velocityStr                string
		viscosity, radius                      float64
		meshSmoothing, meshScale, inflowFrames int
		seed                                   int64
		asJSON, keepScene                      bool
		foam                                   float64
		sheet                                  string
		device, clip, anim                     string
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb): one node per frame and a STEP scale clip that shows them in turn (default out/<name>-liquid.glb)")
	fs.StringVar(&domain, "domain", "domain*", "`glob` naming the one node whose bounds are the closed simulation box (Blender's Domain)")
	fs.StringVar(&liquid, "liquid", "liquid*", "`glob` naming nodes whose volume is liquid at frame 0 (Blender's Geometry flow)")
	fs.StringVar(&inflow, "inflow", "inflow*", "`glob` naming nodes that keep emitting liquid (Blender's Inflow flow)")
	fs.StringVar(&obstacle, "obstacle", "*", "`glob` naming the collider nodes among the rest (Blender's Effector), which push the liquid as the model's clip (-clip) or a cutscene (-anim) moves them; other nodes are ignored. A .blend input given none of the four globs takes its Fluid modifiers' liquid domain, Geometry and Inflow liquid flows and collision effectors instead, and its domain's resolution, frame range, viscosity and gravity, its scene's frame rate and its flows' initial velocity stand for the flags not given")
	fs.IntVar(&resolution, "resolution", sceneboids.DefaultLiquidResolution, fmt.Sprintf("simulation cells `N` along the domain's longest side (%d-%d): 64 shows the splash, 128 its sheets and crowns; twice the cells take about seven times as long and five times the memory", sceneboids.MinLiquidResolution, sceneboids.MaxLiquidResolution))
	fs.IntVar(&frames, "frames", sceneboids.DefaultLiquidFrames, fmt.Sprintf("baked frames `N`, frame 0 the initial state (1-%d)", sceneboids.MaxLiquidFrames))
	fs.IntVar(&fps, "fps", sceneboids.DefaultLiquidFPS, fmt.Sprintf("frame `rate` of the simulation and clip (1-%d)", sceneboids.MaxLiquidFPS))
	fs.StringVar(&gravityStr, "gravity", "0,-9.81,0", "gravity `x,y,z` in m/s^2")
	fs.Float64Var(&viscosity, "viscosity", 0, "kinematic viscosity in `m^2/s` (water 1e-6, honey about 2e-3)")
	fs.Float64Var(&radius, "particle-radius", sceneboids.DefaultLiquidParticleRadius, "size of each particle on the surface in `cells` (0.25-4); larger gives a smoother surface and rounds off thin sheets")
	fs.IntVar(&meshSmoothing, "mesh-smoothing", sceneboids.DefaultLiquidMeshSmoothing, fmt.Sprintf("smoothing `passes` that take the ripples of the particles out of the surface and keep its volume (0-%d)", sceneboids.MaxLiquidMeshSmoothing))
	fs.IntVar(&meshScale, "mesh-scale", sceneboids.DefaultLiquidMeshScale, fmt.Sprintf("surface grid upres `factor` over the simulation grid (1-%d); above -resolution %d, whose cells are fine enough, 1 unless given", sceneboids.MaxLiquidMeshScale, liquidFineGrid))
	fs.Float64Var(&foam, "foam", sceneboids.DefaultLiquidFoam, fmt.Sprintf("how much spray, foam and bubbles there are where the liquid traps air and its waves break, times the usual `amount` (0-%d, 0 none); slow and thick liquids make none", sceneboids.MaxLiquidFoam))
	fs.BoolVar(&keepScene, "scene", false, "keep the obstacles in the .glb beside the liquid, moving as they moved")
	fs.StringVar(&sheet, "sheet", "", "`file` (.png) for a picture of the liquid and its obstacles at six moments (default the .glb's name, none for no picture), rendered on -device, or auto when that is not given")
	fs.Int64Var(&seed, "seed", 0, "`seed` of the particle sampling jitter")
	fs.StringVar(&clip, "clip", "", "the model's `clip`, by name or 0-based index, whose motion moves the obstacles (default the only clip, when it has one)")
	fs.StringVar(&anim, "anim", "", "cutscene `file.yaml` whose motion moves a scene's obstacles")
	fs.StringVar(&velocityStr, "velocity", "0,0,0", "initial velocity `x,y,z` in m/s of liquid and inflow volumes")
	fs.IntVar(&inflowFrames, "inflow-frames", 0, "stop the inflows after `N` frames (0 keeps them on)")
	fs.StringVar(&particlesDir, "particles", "", "also write each frame's particles to `dir` as binary PLY point clouds with velocities")
	fs.StringVar(&volumeDir, "volume", "", "also write each frame's surface to `dir` as an OpenVDB level set, surface, Z up, which Blender, Houdini and Unreal Engine mesh or render themselves")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` the solver's substeps run on: cpu (float64, bit-exact per GOARCH, so the flipbook is the same on every machine), gpu (float32 compute shaders on the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; several times faster on fine grids, and its liquid follows the cpu's within a few percent of volume; fails where there is none or a clip moves an obstacle) or auto (gpu when there is one and the obstacles stay put, else cpu, recorded as deviceFallback)")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("liquidsim takes one scene or model file, got %d arguments", len(args))
		}
		inPath := args[0]
		// A .blend file's liquid domain, flows and effectors stand for the globs when none is given, and its settings for the flags not given.
		var roles map[string]string
		var blendNotes, actions []string
		var start float64
		if strings.EqualFold(filepath.Ext(inPath), ".blend") {
			given := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
			if !given["domain"] && !given["liquid"] && !given["inflow"] && !given["obstacle"] {
				b := blendLiquidFlags{resolution: &resolution, frames: &frames, fps: &fps, gravity: &gravityStr, velocity: &velocityStr, viscosity: &viscosity}
				var err error
				if blendNotes, err = b.apply(inPath, fs); err != nil {
					return err
				}
				roles, actions, start = b.roles, b.actions, b.start
			}
		}
		if resolution > liquidFineGrid && !clicore.FlagSet(fs, "mesh-scale") {
			meshScale = 1
		}
		finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
		switch {
		case resolution < sceneboids.MinLiquidResolution || resolution > sceneboids.MaxLiquidResolution:
			return clicore.Usagef("-resolution must be in [%d, %d], got %d", sceneboids.MinLiquidResolution, sceneboids.MaxLiquidResolution, resolution)
		case frames < 1 || frames > sceneboids.MaxLiquidFrames:
			return clicore.Usagef("-frames must be in [1, %d], got %d", sceneboids.MaxLiquidFrames, frames)
		case fps < 1 || fps > sceneboids.MaxLiquidFPS:
			return clicore.Usagef("-fps must be in [1, %d], got %d", sceneboids.MaxLiquidFPS, fps)
		case !finite(viscosity) || viscosity < 0:
			return clicore.Usagef("-viscosity must be >= 0, got %v", viscosity)
		case !finite(radius) || radius < 0.25 || radius > 4:
			return clicore.Usagef("-particle-radius must be in [0.25, 4], got %v", radius)
		case meshSmoothing < 0 || meshSmoothing > sceneboids.MaxLiquidMeshSmoothing:
			return clicore.Usagef("-mesh-smoothing must be in [0, %d], got %d", sceneboids.MaxLiquidMeshSmoothing, meshSmoothing)
		case meshScale < 1 || meshScale > sceneboids.MaxLiquidMeshScale:
			return clicore.Usagef("-mesh-scale must be in [1, %d], got %d", sceneboids.MaxLiquidMeshScale, meshScale)
		case !finite(foam) || foam < 0 || foam > sceneboids.MaxLiquidFoam:
			return clicore.Usagef("-foam must be in [0, %d], got %v", sceneboids.MaxLiquidFoam, foam)
		case sheet != "" && sheet != "none" && !strings.EqualFold(filepath.Ext(sheet), ".png"):
			return clicore.Usagef("-sheet must end in .png or be none, got %q", sheet)
		case inflowFrames < 0:
			return clicore.Usagef("-inflow-frames must be >= 0, got %d", inflowFrames)
		case strings.TrimSpace(domain) == "":
			return clicore.Usagef("-domain must not be empty")
		}
		for _, g := range [][2]string{{"-domain", domain}, {"-liquid", liquid}, {"-inflow", inflow}, {"-obstacle", obstacle}} {
			if _, err := path.Match(g[1], ""); err != nil {
				return clicore.Usagef("%s %q is not a valid glob: %v", g[0], g[1], err)
			}
		}
		dev, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		gravity, err := parseRigidVec("-gravity", gravityStr)
		if err != nil {
			return err
		}
		velocity, err := parseRigidVec("-velocity", velocityStr)
		if err != nil {
			return err
		}
		stem := clicore.SanitizeFilePart(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)), ".scene"))
		if out == "" {
			out = filepath.Join("out", stem+"-liquid.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		switch sheet {
		case "":
			sheet = strings.TrimSuffix(out, filepath.Ext(out)) + ".png"
		case "none":
			sheet = ""
		}

		doc := LiquidsimResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "liquidsim", Diagnostics: []diag.Diagnostic{}},
			Input:      inPath,
		}
		for _, n := range blendNotes {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: "blend-liquid", File: inPath, Message: n})
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		sc, ds, _, err := clibakemaps.LoadBakeInput(inPath)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return fail(err)
		}
		if diag.HasErrors(ds) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		pose, played, pds, err := liquidPose(inPath, sc, clip, anim, actions, start, fps)
		doc.Diagnostics = append(doc.Diagnostics, pds...)
		if err != nil {
			return fail(err)
		}
		if diag.HasErrors(pds) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Moved = played
		hw, info, err := rendercore.OpenComputeDevice(dev)
		if err != nil {
			return fail(err)
		}
		if hw != nil {
			defer hw.Close()
		}
		doc.DeviceDoc = clicore.DeviceDocOf(info)
		opts := sceneboids.LiquidSimOptions{
			Domain:         domain,
			Liquid:         liquid,
			Inflow:         inflow,
			Obstacle:       obstacle,
			Roles:          roles,
			Resolution:     resolution,
			Frames:         frames,
			FPS:            fps,
			Gravity:        gravity,
			Viscosity:      viscosity,
			ParticleRadius: radius,
			MeshScale:      meshScale,
			MeshSmoothing:  meshSmoothing,
			Seed:           seed,
			Velocity:       velocity,
			InflowFrames:   inflowFrames,
			Pose:           pose,
			KeepParticles:  particlesDir != "",
			Hardware:       hw,
			Foam:           foam,
			Scene:          keepScene,
		}
		if sheet != "" {
			opts.Sheet = liquidSheetFrames(frames)
		}
		if volumeDir != "" {
			if err := os.MkdirAll(volumeDir, 0o755); err != nil {
				return fail(err)
			}
			opts.Level = func(frame int, l sceneboids.LiquidLevel) error {
				data, err := clispatial.EncodeLiquidVDB(l)
				if err != nil {
					return err
				}
				p := filepath.Join(volumeDir, fmt.Sprintf("%s_%04d.vdb", stem, frame))
				doc.VolumeFiles = append(doc.VolumeFiles, p)
				return mediaexr.WriteFile(p, data)
			}
		}
		bake, err := sceneboids.BakeLiquid(sc, opts)
		if errors.Is(err, sceneboids.ErrLiquidMovingGPU) && dev == rendercore.DeviceAuto {
			doc.DeviceDoc = clicore.DeviceDocOf(rendercore.CPUDeviceInfo(rendercore.DeviceAuto, "the GPU liquid solver cannot move obstacles"))
			opts.Hardware = nil
			bake, err = sceneboids.BakeLiquid(sc, opts)
		}
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, bake.GLB); err != nil {
			return fail(err)
		}
		doc.File, doc.Bytes, doc.Stats = out, len(bake.GLB), &bake.Stats
		if frames > 1 {
			doc.Clip = "liquidsim"
		}
		if sheet != "" && bake.Stats.Triangles > 0 {
			on := rendercore.DeviceAuto
			if clicore.FlagSet(fs, "device") {
				on = device
			}
			sds, err := liquidSheet(a, bake.Sheet, opts.Sheet, fps, sheet, on)
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if err != nil {
				return fail(err)
			}
			doc.Sheet = sheet
		}
		if particlesDir != "" {
			if err := os.MkdirAll(particlesDir, 0o755); err != nil {
				return fail(err)
			}
			for f, ps := range bake.Particles {
				p := filepath.Join(particlesDir, fmt.Sprintf("%s_%03d.ply", stem, f))
				if err := mediaexr.WriteFile(p, liquidPLY(ps)); err != nil {
					return fail(err)
				}
				doc.ParticleFiles = append(doc.ParticleFiles, p)
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			st := bake.Stats
			fmt.Fprintf(w, "baked %d frames at %d fps on a %dx%dx%d grid: %d particles, %d triangles -> %s\n",
				st.Frames, st.FPS, st.Grid[0], st.Grid[1], st.Grid[2], st.Particles, st.Triangles, out)
			fmt.Fprintf(w, "%.1f MB for %d frames: -frames, -resolution and -foam make it smaller\n", float64(doc.Bytes)/1e6, st.Frames)
			var most sceneboids.LiquidFrameStats
			for _, f := range st.PerFrame {
				if f.Spray+f.Foam+f.Bubbles > most.Spray+most.Foam+most.Bubbles {
					most = f
				}
			}
			if most.Spray+most.Foam+most.Bubbles > 0 {
				fmt.Fprintf(w, "whitest at %.2f s: %d of spray, %d of foam, %d bubbles\n", float64(most.Frame)/float64(st.FPS), most.Spray, most.Foam, most.Bubbles)
			}
			if doc.Sheet != "" {
				fmt.Fprintf(w, "picture -> %s\n", doc.Sheet)
			}
			if len(st.Moving) > 0 {
				fmt.Fprintf(w, "%s moved %s\n", played, strings.Join(st.Moving, ", "))
			}
			if len(doc.VolumeFiles) > 0 {
				fmt.Fprintf(w, "wrote %d level sets to %s\n", len(doc.VolumeFiles), volumeDir)
			}
			if len(doc.ParticleFiles) > 0 {
				fmt.Fprintf(w, "wrote %d particle clouds to %s\n", len(doc.ParticleFiles), particlesDir)
			}
		})
	}
}

// liquidPose is the motion of a liquid's obstacles: the cutscene anim, or the clip of the model at path that clip names, or its only one, from its start. Without either, a .blend file plays its actions together, as Blender does, from start seconds into them. It returns nil where nothing plays, and what plays by name.
func liquidPose(path string, sc *sceneclothedit1.Scene, clip, anim string, actions []string, start float64, fps int) (func(t float64), string, []diag.Diagnostic, error) {
	o := animimport.Options{FPS: fps}
	var (
		clips  []*animimport.Clip
		ds     []diag.Diagnostic
		err    error
		played []string
	)
	load := func(name string) error {
		found, c, more, err := cliassemble2.LoadModelClip(path, sc, name, o)
		ds = append(ds, more...)
		if err == nil && c != nil {
			clips, played = append(clips, c), append(played, found)
		}
		return err
	}
	switch {
	case clip != "" && anim != "":
		return nil, "", nil, clicore.Usagef("-clip and -anim do not combine: give the clip of a model or the cutscene of a scene")
	case anim != "":
		start = 0
		var c *animimport.Clip
		if c, ds, err = animimport.Load(anim, sc, o); err == nil && c != nil {
			clips, played = append(clips, c), []string{anim}
		}
	case clip == "" && len(actions) > 0:
		for _, name := range cliassemble2.ModelClipNames(sc) {
			if seconds, _ := scenecore5.GLTFClipDuration(sc.Built, name); seconds <= 0 || !slices.Contains(actions, name) {
				continue
			}
			if err = load(name); err != nil {
				break
			}
		}
	default:
		names := cliassemble2.ModelClipNames(sc)
		if clip == "" && len(names) == 0 {
			return nil, "", nil, nil
		}
		if clip == "" && len(names) > 1 {
			return nil, "", []diag.Diagnostic{{Severity: diag.Warning, Code: "liquid-clips", File: path, Message: fmt.Sprintf("the obstacles stay put: the model has the clips %s", strings.Join(names, ", ")), Fix: "give -clip the one that moves them"}}, nil
		}
		start = 0
		err = load(clip)
	}
	if err != nil || len(clips) == 0 {
		return nil, "", ds, err
	}
	return func(t float64) {
		for _, c := range clips {
			c.Pose(min(time.Duration(math.Round((start+t)*1e9)), c.Length()))
		}
	}, strings.Join(played, ", "), ds, nil
}

// liquidPLY encodes particles as a binary little-endian PLY point cloud with per-point velocity.
func liquidPLY(ps []sceneboids.LiquidParticle) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "ply\nformat binary_little_endian 1.0\ncomment kiln liquidsim particles\nelement vertex %d\nproperty float x\nproperty float y\nproperty float z\nproperty float vx\nproperty float vy\nproperty float vz\nend_header\n", len(ps))
	buf := make([]byte, 24)
	for _, p := range ps {
		for c := range 3 {
			binary.LittleEndian.PutUint32(buf[4*c:], math.Float32bits(p.Pos[c]))
			binary.LittleEndian.PutUint32(buf[12+4*c:], math.Float32bits(p.Vel[c]))
		}
		b.Write(buf)
	}
	return b.Bytes()
}

// The picture of a liquid: how many moments, how many beside each other, the size of each and where it is seen from.
const (
	liquidSheetTiles = 6
	liquidSheetCols  = 3
	liquidSheetSize  = "640x480"
	liquidSheetOrbit = "28,18"
)

// liquidSheetFrames are the frames of n baked ones the picture shows, spread evenly from the first to the last.
func liquidSheetFrames(n int) []int {
	tiles := min(n, liquidSheetTiles)
	out := make([]int, tiles)
	for i := range out {
		if tiles > 1 {
			out[i] = (i*(n-1) + (tiles-1)/2) / (tiles - 1)
		}
	}
	return out
}

// liquidSheet renders glb, the flipbook of the frames baked at fps with one a second, into the .png file with kiln frames, each tile labelled with its time.
func liquidSheet(a *cliassemble2.App, glb []byte, frames []int, fps int, file, device string) ([]diag.Diagnostic, error) {
	tmp, err := os.MkdirTemp("", "kiln-liquid-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	model := filepath.Join(tmp, "liquid.glb")
	if err := os.WriteFile(model, glb, 0o644); err != nil {
		return nil, err
	}
	var out, errOut bytes.Buffer
	sub := *a
	sub.Stdout, sub.Stderr, sub.OnResult = &out, &errOut, nil
	cmd, flags := FramesCommand, []string{"-clip", "liquidsim", "-fps", "1", "-sheet=false"}
	picture := func(i int) string { return filepath.Join(tmp, mediaexr.FrameName(i+1)) }
	if len(frames) == 1 {
		// A single frame has no clip.
		cmd, flags = RenderCommand, nil
	}
	fs := cliassemble2.NewFlagSet(cmd, io.Discard)
	run := cmd.Define(&sub, fs)
	to := tmp
	if len(frames) == 1 {
		to = picture(0)
	}
	if err := fs.Parse(append(flags, "-o", to, "-json", "-size", liquidSheetSize, "-orbit", liquidSheetOrbit, "-device", device)); err != nil {
		return nil, fmt.Errorf("liquidsim: -sheet: %w", err)
	}
	runErr := run([]string{model})
	var doc struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
		Error       string            `json:"error"`
	}
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			return nil, fmt.Errorf("liquidsim: -sheet: kiln %s wrote an unreadable document: %w", cmd.Name, err)
		}
	}
	// What it says of the picture's own file is no news of the liquid; only what stopped it is.
	var bad []diag.Diagnostic
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Error {
			d.File = file
			bad = append(bad, d)
		}
	}
	if runErr != nil || doc.Error != "" {
		if runErr == nil {
			runErr = fmt.Errorf("%s", doc.Error)
		}
		return bad, fmt.Errorf("liquidsim: -sheet: %w", runErr)
	}
	if len(bad) > 0 {
		return bad, nil
	}
	tiles, labels := make([]*image.RGBA, len(frames)), make([]string, len(frames))
	for i, f := range frames {
		data, err := os.ReadFile(picture(i))
		if err != nil {
			return nil, fmt.Errorf("liquidsim: -sheet: %w", err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("liquidsim: -sheet: %w", err)
		}
		tiles[i] = image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
		draw.Draw(tiles[i], tiles[i].Rect, img, img.Bounds().Min, draw.Src)
		labels[i] = fmt.Sprintf("%.2f S", float64(f)/float64(fps))
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	return nil, climesh.WritePNGFile(file, mediacore.LabeledSheet(tiles, labels, liquidSheetCols))
}
