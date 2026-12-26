package cmdco

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"  // decode GIF input
	_ "image/jpeg" // decode JPEG input
	_ "image/png"  // decode PNG input
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colorcycle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// ColorcycleCommand animates an indexed image by cycling palette ranges.
var ColorcycleCommand = &clikit.Command{
	Name:    "colorcycle",
	OutExts: []string{".png", ".gif"},
	Args:    "<image.png>",
	Summary: "Animate pixel art by cycling ranges of its palette, as GrafX2, Aseprite and Mark Ferrari's water and fire do, into a sprite sheet with its atlas JSON or a GIF, and with -runtime into index and palette textures and WGSL and Godot shaders that cycle on the GPU",
	Define:  colorcycleDefine,
}

// Limits of the command.
const (
	// maxColorcycleSide bounds the image's width and height.
	maxColorcycleSide = 1024
	// maxColorcycleFrames bounds -frames, -seconds and -max-frames.
	maxColorcycleFrames = 1024
	// maxSheetSide bounds the sheet's width and height.
	maxSheetSide = 16384
	defaultFPS   = 12
	// defaultMaxFrames caps the loop when its length is not given.
	defaultMaxFrames = 256
)

// ColorcycleRange is one -range in the result: its indices, rate in steps per second, direction and the seconds it takes to return to its start.
type ColorcycleRange struct {
	Start         int     `json:"start"`
	End           int     `json:"end"`
	Rate          float64 `json:"rate"`
	Direction     string  `json:"direction"`
	PeriodSeconds float64 `json:"periodSeconds"`
}

// ColorcycleRuntime is the -runtime sidecar: the textures and shaders written and what they cycle.
type ColorcycleRuntime struct {
	Version     int               `json:"version"`
	Index       string            `json:"index"`
	Palette     string            `json:"palette"`
	WGSL        string            `json:"wgsl"`
	Godot       string            `json:"godot"`
	Width       int               `json:"width"`
	Height      int               `json:"height"`
	PaletteSize int               `json:"paletteSize"`
	Blend       bool              `json:"blend"`
	LoopSeconds float64           `json:"loopSeconds"`
	Ranges      []ColorcycleRange `json:"ranges"`
}

