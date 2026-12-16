package cli

import (
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var dynpaintCommand = &command{
	name:    "dynpaint",
	args:    "-canvas <ground.glb> (-brush <brush.glb> | -brush-node <glob> | -path <x,y,z;...>)",
	summary: "Bake brushes moving over a canvas into paint, wetness or displacement maps or vertex data (Blender Dynamic Paint)",
	define:  defineDynpaint,
}

type dynpaintResult struct {
	result
	Canvas string   `json:"canvas"`
	Brush  string   `json:"brushFile,omitempty"`
	OutDir string   `json:"outDir,omitempty"`
	File   string   `json:"file,omitempty"`
	Images []string `json:"images,omitempty"`
	Bytes  int      `json:"bytes,omitempty"`
	author.DynPaintReport
}

func defineDynpaint(a *app, fs *flag.FlagSet) func(args []string) error {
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
	)
	fs.StringVar(&canvasPath, "canvas", "", "canvas model or scene `file` to paint, taken at its rest pose (required)")
	fs.StringVar(&brushPath, "brush", "", "brush model or scene `file`, moved by its glTF animation")
	fs.StringVar(&brushNode, "brush-node", "", "node name `glob` picking the brush meshes (nodes or their ancestors), from -brush or, without it, out of the canvas file")
	fs.StringVar(&clip, "clip", "", "glTF animation `name` that moves the brush (default the first)")
	fs.StringVar(&pathStr, "path", "", "point brush route `x,y,z;x,y,z;...` in world metres, travelled at constant speed from the first frame to the last")
	fs.BoolVar(&spline, "spline", false, "route -path on a Catmull-Rom spline through its points")
	fs.StringVar(&surfaceStr, "surface", string(author.DynPaintPaint), "canvas `type`: paint (colour and alpha), wetmap or displace")
	fs.StringVar(&modeStr, "brush-mode", string(author.DynPaintProximity), "`mode`: volume paints inside the brush (a -radius sphere for -path), proximity also within -radius of it")
	fs.StringVar(&falloffStr, "falloff", string(author.DynPaintSmooth), "proximity `falloff` over -radius: smooth, constant or ramp")
	fs.Float64Var(&radius, "radius", author.DefaultDynPaintRadius, "proximity distance, and a -path brush's sphere radius, in `metres`")
	fs.StringVar(&colorStr, "color", "#000000", "paint `colour` #rrggbb")
	fs.Float64Var(&strength, "strength", 1, fmt.Sprintf("brush `strength` per step (0-%d); above 1 saturates the falloff edge sooner", author.MaxDynPaintStrength))
	fs.Float64Var(&maxDepth, "max-depth", author.DefaultDynPaintMaxDepth, "deepest displacement in `metres` (displace)")
	fs.Float64Var(&dry, "dry", 0, "`seconds` a fully wet point takes to dry (wetmap; 0 never dries)")
	fs.Float64Var(&dissolve, "dissolve", 0, "`seconds` a full value takes to fade away (0 never fades)")
	fs.StringVar(&formatStr, "format", string(author.DynPaintImage), "output `format`: image (PNG maps through the canvas UVs) or vertex (COLOR_0, or moved vertices for displace)")
	fs.IntVar(&size, "size", author.DefaultDynPaintSize, fmt.Sprintf("image map size in `pixels` (%d-%d)", author.MinDynPaintSize, author.MaxDynPaintSize))
	fs.IntVar(&dilate, "dilate", author.DefaultDynPaintDilate, "UV gutter `pixels` the image maps bleed into")
	fs.IntVar(&frames, "frames", 0, "frame `count` to simulate (0 = the brush clip's length, or one second)")
	fs.IntVar(&fps, "fps", author.DefaultDynPaintFPS, "`rate` in frames per second (1-240)")
	fs.IntVar(&substeps, "substeps", -1, fmt.Sprintf("brush `steps` between frames (0-%d; -1 keeps each step's travel within half the radius)", author.MaxDynPaintSubsteps))
	fs.BoolVar(&final, "final", false, "write only the last frame's image map")
	fs.StringVar(&outDir, "out-dir", "", "image map `directory` (default out/<canvas>-dynpaint)")
	fs.StringVar(&out, "o", "", "vertex output `file` ending in .glb (default out/<canvas>-dynpaint.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("dynpaint takes no positional arguments, got %d; pass the canvas with -canvas", len(args))
		}
		if strings.TrimSpace(canvasPath) == "" {
			return usagef("dynpaint needs -canvas <file>")
		}
		sources := 0
		if brushPath != "" || brushNode != "" {
			sources++
		}
		if pathStr != "" {
			sources++
		}
		if sources != 1 {
			return usagef("dynpaint needs one brush: -brush <file> and/or -brush-node <glob>, or -path <points>")
		}
		if pathStr == "" && spline {
			return usagef("-spline applies to -path")
		}
		if pathStr != "" && clip != "" {
			return usagef("-clip applies to mesh brushes, not -path")
		}
		surface, err := author.ParseDynPaintSurface(surfaceStr)
		if err != nil {
			return usagef("-surface: %v", err)
		}
		mode, err := author.ParseDynPaintBrushMode(modeStr)
		if err != nil {
			return usagef("-brush-mode: %v", err)
		}
		falloff, err := author.ParseDynPaintFalloff(falloffStr)
		if err != nil {
			return usagef("-falloff: %v", err)
		}
		format, err := author.ParseDynPaintFormat(formatStr)
		if err != nil {
			return usagef("-format: %v", err)
		}
		if dynpaintBad(radius) || radius <= 0 {
			return usagef("-radius must be > 0, got %v", radius)
		}
		if dynpaintBad(strength) || strength < 0 || strength > author.MaxDynPaintStrength {
			return usagef("-strength must be in [0, %d], got %v", author.MaxDynPaintStrength, strength)
		}
		if dynpaintBad(maxDepth) || maxDepth <= 0 {
			return usagef("-max-depth must be > 0, got %v", maxDepth)
		}
		if dynpaintBad(dry) || dry < 0 {
			return usagef("-dry must be >= 0 seconds, got %v", dry)
		}
		if dry > 0 && surface != author.DynPaintWetmap {
			return usagef("-dry applies to -surface wetmap")
		}
		if dynpaintBad(dissolve) || dissolve < 0 {
			return usagef("-dissolve must be >= 0 seconds, got %v", dissolve)
		}
		if frames < 0 || frames > author.MaxDynPaintFrames {
			return usagef("-frames must be in [0, %d], got %d", author.MaxDynPaintFrames, frames)
		}
		if fps < 1 || fps > 240 {
			return usagef("-fps must be in [1, 240], got %d", fps)
		}
		if substeps < -1 || substeps > author.MaxDynPaintSubsteps {
			return usagef("-substeps must be -1 or in [0, %d], got %d", author.MaxDynPaintSubsteps, substeps)
		}
		if size < author.MinDynPaintSize || size > author.MaxDynPaintSize {
			return usagef("-size must be in [%d, %d], got %d", author.MinDynPaintSize, author.MaxDynPaintSize, size)
		}
		if dilate < 0 || dilate > size {
			return usagef("-dilate must be in [0, -size], got %d", dilate)
		}
		col, err := parseNamedHexColor("-color", colorStr)
		if err != nil {
			return err
		}
		var route [][3]float64
		if pathStr != "" {
			for _, pt := range strings.Split(pathStr, ";") {
				if strings.TrimSpace(pt) == "" {
					continue
				}
				v, err := parseVec3CSV(pt)
				if err != nil {
					return usagef("-path: %v", err)
				}
				route = append(route, v)
			}
			if len(route) == 0 {
				return usagef("-path needs at least one x,y,z point")
			}
		}
		if format == author.DynPaintImage && out != "" {
			return usagef("-o applies to -format vertex; image maps go to -out-dir")
		}
		if format == author.DynPaintVertex && (outDir != "" || final) {
			return usagef("-out-dir and -final apply to -format image")
		}

		stem := strings.TrimSuffix(filepath.Base(canvasPath), filepath.Ext(canvasPath))
		if !isMeshModel(canvasPath) {
			stem = sceneBase(canvasPath)
		}
		if format == author.DynPaintVertex {
			if out == "" {
				out = filepath.Join("out", stem+"-dynpaint.glb")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
		} else if outDir == "" {
			outDir = filepath.Join("out", stem+"-dynpaint")
		}

		doc := dynpaintResult{
			result: result{Version: jsonVersion, Command: "dynpaint"},
			Canvas: canvasPath,
			Brush:  brushPath,
		}

		csc, ds, err := loadMeshInput(canvasPath)
		if err != nil && csc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || csc == nil || csc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		brush := author.DynPaintBrush{Clip: clip, Path: route, Spline: spline}
		canvasDrawables := csc.Built.Drawables
		switch {
		case brushPath != "":
			bsc, bds, err := loadMeshInput(brushPath)
			if err != nil && bsc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, bds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(bds) || bsc == nil || bsc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			brush.Built, brush.Drawables = bsc.Built, bsc.Built.Drawables
			if brushNode != "" {
				if brush.Drawables, _, err = author.DynPaintSplitNodes(bsc.Built, brushNode); err != nil {
					return usagef("-brush-node: %v", err)
				}
			}
		case brushNode != "":
			brush.Built = csc.Built
			if brush.Drawables, canvasDrawables, err = author.DynPaintSplitNodes(csc.Built, brushNode); err != nil {
				return usagef("-brush-node: %v", err)
			}
		}
		if route == nil && len(brush.Drawables) == 0 {
			return fmt.Errorf("dynpaint: no brush meshes%s", dynpaintGlobNote(brushNode))
		}

		opts := author.DynPaintOptions{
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
		}
		if format == author.DynPaintImage {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			opts.OnFrame = func(frame int, img *image.NRGBA) error {
				name := string(surface) + ".png"
				if !final {
					name = fmt.Sprintf("%s-%04d.png", surface, frame)
				}
				p := filepath.Join(outDir, name)
				if err := media.WritePNG(p, img); err != nil {
					return err
				}
				doc.Images = append(doc.Images, p)
				return nil
			}
		}

		rep, err := author.DynPaint(csc.Built, canvasDrawables, brush, opts)
		if err != nil {
			return err
		}
		doc.DynPaintReport = rep

		if format == author.DynPaintVertex {
			var anims []scenemodel.GLBAnimation
			clips, _ := scene.ModelClips(csc.Built, 30)
			for _, mc := range clips {
				anims = append(anims, mc.Animation)
			}
			data, _, err := scene.ExportGLB(csc.Built, anims)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(out, data); err != nil {
				return err
			}
			doc.File, doc.Bytes = out, len(data)
		} else {
			doc.OutDir = outDir
		}

		if !asJSON {
			dest := doc.File
			if dest == "" {
				dest = fmt.Sprintf("%s (%d images)", outDir, len(doc.Images))
			}
			fmt.Fprintf(a.stdout, "%s (%s %s, %d frames, %d steps, %d/%d samples painted, max %g)\n",
				dest, rep.Surface, rep.Format, rep.Frames, rep.Steps, rep.Painted, rep.Samples, rep.MaxValue)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func dynpaintBad(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

func dynpaintGlobNote(glob string) string {
	if glob == "" {
		return ""
	}
	return fmt.Sprintf(" match -brush-node %q", glob)
}
