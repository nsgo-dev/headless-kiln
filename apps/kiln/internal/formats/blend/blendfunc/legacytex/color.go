package legacytex

// rgbToHSV and hsvToRGB are Blender's colour conversions, used by the saturation adjustment.

func rgbToHSV(r, g, b float32) (float32, float32, float32) {
	k := float32(0)
	if g < b {
		g, b = b, g
		k = -1
	}
	minGB := b
	if r < g {
		r, g = g, r
		k = -2.0/6.0 - k
		if g < b {
			minGB = g
		} else {
			minGB = b
		}
	}
	chroma := r - minGB
	return fabsf(k + (g-b)/(float32(6*chroma)+1e-20)), chroma / (r + 1e-20), r
}

func hsvToRGB(h, s, v float32) (float32, float32, float32) {
	nr := clamp01(fabsf(float32(h*6)-3) - 1)
	ng := clamp01(2 - fabsf(float32(h*6)-2))
	nb := clamp01(2 - fabsf(float32(h*6)-4))
	return float32((float32((nr-1)*s) + 1) * v), float32((float32((ng-1)*s) + 1) * v), float32((float32((nb-1)*s) + 1) * v)
}
