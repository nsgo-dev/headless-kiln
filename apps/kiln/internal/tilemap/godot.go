package tilemap

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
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

// Godot writes the map as a Godot 4.3+ scene: a Node2D holding one TileMapLayer per tile layer, painting with the TileSet at tilesetRef (its path from the scene, as kiln tileset -godot writes it), a StaticBody2D "collision" with a rectangle shape per collision rectangle, with nav a NavigationRegion2D over the open cells and, with the decor layer, a "decor" Node2D of Marker2D markers named by kind.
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
	}
	nodes.WriteString("\n[node name=\"collision\" type=\"StaticBody2D\" parent=\".\"]\n")
	for i, r := range m.Collision {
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
		verts, quads := m.navMesh()
		steps++
		subs.WriteString("[sub_resource type=\"NavigationPolygon\" id=\"NavigationPolygon_walkable\"]\nvertices = PackedVector2Array(")
		for i, v := range verts {
			if i > 0 {
				subs.WriteString(", ")
			}
			fmt.Fprintf(&subs, "%s, %s", godotNum(v[0]), godotNum(v[1]))
		}
		// Quads go clockwise on screen, which is counter-clockwise by the signed area Godot's own 2D baker orients its polygons by (TPPL_ORIENTATION_CCW in modules/navigation/2d/nav_mesh_generator_2d.cpp, 4.3-stable).
		subs.WriteString(")\npolygons = Array[PackedInt32Array]([")
		for i, q := range quads {
			if i > 0 {
				subs.WriteString(", ")
			}
			fmt.Fprintf(&subs, "PackedInt32Array(%d, %d, %d, %d)", q[0], q[1], q[2], q[3])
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
