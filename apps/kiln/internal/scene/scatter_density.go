package scene

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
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
)

// ScatterDensityAttr selects the attribute ScatterPointsFromScene scales density by.
type ScatterDensityAttr struct {
	Kind ScatterDensityKind
	// Channel is 0-3 for r, g, b, a of a colour or texture.
	Channel int
	// Joint is the skin joint name a weight attribute reads.
	Joint string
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

// ParseScatterDensityAttr parses color:<r|g|b|a>, weight:<joint> or texture:<r|g|b|a>.
func ParseScatterDensityAttr(s string) (ScatterDensityAttr, error) {
	kind, key, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || key == "" {
		return ScatterDensityAttr{}, fmt.Errorf("want color:<r|g|b|a>, weight:<joint> or texture:<r|g|b|a>, got %q", s)
	}
	switch ScatterDensityKind(kind) {
	case ScatterDensityWeight:
		return ScatterDensityAttr{Kind: ScatterDensityWeight, Joint: key}, nil
	case ScatterDensityColor, ScatterDensityTexture:
		ch := strings.Index("rgba", strings.ToLower(key))
		if len(key) != 1 || ch < 0 {
			return ScatterDensityAttr{}, fmt.Errorf("%s channel must be r, g, b or a, got %q", kind, key)
		}
		return ScatterDensityAttr{Kind: ScatterDensityKind(kind), Channel: ch}, nil
	}
	return ScatterDensityAttr{}, fmt.Errorf("density attribute must be color, weight or texture, got %q", kind)
}

// ScatterSurfaceWithDensity returns sc's visible world-space triangles without welding, so each vertex keeps its own attribute, and the density field attr reads from them. A part that lacks the attribute has density 0, as a missing attribute reads 0 in Blender; a surface where no part has it is an error.
func ScatterSurfaceWithDensity(sc *Scene, attr ScatterDensityAttr) ([][3]float64, [][3]int32, *ScatterDensityField, error) {
	if sc == nil || sc.Built == nil {
		return nil, nil, nil, errors.New("scene: nil built surface scene")
	}
	if attr.Kind == ScatterDensityTexture && attr.Texture == nil {
		return nil, nil, nil, errors.New("scene: texture density needs an image")
	}
	field := &ScatterDensityField{Threshold: attr.Threshold}
	var verts [][3]float64
	var tris [][3]int32
	found := false
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		joint := -1
		if attr.Kind == ScatterDensityWeight && d.Skin != nil {
			for i, j := range d.Skin.Joints {
				if j != nil && j.Name == attr.Joint {
					joint = i
					break
				}
			}
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := partWorldPositions(d, pi, &jm)
			base := int32(len(verts))
			n := len(world)
			colors := p.VertexColors
			if len(colors) != n {
				colors = p.Mesh.LinearColors
			}
			for v, w := range world {
				verts = append(verts, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
				switch attr.Kind {
				case ScatterDensityColor:
					val := 0.0
					if len(colors) == n {
						c := colors[v]
						val = float64([4]float32{c.X, c.Y, c.Z, c.W}[attr.Channel])
						found = true
					}
					field.Values = append(field.Values, val)
				case ScatterDensityWeight:
					val := 0.0
					if joint >= 0 && skinnedPart(d, pi) {
						found = true
						js, ws := p.Skin.Joints[v], p.Skin.Weights[v]
						for k, wk := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
							if int(js[k]) == joint {
								val += float64(wk)
							}
						}
					}
					field.Values = append(field.Values, val)
				case ScatterDensityTexture:
					var uv [2]float64
					if len(p.Mesh.UVs) == n {
						uv = [2]float64{float64(p.Mesh.UVs[v].X), float64(p.Mesh.UVs[v].Y)}
						found = true
					} else {
						// No UVs: NaN makes every face touching this vertex read density 0.
						uv = [2]float64{math.NaN(), math.NaN()}
					}
					field.UVs = append(field.UVs, uv)
				}
			}
			idx := p.Mesh.Indices
			if len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					tris = append(tris, [3]int32{base + int32(idx[t]), base + int32(idx[t+1]), base + int32(idx[t+2])})
				}
			} else {
				for t := 0; t+2 < n; t += 3 {
					tris = append(tris, [3]int32{base + int32(t), base + int32(t+1), base + int32(t+2)})
				}
			}
		}
	}
	if !found {
		switch attr.Kind {
		case ScatterDensityColor:
			return nil, nil, nil, errors.New("scene: surface has no COLOR_0 vertex colours for color density")
		case ScatterDensityWeight:
			return nil, nil, nil, fmt.Errorf("scene: no skinned surface part is weighted to a joint named %q", attr.Joint)
		default:
			return nil, nil, nil, errors.New("scene: surface has no TEXCOORD_0 for texture density")
		}
	}
	if attr.Kind == ScatterDensityTexture {
		field.Sample = scatterTextureSampler(attr.Texture, attr.Channel)
	}
	return verts, tris, field, nil
}

// scatterTextureSampler samples channel ch of img bilinearly with repeat wrapping, glTF's default sampler, reading values as non-colour data in [0, 1]. A NaN coordinate, a vertex without UVs, reads 0.
func scatterTextureSampler(img image.Image, ch int) func(u, v float64) float64 {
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
func (f *ScatterDensityField) validate(nv int) error {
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
func (f *ScatterDensityField) value(t [3]int32, b0, b1, b2 float64) float64 {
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
			sum += f.value(t, b0, b1, 1-b0-b1)
			count++
		}
	}
	mean = sum / float64(count)
	if f.Sample != nil {
		bound = 1
	} else {
		bound = max(f.value(t, 1, 0, 0), f.value(t, 0, 1, 0), f.value(t, 0, 0, 1))
	}
	if mean <= 0 && bound <= 0 {
		return 0, 0
	}
	return bound, mean
}
