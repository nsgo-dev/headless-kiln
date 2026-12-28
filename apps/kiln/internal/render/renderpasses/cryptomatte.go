package renderpasses

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Cycles-style Cryptomatte object ID matte and local luminance variance AOV pass names.
const (
	PassCryptomatte = "cryptomatte"
	PassVariance    = "variance"
)

const cryptomatteSubSamples = 4 // 4x4 = 16 subsamples per output pixel

// 4x4 = 16 subsamples per output pixel

// MurmurHash3_32 computes the standard 32-bit MurmurHash3 (x86_32) hash of data with seed.
func MurmurHash3_32(data []byte, seed uint32) uint32 {
	const (
		c1 uint32 = 0xcc9e2d51
		c2 uint32 = 0x1b873593
	)
	h := seed
	n := len(data)
	nBlocks := n / 4
	for i := range nBlocks {
		k := binary.LittleEndian.Uint32(data[i*4 : i*4+4])
		k *= c1
		k = bits.RotateLeft32(k, 15)
		k *= c2
		h ^= k
		h = bits.RotateLeft32(h, 13)
		h = h*5 + 0xe6546b64
	}
	tail := data[nBlocks*4:]
	var k1 uint32
	switch len(tail) {
	case 3:
		k1 ^= uint32(tail[2]) << 16
		fallthrough
	case 2:
		k1 ^= uint32(tail[1]) << 8
		fallthrough
	case 1:
		k1 ^= uint32(tail[0])
		k1 *= c1
		k1 = bits.RotateLeft32(k1, 15)
		k1 *= c2
		h ^= k1
	}
	h ^= uint32(n)
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

// CryptomatteHashToFloat32 converts a 32-bit hash into a Cryptomatte-compliant IEEE-754 float32 by clamping the exponent out of denormal/zero (0) and Inf/NaN (255).
func CryptomatteHashToFloat32(h uint32) float32 {
	mantissa := h & ((1 << 23) - 1)
	exp := (h >> 23) & 0xff
	if exp == 0 {
		exp = 1
	} else if exp == 0xff {
		exp = 0xfe
	}
	sign := h & 0x80000000
	return math.Float32frombits(sign | (exp << 23) | mantissa)
}

// CryptomatteHash returns the deterministic MurmurHash3-32 float32 ID for name, or 0 for an empty name.
func CryptomatteHash(name string) float32 {
	if name == "" {
		return 0
	}
	return CryptomatteHashToFloat32(MurmurHash3_32([]byte(name), 0))
}

// CryptomatteHashHex returns the 8-character lowercase hexadecimal representation of CryptomatteHash(name)'s IEEE-754 float32 bits, as stored in a standard Cryptomatte manifest JSON.
func CryptomatteHashHex(name string) string {
	return fmt.Sprintf("%08x", math.Float32bits(CryptomatteHash(name)))
}

func cryptomatteObjectName(idx int, d *scenemodel.Drawable) string {
	if d != nil && d.Object != "" {
		return d.Object
	}
	return fmt.Sprintf("object_%d", idx)
}

// CryptomatteManifest returns the standard Cryptomatte manifest mapping each scene object name to its 8-character lowercase hex MurmurHash3-32 float32 ID.
func CryptomatteManifest(b *scenemodel.Built) map[string]string {
	if b == nil {
		return nil
	}
	out := make(map[string]string)
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		name := cryptomatteObjectName(di, d)
		out[name] = CryptomatteHashHex(name)
	}
	for _, t := range b.TerrainList {
		if t != nil && t.Object != "" {
			out[t.Object] = CryptomatteHashHex(t.Object)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RenderCryptomatte renders a 4x4 subpixel supersampled anti-aliased Cycles Cryptomatte pass.
// It returns an anti-aliased RGBA preview image and four exact float32 OpenEXR channels (CryptoObject00.R/G/B/A) storing Rank 0 and Rank 1 MurmurHash3-32 float32 IDs and coverage weights.
func RenderCryptomatte(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, []PassChannel) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	nPix := max(0, w*h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r0ID := make([]float32, nPix)
	r0Cov := make([]float32, nPix)
	r1ID := make([]float32, nPix)
	r1Cov := make([]float32, nPix)
	chans := []PassChannel{
		{Name: "CryptoObject00.R", Data: r0ID, Float32: true},
		{Name: "CryptoObject00.G", Data: r0Cov, Float32: true},
		{Name: "CryptoObject00.B", Data: r1ID, Float32: true},
		{Name: "CryptoObject00.A", Data: r1Cov, Float32: true},
	}
	for i := range nPix {
		img.Pix[i*4+3] = 255
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return img, chans
	}

	// Build 1-based object tables for deterministic lookup during subpixel resolution.
	numDraw := len(b.Drawables)
	objHashes := make([]float32, numDraw+1)
	objColors := make([]color.RGBA, numDraw+1)
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		name := cryptomatteObjectName(di, d)
		objHashes[di+1] = CryptomatteHash(name)
		objColors[di+1] = rendercore.Rgba8(scenemodel.ObjectIDColor(name))
	}
	subObj, subW := rasterizeObjectSubsamples(b, cam, fullW, fullH, region)

	const invTotal = float32(1.0 / (cryptomatteSubSamples * cryptomatteSubSamples))
	type rankEntry struct {
		oid   uint32
		count int
	}
	var entries [cryptomatteSubSamples * cryptomatteSubSamples]rankEntry

	for y := range h {
		for x := range w {
			nEntries := 0
			baseY := y * cryptomatteSubSamples
			baseX := x * cryptomatteSubSamples
			for sy := range cryptomatteSubSamples {
				row := (baseY + sy) * subW
				for sx := range cryptomatteSubSamples {
					oid := subObj[row+baseX+sx]
					if oid == 0 {
						continue
					}
					found := false
					for ei := range nEntries {
						if entries[ei].oid == oid {
							entries[ei].count++
							found = true
							break
						}
					}
					if !found {
						entries[nEntries] = rankEntry{oid: oid, count: 1}
						nEntries++
					}
				}
			}
			pixIdx := y*w + x
			if nEntries == 0 {
				continue
			}
			// Deterministic insertion sort: highest coverage first, then lowest oid on ties.
			for i := 1; i < nEntries; i++ {
				cur := entries[i]
				j := i - 1
				for j >= 0 && (entries[j].count < cur.count || (entries[j].count == cur.count && entries[j].oid > cur.oid)) {
					entries[j+1] = entries[j]
					j--
				}
				entries[j+1] = cur
			}
			r0ID[pixIdx] = objHashes[entries[0].oid]
			r0Cov[pixIdx] = float32(entries[0].count) * invTotal
			if nEntries >= 2 {
				r1ID[pixIdx] = objHashes[entries[1].oid]
				r1Cov[pixIdx] = float32(entries[1].count) * invTotal
			}

			// Anti-aliased RGBA preview blending all covered objects by subpixel weight.
			var sumR, sumG, sumB float64
			for ei := range nEntries {
				wt := float64(entries[ei].count) * float64(invTotal)
				c := objColors[entries[ei].oid]
				sumR += float64(c.R) * wt
				sumG += float64(c.G) * wt
				sumB += float64(c.B) * wt
			}
			off := pixIdx * 4
			img.Pix[off+0] = renderlookdev.ClampByte(sumR)
			img.Pix[off+1] = renderlookdev.ClampByte(sumG)
			img.Pix[off+2] = renderlookdev.ClampByte(sumB)
			img.Pix[off+3] = 255
		}
	}
	return img, chans
}

// rasterizeObjectSubsamples depth-tests every visible drawable into a cryptomatteSubSamples x cryptomatteSubSamples grid per region pixel and returns, per subsample, the 1-based index into b.Drawables of the frontmost drawable (0 for none) and the subsample row width.
func rasterizeObjectSubsamples(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) ([]uint32, int) {
	w, h := region.Dx(), region.Dy()
	subW, subH := w*cryptomatteSubSamples, h*cryptomatteSubSamples
	nSub := subW * subH
	subZ := make([]float32, nSub)
	subObj := make([]uint32, nSub)
	inf := float32(math.Inf(1))
	for i := range subZ {
		subZ[i] = inf
	}

	vp := cam.ViewProj()
	fw := float32(fullW * cryptomatteSubSamples)
	fh := float32(fullH * cryptomatteSubSamples)
	offX := float32(region.Min.X * cryptomatteSubSamples)
	offY := float32(region.Min.Y * cryptomatteSubSamples)
	const nearEps = float32(1e-4)

	for di, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !renderlookdev.NodeVisible(d.Node) {
			continue
		}
		oid := uint32(di + 1)

		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			if len(m.Positions) < 3 {
				continue
			}
			mvp := vp.Mul(wm)
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var idx [3]int
				if indexed {
					idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
				} else {
					idx = [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
				}
				if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
					continue
				}
				var tri [3]renderlookdev.ClipVertex
				for k := range 3 {
					tri[k].Clip = mvp.MulVec4(m.Positions[idx[k]].Vec4(1))
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := renderlookdev.ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					rasterizeCryptomatteTri(subZ, subObj, oid, subW, subH, fw, fh, offX, offY, poly[0], poly[k], poly[k+1])
				}
			}
		}
	}
	return subObj, subW
}

