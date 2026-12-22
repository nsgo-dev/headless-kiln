package blendfunc

// The Noise Texture node, ported from Cycles' svm/noisetex.h.

// NoiseTextureParams are the Noise Texture node's settings and unlinked inputs.
type NoiseTextureParams struct {
	Dimensions int // 1 to 4; 1 reads W only, 4 reads Vector and W
	FractalParams
	Scale      float32
	Distortion float32
}

// randomOffset returns the seeded offset in [100, 200] per axis that Blender adds to decorrelate the distortion and colour channels.
func randomOffset(n int, seed float32) pt {
	if n == 1 {
		return pt1(100 + float32(HashFloatToFloat(seed)*100))
	}
	p := pt{n: n}
	for i := 0; i < n; i++ {
		p.v[i] = 100 + float32(HashFloat2ToFloat(seed, float32(i))*100)
	}
	return p
}

// NoiseTexture evaluates the node at vector and w, returning its Factor and Color outputs.
func NoiseTexture(p NoiseTextureParams, vector Vec3, w float32) (float32, Vec3) {
	f := p.FractalParams
	f.Detail = clampf(f.Detail, 0, 15)
	f.Roughness = fmaxf(f.Roughness, 0)
	vector = vector.Scale(p.Scale)
	w *= p.Scale
	var q pt
	switch p.Dimensions {
	case 1:
		q = pt1(w)
	case 2:
		q = pt2(vector.X, vector.Y)
	case 4:
		q = pt4(vector, w)
	default:
		q = pt3(vector)
	}
	n := q.n
	if p.Distortion != 0 {
		var d pt
		d.n = n
		for i := 0; i < n; i++ {
			d.v[i] = float32(snoise(q.add(randomOffset(n, float32(i)))) * p.Distortion)
		}
		q = q.add(d)
	}
	value := f.eval(q)
	// The colour channels' seeds follow the distortion seeds: 1 and 2 in 1D, n and n+1 above.
	seed := float32(n)
	if n == 1 {
		seed = 1
	}
	color := Vec3{value, f.eval(q.add(randomOffset(n, seed))), f.eval(q.add(randomOffset(n, seed+1)))}
	return value, color
}
