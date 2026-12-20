package tileset

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// Sheet is a rendered tileset: Tiles laid out row by row, Columns across, in an image of cells TileWidth by TileHeight pixels. An isometric sheet draws each tile's 2:1 floor diamond, TileWidth wide, along the bottom of its cell.
type Sheet struct {
	Layout     Layout
	Iso        bool
	TileWidth  int
	TileHeight int
	Columns    int
	Tiles      []Tile
	// Image is the sheet's path as the exported files reference it, relative to them.
	Image string
	// ImageWidth and ImageHeight are the sheet's size in pixels.
	ImageWidth, ImageHeight int
	// Terrain names the terrain the pieces draw.
	Terrain string
	// Shapes[i] are tile i's collision polygons in pixels from its top left (TraceShapes), which Tiled writes as the tile's collision objects; nil leaves them out.
	Shapes [][][][2]float64
	// OneWay marks the ledge tiles (OneWayLedge) one-way platforms.
	OneWay bool
}

// Cell returns the column and row of the i-th tile.
func (s Sheet) Cell(i int) (col, row int) { return i % s.Columns, i / s.Columns }

// FloorHeight is the height of a cell's floor, the whole cell top-down and the diamond half as tall as wide in isometric.
func (s Sheet) FloorHeight() int {
	if s.Iso {
		return s.TileWidth / 2
	}
	return s.TileHeight
}

// Godot peering bit names by side and corner index, for square and isometric tile shapes. An isometric diamond has its north-west corner on top, so north is its top-right side.
var (
	godotSquareSides   = [4]string{"top_side", "right_side", "bottom_side", "left_side"}
	godotSquareCorners = [4]string{"top_right_corner", "bottom_right_corner", "bottom_left_corner", "top_left_corner"}
	godotIsoSides      = [4]string{"top_right_side", "bottom_right_side", "bottom_left_side", "top_left_side"}
	godotIsoCorners    = [4]string{"right_corner", "bottom_corner", "left_corner", "top_corner"}
)

// GodotMode is the Godot 4 terrain set mode that matches a layout: 0 corners and sides, 1 corners, 2 sides.
func GodotMode(l Layout) int {
	switch l {
	case WangCorner:
		return 1
	case WangEdge:
		return 2
	}
	return 0
}

// GodotPeering returns the tile's Godot terrain peering bits that are the terrain, in the order Godot writes them; the bits left out are empty (-1).
func (s Sheet) GodotPeering(t Tile) []string {
	sides, corners := godotSquareSides, godotSquareCorners
	if s.Iso {
		sides, corners = godotIsoSides, godotIsoCorners
	}
	var out []string
	for d := range 4 {
		if s.Layout != WangCorner && t.Sides[d] {
			out = append(out, sides[d])
		}
		if s.Layout != WangEdge && t.Corners[d] {
			out = append(out, corners[d])
		}
	}
	return out
}

// Godot writes the sheet as a Godot 4 TileSet resource with one atlas source and one terrain set whose peering bits autotile it.
func (s Sheet) Godot() []byte {
	var b bytes.Buffer
	b.WriteString("[gd_resource type=\"TileSet\" load_steps=3 format=3]\n\n")
	fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"1_sheet\"]\n\n", s.Image)
	b.WriteString("[sub_resource type=\"TileSetAtlasSource\" id=\"TileSetAtlasSource_kiln\"]\n")
	b.WriteString("texture = ExtResource(\"1_sheet\")\n")
	fmt.Fprintf(&b, "texture_region_size = Vector2i(%d, %d)\n", s.TileWidth, s.TileHeight)
	// Godot centres a tile's texture on its cell; the origin lifts the texture so the floor diamond at the bottom of the cell lands there.
	originY := s.TileHeight/2 - s.FloorHeight()/2
	for i, t := range s.Tiles {
		col, row := s.Cell(i)
		key := fmt.Sprintf("%d:%d/0", col, row)
		fmt.Fprintf(&b, "%s = 0\n", key)
		if originY != 0 {
			fmt.Fprintf(&b, "%s/texture_origin = Vector2i(0, %d)\n", key, originY)
		}
		if t.Empty(s.Layout) {
			continue
		}
		fmt.Fprintf(&b, "%s/terrain_set = 0\n%s/terrain = 0\n", key, key)
		for _, bit := range s.GodotPeering(t) {
			fmt.Fprintf(&b, "%s/terrains_peering_bit/%s = 0\n", key, bit)
		}
	}
	b.WriteString("\n[resource]\n")
	if s.Iso {
		b.WriteString("tile_shape = 1\n")
	}
	fmt.Fprintf(&b, "tile_size = Vector2i(%d, %d)\n", s.TileWidth, s.FloorHeight())
	fmt.Fprintf(&b, "terrain_set_0/mode = %d\n", GodotMode(s.Layout))
	fmt.Fprintf(&b, "terrain_set_0/terrain_0/name = %q\n", s.Terrain)
	b.WriteString("terrain_set_0/terrain_0/color = Color(0.36, 0.62, 0.25, 1)\n")
	b.WriteString("sources/0 = SubResource(\"TileSetAtlasSource_kiln\")\n")
	return b.Bytes()
}

