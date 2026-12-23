package blendfunc

// The Mix node, ported from Cycles' svm/mix.h and svm/color_util.h.

// BlendMode is the Mix node's colour blend mode, numbered as Blender stores it (MA_RAMP_*).
type BlendMode int

// The colour blend modes.
const (
	BlendMix         BlendMode = 0
	BlendAdd         BlendMode = 1
	BlendMultiply    BlendMode = 2
	BlendSubtract    BlendMode = 3
	BlendScreen      BlendMode = 4
	BlendDivide      BlendMode = 5
	BlendDifference  BlendMode = 6
	BlendDarken      BlendMode = 7
	BlendLighten     BlendMode = 8
	BlendOverlay     BlendMode = 9
	BlendDodge       BlendMode = 10
	BlendBurn        BlendMode = 11
	BlendHue         BlendMode = 12
	BlendSaturation  BlendMode = 13
	BlendValue       BlendMode = 14
	BlendColor       BlendMode = 15
	BlendSoftLight   BlendMode = 16
	BlendLinearLight BlendMode = 17
	BlendExclusion   BlendMode = 18
)

// MixFloat is the Mix node in Float mode: a*(1-t) + b*t, with t clamped to [0, 1] when clampFactor is set.
func MixFloat(t, a, b float32, clampFactor bool) float32 {
	if clampFactor {
		t = saturatef(t)
	}
	return float32(a*(1-t)) + float32(b*t)
}

// MixVector is the Mix node in Vector mode with a uniform factor.
func MixVector(t float32, a, b Vec3, clampFactor bool) Vec3 {
	return MixVectorNonUniform(Vec3{t, t, t}, a, b, clampFactor)
}

// MixVectorNonUniform is the Mix node in Vector mode with a per-axis factor.
func MixVectorNonUniform(t, a, b Vec3, clampFactor bool) Vec3 {
	if clampFactor {
		t = t.Map(saturatef)
	}
	return Vec3{MixFloat(t.X, a.X, b.X, false), MixFloat(t.Y, a.Y, b.Y, false), MixFloat(t.Z, a.Z, b.Z, false)}
}

// mulR3 and scaleR3 multiply with every product rounded, so no caller's sum fuses with them.
func mulR3(a, b Vec3) Vec3 { return Vec3{float32(a.X * b.X), float32(a.Y * b.Y), float32(a.Z * b.Z)} }

func scaleR3(a Vec3, s float32) Vec3 {
	return Vec3{float32(a.X * s), float32(a.Y * s), float32(a.Z * s)}
}

// interp3 is Cycles' interp on colours: a + t*(b-a).
func interp3(a, b Vec3, t float32) Vec3 {
	return Vec3{a.X + float32(t*(b.X-a.X)), a.Y + float32(t*(b.Y-a.Y)), a.Z + float32(t*(b.Z-a.Z))}
}

func blendChannels(a, b Vec3, f func(x, y float32) float32) Vec3 {
	return Vec3{f(a.X, b.X), f(a.Y, b.Y), f(a.Z, b.Z)}
}

// BlendRGB blends colour b over a with factor t in the given mode, as the Mix node's Color mode does before clamping.
func BlendRGB(mode BlendMode, t float32, a, b Vec3) Vec3 {
	tm := 1 - t
	switch mode {
	case BlendAdd:
		return interp3(a, a.Add(b), t)
	case BlendMultiply:
		return interp3(a, mulR3(a, b), t)
	case BlendScreen:
		return blendChannels(a, b, func(x, y float32) float32 { return 1 - float32((tm+float32(t*(1-y)))*(1-x)) })
	case BlendOverlay:
		return blendChannels(a, b, func(x, y float32) float32 {
			if x < 0.5 {
				return x * (tm + float32(2*t*y))
			}
			return 1 - float32((tm+float32(2*t*(1-y)))*(1-x))
		})
	case BlendSubtract:
		return interp3(a, a.Sub(b), t)
	case BlendDivide:
		return blendChannels(a, b, func(x, y float32) float32 {
			if y != 0 {
				return float32(tm*x) + float32(t*x)/y
			}
			return x
		})
	case BlendDifference:
		return interp3(a, a.Sub(b).Abs(), t)
	case BlendExclusion:
		e := blendChannels(a, b, func(x, y float32) float32 { return x + y - float32(2*x*y) })
		return interp3(a, e, t).Map(func(x float32) float32 { return maxf(x, 0) })
	case BlendDarken:
		return interp3(a, blendChannels(a, b, minf), t)
	case BlendLighten:
		return interp3(a, blendChannels(a, b, maxf), t)
	case BlendDodge:
		return blendChannels(a, b, func(x, y float32) float32 {
			if x == 0 {
				return x
			}
			tmp := 1 - float32(t*y)
			if tmp <= 0 {
				return 1
			}
			if tmp = x / tmp; tmp > 1 {
				return 1
			}
			return tmp
		})
	case BlendBurn:
		return blendChannels(a, b, func(x, y float32) float32 {
			tmp := tm + float32(t*y)
			if tmp <= 0 {
				return 0
			}
			tmp = 1 - (1-x)/tmp
			if tmp < 0 {
				return 0
			}
			if tmp > 1 {
				return 1
			}
			return tmp
		})
	case BlendHue:
		if hsv2 := RGBToHSV(b); hsv2.Y != 0 {
			hsv := RGBToHSV(a)
			hsv.X = hsv2.X
			return interp3(a, HSVToRGB(hsv), t)
		}
		return a
	case BlendSaturation:
		hsv := RGBToHSV(a)
		if hsv.Y != 0 {
			hsv2 := RGBToHSV(b)
			hsv.Y = float32(tm*hsv.Y) + float32(t*hsv2.Y)
			return HSVToRGB(hsv)
		}
		return a
	case BlendValue:
		hsv, hsv2 := RGBToHSV(a), RGBToHSV(b)
		hsv.Z = float32(tm*hsv.Z) + float32(t*hsv2.Z)
		return HSVToRGB(hsv)
	case BlendColor:
		if hsv2 := RGBToHSV(b); hsv2.Y != 0 {
			hsv := RGBToHSV(a)
			hsv.X, hsv.Y = hsv2.X, hsv2.Y
			return interp3(a, HSVToRGB(hsv), t)
		}
		return a
	case BlendSoftLight:
		return blendChannels(a, b, func(x, y float32) float32 {
			scr := 1 - float32((1-y)*(1-x))
			return float32(tm*x) + float32(t*(float32((1-x)*y*x)+float32(x*scr)))
		})
	case BlendLinearLight:
		return blendChannels(a, b, func(x, y float32) float32 { return x + float32(t*(float32(2*y)-1)) })
	}
	return interp3(a, b, t)
}

// MixColor is the Mix node in Color mode: BlendRGB with the node's Clamp Factor and Clamp Result options. Alpha mixes linearly in Mix mode and keeps A's alpha in the others.
func MixColor(mode BlendMode, t float32, a, b Color, clampFactor, clampResult bool) Color {
	if clampFactor {
		t = saturatef(t)
	}
	rgb := BlendRGB(mode, t, a.RGB(), b.RGB())
	out := Color{rgb.X, rgb.Y, rgb.Z, a.A}
	if mode == BlendMix {
		out.A = a.A + float32(t*(b.A-a.A))
	}
	if clampResult {
		out = Color{saturatef(out.R), saturatef(out.G), saturatef(out.B), saturatef(out.A)}
	}
	return out
}
