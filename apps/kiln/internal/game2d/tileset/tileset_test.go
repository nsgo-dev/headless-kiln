package tileset

import (
	"encoding/xml"
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestLayoutTileCounts(t *testing.T) {
	for _, tt := range []struct {
		l    Layout
		want int
	}{{Blob, 47}, {WangCorner, 16}, {WangEdge, 16}} {
		tiles := Tiles(tt.l)
		if len(tiles) != tt.want {
			t.Errorf("%s: %d tiles, want %d", tt.l, len(tiles), tt.want)
		}
		seen := map[int]bool{}
		for _, tile := range tiles {
			if seen[tile.Mask] {
				t.Errorf("%s: mask %d twice", tt.l, tile.Mask)
			}
			seen[tile.Mask] = true
		}
	}
	for _, tile := range Tiles(Blob) {
		if ReduceBlob(tile.Mask) != tile.Mask {
			t.Errorf("blob tile %d is not reduced", tile.Mask)
		}
		for k := range 4 {
			if tile.Corners[k] && !(tile.Sides[k] && tile.Sides[(k+1)%4]) {
				t.Errorf("blob tile %d keeps corner %s without both sides", tile.Mask, CornerNames[k])
			}
		}
	}
}

// inset is how far each piece of the test kit pulls the terrain's border in from the cell's side.
const inset = 0.2

// pieceHas is the test kit's footprint in its own space: the terrain eroded by inset where the piece's neighbours are outside, which is what each base piece is by definition.
func pieceHas(p Piece, x, z float64) bool {
	if math.Abs(x) > 0.5 || math.Abs(z) > 0.5 {
		return false
	}
	north := z < -0.5+inset
	east := x > 0.5-inset
	switch p {
	case Edge:
		return !north
	case Outer:
		return !north && !east
	case Inner:
		return !(north && east)
	}
	return true
}

// composedHas reports whether the composed tile covers (x, z), by undoing each placement's move and turn.
func composedHas(ps []Placement, x, z float64) bool {
	for _, p := range ps {
		sx, sz := QuadrantSigns(p.Quadrant)
		if x*sx < 0 || z*sz < 0 {
			continue
		}
		lx, lz := Rotate(x-p.Offset[0], z-p.Offset[1], -p.Rot)
		if pieceHas(p.Piece, lx, lz) {
			return true
		}
	}
	return false
}

// truthHas erodes the terrain map by inset: (x, z) is terrain when every cell the square of half-size inset around it touches is terrain. cell(i, j) says whether the cell i east and j south of the tile is terrain.
func truthHas(cell func(i, j int) bool, x, z float64) bool {
	for _, dx := range []float64{-inset, inset} {
		for _, dz := range []float64{-inset, inset} {
			i := int(math.Floor(x + dx + 0.5))
			j := int(math.Floor(z + dz + 0.5))
			if !cell(i, j) {
				return false
			}
		}
	}
	return true
}

// TestComposeMatchesNeighbours draws every tile of every layout from the four base pieces and holds it to the terrain eroded directly from the neighbours the tile stands for.
func TestComposeMatchesNeighbours(t *testing.T) {
	dirs := [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}
	const n = 40
	for _, l := range Layouts {
		for _, tile := range Tiles(l) {
			cell := func(i, j int) bool {
				if i == 0 && j == 0 {
					return true
				}
				for b, d := range dirs {
					if d[0] == i && d[1] == j {
						return tile.Mask&(1<<b) != 0
					}
				}
				return false
			}
			// A wang-corner tile's terrain lives on the dual grid, the four cells centred on its corners, so it is sampled half a cell over.
			corner := func(i, j int) bool {
				for k, o := range cornerOffsets {
					if int(math.Round(o[0]+0.5)) == i && int(math.Round(o[1]+0.5)) == j {
						return tile.Corners[k]
					}
				}
				return false
			}
			ps := Compose(l, tile)
			bad := 0
			for a := range n {
				for b := range n {
					x := (float64(a)+0.5)/n - 0.5
					z := (float64(b)+0.5)/n - 0.5
					var want bool
					if l == WangCorner {
						want = truthHas(corner, x+0.5, z+0.5)
					} else {
						want = truthHas(cell, x, z)
					}
					if composedHas(ps, x, z) != want {
						bad++
					}
				}
			}
			if bad > 0 {
				t.Errorf("%s tile %d: %d of %d samples differ from its neighbours (placements %+v)", l, tile.Mask, bad, n*n, ps)
			}
		}
	}
}

func TestGodotPeeringBits(t *testing.T) {
	for _, iso := range []bool{false, true} {
		s := Sheet{Layout: Blob, Iso: iso, TileWidth: 64, TileHeight: 48, Columns: 8, Tiles: Tiles(Blob), Image: "ground.png", Terrain: "ground"}
		if !iso {
			s.TileHeight = 64
		}
		out := string(s.Godot())
		if !strings.HasPrefix(out, "[gd_resource type=\"TileSet\"") || !strings.Contains(out, "path=\"ground.png\"") {
			t.Fatalf("iso=%v: unexpected header:\n%.200s", iso, out)
		}
		bits := map[string]map[string]bool{}
		for line := range strings.Lines(out) {
			key, val, ok := strings.Cut(strings.TrimSpace(line), " = ")
			if !ok {
				continue
			}
			cell, bit, ok := strings.Cut(key, "/0/terrains_peering_bit/")
			if !ok {
				continue
			}
			if val != "0" {
				t.Errorf("%s = %s, want 0", key, val)
			}
			if bits[cell] == nil {
				bits[cell] = map[string]bool{}
			}
			bits[cell][bit] = true
		}
		names := [8]string{"top_side", "top_right_corner", "right_side", "bottom_right_corner", "bottom_side", "bottom_left_corner", "left_side", "top_left_corner"}
		if iso {
			names = [8]string{"top_right_side", "right_corner", "bottom_right_side", "bottom_corner", "bottom_left_side", "left_corner", "top_left_side", "top_corner"}
		}
		for i, tile := range s.Tiles {
			col, row := s.Cell(i)
			got := bits[fmt.Sprintf("%d:%d", col, row)]
			for b, name := range names {
				if want := tile.Mask&(1<<b) != 0; got[name] != want {
					t.Errorf("iso=%v tile %d: %s = %v, want %v", iso, tile.Mask, name, got[name], want)
				}
			}
		}
		wantSize := "tile_size = Vector2i(64, 64)"
		if iso {
			wantSize = "tile_size = Vector2i(64, 32)"
			if !strings.Contains(out, "tile_shape = 1") || !strings.Contains(out, "0:0/0/texture_origin = Vector2i(0, 8)") {
				t.Errorf("iso TileSet lacks its shape or texture origin")
			}
		}
		if !strings.Contains(out, wantSize) {
			t.Errorf("iso=%v: missing %q", iso, wantSize)
		}
	}
}

func TestTiledWangsets(t *testing.T) {
	for _, l := range Layouts {
		s := Sheet{Layout: l, TileWidth: 32, TileHeight: 32, Columns: 4, Tiles: Tiles(l), Image: "t.png", ImageWidth: 128, ImageHeight: 384, Terrain: "ground"}
		data, err := s.Tiled()
		if err != nil {
			t.Fatal(err)
		}
		var doc tsx
		if err := xml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v\n%s", l, err, data)
		}
		if doc.TileCount != len(s.Tiles) || len(doc.Wangsets) != 1 || doc.Wangsets[0].Type != TiledType(l) || len(doc.Wangsets[0].Tiles) != len(s.Tiles) {
			t.Fatalf("%s: unexpected tileset %+v", l, doc)
		}
		for i, wt := range doc.Wangsets[0].Tiles {
			tile := s.Tiles[i]
			vals := strings.Split(wt.WangID, ",")
			if wt.TileID != i || len(vals) != 8 {
				t.Fatalf("%s: wangtile %d = %+v", l, i, wt)
			}
			for d := range 4 {
				side, corner := vals[2*d], vals[2*d+1]
				wantSide, wantCorner := "2", "2"
				if tile.Sides[d] {
					wantSide = "1"
				}
				if tile.Corners[d] {
					wantCorner = "1"
				}
				if l == WangCorner {
					wantSide = "0"
				}
				if l == WangEdge {
					wantCorner = "0"
				}
				if side != wantSide || corner != wantCorner {
					t.Errorf("%s tile %d: %s/%s = %s/%s, want %s/%s", l, tile.Mask, SideNames[d], CornerNames[d], side, corner, wantSide, wantCorner)
				}
			}
		}
	}
}
