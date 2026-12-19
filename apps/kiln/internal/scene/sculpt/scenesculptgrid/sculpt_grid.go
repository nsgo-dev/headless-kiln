package scenesculptgrid

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
)

// newSculptGrid bounds the field over every cell brick, samples the pages of the bricks the surface can cross, and marks the ones it does cross live.
func NewSculptGrid(f *sceneclothedit2.SculptField) *sceneclothedit2.SculptGrid {
	g, _ := sceneclothedit2.NewSculptGridCtx(context.Background(), f)
	return g
}
