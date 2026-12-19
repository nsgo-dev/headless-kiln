package tilemap

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// Godot 4's alternative tile flags for a flipped or transposed cell, which TileMapLayer accepts on any tile without the TileSet declaring the alternative (TileSetAtlasSource::TRANSFORM_FLIP_H, FLIP_V and TRANSPOSE in scene/resources/2d/tile_set.h; has_alternative_tile strips them, tile_set.cpp, 4.3-stable).
const (
	godotFlipH     = 1 << 12
	godotFlipV     = 1 << 13
	godotTranspose = 1 << 14
)

// GodotTileData encodes a tile layer as a TileMapLayer's tile_map_data: a little-endian uint16 format, 0, then twelve bytes per cell, its int16 x and y and uint16 source, atlas column, atlas row and alternative tile (TileMapLayer::get_tile_map_data_as_array and set_tile_map_data_from_array in scene/2d/tile_map_layer.cpp, 4.3-stable). Every tile comes from source 0, the atlas kiln tileset -godot writes; a flip is the alternative's transform flags, which mean what Tiled's do.
func (m *Map) GodotTileData(l TileLayer) []byte {
	out := make([]byte, 2, 2+12*len(l.Cells))
	for i, c := range l.Cells {
		if c.Empty() {
			continue
		}
		col, row := m.Tileset.Coords(c.Tile)
		alt := 0
		if c.FlipH {
			alt |= godotFlipH
		}
		if c.FlipV {
			alt |= godotFlipV
		}
		if c.FlipD {
			alt |= godotTranspose
		}
		for _, v := range []int{i % m.Width, i / m.Width, 0, col, row, alt} {
			out = binary.LittleEndian.AppendUint16(out, uint16(v))
		}
	}
	return out
}

func godotNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// godotPoints writes pts as the numbers of a PackedVector2Array.
func godotPoints(b *bytes.Buffer, pts [][2]float64) {
	for i, p := range pts {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%s, %s", godotNum(p[0]), godotNum(p[1]))
	}
}

