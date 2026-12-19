package texco

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexcontactsheetCommand = &clikit.Command{
	Name:    "texcontactsheet",
	Args:    "[frame1.png frame2.png ...]",
	Summary: "Assemble PNG/JPEG frames into a uniform flipbook or contact-sheet grid",
	Define:  tcshDefine,
}

type tcshResult struct {
	clikit.Result
	mediatexpack.TexContactSheetReport
}

func tcshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpack.DefaultTexContactSheetOptions()
	var (
		outPath      string
		inDir        string
		cols         int
		cellWidth    int
		cellHeight   int
		padding      int
		margin       int
		bgColor      string
		align        string
		pot          bool
		manifestPath string
		asJSON       bool
	)

	fs.StringVar(&outPath, "out", "", "output contact-sheet PNG `file` (required)")
	fs.StringVar(&inDir, "in-dir", "", "input `directory` of PNG/JPEG frames sorted by filename")
	fs.IntVar(&cols, "cols", defaults.Cols, "grid `columns` (0 = auto ceil(sqrt(N)), >=0)")
	fs.IntVar(&cellWidth, "cell-width", defaults.CellWidth, "cell `width` in pixels (0 = auto max frame width, >=0)")
	fs.IntVar(&cellHeight, "cell-height", defaults.CellHeight, "cell `height` in pixels (0 = auto max frame height, >=0)")
	fs.IntVar(&padding, "padding", defaults.Padding, "gap in `pixels` between adjacent cells (>=0)")
	fs.IntVar(&margin, "margin", defaults.Margin, "outer border margin in `pixels` (>=0)")
	fs.StringVar(&bgColor, "bg-color", defaults.BgColor, "background `color`: transparent, #RRGGBB or #RRGGBBAA")
	fs.StringVar(&align, "align", defaults.Align, "frame `alignment` inside each cell: center, top-left or bottom-center")
	fs.BoolVar(&pot, "pot", defaults.PowerOfTwo, "pad output canvas up to power-of-two dimensions (top-left anchored)")
	fs.StringVar(&manifestPath, "manifest", defaults.ManifestPath, "optional output JSON manifest `file` with cell coordinates and UVs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcontactsheet requires -out <sheet.png>")
		}
		if strings.TrimSpace(inDir) == "" && len(args) == 0 {
			return clikit.Usagef("texcontactsheet requires -in-dir <dir> or at least one frame image argument")
		}
		if cols < 0 {
			return clikit.Usagef("-cols must be >= 0, got %d", cols)
		}
		if cellWidth < 0 {
			return clikit.Usagef("-cell-width must be >= 0, got %d", cellWidth)
		}
		if cellHeight < 0 {
			return clikit.Usagef("-cell-height must be >= 0, got %d", cellHeight)
		}
		if padding < 0 {
			return clikit.Usagef("-padding must be >= 0, got %d", padding)
		}
		if margin < 0 {
			return clikit.Usagef("-margin must be >= 0, got %d", margin)
		}
		normAlign, err := mediatexpack.ParseTexContactSheetAlign(align)
		if err != nil {
			return clikit.Usagef("-align must be center, top-left or bottom-center, got %q", align)
		}
		if _, _, err := mediatexpack.ParseTexContactSheetBgColor(bgColor); err != nil {
			return clikit.Usagef("-bg-color must be transparent, #RRGGBB or #RRGGBBAA, got %q", bgColor)
		}

		var inPaths []string
		if strings.TrimSpace(inDir) != "" {
			dirPaths, err := tcshCollectDirFrames(inDir)
			if err != nil {
				return err
			}
			inPaths = append(inPaths, dirPaths...)
		}
		inPaths = append(inPaths, args...)
		if len(inPaths) == 0 {
			return fmt.Errorf("no PNG/JPEG frames found in %s", inDir)
		}

		opts := mediatexpack.TexContactSheetOptions{
			Cols:         cols,
			CellWidth:    cellWidth,
			CellHeight:   cellHeight,
			Padding:      padding,
			Margin:       margin,
			BgColor:      bgColor,
			Align:        normAlign,
			PowerOfTwo:   pot,
			ManifestPath: manifestPath,
		}

		report, err := mediatexpack.TexContactSheetFiles(inPaths, outPath, opts)
		if err != nil {
			return err
		}

		doc := tcshResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "texcontactsheet"},
			TexContactSheetReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %dx%d grid, cell %dx%d, frames=%d, align=%s)\n",
				report.OutPath, report.OutWidth, report.OutHeight,
				report.Cols, report.Rows, report.CellWidth, report.CellHeight,
				report.FrameCount, report.Align)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcshCollectDirFrames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read -in-dir %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(dir, name)
	}
	return paths, nil
}
