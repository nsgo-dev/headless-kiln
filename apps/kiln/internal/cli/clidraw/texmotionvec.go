package clidraw

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

var TexmotionvecCommand = &cliassemble2.Command{
	Name:    "texmotionvec",
	Args:    "<sheet.png>",
	Summary: "Estimate a motion-vector sheet for an existing flipbook sprite sheet by optical flow, encoded as kiln smokesim and kiln sprite write theirs",
	Define:  clikit.OneInput(defineTexmotionvec),
}

type TexmotionvecResult struct {
	clicore.JSONResult
	Sheet      string `json:"sheet"`
	File       string `json:"file,omitempty"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
	Frames     int    `json:"frames"`
	CellWidth  int    `json:"cellWidth"`
	CellHeight int    `json:"cellHeight"`
	Loop       bool   `json:"loop"`
	// MotionRange is the per-frame offset, as a fraction of the cell, at the edge of the encoding.
	MotionRange float64 `json:"motionRange"`
	// MaxOffset is the largest estimated per-frame offset, as a fraction of the cell.
	MaxOffset   float64 `json:"maxOffset"`
	GOARCH      string  `json:"goarch"`
	PixelSHA256 string  `json:"pixelSha256,omitempty"`
	MS          int64   `json:"ms"`
}

func defineTexmotionvec(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, gridStr, rangeStr string
		frames                 int
		loop, asJSON           bool
	)
	fs.StringVar(&out, "o", "", "output motion-vector sheet `.png`, laid out like the input (required)")
	fs.StringVar(&gridStr, "grid", "", "the sheet's frame grid `CxR`; its frames, filling rows from the top left, play as one clip (required)")
	fs.IntVar(&frames, "frames", 0, "frames on the sheet `N` (default every cell of -grid)")
	fs.BoolVar(&loop, "loop", false, "the last frame moves into the first; without it the last frame takes the motion into it from the one before")
	fs.StringVar(&rangeStr, "motion-range", "auto", "per-frame offset, as a fraction of the cell, at the edge of the encoding (> 0), or auto for the smallest that holds every offset")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		t0 := time.Now()
		if len(args) != 1 {
			return clicore.Usagef("texmotionvec takes one sprite sheet, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("texmotionvec needs -o <motion.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		cols, rows, err := parseGridFlag(gridStr)
		if err != nil {
			return err
		}
		if frames == 0 {
			frames = cols * rows
		}
		if frames < 1 || frames > cols*rows {
			return clicore.Usagef("-frames must be between 1 and the %d cells of -grid, got %d", cols*rows, frames)
		}
		rng, err := parseMotionRange(rangeStr)
		if err != nil {
			return err
		}
		src, err := clibakemaps.ReadImage(args[0])
		if err != nil {
			return err
		}
		sheet := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
		draw.Draw(sheet, sheet.Rect, src, src.Bounds().Min, draw.Src)
		w, h := sheet.Rect.Dx(), sheet.Rect.Dy()
		if w%cols != 0 || h%rows != 0 {
			return clicore.Usagef("-grid %dx%d does not divide the %dx%d sheet into whole cells", cols, rows, w, h)
		}
		cw, ch := w/cols, h/rows
		cell := func(i int) image.Rectangle {
			return image.Rect(i%cols*cw, i/cols*ch, (i%cols+1)*cw, (i/cols+1)*ch)
		}

		// Each frame's flow depends only on its pair of frames, so the frames run side by side and the sheet is the same for any number of workers.
		fields := make([]*motionvec.Field, frames)
		next := make(chan int)
		var wg sync.WaitGroup
		for range min(runtime.GOMAXPROCS(0), frames) {
			wg.Go(func() {
				for i := range next {
					fields[i] = frameFlow(sheet, cell, i, frames, loop)
				}
			})
		}
		for i := range frames {
			next <- i
		}
		close(next)
		wg.Wait()

		most := 0.0
		for _, f := range fields {
			most = max(most, f.MaxOffset())
		}
		if rng == 0 {
			rng = motionvec.AutoRange(most)
		}
		mv := motionvec.Still(sheet.Rect)
		for i, f := range fields {
			f.Draw(mv, cell(i).Min.X, cell(i).Min.Y, rng)
		}
		if err := climesh.WritePNGFile(out, mv); err != nil {
			return err
		}
		doc := TexmotionvecResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texmotionvec", Diagnostics: []diag.Diagnostic{}},
			Sheet:      args[0], File: out, Cols: cols, Rows: rows, Frames: frames, CellWidth: cw, CellHeight: ch, Loop: loop,
			MotionRange: rng, MaxOffset: math.Round(most*1e6) / 1e6, GOARCH: runtime.GOARCH, PixelSHA256: renderanime.PixelHash(mv),
			MS: time.Since(t0).Milliseconds(),
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%d frames of %dx%d, motion range %v)\n", out, frames, cw, ch, rng)
		})
	}
}

// frameFlow is the motion of frame i of the sheet to the next: the first after the last when loop is set, otherwise the last frame's is the motion into it from the frame before.
func frameFlow(sheet *image.RGBA, cell func(int) image.Rectangle, i, frames int, loop bool) *motionvec.Field {
	switch {
	case i+1 < frames:
		return motionvec.Flow(sheet, sheet, cell(i), cell(i+1))
	case loop:
		return motionvec.Flow(sheet, sheet, cell(i), cell(0))
	case i > 0:
		f := motionvec.Flow(sheet, sheet, cell(i), cell(i-1))
		for k := range f.U {
			f.U[k], f.V[k] = -f.U[k], -f.V[k]
		}
		return f
	}
	r := cell(i)
	return motionvec.NewField(r.Dx(), r.Dy())
}

// parseGridFlag reads -grid CxR.
func parseGridFlag(s string) (cols, rows int, err error) {
	cs, rs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if ok {
		cols, err = strconv.Atoi(cs)
		if err == nil {
			rows, err = strconv.Atoi(rs)
		}
	}
	if !ok || err != nil || cols < 1 || rows < 1 {
		return 0, 0, clicore.Usagef("-grid must be columns x rows, such as 8x4, got %q", s)
	}
	return cols, rows, nil
}
