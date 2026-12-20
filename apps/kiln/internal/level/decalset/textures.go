package decalset

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// Texture is one decal's images: the colour with its alpha mask and, for the decalgen kinds, a tangent-space normal map in glTF's convention.
type Texture struct {
	Name   string
	Albedo *image.NRGBA
	Normal *image.NRGBA
}

// sheetKinds are the kinds kiln decalgen draws; MakeTextures splits its sheet into one image per decal, since a scene's decal names a whole texture and no atlas rectangle (https://github.com/nsgo-dev/nsgo-game/issues/4219).
var sheetKinds = map[string]mediatrimsheet.DecalType{"crack": mediatrimsheet.DecalCrack, "scorch": mediatrimsheet.DecalScorch, "bullet-hole": mediatrimsheet.DecalBulletHole}

// MakeTextures draws the textures names lists ("<kind>_<variant>") at size pixels square from seed, in the order given.
func MakeTextures(names []string, size int, seed uint64) ([]Texture, error) {
	if size < mediatrimsheet.MinDecalCellSize || size > mediatrimsheet.MaxDecalCellSize {
		return nil, fmt.Errorf("texture size must be in [%d, %d], got %d", mediatrimsheet.MinDecalCellSize, mediatrimsheet.MaxDecalCellSize, size)
	}
	var sheet *mediatrimsheet.DecalResult
	var sheetTypes []string
	for _, n := range names {
		kind, _, _ := splitName(n)
		if _, ok := sheetKinds[kind]; ok && sheet == nil {
			// One sheet holds every variant of the decalgen kinds, each cell drawn from its own seed.
			var types []mediatrimsheet.DecalType
			for _, k := range []string{"crack", "scorch", "bullet-hole"} {
				for v := 1; v <= variants; v++ {
					types = append(types, sheetKinds[k])
					sheetTypes = append(sheetTypes, fmt.Sprintf("%s_%d", k, v))
				}
			}
			var err error
			if sheet, err = mediatrimsheet.GenerateDecal(mediatrimsheet.DecalOptions{Types: types, CellSize: size, Seed: int64(seed & math.MaxInt64)}); err != nil {
				return nil, err
			}
		}
	}
	out := make([]Texture, 0, len(names))
	for _, n := range names {
		kind, _, err := splitName(n)
		if err != nil {
			return nil, err
		}
		if _, ok := sheetKinds[kind]; ok {
			for i, st := range sheetTypes {
				if st == n {
					r := sheet.Entries[i].PixelRect
					rect := image.Rect(r[0], r[1], r[0]+r[2], r[1]+r[3])
					out = append(out, Texture{Name: n, Albedo: crop(sheet.Albedo, rect), Normal: crop(sheet.Normal, rect)})
				}
			}
			continue
		}
		rng := rand.New(rand.NewPCG(seed, hashRule(n)))
		ns := noise{seed: seed ^ hashRule(n)}
		var img *image.NRGBA
		switch kind {
		case "grime":
			img = paint(size, func(u, w float64) (color.NRGBA, float64) {
				bottom := math.Pow(smooth(0.05, 1, w), 1.4)
				side := smooth(0, 0.22, u) * smooth(0, 0.22, 1-u)
				n := ns.fbm(u*5, w*7)
				a := ((0.15 + 0.85*bottom) * (0.35 + 0.95*n) * side) - 0.12
				return shade(46, 40, 32, n), clamp01(a) * 0.9
			})
		case "puddle":
			img = paint(size, func(u, w float64) (color.NRGBA, float64) {
				r := math.Hypot(u-0.5, w-0.5) / (0.33 + 0.14*ns.fbm(u*3, w*3))
				a := 0.85*(1-smooth(0.82, 1, r)) + 0.12*math.Exp(-sq((r-0.93)/0.05))
				return shade(26, 32, 38, ns.fbm(u*9, w*9)), clamp01(a)
			})
		case "drip":
			img = paint(size, func(u, w float64) (color.NRGBA, float64) {
				r := math.Hypot(u-0.5, w-0.5) / (0.34 + 0.1*ns.fbm(u*4, w*4))
				a := 0.3*(1-smooth(0.85, 1, r)) + 0.55*math.Exp(-sq((r-0.9)/0.06))
				return shade(96, 62, 34, ns.fbm(u*8, w*8)), clamp01(a * (0.6 + 0.6*ns.fbm(u*12, w*12)))
			})
		case "streak":
			type streak struct{ x, w, l float64 }
			ss := make([]streak, 7)
			for i := range ss {
				ss[i] = streak{0.15 + 0.7*rng.Float64(), 0.015 + 0.04*rng.Float64(), 0.35 + 0.65*rng.Float64()}
			}
			img = paint(size, func(u, w float64) (color.NRGBA, float64) {
				a := 0.7 * math.Exp(-w/0.07) * smooth(0, 0.15, u) * smooth(0, 0.15, 1-u)
				for _, s := range ss {
					a += math.Exp(-sq((u-s.x)/s.w)) * (1 - smooth(0, s.l, w)) * 0.8
				}
				n := ns.fbm(u*10, w*3)
				return shade(84, 58, 36, n), clamp01(a * (0.55 + 0.6*n))
			})
		case "blood":
			type drop struct{ x, y, r float64 }
			ds := make([]drop, 16)
			for i := range ds {
				ang, rad := rng.Float64()*2*math.Pi, 0.24+0.2*rng.Float64()
				ds[i] = drop{0.5 + rad*math.Cos(ang), 0.5 + rad*math.Sin(ang), 0.008 + 0.03*rng.Float64()}
			}
			img = paint(size, func(u, w float64) (color.NRGBA, float64) {
				r := math.Hypot(u-0.5, w-0.5) / (0.18 + 0.12*ns.fbm(u*4, w*4))
				a := 1 - smooth(0.8, 1, r)
				for _, d := range ds {
					a = math.Max(a, 1-smooth(0.7, 1, math.Hypot(u-d.x, w-d.y)/d.r))
				}
				return shade(98, 8, 10, ns.fbm(u*6, w*6)), clamp01(a) * 0.92
			})
		default:
			return nil, fmt.Errorf("unknown decal texture %q", n)
		}
		out = append(out, Texture{Name: n, Albedo: img})
	}
	return out, nil
}

