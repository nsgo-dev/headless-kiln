package scene

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

// colorTextureDilation is how many texels BakeSculptColors grows every chart by, so bilinear and mipmapped sampling near a chart's edge never reaches the fill colour around it.
const colorTextureDilation = 4

// ColorsVary reports whether the painting primitives' colours differ, so PaintSculpt gives the mesh blended per-vertex colours.
func (f *SculptField) ColorsVary() bool {
	_, uniform := f.uniformColor()
	return !uniform
}

// BakeSculptColors bakes the colours of f into one size x size sRGB base-colour texture over the UVs of sc's parts, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before PaintSculpt split it (so every part's UVs index one shared atlas), and toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). Every covered texel takes the colour SculptField.Blend gives at its own point: the barycentric interpolation of its triangle's final vertex positions, mapped back into sculpt space. So a colour edge stays as sharp as the field draws it wherever decimation or smoothing put the vertices, where interpolating vertex colours would smear it across every triangle it crosses. Every part's material then samples the texture with a white base colour, and the parts lose their vertex colours, which glTF would multiply in a second time.
func BakeSculptColors(sc *Scene, f *SculptField, toWorld math3d.Mat4, size int) (SculptColorTexture, error) {
	return BakeSculptColorsCtx(context.Background(), sc, f, toWorld, size)
}

