package clitintmask

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/strokes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

// strokesCommand renders Grease Pencil-style 2D stroke animation into a flipbook.
var StrokesCommand = &cliassemble2.Command{
	Name:    "strokes",
	Args:    "[<file.strokes.yaml>]",
	Summary: "Render Grease Pencil-style 2D stroke animation (*.strokes.yaml) into a flipbook sheet, frames, SVG, Lottie, an NSGo Game scene and an onion-skin sheet",
	Define:  defineStrokes,
}

type StrokesResult struct {
	clicore.JSONResult
	File          string `json:"file,omitempty"`
	Preset        string `json:"preset,omitempty"`
	Emitted       string `json:"emitted,omitempty"`
	Sheet         string `json:"sheet,omitempty"`
	Atlas         string `json:"atlas,omitempty"`
	AtlasFormat   string `json:"atlasFormat,omitempty"`
	ImportSidecar string `json:"importSidecar,omitempty"`
	FramesDir     string `json:"framesDir,omitempty"`
	SVGDir        string `json:"svgDir,omitempty"`
	Onion         string `json:"onion,omitempty"`
	Lottie        string `json:"lottie,omitempty"`
	LottieLayers  int    `json:"lottieLayers,omitempty"`
	NSGo          string `json:"nsgo,omitempty"`
	NSGoFrame     int    `json:"nsgoFrame,omitempty"`
	Layers        int    `json:"layers"`
	Start         int    `json:"start"`
	Frames        int    `json:"frames"`
	Cols          int    `json:"cols,omitempty"`
	Rows          int    `json:"rows,omitempty"`
	CellWidth     int    `json:"cellWidth"`
	CellHeight    int    `json:"cellHeight"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
	FPS           int    `json:"fps"`
	Loop          bool   `json:"loop"`
	GOARCH        string `json:"goarch"`
	PixelSHA256   string `json:"pixelSha256,omitempty"`

	// LottieNotes name what the Lottie file approximates or writes frame by frame.
	LottieNotes []string `json:"lottieNotes,omitempty"`

	// NSGoNotes name what the NSGo Game scene approximates.
	NSGoNotes []string `json:"nsgoNotes,omitempty"`
}

func defineStrokes(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, atlasFormat, preset, emit string
		framesDir, svgDir, onion       string
		lottiePath, nsgoPath           string
		cols, onionCount               int
		scale                          float64
		seed                           int64
		spec, asJSON                   bool
	)
	fs.StringVar(&out, "o", "", "output flipbook sheet `.png`; the atlas JSON and NSGo Game import sidecar are written beside it")
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "atlas JSON `format`: texturepacker (JSON Hash with an Aseprite frame tag, which NSGo Game's sprite.LoadAtlas reads) or kiln")
	fs.IntVar(&cols, "cols", 0, "sheet columns; frames fill rows from the top left (default ceil(sqrt(frames)))")
	fs.Float64Var(&scale, "scale", 1, "output pixels per file pixel (0.0625-16)")
	fs.StringVar(&framesDir, "frames-dir", "", "also write every frame as frame_NNNN.png in `directory`")
	fs.StringVar(&svgDir, "svg-dir", "", "also write every frame as frame_NNNN.svg in `directory`")
	fs.StringVar(&onion, "onion", "", "also write an onion-skin contact sheet `.png`, each frame over ghosts of its neighbours")
	fs.StringVar(&lottiePath, "lottie", "", "also write the animation as a Lottie (bodymovin) `.json` of vector shape layers: strokes, fills, tweens and Build as trim paths, at the file's size and fps")
	fs.StringVar(&nsgoPath, "nsgo", "", "also write the last frame as an NSGo Game 2D scene `.scene.yaml` of vectors in file pixels: a layer per layer, and per stroke a polygon2d of its fill and a line2d of its line, its pressure as the width curve and its strength and vertex colours as a gradient")
	fs.IntVar(&onionCount, "onion-count", 2, "frames ghosted before and after each frame on the -onion sheet (1-8)")
	fs.StringVar(&preset, "preset", "", fmt.Sprintf("start from a built-in `preset` instead of a file: %s", strings.Join(strokes.Presets, ", ")))
	fs.Int64Var(&seed, "seed", 0, "-preset variation `seed`")
	fs.StringVar(&emit, "emit", "", "write the -preset as an editable `.strokes.yaml` file")
	fs.BoolVar(&spec, "spec", false, "print the *.strokes.yaml language reference and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if spec {
			f, err := strokes.Format()
			if err != nil {
				return err
			}
			_, err = io.WriteString(a.Stdout, formspec.Spec(f))
			return err
		}
		switch {
		case len(args) > 1:
			return clicore.Usagef("strokes takes one file, got %d arguments", len(args))
		case len(args) == 1 && preset != "":
			return clicore.Usagef("give a strokes file or -preset, not both")
		case len(args) == 0 && preset == "":
			return clicore.Usagef("strokes needs a <file.strokes.yaml> or -preset (%s)", strings.Join(strokes.Presets, ", "))
		case emit != "" && preset == "":
			return clicore.Usagef("-emit writes a -preset; edit the file you have instead")
		case out == "" && framesDir == "" && svgDir == "" && onion == "" && lottiePath == "" && nsgoPath == "" && emit == "":
			return clicore.Usagef("strokes needs an output: -o, -frames-dir, -svg-dir, -onion, -lottie, -nsgo or -emit")
		case lottiePath != "" && !strings.EqualFold(filepath.Ext(lottiePath), ".json"):
			return clicore.Usagef("-lottie must end in .json, got %q", lottiePath)
		case nsgoPath != "" && !strings.HasSuffix(strings.ToLower(nsgoPath), ".scene.yaml"):
			return clicore.Usagef("-nsgo must end in .scene.yaml, got %q", nsgoPath)
		case out != "" && !strings.EqualFold(filepath.Ext(out), ".png"):
			return clicore.Usagef("-o must end in .png, got %q", out)
		case onion != "" && !strings.EqualFold(filepath.Ext(onion), ".png"):
			return clicore.Usagef("-onion must end in .png, got %q", onion)
		case atlasFormat != spritesheet.FormatTexturePacker && atlasFormat != spritesheet.FormatKiln:
			return clicore.Usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		case cols < 0:
			return clicore.Usagef("-cols must be >= 0, got %d", cols)
		case !(scale >= 0.0625 && scale <= 16):
			return clicore.Usagef("-scale must be between 0.0625 and 16, got %v", scale)
		case onionCount < 1 || onionCount > 8:
			return clicore.Usagef("-onion-count must be between 1 and 8, got %d", onionCount)
		}
		doc := StrokesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "strokes", Diagnostics: []diag.Diagnostic{}}, GOARCH: runtime.GOARCH}
		var src []byte
		name := "strokes"
		if preset != "" {
			d, err := strokes.Preset(preset, seed)
			if err != nil {
				return clicore.Usagef("-preset: %v", err)
			}
			if src, err = d.Marshal(); err != nil {
				return err
			}
			doc.Preset, name = preset, preset
			if emit != "" {
				if err := os.MkdirAll(filepath.Dir(emit), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(emit, src); err != nil {
					return err
				}
				doc.Emitted = emit
			}
		} else {
			var err error
			doc.File = args[0]
			if src, err = os.ReadFile(args[0]); err != nil {
				return err
			}
			name = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(args[0]), ".yaml"), ".strokes")
		}
		// A preset is rendered from the YAML it emits, so the file reproduces the output.
		d, ds := strokes.Parse(doc.File, src)
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Layers, doc.Start, doc.Frames, doc.FPS, doc.Loop = len(d.Layers), d.Start, d.Frames(), d.FPS, d.Loop
		frames, imgs := strokes.Bake(d, scale)
		doc.CellWidth, doc.CellHeight = imgs[0].Rect.Dx(), imgs[0].Rect.Dy()
		if out != "" {
			c := cols
			if c == 0 {
				c, _ = mediacore.SheetGrid(len(imgs))
			}
			sheet := spritesheet.Flipbook(imgs, nil, nil, spritesheet.FlipbookOptions{Name: name, Image: filepath.Base(out), Cols: c, FPS: d.FPS, Loop: d.Loop, PivotX: 0.5, PivotY: 0.5})
			var err error
			if doc.Atlas, doc.ImportSidecar, err = sheet.Write(out, atlasFormat); err != nil {
				return err
			}
			doc.Sheet, doc.AtlasFormat = out, atlasFormat
			doc.Cols = min(c, len(imgs))
			doc.Rows = (len(imgs) + doc.Cols - 1) / doc.Cols
			doc.Width, doc.Height = sheet.Atlas.Width, sheet.Atlas.Height
			doc.PixelSHA256 = renderanime.PixelHash(sheet.Sheet)
		}
		frameName := func(i int, ext string) string { return fmt.Sprintf("frame_%04d%s", d.Start+i, ext) }
		if framesDir != "" {
			if err := os.MkdirAll(framesDir, 0o755); err != nil {
				return err
			}
			for i, img := range imgs {
				if err := mediaexr.WritePNG(filepath.Join(framesDir, frameName(i, ".png")), img); err != nil {
					return err
				}
			}
			doc.FramesDir = framesDir
		}
		if svgDir != "" {
			if err := os.MkdirAll(svgDir, 0o755); err != nil {
				return err
			}
			for i, f := range frames {
				if err := mediaexr.WriteFile(filepath.Join(svgDir, frameName(i, ".svg")), f.SVG(scale)); err != nil {
					return err
				}
			}
			doc.SVGDir = svgDir
		}
		if onion != "" {
			sheet, err := strokes.OnionSheet(imgs, d.Start, onionCount, d.Loop)
			if err != nil {
				return err
			}
			if err := climesh.WritePNGFile(onion, sheet); err != nil {
				return err
			}
			doc.Onion = onion
		}
		if lottiePath != "" {
			anim, notes := d.Lottie(name)
			data, err := anim.Marshal()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(lottiePath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(lottiePath, data); err != nil {
				return err
			}
			doc.Lottie, doc.LottieLayers, doc.LottieNotes = lottiePath, len(anim.Layers), notes
		}
		if nsgoPath != "" {
			last := frames[len(frames)-1]
			data, notes, err := last.NSGo(name)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(nsgoPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(nsgoPath, data); err != nil {
				return err
			}
			doc.NSGo, doc.NSGoFrame, doc.NSGoNotes = nsgoPath, last.Number, notes
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%d frames of %dx%d, %d layers\n", doc.Frames, doc.CellWidth, doc.CellHeight, doc.Layers)
			for _, p := range []string{doc.Emitted, doc.Sheet, doc.Atlas, doc.FramesDir, doc.SVGDir, doc.Onion, doc.Lottie, doc.NSGo} {
				if p != "" {
					fmt.Fprintln(w, p)
				}
			}
			for _, n := range doc.LottieNotes {
				fmt.Fprintln(w, "lottie:", n)
			}
			for _, n := range doc.NSGoNotes {
				fmt.Fprintln(w, "nsgo:", n)
			}
		})
	}
}
