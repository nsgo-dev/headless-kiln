package scene

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// A face shadow map holds, for each texel of the face, the angle of a light about the head at which it falls into shadow (NSGo Game's toon.faceShadow). NSGo Game reads it at the texel's UV for a light on the head's right and at the UV mirrored in U for a light on its left, which assumes a face unwrapped symmetrically about U = 0.5. A generated face is not: kiln project packs its charts wherever they fit, and the cheeks stay in the body's atlas. So the face moves into a texture twice as wide whose left half alone holds its colours, each chart copied texel for texel so the painted eyes stay as sharp as they were, and the map's right half holds, mirrored, each texel's threshold for a light on the left.
const (
	// toonFaceShadowMargin is how many texels about each chart's box of the texture it lies in are copied with it, so filtering at a chart's edge reads the gutter the chart was painted with.
	toonFaceShadowMargin = 4
	// toonFaceShadowGrow is how many texels the threshold map's charts are grown by, so filtering at a chart's edge reads its own thresholds.
	toonFaceShadowGrow = 4
	// toonFaceShadowSmoothness softens the shadow's edge by this share of a half turn of the light on each side: about 3 degrees.
	toonFaceShadowSmoothness = 0.015
	// toonFaceShadowWhole is the share of a texture's mapped area the face must cover for the whole texture to move with it, as a face texture of its own does; below it, as in an atlas, only the face's charts move.
	toonFaceShadowWhole = 0.5
	// toonFaceShadowNode is the joint whose axes the face shadow's forward and right are given in, the head of the rigs Kiln builds.
	toonFaceShadowNode = "Head"
)

// faceShadowThresholds returns the light angles, as shares of a half turn from straight ahead, at which a face point p falls into shadow for a light coming round the head's right and round its left side, for a face shaded with N·L against threshold th. The normal is the head ellipsoid's at p rather than the mesh's, so the nose, lips and cheeks cast no shadow of their own and the boundary sweeps across the face in one line as the light turns; forward and right are the head's unit axes.
func (h toonHeadShape) faceShadowThresholds(p, forward, right math3d.Vec3, th float32) (onRight, onLeft float32) {
	d := p.Sub(h.center)
	rx, ry, rz := max(h.radii.X, 1e-4), max(h.radii.Y, 1e-4), max(h.radii.Z, 1e-4)
	e := normalize3(math3d.Vec3{X: d.X / (rx * rx), Y: d.Y / (ry * ry), Z: d.Z / (rz * rz)})
	nf, nr := float64(e.Dot(forward)), float64(e.Dot(right))
	hz := math.Hypot(nf, nr)
	if hz < 1e-4 {
		return 1, 1
	}
	phi := math.Atan2(nr, nf)
	c := math.Acos(min(max(float64(th)/hz, -1), 1))
	unit := func(a float64) float32 { return float32(min(max(a/math.Pi, 0), 1)) }
	return unit(phi + c), unit(c - phi)
}

// toonFaceRef is a face part toonFaceShadow gives the map to.
type toonFaceRef struct {
	d  *scenemodel.Drawable
	pi int
}

// faceShadowRect is a block of a texture, srcW by srcH texels, the face texture copies: x, y, w, h in the source's texels, placed at ox, oy. A whole texture's block is all of it; a chart's carries the vertices chart of the part ref.
type faceShadowRect struct {
	src        *scenemodel.Texture
	srcW, srcH int
	x, y, w, h int
	ox, oy     int
	whole      bool
	chart      []int
	ref        toonFaceRef
}

