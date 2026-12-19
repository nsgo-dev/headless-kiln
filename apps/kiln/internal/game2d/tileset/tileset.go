// Package tileset describes the autotile layouts kiln tileset renders, the 47-tile blob set and the 16-tile Wang corner and edge sets, how each tile is put together from the four base pieces of a modular kit, and the Godot 4 and Tiled files that tell an engine which tile fits which neighbours.
package tileset

import (
	"fmt"
	"slices"
)

// Layout names an autotile layout.
type Layout string

const (
	// Blob is the 47-tile set matching all eight neighbours, a diagonal counting only when both sides beside it match.
	Blob Layout = "blob"
	// WangCorner is the 16-tile set matching the terrain at the four corners of a tile.
	WangCorner Layout = "wang-corner"
	// WangEdge is the 16-tile set matching the four side neighbours, drawn as a path one tile wide.
	WangEdge Layout = "wang-edge"
)

// Layouts lists the layouts in the order the command documents them.
var Layouts = []Layout{Blob, WangCorner, WangEdge}

// ParseLayout validates a layout name.
func ParseLayout(s string) (Layout, error) {
	l := Layout(s)
	if slices.Contains(Layouts, l) {
		return l, nil
	}
	return "", fmt.Errorf("unknown layout %q (want blob, wang-corner or wang-edge)", s)
}

// Sides N, E, S, W and corners NE, SE, SW, NW are indexed clockwise from north, so a quarter turn clockwise adds one. North is -Z and east is +X in the kit's space, so north is up in a top-down view.
const (
	N = iota
	E
	S
	W
)

const (
	NE = iota
	SE
	SW
	NW
)

// SideNames and CornerNames are the lower-case names of the sides and corners, by index.
var (
	SideNames   = [4]string{"n", "e", "s", "w"}
	CornerNames = [4]string{"ne", "se", "sw", "nw"}
)

// Blob neighbour mask bits, clockwise from north.
const (
	BitN  = 1 << iota // 1
	BitNE             // 2
	BitE              // 4
	BitSE             // 8
	BitS              // 16
	BitSW             // 32
	BitW              // 64
	BitNW             // 128
)

var sideBits = [4]int{BitN, BitE, BitS, BitW}
var cornerBits = [4]int{BitNE, BitSE, BitSW, BitNW}

// Tile is one tile of a layout: which of its neighbours (blob, wang-edge) or corners (wang-corner) are the terrain.
type Tile struct {
	// Mask is the tile's key: the eight-bit neighbour mask (BitN ... BitNW) of a blob or wang-edge tile, or for a wang-corner tile the four corner bits NE=1, SE=2, SW=4, NW=8.
	Mask int
	// Sides[d] is whether the neighbour across side d is the terrain; always false for wang-corner tiles, which match corners only.
	Sides [4]bool
	// Corners[k] is whether corner k is the terrain: the diagonal neighbour of a blob tile, kept only when both sides beside it are the terrain; the corner itself of a wang-corner tile; always false for wang-edge tiles.
	Corners [4]bool
}

// Empty reports whether the tile holds no terrain at all, the wang-corner tile with every corner outside; it renders transparent.
func (t Tile) Empty(l Layout) bool {
	return l == WangCorner && t.Mask == 0
}

// Tiles returns a layout's tiles in sheet order, ascending by mask.
func Tiles(l Layout) []Tile {
	var out []Tile
	switch l {
	case Blob:
		seen := map[int]bool{}
		var masks []int
		for m := range 256 {
			r := ReduceBlob(m)
			if !seen[r] {
				seen[r] = true
				masks = append(masks, r)
			}
		}
		slices.Sort(masks)
		for _, m := range masks {
			out = append(out, blobTile(m))
		}
	case WangEdge:
		for m := range 16 {
			mask := 0
			for d := range 4 {
				if m&(1<<d) != 0 {
					mask |= sideBits[d]
				}
			}
			out = append(out, blobTile(mask))
		}
		slices.SortFunc(out, func(a, b Tile) int { return a.Mask - b.Mask })
	case WangCorner:
		for m := range 16 {
			t := Tile{Mask: m}
			for k := range 4 {
				t.Corners[k] = m&(1<<k) != 0
			}
			out = append(out, t)
		}
	}
	return out
}

// ReduceBlob clears the diagonal bits of a neighbour mask whose two neighbouring sides are not both set: such a diagonal cannot change how the tile looks.
func ReduceBlob(mask int) int {
	mask &= 0xff
	for k := range 4 {
		if mask&sideBits[k] == 0 || mask&sideBits[(k+1)%4] == 0 {
			mask &^= cornerBits[k]
		}
	}
	return mask
}

