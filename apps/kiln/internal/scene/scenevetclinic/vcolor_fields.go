package scenevetclinic

import (
	"fmt"
	"math"
	"strings"
)

// VColorFrame is what the fields need besides a part's own data: the up axis with the bounds of every part along it, and the scale and seed of the noise and checker fields.
type VColorFrame struct {
	// Axis is the up axis of the height, slope, radial and ao-height fields: 0 for X, 1 for Y, 2 for Z.
	Axis int
	// Min and Span are the lowest coordinate of all parts along Axis and their extent along it.
	Min, Span float64
	// Scale multiplies object-space positions before the noise and checker fields read them.
	Scale float64
	// Seed varies the noise field.
	Seed int64
}

// ParseVColorAxis parses x, y or z, empty being y, into an axis index.
func ParseVColorAxis(raw string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "x":
		return 0, nil
	case "", "y":
		return 1, nil
	case "z":
		return 2, nil
	default:
		return 0, fmt.Errorf("want x, y or z, got %q", raw)
	}
}

// VColorBlend is how baked colours combine with the existing COLOR_0, -mix being the opacity.
type VColorBlend string

const (
	// VColorBlendReplace fades from the existing colours to the baked ones.
	VColorBlendReplace VColorBlend = "replace"
	// VColorBlendMultiply fades from the existing colours to their product with the baked ones.
	VColorBlendMultiply VColorBlend = "multiply"
	// VColorBlendAdd adds the baked colours, times -mix, to the existing ones.
	VColorBlendAdd VColorBlend = "add"
)

// ParseVColorBlend parses replace, multiply or add, empty being replace.
func ParseVColorBlend(raw string) (VColorBlend, error) {
	switch b := VColorBlend(strings.ToLower(strings.TrimSpace(raw))); b {
	case "":
		return VColorBlendReplace, nil
	case VColorBlendReplace, VColorBlendMultiply, VColorBlendAdd:
		return b, nil
	default:
		return "", fmt.Errorf("want replace, multiply or add, got %q", raw)
	}
}

// vcolorNoise evaluates a deterministic 3-octave 3D value-noise fBM in [0, 1].
func vcolorNoise(x, y, z float64, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range 3 {
		sum += amp * vcolorValueNoise(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	return VcolorClamp01(sum / norm)
}

func vcolorValueNoise(x, y, z float64, seed int64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	tx, ty, tz := vcolorFade(x-fx), vcolorFade(y-fy), vcolorFade(z-fz)
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }

	c000 := vcolorHash3(ix, iy, iz, seed)
	c100 := vcolorHash3(ix+1, iy, iz, seed)
	c010 := vcolorHash3(ix, iy+1, iz, seed)
	c110 := vcolorHash3(ix+1, iy+1, iz, seed)
	c001 := vcolorHash3(ix, iy, iz+1, seed)
	c101 := vcolorHash3(ix+1, iy, iz+1, seed)
	c011 := vcolorHash3(ix, iy+1, iz+1, seed)
	c111 := vcolorHash3(ix+1, iy+1, iz+1, seed)

	y0 := lerp(lerp(c000, c100, tx), lerp(c010, c110, tx), ty)
	y1 := lerp(lerp(c001, c101, tx), lerp(c011, c111, tx), ty)
	return lerp(y0, y1, tz)
}

func vcolorFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func vcolorHash3(x, y, z, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^
		uint64(y)*0xbf58476d1ce4e5b9 ^
		uint64(z)*0x94d049bb133111eb ^
		uint64(seed)*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

// vcolorChecker is 1 on the cells of a unit 3D checkerboard whose integer coordinates sum to an even number, else 0.
func vcolorChecker(x, y, z float64) float64 {
	const eps = 1e-5
	ix := int64(math.Floor(x + eps))
	iy := int64(math.Floor(y + eps))
	iz := int64(math.Floor(z + eps))
	if (ix+iy+iz)&1 == 0 {
		return 1
	}
	return 0
}

// vcolorMaterialIDPalette holds high-contrast sRGB colours for the first 12 parts.
var vcolorMaterialIDPalette = [][3]float64{
	{0.90, 0.15, 0.15}, // red
	{0.15, 0.80, 0.25}, // green
	{0.15, 0.40, 0.95}, // blue
	{0.95, 0.85, 0.10}, // yellow
	{0.10, 0.85, 0.90}, // cyan
	{0.85, 0.15, 0.85}, // magenta
	{0.95, 0.50, 0.10}, // orange
	{0.55, 0.20, 0.95}, // purple
	{0.60, 0.90, 0.15}, // lime
	{0.10, 0.65, 0.55}, // teal
	{0.95, 0.45, 0.65}, // pink
	{0.85, 0.65, 0.20}, // gold
}

// vcolorMaterialID returns the linear colour of the material-id field for part index: one of the palette's for the first 12, then golden-ratio hues.
func vcolorMaterialID(index int) [3]float64 {
	var srgb [3]float64
	if index >= 0 && index < len(vcolorMaterialIDPalette) {
		srgb = vcolorMaterialIDPalette[index]
	} else {
		srgb = vcolorHSVToRGB(math.Mod(float64(index)*0.6180339887498949, 1.0), 0.85, 0.95)
	}
	return [3]float64{vcolorSRGBToLinear(srgb[0]), vcolorSRGBToLinear(srgb[1]), vcolorSRGBToLinear(srgb[2])}
}

func vcolorHSVToRGB(h, s, v float64) [3]float64 {
	h = math.Mod(h, 1.0)
	if h < 0 {
		h += 1.0
	}
	c := v * s
	x := c * (1.0 - math.Abs(math.Mod(h*6.0, 2.0)-1.0))
	m := v - c
	var r, g, b float64
	switch int(h * 6.0) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return [3]float64{r + m, g + m, b + m}
}

func vcolorSRGBToLinear(s float64) float64 {
	s = VcolorClamp01(s)
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// vcolorObjectPos returns vertex vi of pd's object-space position times scale.
func vcolorObjectPos(pd *VcolorPartData, vi int, scale float64) (float64, float64, float64) {
	p := pd.Part.Mesh.Positions[vi]
	return float64(p.X) * scale, float64(p.Y) * scale, float64(p.Z) * scale
}
