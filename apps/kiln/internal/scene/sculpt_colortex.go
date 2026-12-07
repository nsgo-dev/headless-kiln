package scene

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SculptColorTexture reports the base-colour texture BakeSculptColors baked from a sculpt's vertex colours.
type SculptColorTexture struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before the charts are dilated.
	Coverage float64 `json:"coverage"`
}

// colorTextureDilation is how many texels BakeSculptColors grows every chart by, so bilinear and mipmapped sampling near a chart's edge never reaches the fill colour around it.
const colorTextureDilation = 4

// ColorsVary reports whether the painting primitives' colours differ, so PaintSculpt gives the mesh blended per-vertex colours.
func (f *SculptField) ColorsVary() bool {
	_, uniform := f.uniformColor()
	return !uniform
}

// BakeSculptColors bakes the per-vertex colours PaintSculpt gave the parts of sc, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before it was painted and split (so every part's UVs index one shared atlas), into one size x size sRGB base-colour texture. Every part's material then samples that texture with a white base colour, and the parts lose their vertex colours, which glTF would multiply in a second time. It works around NSGo Game drawing skinned parts without vertex colours (drawsVertexColors in pkg/scenemodel/normalmap.go), so a boned sculpt keeps its blended colours in kiln and in the game. Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3600.
func BakeSculptColors(sc *Scene, size int) (SculptColorTexture, error) {
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return SculptColorTexture{}, errors.New("sculpt colour texture: expected one drawable with parts")
	}
	if size < 1 {
		return SculptColorTexture{}, fmt.Errorf("sculpt colour texture: size %d is not positive", size)
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	colors := make([][]math3d.Vec4, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.VertexColors) != n || len(p.Mesh.UVs) != n || n == 0 {
			return SculptColorTexture{}, fmt.Errorf("sculpt colour texture: part %d has %d vertex colours and %d UVs for %d vertices", i, len(p.VertexColors), len(p.Mesh.UVs), n)
		}
		meshes[i], colors[i] = p.Mesh, p.VertexColors
	}
	img, covered := bakeVertexColorAtlas(size, meshes, colors)
	tex := &scenemodel.Texture{
		Name:    d.Object + "_baseColor",
		Image:   img,
		Sampler: render3d.SamplerLinearClamp(),
		Mipmaps: true,
	}
	for i := range d.Parts {
		p := &d.Parts[i]
		p.Material.BaseColorTexture = tex
		p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		p.VertexColors = nil
		p.Mesh.Colors = nil
	}
	return SculptColorTexture{Size: size, Coverage: math.Round(float64(covered)/float64(size*size)*1e4) / 1e4}, nil
}

// bakeVertexColorAtlas rasterises every triangle of meshes in UV space into a size x size image: each texel whose centre a triangle covers takes the barycentric interpolation of the triangle's linear vertex colours (a triangle covering no texel centre writes its mean colour to the texel holding its centroid, when no other triangle covered it), the covered texels are grown by colorTextureDilation texels, each pass giving every uncovered texel next to a covered one the mean of its covered neighbours, and the texels left take the mean colour of the covered ones; the colours are then stored as opaque 8-bit sRGB. Texel (x, y) is centred on UV ((x + 0.5) / size, (y + 0.5) / size), glTF's convention with V growing down the image. It also returns how many texels the triangles covered. Every loop runs in a fixed order, so the image depends only on its inputs.
func bakeVertexColorAtlas(size int, meshes []render3d.Mesh, colors [][]math3d.Vec4) (*image.NRGBA, int) {
	lin := make([]float32, size*size*3)
	cov := make([]bool, size*size)
	fs := float64(size)
	put := func(x, y int, r, g, b float64) {
		o := y*size + x
		lin[3*o], lin[3*o+1], lin[3*o+2] = float32(r), float32(g), float32(b)
		cov[o] = true
	}
	for mi, m := range meshes {
		vc := colors[mi]
		tris := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			tris = len(m.Indices) / 3
		}
		for t := range tris {
			var idx [3]int
			for k := range 3 {
				idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					idx[k] = int(m.Indices[3*t+k])
				}
			}
			var px, py [3]float64
			var col [3][3]float64
			for k, vi := range idx {
				px[k], py[k] = float64(m.UVs[vi].X)*fs, float64(m.UVs[vi].Y)*fs
				c := vc[vi]
				col[k] = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			x0 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0)
			x1 := min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), size-1)
			y0 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0)
			y1 := min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), size-1)
			const eps = 1e-9
			hit := false
			for y := y0; y <= y1; y++ {
				cy := float64(y) + 0.5
				for x := x0; x <= x1; x++ {
					cx := float64(x) + 0.5
					w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
					w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
					w2 := 1 - w0 - w1
					if w0 < -eps || w1 < -eps || w2 < -eps {
						continue
					}
					put(x, y,
						w0*col[0][0]+w1*col[1][0]+w2*col[2][0],
						w0*col[0][1]+w1*col[1][1]+w2*col[2][1],
						w0*col[0][2]+w1*col[1][2]+w2*col[2][2])
					hit = true
				}
			}
			if !hit {
				cx := min(max(int(math.Floor((px[0]+px[1]+px[2])/3)), 0), size-1)
				cy := min(max(int(math.Floor((py[0]+py[1]+py[2])/3)), 0), size-1)
				if !cov[cy*size+cx] {
					put(cx, cy, (col[0][0]+col[1][0]+col[2][0])/3, (col[0][1]+col[1][1]+col[2][1])/3, (col[0][2]+col[1][2]+col[2][2])/3)
				}
			}
		}
	}

	covered := 0
	var mean [3]float64
	for o, ok := range cov {
		if ok {
			covered++
			mean[0] += float64(lin[3*o])
			mean[1] += float64(lin[3*o+1])
			mean[2] += float64(lin[3*o+2])
		}
	}
	if covered > 0 {
		for k := range mean {
			mean[k] /= float64(covered)
		}
	} else {
		mean = [3]float64{1, 1, 1}
	}

	// Each dilation pass reads only the texels covered before it began, so the result does not depend on the order texels are visited in.
	type fill struct {
		o       int
		r, g, b float32
	}
	var fills []fill
	for range colorTextureDilation {
		fills = fills[:0]
		for y := range size {
			for x := range size {
				o := y*size + x
				if cov[o] {
					continue
				}
				var r, g, b float64
				n := 0
				for dy := -1; dy <= 1; dy++ {
					ny := y + dy
					if ny < 0 || ny >= size {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						nx := x + dx
						if (dx == 0 && dy == 0) || nx < 0 || nx >= size || !cov[ny*size+nx] {
							continue
						}
						no := ny*size + nx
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
		}
		if len(fills) == 0 {
			break
		}
		for _, f := range fills {
			lin[3*f.o], lin[3*f.o+1], lin[3*f.o+2] = f.r, f.g, f.b
			cov[f.o] = true
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	mr, mg, mb := linearToSRGBByte(mean[0]), linearToSRGBByte(mean[1]), linearToSRGBByte(mean[2])
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = linearToSRGBByte(float64(lin[3*o])), linearToSRGBByte(float64(lin[3*o+1])), linearToSRGBByte(float64(lin[3*o+2]))
		} else {
			p[0], p[1], p[2] = mr, mg, mb
		}
		p[3] = 255
	}
	return img, covered
}

// linearToSRGBByte encodes the linear colour channel v, clamped to [0, 1], as an 8-bit sRGB value, the inverse of srgbByteToLinear.
func linearToSRGBByte(v float64) uint8 {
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