func rasterizeCryptomatteTri(
	zbuf []float32,
	objBuf []uint32,
	oid uint32,
	w, h int,
	fw, fh, offX, offY float32,
	v0, v1, v2 renderlookdev.ClipVertex,
) {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0, z0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY, v0.Clip.Z*invW0
	x1, y1, z1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY, v1.Clip.Z*invW1
	x2, y2, z2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY, v2.Clip.Z*invW2

	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(float64(area)) < 1e-4 {
		return
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
	maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
	minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return
	}
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		row := y * w
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invArea
			w2 := 1 - w0 - w1
			if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
				continue
			}
			z := w0*z0 + w1*z1 + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := row + x
			if z >= zbuf[idx] {
				continue
			}
			zbuf[idx] = z
			objBuf[idx] = oid
		}
	}
}

// RenderVarianceFromLinear computes a local 3x3 luminance variance heatmap and exact float32 variance.Y channel from a linear HDR image.
func RenderVarianceFromLinear(lin *LinearImage) (*image.RGBA, []PassChannel) {
	if lin == nil || lin.Width <= 0 || lin.Height <= 0 || len(lin.Pix) != lin.Width*lin.Height*4 {
		return emptyVariancePass(0, 0)
	}
	w, h := lin.Width, lin.Height
	luma := make([]float64, w*h)
	for i := range w * h {
		off := i * 4
		luma[i] = 0.2126*float64(lin.Pix[off+0]) + 0.7152*float64(lin.Pix[off+1]) + 0.0722*float64(lin.Pix[off+2])
	}
	return renderVarianceFromLuma(luma, w, h)
}