// BakeSculptColorsCtx is BakeSculptColors that stops promptly when ctx is cancelled.
func BakeSculptColorsCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4, size int) (SculptColorTexture, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SculptColorTexture{}, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return SculptColorTexture{}, errors.New("sculpt colour texture: expected one drawable with parts")
	}
	if size < 1 {
		return SculptColorTexture{}, fmt.Errorf("sculpt colour texture: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return SculptColorTexture{}, errors.New("sculpt colour texture: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || n == 0 {
			return SculptColorTexture{}, fmt.Errorf("sculpt colour texture: part %d has %d UVs for %d vertices", i, len(p.Mesh.UVs), n)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.sculptShellTags == nil {
		return SculptColorTexture{}, errors.New("sculpt colour texture: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	img, covered, err := f.bakeFieldAtlasCtx(ctx, size, meshes, inv, sc.sculptShellTags)
	if err != nil {
		return SculptColorTexture{}, err
	}
	tex := &scenemodel.Texture{
		Name:    d.Object + "_baseColor",
		Image:   img,
		Sampler: render3d.SamplerLinearClamp(),
		Mipmaps: true,
	}
	for i := range d.Parts {
		p := &d.Parts[i]
		p.Material.BaseColorTexture = tex
		p.Material.BaseColor = withAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
		p.VertexColors = nil
		p.Mesh.Colors = nil
	}
	return SculptColorTexture{Size: size, Coverage: math.Round(float64(covered)/float64(size*size)*1e4) / 1e4, Sampling: "field"}, nil
}

// bakeFieldAtlas bakes the field's colour into a size x size image over meshes' UVs: each covered texel takes the colour of Blend at its point, the barycentric interpolation of its triangle's vertex positions mapped into sculpt space by inv, and the image is finished by finishAtlas. Each point is evaluated with the primitives that can change its colour in the 8-voxel brick of the sampling grid holding it (colorBound), which gives Blend's weights exactly at a fraction of the cost; a brick's list is computed by the first row that needs it and shared, and as it depends only on the brick, which row computes it does not change the image. Rows run in parallel, each writing only its own texels. With tags (each mesh's vertex surface tags, nil without separate shells), a texel is evaluated on the field and grid of its triangle's surface.
func (f *SculptField) bakeFieldAtlasCtx(ctx context.Context, size int, meshes []render3d.Mesh, inv math3d.Mat4, tags [][]int32) (*image.NRGBA, int, error) {
	owner, tris := rasterizeAtlas(size, meshes)
	var m [16]float64
	for i, v := range inv {
		m[i] = float64(v)
	}
	// A key is a brick of one surface's grid: its surface tag and its brick coordinates.
	var keeps sync.Map
	keepAt := func(key [4]int64) *sculptKeep {
		if k, ok := keeps.Load(key); ok {
			return k.(*sculptKeep)
		}
		sf := f.surfaceField(int32(key[3]))
		brickSide := sculptBrick * sf.voxel
		reach := (sculptBrickReach*math.Sqrt(3) + 0.01) * sf.voxel
		var c [3]float64
		for a := range 3 {
			c[a] = sf.minB[a] + (float64(key[a])+0.5)*brickSide
		}
		k := &sculptKeep{}
		sf.colorBound(c[0], c[1], c[2], reach, k)
		actual, _ := keeps.LoadOrStore(key, k)
		return actual.(*sculptKeep)
	}
	lin := make([]float32, size*size*3)
	if err := parallelCtx(ctx, size, func(y int) {
		w := make([]float64, len(f.prims))
		var lastKey [4]int64
		var keep *sculptKeep
		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			bw, t, ok := atlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			mesh := &meshes[t.mesh]
			var wp [3]float64
			for k := range 3 {
				p := mesh.Positions[t.idx[k]]
				wp[0] += bw[k] * float64(p.X)
				wp[1] += bw[k] * float64(p.Y)
				wp[2] += bw[k] * float64(p.Z)
			}
			sx := m[0]*wp[0] + m[4]*wp[1] + m[8]*wp[2] + float64(m[12])
			sy := m[1]*wp[0] + m[5]*wp[1] + m[9]*wp[2] + float64(m[13])
			sz := m[2]*wp[0] + m[6]*wp[1] + m[10]*wp[2] + float64(m[14])
			tag := int32(0)
			if tags != nil {
				tag = tags[t.mesh][t.idx[0]]
			}
			sf := f.surfaceField(tag)
			brickSide := sculptBrick * sf.voxel
			key := [4]int64{int64(math.Floor((sx - sf.minB[0]) / brickSide)), int64(math.Floor((sy - sf.minB[1]) / brickSide)), int64(math.Floor((sz - sf.minB[2]) / brickSide)), int64(tag)}
			if keep == nil || key != lastKey {
				keep, lastKey = keepAt(key), key
			}
			sf.blendOf(keep, sx, sy, sz, 0, w, nil, blendColour)
			c := f.blendColorAt(w, sx, sy, sz)
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
		}
	}); err != nil {
		return nil, 0, err
	}
	img, covered := finishAtlas(size, lin, owner)
	return img, covered, nil
}

// atlasTri is one triangle rasterizeAtlas found: the mesh it belongs to, its index in that mesh and its three vertex indices.
type atlasTri struct {
	mesh, tri int
	idx       [3]int
}

// atlasUncovered marks a texel no triangle covers in rasterizeAtlas's owner list.
const atlasUncovered = -1

// rasterizeAtlas finds, for every texel of a size x size atlas over meshes' UVs, the triangle whose colour it takes, in owner: the index into tris of the last triangle, in mesh and triangle order, whose UV triangle covers the texel's centre; for a triangle that covers no texel centre, -(index+2) on the texel holding its centroid, when no other triangle covered it; or atlasUncovered. Texel (x, y) is centred on UV ((x + 0.5) / size, (y + 0.5) / size), glTF's convention with V growing down the image. It runs in a fixed order, so the owners depend only on the inputs.
func rasterizeAtlas(size int, meshes []render3d.Mesh) ([]int32, []atlasTri) {
	owner := make([]int32, size*size)
	for i := range owner {
		owner[i] = atlasUncovered
	}
	var tris []atlasTri
	fs := float64(size)
	for mi, m := range meshes {
		n := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			n = len(m.Indices) / 3
		}
		for t := range n {
			at := atlasTri{mesh: mi, tri: t}
			for k := range 3 {
				at.idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					at.idx[k] = int(m.Indices[3*t+k])
				}
			}
			px, py, area := atlasTriUV(fs, &m, at)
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
					if _, in := atlasBary(px, py, area, x, y); in {
						owner[y*size+x] = id
						hit = true
					}
				}
			}
			if !hit {
				cx := min(max(int(math.Floor((px[0]+px[1]+px[2])/3)), 0), size-1)
				cy := min(max(int(math.Floor((py[0]+py[1]+py[2])/3)), 0), size-1)
				if owner[cy*size+cx] == atlasUncovered {
					owner[cy*size+cx] = -(id + 2)
				}
			}
		}
	}
	return owner, tris
}