func blobTile(mask int) Tile {
	t := Tile{Mask: mask}
	for d := range 4 {
		t.Sides[d] = mask&sideBits[d] != 0
		t.Corners[d] = mask&cornerBits[d] != 0
	}
	return t
}

// Piece names one of the four base pieces of a kit. Each is modelled on a whole cell centred on the origin of its file, with the terrain's edge facing north (-Z): Center is open terrain, Edge has its border along the north side, Outer is the convex corner with borders along north and east, and Inner is open terrain with the concave notch at its north-east corner.
type Piece int

const (
	Center Piece = iota
	Edge
	Outer
	Inner
)

// Borders reports whether the piece's terrain ends at side d (N, E, S, W) of its cell, as the edge piece's does at north and the outer corner's at north and east; across every other side it carries on into the neighbouring cell.
func (p Piece) Borders(d int) bool {
	switch p {
	case Edge:
		return d == N
	case Outer:
		return d == N || d == E
	}
	return false
}

// Pieces lists the base pieces in file-name order.
var Pieces = []Piece{Center, Edge, Outer, Inner}

func (p Piece) String() string {
	return [...]string{"center", "edge", "outer", "inner"}[p]
}

// Placement is one quarter of a tile: the quadrant Quadrant (NE, SE, SW, NW) of the base piece Piece turned Rot quarter turns clockwise seen from above and moved by Offset cells in X and Z. Every tile is drawn from four placements or fewer, each clipped to its quadrant of the tile.
type Placement struct {
	Piece    Piece
	Rot      int
	Offset   [2]float64
	Quadrant int
}

// quadrantPiece picks the piece and turn whose quadrant k looks right when the sides bounding that quadrant, a (side k) and b (side k+1), and the corner between them, c, are or are not the terrain. This is the quarter-tile rule RPG Maker's autotiles use.
func quadrantPiece(k int, a, b, c bool) (Piece, int) {
	switch {
	case !a && !b:
		return Outer, k
	case a && b && c:
		return Center, 0
	case a && b:
		return Inner, k
	case !a:
		return Edge, k
	default:
		return Edge, (k + 1) % 4
	}
}

// Rotate turns the point (x, z) of the kit's ground plane rot quarter turns clockwise seen from above, taking north (-Z) to east (+X).
func Rotate(x, z float64, rot int) (float64, float64) {
	for range ((rot % 4) + 4) % 4 {
		x, z = -z, x
	}
	return x, z
}

// QuadrantSigns returns the signs of X and Z inside quadrant k of a cell.
func QuadrantSigns(k int) (sx, sz float64) {
	sx, sz = 1, 1
	if k == SW || k == NW {
		sx = -1
	}
	if k == NE || k == NW {
		sz = -1
	}
	return sx, sz
}

// cornerOffsets is where, in cells, each corner of a tile lies from its centre.
var cornerOffsets = [4][2]float64{{0.5, -0.5}, {0.5, 0.5}, {-0.5, 0.5}, {-0.5, -0.5}}

// Compose returns the placements that draw tile t of layout l from the base pieces.
//
// A blob or wang-edge tile is terrain at its centre: each quadrant follows from its two sides and the corner between them. A wang-corner tile has terrain at its corners instead, so each quadrant is the inner quadrant of the blob tile centred on that corner, whose neighbours are the tile's other three corners; a corner outside the terrain leaves its quadrant empty.
func Compose(l Layout, t Tile) []Placement {
	var out []Placement
	if l == WangCorner {
		for k := range 4 {
			if !t.Corners[k] {
				continue
			}
			q := (k + 2) % 4
			p, rot := quadrantPiece(q, t.Corners[(k+1)%4], t.Corners[(k+3)%4], t.Corners[(k+2)%4])
			out = append(out, Placement{Piece: p, Rot: rot, Offset: cornerOffsets[k], Quadrant: k})
		}
		return out
	}
	for k := range 4 {
		p, rot := quadrantPiece(k, t.Sides[k], t.Sides[(k+1)%4], t.Corners[k])
		out = append(out, Placement{Piece: p, Rot: rot, Quadrant: k})
	}
	return out
}

// WangID is a tile's Tiled wangid: the colours at top, top-right, right, bottom-right, bottom, bottom-left, left and top-left, 1 for the terrain, 2 for the outside, and 0 where the layout does not match.
func WangID(l Layout, t Tile) [8]int {
	var id [8]int
	color := func(in bool) int {
		if in {
			return 1
		}
		return 2
	}
	for d := range 4 {
		if l != WangCorner {
			id[2*d] = color(t.Sides[d])
		}
		if l != WangEdge {
			id[2*d+1] = color(t.Corners[d])
		}
	}
	return id
}
