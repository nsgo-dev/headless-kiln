package tilemap

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// chunkedDungeon is a 37x23 dungeon of flipped blob tiles on ground and walls with its markers, which chunks of 8 do not divide either way.
func chunkedDungeon(t *testing.T) *Map {
	t.Helper()
	p, err := DungeonPlan(37, 23, 6, 5)
	if err != nil {
		t.Fatal(err)
	}
	return build(t, fullTileset(tileset.Blob), p, Options{Layers: []string{Ground, Walls, Decor}, Flip: true, Seed: 5})
}

// saveChunks writes chunks into one NSGo Game DirChunkStore per tile layer under dir, as kiln tilemap -chunks does.
func saveChunks(t *testing.T, dir string, chunks []StreamChunk) {
	t.Helper()
	for _, c := range chunks {
		store := gametilemap.NewDirChunkStore(filepath.Join(dir, c.Layer), gametilemap.ChunkFormatYAML)
		if err := store.SaveChunk(gametilemap.ChunkCoord{X: c.X, Y: c.Y}, c.YAML); err != nil {
			t.Fatal(err)
		}
	}
}

// streamMap reassembles m's tile layers from the chunk stores under dir with NSGo Game's ChunkStream, loading every chunk of the map and a ring of chunks around it.
func streamMap(t *testing.T, m *Map, dir string, size int) *gametilemap.Tilemap {
	t.Helper()
	gm := gametilemap.NewInfinite(float32(m.Tileset.TileWidth), float32(m.Tileset.TileHeight))
	for _, l := range m.Layers {
		gm.Layers = append(gm.Layers, gametilemap.NewChunkedTileLayer(l.Name, size))
	}
	cols, rows := m.ChunkGrid(size)
	for i, l := range m.Layers {
		var errs []error
		s := gametilemap.NewChunkStream(gametilemap.ChunkStreamConfig{
			Map: gm, LayerIndex: i, LoadRadius: max(cols, rows) + 1,
			Store:   gametilemap.NewDirChunkStore(filepath.Join(dir, l.Name), gametilemap.ChunkFormatYAML),
			OnError: func(_ gametilemap.ChunkCoord, err error) { errs = append(errs, err) },
		})
		s.Update(core.Point{X: core.Points(size * m.Tileset.TileWidth / 2), Y: core.Points(size * m.Tileset.TileHeight / 2)})
		if len(errs) > 0 {
			t.Fatalf("layer %s streams with errors: %v", l.Name, errs)
		}
		if n := s.LoadedCount(); n < cols*rows {
			t.Fatalf("layer %s loaded %d chunks, want at least %d", l.Name, n, cols*rows)
		}
	}
	return gm
}

// TestStreamChunksReassemble splits a dungeon into chunks of 8, decodes every chunk file with NSGo Game's decoder, and streams them back with its ChunkStream: every cell, flips included, matches the unchunked map, and the cells the last chunks overhang past its edge are empty.
func TestStreamChunksReassemble(t *testing.T) {
	const size = 8
	m := chunkedDungeon(t)
	chunks, empty, err := m.StreamChunks(size)
	if err != nil {
		t.Fatal(err)
	}
	cols, rows := m.ChunkGrid(size)
	if cols != 5 || rows != 3 || len(empty) != 0 {
		t.Fatalf("%dx%d chunks, %d empty", cols, rows, len(empty))
	}
	dir := t.TempDir()
	saveChunks(t, dir, chunks)
	for _, l := range m.Layers {
		files, err := filepath.Glob(filepath.Join(dir, l.Name, "*"))
		n := 0
		for _, c := range chunks {
			if c.Layer == l.Name {
				n++
			}
		}
		if err != nil || n == 0 || len(files) != n {
			t.Fatalf("layer %s has %d files for %d chunks: %v", l.Name, len(files), n, err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gametilemap.DecodeChunkYAML(data)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			if want := fmt.Sprintf("chunk_%d_%d.yaml", doc.X, doc.Y); filepath.Base(f) != want || doc.Size != size {
				t.Errorf("%s holds chunk %d,%d of size %d", f, doc.X, doc.Y, doc.Size)
			}
		}
	}
	gm := streamMap(t, m, dir, size)
	for i, l := range m.Layers {
		for y := -1; y <= rows*size; y++ {
			for x := -1; x <= cols*size; x++ {
				want := uint32(0)
				if x >= 0 && y >= 0 && x < m.Width && y < m.Height {
					want = l.Cells[y*m.Width+x].GID()
				}
				if got := gm.TileAt(i, x, y); got != want {
					t.Fatalf("layer %s cell %d,%d streams as %#x, want %#x", l.Name, x, y, got, want)
				}
			}
		}
	}
}

// TestStreamChunksSkipsEmpty leaves out the chunks of a solid band with no ground tile, which NSGo Game's stream then loads empty, and keeps the rest.
func TestStreamChunksSkipsEmpty(t *testing.T) {
	const size = 4
	// A 21x10 map whose columns 13 to 20 are solid, so chunk column 4 and column 5, which overhangs the map's edge, hold no ground tile.
	rows := make([]string, 10)
	for y := range rows {
		rows[y] = "#............########"
	}
	rows[0], rows[9] = "#####################", "#####################"
	m := build(t, fullTileset(tileset.Blob), gridPlan(t, rows...), Options{})
	chunks, empty, err := m.StreamChunks(size)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]int{{4, 0}, {5, 0}, {4, 1}, {5, 1}, {4, 2}, {5, 2}}
	if !slices.Equal(empty, want) {
		t.Fatalf("empty chunks %v, want %v", empty, want)
	}
	if len(chunks) != 6*3-len(want) {
		t.Fatalf("%d chunks written", len(chunks))
	}
	dir := t.TempDir()
	saveChunks(t, dir, chunks)
	if _, err := os.Stat(filepath.Join(dir, Ground, "chunk_4_1.yaml")); !os.IsNotExist(err) {
		t.Errorf("the empty chunk 4,1 was written: %v", err)
	}
	gm := streamMap(t, m, dir, size)
	for y := range m.Height {
		for x := range m.Width {
			if got, want := gm.TileAt(0, x, y), m.Layers[0].Cells[y*m.Width+x].GID(); got != want {
				t.Fatalf("cell %d,%d streams as %#x, want %#x", x, y, got, want)
			}
		}
	}
	if _, _, err := m.StreamChunks(6); err == nil {
		t.Error("a chunk of 6 tiles, not a power of two, was accepted")
	}
}

