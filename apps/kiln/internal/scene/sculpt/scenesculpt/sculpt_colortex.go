package scenesculpt

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SculptColorTexture reports the base-colour texture BakeSculptColors baked from a sculpt's field.
type SculptColorTexture struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before the charts are dilated.
	Coverage float64 `json:"coverage"`
	// Sampling is how the covered texels got their colours: "field", each from the sculpt's blended colour at the texel's own point on the surface.
	Sampling string `json:"sampling"`
}

// SculptLightMap reports the emissive texture baked from the light a sculpt with gradients or glows gives off.
type SculptLightMap struct {
	// Size is the texture's width and height in texels, and Coverage the fraction of them a triangle covers, before the charts are dilated.
	Size     int     `json:"size"`
	Coverage float64 `json:"coverage"`
	// Peak is the brightest channel of the light anywhere, in linear light, which the texture is scaled by.
	Peak float64 `json:"peak"`
}

// colorTextureDilation is how many texels BakeSculptColors grows every chart by, so bilinear and mipmapped sampling near a chart's edge never reaches the fill colour around it.
const ColorTextureDilation = 4

// atlasTri is one triangle rasterizeAtlas found: the mesh it belongs to, its index in that mesh and its three vertex indices.
type AtlasTri struct {
	Mesh, Tri int `json:"-" yaml:"-" xml:"-"`
	Idx       [3]int
}

// atlasUncovered marks a texel no triangle covers in rasterizeAtlas's owner list.
const AtlasUncovered = -1

// rasterizeAtlas finds, for every texel of a size x size atlas over meshes' UVs, the triangle whose colour it takes, in owner: the index into tris of the last triangle, in mesh and triangle order, whose UV triangle covers the texel's centre; for a triangle that covers no texel centre, -(index+2) on the texel holding its centroid, when no other triangle covered it; or atlasUncovered. Texel (x, y) is centred on UV ((x + 0.5) / size, (y + 0.5) / size), glTF's convention with V growing down the image. It runs in a fixed order, so the owners depend only on the inputs.
func RasterizeAtlas(size int, meshes []render3d.Mesh) ([]int32, []AtlasTri) {
	owner := make([]int32, size*size)
	for i := range owner {
		owner[i] = AtlasUncovered
	}
	var tris []AtlasTri
	fs := float64(size)
	for mi, m := range meshes {
		n := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			n = len(m.Indices) / 3
		}
		for t := range n {
			at := AtlasTri{Mesh: mi, Tri: t}
			for k := range 3 {
				at.Idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					at.Idx[k] = int(m.Indices[3*t+k])
				}
			}
			px, py, area := AtlasTriUV(fs, &m, at)
			if math.Abs(area) < 1e-12 {
				continue
			}
			id := int32(len(tris))
			tris = append(tris, at)
			x0 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0)
			x1 := min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), size-1)
			y0 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0)
			y1 := min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), size-1)
			hit := false
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					if _, in := AtlasBary(px, py, area, x, y); in {
						owner[y*size+x] = id
						hit = true
					}
				}
			}
			if !hit {
				cx := min(max(int(math.Floor((px[0]+px[1]+px[2])/3)), 0), size-1)
				cy := min(max(int(math.Floor((py[0]+py[1]+py[2])/3)), 0), size-1)
				if owner[cy*size+cx] == AtlasUncovered {
					owner[cy*size+cx] = -(id + 2)
				}
			}
		}
	}
	return owner, tris
}

// atlasTriUV is triangle t's UV corners in texels and twice its signed area.
func AtlasTriUV(fs float64, m *render3d.Mesh, t AtlasTri) (px, py [3]float64, area float64) {
	for k, vi := range t.Idx {
		px[k], py[k] = float64(m.UVs[vi].X)*fs, float64(m.UVs[vi].Y)*fs
	}
	return px, py, (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
}

// atlasBary is the barycentric coordinates of texel (x, y)'s centre in the UV triangle (px, py) of twice the signed area area, and whether the centre lies in the triangle.
func AtlasBary(px, py [3]float64, area float64, x, y int) ([3]float64, bool) {
	const eps = 1e-9
	cx, cy := float64(x)+0.5, float64(y)+0.5
	w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
	w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
	w2 := 1 - w0 - w1
	return [3]float64{w0, w1, w2}, w0 >= -eps && w1 >= -eps && w2 >= -eps
}

// CoverTouched gives the texels of RasterizeAtlas's owner that no triangle covers, but one reaches into, to that triangle, the first in order: sampling near an edge, or on a sliver longer than the dilation is wide, then reads the surface there rather than what was spread or filled around it.
func CoverTouched(size int, meshes []render3d.Mesh, owner []int32, tris []AtlasTri) {
	for id, t := range tris {
		px, py, _ := AtlasTriUV(float64(size), &meshes[t.Mesh], t)
		x0, x1 := max(int(math.Floor(min(px[0], px[1], px[2]))), 0), min(int(math.Floor(max(px[0], px[1], px[2]))), size-1)
		y0, y1 := max(int(math.Floor(min(py[0], py[1], py[2]))), 0), min(int(math.Floor(max(py[0], py[1], py[2]))), size-1)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if owner[y*size+x] != AtlasUncovered {
					continue
				}
				cx, cy := float64(x)+0.5, float64(y)+0.5
				w := nearestBary(px, py, cx, cy)
				if math.Max(math.Abs(w[0]*px[0]+w[1]*px[1]+w[2]*px[2]-cx), math.Abs(w[0]*py[0]+w[1]*py[1]+w[2]*py[2]-cy)) <= 0.5 {
					owner[y*size+x] = int32(id)
				}
			}
		}
	}
}

