package tilemap

import (
	"encoding/xml"
	"strconv"
	"strings"
)

// Tiled's GID flip flags (https://doc.mapeditor.org/en/stable/reference/global-tile-ids/).
const (
	TiledFlipH uint32 = 0x80000000
	TiledFlipV uint32 = 0x40000000
	TiledFlipD uint32 = 0x20000000
)

// GID is the cell's Tiled global tile ID in a map whose tileset starts at GID 1: 0 for an empty cell, else the local ID plus 1 with Tiled's flip flags set.
func (c Cell) GID() uint32 {
	if c.Empty() {
		return 0
	}
	g := uint32(c.Tile) + 1
	if c.FlipH {
		g |= TiledFlipH
	}
	if c.FlipV {
		g |= TiledFlipV
	}
	if c.FlipD {
		g |= TiledFlipD
	}
	return g
}

type tmxMap struct {
	XMLName      xml.Name      `xml:"map"`
	Version      string        `xml:"version,attr"`
	Orientation  string        `xml:"orientation,attr"`
	RenderOrder  string        `xml:"renderorder,attr"`
	Width        int           `xml:"width,attr"`
	Height       int           `xml:"height,attr"`
	TileWidth    int           `xml:"tilewidth,attr"`
	TileHeight   int           `xml:"tileheight,attr"`
	HexSide      int           `xml:"hexsidelength,attr,omitempty"`
	StaggerAxis  string        `xml:"staggeraxis,attr,omitempty"`
	StaggerIndex string        `xml:"staggerindex,attr,omitempty"`
	Infinite     int           `xml:"infinite,attr"`
	NextLayerID  int           `xml:"nextlayerid,attr"`
	NextObjectID int           `xml:"nextobjectid,attr"`
	Tileset      tmxTileset    `xml:"tileset"`
	Layers       []tmxLayer    `xml:"layer"`
	Groups       []tmxObjGroup `xml:"objectgroup"`
}

type tmxTileset struct {
	FirstGID   int       `xml:"firstgid,attr"`
	Source     string    `xml:"source,attr,omitempty"`
	Name       string    `xml:"name,attr,omitempty"`
	TileWidth  int       `xml:"tilewidth,attr,omitempty"`
	TileHeight int       `xml:"tileheight,attr,omitempty"`
	TileCount  int       `xml:"tilecount,attr,omitempty"`
	Columns    int       `xml:"columns,attr,omitempty"`
	Grid       *tmxGrid  `xml:"grid"`
	Image      *tmxImage `xml:"image"`
}

type tmxGrid struct {
	Orientation string `xml:"orientation,attr"`
	Width       int    `xml:"width,attr"`
	Height      int    `xml:"height,attr"`
}

type tmxImage struct {
	Source string `xml:"source,attr"`
	Width  int    `xml:"width,attr"`
	Height int    `xml:"height,attr"`
}

type tmxLayer struct {
	ID     int     `xml:"id,attr"`
	Name   string  `xml:"name,attr"`
	Width  int     `xml:"width,attr"`
	Height int     `xml:"height,attr"`
	Data   tmxData `xml:"data"`
	gids   []uint32
}

type tmxData struct {
	Encoding string `xml:"encoding,attr"`
	CSV      string `xml:",innerxml"`
}

type tmxObjGroup struct {
	ID      int         `xml:"id,attr"`
	Name    string      `xml:"name,attr"`
	Objects []tmxObject `xml:"object"`
}

type tmxObject struct {
	ID      int         `xml:"id,attr"`
	Name    string      `xml:"name,attr,omitempty"`
	Type    string      `xml:"type,attr,omitempty"`
	X       float64     `xml:"x,attr"`
	Y       float64     `xml:"y,attr"`
	Width   float64     `xml:"width,attr,omitempty"`
	Height  float64     `xml:"height,attr,omitempty"`
	Point   *struct{}   `xml:"point"`
	Polygon *tmxPolygon `xml:"polygon"`
}

type tmxPolygon struct {
	Points string `xml:"points,attr"`
	pts    [][2]float64
}

// TiledHexSide is the length of a hexagonal map's straight sides along its stagger axis as Tiled's hexsidelength gives it, half the cell, which makes the regular-looking hexagons Godot lays out; 0 for other maps.
func (m *Map) TiledHexSide() int {
	switch {
	case m.Grid.Orientation != Hexagonal:
		return 0
	case m.Grid.StaggerAxis == AxisX:
		return m.Tileset.TileWidth / 2
	}
	return m.Tileset.FloorHeight / 2
}

// TMX writes the map as a Tiled map of its orientation: one CSV tile layer per tile layer, a "collision" object group of the collision shapes (type "solid"; rectangles on an orthogonal or isometric map, polygons on others), with occluders an "occluders" group of each walls tile's occluder as a polygon (type "occluder") and, with the decor layer, a "decor" group of the markers as points typed by kind and named by their name, else their kind. tilesetRef names an external .tsx by path from the map; empty embeds the tileset, its sheet named by imageRef, the path from the map.
func (m *Map) TMX(tilesetRef, imageRef string) ([]byte, error) {
	return encodeTMX(m.tiledDoc(tilesetRef, imageRef))
}

