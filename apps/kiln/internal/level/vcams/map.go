package vcams

import (
	"math"
	"slices"
	"strings"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawnwaves"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d"
)

// Map is a 2D level read from a Tiled map or an LDtk project: its tiles, sorted as kiln spawnwaves sorts them, its zone objects, and Pixel, its bounds in world pixels.
type Map struct {
	*spawnwaves.Map
	Areas []Area
	Pixel Rect
}

// LoadMap reads a Tiled map (.tmx, .tmj) or an LDtk project's level, the tiles that are not solid being walkable unless sel names the walkable ones, and takes as zones the rectangle objects whose name, type or layer is one of groups.
func LoadMap(file, level string, sel spawnwaves.Selectors, groups []string) (*Map, error) {
	m, err := spawnwaves.Load(file, level, sel)
	if err != nil {
		return nil, err
	}
	src, err := tilemap3d.Load(file, level)
	if err != nil {
		return nil, err
	}
	out := &Map{Map: m, Pixel: Rect{Min: [2]float64{m.OriginX, m.OriginY}, Max: [2]float64{m.OriginX + float64(m.Width)*m.TileWidth, m.OriginY + float64(m.Height)*m.TileHeight}}}
	for _, ol := range src.Map.Objects {
		for _, o := range ol.Objects {
			if !matchesAny(groups, o.Name, o.Type, ol.Name) {
				continue
			}
			r, ok := objectRect(o)
			if !ok {
				continue
			}
			dx, dy := m.OriginX+float64(ol.OffsetX), m.OriginY+float64(ol.OffsetY)
			r = Rect{Min: [2]float64{r.Min[0] + dx, r.Min[1] + dy}, Max: [2]float64{r.Max[0] + dx, r.Max[1] + dy}}
			name := o.Name
			if name == "" {
				name = strings.ToLower(o.Type)
			}
			if name == "" {
				name = "zone"
			}
			out.Areas = append(out.Areas, Area{Name: name, Rect: r})
		}
	}
	return out, nil
}

// objectRect is a Tiled or LDtk object's box in pixels from the map's top-left corner: a rectangle or ellipse from its top-left corner, a tile object up from its bottom-left, a polygon its points' bounds. Points and text have none.
func objectRect(o gametilemap.Object) (Rect, bool) {
	x, y, w, h := float64(o.X), float64(o.Y), float64(o.Width), float64(o.Height)
	switch o.Shape {
	case gametilemap.ObjectPoint, gametilemap.ObjectText:
		return Rect{}, false
	case gametilemap.ObjectTile:
		y -= h
	case gametilemap.ObjectPolygon, gametilemap.ObjectPolyline:
		pts := o.WorldPoints()
		if len(pts) < 3 {
			return Rect{}, false
		}
		r := emptyRect()
		for _, p := range pts {
			q := [2]float64{float64(p.X), float64(p.Y)}
			r = r.union(Rect{Min: q, Max: q})
		}
		return r, !r.empty()
	}
	if !(w > 0 && h > 0) || math.IsNaN(x+y) {
		return Rect{}, false
	}
	return Rect{Min: [2]float64{x, y}, Max: [2]float64{x + w, y + h}}, true
}

// matchesAny reports whether one of names is in sel, ignoring case.
func matchesAny(sel []string, names ...string) bool {
	for _, n := range names {
		if n != "" && slices.ContainsFunc(sel, func(s string) bool { return strings.EqualFold(s, n) }) {
			return true
		}
	}
	return false
}