// nearestBary is the barycentric coordinates of the point of the triangle (px, py)'s edges nearest (x, y).
func nearestBary(px, py [3]float64, x, y float64) [3]float64 {
	var best [3]float64
	bd := math.Inf(1)
	for k := range 3 {
		n := (k + 1) % 3
		dx, dy := px[n]-px[k], py[n]-py[k]
		u := 0.0
		if l2 := dx*dx + dy*dy; l2 > 0 {
			u = ClampF64(((x-px[k])*dx+(y-py[k])*dy)/l2, 0, 1)
		}
		if d := Sq(px[k]+u*dx-x) + Sq(py[k]+u*dy-y); d < bd {
			bd, best = d, [3]float64{}
			best[k], best[n] = 1-u, u
		}
	}
	return best
}

// AtlasPointBary is AtlasTexelBary of the point (dx, dy) texels from the texel's centre, held to the triangle that owns it, which may only touch the texel (CoverTouched).
func AtlasPointBary(size int, meshes []render3d.Mesh, tris []AtlasTri, own int32, x, y int, dx, dy float64) ([3]float64, AtlasTri, bool) {
	if own < 0 {
		return AtlasTexelBary(size, meshes, tris, own, x, y)
	}
	t := tris[own]
	px, py, area := AtlasTriUV(float64(size), &meshes[t.Mesh], t)
	for k := range 3 {
		px[k] -= dx
		py[k] -= dy
	}
	bw, in := AtlasBary(px, py, area, x, y)
	if !in {
		bw = nearestBary(px, py, float64(x)+0.5, float64(y)+0.5)
	}
	return bw, t, true
}

// atlasTexelBary is the triangle a texel with owner entry own takes its colour from and the barycentric coordinates there: of the texel's centre for a covering triangle, of the centroid for one that covered no texel centre. It reports false for an uncovered texel.
func AtlasTexelBary(size int, meshes []render3d.Mesh, tris []AtlasTri, own int32, x, y int) ([3]float64, AtlasTri, bool) {
	switch {
	case own == AtlasUncovered:
		return [3]float64{}, AtlasTri{}, false
	case own < 0:
		return [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, tris[-own-2], true
	}
	t := tris[own]
	px, py, area := AtlasTriUV(float64(size), &meshes[t.Mesh], t)
	bw, _ := AtlasBary(px, py, area, x, y)
	return bw, t, true
}

// AtlasTiles lists the texels owner marks covered in tiles of 8 x 8, row by row in each, so that neighbours in the list are neighbours on the atlas: the order a GPU bakes them in, 64 at a time.
func AtlasTiles(size int, owner []int32) []int32 {
	var out []int32
	for y0 := 0; y0 < size; y0 += 8 {
		for x0 := 0; x0 < size; x0 += 8 {
			for y := y0; y < min(y0+8, size); y++ {
				for o := y*size + x0; o < y*size+min(x0+8, size); o++ {
					if owner[o] != AtlasUncovered {
						out = append(out, int32(o))
					}
				}
			}
		}
	}
	return out
}

// finishAtlas turns the linear colours lin of the texels owner marks covered into an opaque 8-bit sRGB image: the covered texels are grown by dilateAtlas, and the texels left take the mean colour of the covered ones. It also returns how many texels were covered. Every loop runs in a fixed order, so the image depends only on its inputs.
func FinishAtlas(size int, lin []float32, owner []int32) (*image.NRGBA, int) {
	return FinishAtlasDilated(size, lin, owner, ColorTextureDilation)
}

// finishAtlasDilated is finishAtlas growing the covered texels by passes texels.
func FinishAtlasDilated(size int, lin []float32, owner []int32, passes int) (*image.NRGBA, int) {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == AtlasUncovered {
			continue
		}
		covered++
		mean[0] += float64(lin[3*o])
		mean[1] += float64(lin[3*o+1])
		mean[2] += float64(lin[3*o+2])
	}
	if covered > 0 {
		for k := range mean {
			mean[k] /= float64(covered)
		}
	} else {
		mean = [3]float64{1, 1, 1}
	}
	cov := DilateAtlasN(size, lin, owner, passes)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	mr, mg, mb := LinearToSRGBByte(mean[0]), LinearToSRGBByte(mean[1]), LinearToSRGBByte(mean[2])
	ParallelChunks(len(cov), func(lo, hi int) {
		for o := lo; o < hi; o++ {
			p := img.Pix[4*o : 4*o+4 : 4*o+4]
			if cov[o] {
				p[0], p[1], p[2] = LinearToSRGBByte(float64(lin[3*o])), LinearToSRGBByte(float64(lin[3*o+1])), LinearToSRGBByte(float64(lin[3*o+2]))
			} else {
				p[0], p[1], p[2] = mr, mg, mb
			}
			p[3] = 255
		}
	})
	return img, covered
}

