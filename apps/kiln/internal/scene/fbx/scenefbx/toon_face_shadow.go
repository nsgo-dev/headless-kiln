package scenefbx

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A face shadow map holds, for each texel of the face, the angle of a light about the head at which it falls into shadow (NSGo Game's toon.faceShadow). NSGo Game reads it at the texel's UV for a light on the head's right and at the UV mirrored in U for a light on its left, which assumes a face unwrapped symmetrically about U = 0.5. A generated face is not: kiln project packs its charts wherever they fit, and the cheeks stay in the body's atlas. So the face moves into a texture twice as wide whose left half alone holds its colours, each chart copied texel for texel so the painted eyes stay as sharp as they were, and the map's right half holds, mirrored, each texel's threshold for a light on the left.
const (
	// toonFaceShadowMargin is how many texels about each chart's box of the texture it lies in are copied with it, so filtering at a chart's edge reads the gutter the chart was painted with.
	ToonFaceShadowMargin = 4
	// toonFaceShadowGrow is how many texels the threshold map's charts are grown by, so filtering at a chart's edge reads its own thresholds.
	toonFaceShadowGrow = 4
	// toonFaceShadowSmoothness softens the shadow's edge by this share of a half turn of the light on each side: about 3 degrees.
	ToonFaceShadowSmoothness = 0.015
	// toonFaceShadowWhole is the share of a texture's mapped area the face must cover for the whole texture to move with it, as a face texture of its own does; below it, as in an atlas, only the face's charts move.
	ToonFaceShadowWhole = 0.5
	// toonFaceShadowNode is the joint whose axes the face shadow's forward and right are given in, the head of the rigs Kiln builds.
	ToonFaceShadowNode = "Head"
)

// faceShadowThresholds returns the light angles, as shares of a half turn from straight ahead, at which a face point p falls into shadow for a light coming round the head's right and round its left side, for a face shaded with N·L against threshold th. The normal is the head ellipsoid's at p rather than the mesh's, so the nose, lips and cheeks cast no shadow of their own and the boundary sweeps across the face in one line as the light turns; forward and right are the head's unit axes.
func (h ToonHeadShape) FaceShadowThresholds(p, forward, right math3d.Vec3, th float32) (onRight, onLeft float32) {
	d := p.Sub(h.Center)
	rx, ry, rz := max(h.Radii.X, 1e-4), max(h.Radii.Y, 1e-4), max(h.Radii.Z, 1e-4)
	e := Normalize3(math3d.Vec3{X: d.X / (rx * rx), Y: d.Y / (ry * ry), Z: d.Z / (rz * rz)})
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
type ToonFaceRef struct {
	D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi int                  `json:"-" yaml:"-" xml:"-"`
}

// faceShadowRect is a block of a texture, srcW by srcH texels, the face texture copies: x, y, w, h in the source's texels, placed at ox, oy. A whole texture's block is all of it; a chart's carries the vertices chart of the part ref.
type FaceShadowRect struct {
	Src        *scenemodel.Texture `json:"-" yaml:"-" xml:"-"`
	SrcW, SrcH int
	X, Y, W, H int   `json:"-" yaml:"-" xml:"-"`
	Ox, Oy     int   `json:"-" yaml:"-" xml:"-"`
	Whole      bool  `json:"-" yaml:"-" xml:"-"`
	Chart      []int `json:"-" yaml:"-" xml:"-"`
	Ref        ToonFaceRef
}

// uvArea is the total area m's triangles cover in texture space.
func UvArea(m render3d.Mesh) float64 {
	var a float64
	for t := 0; t+2 < len(m.Indices); t += 3 {
		p, q, r := m.UVs[m.Indices[t]], m.UVs[m.Indices[t+1]], m.UVs[m.Indices[t+2]]
		a += math.Abs(float64((q.X-p.X)*(r.Y-p.Y)-(r.X-p.X)*(q.Y-p.Y))) / 2
	}
	return a
}

// vertexCharts returns the vertices of each chart of m, its triangles joined through the vertices they share.
func VertexCharts(m render3d.Mesh) [][]int {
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
func GrowFaceShadow(mp *image.Gray, set []bool) {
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
type FaceShadowSurface struct {
	World [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Uvs   []math3d.Vec2
	Idx   []uint32
}

// widenForFaceShadow returns the images imgs, which share one layout, each in the left half of an image twice as wide, the right half repeating the left's last column, and uvs moved to match, so a face shadow map read mirrored for a light on the left finds its own half of the map.
func WidenForFaceShadow(imgs []*image.NRGBA, uvs []math3d.Vec2) ([]*image.NRGBA, []math3d.Vec2) {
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
func ToGray(src image.Image) *image.Gray {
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
