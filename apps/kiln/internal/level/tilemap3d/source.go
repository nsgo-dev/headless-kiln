package tilemap3d

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

// Source is a tile map read for building: NSGo Game's Tilemap, with what its loader leaves out read beside it.
type Source struct {
	Map *gametilemap.Tilemap
	// Path is the map file.
	Path string
	// Format is tiled or ldtk.
	Format string
	// Layers are the map's tile and IntGrid layers, bottom first.
	Layers []SourceLayer
	// classes holds each tile's Tiled class or LDtk enum tags, by GID.
	classes map[uint32][]string
	images  map[*gametilemap.Tileset]*image.NRGBA
}

// SourceLayer is one tile or IntGrid layer, Width by Height cells row by row from the top.
type SourceLayer struct {
	Name string
	// GIDs are the cells' raw GIDs with their flip flags, or nil for an IntGrid layer without auto tiles.
	GIDs []uint32
	// IntGrid are an LDtk IntGrid layer's values, 0 for an empty cell, or nil for other layers.
	IntGrid []int
}

// Source formats.
const (
	FormatTiled = "tiled"
	FormatLDtk  = "ldtk"
)

// Load reads a Tiled map (.tmx or .tmj) or an LDtk project (.ldtk), building its level named level (empty for the first).
func Load(file, level string) (*Source, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(file)
	resolve := func(p string) string { return filepath.Join(dir, filepath.FromSlash(p)) }
	s := &Source{Path: file, classes: map[uint32][]string{}, images: map[*gametilemap.Tileset]*image.NRGBA{}}
	switch strings.ToLower(filepath.Ext(file)) {
	case ".ldtk":
		s.Format = FormatLDtk
		s.Map, err = gametilemap.LoadLDtkWith(data, level, gametilemap.LDtkOptions{
			ResolveImage: func(rel string) core.ImageSource { return core.ImageSource{URI: resolve(rel)} },
		})
		if err != nil {
			return nil, loaderr.WithFile(err, file)
		}
		if err := s.readLDtk(data, level); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	case ".tmx", ".tmj", ".json":
		if level != "" {
			return nil, fmt.Errorf("%s: a Tiled map has no levels; leave level empty", file)
		}
		s.Format = FormatTiled
		read := func(p string) ([]byte, error) { return os.ReadFile(resolve(p)) }
		s.Map, err = gametilemap.LoadTiled(data, gametilemap.TilesetLoader{
			LoadTileset:  read,
			LoadTemplate: read,
			LoadImage:    func(p string) (core.ImageSource, error) { return core.ImageSource{URI: resolve(p)}, nil },
		})
		if err != nil {
			return nil, loaderr.WithFile(err, file)
		}
		for i, l := range s.Map.Layers {
			gids := make([]uint32, s.Map.Width*s.Map.Height)
			for y := range s.Map.Height {
				for x := range s.Map.Width {
					gids[y*s.Map.Width+x] = s.Map.TileAt(i, x, y)
				}
			}
			s.Layers = append(s.Layers, SourceLayer{Name: l.Name, GIDs: gids})
		}
		if err := s.readTiledClasses(data, read); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	default:
		return nil, fmt.Errorf("%s: want a Tiled map (.tmx, .tmj) or an LDtk project (.ldtk)", file)
	}
	m := s.Map
	if m.Orientation != gametilemap.OrientationOrthogonal {
		return nil, fmt.Errorf("%s: only orthogonal maps are supported", file)
	}
	if m.Infinite {
		return nil, fmt.Errorf("%s: only fixed-size maps are supported; turn off Infinite in Tiled", file)
	}
	if m.Width < 1 || m.Height < 1 || m.Width > 4096 || m.Height > 4096 {
		return nil, fmt.Errorf("%s: a %dx%d map: want 1 to 4096 cells a side", file, m.Width, m.Height)
	}
	return s, nil
}

