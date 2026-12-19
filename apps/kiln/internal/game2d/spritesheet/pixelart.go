package spritesheet

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"os"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// PixelArtOptions are the -pixel-art settings: each cell renders Oversample times larger and shrinks with Filter (area or nearest) to fully opaque or fully transparent pixels, which map to a palette of Colors chosen by median cut over the sheet or to the fixed Palette, optionally Dithered, with an Outline drawn around each sprite.
type PixelArtOptions struct {
	Oversample int
	Filter     string
	Colors     int
	Palette    []color.RGBA
	Dither     bool
	Outline    *color.RGBA
}

// PixelArt records the -pixel-art settings in the atlas: the internal oversampling factor, the downsample filter, the palette the opaque pixels were mapped to (#rrggbb, darkest first when computed), whether they were dithered and the outline colour.
type PixelArt struct {
	Oversample int      `json:"oversample"`
	Filter     string   `json:"filter"`
	Palette    []string `json:"palette,omitempty"`
	Dither     bool     `json:"dither,omitempty"`
	Outline    string   `json:"outline,omitempty"`
}

// validate checks the settings, naming the kiln sprite flags at fault.
func (pa *PixelArtOptions) validate() error {
	switch {
	case pa.Oversample < 1 || pa.Oversample > 8:
		return usagef("-oversample must be between 1 and 8, got %d", pa.Oversample)
	case pa.Filter != "area" && pa.Filter != "nearest":
		return usagef("-filter must be area or nearest, got %q", pa.Filter)
	case pa.Colors != 0 && (pa.Colors < 2 || pa.Colors > mediacore.MaxPalette):
		return usagef("-palette must be a colour count from 2 to %d or a .hex or .png file, got %d", mediacore.MaxPalette, pa.Colors)
	case pa.Colors != 0 && pa.Palette != nil:
		return usagef("-palette is either a colour count or a palette file, not both")
	case pa.Dither && pa.Colors == 0 && pa.Palette == nil:
		return usagef("-dither needs -palette, the colours it dithers between")
	}
	return nil
}

// apply runs the pixel-art passes after the cells were shrunk and given hard alpha: the palette (one for the whole sheet, so every direction and frame share it), then the outline of each cell. It returns what the atlas records.
func (pa *PixelArtOptions) apply(grid *image.RGBA, w, h int) *PixelArt {
	rec := &PixelArt{Oversample: pa.Oversample, Filter: pa.Filter, Dither: pa.Dither}
	pal := pa.Palette
	if pa.Colors > 0 {
		pal = mediacore.MedianCut(grid, pa.Colors)
	}
	if len(pal) > 0 {
		mediacore.Quantize(grid, pal, pa.Dither)
		for _, c := range pal {
			rec.Palette = append(rec.Palette, mediacore.HexColor(c))
		}
	}
	if pa.Outline != nil {
		for y := 0; y < grid.Rect.Dy(); y += h {
			for x := 0; x < grid.Rect.Dx(); x += w {
				mediacore.Outline(grid, image.Rect(x, y, x+w, y+h), *pa.Outline)
			}
		}
		rec.Outline = mediacore.HexColor(*pa.Outline)
	}
	return rec
}

// writeSidecar writes the NSGo Game import sidecar of the sheet at png. When the sheet is an untrimmed grid it sets image.slice to the rendered cells and image.pivot to each one's ground anchor, for a game atlas target that packs the sheet; otherwise it clears both, which a sheet of another layout would get wrong. A -pixel-art sheet also gets image.filter: nearest, so the engine samples its pixels sharp. It returns the sidecar's path, or "" when there was nothing to write.
func writeSidecar(png string, at *Atlas) (string, error) {
	slice, pivot := sliceGrid(at)
	if slice == nil && at.PixelArt == nil {
		// Nothing to set: only a sidecar already there may hold a stale slice to clear.
		if _, err := os.Stat(importsidecar.Path(png)); errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
	}
	return importsidecar.Update(png, func(f *importsettings.File) {
		if f.Image == nil {
			if slice == nil && at.PixelArt == nil {
				return
			}
			f.Image = &importsettings.Image{}
		}
		if at.PixelArt != nil {
			f.Image.Filter = "nearest"
		}
		f.Image.Slice, f.Image.Pivot = slice, pivot
	})
}

// sliceGrid returns the slice and pivots of a sheet whose rendered frames fill whole cells row by row from the top left, the order and size importsettings.Slice cuts, or nil for a trimmed or packed sheet. The pivot of the first frame is the default; other cells are listed only where theirs differs.
func sliceGrid(at *Atlas) (*importsettings.Slice, *importsettings.Pivot) {
	if at.Trimmed || at.CellWidth <= 0 || at.CellHeight <= 0 || len(at.Frames) == 0 {
		return nil, nil
	}
	cols := at.Width / at.CellWidth
	var cells []Frame
	for _, f := range at.Frames {
		if f.Rendered() {
			cells = append(cells, f)
		}
	}
	for i, f := range cells {
		if cols == 0 || f.W != at.CellWidth || f.H != at.CellHeight || f.X != i%cols*at.CellWidth || f.Y != i/cols*at.CellHeight {
			return nil, nil
		}
	}
	def := importsettings.PivotPoint{cells[0].PivotX, cells[0].PivotY}
	pivot := &importsettings.Pivot{Default: &def}
	for i, f := range cells[1:] {
		if p := (importsettings.PivotPoint{f.PivotX, f.PivotY}); p != def {
			pivot.Cells = append(pivot.Cells, importsettings.CellPivot{Cell: i + 1, Pivot: p})
		}
	}
	return &importsettings.Slice{Width: at.CellWidth, Height: at.CellHeight, Count: len(cells)}, pivot
}
