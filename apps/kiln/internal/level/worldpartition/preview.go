package worldpartition

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var (
	previewBack     = color.RGBA{21, 24, 29, 255}
	previewGrid     = color.RGBA{58, 64, 74, 255}
	previewFarGrid  = color.RGBA{86, 118, 178, 255}
	previewLoaded   = color.RGBA{46, 112, 70, 255}
	previewRetained = color.RGBA{92, 80, 40, 255}
	previewFarFill  = color.RGBA{30, 48, 86, 255}
	previewObject   = color.RGBA{205, 208, 214, 255}
	previewFarObj   = color.RGBA{120, 170, 255, 255}
	previewAlways   = color.RGBA{232, 96, 204, 255}
	previewSource   = color.RGBA{255, 255, 255, 255}
	previewLabelBg  = color.RGBA{0, 0, 0, 200}
)

// Preview draws the partitioned level from above, X to the right and Z down, width pixels wide: the cells loaded around one streaming source at src (green for the default grid's load radius, amber out to its unload radius, blue for the far grid's), the default and far grid lines, each object's XZ bounds (grey in the default grid, blue in the far grid, magenta always loaded), every non-empty default cell's object count and each far cell's (F), and the source as a white cross.
func (rep *Report) Preview(src [2]float64, width int) *image.RGBA {
	width = max(width, 64)
	cell, far := rep.Partition.CellSize, 0.0
	if g, ok := rep.Partition.Grid(FarGrid); ok {
		far = g.CellSize
	}
	// The view spans the objects, their cells and the source.
	ext := [4]float64{src[0], src[1], src[0], src[1]}
	grow := func(x0, z0, x1, z1 float64) {
		ext = [4]float64{min(ext[0], x0), min(ext[1], z0), max(ext[2], x1), max(ext[3], z1)}
	}
	for _, o := range rep.Objects {
		if o.placed {
			grow(o.Bounds[0], o.Bounds[1], o.Bounds[2], o.Bounds[3])
		}
	}
	for _, c := range rep.Cells {
		if c.Grid == "default" {
			grow(float64(c.X)*cell, float64(c.Z)*cell, float64(c.X+1)*cell, float64(c.Z+1)*cell)
		}
	}
	ext[0] = math.Floor(ext[0]/cell) * cell
	ext[1] = math.Floor(ext[1]/cell) * cell
	ext[2] = math.Ceil(ext[2]/cell+1e-9) * cell
	ext[3] = math.Ceil(ext[3]/cell+1e-9) * cell
	const pad = 8
	scale := float64(width-2*pad) / (ext[2] - ext[0])
	height := min(int(math.Ceil((ext[3]-ext[1])*scale))+2*pad, 4*width)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fillRect(img, img.Bounds(), previewBack)
	px := func(x, z float64) image.Point {
		return image.Pt(pad+int(math.Floor((x-ext[0])*scale)), pad+int(math.Floor((z-ext[1])*scale)))
	}
	cellRect := func(g float64, c sceneformat.CellCoord) image.Rectangle {
		a := px(float64(c.X)*g, float64(c.Y)*g)
		b := px(float64(c.X+1)*g, float64(c.Y+1)*g)
		return image.Rectangle{Min: a, Max: b}
	}

	loaded := map[sceneformat.CellKey]bool{}
	for _, k := range rep.around(src[0], src[1], false, true) {
		loaded[k] = true
	}
	retained := rep.around(src[0], src[1], true, true)
	// The far grid's cells go under the default grid's.
	for _, k := range retained {
		if k.Grid == FarGrid && loaded[k] {
			fillRect(img, cellRect(far, k.Coord).Inset(1), previewFarFill)
		}
	}
	for _, k := range retained {
		switch {
		case k.Grid == FarGrid:
		case loaded[k]:
			fillRect(img, cellRect(cell, k.Coord), previewLoaded)
		default:
			fillRect(img, cellRect(cell, k.Coord), previewRetained)
		}
	}
	for x := ext[0]; x <= ext[2]+1e-9; x += cell {
		p := px(x, 0).X
		fillRect(img, image.Rect(p, pad, p+1, height-pad), previewGrid)
	}
	for z := ext[1]; z <= ext[3]+1e-9; z += cell {
		p := px(0, z).Y
		fillRect(img, image.Rect(pad, p, width-pad, p+1), previewGrid)
	}
	if far > 0 {
		for x := math.Ceil(ext[0]/far) * far; x <= ext[2]+1e-9; x += far {
			p := px(x, 0).X
			fillRect(img, image.Rect(p-1, pad, p+1, height-pad), previewFarGrid)
		}
		for z := math.Ceil(ext[1]/far) * far; z <= ext[3]+1e-9; z += far {
			p := px(0, z).Y
			fillRect(img, image.Rect(pad, p-1, width-pad, p+1), previewFarGrid)
		}
	}
	for _, o := range rep.Objects {
		if !o.placed {
			continue
		}
		col := previewObject
		switch {
		case o.AlwaysLoaded:
			col = previewAlways
		case o.Grid == FarGrid:
			col = previewFarObj
		}
		a, b := px(o.Bounds[0], o.Bounds[1]), px(o.Bounds[2], o.Bounds[3])
		r := image.Rectangle{Min: a, Max: b.Add(image.Pt(1, 1))}
		if r.Dx() < 3 || r.Dy() < 3 {
			c := r.Min.Add(r.Max).Div(2)
			r = image.Rect(c.X-1, c.Y-1, c.X+2, c.Y+2)
		}
		// Far and always-loaded objects are outlined only, so a terrain or landmark does not hide the loaded cells under it.
		if col == previewObject {
			fillRect(img, r, blend(col, previewBack, 0.35))
		}
		strokeRect(img, r, col)
	}
	labelScale := 1
	if cell*scale >= 48 {
		labelScale = 2
	}
	for _, c := range rep.Cells {
		at := cellRect(cell, sceneformat.CellCoord{X: c.X, Y: c.Z}).Min.Add(image.Pt(2, 2))
		text := fmt.Sprint(c.Objects)
		bg := previewLabelBg
		if c.Grid == FarGrid {
			// A far cell's count goes in its top-right corner, clear of the default cell counts at the top-left of every cell.
			text, bg = "F"+text, color.RGBA{24, 40, 80, 230}
			r := cellRect(far, sceneformat.CellCoord{X: c.X, Y: c.Z})
			at = image.Pt(r.Max.X-mediacore.LabelWidth(text, labelScale)-3, r.Min.Y+2)
		}
		mediacore.DrawLabel(img, at, text, labelScale, previewSource, bg)
	}
	s := px(src[0], src[1])
	fillRect(img, image.Rect(s.X-6, s.Y-1, s.X+7, s.Y+2), previewSource)
	fillRect(img, image.Rect(s.X-1, s.Y-6, s.X+2, s.Y+7), previewSource)
	return img
}

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func strokeRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fillRect(img, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fillRect(img, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}

func blend(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*t + float64(y)*(1-t))) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
