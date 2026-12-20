package match3art

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

// Visions are the colour visions the colours are checked under: normal, then a11y's three dichromacies at full severity.
var Visions = []a11y.ColorVision{a11y.VisionNormal, a11y.VisionProtanopia, a11y.VisionDeuteranopia, a11y.VisionTritanopia}

// VisionReport is the closest pair of colours under one colour vision.
type VisionReport struct {
	Vision string `json:"vision"`
	// Distance is a11y.ColorDistance of the closest pair after a11y.Simulate: Euclidean sRGB distance in 8-bit units, 0 to 441.67.
	Distance float64 `json:"distance"`
	A        string  `json:"a"`
	B        string  `json:"b"`
}

// Confusion is a pair of colours closer than the threshold under a colour vision, with their silhouettes.
type Confusion struct {
	Vision   string  `json:"vision"`
	A        string  `json:"a"`
	B        string  `json:"b"`
	AID      int     `json:"aId"`
	BID      int     `json:"bId"`
	Distance float64 `json:"distance"`
	ShapeA   Shape   `json:"shapeA"`
	ShapeB   Shape   `json:"shapeB"`
	// ShapesDiffer says the pair is still told apart by silhouette.
	ShapesDiffer bool `json:"shapesDiffer"`
}

func coreColor(c Color) core.Color { return colora11y.FromNRGBA(c.RGB) }

// Distinguish measures every pair of colours under each of Visions with NSGo Game's own simulation (a11y.Simulate) and distance (a11y.ColorDistance), and returns the closest pair under each and every pair closer than threshold, rounded to 0.01.
func Distinguish(colors []Color, threshold float64) ([]VisionReport, []Confusion) {
	var reports []VisionReport
	var confused []Confusion
	for _, v := range Visions {
		sim := make([]core.Color, len(colors))
		for i, c := range colors {
			sim[i] = a11y.Simulate(coreColor(c), v)
		}
		r := VisionReport{Vision: v.String(), Distance: math.Inf(1)}
		for i := range colors {
			for j := i + 1; j < len(colors); j++ {
				d := math.Round(a11y.ColorDistance(sim[i], sim[j])*100) / 100
				if d < r.Distance {
					r.Distance, r.A, r.B = d, colors[i].Name, colors[j].Name
				}
				if d < threshold {
					confused = append(confused, Confusion{
						Vision: v.String(), A: colors[i].Name, B: colors[j].Name, AID: colors[i].ID, BID: colors[j].ID, Distance: d,
						ShapeA: colors[i].Shape, ShapeB: colors[j].Shape, ShapesDiffer: colors[i].Shape != colors[j].Shape,
					})
				}
			}
		}
		reports = append(reports, r)
	}
	return reports, confused
}