// HasNormal reports whether the texture name has a normal map.
func HasNormal(name string) bool {
	kind, _, _ := splitName(name)
	_, ok := sheetKinds[kind]
	return ok
}

func splitName(n string) (string, int, error) {
	i := strings.LastIndexByte(n, '_')
	if i < 0 {
		return "", 0, fmt.Errorf("decal texture %q has no variant", n)
	}
	v, err := strconv.Atoi(n[i+1:])
	if err != nil || v < 1 || v > variants {
		return "", 0, fmt.Errorf("decal texture %q has no variant in [1, %d]", n, variants)
	}
	return n[:i], v, nil
}

func crop(src *image.NRGBA, r image.Rectangle) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+r.Dx()*4], src.Pix[(r.Min.Y+y)*src.Stride+r.Min.X*4:])
	}
	return dst
}

// paint fills a size-square image from f of the pixel centre's u (left to right) and w (top to bottom) in [0, 1]; the image's top is the decal's up.
func paint(size int, f func(u, w float64) (color.NRGBA, float64)) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c, a := f((float64(x)+0.5)/float64(size), (float64(y)+0.5)/float64(size))
			c.A = uint8(math.Round(clamp01(a) * 255))
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// shade varies an sRGB colour by noise n in [0, 1].
func shade(r, g, b float64, n float64) color.NRGBA {
	k := 0.75 + 0.5*n
	return color.NRGBA{R: uint8(clamp01(r*k/255) * 255), G: uint8(clamp01(g*k/255) * 255), B: uint8(clamp01(b*k/255) * 255)}
}

func smooth(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }
func sq(x float64) float64      { return x * x }

// noise is seeded value noise.
type noise struct{ seed uint64 }

func (n noise) at(x, y int) float64 {
	h := n.seed ^ uint64(int64(x))*0x9e3779b97f4a7c15 ^ uint64(int64(y))*0xc2b2ae3d27d4eb4f
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) / (1 << 53)
}

func (n noise) value(x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := smooth(0, 1, x-x0), smooth(0, 1, y-y0)
	ix, iy := int(x0), int(y0)
	a := n.at(ix, iy) + (n.at(ix+1, iy)-n.at(ix, iy))*fx
	b := n.at(ix, iy+1) + (n.at(ix+1, iy+1)-n.at(ix, iy+1))*fx
	return a + (b-a)*fy
}

// fbm sums four octaves of value noise into [0, 1].
func (n noise) fbm(x, y float64) float64 {
	sum, amp, norm := 0.0, 1.0, 0.0
	for o := range 4 {
		sum += amp * n.value(x*float64(int(1)<<o)+float64(o)*17.3, y*float64(int(1)<<o)+float64(o)*9.1)
		norm += amp
		amp *= 0.5
	}
	return sum / norm
}