// The LDtk fields kiln reads from the file itself: IntGrid layers' values and tiles' enum tags. NSGo Game's loader keeps both now (Tilemap.IntGrid, pkg/tilemap/intgrid.go:60, and Tileset.TileTags, pkg/tilemap/tilemap.go:436); reading them through it is pending because tilemap3d parses the source files on its own and would need to load every map through package tilemap first (https://github.com/nsgo-dev/nsgo-game/issues/4126, https://github.com/nsgo-dev/nsgo-game/issues/4125).
type ldtkSide struct {
	Defs struct {
		Tilesets []struct {
			Identifier string `json:"identifier"`
			EnumTags   []struct {
				EnumValueID string `json:"enumValueId"`
				TileIDs     []int  `json:"tileIds"`
			} `json:"enumTags"`
		} `json:"tilesets"`
	} `json:"defs"`
	Levels []ldtkSideLevel `json:"levels"`
	Worlds []struct {
		Levels []ldtkSideLevel `json:"levels"`
	} `json:"worlds"`
}

type ldtkSideLevel struct {
	Identifier string `json:"identifier"`
	Layers     []struct {
		Identifier string `json:"__identifier"`
		Type       string `json:"__type"`
		CWid       int    `json:"__cWid"`
		CHei       int    `json:"__cHei"`
		IntGridCSV []int  `json:"intGridCsv"`
	} `json:"layerInstances"`
}

// readLDtk reads the level's layers, bottom first as LDtk lists them top first, taking each tile layer's GIDs from the loaded map and each IntGrid layer's values from the project, and its tilesets' enum tags.
func (s *Source) readLDtk(data []byte, level string) error {
	var doc ldtkSide
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	levels := doc.Levels
	for _, w := range doc.Worlds {
		levels = append(levels, w.Levels...)
	}
	i := slices.IndexFunc(levels, func(l ldtkSideLevel) bool { return level == "" || l.Identifier == level })
	if i < 0 {
		return fmt.Errorf("no level %q", level)
	}
	m := s.Map
	byName := map[string][]int{}
	for li, l := range m.Layers {
		base, _, _ := strings.Cut(l.Name, "#")
		byName[base] = append(byName[base], li)
	}
	gids := func(li int) []uint32 {
		out := make([]uint32, m.Width*m.Height)
		for y := range m.Height {
			for x := range m.Width {
				out[y*m.Width+x] = m.TileAt(li, x, y)
			}
		}
		return out
	}
	for _, li := range slices.Backward(levels[i].Layers) {
		tiles := byName[li.Identifier]
		switch li.Type {
		case "IntGrid":
			if li.CWid != m.Width || li.CHei != m.Height {
				return fmt.Errorf("IntGrid layer %q is %dx%d cells and the level %dx%d; give it the level's grid size in LDtk", li.Identifier, li.CWid, li.CHei, m.Width, m.Height)
			}
			l := SourceLayer{Name: li.Identifier, IntGrid: make([]int, m.Width*m.Height)}
			copy(l.IntGrid, li.IntGridCSV)
			if len(tiles) > 0 {
				l.GIDs = gids(tiles[0])
				tiles = tiles[1:]
			}
			s.Layers = append(s.Layers, l)
		case "Tiles", "AutoLayer":
		default:
			continue
		}
		for _, t := range tiles {
			s.Layers = append(s.Layers, SourceLayer{Name: m.Layers[t].Name, GIDs: gids(t)})
		}
	}
	for _, def := range doc.Defs.Tilesets {
		ts := s.tileset(def.Identifier)
		if ts == nil {
			continue
		}
		for _, tag := range def.EnumTags {
			for _, id := range tag.TileIDs {
				g := ts.FirstGID + uint32(id)
				s.classes[g] = append(s.classes[g], tag.EnumValueID)
			}
		}
	}
	return nil
}

// tiledTileClasses are the tiles of a Tiled tileset with their class. NSGo Game's Tiled loader keeps them now (Tileset.TileClasses, pkg/tilemap/tilemap.go:434); reading them through it is pending because tilemap3d parses the source files on its own (https://github.com/nsgo-dev/nsgo-game/issues/4125).
type tiledTileClasses struct {
	FirstGID uint32 `json:"firstgid" xml:"firstgid,attr"`
	Source   string `json:"source" xml:"source,attr"`
	Tiles    []struct {
		ID    uint32 `json:"id" xml:"id,attr"`
		Type  string `json:"type" xml:"type,attr"`
		Class string `json:"class" xml:"class,attr"`
	} `json:"tiles" xml:"tile"`
}

