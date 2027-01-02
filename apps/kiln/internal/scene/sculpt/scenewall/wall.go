// Package scenewall keeps the wall a cut leaves of a solid whole on a grid that is too coarse for it. The corners of a grid miss a wall thinner than two cells here and there, and the knife edge where a cut runs out of a solid at a slant everywhere along it, so the surface comes out with holes and a rim of torn rags. Sheet is a sheet of a thickness the grid holds, which lies along the middle of the wall and ends in a round rim where the wall itself ends; a fold adds the sheets of its cuts to the solid they cut.
package scenewall

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// Two faces are the sides of a wall where the cosine of the angle the solid has between them is wallCos or more, and the edge of a block where it is edgeCos or less.
	wallCos = .75
	edgeCos = .5
	// flat is the least sine of half that angle: what is flatter has no rim to find.
	flat = .02
)

// Cut is the field of the operand dp of a subtract or an intersect as the smooth maximum of the fold sees it: negative inside what is kept.
func Cut(dp float64, op string) float64 {
	if op == "subtract" {
		return -dp
	}
	return dp
}

// Reaches reports whether a sheet thick wide can change the field at a point where the solid is a and the cut (Cut) c, joined over k. It can only where the wall is thinner than thick and what k takes off it, and no further out than thick.
func Reaches(a, c, k, thick float64) bool {
	return a+c > -(thick+k/2) && max(a, c) < thick
}

// Run is a run of cuts a fold makes one after another of the same solid, whose walls are held together, Thick wide: a rim where one cut runs into another is the end of one wall, not of two. K is the most its blends add to the field, four times over. The zero Run holds nothing.
type Run struct {
	ID       int32
	Thick, K float64
}

// mostCuts is how many cuts near one point are told apart; more are taken for one.
const mostCuts = 6

// Cuts is a Run at one point, as far as the fold has come: the solid A it cuts, and the cuts from item From of the fold on with the sheets of their walls.
type Cuts struct {
	Run
	From int
	A    float64
	n    int
	held bool
	cut  [mostCuts]struct{ c, sheet, share float64 }
}

// Start begins the run r, about to cut the solid a from item from of the fold on.
func (w *Cuts) Start(r Run, from int, a float64) {
	w.Run, w.From, w.A, w.n, w.held = r, from, a, 0, false
}

// Join adds a cut (Cut) c and its sheet with its share (Sheet), +Inf and 0 where it leaves none.
func (w *Cuts) Join(c, sheet, share float64) {
	w.held = w.held || !math.IsInf(sheet, 1)
	if w.n == mostCuts {
		last := &w.cut[mostCuts-1]
		last.c, last.sheet, last.share = max(last.c, c), min(last.sheet, sheet), max(last.share, share)
		return
	}
	w.cut[w.n].c, w.cut[w.n].sheet, w.cut[w.n].share = c, sheet, share
	w.n++
}

// Hold is the solid s as the fold has cut it with the sheets added. A cut goes through the sheet of another as it does through the solid, so a rim where two cuts meet stays where it is, but it is as round as the sheet is thick: the corners of so thin an edge fall between those of the grid.
func (w *Cuts) Hold(s float64) float64 {
	if !w.held {
		return s
	}
	sheets := math.Inf(1)
	for i := range w.n {
		at := &w.cut[i]
		if math.IsInf(at.sheet, 1) {
			continue
		}
		sheet := at.sheet
		by := at.share * scenesculpt.ClampF64(1-2*at.sheet/w.Thick, 0, 1)
		for j := range w.n {
			if j == i {
				continue
			}
			other := &w.cut[j]
			sheet = max(sheet, min(scenesculpt.Smax(at.sheet, other.c, w.Thick), max(at.sheet, other.sheet)))
			// Where the other cut runs along the same wall it makes no rim.
			if round := by * scenesculpt.ClampF64(4*other.sheet/w.Thick, 0, 1); round > 0 {
				s = max(s, scenesculpt.Smax(max(w.A, at.c), other.c, w.Thick*round))
			}
		}
		sheets = min(sheets, sheet)
	}
	return min(s, sheets)
}

// Span is a Run over a ball: the bounds of the solid it cuts and of what its cuts leave.
type Span struct {
	Run
	alo, ahi, clo, chi float64
}

// Next moves on to the fold's next operand, which is of the run next, where the solid is bounded by lo and hi: it returns the bounds with the walls of the run before held, unless the operand is one more cut of it.
func (w *Span) Next(next Run, lo, hi float64) (float64, float64) {
	if w.ID == next.ID {
		return lo, hi
	}
	if w.ID != 0 && w.reaches(w.chi) && max(w.alo, w.clo) < w.Thick {
		lo -= w.Thick/2 + w.K/4
		hi += w.Thick / 4
	}
	*w = Span{next, lo, hi, math.Inf(-1), math.Inf(-1)}
	return lo, hi
}

// reaches reports whether a cut whose field is at most c leaves a wall thin enough to be held somewhere in the ball.
func (w *Span) reaches(c float64) bool {
	return w.ahi+c+2*scenesculpt.SculptMargin(max(math.Abs(w.ahi), math.Abs(c))) > -(w.Thick + w.K/2)
}

// Joins adds the cut by an operand between plo and phi to the run, and reports whether the fold must keep it for the wall it leaves, even where it leaves the solid, lo or more, as it is.
func (w *Span) Joins(lo, plo, phi float64, op string) bool {
	if w.ID == 0 {
		return false
	}
	clo, chi := plo, phi
	if op == "subtract" {
		clo, chi = -phi, -plo
	}
	w.clo, w.chi = max(w.clo, clo), max(w.chi, chi)
	return (w.reaches(chi) || chi > -2*w.Thick) && lo-scenesculpt.SculptMargin(lo) < w.Thick
}

// Sheet is the field of the sheet thick wide along the wall between a solid a and its cut c, joined over k. facing is the cosine of the angle between the directions in which a and c grow: -1 for the two sides of a wall, and 0 for the edge of a square rim, which has no sheet. share is how much of a wall the two are, 1 for the sides of one and 0 where there is no sheet.
//
// It is a capsule across the wall. m is the distance from its middle, and u how far the point lies beyond where the wall ends, both read off a and c, which grow along the sides' normals; the capsule's round end stops there, so a rim stands where it was written. The wall ends where the sides meet or, since the blend takes k/4 off both, where they come within k/2 of each other: the blend has rounded off what was beyond, and a sheet that went on to where the sides meet would stand out of the solid as a lump. The wider the angle between the sides, up to the edge of a block, the further back the end is drawn, to where it touches both of them and adds nothing: made thinner instead, it would be a thread between the samples.
func Sheet(a, c, k, thick, facing float64) (sheet, share float64) {
	if !Reaches(a, c, k, thick) {
		return math.Inf(1), 0
	}
	w := scenesculpt.ClampF64((-facing-edgeCos)/(wallCos-edgeCos), 0, 1)
	if w == 0 {
		return math.Inf(1), 0
	}
	sin := max(math.Sqrt(max(1+facing, 0)/2), flat)
	r := thick / 2
	m := (a - c) / 2 / math.Sqrt(1-sin*sin)
	w *= w * (3 - 2*w)
	u := max(0, r*(w+(1-w)/sin)+(a+c+k/2)/(2*sin))
	return math.Sqrt(m*m+u*u) - r, w
}
