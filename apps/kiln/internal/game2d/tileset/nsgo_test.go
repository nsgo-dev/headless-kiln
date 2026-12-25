package tileset

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// ledgeSheet is a blob sheet of 16-pixel tiles, four to a row, each opaque in its lower half only.
func ledgeSheet() (Sheet, *image.NRGBA) {
	tiles := Tiles(Blob)
	s := Sheet{Layout: Blob, TileWidth: 16, TileHeight: 16, Columns: 4, Tiles: tiles, Image: "t.png", ImageWidth: 64, ImageHeight: 16 * ((len(tiles) + 3) / 4), Terrain: "stone", OneWay: true}
	img := image.NewNRGBA(image.Rect(0, 0, s.ImageWidth, s.ImageHeight))
	for y := range s.ImageHeight {
		if y%16 < 8 {
			continue
		}
		for x := range s.ImageWidth {
			img.Pix[img.PixOffset(x, y)+3] = 255
		}
	}
	return s, img
}

// TestTiledCollisionObjects writes the sheet's traced shapes into the Tiled tileset and loads a map of it with NSGo Game's Tiled loader: every tile collides through its half-tile polygon, and the ledges, and only they, are one-way.
func TestTiledCollisionObjects(t *testing.T) {
	s, img := ledgeSheet()
	var err error
	if s.Shapes, err = TraceShapes(img, 16, 16, 4, len(s.Tiles)); err != nil {
		t.Fatal(err)
	}
	tsx, err := s.Tiled()
	if err != nil {
		t.Fatal(err)
	}
	tmx := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" orientation="orthogonal" renderorder="right-down" width="1" height="1" tilewidth="16" tileheight="16" infinite="0">
 <tileset firstgid="1" source="t.tsx"/>
 <layer id="1" name="ground" width="1" height="1"><data encoding="csv">1</data></layer>
</map>`)
	m, err := gametilemap.LoadTiled(tmx, gametilemap.TilesetLoader{LoadTileset: func(string) ([]byte, error) { return tsx, nil }})
	if err != nil {
		t.Fatalf("%v\n%s", err, tsx)
	}
	for i, tile := range s.Tiles {
		gid := uint32(i + 1)
		shapes := m.TileShapes(gid)
		if len(shapes) != 1 || len(shapes[0].Points) != 4 {
			t.Fatalf("tile %d: shapes %+v", i, shapes)
		}
		for _, p := range shapes[0].Points {
			if p.Y != 8 && p.Y != 16 {
				t.Fatalf("tile %d: point %v is off the lower half", i, p)
			}
		}
		ledge := tile.Mask&(BitN|BitS) == 0
		if got := m.Flags(gid)&gametilemap.TileOneWay != 0; got != ledge {
			t.Errorf("tile %d (mask %d): one-way %v, want %v", i, tile.Mask, got, ledge)
		}
	}
}

// TestNSGoTilesetDoc checks the version 2 tileset of the sheet: it encodes and parses back, every tile is on the collision layer, once, and on the blob terrain, which extends past the map's edge, and ledges are one-way on the collision layer.
func TestNSGoTilesetDoc(t *testing.T) {
	s, img := ledgeSheet()
	shapes, err := TraceShapes(img, 16, 16, 4, len(s.Tiles))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := NSGoTileset(NSGoSpec{Name: "stone", Layout: Blob, Image: "tiles/t.png", TileWidth: 16, TileHeight: 16, Columns: 4, Masks: s.SheetMasks(), Shapes: shapes, OneWay: true})
	if err != nil {
		t.Fatal(err)
	}
	data, err := gametilemap.EncodeTileset(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := gametilemap.ParseTileset(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(back.Tiles) != len(s.Tiles) || len(back.Terrains) != 1 || back.Terrains[0].Mode != "blob" || back.Terrains[0].Edge != "extend" || len(back.NavigationLayers) != 0 {
		t.Fatalf("tileset: %d tiles, terrains %+v, navigation %+v", len(back.Tiles), back.Terrains, back.NavigationLayers)
	}
	for i, td := range back.Tiles {
		ph, ok := td.Physics[NSGoPhysicsLayer]
		ledge := OneWayLedge(Blob, s.Tiles[i].Mask)
		if !ok || len(ph.Shapes) != 1 || ph.OneWay != ledge || td.OneWay || len(td.Shapes) != 0 || td.Terrain != "stone" {
			t.Fatalf("tile %d: %+v", i, td)
		}
	}
}

// TestNSGoTilesetCornerTerrain writes a wang-corner sheet as a corner terrain and autotiles a 2x2 block in the top left of a 3x3 map with it: each cell gets the tile whose corners are those the four cells around them fill, the cells past the map's edge counting as the terrain.
func TestNSGoTilesetCornerTerrain(t *testing.T) {
	sheet := Sheet{Layout: WangCorner, Tiles: Tiles(WangCorner)}
	doc, err := NSGoTileset(NSGoSpec{Name: "stone", Layout: WangCorner, Image: "t.png", TileWidth: 16, TileHeight: 16, Columns: 4, Masks: sheet.SheetMasks()})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Terrains) != 1 || doc.Terrains[0].Mode != "corner" || doc.Terrains[0].Edge != "extend" || len(doc.Tiles) != 15 {
		t.Fatalf("terrains %+v, %d tiles", doc.Terrains, len(doc.Tiles))
	}
	m := gametilemap.New(3, 3, 16, 16)
	if _, err := m.AddTilesetDoc(doc, 1, gametilemap.TilesetAssets{}); err != nil {
		t.Fatal(err)
	}
	// tileOf is the GID of the sheet's tile with kiln corner mask mask (NE=1, SE=2, SW=4, NW=8).
	tileOf := func(mask int) uint32 { return uint32(slices.Index(sheet.SheetMasks(), mask) + 1) }
	full := tileOf(15)
	m.Layers = append(m.Layers, gametilemap.NewTileLayer("ground", 3, 3, []uint32{full, full, 0, full, full, 0, 0, 0, 0}))
	if !m.ApplyTerrain(0, "stone") {
		t.Fatal("ApplyTerrain found no terrain")
	}
	want := []uint32{tileOf(15), tileOf(4 | 8), 0, tileOf(1 | 8), tileOf(8), 0, 0, 0, 0}
	if got := m.Layers[0].Data; !slices.Equal(got, want) {
		t.Fatalf("autotiled %v, want %v", got, want)
	}
}

// TestNSGoTilesetNavigationIslands writes a top-down tile of two walkable islands, bakes a one-tile map of it through NSGo Game's navbake and finds both islands in the navigation mesh.
func TestNSGoTilesetNavigationIslands(t *testing.T) {
	rect := func(x0, x1 float64) [][2]float64 { return [][2]float64{{x0, 0}, {x1, 0}, {x1, 16}, {x0, 16}} }
	doc, err := NSGoTileset(NSGoSpec{Name: "stone", Layout: Blob, Image: "t.png", TileWidth: 16, TileHeight: 16, Columns: 1, Masks: []int{0}, Shapes: [][][][2]float64{{rect(0, 5), rect(10, 16)}}, TopDown: true})
	if err != nil {
		t.Fatal(err)
	}
	if nav := doc.Tiles[0].Navigation[NSGoNavigationLayer]; len(nav.Polygons) != 2 || nav.Polygon != nil {
		t.Fatalf("navigation %+v", nav)
	}
	m := gametilemap.New(1, 1, 16, 16)
	if _, err := m.AddTilesetDoc(doc, 1, gametilemap.TilesetAssets{}); err != nil {
		t.Fatal(err)
	}
	m.Layers = append(m.Layers, gametilemap.NewTileLayer("ground", 1, 1, []uint32{1}))
	src, err := navbake.FromTilemapLayersOptions(m, navbake.TilemapLayersOptions{MapLayers: []string{"ground"}})
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := navbake.Bake(src, navbake.Agent{Name: "a"}, navbake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	nm := mesh.NavMesh()
	var left, right float64
	for i := range nm.PolygonCount() {
		p := nm.Polygon(i)
		a := 0.0
		for k, v := range p {
			w := p[(k+1)%len(p)]
			a += float64(v.X)*float64(w.Y) - float64(w.X)*float64(v.Y)
		}
		if p[0].X < 8 {
			left += math.Abs(a / 2)
		} else {
			right += math.Abs(a / 2)
		}
	}
	if math.Abs(left-80) > 0.5 || math.Abs(right-96) > 0.5 {
		t.Fatalf("navigation mesh covers %v of the left island's 80 and %v of the right island's 96", left, right)
	}
}

// TestNSGoTilesetNamesWeightsAnimations writes a variant beside the open-terrain tile and an animated tile and parses them back: names and weights land on their tiles, the variant and the frame tile stay out of the terrain, and the animation lists its frames with their duration.
func TestNSGoTilesetNamesWeightsAnimations(t *testing.T) {
	s, _ := ledgeSheet()
	masks := append(s.SheetMasks(), -1, -1)
	n := len(s.Tiles)
	names := make([]string, n+1)
	names[n-1], names[n] = "center", "center-flowers"
	doc, err := NSGoTileset(NSGoSpec{
		Name: "stone", Layout: Blob, Image: "t.png", TileWidth: 16, TileHeight: 16, Columns: 4, Masks: masks,
		Names: names, Weights: map[int]float64{n - 1: 3, n: 0.5}, Animations: map[int][]int{0: {0, n + 1}}, FrameDuration: 250 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := gametilemap.EncodeTileset(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := gametilemap.ParseTileset(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	byID := map[int]gametilemap.TileDoc{}
	for _, td := range back.Tiles {
		byID[td.ID] = td
	}
	if c := byID[n-1]; c.Name != "center" || c.Weight == nil || *c.Weight != 3 || c.Terrain != "stone" {
		t.Errorf("center tile: %+v", c)
	}
	if v := byID[n]; v.Name != "center-flowers" || v.Weight == nil || *v.Weight != 0.5 || v.Terrain != "" {
		t.Errorf("variant: %+v", v)
	}
	if a := byID[0].Animation; len(a) != 2 || a[0] != (gametilemap.TileFrameDoc{Tile: 0, Duration: 250 * time.Millisecond}) || a[1].Tile != n+1 {
		t.Errorf("animation: %+v", a)
	}
	if _, ok := byID[n+1]; ok || back.TileCount != n+2 {
		t.Errorf("frame tile listed or tile count %d", back.TileCount)
	}
}