// encodeTMX writes doc in Tiled's XML map format.
func encodeTMX(doc tmxMap) ([]byte, error) {
	out, err := xml.MarshalIndent(doc, "", " ")
	if err != nil {
		return nil, err
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}

// tiledDoc is the Tiled map TMX and TMJ both write, in TMX's terms.
func (m *Map) tiledDoc(tilesetRef, imageRef string) tmxMap {
	ts := m.Tileset
	doc := tmxMap{
		Version: "1.10", Orientation: string(m.Grid.Orientation), RenderOrder: "right-down",
		Width: m.Width, Height: m.Height, TileWidth: ts.TileWidth, TileHeight: ts.FloorHeight,
		HexSide: m.TiledHexSide(),
	}
	if m.Grid.Staggers() {
		doc.StaggerAxis, doc.StaggerIndex = m.Grid.StaggerAxis, m.Grid.StaggerIndex
	}
	doc.Tileset = tmxTileset{FirstGID: 1, Source: tilesetRef}
	if tilesetRef == "" {
		doc.Tileset = tmxTileset{
			FirstGID: 1, Name: ts.Name, TileWidth: ts.TileWidth, TileHeight: ts.TileHeight,
			TileCount: ts.TileCount, Columns: ts.Columns,
			Image: &tmxImage{Source: imageRef, Width: ts.ImageWidth, Height: ts.ImageHeight},
		}
		if ts.Shape == Iso {
			doc.Tileset.Grid = &tmxGrid{Orientation: "isometric", Width: ts.TileWidth, Height: ts.FloorHeight}
		}
	}
	id, obj := 1, 1
	for _, l := range m.Layers {
		var b strings.Builder
		gids := make([]uint32, len(l.Cells))
		for y := range m.Height {
			b.WriteByte('\n')
			for x := range m.Width {
				gids[y*m.Width+x] = l.Cells[y*m.Width+x].GID()
				b.WriteString(strconv.FormatUint(uint64(gids[y*m.Width+x]), 10))
				if x < m.Width-1 || y < m.Height-1 {
					b.WriteByte(',')
				}
			}
		}
		b.WriteByte('\n')
		doc.Layers = append(doc.Layers, tmxLayer{ID: id, Name: l.Name, Width: m.Width, Height: m.Height, Data: tmxData{Encoding: "csv", CSV: b.String()}, gids: gids})
		id++
	}
	col := tmxObjGroup{ID: id, Name: "collision"}
	id++
	for _, r := range m.Collision {
		o := m.tiledShape(m.CollisionPolygon(r), m.Grid.Orientation == Orthogonal || m.Grid.Orientation == Isometric)
		o.ID, o.Type = obj, "solid"
		col.Objects = append(col.Objects, o)
		obj++
	}
	doc.Groups = append(doc.Groups, col)
	if m.Occluders != nil {
		occ := tmxObjGroup{ID: id, Name: "occluders"}
		id++
		for _, p := range m.OccluderPolygons() {
			o := m.tiledShape(p, false)
			o.ID, o.Type = obj, "occluder"
			occ.Objects = append(occ.Objects, o)
			obj++
		}
		doc.Groups = append(doc.Groups, occ)
	}
	if m.Decor {
		dec := tmxObjGroup{ID: id, Name: Decor}
		id++
		for _, mk := range m.Markers {
			p := m.tiledPoint([2]float64{mk.X, mk.Y})
			name := mk.Kind
			if mk.Name != "" {
				name = mk.Name
			}
			dec.Objects = append(dec.Objects, tmxObject{ID: obj, Name: name, Type: mk.Kind, X: p[0], Y: p[1], Point: &struct{}{}})
			obj++
		}
		doc.Groups = append(doc.Groups, dec)
	}
	doc.NextLayerID, doc.NextObjectID = id, obj
	return doc
}

// tiledShape is polygon pts, in pixels of the map's frame, as a Tiled object: with rect, a rectangle from its first corner to its third, which in Tiled's unprojected space an isometric map's lattice parallelogram is; otherwise a polygon placed at its first point.
func (m *Map) tiledShape(pts [][2]float64, rect bool) tmxObject {
	p0 := m.tiledPoint(pts[0])
	if rect {
		p2 := m.tiledPoint(pts[2])
		return tmxObject{X: p0[0], Y: p0[1], Width: p2[0] - p0[0], Height: p2[1] - p0[1]}
	}
	parts := make([]string, len(pts))
	rel := make([][2]float64, len(pts))
	for i, p := range pts {
		q := m.tiledPoint(p)
		rel[i] = [2]float64{q[0] - p0[0], q[1] - p0[1]}
		parts[i] = strconv.FormatFloat(rel[i][0], 'f', -1, 64) + "," + strconv.FormatFloat(rel[i][1], 'f', -1, 64)
	}
	return tmxObject{X: p0[0], Y: p0[1], Polygon: &tmxPolygon{Points: strings.Join(parts, " "), pts: rel}}
}
