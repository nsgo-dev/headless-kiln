package tileset

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// Names of what NSGoTileset declares: the physics layer the tiles' collision shapes are on, the navigation layer of a top-down set's walkable tiles, and the custom data layer naming the surface every tile is made of.
const (
	NSGoPhysicsLayer    = "collision"
	NSGoNavigationLayer = "walk"
	NSGoSurfaceData     = "surface"
)

// NSGoSpec describes the tileset NSGoTileset writes: a sheet of TileWidth by TileHeight tiles, Columns across, whose Masks[id] is tile id's neighbourhood key in Layout (Tile.Mask), or -1 when the tile takes no part in autotiling.
type NSGoSpec struct {
	// Name is the terrain, and the surface every tile is made of.
	Name   string
	Layout Layout
	// Image is the sheet's slash-separated path from the project root.
	Image                          string
	TileWidth, TileHeight, Columns int
	Masks                          []int
	// Shapes[id] are tile id's collision polygons in pixels from its top left (TraceShapes).
	Shapes [][][][2]float64
	// TopDown gives every tile a navigation polygon, the largest of its shapes, as the walkable ground of a top-down set.
	TopDown bool
	// OneWay makes the ledge tiles one-way platforms (OneWayLedge).
	OneWay bool
	// Names[id], when not empty, names tile id, and Weights[id], when set, is its relative weight among the tiles a random or variant brush paints.
	Names   []string
	Weights map[int]float64
	// Animations[id] are the tile IDs tile id shows in turn as Tilemap.Update advances, its own first, each for FrameDuration.
	Animations    map[int][]int
	FrameDuration time.Duration
}

// TraceShapes traces the collision polygons of the count tiles of img, tileW by tileH pixels, columns to a row, as kiln spritephysics traces a sprite by default: the outline of every opaque island, its holes filled, in pixels from the tile's top left. A transparent tile has none.
func TraceShapes(img image.Image, tileW, tileH, columns, count int) ([][][][2]float64, error) {
	frames := make([]spritephysics.Frame, count)
	for id := range count {
		col, row := id%columns, id/columns
		frames[id] = spritephysics.Frame{Name: strconv.Itoa(id), Rect: image.Rect(col*tileW, row*tileH, (col+1)*tileW, (row+1)*tileH), SourceW: tileW, SourceH: tileH}
	}
	sheet, err := spritephysics.Trace(img, "", frames, spritephysics.DefaultOptions())
	if err != nil {
		return nil, fmt.Errorf("tileset: collision shapes: %w", err)
	}
	out := make([][][][2]float64, count)
	for id, f := range sheet.Frames {
		for _, p := range f.Polygons {
			if q := snapBorder(p.Outer, float64(tileW), float64(tileH)); len(q) >= 3 {
				out[id] = append(out[id], q)
			}
		}
	}
	return out, nil
}

// snapBorder moves the points of p within half a pixel of the tile's border onto it and drops the points that then repeat or lie on a line. Marching squares over pixel centres cuts every corner by half a pixel, so without it a tile opaque to its border would not fill its cell, and NSGo Game's tileshape would not merge it with its neighbours into one solid.
func snapBorder(p [][2]float64, w, h float64) [][2]float64 {
	snap := func(v, hi float64) float64 {
		switch {
		case math.Abs(v) <= 0.5:
			return 0
		case math.Abs(v-hi) <= 0.5:
			return hi
		}
		return v
	}
	var q [][2]float64
	for _, v := range p {
		v = [2]float64{snap(v[0], w), snap(v[1], h)}
		if len(q) == 0 || q[len(q)-1] != v {
			q = append(q, v)
		}
	}
	for len(q) > 1 && q[0] == q[len(q)-1] {
		q = q[:len(q)-1]
	}
	for changed := true; changed && len(q) >= 3; {
		changed = false
		for i := range q {
			a, b, c := q[(i+len(q)-1)%len(q)], q[i], q[(i+1)%len(q)]
			if (b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]) == 0 {
				q = append(q[:i], q[i+1:]...)
				changed = true
				break
			}
		}
	}
	return q
}

// OneWayLedge reports whether a tile of layout l with the given mask is a ledge one tile thick, its terrain on neither the north nor the south side, as the floating platforms of a side-view game are: such a tile is a one-way platform under -one-way. A wang-corner tile matches corners, not sides, so it never is one.
func OneWayLedge(l Layout, mask int) bool {
	return (l == Blob || l == WangEdge) && mask >= 0 && mask&(BitN|BitS) == 0
}

// nsgoNeighbors maps kiln's blob mask bits to NSGo Game's terrain neighbour bits.
var nsgoNeighbors = [8]uint8{gametilemap.MaskNorth, gametilemap.MaskNorthEast, gametilemap.MaskEast, gametilemap.MaskSouthEast, gametilemap.MaskSouth, gametilemap.MaskSouthWest, gametilemap.MaskWest, gametilemap.MaskNorthWest}

// NSGoMode is the NSGo Game terrain mode that autotiles layout l as kiln does, blob or cardinal, or "" for a layout kiln does not write as an NSGo Game terrain, such as a wang-corner set. NSGo Game has a corner mode now ("corner", version 2 tilesets, pkg/tilemap/tileset_doc.go:212) and can carry terrain past the map's edge (AutotileEdge, pkg/tilemap/autotile.go:29); writing them is pending because kiln's tileset writer still writes version 1 terrains (https://github.com/nsgo-dev/nsgo-game/issues/4177).
func NSGoMode(l Layout) string {
	switch l {
	case Blob:
		return "blob"
	case WangEdge:
		return "cardinal"
	}
	return ""
}