// tsx is the subset of Tiled's TSX tileset format the sheet writes.
type tsx struct {
	XMLName    xml.Name  `xml:"tileset"`
	Version    string    `xml:"version,attr"`
	Name       string    `xml:"name,attr"`
	TileWidth  int       `xml:"tilewidth,attr"`
	TileHeight int       `xml:"tileheight,attr"`
	TileCount  int       `xml:"tilecount,attr"`
	Columns    int       `xml:"columns,attr"`
	Grid       *tsxGrid  `xml:"grid,omitempty"`
	Image      tsxImage  `xml:"image"`
	Tiles      []tsxTile `xml:"tile"`
	Wangsets   []tsxWang `xml:"wangsets>wangset"`
}

// tsxTile is a tile's collision objects, drawn as Tiled's tile collision editor draws them, and its properties.
type tsxTile struct {
	ID         int             `xml:"id,attr"`
	Properties []tsxProperty   `xml:"properties>property,omitempty"`
	Objects    *tsxObjectGroup `xml:"objectgroup,omitempty"`
}

type tsxProperty struct {
	Name  string `xml:"name,attr"`
	Type  string `xml:"type,attr"`
	Value string `xml:"value,attr"`
}

type tsxObjectGroup struct {
	DrawOrder string      `xml:"draworder,attr"`
	Objects   []tsxObject `xml:"object"`
}

type tsxObject struct {
	ID      int        `xml:"id,attr"`
	X       float64    `xml:"x,attr"`
	Y       float64    `xml:"y,attr"`
	Polygon tsxPolygon `xml:"polygon"`
}

type tsxPolygon struct {
	Points string `xml:"points,attr"`
}

type tsxGrid struct {
	Orientation string `xml:"orientation,attr"`
	Width       int    `xml:"width,attr"`
	Height      int    `xml:"height,attr"`
}

type tsxImage struct {
	Source string `xml:"source,attr"`
	Width  int    `xml:"width,attr"`
	Height int    `xml:"height,attr"`
}

type tsxWang struct {
	Name   string         `xml:"name,attr"`
	Type   string         `xml:"type,attr"`
	Tile   int            `xml:"tile,attr"`
	Colors []tsxWangColor `xml:"wangcolor"`
	Tiles  []tsxWangTile  `xml:"wangtile"`
}

type tsxWangColor struct {
	Name        string  `xml:"name,attr"`
	Color       string  `xml:"color,attr"`
	Tile        int     `xml:"tile,attr"`
	Probability float64 `xml:"probability,attr"`
}

type tsxWangTile struct {
	TileID int    `xml:"tileid,attr"`
	WangID string `xml:"wangid,attr"`
}

// TiledType is the Tiled wangset type that matches a layout.
func TiledType(l Layout) string {
	switch l {
	case WangCorner:
		return "corner"
	case WangEdge:
		return "edge"
	}
	return "mixed"
}

// Tiled writes the sheet as a Tiled tileset with one wangset of two colours, the terrain (1) and the outside (2). An isometric sheet declares its grid so Tiled lays the diamonds out; Tiled draws tile images bottom-aligned, as the sheet already is. With Shapes, each tile carries its collision polygons as Tiled's collision editor saves them, an object group of polygons, and a ledge of a OneWay sheet the oneWay property NSGo Game's Tiled loader reads.
func (s Sheet) Tiled() ([]byte, error) {
	doc := tsx{
		Version:    "1.10",
		Name:       s.Terrain,
		TileWidth:  s.TileWidth,
		TileHeight: s.TileHeight,
		TileCount:  len(s.Tiles),
		Columns:    s.Columns,
		Image:      tsxImage{Source: s.Image, Width: s.ImageWidth, Height: s.ImageHeight},
	}
	if s.Iso {
		doc.Grid = &tsxGrid{Orientation: "isometric", Width: s.TileWidth, Height: s.FloorHeight()}
	}
	w := tsxWang{
		Name: s.Terrain,
		Type: TiledType(s.Layout),
		Tile: -1,
		Colors: []tsxWangColor{
			{Name: s.Terrain, Color: "#5c9e40", Tile: -1, Probability: 1},
			{Name: "outside", Color: "#202020", Tile: -1, Probability: 1},
		},
	}
	for i, t := range s.Tiles {
		id := WangID(s.Layout, t)
		parts := make([]string, len(id))
		for j, v := range id {
			parts[j] = fmt.Sprint(v)
		}
		w.Tiles = append(w.Tiles, tsxWangTile{TileID: i, WangID: strings.Join(parts, ",")})
	}
	doc.Wangsets = []tsxWang{w}
	oneWay := s.oneWayTiles()
	for i := range s.Tiles {
		t := tsxTile{ID: i}
		if oneWay[i] {
			t.Properties = []tsxProperty{{Name: "oneWay", Type: "bool", Value: "true"}}
		}
		if i < len(s.Shapes) && len(s.Shapes[i]) > 0 {
			g := &tsxObjectGroup{DrawOrder: "index"}
			for k, p := range s.Shapes[i] {
				pts := make([]string, len(p))
				for j, v := range p {
					pts[j] = strconv.FormatFloat(v[0], 'f', -1, 64) + "," + strconv.FormatFloat(v[1], 'f', -1, 64)
				}
				g.Objects = append(g.Objects, tsxObject{ID: k + 1, Polygon: tsxPolygon{Points: strings.Join(pts, " ")}})
			}
			t.Objects = g
		}
		if t.Objects != nil || t.Properties != nil {
			doc.Tiles = append(doc.Tiles, t)
		}
	}
	out, err := xml.MarshalIndent(doc, "", " ")
	if err != nil {
		return nil, err
	}
	return append(append([]byte(xml.Header), out...), '\n'), nil
}
