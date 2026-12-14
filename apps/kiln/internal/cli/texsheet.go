package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texsheetCommand = &command{
	name:    "texsheet",
	args:    "<frame1> [frame2 ...] | <sheet.png>",
	summary: "Pack ordered frames into a flipbook sprite sheet or unpack a sheet into frames",
	define:  tshDefine,
}

type tshPackResult struct {
	result
	Mode string `json:"mode"`
	media.FlipbookPackReport
}

type tshUnpackResult struct {
	result
	Mode string `json:"mode"`
	media.FlipbookUnpackReport
}

func tshDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		mode      string
		cols      int
		rows      int
		cellSize  string
		padding   int
		bg        string
		maxFrames int
		metaPath  string
		outPath   string
		outDir    string
		asJSON    bool
	)

	fs.StringVar(&mode, "mode", "pack", "operation `mode` (pack or unpack)")
	fs.IntVar(&cols, "cols", 0, "grid columns `N` (0 = auto ceil(sqrt(frames)) in pack mode; >= 1 required in unpack mode)")
	fs.IntVar(&rows, "rows", 0, "grid rows `N` (>= 1 required in unpack mode)")
	fs.StringVar(&cellSize, "cell-size", "", "target cell resolution `WxH` in pixels for pack mode (defaults to first frame size)")
	fs.IntVar(&padding, "padding", 0, "padding in `pixels` between adjacent grid cells (>= 0)")
	fs.StringVar(&bg, "bg", "transparent", "background fill `color` (transparent, #RRGGBB or #RRGGBBAA; pack mode)")
	fs.IntVar(&maxFrames, "max-frames", 0, "maximum frames `N` to unpack (0 = cols*rows; unpack mode)")
	fs.StringVar(&metaPath, "meta", "", "optional output JSON manifest `file` with normalized UV rects (pack mode)")
	fs.StringVar(&outPath, "o", "", "output sprite sheet `.png` file (required in pack mode)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for unpacked frame_NNN.png files (required in unpack mode)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		m := strings.ToLower(strings.TrimSpace(mode))
		if padding < 0 {
			return usagef("-padding must be >= 0, got %d", padding)
		}

		switch m {
		case "pack":
			if len(args) == 0 {
				return usagef("texsheet -mode pack takes at least one input frame image")
			}
			if strings.TrimSpace(outPath) == "" {
				return usagef("texsheet -mode pack needs -o <sheet.png>")
			}
			if !strings.EqualFold(filepath.Ext(outPath), ".png") {
				return usagef("-o must end in .png, got %q", outPath)
			}
			if cols < 0 {
				return usagef("-cols must be >= 0, got %d", cols)
			}
			var cellW, cellH int
			if strings.TrimSpace(cellSize) != "" {
				var err error
				cellW, cellH, err = tshParseCellSize(cellSize)
				if err != nil {
					return usagef("-cell-size: %v", err)
				}
			}
			if _, err := media.ParseFlipbookBgColor(bg); err != nil {
				return usagef("-bg: %v", err)
			}

			report, err := media.PackFlipbookFiles(args, outPath, media.FlipbookPackOptions{
				Cols:       cols,
				CellWidth:  cellW,
				CellHeight: cellH,
				Padding:    padding,
				BgColor:    bg,
				MetaPath:   metaPath,
			})
			if err != nil {
				return err
			}

			doc := tshPackResult{
				result:             result{Version: jsonVersion, Command: "texsheet"},
				Mode:               "pack",
				FlipbookPackReport: report,
			}
			if !asJSON {
				if report.MetaPath != "" {
					fmt.Fprintf(a.stdout, "%s (%dx%d, %dx%d grid, %d frames, cell=%dx%d, pad=%d, meta=%s)\n",
						report.Output, report.Width, report.Height, report.Cols, report.Rows,
						report.FrameCount, report.CellWidth, report.CellHeight, report.Padding, report.MetaPath)
				} else {
					fmt.Fprintf(a.stdout, "%s (%dx%d, %dx%d grid, %d frames, cell=%dx%d, pad=%d)\n",
						report.Output, report.Width, report.Height, report.Cols, report.Rows,
						report.FrameCount, report.CellWidth, report.CellHeight, report.Padding)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)

		case "unpack":
			if len(args) != 1 {
				return usagef("texsheet -mode unpack takes one input sheet image, got %d arguments", len(args))
			}
			if strings.TrimSpace(outDir) == "" {
				return usagef("texsheet -mode unpack needs -out-dir <directory>")
			}
			if cols < 1 {
				return usagef("texsheet -mode unpack needs -cols >= 1, got %d", cols)
			}
			if rows < 1 {
				return usagef("texsheet -mode unpack needs -rows >= 1, got %d", rows)
			}
			if maxFrames < 0 {
				return usagef("-max-frames must be >= 0, got %d", maxFrames)
			}

			report, err := media.UnpackFlipbookFile(args[0], outDir, media.FlipbookUnpackOptions{
				Cols:      cols,
				Rows:      rows,
				Padding:   padding,
				MaxFrames: maxFrames,
			})
			if err != nil {
				return err
			}

			doc := tshUnpackResult{
				result:               result{Version: jsonVersion, Command: "texsheet"},
				Mode:                 "unpack",
				FlipbookUnpackReport: report,
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%d frames, %dx%d grid, cell=%dx%d)\n",
					report.OutDir, report.FrameCount, report.Cols, report.Rows, report.CellWidth, report.CellHeight)
			}
			return a.finish(asJSON, &doc, &doc.result)

		default:
			return usagef("-mode must be pack or unpack, got %q", mode)
		}
	}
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
	if w < 1 || h < 1 {
		return 0, 0, fmt.Errorf("width and height must be >= 1, got %dx%d", w, h)
	}
	return w, h, nil
}
