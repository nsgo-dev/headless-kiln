package tilemap

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// Tileset is a tile sheet with the neighbourhood each tile is drawn for, read from the metadata kiln tileset writes beside its sheet or from a Tiled tileset with a wangset.
type Tileset struct {
	// Path is the file the tileset was read from.
	Path string
	// TSX reports whether Path is a Tiled tileset, which a Tiled map can then name instead of embedding the sheet.
	TSX    bool
	Layout tileset.Layout
	// Shape is the tiles' shape: square, iso or one of the hexagons.
	Shape Shape
	// Name is the tileset's terrain name.
	Name                  string
	TileWidth, TileHeight int
	// FloorHeight is the height of the map cell a tile covers: its whole cell, or the floor diamond at the bottom of an iso tile, half as tall as wide.
	FloorHeight             int
	Columns, TileCount      int
	ImageWidth, ImageHeight int
	// Image is the sheet's path, joined to Path's directory.
	Image string
	// Masks[id] is the neighbourhood tile id is drawn for, as package tileset keys it (Tile.Mask), or -1 when the tile takes no part.
	Masks []int
}

// LoadTileset reads a tileset from the .json metadata kiln tileset writes beside its sheet or from a Tiled .tsx tileset, such as kiln tileset -tiled writes. Of a .tsx it reads the first wangset, taking its first colour as the terrain and any other as the outside. A tileset kiln tileset rendered with -view iso, or a .tsx with an isometric grid, has iso tiles; .json metadata of layout hex has hexagons, pointy or flat as its "hex" says.
func LoadTileset(path string) (*Tileset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("tilemap: tileset: %w", err)
	}
	var ts *Tileset
	if strings.EqualFold(filepath.Ext(path), ".tsx") {
		ts, err = parseTSX(data)
	} else {
		ts, err = parseMeta(data)
	}
	if err != nil {
		return nil, fmt.Errorf("tilemap: tileset %s: %w", path, err)
	}
	ts.Path = path
	ts.Image = filepath.Join(filepath.Dir(path), filepath.FromSlash(ts.Image))
	if ts.Shape == Iso {
		// kiln tileset draws an iso tile's floor diamond twice as wide as tall along the bottom of its cell.
		ts.FloorHeight = ts.TileWidth / 2
	}
	if err := ts.validate(); err != nil {
		return nil, fmt.Errorf("tilemap: tileset %s: %w", path, err)
	}
	return ts, nil
}

