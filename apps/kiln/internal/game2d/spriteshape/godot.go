package spriteshape

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Godot writes the shape as a Godot 4 scene: per spline a Node2D holding a Fill Polygon2D with world-space UVs and texture_repeat on, an Edge Polygon2D per sprite and a Corner Polygon2D per corner sprite, each listing its tiles in polygons so every tile keeps the sprite its segment picked (a textured Line2D repeats one texture along the whole line and has no corner pieces), and a StaticBody2D with a CollisionPolygon2D when closed or a ConcavePolygonShape2D of the chain's segments when open. texture names each texture's file relative to the scene.
func (r *Result) Godot(root string, texture func(int) string) []byte {
	var subs, nodes strings.Builder
	used := map[int]bool{}
	sub := 0
	fmt.Fprintf(&nodes, "[node name=%q type=\"Node2D\"]\n", godotName(root))
	for _, b := range r.Splines {
		name := godotName(b.Name)
		fmt.Fprintf(&nodes, "\n[node name=%q type=\"Node2D\" parent=\".\"]\n", name)
		if f := b.Fill; f != nil {
			used[f.Texture] = true
			uv := make([]Vec, len(f.Points))
			for i, p := range f.Points {
				uv[i] = p.scale(1 / f.Scale)
			}
			fmt.Fprintf(&nodes, "\n[node name=\"Fill\" type=\"Polygon2D\" parent=%q]\n", name)
			fmt.Fprintf(&nodes, "texture_repeat = 2\ntexture = ExtResource(\"tex_%d\")\n", f.Texture)
			fmt.Fprintf(&nodes, "polygon = %s\nuv = %s\n", r.godotPoints(f.Points), r.godotPoints(uv))
		}
		var tiles []Tile
		for _, sg := range b.Segments {
			tiles = append(tiles, sg.Tiles...)
		}
		for _, tex := range textureOrder(len(r.Textures), func(yield func(int)) {
			for _, t := range tiles {
				yield(t.Texture)
			}
		}) {
			used[tex] = true
			var pts []Vec
			var uvs [][2]float64
			var polys []string
			for _, t := range tiles {
				if t.Texture != tex {
					continue
				}
				p, uv := r.tileOutline(t)
				idx := make([]string, len(p))
				for i := range p {
					idx[i] = strconv.Itoa(len(pts) + i)
				}
				pts, uvs = append(pts, p...), append(uvs, uv...)
				polys = append(polys, "PackedInt32Array("+strings.Join(idx, ", ")+")")
			}
			r.godotMesh(&nodes, "Edge_"+godotName(stem(texture(tex))), name, tex, pts, uvs, polys)
		}
		for _, tex := range textureOrder(len(r.Textures), func(yield func(int)) {
			for _, q := range b.Corners {
				yield(q.Texture)
			}
		}) {
			used[tex] = true
			t := r.Textures[tex]
			w, h := float64(t.W), float64(t.H)
			var pts []Vec
			var uvs [][2]float64
			var polys []string
			for _, q := range b.Corners {
				if q.Texture != tex {
					continue
				}
				n := len(pts)
				pts = append(pts, q.P[:]...)
				uvs = append(uvs, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, h}, [2]float64{0, h})
				polys = append(polys, fmt.Sprintf("PackedInt32Array(%d, %d, %d, %d)", n, n+1, n+2, n+3))
			}
			r.godotMesh(&nodes, "Corner_"+godotName(stem(texture(tex))), name, tex, pts, uvs, polys)
		}
		body := name + "/StaticBody2D"
		fmt.Fprintf(&nodes, "\n[node name=\"StaticBody2D\" type=\"StaticBody2D\" parent=%q]\n", name)
		if b.Closed {
			fmt.Fprintf(&nodes, "\n[node name=\"CollisionPolygon2D\" type=\"CollisionPolygon2D\" parent=%q]\n", body)
			fmt.Fprintf(&nodes, "polygon = %s\n", r.godotPoints(b.Collider))
		} else {
			sub++
			var segs []Vec
			for i := 0; i+1 < len(b.Collider); i++ {
				segs = append(segs, b.Collider[i], b.Collider[i+1])
			}
			fmt.Fprintf(&subs, "[sub_resource type=\"ConcavePolygonShape2D\" id=\"shape_%d\"]\nsegments = %s\n\n", sub, r.godotPoints(segs))
			fmt.Fprintf(&nodes, "\n[node name=\"CollisionShape2D\" type=\"CollisionShape2D\" parent=%q]\n", body)
			fmt.Fprintf(&nodes, "shape = SubResource(\"shape_%d\")\n", sub)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n\n", len(used)+sub+1)
	for i := range r.Textures {
		if used[i] {
			fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"tex_%d\"]\n", texture(i), i)
		}
	}
	if len(used) > 0 {
		b.WriteString("\n")
	}
	b.WriteString(subs.String())
	b.WriteString(nodes.String())
	return []byte(b.String())
}

// godotMesh writes one textured Polygon2D of several polygons over shared points.
func (r *Result) godotMesh(b *strings.Builder, name, parent string, tex int, pts []Vec, uvs [][2]float64, polys []string) {
	fmt.Fprintf(b, "\n[node name=%q type=\"Polygon2D\" parent=%q]\n", name, parent)
	fmt.Fprintf(b, "texture = ExtResource(\"tex_%d\")\n", tex)
	fmt.Fprintf(b, "polygon = %s\n", r.godotPoints(pts))
	parts := make([]string, len(uvs))
	for i, v := range uvs {
		parts[i] = fmtNum(v[0]) + ", " + fmtNum(v[1])
	}
	fmt.Fprintf(b, "uv = PackedVector2Array(%s)\n", strings.Join(parts, ", "))
	fmt.Fprintf(b, "polygons = [%s]\n", strings.Join(polys, ", "))
}

// godotPoints writes world points as a PackedVector2Array in pixels, y down.
func (r *Result) godotPoints(pts []Vec) string {
	parts := make([]string, len(pts))
	for i, p := range pts {
		px := r.pixel(p)
		parts[i] = fmtNum(px[0]) + ", " + fmtNum(px[1])
	}
	return "PackedVector2Array(" + strings.Join(parts, ", ") + ")"
}

// textureOrder lists the textures seq yields, each once, by index.
func textureOrder(n int, seq func(yield func(int))) []int {
	seen := make([]bool, n)
	seq(func(i int) { seen[i] = true })
	var out []int
	for i, s := range seen {
		if s {
			out = append(out, i)
		}
	}
	return out
}

func fmtNum(v float64) string {
	s := strconv.FormatFloat(round4(v), 'f', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

func stem(file string) string {
	base := path.Base(file)
	return strings.TrimSuffix(base, path.Ext(base))
}

// godotName replaces the characters Godot refuses in node names.
func godotName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '.', ':', '@', '/', '"', '%':
			return '_'
		}
		return r
	}, s)
	if s == "" {
		return "_"
	}
	return s
}
