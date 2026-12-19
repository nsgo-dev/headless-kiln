package cmdr

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/gif"  // decode GIF input
	_ "image/jpeg" // decode JPEG input
	_ "image/png"  // decode PNG input
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rotsprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// RotspriteCommand turns pixel art with RotSprite.
var RotspriteCommand = &clikit.Command{
	Name:    "rotsprite",
	Args:    "<in.png>",
	Summary: "Rotate pixel art by any angle with RotSprite, as Aseprite does, keeping its palette and hard edges, into one image or a sheet of direction frames with a JSON file of each frame's angle and rectangle",
	Define:  rotspriteDefine,
}

// maxRotspriteFrames bounds -angles.
const maxRotspriteFrames = 720

// RotspriteFrame is one frame of the sheet: its angle and where it is on the sheet.
type RotspriteFrame struct {
	Angle float64 `json:"angle"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	W     int     `json:"w"`
	H     int     `json:"h"`
}

// RotspriteSheet is the -angles sidecar: every frame is a cell of one size with the pivot at the same place in it.
type RotspriteSheet struct {
	Version int    `json:"version"`
	Image   string `json:"image"`
	Source  string `json:"source"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	CellW   int    `json:"cellW"`
	CellH   int    `json:"cellH"`
	// Pivot is the centre of rotation within each cell.
	Pivot rotsprite.Pivot `json:"pivot"`
	// Origin is where a cell's top left corner lies on the source canvas.
	Origin RotspritePoint   `json:"origin"`
	Frames []RotspriteFrame `json:"frames"`
}

// RotspritePoint is a whole pixel position.
type RotspritePoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type rotspriteResult struct {
	clikit.Result
	Input  string `json:"input"`
	Output string `json:"output"`
	// Meta is the -angles sidecar.
	Meta string `json:"meta,omitempty"`
	// Sheet is what the -angles sidecar holds, for one angle too.
	Sheet RotspriteSheet `json:"sheet"`
}

// pivotFlag is -pivot x,y.
type pivotFlag struct {
	set bool
	p   rotsprite.Pivot
}

func (f *pivotFlag) String() string {
	if f == nil || !f.set {
		return ""
	}
	return strconv.FormatFloat(f.p.X, 'g', -1, 64) + "," + strconv.FormatFloat(f.p.Y, 'g', -1, 64)
}

func (f *pivotFlag) Set(s string) error {
	xs, ys, ok := strings.Cut(s, ",")
	x, errX := strconv.ParseFloat(strings.TrimSpace(xs), 64)
	y, errY := strconv.ParseFloat(strings.TrimSpace(ys), 64)
	if !ok || errX != nil || errY != nil || math.IsNaN(x+y) || math.IsInf(x+y, 0) {
		return fmt.Errorf("want x,y in pixels, got %q", s)
	}
	f.set, f.p = true, rotsprite.Pivot{X: x, Y: y}
	return nil
}

// parseAngles reads -angles: start:stop:step, the stop left out, or a comma-separated list.
func parseAngles(s string) ([]float64, error) {
	num := func(t string) (float64, error) {
		v, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("-angles: %q is not a number of degrees", t)
		}
		return v, nil
	}
	var out []float64
	if parts := strings.Split(s, ":"); len(parts) > 1 {
		if len(parts) != 3 {
			return nil, fmt.Errorf("-angles: want start:stop:step, such as 0:360:22.5, got %q", s)
		}
		var v [3]float64
		for i, p := range parts {
			n, err := num(p)
			if err != nil {
				return nil, err
			}
			v[i] = n
		}
		start, stop, step := v[0], v[1], v[2]
		if step <= 0 || stop <= start {
			return nil, fmt.Errorf("-angles: want a stop above the start and a step above 0, got %q", s)
		}
		for i := 0; ; i++ {
			a := start + float64(i)*step
			if a >= stop-1e-9 {
				break
			}
			if len(out) == maxRotspriteFrames {
				return nil, fmt.Errorf("-angles: more than %d frames", maxRotspriteFrames)
			}
			out = append(out, a)
		}
		return out, nil
	}
	for _, p := range strings.Split(s, ",") {
		n, err := num(p)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if len(out) > maxRotspriteFrames {
		return nil, fmt.Errorf("-angles: more than %d frames", maxRotspriteFrames)
	}
	return out, nil
}

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, clikit.Usagef("%s: %v", path, err)
	}
	return img, nil
}

func rotspriteDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, meta, anglesArg string
		angle                float64
		pivot                pivotFlag
		crop, asJSON         bool
		columns, tolerance   int
	)
	fs.StringVar(&out, "o", "", "output PNG `file` (default <in>-rotsprite.png)")
	fs.Float64Var(&angle, "angle", 0, "turn by `degrees`, counter-clockwise on screen; negative turns clockwise")
	fs.StringVar(&anglesArg, "angles", "", "write a sheet of frames at these `angles` instead: start:stop:step with the stop left out (0:360:22.5 is 16 directions), or a list such as 0,45,90")
	fs.StringVar(&meta, "meta", "", "the -angles sheet's JSON `file` of each frame's angle and rectangle (default -o with .json)")
	fs.IntVar(&columns, "columns", 0, "frames per row of the -angles sheet (default all in one row)")
	fs.Var(&pivot, "pivot", "centre of rotation as `x,y` pixels from the top left corner of the image (default its centre, w/2,h/2)")
	fs.BoolVar(&crop, "crop", false, "keep the image's own size, cutting off what turns beyond it, instead of growing the canvas to fit")
	fs.IntVar(&tolerance, "tolerance", 0, fmt.Sprintf("how far apart, per channel (0-%d), two opaque colours may be and still match when the sprite is enlarged; 0 matches exactly", rotsprite.MaxTolerance))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clikit.Usagef("rotsprite takes one image, got %d arguments", len(args))
		}
		in := args[0]
		var angles []float64
		switch {
		case set["angle"] && set["angles"]:
			return clikit.Usagef("give -angle or -angles, not both")
		case set["angles"]:
			v, err := parseAngles(anglesArg)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			angles = v
		case set["angle"]:
			if math.IsNaN(angle) || math.IsInf(angle, 0) {
				return clikit.Usagef("-angle must be a number of degrees, got %g", angle)
			}
			angles = []float64{angle}
		default:
			return clikit.Usagef("rotsprite needs -angle or -angles")
		}
		if !set["angles"] && (set["meta"] || set["columns"]) {
			return clikit.Usagef("-meta and -columns need -angles")
		}
		if columns < 0 {
			return clikit.Usagef("-columns must not be negative, got %d", columns)
		}
		if tolerance < 0 || tolerance > rotsprite.MaxTolerance {
			return clikit.Usagef("-tolerance must lie in 0..%d, got %d", rotsprite.MaxTolerance, tolerance)
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + "-rotsprite.png"
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clikit.Usagef("-o must end in .png, got %q", out)
		}
		if set["angles"] && meta == "" {
			meta = strings.TrimSuffix(out, filepath.Ext(out)) + ".json"
		}

		img, err := readImage(in)
		if err != nil {
			return err
		}
		rot, err := rotsprite.New(img, rotsprite.Options{Tolerance: tolerance})
		if err != nil {
			return clikit.Usagef("%s: %v", in, err)
		}
		w, h := rot.Size()
		p := rotsprite.Center(w, h)
		if pivot.set {
			p = pivot.p
		}
		// Every frame shares one cell, the union of the turned sprites, so the pivot sits at the same place in each.
		cell := image.Rect(0, 0, w, h)
		if !crop {
			cell = rot.Bounds(p, angles[0])
			for _, d := range angles[1:] {
				cell = cell.Union(rot.Bounds(p, d))
			}
		}
		cols := len(angles)
		if columns > 0 {
			cols = min(columns, len(angles))
		}
		rows := (len(angles) + cols - 1) / cols
		cw, ch := cell.Dx(), cell.Dy()
		sheet := image.NewNRGBA(image.Rect(0, 0, cw*cols, ch*rows))
		frames := make([]RotspriteFrame, 0, len(angles))
		for i, d := range angles {
			x, y := (i%cols)*cw, (i/cols)*ch
			frame := rot.Rotate(p, d, cell)
			for j := 0; j < ch; j++ {
				copy(sheet.Pix[sheet.PixOffset(x, y+j):sheet.PixOffset(x+cw, y+j)], frame.Pix[frame.PixOffset(0, j):frame.PixOffset(cw, j)])
			}
			frames = append(frames, RotspriteFrame{Angle: d, X: x, Y: y, W: cw, H: ch})
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(out, sheet); err != nil {
			return err
		}
		doc := rotspriteResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "rotsprite", Diagnostics: []diag.Diagnostic{}},
			Input:  in, Output: out, Meta: meta,
			Sheet: RotspriteSheet{
				Version: 1, Image: filepath.Base(out), Source: filepath.Base(in),
				Width: sheet.Rect.Dx(), Height: sheet.Rect.Dy(), CellW: cw, CellH: ch,
				Pivot:  rotsprite.Pivot{X: p.X - float64(cell.Min.X), Y: p.Y - float64(cell.Min.Y)},
				Origin: RotspritePoint{X: cell.Min.X, Y: cell.Min.Y}, Frames: frames,
			},
		}
		if meta != "" {
			data, err := json.MarshalIndent(doc.Sheet, "", "  ")
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(meta), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(meta, append(data, '\n')); err != nil {
				return err
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%d frame(s) of %dx%d about %g,%g -> %s (%dx%d)\n", len(frames), cw, ch, p.X, p.Y, out, doc.Sheet.Width, doc.Sheet.Height)
			if meta != "" {
				fmt.Fprintf(w, "frames -> %s\n", meta)
			}
		})
	}
}
