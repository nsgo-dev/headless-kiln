package scenemesh

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// toonFaceShadow moves the face parts, whose material names face names, into a face texture laid out for a face shadow map and gives them the map in their occlusion texture at strength 0, for a head h facing its facing and a face look whose darkest band ends at N·L th. It returns false, changing nothing, when a face part has no UVs, a UV transform or a base colour texture without an image.
func InternalToonFaceShadow(b *scenemodel.Built, face map[string]bool, h scenefbx.ToonHeadShape, th float32) (scenefbx.ToonFaceShadow, bool) {
	var refs []scenefbx.ToonFaceRef
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !face[p.Material.Name] || len(p.Mesh.Indices) == 0 {
				continue
			}
			t := p.Material.BaseColorTexture
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) || t == nil || t.Image == nil || !sceneuvsets.Plain(&p.Material, sceneuvsets.BaseColor) {
				return scenefbx.ToonFaceShadow{}, false
			}
			refs = append(refs, scenefbx.ToonFaceRef{D: d, Pi: pi})
		}
	}
	if len(refs) == 0 {
		return scenefbx.ToonFaceShadow{}, false
	}
	isFace := func(p *scenemodel.Part) bool {
		return slices.ContainsFunc(refs, func(r scenefbx.ToonFaceRef) bool { return &r.D.Parts[r.Pi] == p })
	}
	// The UV area each texture's parts and its face parts map.
	area, faceArea := map[*scenemodel.Texture]float64{}, map[*scenemodel.Texture]float64{}
	var texOrder []*scenemodel.Texture
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			t := p.Material.BaseColorTexture
			if t == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				continue
			}
			a := scenefbx.UvArea(p.Mesh)
			if _, ok := area[t]; !ok {
				texOrder = append(texOrder, t)
			}
			area[t] += a
			if isFace(p) {
				faceArea[t] += a
			}
		}
	}
	// The blocks: whole face textures first, stacked, then the face's charts of the textures it shares.
	var rects []*scenefbx.FaceShadowRect
	L := 0
	whole := map[*scenemodel.Texture]bool{}
	for _, t := range texOrder {
		if faceArea[t] > 0 && faceArea[t] >= scenefbx.ToonFaceShadowWhole*area[t] {
			bd := t.Image.Bounds()
			whole[t] = true
			rects = append(rects, &scenefbx.FaceShadowRect{Src: t, W: bd.Dx(), H: bd.Dy(), Whole: true, SrcW: bd.Dx(), SrcH: bd.Dy()})
			L = max(L, bd.Dx())
		}
	}
	var charts []*scenefbx.FaceShadowRect
	chartArea := 0
	for _, r := range refs {
		p := &r.D.Parts[r.Pi]
		t := p.Material.BaseColorTexture
		if whole[t] {
			continue
		}
		bd := t.Image.Bounds()
		for _, vs := range scenefbx.VertexCharts(p.Mesh) {
			x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for _, v := range vs {
				uv := p.Mesh.UVs[v]
				x, y := float64(uv.X)*float64(bd.Dx()), float64(uv.Y)*float64(bd.Dy())
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
			c := &scenefbx.FaceShadowRect{Src: t, Chart: vs, Ref: r, SrcW: bd.Dx(), SrcH: bd.Dy()}
			c.X, c.Y = int(math.Floor(x0))-scenefbx.ToonFaceShadowMargin, int(math.Floor(y0))-scenefbx.ToonFaceShadowMargin
			c.W, c.H = int(math.Ceil(x1))+scenefbx.ToonFaceShadowMargin-c.X, int(math.Ceil(y1))+scenefbx.ToonFaceShadowMargin-c.Y
			charts = append(charts, c)
			chartArea += c.W * c.H
		}
	}
	if L == 0 {
		L = 256
		for L*L < chartArea*3/2 {
			L *= 2
		}
	}
	for _, c := range charts {
		L = max(L, c.W)
	}
	// Whole textures stack down the left half; charts follow on shelves, tallest first.
	H := 0
	for _, r := range rects {
		r.Ox, r.Oy = 0, H
		H += r.H
	}
	slices.SortStableFunc(charts, func(a, c *scenefbx.FaceShadowRect) int { return c.H - a.H })
	x, shelf := 0, 0
	for _, c := range charts {
		if x+c.W > L {
			H += shelf
			x, shelf = 0, 0
		}
		c.Ox, c.Oy = x, H
		x += c.W
		shelf = max(shelf, c.H)
	}
	H += shelf
	rects = append(rects, charts...)
	W := 2 * L

	// The face texture: each block's texels copied as they are, on the mean colour of the face.
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	srcs := map[*scenemodel.Texture]*image.NRGBA{}
	srcOf := func(t *scenemodel.Texture) *image.NRGBA {
		s, ok := srcs[t]
		if !ok {
			s = scenefbx.ToNRGBA(t.Image)
			srcs[t] = s
		}
		return s
	}
	var sum [4]float64
	n := 0
	for _, r := range rects {
		s := srcOf(r.Src)
		for y := range r.H {
			for x := range r.W {
				sx, sy := ((r.X+x)%r.SrcW+r.SrcW)%r.SrcW, ((r.Y+y)%r.SrcH+r.SrcH)%r.SrcH
				so, do := s.PixOffset(sx+s.Rect.Min.X, sy+s.Rect.Min.Y), img.PixOffset(r.Ox+x, r.Oy+y)
				copy(img.Pix[do:do+4], s.Pix[so:so+4])
				for k := range 4 {
					sum[k] += float64(s.Pix[so+k])
				}
				n++
			}
		}
	}
	filled := make([]bool, W*H)
	for _, r := range rects {
		for y := range r.H {
			for x := range r.W {
				filled[(r.Oy+y)*W+r.Ox+x] = true
			}
		}
	}
	if n > 0 {
		bg := [4]uint8{}
		for k := range 4 {
			bg[k] = uint8(sum[k]/float64(n) + 0.5)
		}
		for o, f := range filled {
			if !f {
				copy(img.Pix[4*o:4*o+4], bg[:])
			}
		}
	}
	first := refs[0].D.Parts[refs[0].Pi].Material.BaseColorTexture
	tex := &scenemodel.Texture{Name: scenecore1.TextureName(first) + " (face)", Image: img, Sampler: first.Sampler, Mipmaps: first.Mipmaps}

	// Every part of a whole texture moves into the left half; a chart's vertices follow it.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			t := p.Material.BaseColorTexture
			if !whole[t] {
				continue
			}
			r := rects[slices.IndexFunc(rects, func(r *scenefbx.FaceShadowRect) bool { return r.Whole && r.Src == t })]
			for v, uv := range p.Mesh.UVs {
				p.Mesh.UVs[v] = math3d.Vec2{X: uv.X * float32(r.SrcW) / float32(W), Y: (uv.Y*float32(r.SrcH) + float32(r.Oy)) / float32(H)}
			}
			p.Material.BaseColorTexture = tex
		}
	}
	for _, c := range charts {
		p := &c.Ref.D.Parts[c.Ref.Pi]
		for _, v := range c.Chart {
			uv := p.Mesh.UVs[v]
			p.Mesh.UVs[v] = math3d.Vec2{X: (uv.X*float32(c.SrcW) - float32(c.X) + float32(c.Ox)) / float32(W), Y: (uv.Y*float32(c.SrcH) - float32(c.Y) + float32(c.Oy)) / float32(H)}
		}
	}
	for _, r := range refs {
		r.D.Parts[r.Pi].Material.BaseColorTexture = tex
	}

	// The threshold map, at the face texture's size: a light on the right reads each face texel's own threshold, a light on the left the threshold written at its mirror in the right half.
	forward := scenefbx.Normalize3(math3d.Vec3{X: h.Facing.X, Z: h.Facing.Z})
	if forward == (math3d.Vec3{}) {
		forward = math3d.Vec3{Z: 1}
	}
	right := scenefbx.Normalize3(forward.Cross(math3d.Vec3{Y: 1}))
	mp := image.NewGray(image.Rect(0, 0, W, H))
	set := make([]bool, W*H)
	wpos := map[*scenemodel.Part][]math3d.Vec3{}
	ForEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, v int, wp math3d.Vec3, _ math3d.Mat4) {
		p := &d.Parts[pi]
		if !isFace(p) {
			return
		}
		if wpos[p] == nil {
			wpos[p] = make([]math3d.Vec3, len(p.Mesh.Positions))
		}
		wpos[p][v] = wp
	})
	for _, r := range refs {
		p := &r.D.Parts[r.Pi]
		ws := wpos[p]
		if ws == nil {
			continue
		}
		idx := p.Mesh.Indices
		for t := 0; t+2 < len(idx); t += 3 {
			v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
			scenefbx.InternalRasterUVTriangle([3]math3d.Vec2{p.Mesh.UVs[v[0]], p.Mesh.UVs[v[1]], p.Mesh.UVs[v[2]]}, W, H, func(x, y int, bary [3]float32) {
				o, mo := y*W+x, y*W+W-1-x
				if x >= L || set[o] {
					return
				}
				q := ws[v[0]].Scale(bary[0]).Add(ws[v[1]].Scale(bary[1])).Add(ws[v[2]].Scale(bary[2]))
				onRight, onLeft := h.FaceShadowThresholds(q, forward, right, th)
				mp.Pix[o], mp.Pix[mo] = scenecore1.Unit8(float64(onRight)), scenecore1.Unit8(float64(onLeft))
				set[o], set[mo] = true, true
			})
		}
	}
	scenefbx.GrowFaceShadow(mp, set)
	mapTex := &scenemodel.Texture{Name: scenecore1.TextureName(first) + " (face shadow)", Image: mp, Sampler: render3d.SamplerLinearClamp()}
	for _, r := range refs {
		m := &r.D.Parts[r.Pi].Material
		m.OcclusionTexture, m.OcclusionStrength = mapTex, 0
	}
	return scenefbx.ToonFaceShadow{
		Forward:    [3]float32{forward.X, forward.Y, forward.Z},
		Right:      [3]float32{right.X, right.Y, right.Z},
		Node:       scenefbx.ToonFaceShadowNode,
		Smoothness: scenefbx.ToonFaceShadowSmoothness,
	}, true
}
