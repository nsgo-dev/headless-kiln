package scene

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// StripPointerGLB returns glb without its KHR_animation_pointer channels, so gltf.Load accepts it (https://github.com/nsgo-dev/nsgo-game/issues/4033), or glb itself when it has none or does not decode. Drop it, with SplitPointerGLB, once NSGo Game loads these channels.
func StripPointerGLB(glb []byte) []byte {
	out, _ := splitPointerChannels(glb, true)
	return out
}

// SplitPointerGLB returns glb without its KHR_animation_pointer channels and the channels it took out, or glb itself and no channels when it has none.
func SplitPointerGLB(glb []byte) ([]byte, []PointerChannel, error) {
	out, refs := splitPointerChannels(glb, true)
	if len(refs) == 0 {
		return glb, nil, nil
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		return nil, nil, err
	}
	return out, loadPointerChannels(doc, refs), nil
}

const pointerTimeEps = 1e-6

// Retime places the channel's keys in [from, to] at at+scale*(t-from) on a new timeline, adding a key where the window cuts between keys so the curve inside it is kept; a negative scale reverses it. It reports false when no key is left.
func (c PointerChannel) Retime(from, to, scale, at float64) (PointerChannel, bool) {
	n := len(c.Times)
	w := c.Width
	cubic := c.Interpolation == "CUBICSPLINE"
	kw := w
	if cubic {
		kw = 3 * w
	}
	if n == 0 || w <= 0 || len(c.Values) != n*kw || scale == 0 || math.IsNaN(scale) || to < from {
		return PointerChannel{}, false
	}
	type key struct {
		t float64
		v []float32
	}
	var keys []key
	first, last := float64(c.Times[0]), float64(c.Times[n-1])
	if from > first+pointerTimeEps {
		keys = append(keys, key{from, c.sampleKey(from)})
	}
	for i, t := range c.Times {
		if tt := float64(t); tt >= from-pointerTimeEps && tt <= to+pointerTimeEps {
			keys = append(keys, key{min(max(tt, from), to), slices.Clone(c.Values[i*kw : (i+1)*kw])})
		}
	}
	if to < last-pointerTimeEps && to > from+pointerTimeEps {
		keys = append(keys, key{to, c.sampleKey(to)})
	}
	keys = slices.CompactFunc(keys, func(a, b key) bool { return math.Abs(a.t-b.t) <= pointerTimeEps })
	if len(keys) == 0 {
		return PointerChannel{}, false
	}
	if cubic {
		for _, k := range keys {
			for i := range w {
				k.v[i] /= float32(scale)
				k.v[2*w+i] /= float32(scale)
			}
			if scale < 0 {
				for i := range w {
					k.v[i], k.v[2*w+i] = k.v[2*w+i], k.v[i]
				}
			}
		}
	}
	if scale < 0 {
		slices.Reverse(keys)
		if c.Interpolation == "STEP" {
			// A STEP key holds its value until the next key, so reversed each key takes the value that held before it.
			for i := 0; i+1 < len(keys); i++ {
				keys[i].v = keys[i+1].v
			}
		}
	}
	out := PointerChannel{Clip: c.Clip, Anim: c.Anim, Pointer: c.Pointer, Interpolation: c.Interpolation, Width: w}
	for _, k := range keys {
		out.Times = append(out.Times, float32(max(0, at+scale*(k.t-from))))
		out.Values = append(out.Values, k.v...)
	}
	return out, true
}

// sampleKey is the channel's key at t, for a key the window adds: the value, and for CUBICSPLINE the curve's slope as both tangents.
func (c PointerChannel) sampleKey(t float64) []float32 {
	v := slices.Clone(samplePointer(c, float32(t)))
	if c.Interpolation == "LINEAR" && c.Width == 4 && strings.HasSuffix(c.Pointer, "/rotation") {
		var l float32
		for _, x := range v {
			l += x * x
		}
		if l > 0 {
			l = float32(math.Sqrt(float64(l)))
			for i := range v {
				v[i] /= l
			}
		}
	}
	if c.Interpolation != "CUBICSPLINE" {
		return v
	}
	d := c.cubicSlope(float32(t))
	out := make([]float32, 0, 3*c.Width)
	out = append(out, d...)
	out = append(out, v...)
	return append(out, d...)
}

// cubicSlope is the derivative of a CUBICSPLINE channel at t, which lies inside its keys.
func (c PointerChannel) cubicSlope(t float32) []float32 {
	w, n := c.Width, len(c.Times)
	out := make([]float32, w)
	if t <= c.Times[0] || t >= c.Times[n-1] {
		return out
	}
	k := 0
	for k+1 < n && c.Times[k+1] <= t {
		k++
	}
	t0, t1 := c.Times[k], c.Times[k+1]
	dt := t1 - t0
	u := (t - t0) / dt
	p0, p1 := c.Values[(3*k+1)*w:(3*k+2)*w], c.Values[(3*(k+1)+1)*w:(3*(k+1)+2)*w]
	m0, m1 := c.Values[(3*k+2)*w:(3*k+3)*w], c.Values[(3*(k+1))*w:(3*k+4)*w]
	u2 := u * u
	for i := range out {
		out[i] = ((6*u2-6*u)*p0[i] + (3*u2-4*u+1)*dt*m0[i] + (-6*u2+6*u)*p1[i] + (3*u2-2*u)*dt*m1[i]) / dt
	}
	return out
}