// atlasTriUV is triangle t's UV corners in texels and twice its signed area.
func atlasTriUV(fs float64, m *render3d.Mesh, t atlasTri) (px, py [3]float64, area float64) {
	for k, vi := range t.idx {
		px[k], py[k] = float64(m.UVs[vi].X)*fs, float64(m.UVs[vi].Y)*fs
	}
	return px, py, (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
}

// atlasBary is the barycentric coordinates of texel (x, y)'s centre in the UV triangle (px, py) of twice the signed area area, and whether the centre lies in the triangle.
func atlasBary(px, py [3]float64, area float64, x, y int) ([3]float64, bool) {
	const eps = 1e-9
	cx, cy := float64(x)+0.5, float64(y)+0.5
	w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
	w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
	w2 := 1 - w0 - w1
	return [3]float64{w0, w1, w2}, w0 >= -eps && w1 >= -eps && w2 >= -eps
}

// atlasTexelBary is the triangle a texel with owner entry own takes its colour from and the barycentric coordinates there: of the texel's centre for a covering triangle, of the centroid for one that covered no texel centre. It reports false for an uncovered texel.
func atlasTexelBary(size int, meshes []render3d.Mesh, tris []atlasTri, own int32, x, y int) ([3]float64, atlasTri, bool) {
	switch {
	case own == atlasUncovered:
		return [3]float64{}, atlasTri{}, false
	case own < 0:
		return [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, tris[-own-2], true
	}
	t := tris[own]
	px, py, area := atlasTriUV(float64(size), &meshes[t.mesh], t)
	bw, _ := atlasBary(px, py, area, x, y)
	return bw, t, true
}

// finishAtlas turns the linear colours lin of the texels owner marks covered into an opaque 8-bit sRGB image: the covered texels are grown by dilateAtlas, and the texels left take the mean colour of the covered ones. It also returns how many texels were covered. Every loop runs in a fixed order, so the image depends only on its inputs.
func finishAtlas(size int, lin []float32, owner []int32) (*image.NRGBA, int) {
	return finishAtlasDilated(size, lin, owner, colorTextureDilation)
}

// finishAtlasDilated is finishAtlas growing the covered texels by passes texels.
func finishAtlasDilated(size int, lin []float32, owner []int32, passes int) (*image.NRGBA, int) {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == atlasUncovered {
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
	cov := dilateAtlasN(size, lin, owner, passes)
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

// dilateAtlas grows the texels owner marks covered by colorTextureDilation texels in lin, three values per texel, each pass giving every uncovered texel next to a covered one the mean of its covered neighbours, and returns which texels hold a value after it. Each pass reads only the texels covered before it began, and every loop runs in a fixed order, so the result depends only on its inputs.
func dilateAtlas(size int, lin []float32, owner []int32) []bool {
	return dilateAtlasN(size, lin, owner, colorTextureDilation)
}

// dilateAtlasN is dilateAtlas with passes passes.
func dilateAtlasN(size int, lin []float32, owner []int32, passes int) []bool {
	cov := make([]bool, size*size)
	for o, own := range owner {
		cov[o] = own != atlasUncovered
	}
	type fill struct {
		o       int
		r, g, b float32
	}
	var fills []fill
	for range passes {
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
	return cov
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
