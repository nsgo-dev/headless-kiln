package sceneterraingen

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// ImagePBROptions configures ImageToPBR.
type ImagePBROptions struct {
	// Width and Height are the maps' size, powers of two in 64..MaxTextureSize; 0 takes each side of the image rounded down to one.
	Width, Height int
	// Blend is the fraction of each half of the texture over which a copy of the image wrapped by half its size fades in toward the edges, hiding the image's own seam (0..1); 0 keeps the image as it is.
	Blend float64
	// Bump scales the normal map's slopes (>= 0).
	Bump float64
	// Roughness is the range the derived height maps to, its max in hollows and min on ridges.
	Roughness [2]float64
	// Metallic is the uniform metalness.
	Metallic float64
	// Occlusion darkens the AO channel in the height's hollows (0..1).
	Occlusion float64
}

// DefaultImagePBROptions returns the options kiln texture -from starts from.
func DefaultImagePBROptions() ImagePBROptions {
	return ImagePBROptions{Blend: 0.5, Bump: 1, Roughness: [2]float64{0.55, 0.9}, Occlusion: 0.5}
}

// ImagePBRResult is the maps ImageToPBR derived and how visible the wrap seam was before and after.
type ImagePBRResult struct {
	*sceneproctex.ProcTexResult
	// SeamBefore and SeamAfter are the mean luminance step across the texture's wrap edges divided by the mean step between neighbouring texels inside it, for the resampled image and for the output: about 1 tiles invisibly, and the higher the more the edges show.
	SeamBefore, SeamAfter float64
}