// toonFaceShadow moves the face parts, whose material names face names, into a face texture laid out for a face shadow map and gives them the map in their occlusion texture at strength 0, for a head h facing its facing and a face look whose darkest band ends at N·L th. It returns false, changing nothing, when a face part has no UVs, a UV transform or a base colour texture without an image.
func toonFaceShadow(b *scenemodel.Built, face map[string]bool, h toonHeadShape, th float32) (ToonFaceShadow, bool) {
	var refs []toonFaceRef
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
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) || t == nil || t.Image == nil || p.Material.UVTransform.Normalized() != render3d.IdentityUVTransform() {
				return ToonFaceShadow{}, false
			}
			refs = append(refs, toonFaceRef{d, pi})
		}
	}
	if len(refs) == 0 {
		return ToonFaceShadow{}, false
	}
	isFace := func(p *scenemodel.Part) bool {
		return slices.ContainsFunc(refs, func(r toonFaceRef) bool { return &r.d.Parts[r.pi] == p })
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
			a := uvArea(p.Mesh)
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
	var rects []*faceShadowRect
	L := 0
	whole := map[*scenemodel.Texture]bool{}
	for _, t := range texOrder {
		if faceArea[t] > 0 && faceArea[t] >= toonFaceShadowWhole*area[t] {
			bd := t.Image.Bounds()
			whole[t] = true
			rects = append(rects, &faceShadowRect{src: t, w: bd.Dx(), h: bd.Dy(), whole: true, srcW: bd.Dx(), srcH: bd.Dy()})
			L = max(L, bd.Dx())
		}
	}
	var charts []*faceShadowRect
	chartArea := 0
	for _, r := range refs {
		p := &r.d.Parts[r.pi]
		t := p.Material.BaseColorTexture
		if whole[t] {
			continue
		}
		bd := t.Image.Bounds()
		for _, vs := range vertexCharts(p.Mesh) {
			x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for _, v := range vs {
				uv := p.Mesh.UVs[v]
				x, y := float64(uv.X)*float64(bd.Dx()), float64(uv.Y)*float64(bd.Dy())
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
			c := &faceShadowRect{src: t, chart: vs, ref: r, srcW: bd.Dx(), srcH: bd.Dy()}
			c.x, c.y = int(math.Floor(x0))-toonFaceShadowMargin, int(math.Floor(y0))-toonFaceShadowMargin
			c.w, c.h = int(math.Ceil(x1))+toonFaceShadowMargin-c.x, int(math.Ceil(y1))+toonFaceShadowMargin-c.y
			charts = append(charts, c)
			chartArea += c.w * c.h
		}
	}
	if L == 0 {
		L = 256
		for L*L < chartArea*3/2 {
			L *= 2
		}
	}
	for _, c := range charts {
		L = max(L, c.w)
	}
	// Whole textures stack down the left half; charts follow on shelves, tallest first.
	H := 0
	for _, r := range rects {
		r.ox, r.oy = 0, H
		H += r.h
	}
	slices.SortStableFunc(charts, func(a, c *faceShadowRect) int { return c.h - a.h })
	x, shelf := 0, 0
	for _, c := range charts {
		if x+c.w > L {
			H += shelf
			x, shelf = 0, 0
		}
		c.ox, c.oy = x, H
		x += c.w
		shelf = max(shelf, c.h)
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
			s = toNRGBA(t.Image)
			srcs[t] = s
		}
		return s
	}
	var sum [4]float64
	n := 0
	for _, r := range rects {
		s := srcOf(r.src)
		for y := range r.h {
			for x := range r.w {
				sx, sy := ((r.x+x)%r.srcW+r.srcW)%r.srcW, ((r.y+y)%r.srcH+r.srcH)%r.srcH
				so, do := s.PixOffset(sx+s.Rect.Min.X, sy+s.Rect.Min.Y), img.PixOffset(r.ox+x, r.oy+y)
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
		for y := range r.h {
			for x := range r.w {
				filled[(r.oy+y)*W+r.ox+x] = true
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
	first := refs[0].d.Parts[refs[0].pi].Material.BaseColorTexture
	tex := &scenemodel.Texture{Name: first.Name + " (face)", Image: img, Sampler: first.Sampler, Mipmaps: first.Mipmaps}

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
			r := rects[slices.IndexFunc(rects, func(r *faceShadowRect) bool { return r.whole && r.src == t })]
			for v, uv := range p.Mesh.UVs {
				p.Mesh.UVs[v] = math3d.Vec2{X: uv.X * float32(r.srcW) / float32(W), Y: (uv.Y*float32(r.srcH) + float32(r.oy)) / float32(H)}
			}
			p.Material.BaseColorTexture = tex
		}
	}
	for _, c := range charts {
		p := &c.ref.d.Parts[c.ref.pi]
		for _, v := range c.chart {
			uv := p.Mesh.UVs[v]
			p.Mesh.UVs[v] = math3d.Vec2{X: (uv.X*float32(c.srcW) - float32(c.x) + float32(c.ox)) / float32(W), Y: (uv.Y*float32(c.srcH) - float32(c.y) + float32(c.oy)) / float32(H)}
		}
	}
	for _, r := range refs {
		r.d.Parts[r.pi].Material.BaseColorTexture = tex
	}

	// The threshold map, at the face texture's size: a light on the right reads each face texel's own threshold, a light on the left the threshold written at its mirror in the right half.
	forward := normalize3(math3d.Vec3{X: h.facing.X, Z: h.facing.Z})
	if forward == (math3d.Vec3{}) {
		forward = math3d.Vec3{Z: 1}
	}
	right := normalize3(forward.Cross(math3d.Vec3{Y: 1}))
	mp := image.NewGray(image.Rect(0, 0, W, H))
	set := make([]bool, W*H)
	wpos := map[*scenemodel.Part][]math3d.Vec3{}
	forEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, v int, wp math3d.Vec3, _ math3d.Mat4) {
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
		p := &r.d.Parts[r.pi]
		ws := wpos[p]
		if ws == nil {
			continue
		}
		idx := p.Mesh.Indices
		for t := 0; t+2 < len(idx); t += 3 {
			v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
			rasterUVTriangle([3]math3d.Vec2{p.Mesh.UVs[v[0]], p.Mesh.UVs[v[1]], p.Mesh.UVs[v[2]]}, W, H, func(x, y int, bary [3]float32) {
				o, mo := y*W+x, y*W+W-1-x
				if x >= L || set[o] {
					return
				}
				q := ws[v[0]].Scale(bary[0]).Add(ws[v[1]].Scale(bary[1])).Add(ws[v[2]].Scale(bary[2]))
				onRight, onLeft := h.faceShadowThresholds(q, forward, right, th)
				mp.Pix[o], mp.Pix[mo] = unit8(float64(onRight)), unit8(float64(onLeft))
				set[o], set[mo] = true, true
			})
		}
	}
	growFaceShadow(mp, set)
	mapTex := &scenemodel.Texture{Name: first.Name + " (face shadow)", Image: mp, Sampler: render3d.SamplerLinearClamp()}
	for _, r := range refs {
		m := &r.d.Parts[r.pi].Material
		m.OcclusionTexture, m.OcclusionStrength = mapTex, 0
	}
	return ToonFaceShadow{
		Forward:    [3]float32{forward.X, forward.Y, forward.Z},
		Right:      [3]float32{right.X, right.Y, right.Z},
		Node:       toonFaceShadowNode,
		Smoothness: toonFaceShadowSmoothness,
	}, true
}

// uvArea is the total area m's triangles cover in texture space.
func uvArea(m render3d.Mesh) float64 {
	var a float64
	for t := 0; t+2 < len(m.Indices); t += 3 {
		p, q, r := m.UVs[m.Indices[t]], m.UVs[m.Indices[t+1]], m.UVs[m.Indices[t+2]]
		a += math.Abs(float64((q.X-p.X)*(r.Y-p.Y)-(r.X-p.X)*(q.Y-p.Y))) / 2
	}
	return a
}

// vertexCharts returns the vertices of each chart of m, its triangles joined through the vertices they share.
func vertexCharts(m render3d.Mesh) [][]int {
	n := len(m.Positions)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	used := make([]bool, n)
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
		used[a], used[b], used[c] = true, true, true
		parent[find(b)] = find(a)
		parent[find(c)] = find(a)
	}
	byRoot := map[int]int{}
	var out [][]int
	for v := range n {
		if !used[v] {
			continue
		}
		r := find(v)
		k, ok := byRoot[r]
		if !ok {
			k = len(out)
			byRoot[r] = k
			out = append(out, nil)
		}
		out[k] = append(out[k], v)
	}
	return out
}

// growFaceShadow grows the charts of the threshold map mp, whose written texels set marks, by toonFaceShadowGrow texels within the half of the map each lies in, so filtering at a chart's edge reads its own thresholds and never those of the other side's light, and fills what is left with the threshold of a light straight from the side.
func growFaceShadow(mp *image.Gray, set []bool) {
	W, H := mp.Rect.Dx(), mp.Rect.Dy()
	L := W / 2
	for range toonFaceShadowGrow {
		grown := slices.Clone(set)
		next := slices.Clone(mp.Pix)
		for y := range H {
			for x := range W {
				o := y*W + x
				if set[o] {
					continue
				}
				for _, dd := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := x+dd[0], y+dd[1]
					if nx >= 0 && nx < W && ny >= 0 && ny < H && set[ny*W+nx] && nx/L == x/L {
						next[o], grown[o] = mp.Pix[ny*W+nx], true
						break
					}
				}
			}
		}
		copy(set, grown)
		mp.Pix = next
	}
	for o, ok := range set {
		if !ok {
			mp.Pix[o] = 128
		}
	}
}

