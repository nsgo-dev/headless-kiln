package media

import (
	"fmt"
	"image"
	"math"
)

// Specular anti-aliasing bakes the normal detail a mip level averages away into its roughness, so a shiny normal-mapped surface keeps the blurrier highlight its bumps would give at a distance instead of shimmering between sharp ones.
//
// Variance comes from Toksvig's observation that the average of unit normals over a texel's footprint shortens as they spread: for the footprint average n̄ of mip 0's normals, σ² = (1 − |n̄|) / |n̄| (M. Toksvig, "Mipmapping Normal Maps", Journal of Graphics Tools 10(3), 2005). Unreal's composite texture (CompositeTextureMode, TextureCompressorModule.cpp) estimates its variance the same way.
//
// The variance is added in the GGX α² domain, α'² = min(1, α² + k·σ²) with α = roughness² (glTF's perceptual roughness) and k = 2·strength, as Kaplanyan, Hill, Patney and Lefohn derive for filtering a normal distribution into a GGX lobe, whose slope-space variance is α²/2 ("Filtering Distributions of Normals for Shading Antialiasing", HPG 2016); Filament's specular anti-aliasing (normalFiltering in its shading code) adds 2·variance to α² the same way, from screen-space normal derivatives instead of a texture.
//
// This combination is chosen over Toksvig's original Blinn-Phong exponent scaling, which does not map onto GGX, and over LEAN mapping, which needs second-moment textures no engine samples; it needs nothing at runtime but the adjusted roughness mips. Godot's importer (Image::generate_mipmap_roughness) estimates variance with a von Mises-Fisher fit instead and caps the increase; Toksvig's estimate is close to it for small spreads and is the one with a closed form the tests can check.

// SpecularAAOptions configures ApplySpecularAA.
type SpecularAAOptions struct {
	// Channel is the roughness channel of the mips: 0 red, 1 green (glTF metallic-roughness and ORM maps), 2 blue, 3 alpha.
	Channel int
	// Smoothness says the channel holds smoothness, 1 − roughness, as Unity's mask maps do.
	Smoothness bool
	// Strength scales the variance added to α²; 1 is the Kaplanyan-Hill weight.
	Strength float64
	// NormalScale multiplies the normal map's X and Y before normalising, as glTF's normalTexture.scale does when shading; 0 is 1.
	NormalScale float64
	// Wrap wraps footprints that cross a border, for tiling textures.
	Wrap bool
}

// SpecularAALevel is how much ApplySpecularAA raised the roughness of one mip level, in [0, 1] units.
type SpecularAALevel struct {
	Level int     `json:"level"`
	Mean  float64 `json:"mean"`
	Max   float64 `json:"max"`
}

// ApplySpecularAA raises the roughness channel of every mip level after the first by the variance of normal's unit normals over the footprint each of its texels covers in UV space, the box mip 0 of normal maps onto it. Mip 0 and the other channels stay as they are, and a texel whose footprint is flat keeps its byte exactly. The normal map is tangent space with X and Y in red and green; its green convention (OpenGL or DirectX) does not matter, since flipping one axis of every normal leaves the length of their average as it was.
func ApplySpecularAA(mips []*image.NRGBA, normal image.Image, opts SpecularAAOptions) ([]SpecularAALevel, error) {
	if opts.Channel < 0 || opts.Channel > 3 {
		return nil, fmt.Errorf("media: specular AA channel must be 0 to 3, got %d", opts.Channel)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength < 0 {
		return nil, fmt.Errorf("media: specular AA strength must be a non-negative number, got %v", opts.Strength)
	}
	scale := opts.NormalScale
	if scale == 0 {
		scale = 1
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("media: specular AA normal scale must be a number, got %v", opts.NormalScale)
	}
	if normal == nil {
		return nil, fmt.Errorf("media: specular AA needs a normal map")
	}
	nb := normal.Bounds()
	if nb.Dx() <= 0 || nb.Dy() <= 0 {
		return nil, fmt.Errorf("media: normal map has empty bounds %dx%d", nb.Dx(), nb.Dy())
	}
	src := tmipDecodeBuffer(tmipCloneNRGBA(normal), false, true)
	if scale != 1 {
		for i := 0; i < len(src.pix); i += 4 {
			src.pix[i] *= scale
			src.pix[i+1] *= scale
		}
	}
	// Quantised texels are not unit length; normalising them first keeps a flat map at zero variance.
	tmipRenormalizeNormals(src)

	k := 2 * opts.Strength
	var levels []SpecularAALevel
	for lvl := 1; lvl < len(mips); lvl++ {
		m := mips[lvl]
		w, h := m.Bounds().Dx(), m.Bounds().Dy()
		avg := tmipDownsample(src, w, h, "box", opts.Wrap)
		stat := SpecularAALevel{Level: lvl}
		var sum float64
		for y := range h {
			for x := range w {
				o := (y*w + x) * 4
				nx, ny, nz := avg.pix[o], avg.pix[o+1], avg.pix[o+2]
				v := SpecularAAVariance(math.Sqrt(nx*nx + ny*ny + nz*nz))
				if v == 0 {
					continue
				}
				p := m.PixOffset(m.Rect.Min.X+x, m.Rect.Min.Y+y) + opts.Channel
				old := m.Pix[p]
				if opts.Smoothness {
					old = 255 - old
				}
				b := tmipClampByte(SpecularAARoughness(float64(old)/255, v, k))
				d := (float64(b) - float64(old)) / 255
				sum += d
				stat.Max = max(stat.Max, d)
				if opts.Smoothness {
					b = 255 - b
				}
				m.Pix[p] = b
			}
		}
		stat.Mean = sum / float64(w*h)
		levels = append(levels, stat)
	}
	return levels, nil
}

// SpecularAAVariance is Toksvig's variance σ² = (1 − l) / l for the length l of an average of unit normals. Lengths within 1e-6 of 1 count as flat and give 0, and a length of 0 (normals that cancel) gives +Inf.
func SpecularAAVariance(l float64) float64 {
	l = min(l, 1)
	if l >= 1-1e-6 {
		return 0
	}
	if l <= 0 {
		return math.Inf(1)
	}
	return (1 - l) / l
}

// SpecularAARoughness raises perceptual roughness r by variance v in the GGX α² domain: α = r², α'² = min(1, α² + k·v), returning √α'.
func SpecularAARoughness(r, v, k float64) float64 {
	if k == 0 || v == 0 {
		return r
	}
	a2 := r * r * r * r
	a2 = min(1, a2+k*v)
	return math.Sqrt(math.Sqrt(a2))
}
