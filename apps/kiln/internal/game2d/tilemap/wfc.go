package tilemap

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
)

// window is what a tile says of the terrain around it: for each lattice step from the tile it says something about, whether the plan cell there is the terrain. A wang-corner tile's steps run from its north-west corner to its four corners instead.
type window map[[2]int]bool

// tileWindow is the window of a tile drawn for mask: a blob tile's centre, sides and the corners it shows (a corner it leaves out is open only when both sides beside it are the terrain), a wang-edge or hex tile's centre and sides, and a wang-corner tile's corners.
func tileWindow(ts *Tileset, mask int) window {
	w := window{}
	switch ts.Layout {
	case tileset.WangCorner:
		for k, d := range cornerDirs {
			w[[2]int{(d[0] + 1) / 2, (d[1] + 1) / 2}] = mask&(1<<k) != 0
		}
		return w
	case Hex:
		for k, d := range hexDirs[ts.Shape] {
			w[d] = mask&(1<<k) != 0
		}
	case tileset.WangEdge:
		for k := 0; k < 8; k += 2 {
			w[blobDirs[k]] = mask&(1<<k) != 0
		}
	default:
		for k, d := range blobDirs {
			switch {
			case mask&(1<<k) != 0:
				w[d] = true
			case k%2 == 0 || mask&(1<<((k+7)%8)) != 0 && mask&(1<<((k+1)%8)) != 0:
				w[d] = false
			}
		}
	}
	w[[2]int{}] = true
	return w
}

// fits reports whether window b, a step away from window a, agrees with it wherever both say something.
func (a window) fits(b window, step [2]int) bool {
	for p, v := range a {
		if u, ok := b[[2]int{p[0] - step[0], p[1] - step[1]}]; ok && u != v {
			return false
		}
	}
	return true
}

// WFCPlan lays out a width by height plan by wave function collapse over the neighbourhoods ts draws a tile for (flipped and turned ones too with flip), as package wfc's solver collapses a level: every cell takes a tile or none, two neighbours on g's grid only where what they show of the terrain agrees, so every ground cell of the plan has a tile of the tileset. A blob, wang-edge or hex plan keeps a solid border one cell wide, so the terrain ends inside the map; a wang-corner plan's cells are its tiles' corners, one more each way than its tiles.
func WFCPlan(ts *Tileset, g Grid, width, height int, seed int64, flip bool) (*Plan, error) {
	if g.Orientation == "" {
		g = DefaultGrid(ts.Shape)
	}
	if err := g.Check(ts); err != nil {
		return nil, err
	}
	corner := ts.Layout == tileset.WangCorner
	gw, gh := width, height
	if corner {
		gw, gh = width-1, height-1
	}
	if gw < 1 || gh < 1 || !corner && (width < 3 || height < 3) {
		return nil, fmt.Errorf("tilemap: a %dx%d wfc plan is too small for a %s tileset", width, height, ts.Layout)
	}
	rules, wins, err := wfcRules(ts, flip)
	if err != nil {
		return nil, err
	}
	steps := latticeSteps(ts.Shape)
	cellOf := func(x, y int) [2]int {
		if corner {
			return [2]int{x, y}
		}
		a, b := g.Lattice(x, y)
		return [2]int{a, b}
	}
	o := wfc.Options{
		Size: [3]int{gw, 1, gh}, Seed: seed,
		Neighbour: func(c, d int) int {
			if d >= len(steps) {
				return -1
			}
			p := cellOf(c%gw, c/gw)
			x, y := p[0]+steps[d][0], p[1]+steps[d][1]
			if !corner {
				x, y = g.Cell(x, y)
			}
			if x < 0 || y < 0 || x >= gw || y >= gh {
				return -1
			}
			return y*gw + x
		},
	}
	if !corner {
		for y := range gh {
			for x := range gw {
				if x == 0 || y == 0 || x == gw-1 || y == gh-1 {
					o.Pins = append(o.Pins, wfc.Pin{Cell: [3]int{x, 0, y}, Piece: wfc.EmptyPiece, Rot: -1})
				}
			}
		}
	}
	res, err := wfc.Solve(rules, o)
	if err != nil {
		return nil, fmt.Errorf("tilemap: wfc: %w", err)
	}
	if !res.Solved {
		return nil, fmt.Errorf("tilemap: wfc found no layout of %s's tiles (%s after %d backtracks); try another seed or -flip", ts.Path, res.Reason, res.Backtracks)
	}
	p := &Plan{Width: width, Height: height, Open: make([]bool, width*height)}
	for c, v := range res.Cells {
		x, y := c%gw, c/gw
		if !corner {
			p.Open[y*width+x] = v != 0
			continue
		}
		for d, open := range wins[v] {
			p.Open[(y+d[1])*width+x+d[0]] = open
		}
	}
	if !slices.Contains(p.Open, true) {
		return nil, fmt.Errorf("tilemap: wfc left every cell solid; %s draws no tile that can stand inside a solid border", ts.Path)
	}
	return p, nil
}

// wfcRules are the rules WFCPlan collapses a plan by: the empty cell first, then a variant per neighbourhood ts draws a tile for (flipped and turned ones too with flip), named by its mask in increasing order, two neighbouring on ts's lattice only where the windows of terrain they show agree; the windows come back in variant order.
func wfcRules(ts *Tileset, flip bool) (*wfc.Rules, []window, error) {
	corner := ts.Layout == tileset.WangCorner
	empty := window{{}: false}
	if corner {
		empty = tileWindow(ts, 0)
	}
	vs := []wfc.Variant{{Piece: wfc.EmptyPiece}}
	wins := []window{empty}
	for _, mask := range slices.Sorted(maps.Keys(ts.candidates(flip))) {
		if corner && mask == 0 {
			continue
		}
		win := tileWindow(ts, mask)
		// A tile weighs more the more terrain it shows, so open ground grows into rooms rather than scattering into specks.
		k := 0.0
		for _, open := range win {
			if open {
				k++
			}
		}
		vs = append(vs, wfc.Variant{Piece: strconv.Itoa(mask), Weight: k * k})
		wins = append(wins, win)
		vs[0].Weight = max(vs[0].Weight, k*k)
	}
	if len(vs) == 1 {
		return nil, nil, fmt.Errorf("tilemap: %s draws no tile for wfc to place", ts.Path)
	}
	steps := latticeSteps(ts.Shape)
	rules := wfc.NewRules("tileset", vs, func(a, d, b int) bool {
		return d >= len(steps) || wins[a].fits(wins[b], steps[d])
	})
	return rules, wins, nil
}