// ImageToPBR turns a photo or a generated image into a seamlessly tiling PBR set: the image is centre-cropped to the maps' aspect and resampled, blended with copies of itself wrapped by half its width and then half its height so its edges meet (a variance-preserving blend, so the contrast stays), and its luminance, high-passed to drop lighting gradients, becomes the height, from which the normal, roughness and AO are derived. The base colour is the seamless image. It is an approximation for surfaces whose relief shows as shading, such as stone, bark or fabric, not a measured material.
func ImageToPBR(ctx context.Context, src image.Image, opts ImagePBROptions) (*ImagePBRResult, error) {
	b := src.Bounds()
	if b.Dx() < 2 || b.Dy() < 2 {
		return nil, fmt.Errorf("image is %dx%d, too small to make a texture from", b.Dx(), b.Dy())
	}
	w, h := opts.Width, opts.Height
	if w == 0 {
		w = floorPow2Texture(b.Dx())
	}
	if h == 0 {
		h = floorPow2Texture(b.Dy())
	}
	if !scenecore5.IsValidTextureSize(w) || !scenecore5.IsValidTextureSize(h) {
		return nil, fmt.Errorf("size must be powers of two in 64..%d, got %dx%d", scenecore3.MaxTextureSize, w, h)
	}
	if math.IsNaN(opts.Blend) || opts.Blend < 0 || opts.Blend > 1 {
		return nil, fmt.Errorf("seam blend must be in [0, 1], got %v", opts.Blend)
	}
	if math.IsNaN(opts.Bump) || math.IsInf(opts.Bump, 0) || opts.Bump < 0 {
		return nil, fmt.Errorf("bump must be non-negative, got %v", opts.Bump)
	}
	col := resampleLinear(src, w, h)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lum := func(c [][3]float64) []float64 {
		out := make([]float64, len(c))
		for i, v := range c {
			out[i] = 0.2126*v[0] + 0.7152*v[1] + 0.0722*v[2]
		}
		return out
	}
	res := &ImagePBRResult{SeamBefore: seamScore(lum(col), w, h)}
	if opts.Blend > 0 {
		col = wrapBlend(col, w, h, opts.Blend, true)
		col = wrapBlend(col, w, h, opts.Blend, false)
	}
	l := lum(col)
	res.SeamAfter = seamScore(l, w, h)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Height: luminance minus its wide periodic blur, so the light falling across the photo does not read as slope.
	r := max(1, min(w, h)/8)
	low := boxBlurWrap(boxBlurWrap(l, w, h, r), w, h, r)
	height := make([]float64, len(l))
	for i := range l {
		height[i] = l[i] - low[i]
	}
	height = normalizedHeight(height)
	near := boxBlurWrap(height, w, h, max(1, min(w, h)/64))
	var cavMax float64
	for i := range height {
		cavMax = max(cavMax, near[i]-height[i])
	}

	out := &sceneproctex.ProcTexResult{
		Width: w, Height: h,
		BaseColor: image.NewNRGBA(image.Rect(0, 0, w, h)),
		Normal:    image.NewNRGBA(image.Rect(0, 0, w, h)),
		ORM:       image.NewNRGBA(image.Rect(0, 0, w, h)),
		HeightMap: image.NewGray16(image.Rect(0, 0, w, h)),
	}
	r0, r1 := scenesculpt.ClampF64(opts.Roughness[0], 0, 1), scenesculpt.ClampF64(opts.Roughness[1], 0, 1)
	metal := scenesculpt.ClampF64(opts.Metallic, 0, 1)
	grad := opts.Bump * float64(min(w, h)) / 32
	var sumR, sumAO float64
	for y := range h {
		for x := range w {
			i := y*w + x
			c := col[i]
			px := out.BaseColor.Pix[4*i:]
			px[0], px[1], px[2], px[3] = sceneproctex.LinearFloatToSRGBByte(c[0]), sceneproctex.LinearFloatToSRGBByte(c[1]), sceneproctex.LinearFloatToSRGBByte(c[2]), 255
			dx := height[y*w+(x+1)&(w-1)] - height[y*w+(x-1)&(w-1)]
			dy := height[((y+1)&(h-1))*w+x] - height[((y-1)&(h-1))*w+x]
			n := scenesculpt.Unit3([3]float64{-dx * 0.5 * grad, dy * 0.5 * grad, 1})
			np := out.Normal.Pix[4*i:]
			np[0], np[1], np[2], np[3] = uint8(math.Round((n[0]*0.5+0.5)*255)), uint8(math.Round((n[1]*0.5+0.5)*255)), uint8(math.Round((n[2]*0.5+0.5)*255)), 255
			rough := r1 + (r0-r1)*height[i]
			ao := 1.0
			if cavMax > 0 {
				ao = 1 - scenesculpt.ClampF64(opts.Occlusion, 0, 1)*scenesculpt.ClampF64((near[i]-height[i])/cavMax, 0, 1)
			}
			op := out.ORM.Pix[4*i:]
			op[0], op[1], op[2], op[3] = uint8(math.Round(ao*255)), uint8(math.Round(rough*255)), uint8(math.Round(metal*255)), 255
			v := uint16(math.Round(height[i] * 65535))
			out.HeightMap.Pix[2*i], out.HeightMap.Pix[2*i+1] = uint8(v>>8), uint8(v)
			sumR += rough
			sumAO += ao
		}
	}
	n := float64(w * h)
	out.MeanRoughness = math.Round(sumR/n*1e4) / 1e4
	out.MeanMetallic = metal
	out.MeanAO = math.Round(sumAO/n*1e4) / 1e4
	res.SeamBefore = math.Round(res.SeamBefore*1e3) / 1e3
	res.SeamAfter = math.Round(res.SeamAfter*1e3) / 1e3
	res.ProcTexResult = out
	return res, nil
}

// floorPow2Texture is the largest power of two at most n, kept within 64..MaxTextureSize.
func floorPow2Texture(n int) int {
	p := 64
	for p*2 <= n && p < scenecore3.MaxTextureSize {
		p *= 2
	}
	return p
}