// meta is the part of kiln tileset's sheet metadata a map needs.
type meta struct {
	Layout string `json:"layout"`
	View   string `json:"view"`
	// Hex is "pointy" or "flat" for a hex layout.
	Hex        string `json:"hex"`
	Image      string `json:"image"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
	Columns    int    `json:"columns"`
	Rows       int    `json:"rows"`
	Terrain    string `json:"terrain"`
	Tiles      []struct {
		ID   int `json:"id"`
		Mask int `json:"mask"`
	} `json:"tiles"`
}

func parseMeta(data []byte) (*Tileset, error) {
	var m meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	shape := Square
	var l tileset.Layout
	if tileset.Layout(m.Layout) == Hex {
		l = Hex
		switch m.Hex {
		case "pointy":
			shape = HexPointy
		case "flat":
			shape = HexFlat
		default:
			return nil, fmt.Errorf("a hex tileset's \"hex\" must be pointy or flat, got %q", m.Hex)
		}
	} else {
		var err error
		if l, err = tileset.ParseLayout(m.Layout); err != nil {
			return nil, err
		}
		if m.View == "iso" {
			shape = Iso
		}
	}
	ts := &Tileset{
		Layout: l, Shape: shape, Name: m.Terrain, TileWidth: m.TileWidth, TileHeight: m.TileHeight, FloorHeight: m.TileHeight,
		Columns: m.Columns, TileCount: len(m.Tiles), Image: m.Image,
		ImageWidth: m.Columns * m.TileWidth, ImageHeight: m.Rows * m.TileHeight,
	}
	ts.Masks = make([]int, len(m.Tiles))
	for i := range ts.Masks {
		ts.Masks[i] = -1
	}
	for _, t := range m.Tiles {
		if t.ID < 0 || t.ID >= len(ts.Masks) {
			return nil, fmt.Errorf("tile id %d is outside the sheet's %d tiles", t.ID, len(ts.Masks))
		}
		ts.Masks[t.ID] = t.Mask
	}
	return ts, nil
}

// tsxIn is the part of a Tiled tileset a map needs.
type tsxIn struct {
	Name       string `xml:"name,attr"`
	TileWidth  int    `xml:"tilewidth,attr"`
	TileHeight int    `xml:"tileheight,attr"`
	TileCount  int    `xml:"tilecount,attr"`
	Columns    int    `xml:"columns,attr"`
	Grid       *struct {
		Orientation string `xml:"orientation,attr"`
	} `xml:"grid"`
	Image struct {
		Source string `xml:"source,attr"`
		Width  int    `xml:"width,attr"`
		Height int    `xml:"height,attr"`
	} `xml:"image"`
	Wangsets []struct {
		Type  string `xml:"type,attr"`
		Tiles []struct {
			TileID int    `xml:"tileid,attr"`
			WangID string `xml:"wangid,attr"`
		} `xml:"wangtile"`
	} `xml:"wangsets>wangset"`
}

func parseTSX(data []byte) (*Tileset, error) {
	var in tsxIn
	if err := xml.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	if len(in.Wangsets) == 0 {
		return nil, fmt.Errorf("no wangset says which tile fits which neighbours")
	}
	ws := in.Wangsets[0]
	var l tileset.Layout
	switch ws.Type {
	case "corner":
		l = tileset.WangCorner
	case "edge":
		l = tileset.WangEdge
	case "mixed":
		l = tileset.Blob
	default:
		return nil, fmt.Errorf("wangset type %q (want corner, edge or mixed)", ws.Type)
	}
	ts := &Tileset{
		TSX: true, Layout: l, Shape: Square, Name: in.Name, TileWidth: in.TileWidth, TileHeight: in.TileHeight, FloorHeight: in.TileHeight,
		Columns: in.Columns, TileCount: in.TileCount, Image: in.Image.Source,
		ImageWidth: in.Image.Width, ImageHeight: in.Image.Height,
	}
	if in.Grid != nil && in.Grid.Orientation == "isometric" {
		ts.Shape = Iso
	}
	ts.Masks = make([]int, in.TileCount)
	for i := range ts.Masks {
		ts.Masks[i] = -1
	}
	for _, t := range ws.Tiles {
		if t.TileID < 0 || t.TileID >= in.TileCount {
			return nil, fmt.Errorf("wangtile %d is outside the tileset's %d tiles", t.TileID, in.TileCount)
		}
		mask, err := wangMask(l, t.WangID)
		if err != nil {
			return nil, fmt.Errorf("wangtile %d: %w", t.TileID, err)
		}
		ts.Masks[t.TileID] = mask
	}
	return ts, nil
}

// wangMask turns a Tiled wangid (top, top-right, right, bottom-right, bottom, bottom-left, left, top-left) into the layout's mask, colour 1 being the terrain: the blob neighbour bits for mixed and edge sets, the corner bits for corner sets.
func wangMask(l tileset.Layout, id string) (int, error) {
	parts := strings.Split(id, ",")
	if len(parts) != 8 {
		return 0, fmt.Errorf("wangid %q has %d colours, want 8", id, len(parts))
	}
	mask := 0
	for i, p := range parts {
		c, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return 0, fmt.Errorf("wangid %q: %w", id, err)
		}
		if c != 1 {
			continue
		}
		switch {
		case l == tileset.WangCorner && i%2 == 1:
			mask |= 1 << (i / 2)
		case l == tileset.WangEdge && i%2 == 0, l == tileset.Blob:
			// Wangid positions run clockwise from the top, as the blob mask bits do.
			mask |= 1 << i
		}
	}
	if l == tileset.Blob {
		mask = tileset.ReduceBlob(mask)
	}
	return mask, nil
}

func (ts *Tileset) validate() error {
	if ts.TileWidth <= 0 || ts.TileHeight <= 0 {
		return fmt.Errorf("tile size %dx%d must be positive", ts.TileWidth, ts.TileHeight)
	}
	if ts.FloorHeight <= 0 || ts.FloorHeight > ts.TileHeight {
		return fmt.Errorf("an iso tile %dx%d is too short for its %dx%d floor diamond", ts.TileWidth, ts.TileHeight, ts.TileWidth, ts.FloorHeight)
	}
	if ts.Layout == Hex {
		for id, m := range ts.Masks {
			if m >= 64 {
				return fmt.Errorf("tile %d's hex mask %d has more than six sides", id, m)
			}
		}
	}
	if ts.Columns <= 0 || ts.TileCount <= 0 {
		return fmt.Errorf("the sheet needs columns and tiles, got %d columns and %d tiles", ts.Columns, ts.TileCount)
	}
	if ts.TileCount > 0xffff || ts.Columns > 0xffff {
		return fmt.Errorf("%d tiles are more than a Godot atlas can address", ts.TileCount)
	}
	for _, m := range ts.Masks {
		if m >= 0 {
			return nil
		}
	}
	return fmt.Errorf("no tile says which neighbours it fits")
}

// Coords is tile id's column and row on the sheet.
func (ts *Tileset) Coords(id int) (col, row int) { return id % ts.Columns, id / ts.Columns }

// candidates maps each mask to the cells that fit it: the tiles drawn for it and, with flip, every tile whose flipped or turned drawing fits it.
func (ts *Tileset) candidates(flip bool) map[int][]Cell {
	out := map[int][]Cell{}
	ways := flips[:1]
	if flip {
		ways = flipsOf(ts.Shape)
	}
	for id, mask := range ts.Masks {
		if mask < 0 {
			continue
		}
		for _, w := range ways {
			c := w
			c.Tile = id
			tm := TransformMask(ts.Shape, ts.Layout, mask, c)
			out[tm] = append(out[tm], c)
		}
	}
	return out
}