// faceShadowSurface is a face part's triangles at rest in world space, with their UVs into its face shadow map.
type faceShadowSurface struct {
	world [][3]float64
	uvs   []math3d.Vec2
	idx   []uint32
}

// faceShadowFromFace returns the threshold map, w by h texels, of a mesh lying on the face, such as the face decals: triangles idx, at rest world points pos, whose UVs uvs lie in the map's left half, each texel taking the thresholds of the face's map faceMap at the closest point of the face's surfaces faces, for a light on the right from there and for a light on the left from its mirror. So the mesh's shadow lies exactly where the face's beneath it does.
func faceShadowFromFace(w, h int, idx []uint32, uvs []math3d.Vec2, pos [][3]float64, faces []faceShadowSurface, faceMap *image.Gray) *image.Gray {
	var tris [][3][3]float64
	var src [][2]int
	for si, f := range faces {
		for t := 0; t+2 < len(f.idx); t += 3 {
			tris = append(tris, [3][3]float64{f.world[f.idx[t]], f.world[f.idx[t+1]], f.world[f.idx[t+2]]})
			src = append(src, [2]int{si, t})
		}
	}
	mp := image.NewGray(image.Rect(0, 0, w, h))
	set := make([]bool, w*h)
	if len(tris) == 0 {
		growFaceShadow(mp, set)
		return mp
	}
	bvh := newSurfaceBVH(tris)
	sample := func(u, v float32) uint8 {
		fw, fh := faceMap.Rect.Dx(), faceMap.Rect.Dy()
		x, y := float64(u)*float64(fw)-0.5, float64(v)*float64(fh)-0.5
		x0, y0 := int(math.Floor(x)), int(math.Floor(y))
		fx, fy := x-float64(x0), y-float64(y0)
		at := func(i, j int) float64 {
			i, j = min(max(i, 0), fw-1), min(max(j, 0), fh-1)
			return float64(faceMap.Pix[j*faceMap.Stride+i])
		}
		c := (at(x0, y0)*(1-fx)+at(x0+1, y0)*fx)*(1-fy) + (at(x0, y0+1)*(1-fx)+at(x0+1, y0+1)*fx)*fy
		return uint8(min(max(math.Round(c), 0), 255))
	}
	for t := 0; t+2 < len(idx); t += 3 {
		v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
		rasterUVTriangle([3]math3d.Vec2{uvs[v[0]], uvs[v[1]], uvs[v[2]]}, w, h, func(x, y int, bary [3]float32) {
			o, mo := y*w+x, y*w+w-1-x
			if x >= w/2 || set[o] {
				return
			}
			var q [3]float64
			for k := range 3 {
				q = add3(q, scale3(pos[v[k]], float64(bary[k])))
			}
			ti, _ := bvh.closest(q, nil)
			if ti < 0 {
				return
			}
			tr := tris[ti]
			_, bu, bv := closestPointOnTri(q, tr[0], tr[1], tr[2])
			f := faces[src[ti][0]]
			ft := src[ti][1]
			var uv math3d.Vec2
			for k, b := range [3]float64{1 - bu - bv, bu, bv} {
				uv = uv.Add(f.uvs[f.idx[ft+k]].Scale(float32(b)))
			}
			mp.Pix[o], mp.Pix[mo] = sample(uv.X, uv.Y), sample(1-uv.X, uv.Y)
			set[o], set[mo] = true, true
		})
	}
	growFaceShadow(mp, set)
	return mp
}