// resampleLinear centre-crops src to the aspect of w x h and resamples it to that size in linear light, averaging 4x4 bilinear samples per texel so a larger image is filtered rather than skipped.
func resampleLinear(src image.Image, w, h int) [][3]float64 {
	b := src.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())
	cw, ch := sw, sh
	if sw*float64(h) > sh*float64(w) {
		cw = sh * float64(w) / float64(h)
	} else {
		ch = sw * float64(h) / float64(w)
	}
	ox, oy := (sw-cw)/2, (sh-ch)/2
	lin := make([][3]float64, b.Dx()*b.Dy())
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := sceneproctex.ColorToNormRGBA(src.At(b.Min.X+x, b.Min.Y+y))
			lin[y*b.Dx()+x] = sceneproctex.SrgbVecToLinear([3]float64{c[0], c[1], c[2]})
		}
	}
	at := func(fx, fy float64) [3]float64 {
		fx, fy = fx-0.5, fy-0.5
		x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
		tx, ty := fx-float64(x0), fy-float64(y0)
		get := func(x, y int) [3]float64 {
			return lin[sceneproctex.ClampInt(y, 0, b.Dy()-1)*b.Dx()+sceneproctex.ClampInt(x, 0, b.Dx()-1)]
		}
		return sceneproctex.LerpRGB(sceneproctex.LerpRGB(get(x0, y0), get(x0+1, y0), tx), sceneproctex.LerpRGB(get(x0, y0+1), get(x0+1, y0+1), tx), ty)
	}
	out := make([][3]float64, w*h)
	sx, sy := cw/float64(w), ch/float64(h)
	for y := range h {
		for x := range w {
			var acc [3]float64
			for j := range 4 {
				for i := range 4 {
					c := at(ox+(float64(x)+(float64(i)+0.5)/4)*sx, oy+(float64(y)+(float64(j)+0.5)/4)*sy)
					acc = [3]float64{acc[0] + c[0], acc[1] + c[1], acc[2] + c[2]}
				}
			}
			out[y*w+x] = sceneproctex.ScaleRGB(acc, 1.0/16)
		}
	}
	return out
}

// wrapBlend blends c with its copy wrapped by half the texture along x (or y): the copy, whose content is continuous across the texture's edge, takes over toward that edge over blend of each half, and the original, whose own seam the copy carries in the middle, keeps the middle. The blend preserves variance around the mean, so the overlap does not wash out. The result tiles along that axis, and blending along the other axis afterwards keeps it tiling.
func wrapBlend(c [][3]float64, w, h int, blend float64, alongX bool) [][3]float64 {
	var mean [3]float64
	for _, v := range c {
		mean = [3]float64{mean[0] + v[0], mean[1] + v[1], mean[2] + v[2]}
	}
	mean = sceneproctex.ScaleRGB(mean, 1/float64(len(c)))
	out := make([][3]float64, len(c))
	for y := range h {
		for x := range w {
			n, p := w, x
			sx, sy := (x+w/2)%w, y
			if !alongX {
				n, p = h, y
				sx, sy = x, (y+h/2)%h
			}
			d := min(float64(p)+0.5, float64(n-p)-0.5) / (float64(n) / 2)
			a := sceneproctex.Smoothstep(0, blend, d)
			bw := 1 - a
			norm := 1 / math.Sqrt(a*a+bw*bw)
			o, s := c[y*w+x], c[sy*w+sx]
			for k := range 3 {
				out[y*w+x][k] = scenesculpt.ClampF64(mean[k]+((o[k]-mean[k])*a+(s[k]-mean[k])*bw)*norm, 0, 1)
			}
		}
	}
	return out
}

// seamScore is the mean step across the wrap edges of a w x h field over the mean step between neighbours inside it.
func seamScore(f []float64, w, h int) float64 {
	var inner, edge float64
	var ni, ne int
	for y := range h {
		for x := range w {
			v := f[y*w+x]
			if x+1 < w {
				inner += math.Abs(v - f[y*w+x+1])
				ni++
			} else {
				edge += math.Abs(v - f[y*w])
				ne++
			}
			if y+1 < h {
				inner += math.Abs(v - f[(y+1)*w+x])
				ni++
			} else {
				edge += math.Abs(v - f[x])
				ne++
			}
		}
	}
	if inner == 0 {
		return 1
	}
	return (edge / float64(ne)) / (inner / float64(ni))
}

// boxBlurWrap is a periodic box blur of radius r along x, then y.
func boxBlurWrap(f []float64, w, h, r int) []float64 {
	tmp := slices.Clone(f)
	inv := 1 / float64(2*r+1)
	for y := range h {
		for x := range w {
			var s float64
			for k := -r; k <= r; k++ {
				s += f[y*w+sceneproctex.ModInt(x+k, w)]
			}
			tmp[y*w+x] = s * inv
		}
	}
	out := make([]float64, len(f))
	for y := range h {
		for x := range w {
			var s float64
			for k := -r; k <= r; k++ {
				s += tmp[sceneproctex.ModInt(y+k, h)*w+x]
			}
			out[y*w+x] = s * inv
		}
	}
	return out
}