// readTiledClasses reads every tile's class (type in Tiled before 1.9) from the map's embedded and external tilesets.
func (s *Source) readTiledClasses(data []byte, read func(string) ([]byte, error)) error {
	var doc struct {
		Tilesets []tiledTileClasses `json:"tilesets" xml:"tileset"`
	}
	isXML := func(b []byte) bool { return strings.HasPrefix(strings.TrimSpace(string(b[:min(len(b), 64)])), "<") }
	decode := func(b []byte, v any) error {
		if isXML(b) {
			return xml.Unmarshal(b, v)
		}
		return json.Unmarshal(b, v)
	}
	if err := decode(data, &doc); err != nil {
		return err
	}
	for _, ts := range doc.Tilesets {
		tiles := ts
		if ts.Source != "" {
			b, err := read(ts.Source)
			if err != nil {
				return err
			}
			if err := decode(b, &tiles); err != nil {
				return fmt.Errorf("tileset %s: %w", ts.Source, err)
			}
		}
		for _, t := range tiles.Tiles {
			c := t.Class
			if c == "" {
				c = t.Type
			}
			if c != "" {
				g := ts.FirstGID + t.ID
				s.classes[g] = append(s.classes[g], c)
			}
		}
	}
	return nil
}

// tileset is the map's tileset named name, or its first for an empty name, or nil.
func (s *Source) tileset(name string) *gametilemap.Tileset {
	for _, ts := range s.Map.Tilesets {
		if ts != nil && (name == "" || ts.Name == name) {
			return ts
		}
	}
	return nil
}

// tilesetIndex is ts's index among the map's tilesets.
func (s *Source) tilesetIndex(ts *gametilemap.Tileset) int {
	return slices.Index(s.Map.Tilesets, ts)
}

// Classes are the classes of the tile with GID gid.
func (s *Source) Classes(gid uint32) []string { return s.classes[gid&gametilemap.TileIDMask] }

// sheet decodes ts's image once.
func (s *Source) sheet(ts *gametilemap.Tileset) (*image.NRGBA, error) {
	if img, ok := s.images[ts]; ok {
		return img, nil
	}
	if ts.Image.URI == "" || ts.Columns < 1 {
		return nil, fmt.Errorf("tileset %q is not one image cut into a grid, which tilemap3d needs", ts.Name)
	}
	f, err := os.Open(ts.Image.URI)
	if err != nil {
		return nil, fmt.Errorf("tileset %q: %w", ts.Name, err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("tileset %q: %s: %w", ts.Name, path.Base(filepath.ToSlash(ts.Image.URI)), err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	s.images[ts] = img
	return img, nil
}

// TileImage cuts local tile id out of ts's sheet.
func (s *Source) TileImage(ts *gametilemap.Tileset, id int) (*image.NRGBA, error) {
	sheet, err := s.sheet(ts)
	if err != nil {
		return nil, err
	}
	if ts.TileCount > 0 && id >= ts.TileCount {
		return nil, fmt.Errorf("tileset %q has %d tiles, not a tile %d", ts.Name, ts.TileCount, id)
	}
	tw, th := int(ts.TileWidth), int(ts.TileHeight)
	sx := int(ts.Margin) + id%ts.Columns*(tw+int(ts.Spacing))
	sy := int(ts.Margin) + id/ts.Columns*(th+int(ts.Spacing))
	r := image.Rect(sx, sy, sx+tw, sy+th)
	if !r.In(sheet.Bounds()) {
		return nil, errors.New("tile " + fmt.Sprint(id) + " of tileset " + ts.Name + " lies outside its image")
	}
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	draw.Draw(out, out.Bounds(), sheet, r.Min, draw.Src)
	return out, nil
}
