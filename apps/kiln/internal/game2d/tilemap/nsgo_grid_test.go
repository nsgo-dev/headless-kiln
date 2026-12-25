package tilemap

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
)

// writeNSGoScene writes m as an NSGo Game scene named name into dir with its YAML tileset, an opaque sheet and, with chunks, the chunk files StreamChunks cuts in chunks.Dir, and returns the scene's path.
func writeNSGoScene(t *testing.T, dir, name string, m *Map, chunks *sceneformat.TilemapChunksDoc) string {
	t.Helper()
	ts := m.Tileset
	sheet := image.NewNRGBA(image.Rect(0, 0, ts.ImageWidth, ts.ImageHeight))
	for i := range sheet.Pix {
		sheet.Pix[i] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	tsData, err := m.NSGoTileset("sheet.png", sheet, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := m.NSGo(name, name+".tileset.yaml", chunks, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"sheet.png": buf.Bytes(), name + ".tileset.yaml": tsData, name + ".scene.yaml": data}
	if chunks != nil {
		cs, _, err := m.StreamChunks(chunks.Size)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			files[chunks.ChunkFile(c.Layer, gametilemap.ChunkCoord{X: c.X, Y: c.Y})] = c.YAML
		}
	}
	for f, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, name+".scene.yaml")
}

// loadSceneMap builds the scene at path through kiln's 2D loader, which runs NSGo Game's sceneformat.Build, and returns the built scene and its one tilemap.
func loadSceneMap(t *testing.T, path string) (*sceneformat.BuiltScene, *gametilemap.Tilemap) {
	t.Helper()
	s, ds, err := scene2d.Load2D(path)
	if err != nil || s.Built2D == nil {
		t.Fatalf("%s does not load: %v %v", path, err, ds)
	}
	var gm *gametilemap.Tilemap
	for _, l := range s.Built2D.Layers {
		if l.Map != nil {
			gm = l.Map
		}
	}
	if gm == nil {
		t.Fatalf("%s built no tilemap", path)
	}
	return s.Built2D, gm
}

