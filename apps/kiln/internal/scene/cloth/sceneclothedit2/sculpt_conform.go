package sceneclothedit2

import (
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// conformPanel samples the solid before cp (through snapper's target, the main solid without detail) over cp's panel's box widened by the margin, then shrinks the box to the cells the sheet can reach.
func conformPanel(cp *scenesculpt.CompiledPrim, snapper *snapContext, field string, gap float64) error {
	if err := scenesculpt.CheckFinite(field, gap); err != nil {
		return err
	}
	t, err := snapper.Target(&scenesculpt.ResolvedSnap{Field: field, To: -1})
	if err != nil {
		return err
	}
	pn := cp.Panel
	var span float64
	for c := range 3 {
		span = math.Max(span, pn.Hi[c]-pn.Lo[c])
	}
	margin := scenesculpt.SculptConformMargin*span + math.Abs(gap)/pn.Scale
	b := &scenesculpt.PanelBody{Cell: (span + 2*margin) / (scenesculpt.SculptConformMaxSide - 1), Gap: gap / pn.Scale, Inv: 1 / math.Sqrt(1+3*scenesculpt.Sq(pn.Lip))}
	for _, w := range pn.Wrap {
		b.Band = math.Max(b.Band, w[0])
	}
	if pn.Wrap == nil {
		for _, c := range pn.Poly {
			b.Band = math.Max(b.Band, math.Max(math.Abs(c[0]), math.Abs(c[1])))
		}
	}
	b.Band = scenesculpt.SculptConformBand*b.Band + math.Abs(gap)/pn.Scale
	for c := range 3 {
		b.Org[c] = pn.Lo[c] - margin
		b.Dims[c] = max(2, int(math.Ceil((pn.Hi[c]-pn.Lo[c]+2*margin)/b.Cell))+1)
	}
	b.Vals = make([]float64, b.Dims[0]*b.Dims[1]*b.Dims[2])
	// Each z slice is its own goroutine's, writing only its own samples, so the grid is the same however they are scheduled.
	var wg sync.WaitGroup
	for z := range b.Dims[2] {
		wg.Go(func() {
			for y := range b.Dims[1] {
				for x := range b.Dims[0] {
					q := [3]float64{b.Org[0] + float64(x)*b.Cell, b.Org[1] + float64(y)*b.Cell, b.Org[2] + float64(z)*b.Cell}
					b.Vals[(z*b.Dims[1]+y)*b.Dims[0]+x] = t.Sdf(cp.World(q)) / pn.Scale
				}
			}
		})
	}
	wg.Wait()
	pn.Body = b
	if !pn.ConformBounds() {
		return scenesculpt.SculptFieldErrFix(field, "move the panel's pos or wrap onto the body, or change conform", "the sheet %v m off the solid built so far never meets the panel's outline", gap)
	}
	return nil
}
