package texsh

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsheetCommand = &clikit.Command{
	Name:    "texsheet",
	Args:    "[<frame.png>...]",
	Summary: "Pack ordered frames into a flipbook, sprite or contact sheet with cell coordinates and UVs",
	Define:  tshDefine,
}

type tshResult struct {
	clikit.Result
	mediatexspecaa.FlipbookPackReport
}

func tshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inDir    string
		cols     int
		cellSize string
		fit      string
		align    string
		padding  int
		margin   int
		pow2     bool
		bg       string
		metaPath string
		outPath  string
		asJSON   bool
	)

	fs.StringVar(&inDir, "in-dir", "", "`directory` of PNG or JPEG frames, packed in file name order before the frames given as arguments; the contact sheet and passes kiln frames and turntable write among their frames are left out")
	fs.IntVar(&cols, "cols", 0, "grid columns `N` (0 = auto ceil(sqrt(frames)))")
	fs.StringVar(&cellSize, "cell-size", "", "cell size `WxH` in pixels to scale the frames to, a 0 leaving that side automatic (default the largest frame, unscaled)")
	fs.StringVar(&fit, "fit", mediatexspecaa.FlipbookFitContain, "how a frame of another size fills its cell, by `mode`: contain keeps its aspect ratio and places it by -align, stretch resizes it to the cell, whose default size is then the first frame's")
	fs.StringVar(&align, "align", mediatexspecaa.FlipbookAlignCenter, "`place` of a frame smaller than its cell: center, top-left or bottom-center")
	fs.IntVar(&padding, "padding", 0, "gap in `pixels` between adjacent cells (>= 0)")
	fs.IntVar(&margin, "margin", 0, "border in `pixels` around the grid (>= 0)")
	fs.BoolVar(&pow2, "pow2", false, "grow the sheet to the right and below to power-of-two dimensions")
	fs.StringVar(&bg, "bg-color", "transparent", "background fill `color` (transparent, #RRGGBB or #RRGGBBAA)")
	fs.StringVar(&metaPath, "meta", "", "optional output JSON manifest `file` with cell coordinates and normalized UV rects")
	fs.StringVar(&outPath, "o", "", "output sprite sheet `.png` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 && strings.TrimSpace(inDir) == "" {
			return clikit.Usagef("texsheet takes at least one input frame image, or -in-dir <directory>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texsheet needs -o <sheet.png>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".png") {
			return clikit.Usagef("-o must end in .png, got %q", outPath)
		}
		if cols < 0 {
			return clikit.Usagef("-cols must be >= 0, got %d", cols)
		}
		if padding < 0 {
			return clikit.Usagef("-padding must be >= 0, got %d", padding)
		}
		if margin < 0 {
			return clikit.Usagef("-margin must be >= 0, got %d", margin)
		}
		var cellW, cellH int
		if strings.TrimSpace(cellSize) != "" {
			var err error
			if cellW, cellH, err = tshParseCellSize(cellSize); err != nil {
				return clikit.Usagef("-cell-size: %v", err)
			}
		}
		if _, err := mediatexspecaa.ParseFlipbookFit(fit); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if _, err := mediatexspecaa.ParseFlipbookAlign(align); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if _, err := mediatexspecaa.ParseFlipbookBgColor(bg); err != nil {
			return clikit.Usagef("-bg-color: %v", err)
		}

		if strings.TrimSpace(inDir) != "" {
			frames, err := tshDirFrames(inDir)
			if err != nil {
				return err
			}
			args = append(frames, args...)
			if len(args) == 0 {
				return fmt.Errorf("no PNG or JPEG frames in %s", inDir)
			}
		}
		report, err := mediatexspecaa.PackFlipbookFiles(args, outPath, mediatexspecaa.FlipbookPackOptions{
			Cols:       cols,
			CellWidth:  cellW,
			CellHeight: cellH,
			Fit:        fit,
			Align:      align,
			Padding:    padding,
			Margin:     margin,
			Pow2:       pow2,
			BgColor:    bg,
			MetaPath:   metaPath,
		})
		if err != nil {
			return err
		}

		doc := tshResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texsheet"},
			FlipbookPackReport: report,
		}
		if !asJSON {
			meta := ""
			if report.MetaPath != "" {
				meta = ", meta=" + report.MetaPath
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %dx%d grid, %d frames, cell=%dx%d, pad=%d%s)\n",
				report.Output, report.Width, report.Height, report.Cols, report.Rows,
				report.FrameCount, report.CellWidth, report.CellHeight, report.Padding, meta)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tshDirFrames returns the PNG and JPEG files of dir in file name order, without the contact sheet and passes of a kiln frames directory.
func tshDirFrames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read -in-dir %s: %w", dir, err)
	}
	var paths []string
	skip := mediaflash.NotFrames(dir)
	for _, e := range entries {
		if skip[e.Name()] {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".png", ".jpg", ".jpeg":
			if !e.IsDir() {
				paths = append(paths, filepath.Join(dir, e.Name()))
			}
		}
	}
	return paths, nil
}

func tshParseCellSize(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		return 0, 0, fmt.Errorf("want WxH, such as 64x64, got %q", s)
	}
	w, errW := strconv.Atoi(strings.TrimSpace(ws))
	h, errH := strconv.Atoi(strings.TrimSpace(hs))
	if errW != nil || errH != nil {
		return 0, 0, fmt.Errorf("want WxH with whole numbers, got %q", s)
	}
	if w < 0 || h < 0 {
		return 0, 0, fmt.Errorf("width and height must be >= 0, got %dx%d", w, h)
	}
	return w, h, nil
}