// insidePolygon reports whether p lies inside the polygon pts, by the even-odd rule.
func insidePolygon(p [2]float64, pts [][2]float64) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		a, b := pts[i], pts[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// TestNSGoSceneGrids writes a map of every grid as an NSGo Game scene and as a Tiled map, and builds both in NSGo Game, the Tiled map through a scene's tilemap.source: the scene's inline grid has the Tiled map's orientation and the same tile at every cell, laid out the same way up to the offset that starts an isometric map at x 0, the scene's static colliders, built by NSGo Game's BuildPhysics, hold exactly the solid cells' middles, as the Tiled map's collision objects do, and the player marker sits in the middle of its cell.
func TestNSGoSceneGrids(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	for _, tc := range grids() {
		t.Run(fmt.Sprintf("%s-%s-%s", tc.g.Orientation, tc.g.StaggerAxis, tc.g.StaggerIndex), func(t *testing.T) {
			dir := t.TempDir()
			p := randomPlan(rng, 7, 6)
			p.Open[1*7+2] = true
			p.Markers = []PlanMarker{{Kind: "player", X: 2, Y: 1}}
			m := build(t, tc.ts, p, Options{Grid: tc.g, Layers: []string{Ground, Walls, Decor}, Seed: 3})
			scene := writeNSGoScene(t, dir, "level", m, nil)
			tmx, err := m.TMX("", "sheet.png")
			if err != nil {
				t.Fatal(err)
			}
			source := "version: 3\nname: source\nlayers:\n  - name: map\n    space: world\n    tilemap:\n      source: level.tmx\n"
			for f, b := range map[string][]byte{"level.tmx": tmx, "source.scene.yaml": []byte(source)} {
				if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			built, gm := loadSceneMap(t, scene)
			_, ref := loadSceneMap(t, filepath.Join(dir, "source.scene.yaml"))
			if gm.Orientation != ref.Orientation || gm.StaggerAxis != ref.StaggerAxis || gm.StaggerIndex != ref.StaggerIndex || gm.TileWidth != ref.TileWidth || gm.TileHeight != ref.TileHeight || gm.Width != ref.Width || gm.Height != ref.Height {
				t.Fatalf("the scene's grid is %v %v %v %vx%v of %vx%v, the Tiled map's %v %v %v %vx%v of %vx%v", gm.Orientation, gm.StaggerAxis, gm.StaggerIndex, gm.Width, gm.Height, gm.TileWidth, gm.TileHeight, ref.Orientation, ref.StaggerAxis, ref.StaggerIndex, ref.Width, ref.Height, ref.TileWidth, ref.TileHeight)
			}
			if len(gm.Layers) != len(ref.Layers) {
				t.Fatalf("%d tile layers, the Tiled map has %d", len(gm.Layers), len(ref.Layers))
			}
			minX, _, _ := m.sceneBounds()
			for y := range m.Height {
				for x := range m.Width {
					for i := range gm.Layers {
						if got, want := gm.TileAt(i, x, y), ref.TileAt(i, x, y); got != want {
							t.Fatalf("layer %d cell %d,%d is %#x, the Tiled map's %#x", i, x, y, got, want)
						}
					}
					a, b := gm.TileToWorld(x, y), ref.TileToWorld(x, y)
					if math.Abs(float64(a.X-b.X)+minX) > 1e-3 || math.Abs(float64(a.Y-b.Y)) > 1e-3 {
						t.Fatalf("cell %d,%d lies at %v in the scene and %v in the Tiled map, want %v apart", x, y, a, b, -minX)
					}
				}
			}

			ps, err := sceneformat.BuildPhysics(built, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The Tiled map's collision objects, in the frame of its own grid: Tiled keeps an isometric map's objects in a space where every cell is the floor's height square.
			w, h := m.cellSize()
			var tiled [][][2]float64
			for _, o := range ref.ObjectLayer("collision").Objects {
				var pts [][2]float64
				if len(o.Points) > 0 {
					for _, q := range o.WorldPoints() {
						pts = append(pts, [2]float64{float64(q.X), float64(q.Y)})
					}
				} else {
					x0, y0, x1, y1 := float64(o.X), float64(o.Y), float64(o.X+o.Width), float64(o.Y+o.Height)
					pts = [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
				}
				if tc.g.Orientation == Isometric {
					for k, q := range pts {
						u, v := (q[0]-q[1])/h, (q[0]+q[1])/h
						pts[k] = [2]float64{u*w/2 + w/2, v * h / 2}
					}
				}
				tiled = append(tiled, pts)
			}
			for y := range m.Height {
				for x := range m.Width {
					solid := m.Solid[y*m.Width+x]
					c := gm.TileToWorld(x, y)
					if hit := len(ps.World2D.QueryPoint(float32(c.X), float32(c.Y))) > 0; hit != solid {
						t.Errorf("cell %d,%d: the scene's colliders hold its middle %v, solid %v", x, y, hit, solid)
					}
					rc := ref.TileToWorld(x, y)
					hit := false
					for _, pts := range tiled {
						hit = hit || insidePolygon([2]float64{float64(rc.X), float64(rc.Y)}, pts)
					}
					if hit != solid {
						t.Errorf("cell %d,%d: the Tiled map's collision holds its middle %v, solid %v", x, y, hit, solid)
					}
				}
			}

			player := built.Object("player-0")
			if c := gm.TileToWorld(2, 1); player == nil || math.Abs(float64(player.Doc.X)-float64(c.X)) > 1e-3 || math.Abs(float64(player.Doc.Y)-float64(c.Y)) > 1e-3 {
				t.Errorf("the player marker is at %+v, the middle of its cell %v", player, c)
			}
		})
	}
}

// TestNSGoSceneChunks writes a map of every grid as an NSGo Game scene whose grid streams chunks of 4 tiles, builds it in NSGo Game with no game code and moves its camera, with a view one cell across, over every cell, each time from far off the map: the chunk under the view is loaded, and every loaded cell holds the tile of the unchunked scene.
func TestNSGoSceneChunks(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 14))
	for _, tc := range grids() {
		t.Run(fmt.Sprintf("%s-%s-%s", tc.g.Orientation, tc.g.StaggerAxis, tc.g.StaggerIndex), func(t *testing.T) {
			dir := t.TempDir()
			m := build(t, tc.ts, randomPlan(rng, 13, 11), Options{Grid: tc.g, Layers: []string{Ground, Walls}, Seed: 5})
			_, whole := loadSceneMap(t, writeNSGoScene(t, dir, "whole", m, nil))
			chunks := &sceneformat.TilemapChunksDoc{Dir: "level.chunks", Size: 4}
			built, gm := loadSceneMap(t, writeNSGoScene(t, dir, "level", m, chunks))
			if len(built.Layers[0].ChunkStreams) != len(m.Layers) {
				t.Fatalf("%d chunk streams, want one per tile layer", len(built.Layers[0].ChunkStreams))
			}
			w, h := m.cellSize()
			built.Doc.VirtualWidth, built.Doc.VirtualHeight = float32(w), float32(h)
			built.Camera = &sceneformat.CameraDoc{}
			cols, rows := m.ChunkGrid(chunks.Size)
			view := func(x, y float32) {
				built.Camera.X, built.Camera.Y = x, y
				built.Update(0)
				if err := built.LastChunkError(); err != nil {
					t.Fatal(err)
				}
			}
			for y := range m.Height {
				for x := range m.Width {
					// Looking far away first unloads every chunk of the map, so the view on the cell loads what it needs by itself.
					view(-1e5, -1e5)
					for _, l := range gm.Layers {
						for cy := range rows {
							for cx := range cols {
								if l.Chunk(gametilemap.ChunkCoord{X: cx, Y: cy}) != nil {
									t.Fatalf("layer %s keeps chunk %d,%d loaded far from the map", l.Name, cx, cy)
								}
							}
						}
					}
					c := whole.TileToWorld(x, y)
					view(float32(c.X), float32(c.Y))
					if col, row := gm.WorldToTile(core.Point{X: c.X, Y: c.Y}); col != x || row != y {
						t.Fatalf("the view on cell %d,%d is over cell %d,%d of the streamed grid", x, y, col, row)
					}
					want, _, _ := gametilemap.TileToChunk(x, y, chunks.Size)
					for i, l := range gm.Layers {
						if l.Chunk(want) == nil {
							t.Fatalf("layer %s: the view on cell %d,%d has not loaded chunk %v", l.Name, x, y, want)
						}
						for cy := range m.Height {
							for cx := range m.Width {
								coord, _, _ := gametilemap.TileToChunk(cx, cy, chunks.Size)
								if l.Chunk(coord) == nil {
									continue
								}
								if got, wantTile := gm.TileAt(i, cx, cy), whole.TileAt(i, cx, cy); got != wantTile {
									t.Fatalf("layer %s cell %d,%d streams as %#x, the unchunked scene has %#x", l.Name, cx, cy, got, wantTile)
								}
							}
						}
					}
				}
			}
		})
	}
}

// TestNSGoTilesetStaggeredTerrain writes the tileset of a staggered map without a terrain, since NSGo Game's autotiler matches a staggered cell's row and column neighbours rather than the diamonds kiln matches, and keeps it on an isometric map, whose rows and columns are its diamonds' sides.
func TestNSGoTilesetStaggeredTerrain(t *testing.T) {
	p := randomPlan(rand.New(rand.NewPCG(1, 2)), 6, 6)
	for _, g := range []Grid{{Orientation: Isometric}, {Staggered, AxisY, Odd}} {
		m := build(t, isoTileset(tileset.Blob), p, Options{Grid: g})
		_, doc := nsgoGameMap(t, m, erodedSheet(m.Tileset, 0), false)
		terrain := 0
		for _, td := range doc.Tiles {
			if td.Terrain != "" {
				terrain++
			}
		}
		if iso := g.Orientation == Isometric; iso && (len(doc.Terrains) != 1 || terrain == 0) || !iso && (len(doc.Terrains) != 0 || terrain != 0) {
			t.Errorf("%s: %d terrains, %d terrain tiles", g.Orientation, len(doc.Terrains), terrain)
		}
		if len(doc.Tiles) != len(m.Tileset.Masks) {
			t.Errorf("%s: %d tiles, want every tile with its collision shapes", g.Orientation, len(doc.Tiles))
		}
	}
}
