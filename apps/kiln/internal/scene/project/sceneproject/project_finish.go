package sceneproject

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Edge-preserving flattening: a bilateral filter in Oklab, over the subject's pixels only.
const (
	flattenPasses = 3
	flattenRange  = 0.045 // Oklab distance at which a neighbour's weight falls to e^-1/2
	// flattenTileW and flattenTileH are the sides of the tiles the filter runs over.
	flattenTileW, flattenTileH = 256, 64
)

// flattenImage smooths the shading painted into lin (linear RGB, w x h) within mask by flattenPasses passes of a bilateral filter in Oklab whose radius grows with the image (one pixel per 300 of its longer side, at least 2), so soft gradients flatten towards the colour of their region while edges between regions, a range of Oklab distance flattenRange or more, stay. A pixel only averages pixels of its own group when group is not nil, so an atlas's charts never mix. strength, from 0 to 1, is how far each pixel moves from its colour towards the filtered one. Tiles run in parallel, each writing only its own pixels from the previous pass, so the result depends only on the inputs.
func FlattenImage(lin []float32, mask []bool, group []int32, w, h int, strength float64) {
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
			lab[i] = scenecore3.LinearToOklab([3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])})
		}
	}
	next := make([][3]float64, w*h)
	inv := 1 / (2 * flattenRange * flattenRange)
	// Two texels are as alike seen from either, so each pair's likeness is found once: a tile keeps those of its texels, and of the r around it, with the texels after them in reading order, for the last r+1 rows.
	side := 2*r + 1
	after := r*side + r
	same := math.Exp(-(0 * inv))
	for range flattenPasses {
		across := (w + flattenTileW - 1) / flattenTileW
		scenesculpt.Parallel(across*((h+flattenTileH-1)/flattenTileH), func(tile int) {
			x0, y0 := tile%across*flattenTileW, tile/across*flattenTileH
			x1, y1 := min(x0+flattenTileW, w), min(y0+flattenTileH, h)
			left, right := max(0, x0-r), min(x1+r, w)
			stride := (right - left) * after
			alike := make([]float64, (r+1)*stride)
			row := func(y int) []float64 { return alike[y%(r+1)*stride:][:stride] }
			for y := max(0, y0-r); y < y1; y++ {
				own := row(y)
				for x := left; x < right; x++ {
					o := y*w + x
					if !mask[o] {
						continue
					}
					c := lab[o]
					for k := range after {
						at := k + r + 1
						yy, xx := y+at/side, x+at%side-r
						if yy >= h || xx < 0 || xx >= w || !mask[yy*w+xx] || (group != nil && group[yy*w+xx] != group[o]) {
							continue
						}
						d := scenecore3.Sub3(lab[yy*w+xx], c)
						own[(x-left)*after+k] = math.Exp(-scenecore3.Dot3(d, d) * inv)
					}
				}
				if y < y0 {
					continue
				}
				for x := x0; x < x1; x++ {
					o := y*w + x
					if !mask[o] {
						continue
					}
					var s [3]float64
					ws := 0.0
					for dy := -r; dy <= r; dy++ {
						yy := y + dy
						if yy < 0 || yy >= h {
							continue
						}
						seen := own
						if dy < 0 {
							seen = row(yy)
						}
						for dx := -r; dx <= r; dx++ {
							xx := x + dx
							if xx < 0 || xx >= w || !mask[yy*w+xx] || (group != nil && group[yy*w+xx] != group[o]) {
								continue
							}
							e := same
							if at := dy*side + dx; at > 0 {
								e = own[(x-left)*after+at-1]
							} else if at < 0 {
								e = seen[(xx-left)*after-at-1]
							}
							n := lab[yy*w+xx]
							wt := spatial[(dy+r)*side+dx+r] * e
							s = scenecore1.Add3(s, scenesculpt.Scale3(n, wt))
							ws += wt
						}
					}
					next[o] = scenesculpt.Scale3(s, 1/ws)
				}
			}
		})
		lab, next = next, lab
	}
	strength = min(max(strength, 0), 1)
	for i := range lab {
		if mask[i] {
			c := scenecore3.OklabToLinear(lab[i])
			if strength < 1 {
				o := [3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])}
				c = scenecore1.Add3(o, scenesculpt.Scale3(scenecore3.Sub3(c, o), strength))
			}
			lin[3*i], lin[3*i+1], lin[3*i+2] = float32(max(c[0], 0)), float32(max(c[1], 0)), float32(max(c[2], 0))
		}
	}
}

// posterizeAtlas quantises img to k colours chosen by kmeansLab in Oklab over the surface's texels (class not 0), at most 262144 of them taken at a fixed stride; every pixel of img then takes its nearest centre. It returns the palette as '#rrggbb', darkest first. Every loop runs in a fixed order, so the palette depends only on the inputs.
func PosterizeAtlas(img *image.NRGBA, k int, class []uint8) []string {
	toLab := func(o int) [3]float64 {
		p := img.Pix[4*o:]
		return scenecore3.LinearToOklab([3]float64{float64(scenesculpt.SrgbByteToLinear(p[0])), float64(scenesculpt.SrgbByteToLinear(p[1])), float64(scenesculpt.SrgbByteToLinear(p[2]))})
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
		l := scenecore3.OklabToLinear(c)
		rgb[i] = [3]uint8{scenesculpt.LinearToSRGBByte(l[0]), scenesculpt.LinearToSRGBByte(l[1]), scenesculpt.LinearToSRGBByte(l[2])}
		pal[i] = fmt.Sprintf("#%02x%02x%02x", rgb[i][0], rgb[i][1], rgb[i][2])
	}
	n := img.Bounds().Dx() * img.Bounds().Dy()
	scenesculpt.ParallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			c := rgb[scenecore5.NearestLab(centres, toLab(o))]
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
		mean = scenecore1.Add3(mean, s)
	}
	mean = scenesculpt.Scale3(mean, 1/float64(len(samples)))
	d2 := func(a, b [3]float64) float64 { d := scenecore3.Sub3(a, b); return scenecore3.Dot3(d, d) }
	nearest := scenecore5.NearestLab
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
			sums[c] = scenecore1.Add3(sums[c], s)
			counts[c]++
		}
		for i := range centres {
			if counts[i] > 0 {
				centres[i] = scenesculpt.Scale3(sums[i], 1/float64(counts[i]))
			}
		}
	}
	return centres
}

// applyProjectAlpha writes alpha, three equal linear values per texel, into img's alpha after growing the charts by projectDilation texels as their colours were, so a cutout or blended part keeps the shape its own base colour's alpha gave it; the rest of the gutter stays opaque.
func ApplyProjectAlpha(img *image.NRGBA, size int, alpha []float32, owner []int32) {
	cov := scenesculpt.DilateAtlasN(size, alpha, owner, scenecore3.ProjectDilation)
	for o, c := range cov {
		if c {
			img.Pix[4*o+3] = uint8(math.Round(float64(min(max(alpha[3*o], 0), 1)) * 255))
		}
	}
}
