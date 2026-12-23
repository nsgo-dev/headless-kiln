package blendfunc

// Colour model conversions, ported from Cycles' util/color.h.

// RGBToHSV converts RGB to hue, saturation and value, each in [0, 1] for colours in [0, 1].
func RGBToHSV(rgb Vec3) Vec3 {
	cmax := fmaxf(rgb.X, fmaxf(rgb.Y, rgb.Z))
	cmin := minf(rgb.X, minf(rgb.Y, rgb.Z))
	cdelta := cmax - cmin
	v := cmax
	var h, s float32
	if cmax != 0 {
		s = cdelta / cmax
	}
	if s != 0 {
		cx, cy, cz := (cmax-rgb.X)/cdelta, (cmax-rgb.Y)/cdelta, (cmax-rgb.Z)/cdelta
		switch {
		case rgb.X == cmax:
			h = cz - cy
		case rgb.Y == cmax:
			h = 2 + cx - cz
		default:
			h = 4 + cy - cx
		}
		h /= 6
		if h < 0 {
			h += 1
		}
	}
	return Vec3{h, s, v}
}

// HSVToRGB converts hue, saturation and value to RGB.
func HSVToRGB(hsv Vec3) Vec3 {
	h, s, v := hsv.X, hsv.Y, hsv.Z
	if s == 0 {
		return Vec3{v, v, v}
	}
	if h == 1 {
		h = 0
	}
	h = float32(h * 6)
	i := floorf(h)
	f := h - i
	p := v * (1 - s)
	q := v * (1 - float32(s*f))
	t := v * (1 - float32(s*(1-f)))
	switch i {
	case 0:
		return Vec3{v, t, p}
	case 1:
		return Vec3{q, v, p}
	case 2:
		return Vec3{p, v, t}
	case 3:
		return Vec3{p, q, v}
	case 4:
		return Vec3{t, p, v}
	}
	return Vec3{v, p, q}
}

// RGBToHSL converts RGB to hue, saturation and lightness.
func RGBToHSL(rgb Vec3) Vec3 {
	cmax := fmaxf(rgb.X, fmaxf(rgb.Y, rgb.Z))
	cmin := minf(rgb.X, minf(rgb.Y, rgb.Z))
	l := minf(1, (cmax+cmin)/2)
	var h, s float32
	if cmax != cmin {
		cdelta := cmax - cmin
		if l > 0.5 {
			s = cdelta / (2 - cmax - cmin)
		} else {
			s = cdelta / (cmax + cmin)
		}
		switch {
		case cmax == rgb.X:
			var off float32
			if rgb.Y < rgb.Z {
				off = 6
			}
			h = (rgb.Y-rgb.Z)/cdelta + off
		case cmax == rgb.Y:
			h = (rgb.Z-rgb.X)/cdelta + 2
		default:
			h = (rgb.X-rgb.Y)/cdelta + 4
		}
	}
	h /= 6
	return Vec3{h, s, l}
}

// HSLToRGB converts hue, saturation and lightness to RGB.
func HSLToRGB(hsl Vec3) Vec3 {
	h, s, l := hsl.X, hsl.Y, hsl.Z
	nr := fabsf(float32(h*6)-3) - 1
	ng := 2 - fabsf(float32(h*6)-2)
	nb := 2 - fabsf(float32(h*6)-4)
	nr, ng, nb = clampf(nr, 0, 1), clampf(ng, 0, 1), clampf(nb, 0, 1)
	chroma := (1 - fabsf(float32(2*l)-1)) * s
	return Vec3{float32((nr-0.5)*chroma) + l, float32((ng-0.5)*chroma) + l, float32((nb-0.5)*chroma) + l}
}
