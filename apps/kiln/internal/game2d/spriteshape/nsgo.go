package spriteshape

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// nsgoSceneVersion is the NSGo Game scene format version NSGo writes.
const nsgoSceneVersion = 3

// pixel turns a world point into pixels from the world origin, y down, as NSGo Game and Godot lay out 2D scenes.
func (r *Result) pixel(p Vec) [2]float64 {
	return [2]float64{round4(p[0] * r.PixelsPerUnit), round4(-p[1] * r.PixelsPerUnit)}
}

func round4(v float64) float64 {
	v = math.Round(v*1e4) / 1e4
	if v == 0 {
		return 0
	}
	return v
}

// NSGo writes the shape as an NSGo Game 2D scene: a "shape" layer of polygon2d objects (each fill tiled by its derived UVs, each edge tile and corner with explicit UVs, as polygon2d takes one outline per object) and a "collision" layer of static segment colliders along each collider outline, as collider2d has no polygon or chain shape (https://github.com/nsgo-dev/nsgo-game/issues/4116). Both layers sit at the offset that brings the shape's bounds to the scene's top left. texture names each texture's path from the project root.
func (r *Result) NSGo(name string, texture func(int) string) ([]byte, error) {
	ox, oy := float32(round4(-r.Min[0]*r.PixelsPerUnit)), float32(round4(r.Max[1]*r.PixelsPerUnit))
	shape := sceneformat.LayerDoc{Name: "shape", Space: sceneformat.SpaceWorld}
	col := sceneformat.LayerDoc{Name: "collision", Space: sceneformat.SpaceWorld, Order: 1}
	poly := func(id string, pts []Vec, uv [][2]float64, tex int, scale float64) {
		c := map[string]any{"version": 1, "points": r.pixels(pts), "texture": texture(tex)}
		if uv != nil {
			c["uv"] = uv
		}
		if scale != 0 && scale != 1 {
			c["textureScale"] = scale
		}
		shape.Objects = append(shape.Objects, sceneformat.ObjectDoc{ID: id, X: ox, Y: oy, Components: map[string]any{sceneformat.Polygon2DComponentName: c}})
	}
	for _, b := range r.Splines {
		if f := b.Fill; f != nil {
			poly(b.Name+"-fill", f.Points, nil, f.Texture, f.Scale)
		}
		n := 0
		for _, sg := range b.Segments {
			for _, t := range sg.Tiles {
				pts, uv := r.tileOutline(t)
				poly(fmt.Sprintf("%s-edge-%d", b.Name, n), pts, uv, t.Texture, 0)
				n++
			}
		}
		for i, q := range b.Corners {
			t := r.Textures[q.Texture]
			w, h := float64(t.W), float64(t.H)
			poly(fmt.Sprintf("%s-corner-%d", b.Name, i), q.P[:], [][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}}, q.Texture, 0)
		}
		px := r.pixels(b.Collider)
		segs := len(px)
		if !b.Closed {
			segs--
		}
		for i := range segs {
			a, c := px[i], px[(i+1)%len(px)]
			col.Objects = append(col.Objects, sceneformat.ObjectDoc{
				ID: fmt.Sprintf("%s-collider-%d", b.Name, i), X: ox, Y: oy,
				Components: map[string]any{
					sceneformat.Body2DComponentName:     map[string]any{"version": 1, "kind": "static"},
					sceneformat.Collider2DComponentName: map[string]any{"version": 1, "shape": "segment", "x1": a[0], "y1": a[1], "x2": c[0], "y2": c[1]},
				},
			})
		}
	}
	doc := &sceneformat.SceneDoc{
		Version: nsgoSceneVersion, Name: name,
		VirtualWidth:  float32(math.Ceil((r.Max[0] - r.Min[0]) * r.PixelsPerUnit)),
		VirtualHeight: float32(math.Ceil((r.Max[1] - r.Min[1]) * r.PixelsPerUnit)),
		Layers:        []sceneformat.LayerDoc{shape, col},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("spriteshape: scene: %w", err)
	}
	return data, nil
}

func (r *Result) pixels(pts []Vec) [][2]float64 {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = r.pixel(p)
	}
	return out
}

// tileOutline is a tile's strip as one polygon, outer side forward and inner side back, with its UVs in the sprite's pixels.
func (r *Result) tileOutline(t Tile) ([]Vec, [][2]float64) {
	tex := r.Textures[t.Texture]
	w, h := float64(tex.W), float64(tex.H)
	n := len(t.Outer)
	pts := make([]Vec, 0, 2*n)
	uv := make([][2]float64, 0, 2*n)
	for i := range n {
		pts = append(pts, t.Outer[i])
		uv = append(uv, [2]float64{round4(t.U[i] * w), 0})
	}
	for i := n - 1; i >= 0; i-- {
		pts = append(pts, t.Inner[i])
		uv = append(uv, [2]float64{round4(t.U[i] * w), h})
	}
	return pts, uv
}
