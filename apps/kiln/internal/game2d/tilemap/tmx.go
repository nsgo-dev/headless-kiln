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
	Image      *tmxImage `xml:"image"`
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
	ID     int       `xml:"id,attr"`
	Name   string    `xml:"name,attr,omitempty"`
	Type   string    `xml:"type,attr,omitempty"`
	X      float64   `xml:"x,attr"`
	Y      float64   `xml:"y,attr"`
	Width  float64   `xml:"width,attr,omitempty"`
	Height float64   `xml:"height,attr,omitempty"`
	Point  *struct{} `xml:"point"`
}

// TMX writes the map as a Tiled map: one CSV tile layer per tile layer, a "collision" object group of the collision rectangles (type "solid") and, with the decor layer, a "decor" group of the markers as points typed by kind. tilesetRef names an external .tsx by path from the map; empty embeds the tileset, its sheet named by imageRef, the path from the map.
func (m *Map) TMX(tilesetRef, imageRef string) ([]byte, error) {
	ts := m.Tileset
	doc := tmxMap{
		Version: "1.10", Orientation: "orthogonal", RenderOrder: "right-down",
		Width: m.Width, Height: m.Height, TileWidth: ts.TileWidth, TileHeight: ts.TileHeight,
	}
	doc.Tileset = tmxTileset{FirstGID: 1, Source: tilesetRef}
	if tilesetRef == "" {
		doc.Tileset = tmxTileset{
			FirstGID: 1, Name: ts.Name, TileWidth: ts.TileWidth, TileHeight: ts.TileHeight,
			TileCount: ts.TileCount, Columns: ts.Columns,
			Image: &tmxImage{Source: imageRef, Width: ts.ImageWidth, Height: ts.ImageHeight},
		}
	}
	id, obj := 1, 1
	for _, l := range m.Layers {
		var b strings.Builder
		for y := range m.Height {
			b.WriteByte('\n')
			for x := range m.Width {
				b.WriteString(strconv.FormatUint(uint64(l.Cells[y*m.Width+x].GID()), 10))
				if x < m.Width-1 || y < m.Height-1 {
					b.WriteByte(',')
				}
			}
		}
		b.WriteByte('\n')
		doc.Layers = append(doc.Layers, tmxLayer{ID: id, Name: l.Name, Width: m.Width, Height: m.Height, Data: tmxData{Encoding: "csv", CSV: b.String()}})
		id++
	}
	col := tmxObjGroup{ID: id, Name: "collision"}
	id++
	for _, r := range m.Collision {
		x, y, w, h := m.rectPixels(r)
		col.Objects = append(col.Objects, tmxObject{ID: obj, Type: "solid", X: x, Y: y, Width: w, Height: h})
		obj++
	}
	doc.Groups = append(doc.Groups, col)
	if m.Decor {
		dec := tmxObjGroup{ID: id, Name: Decor}
		id++
		for _, mk := range m.Markers {
			dec.Objects = append(dec.Objects, tmxObject{ID: obj, Name: mk.Kind, Type: mk.Kind, X: mk.X, Y: mk.Y, Point: &struct{}{}})
			obj++
		}
		doc.Groups = append(doc.Groups, dec)
	}
	doc.NextLayerID, doc.NextObjectID = id, obj
	out, err := xml.MarshalIndent(doc, "", " ")
	if err != nil {
		return nil, err
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}
