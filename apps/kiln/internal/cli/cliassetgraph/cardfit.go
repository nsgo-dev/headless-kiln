package cliassetgraph

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
)

var cardfitCommand = &cliassemble2.Command{
	Name:    "cardfit",
	Summary: "Fit tight convex polygons (4, 6 or 8 vertices) around the opaque pixels of sprite and flipbook frames, or re-cut the quad cards of a foliage, hair-card or billboard GLB, to cut alpha overdraw",
	Define:  defineCardfit,
}

type CardfitResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output"`
	// Engine lists the engine sidecars written beside the output.
	Engine []string `json:"engine,omitempty"`
	// Sheet mode: the frames, their total frame, trim and polygon areas in pixels, and the polygon over the other two.
	Frames      int     `json:"frames,omitempty"`
	Mode        string  `json:"mode,omitempty"`
	FrameArea   float64 `json:"frameArea,omitempty"`
	TrimArea    float64 `json:"trimArea,omitempty"`
	Area        float64 `json:"area,omitempty"`
	AreaVsTrim  float64 `json:"areaVsTrim,omitempty"`
	AreaVsFrame float64 `json:"areaVsFrame,omitempty"`
	// Cards is the GLB mode's report.
	Cards *authormeshdecimate.CardfitGLBReport `json:"cards,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineCardfit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		in, grid, framesPath, out, engine, dilateArg string
		verts                                        int
		threshold                                    float64
		perFrame, union, asJSON                      bool
		unity                                        clikit.UnityPackage
	)
	fs.StringVar(&in, "in", "", "input `file`: a sprite sheet or flipbook PNG, or a model .glb/.gltf of quad cards (required)")
	fs.StringVar(&grid, "grid", "", "sheet grid `CxR` of equal frames, named <image>_<index> row by row as Unity's grid slicing names them (default the whole image as one frame)")
	fs.StringVar(&framesPath, "frames", "", "sprite atlas JSON `file` listing the frames: TexturePacker JSON Hash or Array, as kiln sprite writes, or Kiln's atlas format")
	fs.IntVar(&verts, "verts", mediasprite.DefaultCardfitVerts, "most polygon `vertices`: 4, 6 or 8 (Unreal's SubUV cutouts take 4 or 8)")
	fs.Float64Var(&threshold, "threshold", mediasprite.DefaultCardfitThreshold, "alpha `fraction` (0-1) a pixel must exceed to count as opaque")
	fs.StringVar(&dilateArg, "dilate", "1px", fmt.Sprintf("grow the opaque area by this many `pixels` (0-%d) before fitting, so filtering and mipmaps keep their edge texels", mediasprite.MaxCardfitDilate))
	fs.BoolVar(&perFrame, "per-frame", false, "fit one polygon per frame (the default)")
	fs.BoolVar(&union, "union", false, "fit one polygon around the opaque pixels of every frame, for engines that use one shape for a whole sheet")
	fs.StringVar(&out, "o", "", "output cutout `file`: JSON for a sheet (default out/<image>-cutout.json), GLB for a model (default out/<model>-cardfit.glb)")
	fs.StringVar(&engine, "engine", "", "sheet only: also write an engine `sidecar` beside -o: unreal (Python setting up a SubUV Animation asset; needs -grid), unity (JSON and KilnCardfit.cs for Sprite.OverrideGeometry), godot (a .tscn of Polygon2D), texturepacker (polygon JSON Hash) or nsgo (an NSGo Game .scene.yaml of polygon2d cards in a grid, with the sheet copied beside it)")
	unity.Define(fs, "-engine unity: also pack the Unity cutout and KilnCardfit.cs into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o file name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("cardfit takes its input as -in, got %d arguments", len(args))
		}
		in = strings.TrimSpace(in)
		if in == "" {
			return clicore.Usagef("cardfit needs -in <sheet.png|cards.glb>")
		}
		if !mediasprite.CardfitVertsValid(verts) {
			return clicore.Usagef("-verts must be 4, 6 or 8, got %d", verts)
		}
		if !(threshold >= 0 && threshold < 1) {
			return clicore.Usagef("-threshold must be from 0 up to 1, got %v", threshold)
		}
		dilate, err := mediasprite.ParseCardfitDilate(dilateArg)
		if err != nil {
			return clicore.Usagef("-dilate: %v", err)
		}
		if perFrame && union {
			return clicore.Usagef("-per-frame and -union exclude each other")
		}
		if grid != "" && framesPath != "" {
			return clicore.Usagef("-grid and -frames exclude each other")
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if engine != "" && !slices.Contains(mediasprite.CardfitEngines(), engine) {
			return clicore.Usagef("-engine must be one of %s, got %q", strings.Join(mediasprite.CardfitEngines(), ", "), engine)
		}
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		cutout := filepath.Base(out)
		if out == "" {
			cutout = stem + "-cutout.json"
		}
		if err := unity.Check(engine == mediasprite.CardfitEngineUnity, "-engine unity", "Assets/Kiln/"+strings.TrimSuffix(cutout, filepath.Ext(cutout))); err != nil {
			return err
		}
		doc := CardfitResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cardfit"}, Input: in}

		if ext := strings.ToLower(filepath.Ext(in)); ext == ".glb" || ext == ".gltf" {
			if grid != "" || framesPath != "" || union || engine != "" {
				return clicore.Usagef("-grid, -frames, -union and -engine apply to sprite sheets, not to %s", in)
			}
			if out == "" {
				out = filepath.Join("out", stem+"-cardfit.glb")
			}
			rep, err := authormeshdecimate.CardfitGLB(in, out, authormeshdecimate.CardfitGLBOptions{Verts: verts, Threshold: threshold, Dilate: dilate})
			if err != nil {
				return err
			}
			doc.Output, doc.Cards = out, &rep
			doc.Diagnostics = append(doc.Diagnostics, sceneuvsets.Diagnostics(in, rep.Left)...)
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%d of %d cards re-cut, area %.4g -> %.4g, x%.3f, triangles %d -> %d)\n", out, rep.Fitted, rep.Cards, rep.AreaBefore, rep.AreaAfter, rep.Ratio, rep.TrianglesBefore, rep.TrianglesAfter)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		img, err := climesh.DecodeImageFile(in)
		if err != nil {
			return err
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		cols, rows := 0, 0
		var frames []mediasprite.CardfitFrame
		switch {
		case grid != "":
			if cols, rows, err = mediatrimsheet.ParseFlipbookGrid(grid); err != nil {
				return clicore.Usagef("-grid: %v", err)
			}
			if frames, err = mediasprite.CardfitGridFrames(stem, w, h, cols, rows); err != nil {
				return clicore.Usagef("-grid: %v", err)
			}
		case framesPath != "":
			data, err := os.ReadFile(framesPath)
			if err != nil {
				return err
			}
			if frames, err = mediasprite.ParseCardfitFrames(data); err != nil {
				return clicore.Usagef("-frames %s: %v", framesPath, err)
			}
		default:
			frames = []mediasprite.CardfitFrame{{Name: stem, W: w, H: h, SourceW: w, SourceH: h}}
			cols, rows = 1, 1
		}
		if engine == mediasprite.CardfitEngineUnreal && (cols == 0 || verts == 6) {
			return clicore.Usagef("-engine unreal needs -grid and -verts 4 or 8: SubUV cutouts are per grid cell with 4 or 8 vertices")
		}
		sheet, err := mediasprite.FitCardfitSheet(img, filepath.Base(in), frames, mediasprite.CardfitOptions{Verts: verts, Threshold: threshold, Dilate: dilate, Union: union})
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-cutout.json")
		}
		if dir := filepath.Dir(out); dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		body, err := marshalCardfit(sheet)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, body); err != nil {
			return err
		}
		base := strings.TrimSuffix(out, filepath.Ext(out))
		write := func(path string, data []byte) error {
			doc.Engine = append(doc.Engine, path)
			return mediaexr.WriteFile(path, data)
		}
		switch engine {
		case mediasprite.CardfitEngineTexturePacker:
			data, err := mediasprite.EncodeCardfitTexturePacker(sheet)
			if err == nil {
				err = write(base+".texturepacker.json", data)
			}
			if err != nil {
				return err
			}
		case mediasprite.CardfitEngineUnity:
			data, err := mediasprite.EncodeCardfitUnity(sheet)
			if err == nil {
				err = write(base+".unity.json", data)
			}
			if err == nil {
				err = write(filepath.Join(filepath.Dir(out), mediasprite.CardfitUnityScriptName), []byte(mediasprite.CardfitUnityScript))
			}
			if err != nil {
				return err
			}
		case mediasprite.CardfitEngineGodot:
			if err := write(base+".tscn", mediasprite.EncodeCardfitGodot(sheet)); err != nil {
				return err
			}
		case mediasprite.CardfitEngineNSGo:
			data, err := mediasprite.EncodeCardfitNSGo(sheet, filepath.Base(base))
			if err == nil {
				err = write(base+".scene.yaml", data)
			}
			if err == nil {
				err = copyCardfitSheet(in, filepath.Join(filepath.Dir(out), sheet.Image), write)
			}
			if err != nil {
				return err
			}
		case mediasprite.CardfitEngineUnreal:
			data, err := mediasprite.EncodeCardfitUnreal(sheet, cols, rows)
			if err == nil {
				err = write(base+".unreal.py", data)
			}
			if err != nil {
				return err
			}
		}
		if unity.File != "" {
			if err := unity.Pack(filepath.Dir(out), []string{filepath.Base(base) + ".unity.json", mediasprite.CardfitUnityScriptName}); err != nil {
				return fmt.Errorf("cardfit: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		doc.Output = out
		doc.Frames = len(sheet.Frames)
		doc.Mode = sheet.Mode
		doc.FrameArea, doc.TrimArea, doc.Area = sheet.FrameArea, sheet.TrimArea, sheet.Area
		doc.AreaVsTrim, doc.AreaVsFrame = sheet.AreaVsTrim, sheet.AreaVsFrame
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d frames, %s, area %.0f px: %.1f%% of trim, %.1f%% of frames)\n", out, doc.Frames, doc.Mode, doc.Area, 100*doc.AreaVsTrim, 100*doc.AreaVsFrame)
			for _, p := range doc.Engine {
				fmt.Fprintln(a.Stdout, p)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintln(a.Stdout, doc.UnityPackage)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// copyCardfitSheet copies the sheet at in to dst with write, so the NSGo Game scene finds its texture beside it at the project root; it writes nothing when dst is in itself.
func copyCardfitSheet(in, dst string, write func(string, []byte) error) error {
	if a, err := os.Stat(in); err == nil {
		if b, err := os.Stat(dst); err == nil && os.SameFile(a, b) {
			return nil
		}
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	return write(dst, data)
}

func marshalCardfit(s *mediasprite.CardfitSheet) ([]byte, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}
