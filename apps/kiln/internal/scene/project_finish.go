package scene

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
)

// linearToOklab converts a linear sRGB colour to Oklab.
func linearToOklab(c [3]float64) [3]float64 {
	l := 0.4122214708*c[0] + 0.5363325363*c[1] + 0.0514459929*c[2]
	m := 0.2119034982*c[0] + 0.6806995451*c[1] + 0.1073969566*c[2]
	s := 0.0883024619*c[0] + 0.2817188376*c[1] + 0.6299787005*c[2]
	l, m, s = math.Cbrt(l), math.Cbrt(m), math.Cbrt(s)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// oklabToLinear converts an Oklab colour back to linear sRGB.
func oklabToLinear(c [3]float64) [3]float64 {
	l := c[0] + 0.3963377774*c[1] + 0.2158037573*c[2]
	m := c[0] - 0.1055613458*c[1] - 0.0638541728*c[2]
	s := c[0] - 0.0894841775*c[1] - 1.2914855480*c[2]
	l, m, s = l*l*l, m*m*m, s*s*s
	return [3]float64{
		4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
}

// Edge-preserving flattening: a bilateral filter in Oklab, over the subject's pixels only.
const (
	flattenPasses = 3
	flattenRange  = 0.045 // Oklab distance at which a neighbour's weight falls to e^-1/2
)

// flattenImage smooths the shading painted into lin (linear RGB, w x h) within mask by flattenPasses passes of a bilateral filter in Oklab whose radius grows with the image (one pixel per 300 of its longer side, at least 2), so soft gradients flatten towards the colour of their region while edges between regions, a range of Oklab distance flattenRange or more, stay. A pixel only averages pixels of its own group when group is not nil, so an atlas's charts never mix. strength, from 0 to 1, is how far each pixel moves from its colour towards the filtered one. Rows run in parallel, each writing only its own pixels from the previous pass, so the result depends only on the inputs.
func flattenImage(lin []float32, mask []bool, group []int32, w, h int, strength float64) {
	r := max(2, int(math.Round(float64(max(w, h))/300)))
	sig := float64(r) / 2
	spatial := make([]float64, (2*r+1)*(2*r+1))
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			spatial[(dy+r)*(2*r+1)+dx+r] = math.Exp(-float64(dx*dx+dy*dy) / (2 * sig * sig))
		}
	}
	lab := make([][3]float64, w*h)
	for i := range lab {
		if mask[i] {
			lab[i] = linearToOklab([3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])})
		}
	}
	next := make([][3]float64, w*h)
	inv := 1 / (2 * flattenRange * flattenRange)
	for range flattenPasses {
		parallel(h, func(y int) {
			for x := range w {
				o := y*w + x
				if !mask[o] {
					continue
				}
				c := lab[o]
				var s [3]float64
				ws := 0.0
				for dy := -r; dy <= r; dy++ {
					yy := y + dy
					if yy < 0 || yy >= h {
						continue
					}
					for dx := -r; dx <= r; dx++ {
						xx := x + dx
						if xx < 0 || xx >= w || !mask[yy*w+xx] || (group != nil && group[yy*w+xx] != group[o]) {
							continue
						}
						n := lab[yy*w+xx]
						d := sub3(n, c)
						wt := spatial[(dy+r)*(2*r+1)+dx+r] * math.Exp(-dot3(d, d)*inv)
						s = add3(s, scale3(n, wt))
						ws += wt
					}
				}
				next[o] = scale3(s, 1/ws)
			}
		})
		lab, next = next, lab
	}
	strength = min(max(strength, 0), 1)
	for i := range lab {
		if mask[i] {
			c := oklabToLinear(lab[i])
			if strength < 1 {
				o := [3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])}
				c = add3(o, scale3(sub3(c, o), strength))
			}
			lin[3*i], lin[3*i+1], lin[3*i+2] = float32(max(c[0], 0)), float32(max(c[1], 0)), float32(max(c[2], 0))
		}
	}
}