// NSGoNeighbors names the neighbours of a blob or wang-edge mask as an NSGo Game terrain tile lists them.
func NSGoNeighbors(mask int) []string {
	var m uint8
	for k, bit := range nsgoNeighbors {
		if mask&(1<<k) != 0 {
			m |= bit
		}
	}
	return gametilemap.TerrainMaskNeighbors(m)
}

// NSGoTileset builds a version 2 NSGo Game tileset of the sheet: a physics layer with every tile's collision polygons, ledges one-way with OneWay, the same shapes as the tile's default collision shapes, which NSGo Game's occluder2d of shape tilemap reads, a terrain whose tiles ApplyAutotile places as kiln's autotiler does, navigation polygons for a top-down set, the surface custom data, and the tiles' names, weights and animations.
func NSGoTileset(s NSGoSpec) (*gametilemap.TilesetDoc, error) {
	doc := &gametilemap.TilesetDoc{
		Version: gametilemap.TilesetCurrentVersion, Name: s.Name,
		TileWidth: s.TileWidth, TileHeight: s.TileHeight,
		Image: s.Image, Columns: s.Columns, TileCount: len(s.Masks),
		PhysicsLayers: []gametilemap.TilesetPhysicsLayerDoc{{Name: NSGoPhysicsLayer}},
	}
	if s.TopDown {
		doc.NavigationLayers = []gametilemap.TilesetNavigationLayerDoc{{Name: NSGoNavigationLayer}}
	}
	if s.Name != "" {
		var def any = s.Name
		doc.CustomData = []gametilemap.CustomDataLayerDoc{{Name: NSGoSurfaceData, Type: "string", Default: &def}}
	}
	mode := NSGoMode(s.Layout)
	if mode != "" && s.Name != "" {
		doc.Terrains = []gametilemap.TerrainDoc{{Name: s.Name, Mode: mode}}
	}
	// NSGo Game refuses two tiles of a terrain listing the same neighbours (pkg/tilemap/tileset_doc.go:1076 in NSGo Game v0.7.0), and a terrain maps each neighbour mask to one tile (AutotileSet.Tiles, pkg/tilemap/autotile.go:30), so a mask drawn twice joins the terrain once, by its first tile, and variants (mask -1) stay out of it: they carry weights for a random brush instead.
	seen := map[int]bool{}
	for id, mask := range s.Masks {
		t := gametilemap.TileDoc{ID: id}
		var shapes []gametilemap.TileShapeDoc
		var nav [][]float32
		best := 0.0
		if id < len(s.Shapes) {
			for _, p := range s.Shapes[id] {
				pts := make([][]float32, len(p))
				for k, v := range p {
					pts[k] = []float32{float32(v[0]), float32(v[1])}
				}
				shapes = append(shapes, gametilemap.TileShapeDoc{Kind: "polygon", Points: pts})
				if a := math.Abs(area(p)); a > best {
					best, nav = a, pts
				}
			}
		}
		oneWay := s.OneWay && OneWayLedge(s.Layout, mask)
		if len(shapes) > 0 {
			t.Shapes = shapes
			t.OneWay = oneWay
			t.Physics = map[string]gametilemap.TilePhysicsDoc{NSGoPhysicsLayer: {Shapes: shapes, OneWay: oneWay}}
			if s.TopDown {
				// A tile gets one navigation polygon in the single navigation layer kiln writes, so a tile of several islands walks on its largest. NSGo Game declares several navigation layers per version 2 tileset now (TilesetDoc.NavigationLayers, pkg/tilemap/tileset_doc.go:92); writing them is pending with the version 2 tileset migration (https://github.com/nsgo-dev/nsgo-game/issues/4177).
				t.Navigation = map[string]gametilemap.TileNavigationDoc{NSGoNavigationLayer: {Polygon: nav}}
			}
		}
		if len(doc.Terrains) > 0 && mask >= 0 && !seen[mask] {
			seen[mask] = true
			t.Terrain, t.Neighbors = s.Name, NSGoNeighbors(mask)
		}
		if id < len(s.Names) {
			t.Name = s.Names[id]
		}
		if w, ok := s.Weights[id]; ok {
			t.Weight = &w
		}
		for _, f := range s.Animations[id] {
			t.Animation = append(t.Animation, gametilemap.TileFrameDoc{Tile: f, Duration: s.FrameDuration})
		}
		if len(t.Shapes) > 0 || t.Terrain != "" || t.Name != "" || t.Weight != nil || len(t.Animation) > 0 {
			doc.Tiles = append(doc.Tiles, t)
		}
	}
	if err := gametilemap.ValidateTileset(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// SheetMasks is every tile's mask, in sheet order.
func (s Sheet) SheetMasks() []int {
	out := make([]int, len(s.Tiles))
	for i, t := range s.Tiles {
		out[i] = t.Mask
		if t.Empty(s.Layout) {
			out[i] = -1
		}
	}
	return out
}

// area is the signed area of a closed polygon.
func area(p [][2]float64) float64 {
	a := 0.0
	for i, v := range p {
		w := p[(i+1)%len(p)]
		a += v[0]*w[1] - w[0]*v[1]
	}
	return a / 2
}

// oneWayTiles lists the sheet's ledge tiles when s.OneWay is set.
func (s Sheet) oneWayTiles() []bool {
	out := make([]bool, len(s.Tiles))
	if s.OneWay {
		for i, t := range s.Tiles {
			out[i] = !t.Empty(s.Layout) && OneWayLedge(s.Layout, t.Mask)
		}
	}
	return out
}
