package scene

import (
	"context"
	"fmt"
	"image"
	"math"
)

// synthesizeTrimSheet synthesizes each strip of opts.Stack as a texture as wide as the sheet and as tall as the strip, and stacks them from the top. A strip tiles across its width, so a part mapped onto it repeats it along U; opts.Seed and opts.Scale apply to every strip on top of its own, and the masks, colour and wear options, which shape one surface, are refused.
func synthesizeTrimSheet(ctx context.Context, opts ProcTexOptions) (*ProcTexResult, error) {
	st := opts.Stack
	w, h := st.Size[0], st.Size[1]
	if opts.Size != 0 {
		w = opts.Size
	}
	if opts.Height != 0 && opts.Height != h {
		return nil, fmt.Errorf("proctex: a trim sheet is as tall as its strips, %d texels, not %d; set only its width", h, opts.Height)
	}
	if !IsValidTextureSize(w) {
		return nil, fmt.Errorf("proctex: size must be powers of two in 64..%d, got %dx%d", MaxTextureSize, w, h)
	}
	if opts.AOMap != nil || opts.CurvatureMap != nil || opts.BaseNormalMap != nil || opts.BaseColorMap != nil || opts.BaseColor != nil || opts.SecondaryColor != nil || opts.GrimeColor != nil || opts.Roughness != nil || opts.Metallic != nil || opts.BumpStrength != nil || opts.EdgeWear != nil || opts.CreviceGrime != nil {
		return nil, fmt.Errorf("proctex: a trim sheet takes no baked masks or surface overrides; set them in the strips' texture files")
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1
	}
	out := &ProcTexResult{
		Name: st.Name, Width: w, Height: h, Seed: opts.Seed,
		BaseColor: image.NewNRGBA(image.Rect(0, 0, w, h)),
		Normal:    image.NewNRGBA(image.Rect(0, 0, w, h)),
		ORM:       image.NewNRGBA(image.Rect(0, 0, w, h)),
		HeightMap: image.NewGray16(image.Rect(0, 0, w, h)),
	}
	var sumR, sumM, sumAO float64
	for _, s := range st.strips {
		so := ProcTexOptions{Preset: s.preset, Stack: s.stack, Size: w, Height: s.height, Seed: opts.Seed + st.Seed + s.seed, Scale: scale}
		if s.scale > 0 {
			so.Scale *= s.scale
		}
		if s.texture != "" && s.stack == nil {
			return nil, fmt.Errorf("proctex: strip %q's texture %s was not read", s.name, s.texture)
		}
		r, err := SynthesizeProcTexCtx(ctx, so)
		if err != nil {
			return nil, fmt.Errorf("strip %q: %w", s.name, err)
		}
		copy(out.BaseColor.Pix[s.y*out.BaseColor.Stride:], r.BaseColor.Pix)
		copy(out.Normal.Pix[s.y*out.Normal.Stride:], r.Normal.Pix)
		copy(out.ORM.Pix[s.y*out.ORM.Stride:], r.ORM.Pix)
		copy(out.HeightMap.Pix[s.y*out.HeightMap.Stride:], r.HeightMap.Pix)
		if r.Emissive != nil {
			if out.Emissive == nil {
				out.Emissive = image.NewNRGBA(image.Rect(0, 0, w, h))
				for i := 3; i < len(out.Emissive.Pix); i += 4 {
					out.Emissive.Pix[i] = 255
				}
			}
			copy(out.Emissive.Pix[s.y*out.Emissive.Stride:], r.Emissive.Pix)
		}
		f := float64(s.height) / float64(h)
		sumR += r.MeanRoughness * f
		sumM += r.MeanMetallic * f
		sumAO += r.MeanAO * f
		out.Strips = append(out.Strips, TrimStrip{Name: s.name, Y: s.y, Height: s.height, V0: float64(s.y) / float64(h), V1: float64(s.y+s.height) / float64(h)})
	}
	out.MeanRoughness = math.Round(sumR*1e4) / 1e4
	out.MeanMetallic = math.Round(sumM*1e4) / 1e4
	out.MeanAO = math.Round(sumAO*1e4) / 1e4
	return out, nil
}

// Strip returns the strip of a trim sheet named name.
func (r *ProcTexResult) Strip(name string) (TrimStrip, bool) {
	for _, s := range r.Strips {
		if s.Name == name {
			return s, true
		}
	}
	return TrimStrip{}, false
}
