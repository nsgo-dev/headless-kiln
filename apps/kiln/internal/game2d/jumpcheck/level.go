// Package jumpcheck is kiln jumpcheck's engine: it reads a 2D platformer level from a Tiled map or an LDtk project, drives NSGo Game's platformer.Controller through it step by step against the level's collision, and reports the exits and pickups the player can and cannot reach, one-way traps and softlocks.
package jumpcheck

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d"
)

// Cell is what one tile of a level is to the player.
type Cell uint8

// Cells.
const (
	// Empty is air.
	Empty Cell = iota
	// Solid blocks movement from every side.
	Solid
	// OneWay is a platform the player lands on from above and jumps up or drops through.
	OneWay
	// Hazard kills the player on touch.
	Hazard
)

// String returns empty, solid, one-way or hazard.
func (c Cell) String() string {
	switch c {
	case Solid:
		return "solid"
	case OneWay:
		return "one-way"
	case Hazard:
		return "hazard"
	}
	return "empty"
}

// Tile is a tile position, columns from the left and rows from the top.
type Tile struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// String returns "x,y".
func (t Tile) String() string { return strconv.Itoa(t.X) + "," + strconv.Itoa(t.Y) }

// Object is an object of the level, such as a spawn point, an exit or a pickup.
type Object struct {
	Name string
	Type string
	// X and Y are the object's anchor in pixels: a point object's point, else the middle of its box.
	X, Y float64
}

// Level is a platformer level: Width by Height tiles of TileWidth by TileHeight pixels, row by row from the top, with Y increasing downward as in NSGo Game's physics.
type Level struct {
	// File is the file the level was read from, empty for one built in code.
	File                  string
	Width, Height         int
	TileWidth, TileHeight float64
	Cells                 []Cell
	Objects               []Object
}

// NewLevel returns an empty level of w by h tiles of tw by th pixels.
func NewLevel(w, h int, tw, th float64) *Level {
	return &Level{Width: w, Height: h, TileWidth: tw, TileHeight: th, Cells: make([]Cell, w*h)}
}

// At is the cell at tile (x, y), Empty outside the level.
func (l *Level) At(x, y int) Cell {
	if x < 0 || y < 0 || x >= l.Width || y >= l.Height {
		return Empty
	}
	return l.Cells[y*l.Width+x]
}

// Set sets the cell at tile (x, y).
func (l *Level) Set(x, y int, c Cell) { l.Cells[y*l.Width+x] = c }

// TileOf is the tile holding pixel (x, y).
func (l *Level) TileOf(x, y float64) Tile {
	return Tile{X: int(math.Floor(x / l.TileWidth)), Y: int(math.Floor(y / l.TileHeight))}
}

// Count counts the cells of kind c.
func (l *Level) Count(c Cell) int {
	n := 0
	for _, v := range l.Cells {
		if v == c {
			n++
		}
	}
	return n
}

// Selectors name what makes a tile solid, one-way or a hazard. A name matches a tile or IntGrid layer's name (every cell it fills), an LDtk IntGrid value as layer=value, a tile's Tiled class or LDtk enum tag, a tile's boolean property that is true, and an object's name, type or object layer, whose box covers the cells whose middles it holds. Matching ignores case. A nil list takes the default; a hazard wins over solid, and solid over one-way.
type Selectors struct {
	Solid, OneWay, Hazard []string
}

// Default selectors. Without -solid and -oneway, the flags NSGo Game's map loaders give tiles count too: a Tiled tile's solid or oneWay property, and an LDtk IntGrid layer named solid, wall, ground or collision (one-way for oneway or platform), or else value 1 solid and 2 one-way.
var (
	DefaultSolid  = []string{"solid"}
	DefaultOneWay = []string{"oneway", "one-way", "one_way", "platform"}
	DefaultHazard = []string{"hazard", "hazards", "spike", "spikes", "kill"}
)

