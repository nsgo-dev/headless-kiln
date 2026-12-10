package cli

import (
	"github.com/nsgo-dev/game/pkg/importsettings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/importsidecar"
)

// writePixelArtSidecar sets image.filter: nearest in the import sidecar of the -pixel-art sheet at png, so the engine samples its pixels sharp. When the sheet is an untrimmed grid it also sets image.slice to the cells and image.pivot to each frame's ground anchor, for a game atlas target that packs the sheet; otherwise it clears both, which a sheet of another layout would get wrong. It returns the sidecar's path.
func writePixelArtSidecar(png string, at *spriteAtlas) (string, error) {
	slice, pivot := spriteGrid(at)
	return importsidecar.Update(png, func(f *importsettings.File) {
		if f.Image == nil {
			f.Image = &importsettings.Image{}
		}
		f.Image.Filter = "nearest"
		f.Image.Slice, f.Image.Pivot = slice, pivot
	})
}

// spriteGrid returns the slice and pivots of a sheet whose frames fill whole cells row by row from the top left, the order and size importsettings.Slice cuts, or nil for a trimmed or packed sheet. The pivot of the first frame is the default; other frames are listed only where theirs differs.
func spriteGrid(at *spriteAtlas) (*importsettings.Slice, *importsettings.Pivot) {
	if at.Trimmed || at.CellWidth <= 0 || at.CellHeight <= 0 || len(at.Frames) == 0 {
		return nil, nil
	}
	cols := at.Width / at.CellWidth
	for i, f := range at.Frames {
		if cols == 0 || f.W != at.CellWidth || f.H != at.CellHeight || f.X != i%cols*at.CellWidth || f.Y != i/cols*at.CellHeight {
			return nil, nil
		}
	}
	def := importsettings.PivotPoint{at.Frames[0].PivotX, at.Frames[0].PivotY}
	pivot := &importsettings.Pivot{Default: &def}
	for i, f := range at.Frames[1:] {
		if p := (importsettings.PivotPoint{f.PivotX, f.PivotY}); p != def {
			pivot.Cells = append(pivot.Cells, importsettings.CellPivot{Cell: i + 1, Pivot: p})
		}
	}
	return &importsettings.Slice{Width: at.CellWidth, Height: at.CellHeight, Count: len(at.Frames)}, pivot
}
