package tilemap

import "encoding/json"

// Tiled's JSON map format (https://doc.mapeditor.org/en/stable/reference/json-map-format/), holding what the TMX writer writes.
type tmjMap struct {
	Type             string       `json:"type"`
	Version          string       `json:"version"`
	Orientation      string       `json:"orientation"`
	RenderOrder      string       `json:"renderorder"`
	Width            int          `json:"width"`
	Height           int          `json:"height"`
	TileWidth        int          `json:"tilewidth"`
	TileHeight       int          `json:"tileheight"`
	HexSide          int          `json:"hexsidelength,omitempty"`
	StaggerAxis      string       `json:"staggeraxis,omitempty"`
	StaggerIndex     string       `json:"staggerindex,omitempty"`
	Infinite         bool         `json:"infinite"`
	CompressionLevel int          `json:"compressionlevel"`
	NextLayerID      int          `json:"nextlayerid"`
	NextObjectID     int          `json:"nextobjectid"`
	Tilesets         []tmjTileset `json:"tilesets"`
	Layers           []tmjLayer   `json:"layers"`
}

type tmjTileset struct {
	FirstGID    int      `json:"firstgid"`
	Source      string   `json:"source,omitempty"`
	Name        string   `json:"name,omitempty"`
	TileWidth   int      `json:"tilewidth,omitempty"`
	TileHeight  int      `json:"tileheight,omitempty"`
	TileCount   int      `json:"tilecount,omitempty"`
	Columns     int      `json:"columns,omitempty"`
	Image       string   `json:"image,omitempty"`
	ImageWidth  int      `json:"imagewidth,omitempty"`
	ImageHeight int      `json:"imageheight,omitempty"`
	Grid        *tmjGrid `json:"grid,omitempty"`
}

type tmjGrid struct {
	Orientation string `json:"orientation"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

type tmjLayer struct {
	ID        int         `json:"id"`
	Name      string      `json:"name"`
	Type      string      `json:"type"`
	Width     int         `json:"width,omitempty"`
	Height    int         `json:"height,omitempty"`
	Data      []uint32    `json:"data,omitzero"`
	DrawOrder string      `json:"draworder,omitempty"`
	Objects   []tmjObject `json:"objects,omitzero"`
	Opacity   float64     `json:"opacity"`
	Visible   bool        `json:"visible"`
	X         int         `json:"x"`
	Y         int         `json:"y"`
}

type tmjObject struct {
	ID       int        `json:"id"`
	Name     string     `json:"name"`
	Type     string     `json:"type"`
	X        float64    `json:"x"`
	Y        float64    `json:"y"`
	Width    float64    `json:"width"`
	Height   float64    `json:"height"`
	Rotation float64    `json:"rotation"`
	Visible  bool       `json:"visible"`
	Point    bool       `json:"point,omitempty"`
	Polygon  []tmjPoint `json:"polygon,omitzero"`
}

type tmjPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// TMJ writes the map as TMX does in Tiled's JSON map format (.tmj): the same header, tileset, tile layers, with each layer's GIDs as an array, and object groups.
func (m *Map) TMJ(tilesetRef, imageRef string) ([]byte, error) {
	return encodeTMJ(m.tiledDoc(tilesetRef, imageRef))
}

// encodeTMJ writes d, the map in TMX's terms, in Tiled's JSON map format.
func encodeTMJ(d tmxMap) ([]byte, error) {
	doc := tmjMap{
		Type: "map", Version: d.Version, Orientation: d.Orientation, RenderOrder: d.RenderOrder,
		Width: d.Width, Height: d.Height, TileWidth: d.TileWidth, TileHeight: d.TileHeight,
		HexSide: d.HexSide, StaggerAxis: d.StaggerAxis, StaggerIndex: d.StaggerIndex, Infinite: d.Infinite != 0,
		CompressionLevel: -1, NextLayerID: d.NextLayerID, NextObjectID: d.NextObjectID,
	}
	ts := tmjTileset{
		FirstGID: d.Tileset.FirstGID, Source: d.Tileset.Source, Name: d.Tileset.Name,
		TileWidth: d.Tileset.TileWidth, TileHeight: d.Tileset.TileHeight, TileCount: d.Tileset.TileCount, Columns: d.Tileset.Columns,
	}
	if g := d.Tileset.Grid; g != nil {
		ts.Grid = &tmjGrid{Orientation: g.Orientation, Width: g.Width, Height: g.Height}
	}
	if img := d.Tileset.Image; img != nil {
		ts.Image, ts.ImageWidth, ts.ImageHeight = img.Source, img.Width, img.Height
	}
	doc.Tilesets = []tmjTileset{ts}
	for _, l := range d.Layers {
		doc.Layers = append(doc.Layers, tmjLayer{ID: l.ID, Name: l.Name, Type: "tilelayer", Width: l.Width, Height: l.Height, Data: l.gids, Opacity: 1, Visible: true})
	}
	for _, g := range d.Groups {
		l := tmjLayer{ID: g.ID, Name: g.Name, Type: "objectgroup", DrawOrder: "topdown", Objects: make([]tmjObject, 0, len(g.Objects)), Opacity: 1, Visible: true}
		for _, o := range g.Objects {
			jo := tmjObject{ID: o.ID, Name: o.Name, Type: o.Type, X: o.X, Y: o.Y, Width: o.Width, Height: o.Height, Visible: true, Point: o.Point != nil}
			if o.Polygon != nil {
				for _, p := range o.Polygon.pts {
					jo.Polygon = append(jo.Polygon, tmjPoint{p[0], p[1]})
				}
			}
			l.Objects = append(l.Objects, jo)
		}
		doc.Layers = append(doc.Layers, l)
	}
	out, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