// Load reads a Tiled map (.tmx, .tmj) or an LDtk project's level (.ldtk, level empty for the first), such as kiln tilemap writes, and sorts its cells with sel.
func Load(file, level string, sel Selectors) (*Level, error) {
	src, err := tilemap3d.Load(file, level)
	if err != nil {
		return nil, err
	}
	m := src.Map
	if m.TileWidth <= 0 || m.TileHeight <= 0 {
		return nil, fmt.Errorf("%s: tiles of %gx%g pixels: want a positive size", file, m.TileWidth, m.TileHeight)
	}
	lv := NewLevel(m.Width, m.Height, float64(m.TileWidth), float64(m.TileHeight))
	lv.File = file
	solidSel, oneWaySel, hazardSel := orDefault(sel.Solid, DefaultSolid), orDefault(sel.OneWay, DefaultOneWay), orDefault(sel.Hazard, DefaultHazard)
	solid := make([]bool, len(lv.Cells))
	oneWay := make([]bool, len(lv.Cells))
	hazard := make([]bool, len(lv.Cells))
	names := make([]string, 0, 8)
	for y := range lv.Height {
		for x := range lv.Width {
			i := y*lv.Width + x
			f := m.FlagsAt(x, y)
			solid[i] = sel.Solid == nil && f&gametilemap.TileSolid != 0
			oneWay[i] = sel.OneWay == nil && f&gametilemap.TileOneWay != 0
			for _, l := range src.Layers {
				var gid uint32
				if l.GIDs != nil {
					gid = l.GIDs[i] & gametilemap.TileIDMask
				}
				v := 0
				if l.IntGrid != nil {
					v = l.IntGrid[i]
				}
				if gid == 0 && v == 0 {
					continue
				}
				names = append(names[:0], l.Name)
				if v != 0 {
					names = append(names, l.Name+"="+strconv.Itoa(v))
				}
				if gid != 0 {
					names = append(names, src.Classes(gid)...)
					for name, p := range m.TileProperties(gid) {
						if b, ok := p.Value.(bool); ok && b {
							names = append(names, name)
						}
					}
				}
				solid[i] = solid[i] || matches(solidSel, names)
				oneWay[i] = oneWay[i] || matches(oneWaySel, names)
				hazard[i] = hazard[i] || matches(hazardSel, names)
			}
		}
	}
	for _, ol := range m.Objects {
		for _, o := range ol.Objects {
			names = append(names[:0], o.Name, o.Type, ol.Name)
			s, w, h := matches(solidSel, names), matches(oneWaySel, names), matches(hazardSel, names)
			if s || w || h {
				lv.cover(o, float64(ol.OffsetX), float64(ol.OffsetY), func(i int) {
					solid[i] = solid[i] || s
					oneWay[i] = oneWay[i] || w
					hazard[i] = hazard[i] || h
				})
			}
			ax, ay := anchor(o)
			lv.Objects = append(lv.Objects, Object{Name: o.Name, Type: o.Type, X: ax + float64(ol.OffsetX), Y: ay + float64(ol.OffsetY)})
		}
	}
	for i := range lv.Cells {
		switch {
		case hazard[i]:
			lv.Cells[i] = Hazard
		case solid[i]:
			lv.Cells[i] = Solid
		case oneWay[i]:
			lv.Cells[i] = OneWay
		}
	}
	return lv, nil
}

func orDefault(sel, def []string) []string {
	if sel == nil {
		return def
	}
	return sel
}

// matches reports whether any of names is one of sel, ignoring case.
func matches(sel, names []string) bool {
	for _, n := range names {
		if n == "" {
			continue
		}
		if slices.ContainsFunc(sel, func(s string) bool { return strings.EqualFold(s, n) }) {
			return true
		}
	}
	return false
}

// anchor is o's point, or the middle of its box: a tile object's box stands on its (X, Y), as Tiled places it, and a polygon's middle is its points' mean.
func anchor(o gametilemap.Object) (float64, float64) {
	x, y, w, h := float64(o.X), float64(o.Y), float64(o.Width), float64(o.Height)
	switch o.Shape {
	case gametilemap.ObjectPoint:
		return x, y
	case gametilemap.ObjectTile:
		return x + w/2, y - h/2
	case gametilemap.ObjectPolygon, gametilemap.ObjectPolyline:
		pts := o.WorldPoints()
		if len(pts) == 0 {
			return x, y
		}
		var sx, sy float64
		for _, p := range pts {
			sx += float64(p.X)
			sy += float64(p.Y)
		}
		return sx / float64(len(pts)), sy / float64(len(pts))
	}
	return x + w/2, y + h/2
}

// cover calls f with the index of every cell whose middle lies inside object o, moved by its layer's offset (dx, dy).
func (l *Level) cover(o gametilemap.Object, dx, dy float64, f func(int)) {
	var poly [][2]float64
	switch o.Shape {
	case gametilemap.ObjectPoint, gametilemap.ObjectPolyline, gametilemap.ObjectText:
		return
	case gametilemap.ObjectPolygon:
		for _, p := range o.WorldPoints() {
			poly = append(poly, [2]float64{float64(p.X) + dx, float64(p.Y) + dy})
		}
	default:
		x, y, w, h := float64(o.X)+dx, float64(o.Y)+dy, float64(o.Width), float64(o.Height)
		if o.Shape == gametilemap.ObjectTile {
			y -= h
		}
		if w <= 0 || h <= 0 {
			return
		}
		rot := float64(o.Rotation) * math.Pi / 180
		sin, cos := math.Sincos(rot)
		ox, oy := float64(o.X)+dx, float64(o.Y)+dy
		for _, c := range [][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}} {
			lx, ly := c[0]-ox, c[1]-oy
			poly = append(poly, [2]float64{ox + lx*cos - ly*sin, oy + lx*sin + ly*cos})
		}
	}
	if len(poly) < 3 {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range poly {
		minX, maxX = min(minX, p[0]), max(maxX, p[0])
		minY, maxY = min(minY, p[1]), max(maxY, p[1])
	}
	c0, c1 := max(0, int(math.Floor(minX/l.TileWidth))), min(l.Width-1, int(math.Floor(maxX/l.TileWidth)))
	r0, r1 := max(0, int(math.Floor(minY/l.TileHeight))), min(l.Height-1, int(math.Floor(maxY/l.TileHeight)))
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			if inPolygon(poly, (float64(c)+0.5)*l.TileWidth, (float64(r)+0.5)*l.TileHeight) {
				f(r*l.Width + c)
			}
		}
	}
}

// inPolygon reports whether (x, y) lies inside poly, by the even-odd rule.
func inPolygon(poly [][2]float64, x, y float64) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}
