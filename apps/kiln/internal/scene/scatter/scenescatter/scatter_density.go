package scenescatter

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// ScatterDensityKind names the surface attribute that scales scatter density, as the Density input of Blender's Distribute Points on Faces reads a vertex colour, vertex group or image texture.
type ScatterDensityKind string

const (
	// ScatterDensityColor reads one channel of the surface's COLOR_0 vertex colours.
	ScatterDensityColor ScatterDensityKind = "color"
	// ScatterDensityWeight reads the skin weight each vertex gives one joint, glTF's form of a Blender vertex group.
	ScatterDensityWeight ScatterDensityKind = "weight"
	// ScatterDensityTexture reads one channel of an image sampled through the surface's TEXCOORD_0.
	ScatterDensityTexture ScatterDensityKind = "texture"
	// ScatterDensityFormula computes the factor from the surface with a formula of kiln meshformula.
	ScatterDensityFormula ScatterDensityKind = "formula"
)

// ScatterDensityAttr selects the attribute ScatterPointsFromScene scales density by.
type ScatterDensityAttr struct {
	Kind ScatterDensityKind
	// Channel is 0-3 for r, g, b, a of a colour or texture.
	Channel int
	// Joint is the skin joint name a weight attribute reads.
	Joint string
	// Formula is what a formula attribute computes at each corner of the surface's triangles.
	Formula string
	// Texture is the image a texture attribute samples, as non-colour data.
	Texture image.Image
	// Threshold drops every point whose density factor is below it.
	Threshold float64
}

// ScatterDensityField scales scatter density over a triangle mesh by a factor in [0, 1]: Blender's Density Factor.
type ScatterDensityField struct {
	// Values holds one factor per vertex, interpolated across each face; it is ignored when Sample is set.
	Values []float64
	// UVs holds one texture coordinate per vertex for Sample.
	UVs [][2]float64
	// Sample returns the factor at a texture coordinate.
	Sample func(u, v float64) float64
	// Threshold drops every point whose factor is below it.
	Threshold float64
}

// ParseScatterDensityAttr parses color:<r|g|b|a>, weight:<joint>, texture:<r|g|b|a> or formula:<expression>.
func ParseScatterDensityAttr(s string) (ScatterDensityAttr, error) {
	kind, key, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || key == "" {
		return ScatterDensityAttr{}, fmt.Errorf("want color:<r|g|b|a>, weight:<joint>, texture:<r|g|b|a> or formula:<expression>, got %q", s)
	}
	switch ScatterDensityKind(kind) {
	case ScatterDensityFormula:
		return ScatterDensityAttr{Kind: ScatterDensityFormula, Formula: key}, nil
	case ScatterDensityWeight:
		return ScatterDensityAttr{Kind: ScatterDensityWeight, Joint: key}, nil
	case ScatterDensityColor, ScatterDensityTexture:
		ch := strings.Index("rgba", strings.ToLower(key))
		if len(key) != 1 || ch < 0 {
			return ScatterDensityAttr{}, fmt.Errorf("%s channel must be r, g, b or a, got %q", kind, key)
		}
		return ScatterDensityAttr{Kind: ScatterDensityKind(kind), Channel: ch}, nil
	}
	return ScatterDensityAttr{}, fmt.Errorf("density attribute must be color, weight, texture or formula, got %q", kind)
}

// scatterTextureSampler samples channel ch of img bilinearly with repeat wrapping, glTF's default sampler, reading values as non-colour data in [0, 1]. A NaN coordinate, a vertex without UVs, reads 0.
func ScatterTextureSampler(img image.Image, ch int) func(u, v float64) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	texels := make([]float64, w*h)
	for y := range h {
		for x := range w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			texels[y*w+x] = float64([4]uint16{c.R, c.G, c.B, c.A}[ch]) / 0xffff
		}
	}
	wrap := func(i, n int) int {
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}
	return func(u, v float64) float64 {
		if w == 0 || h == 0 || math.IsNaN(u) || math.IsNaN(v) || math.IsInf(u, 0) || math.IsInf(v, 0) {
			return 0
		}
		fx := u*float64(w) - 0.5
		fy := v*float64(h) - 0.5
		x0, y0 := math.Floor(fx), math.Floor(fy)
		tx, ty := fx-x0, fy-y0
		ix, iy := int(x0), int(y0)
		at := func(x, y int) float64 { return texels[wrap(y, h)*w+wrap(x, w)] }
		top := at(ix, iy)*(1-tx) + at(ix+1, iy)*tx
		bot := at(ix, iy+1)*(1-tx) + at(ix+1, iy+1)*tx
		return top*(1-ty) + bot*ty
	}
}

// validate checks the field against a mesh of nv vertices.
func (f *ScatterDensityField) Validate(nv int) error {
	if math.IsNaN(f.Threshold) || math.IsInf(f.Threshold, 0) || f.Threshold < 0 || f.Threshold > 1 {
		return fmt.Errorf("scene: scatter density threshold must be in [0, 1], got %v", f.Threshold)
	}
	if f.Sample != nil {
		if len(f.UVs) != nv {
			return fmt.Errorf("scene: scatter density field has %d UVs for %d vertices", len(f.UVs), nv)
		}
		return nil
	}
	if len(f.Values) != nv {
		return fmt.Errorf("scene: scatter density field has %d values for %d vertices", len(f.Values), nv)
	}
	return nil
}

// value returns the thresholded factor at barycentric (b0, b1, b2) of triangle t.
func (f *ScatterDensityField) Value(t [3]int32, b0, b1, b2 float64) float64 {
	var v float64
	if f.Sample != nil {
		a, b, c := f.UVs[t[0]], f.UVs[t[1]], f.UVs[t[2]]
		v = f.Sample(b0*a[0]+b1*b[0]+b2*c[0], b0*a[1]+b1*b[1]+b2*c[1])
	} else {
		v = b0*f.Values[t[0]] + b1*f.Values[t[1]] + b2*f.Values[t[2]]
	}
	if math.IsNaN(v) {
		return 0
	}
	v = min(max(v, 0), 1)
	if v < f.Threshold {
		return 0
	}
	return v
}

// triStats returns an upper bound of the factor over triangle t, which rejection sampling divides by, and its mean estimated on a barycentric grid. Vertex factors interpolate linearly, so their largest corner bounds them exactly; a texture is bounded by 1.
func (f *ScatterDensityField) triStats(t [3]int32) (bound, mean float64) {
	const n = 4
	var sum float64
	var count int
	for i := 0; i <= n; i++ {
		for j := 0; j <= n-i; j++ {
			b0, b1 := float64(i)/n, float64(j)/n
			sum += f.Value(t, b0, b1, 1-b0-b1)
			count++
		}
	}
	mean = sum / float64(count)
	if f.Sample != nil {
		bound = 1
	} else {
		bound = max(f.Value(t, 1, 0, 0), f.Value(t, 0, 1, 0), f.Value(t, 0, 0, 1))
	}
	if mean <= 0 && bound <= 0 {
		return 0, 0
	}
	return bound, mean
}
