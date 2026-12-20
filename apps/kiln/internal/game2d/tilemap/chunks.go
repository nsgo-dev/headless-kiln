package tilemap

import (
	"encoding/json"
	"fmt"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// ChunkGrid is how many chunks of size tiles a side cover the map across and down; the last column and row of chunks overhang the map's edge when size does not divide it.
func (m *Map) ChunkGrid(size int) (cols, rows int) {
	return (m.Width + size - 1) / size, (m.Height + size - 1) / size
}

// StreamChunk is one tile layer's chunk in NSGo Game's chunk YAML (tilemap.ChunkDoc), at chunk column X and row Y.
type StreamChunk struct {
	Layer string
	X, Y  int
	YAML  []byte
}

// StreamChunks splits each tile layer into chunks of size tiles a side in NSGo Game's chunk YAML, chunk row by chunk row, and layer by layer within a chunk; a chunk's cells past the map's edge are empty, and its GIDs are the Tiled GIDs of a tileset starting at 1, as the scene's grid places them. A layer's chunk without a tile is left out, since NSGo Game's chunk stream loads a chunk its store does not hold as an empty one, and empty lists the chunks left out of every layer, which hold no tile at all. size is a power of two from 2 to 256, as NSGo Game's chunks are.
func (m *Map) StreamChunks(size int) (chunks []StreamChunk, empty [][2]int, err error) {
	if !gametilemap.ValidChunkSize(size) {
		return nil, nil, fmt.Errorf("tilemap: a chunk is a power of two from %d to %d tiles a side, got %d", gametilemap.MinChunkSize, gametilemap.MaxChunkSize, size)
	}
	cols, rows := m.ChunkGrid(size)
	for cy := range rows {
		for cx := range cols {
			filled := false
			for _, l := range m.Layers {
				ch := gametilemap.NewChunk(gametilemap.ChunkCoord{X: cx, Y: cy}, size)
				tiles := false
				for ly := range min(size, m.Height-cy*size) {
					row := (cy*size + ly) * m.Width
					for lx := range min(size, m.Width-cx*size) {
						if g := l.Cells[row+cx*size+lx].GID(); g != 0 {
							ch.Tiles[ly*size+lx], tiles = g, true
						}
					}
				}
				if !tiles {
					continue
				}
				data, err := gametilemap.EncodeChunk(ch, gametilemap.ChunkFormatYAML)
				if err != nil {
					return nil, nil, fmt.Errorf("tilemap: chunk %d,%d of %s: %w", cx, cy, l.Name, err)
				}
				chunks = append(chunks, StreamChunk{Layer: l.Name, X: cx, Y: cy, YAML: data})
				filled = true
			}
			if !filled {
				empty = append(empty, [2]int{cx, cy})
			}
		}
	}
	return chunks, empty, nil
}

// chunkMap is chunk (cx, cy) of size tiles a side as a map of its own holding the tile layers only, cut at the map's edge.
func (m *Map) chunkMap(cx, cy, size int) *Map {
	x0, y0 := cx*size, cy*size
	w, h := min(size, m.Width-x0), min(size, m.Height-y0)
	sub := &Map{Tileset: m.Tileset, Grid: m.Grid, Width: w, Height: h, Unit: m.Unit}
	for _, l := range m.Layers {
		cells := make([]Cell, w*h)
		for y := range h {
			copy(cells[y*w:(y+1)*w], l.Cells[(y0+y)*m.Width+x0:])
		}
		sub.Layers = append(sub.Layers, TileLayer{Name: l.Name, Cells: cells})
	}
	return sub
}

// TiledFile is one file of a chunked Tiled world, by its slash-separated path from the .world file.
type TiledFile struct {
	Name string
	Data []byte
}

// TiledWorldMap is one map a Tiled .world places, by its path from the .world file, with its top-left corner and size in pixels.
type TiledWorldMap struct {
	FileName string `json:"fileName"`
	Height   int    `json:"height"`
	Width    int    `json:"width"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
}

type tiledWorld struct {
	Maps                 []TiledWorldMap `json:"maps"`
	OnlyShowAdjacentMaps bool            `json:"onlyShowAdjacentMaps"`
	Type                 string          `json:"type"`
}

// TiledChunks splits an orthogonal map into a Tiled world of chunks of size tiles a side, as Tiled's infinite maps cut their layers: a map of the object groups over the whole map named <base>_objects, then one map per chunk holding a tile, named <base>_<x>_<y> by chunk column and row, each in dir (a slash-separated path from the .world file, or empty) with ext, written by TMJ when ext is .tmj or .json and by TMX otherwise, and the .world that places them. The chunks of the last column and row are cut at the map's edge, so the world tiles the map exactly, and a chunk without a tile is left out of it; empty lists those chunks. The collision, occluder and decor groups stay whole in the objects map, so no shape is cut at a chunk's edge. tilesetRef and imageRef name the tileset or its sheet from dir, as for TMX.
func (m *Map) TiledChunks(size int, dir, base, ext, tilesetRef, imageRef string) (files []TiledFile, world []byte, empty [][2]int, err error) {
	if m.Grid.Orientation != Orthogonal {
		return nil, nil, nil, fmt.Errorf("tilemap: a Tiled world places maps by their pixel rectangles, which chunks of a %s map do not tile; chunk orthogonal maps only", m.Grid.Orientation)
	}
	if size < 1 {
		return nil, nil, nil, fmt.Errorf("tilemap: a chunk is at least 1 tile a side, got %d", size)
	}
	encode := encodeTMX
	if ext == ".tmj" || ext == ".json" {
		encode = encodeTMJ
	}
	path := func(name string) string {
		if dir == "" {
			return name + ext
		}
		return dir + "/" + name + ext
	}
	tw, th := m.Tileset.TileWidth, m.Tileset.FloorHeight
	doc := m.tiledDoc(tilesetRef, imageRef)
	doc.Layers = nil
	data, err := encode(doc)
	if err != nil {
		return nil, nil, nil, err
	}
	objects := path(base + "_objects")
	files = append(files, TiledFile{Name: objects, Data: data})
	w := tiledWorld{Type: "world", Maps: []TiledWorldMap{{FileName: objects, Width: m.Width * tw, Height: m.Height * th}}}
	cols, rows := m.ChunkGrid(size)
	for cy := range rows {
		for cx := range cols {
			sub := m.chunkMap(cx, cy, size)
			filled := false
			for _, l := range sub.Layers {
				for _, c := range l.Cells {
					filled = filled || !c.Empty()
				}
			}
			if !filled {
				empty = append(empty, [2]int{cx, cy})
				continue
			}
			doc := sub.tiledDoc(tilesetRef, imageRef)
			doc.Groups = nil
			doc.NextLayerID, doc.NextObjectID = len(doc.Layers)+1, 1
			data, err := encode(doc)
			if err != nil {
				return nil, nil, nil, err
			}
			name := path(fmt.Sprintf("%s_%d_%d", base, cx, cy))
			files = append(files, TiledFile{Name: name, Data: data})
			w.Maps = append(w.Maps, TiledWorldMap{FileName: name, X: cx * size * tw, Y: cy * size * th, Width: sub.Width * tw, Height: sub.Height * th})
		}
	}
	world, err = json.MarshalIndent(w, "", "    ")
	if err != nil {
		return nil, nil, nil, err
	}
	return files, append(world, '\n'), empty, nil
}