// Godot writes the map as a Godot 4.3+ scene: a Node2D holding one TileMapLayer per tile layer, painting with the TileSet at tilesetRef (its path from the scene: kiln tileset -godot's for an orthogonal map without occluders, else GodotTileSet's), a StaticBody2D "collision" with a rectangle shape per collision rectangle of an orthogonal map or a CollisionPolygon2D per collision shape of another, with nav a NavigationRegion2D over the open cells and, with the decor layer, a "decor" Node2D of Marker2D markers named by kind. With occluders the ground layer casts no shadows, since the floor's tiles may be the walls'.
func (m *Map) Godot(name, tilesetRef string, nav bool) []byte {
	var subs, nodes bytes.Buffer
	steps := 2
	shapes := map[[2]float64]string{}
	fmt.Fprintf(&nodes, "[node name=%q type=\"Node2D\"]\n", name)
	for _, l := range m.Layers {
		fmt.Fprintf(&nodes, "\n[node name=%q type=\"TileMapLayer\" parent=\".\"]\n", l.Name)
		nodes.WriteString("tile_map_data = PackedByteArray(")
		for i, b := range m.GodotTileData(l) {
			if i > 0 {
				nodes.WriteString(", ")
			}
			nodes.WriteString(strconv.Itoa(int(b)))
		}
		nodes.WriteString(")\ntile_set = ExtResource(\"1_tileset\")\n")
		if m.Occluders != nil && l.Name == Ground {
			nodes.WriteString("occlusion_enabled = false\n")
		}
	}
	nodes.WriteString("\n[node name=\"collision\" type=\"StaticBody2D\" parent=\".\"]\n")
	for i, r := range m.Collision {
		if m.Grid.Orientation != Orthogonal {
			fmt.Fprintf(&nodes, "\n[node name=\"solid_%d\" type=\"CollisionPolygon2D\" parent=\"collision\"]\npolygon = PackedVector2Array(", i)
			godotPoints(&nodes, m.CollisionPolygon(r))
			nodes.WriteString(")\n")
			continue
		}
		x, y, w, h := m.rectPixels(r)
		key := [2]float64{w, h}
		id, ok := shapes[key]
		if !ok {
			id = fmt.Sprintf("RectangleShape2D_%sx%s", godotNum(w), godotNum(h))
			shapes[key] = id
			steps++
			fmt.Fprintf(&subs, "[sub_resource type=\"RectangleShape2D\" id=%q]\nsize = Vector2(%s, %s)\n\n", id, godotNum(w), godotNum(h))
		}
		fmt.Fprintf(&nodes, "\n[node name=\"solid_%d\" type=\"CollisionShape2D\" parent=\"collision\"]\nposition = Vector2(%s, %s)\nshape = SubResource(%q)\n", i, godotNum(x+w/2), godotNum(y+h/2), id)
	}
	if nav {
		verts, polys := m.navMesh()
		steps++
		subs.WriteString("[sub_resource type=\"NavigationPolygon\" id=\"NavigationPolygon_walkable\"]\nvertices = PackedVector2Array(")
		godotPoints(&subs, verts)
		// Polygons go clockwise on screen, which is counter-clockwise by the signed area Godot's own 2D baker orients its polygons by (TPPL_ORIENTATION_CCW in modules/navigation/2d/nav_mesh_generator_2d.cpp, 4.3-stable).
		subs.WriteString(")\npolygons = Array[PackedInt32Array]([")
		for i, q := range polys {
			if i > 0 {
				subs.WriteString(", ")
			}
			subs.WriteString("PackedInt32Array(")
			for j, v := range q {
				if j > 0 {
					subs.WriteString(", ")
				}
				subs.WriteString(strconv.Itoa(v))
			}
			subs.WriteString(")")
		}
		subs.WriteString("])\n\n")
		nodes.WriteString("\n[node name=\"navigation\" type=\"NavigationRegion2D\" parent=\".\"]\nnavigation_polygon = SubResource(\"NavigationPolygon_walkable\")\n")
	}
	if m.Decor {
		nodes.WriteString("\n[node name=\"decor\" type=\"Node2D\" parent=\".\"]\n")
		seen := map[string]int{}
		for _, mk := range m.Markers {
			fmt.Fprintf(&nodes, "\n[node name=\"%s_%d\" type=\"Marker2D\" parent=\"decor\"]\nposition = Vector2(%s, %s)\n", mk.Kind, seen[mk.Kind], godotNum(mk.X), godotNum(mk.Y))
			seen[mk.Kind]++
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n\n", steps)
	fmt.Fprintf(&b, "[ext_resource type=\"TileSet\" path=%q id=\"1_tileset\"]\n\n", tilesetRef)
	b.Write(subs.Bytes())
	b.Write(nodes.Bytes())
	return b.Bytes()
}

// Godot 4's TileSet layouts (TileSet::TileShape, TileLayout and TileOffsetAxis in scene/resources/2d/tile_set.h, 4.3-stable).
const (
	godotShapeIsometric = 1
	godotShapeHexagon   = 3
	// godotLayoutStackedOffset shifts the even rows (or columns) instead of the odd ones; godotLayoutDiamondDown runs x down-right and y down-left, as a Tiled isometric map does.
	godotLayoutStackedOffset = 1
	godotLayoutDiamondDown   = 5
	godotOffsetVertical      = 1
	// godotTerrainSides is the terrain mode matching sides only (TileSet::TERRAIN_MODE_MATCH_SIDES).
	godotTerrainSides = 2
)

// GodotGrid is the map's grid as a Godot 4 TileSet's tile_shape, tile_layout and tile_offset_axis, under which TileMapLayer places each cell where Tiled does.
func (m *Map) GodotGrid() (shape, layout, axis int) {
	g := m.Grid
	switch g.Orientation {
	case Isometric:
		return godotShapeIsometric, godotLayoutDiamondDown, 0
	case Staggered, Hexagonal:
		shape = godotShapeIsometric
		if g.Orientation == Hexagonal {
			shape = godotShapeHexagon
		}
		if g.StaggerIndex == Even {
			layout = godotLayoutStackedOffset
		}
		if g.StaggerAxis == AxisX {
			axis = godotOffsetVertical
		}
		return shape, layout, axis
	}
	return 0, 0, 0
}

// godotHexSides are Godot's terrain peering bits of a hexagon's sides by Hex mask bit.
var godotHexSides = map[Shape][6]string{
	HexPointy: {"top_right_side", "right_side", "bottom_right_side", "bottom_left_side", "left_side", "top_left_side"},
	HexFlat:   {"top_side", "top_right_side", "bottom_right_side", "bottom_side", "bottom_left_side", "top_left_side"},
}

// godotPeering is the peering bits of tile id that are the terrain, false for a tile that takes no part.
func (m *Map) godotPeering(id int) (bits []string, ok bool) {
	ts := m.Tileset
	mask := ts.Masks[id]
	if mask < 0 {
		return nil, false
	}
	if ts.Layout == Hex {
		for k, name := range godotHexSides[ts.Shape] {
			if mask&(1<<k) != 0 {
				bits = append(bits, name)
			}
		}
		return bits, true
	}
	sh := tileset.Sheet{Layout: ts.Layout, Iso: ts.Shape == Iso}
	i := slices.IndexFunc(tileset.Tiles(ts.Layout), func(t tileset.Tile) bool { return t.Mask == mask })
	if i < 0 {
		return nil, false
	}
	t := tileset.Tiles(ts.Layout)[i]
	if t.Empty(ts.Layout) {
		return nil, false
	}
	return sh.GodotPeering(t), true
}

// GodotTileSet writes the TileSet the map's Godot scene paints with when kiln tileset -godot's will not do, the sheet at imageRef (its path from the TileSet): the tileset's sheet as one atlas source laid out as the map's grid (GodotGrid), each tile lifted so its floor fills its cell, one terrain set autotiling it as kiln tileset -godot writes it, and with occluders occlusion layer 0, each walls tile casting its occluder (Godot 4.3's single occluder polygon per tile, which later versions read too).
func (m *Map) GodotTileSet(imageRef string) []byte {
	ts := m.Tileset
	var subs, atlas bytes.Buffer
	occ := slices.Sorted(maps.Keys(m.Occluders))
	for _, id := range occ {
		fmt.Fprintf(&subs, "[sub_resource type=\"OccluderPolygon2D\" id=\"OccluderPolygon2D_%d\"]\npolygon = PackedVector2Array(", id)
		godotPoints(&subs, m.Occluders[id])
		subs.WriteString(")\n\n")
	}
	atlas.WriteString("[sub_resource type=\"TileSetAtlasSource\" id=\"TileSetAtlasSource_kiln\"]\ntexture = ExtResource(\"1_sheet\")\n")
	fmt.Fprintf(&atlas, "texture_region_size = Vector2i(%d, %d)\n", ts.TileWidth, ts.TileHeight)
	// Godot centres a tile's texture on its cell; the origin lifts the texture so the floor at the bottom of the image lands there.
	originY := ts.TileHeight/2 - ts.FloorHeight/2
	mode := tileset.GodotMode(ts.Layout)
	if ts.Layout == Hex {
		mode = godotTerrainSides
	}
	for id := range ts.TileCount {
		col, row := ts.Coords(id)
		key := fmt.Sprintf("%d:%d/0", col, row)
		fmt.Fprintf(&atlas, "%s = 0\n", key)
		if originY != 0 {
			fmt.Fprintf(&atlas, "%s/texture_origin = Vector2i(0, %d)\n", key, originY)
		}
		if _, ok := m.Occluders[id]; ok {
			fmt.Fprintf(&atlas, "%s/occlusion_layer_0/polygon = SubResource(\"OccluderPolygon2D_%d\")\n", key, id)
		}
		bits, ok := m.godotPeering(id)
		if !ok {
			continue
		}
		fmt.Fprintf(&atlas, "%s/terrain_set = 0\n%s/terrain = 0\n", key, key)
		for _, bit := range bits {
			fmt.Fprintf(&atlas, "%s/terrains_peering_bit/%s = 0\n", key, bit)
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "[gd_resource type=\"TileSet\" load_steps=%d format=3]\n\n", 3+len(occ))
	fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"1_sheet\"]\n\n", imageRef)
	b.Write(subs.Bytes())
	b.Write(atlas.Bytes())
	b.WriteString("\n[resource]\n")
	shape, layout, axis := m.GodotGrid()
	if shape != 0 {
		fmt.Fprintf(&b, "tile_shape = %d\n", shape)
	}
	if layout != 0 {
		fmt.Fprintf(&b, "tile_layout = %d\n", layout)
	}
	if axis != 0 {
		fmt.Fprintf(&b, "tile_offset_axis = %d\n", axis)
	}
	fmt.Fprintf(&b, "tile_size = Vector2i(%d, %d)\n", ts.TileWidth, ts.FloorHeight)
	if len(occ) > 0 {
		b.WriteString("occlusion_layer_0/light_mask = 1\n")
	}
	fmt.Fprintf(&b, "terrain_set_0/mode = %d\n", mode)
	fmt.Fprintf(&b, "terrain_set_0/terrain_0/name = %q\n", ts.Name)
	b.WriteString("terrain_set_0/terrain_0/color = Color(0.36, 0.62, 0.25, 1)\n")
	b.WriteString("sources/0 = SubResource(\"TileSetAtlasSource_kiln\")\n")
	return b.Bytes()
}
