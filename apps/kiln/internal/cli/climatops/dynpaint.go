package climatops

import (
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var DynpaintCommand = &cliassemble2.Command{
	Name:    "dynpaint",
	Args:    "-canvas <ground" + clicore.ModelArgExts + "|scene.yaml> (-brush <brush> | -brush-node <glob> | -path <x,y,z;...>)",
	Summary: "Bake brushes moving over a canvas into paint, wetness, displacement or simulated water-wave maps or vertex data (Blender Dynamic Paint)",
	Define:  defineDynpaint,
}

type DynpaintResult struct {
	clicore.JSONResult
	Canvas string   `json:"canvas"`
	Brush  string   `json:"brushFile,omitempty"`
	OutDir string   `json:"outDir,omitempty"`
	File   string   `json:"file,omitempty"`
	Images []string `json:"images,omitempty"`
	// Normals are the waves normal maps, one per height map in Images.
	Normals     []string `json:"normals,omitempty"`
	Sheet       string   `json:"sheet,omitempty"`
	NormalSheet string   `json:"normalSheet,omitempty"`
	SheetMeta   string   `json:"sheetMeta,omitempty"`
	Bytes       int      `json:"bytes,omitempty"`
	authormeshcolorbake.DynPaintReport
}

func defineDynpaint(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		canvasPath, brushPath, brushNode, clip, pathStr string
		spline                                          bool
		surfaceStr, modeStr, falloffStr, formatStr      string
		radius, strength, maxDepth, dry, dissolve       float64
		colorStr                                        string
		frames, fps, substeps, size, dilate             int
		final                                           bool
		outDir, out                                     string
		asJSON                                          bool
		waveSpeed, waveDamping, waveSpring              float64
		waveSmooth, waveTimescale, waveFactor           float64
		waveClamp                                       float64
		waveTypeStr                                     string
		wrap, sheet                                     bool
		loop                                            int
	)
	fs.StringVar(&canvasPath, "canvas", "", "canvas model or scene `file` to paint, taken at its rest pose (required)")
	fs.StringVar(&brushPath, "brush", "", "brush model or scene `file`, moved by its glTF animation")
	fs.StringVar(&brushNode, "brush-node", "", "node name `glob` picking the brush meshes (nodes or their ancestors), from -brush or, without it, out of the canvas file")
	fs.StringVar(&clip, "clip", "", "glTF animation `name` or 0-based index that moves the brush (the only clip when omitted; required when the brush has several)")
	fs.StringVar(&pathStr, "path", "", "point brush route `x,y,z;x,y,z;...` in world metres, travelled at constant speed from the first frame to the last")
	fs.BoolVar(&spline, "spline", false, "route -path on a Catmull-Rom spline through its points")
	fs.StringVar(&surfaceStr, "surface", string(authormeshcolorbake.DynPaintPaint), "canvas `type`: paint (colour and alpha), wetmap, displace or waves (a simulated water height field, as height and normal maps or a morph-target clip)")
	fs.StringVar(&modeStr, "brush-mode", string(authormeshcolorbake.DynPaintProximity), "`mode`: volume paints inside the brush (a -radius sphere for -path), proximity also within -radius of it")
	fs.StringVar(&falloffStr, "falloff", string(authormeshcolorbake.DynPaintSmooth), "proximity `falloff` over -radius: smooth, constant or ramp")
	fs.Float64Var(&radius, "radius", authormeshcolorbake.DefaultDynPaintRadius, "proximity distance, and a -path brush's sphere radius, in `metres`")
	fs.StringVar(&colorStr, "color", "#000000", "paint `colour` #rrggbb")
	fs.Float64Var(&strength, "strength", 1, fmt.Sprintf("brush `strength` per step (0-%d); above 1 saturates the falloff edge sooner", authormeshcolorbake.MaxDynPaintStrength))
	fs.Float64Var(&maxDepth, "max-depth", authormeshcolorbake.DefaultDynPaintMaxDepth, "deepest displacement in `metres` (displace); for waves how deep a full-strength brush pushes the water, and the height maps' +- range")
	fs.Float64Var(&dry, "dry", 0, "`seconds` a fully wet point takes to dry (wetmap; 0 never dries)")
	fs.Float64Var(&dissolve, "dissolve", 0, "`seconds` a full value takes to fade away (0 never fades)")
	fs.StringVar(&formatStr, "format", string(authormeshcolorbake.DynPaintImage), "output `format`: image (PNG maps through the canvas UVs) or vertex (COLOR_0, or moved vertices for displace)")
	fs.IntVar(&size, "size", authormeshcolorbake.DefaultDynPaintSize, fmt.Sprintf("image map size in `pixels` (%d-%d)", authormeshcolorbake.MinDynPaintSize, authormeshcolorbake.MaxDynPaintSize))
	fs.IntVar(&dilate, "dilate", authormeshcolorbake.DefaultDynPaintDilate, "UV gutter `pixels` the image maps bleed into")
	fs.IntVar(&frames, "frames", 0, "frame `count` to simulate (0 = the brush clip's length, or one second)")
	fs.IntVar(&fps, "fps", authormeshcolorbake.DefaultDynPaintFPS, "`rate` in frames per second (1-240)")
	fs.IntVar(&substeps, "substeps", -1, fmt.Sprintf("brush `steps` between frames (0-%d; -1 keeps each step's travel within half the radius)", authormeshcolorbake.MaxDynPaintSubsteps))
	fs.BoolVar(&final, "final", false, "write only the last frame's image map")
	fs.Float64Var(&waveSpeed, "wave-speed", authormeshcolorbake.DefaultDynPaintWaveSpeed, fmt.Sprintf("waves `speed`, relative to the canvas size (0-%d]", authormeshcolorbake.MaxDynPaintWaveSpeed))
	fs.Float64Var(&waveDamping, "wave-damping", authormeshcolorbake.DefaultDynPaintWaveDamping, "`share` of wave velocity lost per 1/24 s of wave time (0-1)")
	fs.Float64Var(&waveSpring, "wave-spring", authormeshcolorbake.DefaultDynPaintWaveSpring, "`strength` pulling the water back to rest (0-1)")
	fs.Float64Var(&waveSmooth, "wave-smoothness", authormeshcolorbake.DefaultDynPaintWaveSmoothness, fmt.Sprintf("`limit` on wave steepness, higher is smoother (0 off, up to %d)", authormeshcolorbake.MaxDynPaintWaveSmoothness))
	fs.Float64Var(&waveTimescale, "wave-timescale", authormeshcolorbake.DefaultDynPaintWaveTimescale, fmt.Sprintf("wave time per second of the bake, as a `factor` (0-%d]", authormeshcolorbake.MaxDynPaintWaveTimescale))
	fs.Float64Var(&waveFactor, "wave-factor", authormeshcolorbake.DefaultDynPaintWaveFactor, fmt.Sprintf("brush wave `factor` (-%d to %d; negative pulls the water up)", authormeshcolorbake.MaxDynPaintWaveFactor, authormeshcolorbake.MaxDynPaintWaveFactor))
	fs.Float64Var(&waveClamp, "wave-clamp", 0, "deepest brush reach in `metres` the waves feel (0 no clamp)")
	fs.StringVar(&waveTypeStr, "wave-type", string(authormeshcolorbake.DynPaintWaveChange), "brush wave `type`: change (moving brushes push), depth (an obstacle held at the brush depth), force (sets velocity) or reflect (a wall)")
	fs.BoolVar(&wrap, "wrap", false, "link opposite edges of the UV grid so the waves maps tile (waves, -format image)")
	fs.IntVar(&loop, "loop", 0, "cross-fade this many `frames` simulated past the last into the first, so the waves sequence loops seamlessly")
	fs.BoolVar(&sheet, "sheet", false, "also pack the waves height and normal frames into flipbook sheets with a UV manifest")
	fs.StringVar(&outDir, "out-dir", "", "image map `directory` (default out/<canvas>-dynpaint)")
	fs.StringVar(&out, "o", "", "vertex output `file` ending in .glb (default out/<canvas>-dynpaint.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("dynpaint takes no positional arguments, got %d; pass the canvas with -canvas", len(args))
		}
		if strings.TrimSpace(canvasPath) == "" {
			return clicore.Usagef("dynpaint needs -canvas <file>")
		}
		sources := 0
		if brushPath != "" || brushNode != "" {
			sources++
		}
		if pathStr != "" {
			sources++
		}
		if sources != 1 {
			return clicore.Usagef("dynpaint needs one brush: -brush <file> and/or -brush-node <glob>, or -path <points>")
		}
		if pathStr == "" && spline {
			return clicore.Usagef("-spline applies to -path")
		}
		if pathStr != "" && clip != "" {
			return clicore.Usagef("-clip applies to mesh brushes, not -path")
		}
		surface, err := authormeshcolorbake.ParseDynPaintSurface(surfaceStr)
		if err != nil {
			return clicore.Usagef("-surface: %v", err)
		}
		waves := surface == authormeshcolorbake.DynPaintWaves
		var waveFlags []string
		fs.Visit(func(f *flag.Flag) {
			if strings.HasPrefix(f.Name, "wave-") || f.Name == "wrap" || f.Name == "loop" || f.Name == "sheet" {
				waveFlags = append(waveFlags, "-"+f.Name)
			}
		})
		if !waves && len(waveFlags) > 0 {
			return clicore.Usagef("%s apply to -surface waves", strings.Join(waveFlags, ", "))
		}
		waveType, err := authormeshcolorbake.ParseDynPaintWaveType(waveTypeStr)
		if err != nil {
			return clicore.Usagef("-wave-type: %v", err)
		}
		mode, err := authormeshcolorbake.ParseDynPaintBrushMode(modeStr)
		if err != nil {
			return clicore.Usagef("-brush-mode: %v", err)
		}
		falloff, err := authormeshcolorbake.ParseDynPaintFalloff(falloffStr)
		if err != nil {
			return clicore.Usagef("-falloff: %v", err)
		}
		format, err := authormeshcolorbake.ParseDynPaintFormat(formatStr)
		if err != nil {
			return clicore.Usagef("-format: %v", err)
		}
		if dynpaintBad(radius) || radius <= 0 {
			return clicore.Usagef("-radius must be > 0, got %v", radius)
		}
		if dynpaintBad(strength) || strength < 0 || strength > authormeshcolorbake.MaxDynPaintStrength {
			return clicore.Usagef("-strength must be in [0, %d], got %v", authormeshcolorbake.MaxDynPaintStrength, strength)
		}
		if dynpaintBad(maxDepth) || maxDepth <= 0 {
			return clicore.Usagef("-max-depth must be > 0, got %v", maxDepth)
		}
		if dynpaintBad(dry) || dry < 0 {
			return clicore.Usagef("-dry must be >= 0 seconds, got %v", dry)
		}
		if dry > 0 && surface != authormeshcolorbake.DynPaintWetmap {
			return clicore.Usagef("-dry applies to -surface wetmap")
		}
		if dynpaintBad(dissolve) || dissolve < 0 {
			return clicore.Usagef("-dissolve must be >= 0 seconds, got %v", dissolve)
		}
		if waves {
			switch {
			case dissolve > 0:
				return clicore.Usagef("-dissolve does not apply to -surface waves; use -wave-damping")
			case dynpaintBad(waveSpeed) || waveSpeed <= 0 || waveSpeed > authormeshcolorbake.MaxDynPaintWaveSpeed:
				return clicore.Usagef("-wave-speed must be in (0, %d], got %v", authormeshcolorbake.MaxDynPaintWaveSpeed, waveSpeed)
			case dynpaintBad(waveDamping) || waveDamping < 0 || waveDamping > 1:
				return clicore.Usagef("-wave-damping must be in [0, 1], got %v", waveDamping)
			case dynpaintBad(waveSpring) || waveSpring < 0 || waveSpring > 1:
				return clicore.Usagef("-wave-spring must be in [0, 1], got %v", waveSpring)
			case dynpaintBad(waveSmooth) || waveSmooth < 0 || waveSmooth > authormeshcolorbake.MaxDynPaintWaveSmoothness:
				return clicore.Usagef("-wave-smoothness must be in [0, %d], got %v", authormeshcolorbake.MaxDynPaintWaveSmoothness, waveSmooth)
			case dynpaintBad(waveTimescale) || waveTimescale <= 0 || waveTimescale > authormeshcolorbake.MaxDynPaintWaveTimescale:
				return clicore.Usagef("-wave-timescale must be in (0, %d], got %v", authormeshcolorbake.MaxDynPaintWaveTimescale, waveTimescale)
			case dynpaintBad(waveFactor) || math.Abs(waveFactor) > authormeshcolorbake.MaxDynPaintWaveFactor:
				return clicore.Usagef("-wave-factor must be in [-%d, %d], got %v", authormeshcolorbake.MaxDynPaintWaveFactor, authormeshcolorbake.MaxDynPaintWaveFactor, waveFactor)
			case dynpaintBad(waveClamp) || waveClamp < 0:
				return clicore.Usagef("-wave-clamp must be >= 0 metres, got %v", waveClamp)
			case loop < 0 || loop > authormeshcolorbake.MaxDynPaintFrames:
				return clicore.Usagef("-loop must be in [0, %d], got %d", authormeshcolorbake.MaxDynPaintFrames, loop)
			case loop > 0 && frames > 0 && loop >= frames:
				return clicore.Usagef("-loop must be below -frames, got %d of %d", loop, frames)
			case loop > 0 && final:
				return clicore.Usagef("-loop and -final do not combine")
			case sheet && final:
				return clicore.Usagef("-sheet packs the whole sequence; drop -final")
			}
		}
		if frames < 0 || frames > authormeshcolorbake.MaxDynPaintFrames {
			return clicore.Usagef("-frames must be in [0, %d], got %d", authormeshcolorbake.MaxDynPaintFrames, frames)
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be in [1, 240], got %d", fps)
		}
		if substeps < -1 || substeps > authormeshcolorbake.MaxDynPaintSubsteps {
			return clicore.Usagef("-substeps must be -1 or in [0, %d], got %d", authormeshcolorbake.MaxDynPaintSubsteps, substeps)
		}
		if size < authormeshcolorbake.MinDynPaintSize || size > authormeshcolorbake.MaxDynPaintSize {
			return clicore.Usagef("-size must be in [%d, %d], got %d", authormeshcolorbake.MinDynPaintSize, authormeshcolorbake.MaxDynPaintSize, size)
		}
		if dilate < 0 || dilate > size {
			return clicore.Usagef("-dilate must be in [0, -size], got %d", dilate)
		}
		col, err := climesh.ParseNamedHexColor("-color", colorStr)
		if err != nil {
			return err
		}
		var route [][3]float64
		if pathStr != "" {
			for _, pt := range strings.Split(pathStr, ";") {
				if strings.TrimSpace(pt) == "" {
					continue
				}
				v, err := clispatial.ParseVec3CSV(pt)
				if err != nil {
					return clicore.Usagef("-path: %v", err)
				}
				route = append(route, v)
			}
			if len(route) == 0 {
				return clicore.Usagef("-path needs at least one x,y,z point")
			}
		}
		if format == authormeshcolorbake.DynPaintImage && out != "" {
			return clicore.Usagef("-o applies to -format vertex; image maps go to -out-dir")
		}
		if format == authormeshcolorbake.DynPaintVertex && (outDir != "" || final || wrap || sheet) {
			return clicore.Usagef("-out-dir, -final, -wrap and -sheet apply to -format image")
		}
		if waves && format == authormeshcolorbake.DynPaintVertex && frames > authormeshcolorbake.MaxDynPaintWaveMorphs {
			return clicore.Usagef("-format vertex waves make one morph target per frame, so -frames must be at most %d, got %d", authormeshcolorbake.MaxDynPaintWaveMorphs, frames)
		}

		stem := strings.TrimSuffix(filepath.Base(canvasPath), filepath.Ext(canvasPath))
		if !clicore.IsMeshModel(canvasPath) {
			stem = clicore.SceneBase(canvasPath)
		}
		if format == authormeshcolorbake.DynPaintVertex {
			if out == "" {
				out = filepath.Join("out", stem+"-dynpaint.glb")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		} else if outDir == "" {
			outDir = filepath.Join("out", stem+"-dynpaint")
		}

		doc := DynpaintResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "dynpaint"},
			Canvas:     canvasPath,
			Brush:      brushPath,
		}

		csc, ds, err := climesh.LoadMeshInput(canvasPath)
		if err != nil && csc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || csc == nil || csc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		brush := authormeshcolorbake.DynPaintBrush{Clip: clip, Path: route, Spline: spline}
		canvasDrawables := csc.Built.Drawables
		switch {
		case brushPath != "":
			bsc, bds, err := climesh.LoadMeshInput(brushPath)
			if err != nil && bsc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, bds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(bds) || bsc == nil || bsc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			brush.Built, brush.Drawables = bsc.Built, bsc.Built.Drawables
			if brushNode != "" {
				if brush.Drawables, _, err = authormeshcolorbake.DynPaintSplitNodes(bsc.Built, brushNode); err != nil {
					return clicore.Usagef("-brush-node: %v", err)
				}
			}
		case brushNode != "":
			brush.Built = csc.Built
			if brush.Drawables, canvasDrawables, err = authormeshcolorbake.DynPaintSplitNodes(csc.Built, brushNode); err != nil {
				return clicore.Usagef("-brush-node: %v", err)
			}
		}
		if route == nil && len(brush.Drawables) == 0 {
			return fmt.Errorf("dynpaint: no brush meshes%s", dynpaintGlobNote(brushNode))
		}

		opts := authormeshcolorbake.DynPaintOptions{
			Surface:  surface,
			Mode:     mode,
			Falloff:  falloff,
			Format:   format,
			Radius:   radius,
			Color:    [3]float64{float64(col.R) / 255, float64(col.G) / 255, float64(col.B) / 255},
			Strength: strength,
			MaxDepth: maxDepth,
			Dry:      dry,
			Dissolve: dissolve,
			Frames:   frames,
			FPS:      fps,
			Substeps: substeps,
			Size:     size,
			Dilate:   dilate,
			Final:    final,

			WaveSpeed:      waveSpeed,
			WaveDamping:    waveDamping,
			WaveSpring:     waveSpring,
			WaveSmoothness: waveSmooth,
			WaveTimescale:  waveTimescale,
			WaveFactor:     waveFactor,
			WaveClamp:      waveClamp,
			WaveType:       waveType,
			Wrap:           wrap,
			Loop:           loop,
		}
		if format == authormeshcolorbake.DynPaintImage {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			write := func(prefix string, list *[]string) func(int, *image.NRGBA) error {
				return func(frame int, img *image.NRGBA) error {
					name := prefix + ".png"
					if !final {
						name = fmt.Sprintf("%s-%04d.png", prefix, frame)
					}
					p := filepath.Join(outDir, name)
					if err := mediaexr.WritePNG(p, img); err != nil {
						return err
					}
					*list = append(*list, p)
					return nil
				}
			}
			opts.OnFrame = write(string(surface), &doc.Images)
			if waves {
				opts.OnNormal = write(string(surface)+"-normal", &doc.Normals)
			}
		}

		rep, err := authormeshcolorbake.DynPaint(csc.Built, canvasDrawables, brush, opts)
		if err != nil {
			return err
		}
		doc.DynPaintReport = rep
		// -loop writes the faded first frames last; the zero-padded names sort back into frame order.
		slices.Sort(doc.Images)
		slices.Sort(doc.Normals)
		if sheet {
			doc.Sheet = filepath.Join(outDir, string(surface)+"-sheet.png")
			doc.SheetMeta = strings.TrimSuffix(doc.Sheet, ".png") + ".json"
			doc.NormalSheet = filepath.Join(outDir, string(surface)+"-normal-sheet.png")
			if _, err := mediatexspecaa.PackFlipbookFiles(doc.Images, doc.Sheet, mediatexspecaa.FlipbookPackOptions{MetaPath: doc.SheetMeta}); err != nil {
				return err
			}
			if _, err := mediatexspecaa.PackFlipbookFiles(doc.Normals, doc.NormalSheet, mediatexspecaa.FlipbookPackOptions{}); err != nil {
				return err
			}
		}

		if format == authormeshcolorbake.DynPaintVertex {
			var anims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(csc.Built, 30)
			for _, mc := range clips {
				if rep.Animation != nil && mc.Animation.Name == rep.Animation.Name {
					continue
				}
				anims = append(anims, mc.Animation)
			}
			if rep.Animation != nil {
				anims = append(anims, *rep.Animation)
			}
			data, _, err := sceneexportglb.ExportGLB(csc.Built, anims)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return err
			}
			doc.File, doc.Bytes = out, len(data)
		} else {
			doc.OutDir = outDir
		}

		if !asJSON {
			dest := doc.File
			if dest == "" {
				dest = fmt.Sprintf("%s (%d images)", outDir, len(doc.Images)+len(doc.Normals))
			}
			fmt.Fprintf(a.Stdout, "%s (%s %s, %d frames, %d steps, %d/%d samples painted, max %g)\n",
				dest, rep.Surface, rep.Format, rep.Frames, rep.Steps, rep.Painted, rep.Samples, rep.MaxValue)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func dynpaintBad(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

func dynpaintGlobNote(glob string) string {
	if glob == "" {
		return ""
	}
	return fmt.Sprintf(" match -brush-node %q", glob)
}
