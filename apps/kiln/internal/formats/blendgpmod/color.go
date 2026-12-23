package blendgpmod

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Colour modes (GreasePencilModifierColorMode): what the Opacity, Tint and Hue/Saturation modifiers change.
const (
	colorStroke   = 0
	colorFill     = 1
	colorBoth     = 2
	colorHardness = 3
)

// thickness is the Thickness modifier: every point's radius times the factor, or with Uniform Thickness the thickness itself.
func thickness(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("flag")
	if flag&(1<<1) != 0 {
		return unsupported("the vertex group weight as the factor")
	}
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		for p := range s.Radius {
			if flag&(1<<0) != 0 {
				s.Radius[p] = float32(v.Float("thickness"))
			} else {
				s.Radius[p] *= float32(v.Float("thickness_fac"))
			}
		}
	}
	return nil
}

// opacity is the Opacity modifier. On strokes it adds the factor less one to every point's opacity, or with Uniform Opacity sets it to the factor; on fills it sets the stroke's fill opacity to the factor. Both stay within 0 and 1.
func opacity(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag, mode := v.Int("flag"), v.Int("color_mode")
	if flag&(1<<0) != 0 {
		return unsupported("the vertex group weight as the factor")
	}
	if mode == colorHardness {
		return unsupported("the hardness mode")
	}
	f := float32(v.Float("color_factor"))
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		if mode != colorFill {
			for p := range s.Opacity {
				if flag&(1<<1) != 0 {
					s.Opacity[p] = clamp01(f)
				} else {
					s.Opacity[p] = clamp01(s.Opacity[p] + f - 1)
				}
			}
		}
		if mode != colorStroke {
			s.FillOpacity = clamp01(f)
		}
	}
	return nil
}

// tint is the Tint modifier's uniform mode: every point's vertex colour, and the stroke's fill colour, mixed towards the tint colour by the factor. A colour whose alpha is 0, which leaves the material's colour as it is, starts from the material's colour and takes its alpha.
func tint(e *Eval, md blend.Modifier) error {
	v := md.Value
	if v.Int("flag")&(1<<0) != 0 {
		return unsupported("the vertex group weight as the factor")
	}
	if v.Int("tint_mode") != 0 {
		return unsupported("the gradient mode")
	}
	f := float32(v.Float("factor"))
	var c [3]float32
	for i, x := range v.Floats("color") {
		if i < 3 {
			c[i] = float32(x)
		}
	}
	mix := func(col [4]float32) [4]float32 {
		for k := range 3 {
			col[k] += (c[k] - col[k]) * f
		}
		return col
	}
	return recolor(e, md, v.Int("color_mode"), true, mix)
}

// hsv is the Hue/Saturation modifier: every point's vertex colour, and the stroke's fill colour, turned round the hue circle by the hue less one half, its saturation (kept within 0 and 1) and value scaled by theirs, a colour whose alpha is 0 starting from its material's colour made opaque.
func hsv(e *Eval, md blend.Modifier) error {
	h := md.Value.Floats("hsv")
	if len(h) < 3 {
		return unsupported("a modifier without hue, saturation and value")
	}
	shift := func(col [4]float32) [4]float32 {
		hh, ss, vv := rgbToHSV(float64(col[0]), float64(col[1]), float64(col[2]))
		hh = math.Mod(hh+h[0]-0.5+1, 1)
		ss = math.Min(math.Max(ss*h[1], 0), 1)
		vv *= h[2]
		r, g, b := hsvToRGB(hh, ss, vv)
		return [4]float32{float32(r), float32(g), float32(b), col[3]}
	}
	return recolor(e, md, md.Value.Int("color_mode"), false, shift)
}

// recolor changes the vertex colours (mode stroke or both) and the fill colour (fill or both) of the strokes md lets in by fn, a colour whose alpha is 0 given to fn as its material's colour, with the material's alpha when materialAlpha is set (as Tint does) and opaque otherwise (as Hue/Saturation does).
func recolor(e *Eval, md blend.Modifier, mode int64, materialAlpha bool, fn func([4]float32) [4]float32) error {
	if mode == colorHardness {
		return unsupported("the hardness mode")
	}
	recolorStrokes(e, e.Strokes(md), mode, materialAlpha, fn)
	return nil
}

// recolorStrokes is recolor on the strokes of e's drawing that strokes indexes.
func recolorStrokes(e *Eval, strokes []int, mode int64, materialAlpha bool, fn func([4]float32) [4]float32) {
	for _, i := range strokes {
		s := &e.Drawing.Strokes[i]
		st := e.style(s.Material)
		if mode != colorFill {
			if s.Colors == nil {
				s.Colors = make([][4]float32, len(s.Positions))
			}
			for p := range s.Colors {
				s.Colors[p] = fn(orMaterial(s.Colors[p], st.Color, materialAlpha))
			}
		}
		if mode != colorStroke {
			s.FillColor = fn(orMaterial(s.FillColor, st.FillColor, materialAlpha))
		}
	}
}

// orMaterial returns c, or when c's alpha is 0 the material's colour m, made opaque unless materialAlpha is set.
func orMaterial(c, m [4]float32, materialAlpha bool) [4]float32 {
	if c[3] == 0 {
		if !materialAlpha {
			m[3] = 1
		}
		return m
	}
	return c
}

func clamp01(x float32) float32 { return min(max(x, 0), 1) }

// rgbToHSV converts a colour to hue, saturation and value, each from 0 to 1 for a colour within 0 and 1.
func rgbToHSV(r, g, b float64) (h, s, v float64) {
	v = max(r, g, b)
	d := v - min(r, g, b)
	if v > 0 {
		s = d / v
	}
	if d == 0 {
		return 0, s, v
	}
	switch v {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, s, v
}

// hsvToRGB converts hue, saturation and value back to a colour.
func hsvToRGB(h, s, v float64) (r, g, b float64) {
	h = math.Mod(h, 1) * 6
	i := math.Floor(h)
	f := h - i
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	switch int(i) % 6 {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	default:
		return v, p, q
	}
}