// ColorcycleResult is kiln colorcycle's -json document.
type ColorcycleResult struct {
	clikit.Result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	// Meta is the sheet's atlas JSON.
	Meta string `json:"meta,omitempty"`
	// Runtime is the -runtime sidecar's path, and RuntimeFiles what it lists.
	Runtime      string             `json:"runtime,omitempty"`
	RuntimeFiles *ColorcycleRuntime `json:"runtimeFiles,omitempty"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	PaletteSize  int                `json:"paletteSize"`
	FPS          int                `json:"fps"`
	Frames       int                `json:"frames"`
	// FrameDuration is each frame's time in milliseconds.
	FrameDuration int `json:"frameDuration"`
	// LoopFrames is the frames after which every range is back at its start, LoopSeconds their time, and Seamless whether the frames written end where the loop does.
	LoopFrames  int               `json:"loopFrames"`
	LoopSeconds float64           `json:"loopSeconds"`
	Seamless    bool              `json:"seamless"`
	Blend       bool              `json:"blend"`
	Ranges      []ColorcycleRange `json:"ranges"`
}

// rangeList is the repeatable -range flag.
type rangeList []colorcycle.Range

func (l *rangeList) String() string {
	if l == nil {
		return ""
	}
	var s []string
	for _, r := range *l {
		s = append(s, r.String())
	}
	return strings.Join(s, ",")
}

func (l *rangeList) Set(s string) error {
	r, err := colorcycle.ParseRange(s)
	if err != nil {
		return err
	}
	*l = append(*l, r)
	return nil
}

// loadIndexed returns the image as palette indices and its palette. An indexed image keeps its own palette unless palettePath is set; any other image, or an indexed one with palettePath, has its colours mapped to the nearest colour of that palette, with pixels less than half opaque given one transparent entry added after it.
func loadIndexed(in, palettePath string) (*image.Paletted, []color.NRGBA, error) {
	f, err := os.Open(in)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, nil, clikit.Usagef("%s: %v", in, err)
	}
	b := src.Bounds()
	if b.Dx() > maxColorcycleSide || b.Dy() > maxColorcycleSide {
		return nil, nil, clikit.Usagef("%s is %dx%d; images are limited to %dx%d", in, b.Dx(), b.Dy(), maxColorcycleSide, maxColorcycleSide)
	}
	if p, ok := src.(*image.Paletted); ok && palettePath == "" {
		pal := make([]color.NRGBA, len(p.Palette))
		for i, c := range p.Palette {
			pal[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
		img := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), p.Palette)
		for y := range b.Dy() {
			copy(img.Pix[y*img.Stride:][:b.Dx()], p.Pix[p.PixOffset(b.Min.X, b.Min.Y+y):][:b.Dx()])
		}
		for _, i := range img.Pix {
			if int(i) >= len(pal) {
				return nil, nil, clikit.Usagef("%s: a pixel has index %d beyond its %d-colour palette", in, i, len(pal))
			}
		}
		return img, pal, nil
	}
	if palettePath == "" {
		return nil, nil, clikit.Usagef("%s is not an indexed image; give -palette to map its colours to a palette", in)
	}
	fixed, err := mediacore.ReadPalette(palettePath)
	if err != nil {
		return nil, nil, clikit.Usagef("-palette: %v", err)
	}
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	mediacore.HardAlpha(rgba, rgba.Rect)
	mediacore.Quantize(rgba, fixed, false)
	pal := make([]color.NRGBA, len(fixed))
	first := map[color.RGBA]int{}
	for i, c := range fixed {
		pal[i] = color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
		if _, ok := first[c]; !ok {
			first[c] = i
		}
	}
	img := image.NewPaletted(rgba.Rect, nil)
	clearIndex := -1
	for i := range img.Pix {
		p := rgba.Pix[4*i:][:4]
		if p[3] == 0 {
			if clearIndex < 0 {
				if len(pal) == colorcycle.MaxPalette {
					return nil, nil, clikit.Usagef("%s has transparent pixels, and -palette holds %d colours, leaving no room for a transparent one", in, colorcycle.MaxPalette)
				}
				clearIndex = len(pal)
				pal = append(pal, color.NRGBA{})
			}
			img.Pix[i] = uint8(clearIndex)
			continue
		}
		img.Pix[i] = uint8(first[color.RGBA{R: p[0], G: p[1], B: p[2], A: 255}])
	}
	img.Palette = make(color.Palette, len(pal))
	for i, c := range pal {
		img.Palette[i] = c
	}
	return img, pal, nil
}

func colorcycleDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		ranges                                  rangeList
		out, meta, format, palettePath, runtime string
		fps, frames, maxFrames, columns         int
		seconds                                 float64
		blend, asJSON                           bool
	)
	fs.Var(&ranges, "range", "cycle the palette `indices` start:end[:rate[:dir]] at rate steps per second (default 10), dir fwd, rev or pingpong (default fwd); repeat for more ranges, which must not overlap")
	fs.StringVar(&palettePath, "palette", "", "map the image's colours to this palette `file` (.hex, .gpl, .pal or .png), as kiln sprite -pixel-art -palette does; needed for an image that is not indexed")
	fs.BoolVar(&blend, "blend", false, "move each range smoothly, mixing every colour between the two it lies between, as in Mark Ferrari's demos, instead of a whole index at a time")
	fs.IntVar(&fps, "fps", defaultFPS, fmt.Sprintf("frame `rate` in frames per second (1-%d)", colorcycle.MaxFPS))
	fs.IntVar(&frames, "frames", 0, "write this many `frames` (default one loop: until every range is back at its start)")
	fs.Float64Var(&seconds, "seconds", 0, "write this many `seconds` of frames at -fps instead of -frames")
	fs.IntVar(&maxFrames, "max-frames", defaultMaxFrames, fmt.Sprintf("the most `frames` a loop may take before it is cut short with a warning (up to %d)", maxColorcycleFrames))
	fs.StringVar(&out, "o", "", "output `file`: a .png sprite sheet with its atlas JSON, or an animated .gif (default <image>-colorcycle.png, or none with -runtime)")
	fs.IntVar(&columns, "cols", 0, "frames per row of the sheet (default all in one row)")
	fs.StringVar(&meta, "meta", "", "the sheet's atlas JSON `file` (default -o with .json)")
	fs.StringVar(&format, "atlas-format", spritesheet.FormatKiln, "atlas JSON `format`: kiln, or texturepacker (JSON Hash with a frame tag, which NSGo Game's sprite.LoadAtlas and most engines read)")
	fs.StringVar(&runtime, "runtime", "", "also write to this `directory` the palette and index textures, an NSGo Game WGSL material and a Godot shader that cycle on the GPU, and a JSON file listing them")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clikit.Usagef("colorcycle takes one image, got %d arguments", len(args))
		}
		in := args[0]
		switch {
		case len(ranges) == 0:
			return clikit.Usagef("colorcycle needs at least one -range start:end[:rate[:dir]]")
		case fps < 1 || fps > colorcycle.MaxFPS:
			return clikit.Usagef("-fps must lie in 1..%d, got %d", colorcycle.MaxFPS, fps)
		case set["frames"] && set["seconds"]:
			return clikit.Usagef("give -frames or -seconds, not both")
		case set["frames"] && (frames < 1 || frames > maxColorcycleFrames):
			return clikit.Usagef("-frames must lie in 1..%d, got %d", maxColorcycleFrames, frames)
		case set["seconds"] && (math.IsNaN(seconds) || seconds <= 0 || seconds*float64(fps) > maxColorcycleFrames):
			return clikit.Usagef("-seconds must be above 0 and give at most %d frames at -fps %d, got %g", maxColorcycleFrames, fps, seconds)
		case maxFrames < 1 || maxFrames > maxColorcycleFrames:
			return clikit.Usagef("-max-frames must lie in 1..%d, got %d", maxColorcycleFrames, maxFrames)
		case columns < 0:
			return clikit.Usagef("-cols must not be negative, got %d", columns)
		case format != spritesheet.FormatKiln && format != spritesheet.FormatTexturePacker:
			return clikit.Usagef("-atlas-format must be kiln or texturepacker, got %q", format)
		}
		if out == "" && runtime == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + "-colorcycle.png"
		}
		ext := strings.ToLower(filepath.Ext(out))
		if out != "" && ext != ".png" && ext != ".gif" {
			return clikit.Usagef("-o must end in .png or .gif, got %q", out)
		}
		if ext != ".png" && (set["meta"] || set["cols"] || set["atlas-format"]) {
			return clikit.Usagef("-meta, -cols and -atlas-format describe a .png sheet; -o is %q", out)
		}
		if ext == ".png" && meta == "" {
			meta = strings.TrimSuffix(out, filepath.Ext(out)) + ".json"
		}

		img, pal, err := loadIndexed(in, palettePath)
		if err != nil {
			return err
		}
		c := colorcycle.Cycle{Palette: pal, Ranges: ranges, FPS: fps, Blend: blend}
		if err := c.Validate(); err != nil {
			return clikit.Usagef("%s: %v", in, err)
		}
		loop, exact := c.LoopFrames(maxFrames)
		n := loop
		switch {
		case set["frames"]:
			n = frames
		case set["seconds"]:
			n = max(1, int(math.Round(seconds*float64(fps))))
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		doc := ColorcycleResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "colorcycle", Diagnostics: []diag.Diagnostic{}},
			Input:  in, Output: out, Meta: meta,
			Width: w, Height: h, PaletteSize: len(pal), FPS: fps, Frames: n,
			FrameDuration: int(math.Round(1000 / float64(fps))),
			LoopFrames:    loop, LoopSeconds: float64(loop) / float64(fps),
			Seamless: exact && n%loop == 0, Blend: blend,
		}
		for _, r := range ranges {
			doc.Ranges = append(doc.Ranges, ColorcycleRange{Start: r.Start, End: r.End, Rate: r.Rate.Float(), Direction: r.Dir.String(), PeriodSeconds: r.PeriodSeconds()})
		}
		switch {
		case !exact:
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeLoopSeam, Stage: diag.StageExport, File: in,
				Message: fmt.Sprintf("the ranges return to their start together only after more than %d frames, so the loop is cut short at %d frames and jumps where it restarts", maxFrames, maxFrames),
				Fix:     "raise -max-frames, or choose rates whose periods share factors, such as rates that divide the frame rate",
			})
		case !doc.Seamless:
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeLoopSeam, Stage: diag.StageExport, File: in,
				Message: fmt.Sprintf("%d frames are not a whole number of loops of %d frames, so the animation jumps where it restarts", n, loop),
				Fix:     fmt.Sprintf("write a multiple of %d frames, or leave out -frames and -seconds for one loop", loop),
			})
		}

		switch ext {
		case ".png":
			if err := writeSheet(c, img, n, columns, out, meta, format); err != nil {
				return err
			}
		case ".gif":
			var buf bytes.Buffer
			if err := colorcycle.EncodeGIF(&buf, img, c, n); err != nil {
				return err
			}
			if err := writeFile(out, buf.Bytes()); err != nil {
				return err
			}
		}
		if runtime != "" {
			rt, path, err := writeRuntime(c, img, maxFrames, in, runtime, doc.Ranges)
			if err != nil {
				return err
			}
			doc.Runtime, doc.RuntimeFiles = path, rt
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%d range(s), loop %d frame(s) (%gs) at %d fps\n", len(ranges), loop, doc.LoopSeconds, fps)
			if out != "" {
				fmt.Fprintf(w, "%d frame(s) of %dx%d -> %s\n", n, doc.Width, doc.Height, out)
			}
			if meta != "" {
				fmt.Fprintf(w, "atlas -> %s\n", meta)
			}
			if doc.Runtime != "" {
				fmt.Fprintf(w, "runtime -> %s\n", doc.Runtime)
			}
		})
	}
}

// writeSheet writes n frames as a sheet of columns frames to a row (all of them when 0) to out, with its atlas JSON in format to meta.
func writeSheet(c colorcycle.Cycle, img *image.Paletted, n, columns int, out, meta, format string) error {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	cols := n
	if columns > 0 {
		cols = min(columns, n)
	}
	rows := (n + cols - 1) / cols
	if w*cols > maxSheetSide || h*rows > maxSheetSide {
		return clikit.Usagef("a sheet of %d frames of %dx%d, %d to a row, is %dx%d, beyond %d pixels a side; set -cols, or write a .gif", n, w, h, cols, w*cols, h*rows, maxSheetSide)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w*cols, h*rows))
	stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
	duration := int(math.Round(1000 / float64(c.FPS)))
	at := &spritesheet.Atlas{
		Version: 1, Image: filepath.Base(out), Width: sheet.Rect.Dx(), Height: sheet.Rect.Dy(),
		CellWidth: w, CellHeight: h, Directions: 1, FramesPerDir: n, FPS: c.FPS, Loop: true, Ortho: true,
		Clips: []spritesheet.ClipInfo{{Name: stem, Frames: n, Loop: true}},
		Tags:  []spritesheet.TagInfo{{Name: stem, From: 0, To: n - 1, Direction: "forward"}},
	}
	for i := range n {
		x, y := (i%cols)*w, (i/cols)*h
		draw.Draw(sheet, image.Rect(x, y, x+w, y+h), colorcycle.Render(img, c.PaletteAt(i)), image.Point{}, draw.Src)
		at.Frames = append(at.Frames, spritesheet.Frame{
			Name: fmt.Sprintf("%s_%03d", stem, i+1), Clip: stem, Direction: spritesheet.DirectionName(0, 1),
			Frame: i + 1, X: x, Y: y, W: w, H: h, PivotX: 0.5, PivotY: 0.5, Duration: duration,
		})
	}
	data, err := spritesheet.Encode(at, format)
	if err != nil {
		return err
	}
	if err := writePNG(out, sheet); err != nil {
		return err
	}
	return writeFile(meta, append(data, '\n'))
}

// writeRuntime writes the GPU files for c to dir, named after the input, and returns the sidecar listing them and its path.
func writeRuntime(c colorcycle.Cycle, img *image.Paletted, limit int, in, dir string, ranges []ColorcycleRange) (*ColorcycleRuntime, string, error) {
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	rt := &ColorcycleRuntime{
		Version: 1, Index: stem + "-index.png", Palette: stem + "-palette.png",
		WGSL: stem + ".colorcycle.wgsl", Godot: stem + ".colorcycle.gdshader",
		Width: img.Rect.Dx(), Height: img.Rect.Dy(), PaletteSize: len(c.Palette), Blend: c.Blend,
		LoopSeconds: c.LoopSeconds(limit), Ranges: ranges,
	}
	params := c.Params(limit, rt.Index, rt.Palette)
	wgsl, err := colorcycle.WGSL(params)
	if err != nil {
		return nil, "", err
	}
	godot, err := colorcycle.Godot(params)
	if err != nil {
		return nil, "", err
	}
	if err := writePNG(filepath.Join(dir, rt.Index), colorcycle.IndexTexture(img)); err != nil {
		return nil, "", err
	}
	if err := writePNG(filepath.Join(dir, rt.Palette), colorcycle.PaletteTexture(c.Palette)); err != nil {
		return nil, "", err
	}
	if err := writeFile(filepath.Join(dir, rt.WGSL), wgsl); err != nil {
		return nil, "", err
	}
	if err := writeFile(filepath.Join(dir, rt.Godot), godot); err != nil {
		return nil, "", err
	}
	data, err := json.MarshalIndent(rt, "", "  ")
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, stem+".colorcycle.json")
	return rt, path, writeFile(path, append(data, '\n'))
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WritePNG(path, img)
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