// TestTiledChunksWorld splits the dungeon into a Tiled world of chunks of 8, as TMX and TMJ: NSGo Game's .world parser reads it, its LoadTiledWorld loads every map at its placement, the chunks' tiles land on the unchunked map's cells exactly once, and the objects map holds every collision shape and marker whole.
func TestTiledChunksWorld(t *testing.T) {
	const size = 8
	m := chunkedDungeon(t)
	for _, ext := range []string{".tmx", ".tmj"} {
		t.Run(ext, func(t *testing.T) {
			files, world, empty, err := m.TiledChunks(size, "level.chunks", "level", ext, "", "../sheet.png")
			if err != nil {
				t.Fatal(err)
			}
			cols, rows := m.ChunkGrid(size)
			if len(empty) != 0 || len(files) != 1+cols*rows {
				t.Fatalf("%d files, %d empty", len(files), len(empty))
			}
			dir := t.TempDir()
			for _, f := range files {
				p := filepath.Join(dir, filepath.FromSlash(f.Name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, f.Data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tw, err := gametilemap.ParseTiledWorld(world)
			if err != nil {
				t.Fatalf("ParseTiledWorld: %v\n%s", err, world)
			}
			if len(tw.Maps) != len(files) || tw.Maps[0].FileName != "level.chunks/level_objects"+ext || tw.Maps[len(files)-1].Width != (m.Width-(cols-1)*size)*16 {
				t.Fatalf("world maps %+v", tw.Maps)
			}
			lw, err := gametilemap.LoadTiledWorld(world, gametilemap.TiledWorldLoader{LoadMap: func(name string) ([]byte, error) {
				return os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			}})
			if err != nil {
				t.Fatal(err)
			}
			seen := make([]int, m.Width*m.Height)
			for i, lv := range lw.Levels {
				gm, err := lv.Load()
				if err != nil {
					t.Fatalf("level %s: %v", lv.FileName, err)
				}
				if i == 0 {
					if len(gm.Layers) != 0 || len(gm.Objects) != 2 || len(gm.Objects[0].Objects) != len(m.Collision) || len(gm.Objects[1].Objects) != len(m.Markers) {
						t.Fatalf("the objects map has %d tile layers and object groups %+v", len(gm.Layers), gm.Objects)
					}
					continue
				}
				x0, y0 := int(gm.Origin.X)/16, int(gm.Origin.Y)/16
				if b := lv.Bounds; int(b.Size.Width) != gm.Width*16 || int(b.Size.Height) != gm.Height*16 {
					t.Fatalf("level %s bounds %+v for a %dx%d map", lv.FileName, b, gm.Width, gm.Height)
				}
				for _, l := range m.Layers {
					gl := gm.Layer(l.Name)
					if gl == nil {
						t.Fatalf("level %s has no layer %s", lv.FileName, l.Name)
					}
					for y := range gm.Height {
						for x := range gm.Width {
							if got, want := gl.Data[y*gm.Width+x], l.Cells[(y0+y)*m.Width+x0+x].GID(); got != want {
								t.Fatalf("level %s layer %s cell %d,%d is %#x, want %#x", lv.FileName, l.Name, x, y, got, want)
							}
							if l.Name == Ground {
								seen[(y0+y)*m.Width+x0+x]++
							}
						}
					}
				}
			}
			for i, n := range seen {
				if n != 1 {
					t.Fatalf("cell %d,%d lies in %d chunks", i%m.Width, i/m.Width, n)
				}
			}
		})
	}
	iso := *m
	iso.Grid.Orientation = Isometric
	if _, _, _, err := iso.TiledChunks(size, "", "level", ".tmx", "", "sheet.png"); err == nil {
		t.Error("an isometric map was chunked")
	}
}

// TestChunksDeterministic writes the same chunks twice, byte for byte.
func TestChunksDeterministic(t *testing.T) {
	a, b := chunkedDungeon(t), chunkedDungeon(t)
	ca, _, err := a.StreamChunks(16)
	if err != nil {
		t.Fatal(err)
	}
	cb, _, err := b.StreamChunks(16)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(ca, cb, func(x, y StreamChunk) bool {
		return x.Layer == y.Layer && x.X == y.X && x.Y == y.Y && bytes.Equal(x.YAML, y.YAML)
	}) {
		t.Error("the stream chunks differ between two runs")
	}
	fa, wa, _, err := a.TiledChunks(16, "c", "level", ".tmx", "", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	fb, wb, _, err := b.TiledChunks(16, "c", "level", ".tmx", "", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wa, wb) || !slices.EqualFunc(fa, fb, func(x, y TiledFile) bool { return x.Name == y.Name && bytes.Equal(x.Data, y.Data) }) {
		t.Error("the Tiled chunks differ between two runs")
	}
}
