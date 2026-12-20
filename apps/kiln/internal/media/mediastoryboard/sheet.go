package mediastoryboard

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Layout of the storyboard sheet, in pixels.
const (
	margin    = 12 // around the grid
	gap       = 12 // between cells
	border    = 1  // the frame line around each panel
	lineH     = 15 // caption line pitch; basicfont.Face7x13 is 13 px tall
	captionH  = 2*lineH + 6
	captionIn = 4 // caption inset below the panel
)

// DefaultCols is how many panels a sheet row holds when -cols is not given.
const DefaultCols = 3

// Colours of the sheet: dark panel frames and captions on paper.
var (
	paper  = color.RGBA{R: 244, G: 242, B: 236, A: 255}
	ink    = color.RGBA{R: 28, G: 28, B: 30, A: 255}
	pencil = color.RGBA{R: 104, G: 104, B: 110, A: 255}
)

// Caption returns the two caption lines of a shot: its number and camera, then its frame and time range.
func Caption(s Shot) (title, timing string) {
	return fmt.Sprintf("Shot %d  %s", s.Index, s.Camera), fmt.Sprintf("f %d-%d  %.2f-%.2fs", s.Start, s.End, s.StartSeconds, s.EndSeconds)
}

// Sheet lays panels out cols to a row, each framed and captioned below with its shot, panels[i] showing shots[i]. Every panel must have the size of the first. The sheet is a pure function of its arguments.
func Sheet(panels []*image.RGBA, shots []Shot, cols int) (*image.RGBA, error) {
	if len(panels) == 0 || len(panels) != len(shots) {
		return nil, fmt.Errorf("storyboard: %d panels for %d shots", len(panels), len(shots))
	}
	pw, ph := panels[0].Bounds().Dx(), panels[0].Bounds().Dy()
	for i, p := range panels {
		if p.Bounds().Dx() != pw || p.Bounds().Dy() != ph {
			return nil, fmt.Errorf("storyboard: panel %d is %v, want %dx%d like panel 1", i+1, p.Bounds().Size(), pw, ph)
		}
	}
	cols = max(1, min(cols, len(panels)))
	rows := (len(panels) + cols - 1) / cols
	cellW, cellH := pw+2*border, ph+2*border+captionIn+captionH
	w := 2*margin + cols*cellW + (cols-1)*gap
	h := 2*margin + rows*cellH + (rows-1)*gap
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Rect, image.NewUniform(paper), image.Point{}, draw.Src)
	for i, p := range panels {
		x := margin + (i%cols)*(cellW+gap)
		y := margin + (i/cols)*(cellH+gap)
		frame := image.Rect(x, y, x+cellW, y+ph+2*border)
		draw.Draw(dst, frame, image.NewUniform(ink), image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect(x+border, y+border, x+border+pw, y+border+ph), p, p.Bounds().Min, draw.Src)
		title, timing := Caption(shots[i])
		capY := frame.Max.Y + captionIn
		clip := image.Rect(x, capY, x+cellW, capY+captionH)
		text(dst, clip, x, capY+lineH-3, title, ink)
		text(dst, clip, x, capY+2*lineH-3, timing, pencil)
	}
	return dst, nil
}

// text draws s with its baseline at (x, baseline), clipped to clip so a long camera name stops at its panel's edge.
func text(dst *image.RGBA, clip image.Rectangle, x, baseline int, s string, c color.RGBA) {
	d := &font.Drawer{Dst: dst.SubImage(clip).(*image.RGBA), Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, baseline)}
	d.DrawString(s)
}