// widenForFaceShadow returns the images imgs, which share one layout, each in the left half of an image twice as wide, the right half repeating the left's last column, and uvs moved to match, so a face shadow map read mirrored for a light on the left finds its own half of the map.
func widenForFaceShadow(imgs []*image.NRGBA, uvs []math3d.Vec2) ([]*image.NRGBA, []math3d.Vec2) {
	out := make([]*image.NRGBA, len(imgs))
	for i, img := range imgs {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		wide := image.NewNRGBA(image.Rect(0, 0, 2*w, h))
		for y := range h {
			row := img.Pix[y*img.Stride : y*img.Stride+4*w]
			copy(wide.Pix[y*wide.Stride:], row)
			last := row[4*(w-1) : 4*w]
			for x := w; x < 2*w; x++ {
				copy(wide.Pix[y*wide.Stride+4*x:], last)
			}
		}
		out[i] = wide
	}
	moved := make([]math3d.Vec2, len(uvs))
	for i, uv := range uvs {
		moved[i] = math3d.Vec2{X: uv.X / 2, Y: uv.Y}
	}
	return out, moved
}

// toGray returns src's red channel as a grey image, src itself when it is one.
func toGray(src image.Image) *image.Gray {
	if g, ok := src.(*image.Gray); ok && g.Rect.Min == (image.Point{}) {
		return g
	}
	bd := src.Bounds()
	g := image.NewGray(image.Rect(0, 0, bd.Dx(), bd.Dy()))
	for y := range bd.Dy() {
		for x := range bd.Dx() {
			r, _, _, _ := src.At(bd.Min.X+x, bd.Min.Y+y).RGBA()
			g.Pix[y*g.Stride+x] = uint8(r >> 8)
		}
	}
	return g
}