// dilateAtlas grows the texels owner marks covered by colorTextureDilation texels in lin, three values per texel, each pass giving every uncovered texel next to a covered one the mean of its covered neighbours, and returns which texels hold a value after it. Each pass reads only the texels covered before it began, its rows in parallel, and writes its own after them, so the result depends only on its inputs.
func DilateAtlas(size int, lin []float32, owner []int32) []bool {
	return DilateAtlasN(size, lin, owner, ColorTextureDilation)
}

// DilateAtlasN is DilateAtlas with passes passes.
func DilateAtlasN(size int, lin []float32, owner []int32, passes int) []bool {
	return DilateRows(size, size, lin, owner, passes)
}

// DilateRows is DilateAtlasN over height consecutive rows of an atlas width texels wide. A row at least passes rows from an edge of the strip that is not an edge of the atlas gets the values dilating the whole atlas gives it.
func DilateRows(width, height int, lin []float32, owner []int32, passes int) []bool {
	cov := make([]bool, width*height)
	ParallelChunks(len(cov), func(lo, hi int) {
		for o := lo; o < hi; o++ {
			cov[o] = owner[o] != AtlasUncovered
		}
	})
	type fill struct {
		o       int
		r, g, b float32
	}
	// rows are the fills of this pass and last those of the one before: after the first pass only a texel next to one of them can have gained a covered neighbour.
	rows, last := make([][]fill, height), make([][]fill, height)
	seen := make([]int32, width*height)
	for pass := range passes {
		Parallel(height, func(y int) {
			fills := rows[y][:0]
			try := func(x int) {
				o := y*width + x
				if cov[o] {
					return
				}
				var r, g, b float64
				n := 0
				for ny := max(y-1, 0); ny <= min(y+1, height-1); ny++ {
					for nx := max(x-1, 0); nx <= min(x+1, width-1); nx++ {
						no := ny*width + nx
						if !cov[no] {
							continue
						}
						r += float64(lin[3*no])
						g += float64(lin[3*no+1])
						b += float64(lin[3*no+2])
						n++
					}
				}
				if n > 0 {
					fills = append(fills, fill{o, float32(r / float64(n)), float32(g / float64(n)), float32(b / float64(n))})
				}
			}
			if pass == 0 {
				for x := range width {
					try(x)
				}
			} else {
				for ny := max(y-1, 0); ny <= min(y+1, height-1); ny++ {
					for _, f := range last[ny] {
						at := f.o - ny*width
						for x := max(at-1, 0); x <= min(at+1, width-1); x++ {
							if o := y*width + x; seen[o] != int32(pass) {
								seen[o] = int32(pass)
								try(x)
							}
						}
					}
				}
			}
			rows[y] = fills
		})
		grown := false
		for _, fills := range rows {
			for _, f := range fills {
				lin[3*f.o], lin[3*f.o+1], lin[3*f.o+2] = f.r, f.g, f.b
				cov[f.o], grown = true, true
			}
		}
		if !grown {
			break
		}
		rows, last = last, rows
	}
	return cov
}

// linearToSRGBByte encodes the linear colour channel v, clamped to [0, 1], as an 8-bit sRGB value, the inverse of srgbByteToLinear.
func LinearToSRGBByte(v float64) uint8 {
	switch {
	case !(v > 0):
		return 0
	case v >= 1:
		return 255
	case v <= 0.0031308:
		v *= 12.92
	default:
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(v*255 + 0.5)
}