// posterizeAtlas quantises img to k colours chosen by kmeansLab in Oklab over the surface's texels (class not 0), at most 262144 of them taken at a fixed stride; every pixel of img then takes its nearest centre. It returns the palette as '#rrggbb', darkest first. Every loop runs in a fixed order, so the palette depends only on the inputs.
func posterizeAtlas(img *image.NRGBA, k int, class []uint8) []string {
	toLab := func(o int) [3]float64 {
		p := img.Pix[4*o:]
		return linearToOklab([3]float64{float64(srgbByteToLinear(p[0])), float64(srgbByteToLinear(p[1])), float64(srgbByteToLinear(p[2]))})
	}
	var surface []int
	for o, c := range class {
		if c != 0 {
			surface = append(surface, o)
		}
	}
	if len(surface) == 0 {
		return nil
	}
	stride := (len(surface) + 262143) / 262144
	var samples [][3]float64
	for i := 0; i < len(surface); i += stride {
		samples = append(samples, toLab(surface[i]))
	}
	centres := kmeansLab(samples, k)
	slices.SortStableFunc(centres, func(a, b [3]float64) int { return cmp.Compare(a[0], b[0]) })
	rgb := make([][3]uint8, len(centres))
	pal := make([]string, len(centres))
	for i, c := range centres {
		l := oklabToLinear(c)
		rgb[i] = [3]uint8{linearToSRGBByte(l[0]), linearToSRGBByte(l[1]), linearToSRGBByte(l[2])}
		pal[i] = fmt.Sprintf("#%02x%02x%02x", rgb[i][0], rgb[i][1], rgb[i][2])
	}
	n := img.Bounds().Dx() * img.Bounds().Dy()
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			c := rgb[nearestLab(centres, toLab(o))]
			p := img.Pix[4*o : 4*o+3 : 4*o+3]
			p[0], p[1], p[2] = c[0], c[1], c[2]
		}
	})
	return pal
}

// kmeansLab clusters samples (Oklab colours, or any 3-vectors) into at most k centres: started from the sample nearest their mean and then each farthest from the centres so far, and refined by 16 Lloyd passes. Every loop runs in a fixed order, so the centres depend only on the inputs.
func kmeansLab(samples [][3]float64, k int) [][3]float64 {
	k = min(k, len(samples))
	var mean [3]float64
	for _, s := range samples {
		mean = add3(mean, s)
	}
	mean = scale3(mean, 1/float64(len(samples)))
	d2 := func(a, b [3]float64) float64 { d := sub3(a, b); return dot3(d, d) }
	nearest := nearestLab
	centres := [][3]float64{samples[nearest(samples, mean)]}
	minD := make([]float64, len(samples))
	for i, s := range samples {
		minD[i] = d2(s, centres[0])
	}
	for len(centres) < k {
		bi := 0
		for i, d := range minD {
			if d > minD[bi] {
				bi = i
			}
		}
		if minD[bi] == 0 {
			break
		}
		centres = append(centres, samples[bi])
		for i, s := range samples {
			minD[i] = min(minD[i], d2(s, samples[bi]))
		}
	}
	for range 16 {
		sums := make([][3]float64, len(centres))
		counts := make([]int, len(centres))
		for _, s := range samples {
			c := nearest(centres, s)
			sums[c] = add3(sums[c], s)
			counts[c]++
		}
		for i := range centres {
			if counts[i] > 0 {
				centres[i] = scale3(sums[i], 1/float64(counts[i]))
			}
		}
	}
	return centres
}

// nearestLab is the index of the centre of cs nearest s, the first on a tie.
func nearestLab(cs [][3]float64, s [3]float64) int {
	bi, bd := 0, math.Inf(1)
	for i, c := range cs {
		d := sub3(c, s)
		if dd := dot3(d, d); dd < bd {
			bi, bd = i, dd
		}
	}
	return bi
}

// applyProjectAlpha writes alpha, three equal linear values per texel, into img's alpha after growing the charts by projectDilation texels as their colours were, so a cutout or blended part keeps the shape its own base colour's alpha gave it; the rest of the gutter stays opaque.
func applyProjectAlpha(img *image.NRGBA, size int, alpha []float32, owner []int32) {
	cov := dilateAtlasN(size, alpha, owner, projectDilation)
	for o, c := range cov {
		if c {
			img.Pix[4*o+3] = uint8(math.Round(float64(min(max(alpha[3*o], 0), 1)) * 255))
		}
	}
}
