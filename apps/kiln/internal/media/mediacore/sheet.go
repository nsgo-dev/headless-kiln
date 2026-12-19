package mediacore

import (
	"errors"
	"fmt"
	"image"
	"image/color"
)

// Contact sheet layout.
const (
	// sheetGap is the space in sheet pixels around and between cells.
	sheetGap = 2
	// labelEvery sets the label size: one font pixel per labelEvery pixels of the cell's shorter side, and at least one.
	labelEvery = 40
)

var (
	sheetBackground = color.RGBA{0x30, 0x30, 0x30, 0xff}
	labelBackground = color.RGBA{0x00, 0x00, 0x00, 0xff}
	// LabelInk is the colour of the frame numbers on a contact sheet.
	LabelInk = color.RGBA{0xff, 0xff, 0xff, 0xff}
)

// SheetGrid returns the columns and rows of a contact sheet of n frames: ceil(sqrt n) columns and as many rows as they need.
func SheetGrid(n int) (cols, rows int) {
	if n <= 0 {
		return 0, 0
	}
	cols = 1
	for cols*cols < n {
		cols++
	}
	return cols, (n + cols - 1) / cols
}

// ContactSheet lays frames out in a SheetGrid in order, left to right and top to bottom, and writes labels[i], the frame number, in the top-left corner of frame i with the built-in 3x5 digit font. Every frame is shrunk by the smallest integer factor that keeps the sheet's longer edge within maxEdge, averaging each factor x factor block (the blocks on the right and bottom edges may be partial); a maxEdge of 0 or less keeps full size. Every frame must have the size of the first, and labels must be non-negative and as many as the frames.
func ContactSheet(frames []*image.RGBA, labels []int, maxEdge int) (*image.RGBA, error) {
	if len(frames) == 0 {
		return nil, errors.New("media: contact sheet needs at least one frame")
	}
	if len(labels) != len(frames) {
		return nil, fmt.Errorf("media: contact sheet has %d frames but %d labels", len(frames), len(labels))
	}
	size := frames[0].Bounds().Size()
	if size.X <= 0 || size.Y <= 0 {
		return nil, errors.New("media: contact sheet frames are empty")
	}
	for i, f := range frames {
		if f == nil {
			return nil, fmt.Errorf("media: contact sheet frame %d is nil", i+1)
		}
		if f.Bounds().Size() != size {
			return nil, fmt.Errorf("media: contact sheet frame %d is %v, want %v like frame 1", i+1, f.Bounds().Size(), size)
		}
		if labels[i] < 0 {
			return nil, fmt.Errorf("media: contact sheet label %d is negative", labels[i])
		}
	}

	cols, rows := SheetGrid(len(frames))
	factor, cell := 1, size
	if maxEdge > 0 {
		for {
			cell = image.Pt(ceilDiv(size.X, factor), ceilDiv(size.Y, factor))
			if max(sheetEdge(cols, cell.X), sheetEdge(rows, cell.Y)) <= maxEdge || (cell.X == 1 && cell.Y == 1) {
				break
			}
			factor++
		}
	}

	sheet := image.NewRGBA(image.Rect(0, 0, sheetEdge(cols, cell.X), sheetEdge(rows, cell.Y)))
	fill(sheet, sheet.Rect, sheetBackground)
	scale := max(1, min(cell.X, cell.Y)/labelEvery)
	for i, f := range frames {
		at := image.Pt(sheetGap+(i%cols)*(cell.X+sheetGap), sheetGap+(i/cols)*(cell.Y+sheetGap))
		boxDownscale(sheet, at, f, factor)
		// Draw the label into the cell's own view of the sheet, so a number wider than a tiny cell is clipped there instead of spilling into the gap or the next cell.
		c := sheet.SubImage(image.Rectangle{Min: at, Max: at.Add(cell)}).(*image.RGBA)
		fill(c, image.Rectangle{Min: at, Max: at.Add(numberSize(labels[i], scale)).Add(image.Pt(2*scale, 2*scale))}, labelBackground)
		drawNumber(c, at.Add(image.Pt(scale, scale)), labels[i], scale, LabelInk)
	}
	return sheet, nil
}

// boxDownscale writes src shrunk by factor into dst at at: each output pixel is the rounded mean of a factor x factor block of src, or of the part of it inside src at the right and bottom edges.
func boxDownscale(dst *image.RGBA, at image.Point, src *image.RGBA, factor int) {
	b := src.Bounds()
	w, h := ceilDiv(b.Dx(), factor), ceilDiv(b.Dy(), factor)
	for oy := range h {
		y0, y1 := b.Min.Y+oy*factor, min(b.Min.Y+(oy+1)*factor, b.Max.Y)
		for ox := range w {
			x0, x1 := b.Min.X+ox*factor, min(b.Min.X+(ox+1)*factor, b.Max.X)
			var sum [4]int
			for y := y0; y < y1; y++ {
				o := src.PixOffset(x0, y)
				for x := 0; x < x1-x0; x++ {
					for c := range 4 {
						sum[c] += int(src.Pix[o+4*x+c])
					}
				}
			}
			n := (y1 - y0) * (x1 - x0)
			d := dst.PixOffset(at.X+ox, at.Y+oy)
			for c := range 4 {
				dst.Pix[d+c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

// sheetEdge is the length of a sheet side holding n cells of length cell, with a gap around and between them.
func sheetEdge(n, cell int) int { return n*cell + (n+1)*sheetGap }