// RenderVarianceFromCameraImage computes a local 3x3 luminance variance heatmap and exact float32 variance.Y channel from a path-traced CameraImage.
func RenderVarianceFromCameraImage(ci *lightbake.CameraImage) (*image.RGBA, []PassChannel) {
	if ci == nil || ci.Width <= 0 || ci.Height <= 0 || len(ci.Pix) != ci.Width*ci.Height {
		return emptyVariancePass(0, 0)
	}
	w, h := ci.Width, ci.Height
	luma := make([]float64, w*h)
	for i, c := range ci.Pix {
		luma[i] = renderlookdev.Vec3Luma(c)
	}
	return renderVarianceFromLuma(luma, w, h)
}

// RenderVarianceFromImage computes a local 3x3 linear luminance variance heatmap and exact float32 variance.Y channel from an sRGB image.
func RenderVarianceFromImage(src image.Image) (*image.RGBA, []PassChannel) {
	if src == nil {
		return emptyVariancePass(0, 0)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return emptyVariancePass(0, 0)
	}
	luma := make([]float64, w*h)
	if rgba, ok := src.(*image.RGBA); ok {
		for y := range h {
			rowOff := (b.Min.Y + y - rgba.Rect.Min.Y) * rgba.Stride
			for x := range w {
				off := rowOff + (b.Min.X+x-rgba.Rect.Min.X)*4
				r := float64(srgbToLinearF32(float64(rgba.Pix[off+0]) / 255.0))
				g := float64(srgbToLinearF32(float64(rgba.Pix[off+1]) / 255.0))
				bl := float64(srgbToLinearF32(float64(rgba.Pix[off+2]) / 255.0))
				luma[y*w+x] = 0.2126*r + 0.7152*g + 0.0722*bl
			}
		}
	} else {
		for y := range h {
			for x := range w {
				r16, g16, b16, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				r := float64(srgbToLinearF32(float64(r16) / 65535.0))
				g := float64(srgbToLinearF32(float64(g16) / 65535.0))
				bl := float64(srgbToLinearF32(float64(b16) / 65535.0))
				luma[y*w+x] = 0.2126*r + 0.7152*g + 0.0722*bl
			}
		}
	}
	return renderVarianceFromLuma(luma, w, h)
}

