package tilemap3d

import (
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

// Source is a tile map read for building: NSGo Game's Tilemap with its tile and IntGrid layers in one stack.
type Source struct {
	Map *gametilemap.Tilemap
	// Path is the map file.
	Path string
	// Format is tiled or ldtk.
	Format string
	// Layers are the map's tile and IntGrid layers, bottom first.
	Layers []SourceLayer
	images map[*gametilemap.Tileset]*image.NRGBA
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
	s := &Source{Path: file, images: map[*gametilemap.Tileset]*image.NRGBA{}}
	switch strings.ToLower(filepath.Ext(file)) {
	case ".ldtk":
		s.Format = FormatLDtk
		s.Map, err = gametilemap.LoadLDtkWith(data, level, gametilemap.LDtkOptions{
			ResolveImage: func(rel string) core.ImageSource { return core.ImageSource{URI: resolve(rel)} },
		})
		if err != nil {
			return nil, loaderr.WithFile(err, file)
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
	if err := s.readLayers(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// readLayers reads the map's tile and IntGrid layers in the order its file stacks them, an IntGrid layer taking the first of the tile layers its auto tiles fill.
func (s *Source) readLayers() error {
	m := s.Map
	auto := false // whether the last layer is an IntGrid layer still without its auto tiles
	for _, ref := range m.LayerStack() {
		switch ref.Kind {
		case gametilemap.LayerIntGrid:
			g := &m.IntGrids[ref.Index]
			if g.Width != m.Width || g.Height != m.Height {
				return fmt.Errorf("IntGrid layer %q is %dx%d cells and the level %dx%d; give it the level's grid size in LDtk", g.Name, g.Width, g.Height, m.Width, m.Height)
			}
			values := make([]int, len(g.Values))
			for i, v := range g.Values {
				values[i] = int(v)
			}
			s.Layers = append(s.Layers, SourceLayer{Name: g.Name, IntGrid: values})
			auto = true
		case gametilemap.LayerTile:
			gids := make([]uint32, m.Width*m.Height)
			for y := range m.Height {
				for x := range m.Width {
					gids[y*m.Width+x] = m.TileAt(ref.Index, x, y)
				}
			}
			name := m.Layers[ref.Index].Name
			if last := len(s.Layers) - 1; auto && s.Layers[last].Name == name {
				s.Layers[last].GIDs = gids
			} else {
				s.Layers = append(s.Layers, SourceLayer{Name: name, GIDs: gids})
			}
			auto = false
		default:
			auto = false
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

// Classes are the LDtk enum tags or Tiled class of the tile with GID gid.
func (s *Source) Classes(gid uint32) []string { return s.Map.TileTags(gid) }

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