func emptyVariancePass(w, h int) (*image.RGBA, []PassChannel) {
	n := max(0, w*h)
	img := image.NewRGBA(image.Rect(0, 0, max(0, w), max(0, h)))
	for i := range n {
		img.Pix[i*4+3] = 255
	}
	return img, []PassChannel{{Name: "variance.Y", Data: make([]float32, n), Float32: true}}
}

func renderVarianceFromLuma(luma []float64, w, h int) (*image.RGBA, []PassChannel) {
	n := w * h
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	vCh := make([]float32, n)

	for y := range h {
		y0 := max(0, y-1)
		y1 := min(h-1, y+1)
		for x := range w {
			x0 := max(0, x-1)
			x1 := min(w-1, x+1)
			var sum float64
			var cnt int
			for ny := y0; ny <= y1; ny++ {
				row := ny * w
				for nx := x0; nx <= x1; nx++ {
					sum += luma[row+nx]
					cnt++
				}
			}
			mean := sum / float64(cnt)
			var sumSq float64
			for ny := y0; ny <= y1; ny++ {
				row := ny * w
				for nx := x0; nx <= x1; nx++ {
					d := luma[row+nx] - mean
					sumSq += d * d
				}
			}
			v := sumSq / float64(cnt)
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			idx := y*w + x
			vCh[idx] = float32(v)
			c := varianceHeatmapColor(math.Sqrt(v))
			off := idx * 4
			img.Pix[off+0] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = 255
		}
	}
	return img, []PassChannel{{Name: "variance.Y", Data: vCh, Float32: true}}
}

// varianceHeatmapColor maps local luminance standard deviation to a false-color noise heatmap:
// 0 = black (converged), low = blue/cyan, medium = green/yellow, high (>= 0.25) = red.
func varianceHeatmapColor(stddev float64) color.RGBA {
	if stddev <= 1e-6 || math.IsNaN(stddev) {
		return color.RGBA{A: 255}
	}
	t := stddev / 0.25
	if t > 1 {
		t = 1
	}
	stops := [5][3]float64{
		{8, 12, 28},    // 0.00: deep navy
		{20, 100, 210}, // 0.25: blue
		{30, 200, 110}, // 0.50: green
		{245, 200, 40}, // 0.75: yellow
		{240, 40, 30},  // 1.00: red
	}
	scaled := t * 4.0
	seg := int(scaled)
	if seg >= 4 {
		return color.RGBA{R: uint8(stops[4][0]), G: uint8(stops[4][1]), B: uint8(stops[4][2]), A: 255}
	}
	f := scaled - float64(seg)
	a, b := stops[seg], stops[seg+1]
	return color.RGBA{
		R: renderlookdev.ClampByte(a[0] + (b[0]-a[0])*f),
		G: renderlookdev.ClampByte(a[1] + (b[1]-a[1])*f),
		B: renderlookdev.ClampByte(a[2] + (b[2]-a[2])*f),
		A: 255,
	}
}
