package scenefbx

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type PointerClipKey struct {
	Object, Clip string `json:"-" yaml:"-" xml:"-"`
}

// pointerTrack is a channel bound to the value it drives.
type InternalPointerTrack struct {
	Ch   PointerChannel `json:"-" yaml:"-" xml:"-"`
	Dst  []float32      // the current value, Width floats, written by Add
	Rest []float32      `json:"-" yaml:"-" xml:"-"`
}

// pointerMaterial is one glTF material of one model object: the parts drawing it and the glTF values its channels animate.
type InternalPointerMaterial struct {
	Parts    []*scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	Factor   [3]float32         `json:"-" yaml:"-" xml:"-"` // emissiveFactor
	Strength [1]float32         // KHR_materials_emissive_strength
	Base     [4]float32         `json:"-" yaml:"-" xml:"-"`
	Metallic [1]float32         `json:"-" yaml:"-" xml:"-"`
	Rough    [1]float32         `json:"-" yaml:"-" xml:"-"`
	Cutoff   [1]float32
	Offset   [2]float32 // the base color texture's KHR_texture_transform
	Scale    [2]float32 `json:"-" yaml:"-" xml:"-"`
	RestRot  float32
	RestOff  [2]float32
	RestScl  [2]float32 `json:"-" yaml:"-" xml:"-"`
	// set marks the fields a channel drives: emissive, base, metallic, rough, cutoff, uv.
	Set [6]bool `json:"-" yaml:"-" xml:"-"`
	// restVals are the glTF values above as loaded.
	RestVals PointerMaterialValues `json:"-" yaml:"-" xml:"-"`
}

type PointerMaterialValues struct {
	Factor   [3]float32 `json:"-" yaml:"-" xml:"-"`
	Strength [1]float32 `json:"-" yaml:"-" xml:"-"`
	Base     [4]float32 `json:"-" yaml:"-" xml:"-"`
	Metallic [1]float32 `json:"-" yaml:"-" xml:"-"`
	Rough    [1]float32 `json:"-" yaml:"-" xml:"-"`
	Cutoff   [1]float32
	Offset   [2]float32
	Scale    [2]float32 `json:"-" yaml:"-" xml:"-"`
}

type InternalPointerLight struct {
	Light     *scenemodel.Light `json:"-" yaml:"-" xml:"-"`
	Color     [3]float32        `json:"-" yaml:"-" xml:"-"`
	Intensity [1]float32
	RestColor [3]float32
	RestInt   float32 `json:"-" yaml:"-" xml:"-"`
	Mult      float32
}

type InternalPointerCamera struct {
	Cam      *scenemodel.Camera `json:"-" yaml:"-" xml:"-"`
	Yfov     [1]float32
	RestYFov float32 `json:"-" yaml:"-" xml:"-"`
}

func (m *InternalPointerMaterial) Flush() {
	for _, part := range m.Parts {
		mat := part.Material
		if m.Set[0] {
			s := max(m.Strength[0], 0)
			mat.Emissive = math3d.Vec3{X: max(m.Factor[0], 0) * s, Y: max(m.Factor[1], 0) * s, Z: max(m.Factor[2], 0) * s}
		}
		if m.Set[1] {
			mat.BaseColor = math3d.Vec4{X: unit32(m.Base[0]), Y: unit32(m.Base[1]), Z: unit32(m.Base[2]), W: unit32(m.Base[3])}
		}
		if m.Set[2] {
			mat.Metallic = unit32(m.Metallic[0])
		}
		if m.Set[3] {
			mat.Roughness = unit32(m.Rough[0])
		}
		if m.Set[4] {
			mat.AlphaCutoff = m.Cutoff[0]
		}
		if m.Set[5] && m.RestScl[0] != 0 && m.RestScl[1] != 0 {
			// Build bakes the base color texture's own transform into the UVs (uv*S0 + O0), so the change from it is applied on top: uv' = (uv - O0)*S/S0 + O.
			sx, sy := m.Scale[0]/m.RestScl[0], m.Scale[1]/m.RestScl[1]
			mat.UVTransform = render3d.UVTransform{Scale: [2]float32{sx, sy}, Offset: [2]float32{m.Offset[0] - m.RestOff[0]*sx, m.Offset[1] - m.RestOff[1]*sy}}
		}
		part.Material = mat
	}
}

func unit32(v float32) float32 { return min(max(v, 0), 1) }

// samplePointer evaluates the channel at t seconds, held at its first and last keys.
func SamplePointer(ch PointerChannel, t float32) []float32 {
	w := ch.Width
	key := func(k int) []float32 {
		if ch.Interpolation == "CUBICSPLINE" {
			return ch.Values[(3*k+1)*w : (3*k+2)*w]
		}
		return ch.Values[k*w : (k+1)*w]
	}
	n := len(ch.Times)
	if t <= ch.Times[0] || n == 1 {
		return key(0)
	}
	if t >= ch.Times[n-1] {
		return key(n - 1)
	}
	k := 0
	for k+1 < n && ch.Times[k+1] <= t {
		k++
	}
	t0, t1 := ch.Times[k], ch.Times[k+1]
	dt := t1 - t0
	u := (t - t0) / dt
	out := make([]float32, w)
	switch ch.Interpolation {
	case "STEP":
		copy(out, key(k))
	case "CUBICSPLINE":
		p0, p1 := key(k), key(k+1)
		m0 := ch.Values[(3*k+2)*w : (3*k+3)*w]   // out-tangent of k
		m1 := ch.Values[(3*(k+1))*w : (3*k+4)*w] // in-tangent of k+1
		u2, u3 := u*u, u*u*u
		for i := range out {
			out[i] = (2*u3-3*u2+1)*p0[i] + (u3-2*u2+u)*dt*m0[i] + (-2*u3+3*u2)*p1[i] + (u3-u2)*dt*m1[i]
		}
	default:
		a, b := key(k), key(k+1)
		for i := range out {
			out[i] = a[i] + (b[i]-a[i])*u
		}
	}
	return out
}

// linearRGBHex is scenemodel's conversion of a linear glTF color in [0, 1] to the sRGB CSS color a LightDoc holds.
func LinearRGBHex(c [3]float32) string {
	toSRGB := func(v float32) int {
		v = unit32(v)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*float32(math.Pow(float64(v), 1/2.4)) - 0.055
		}
		return int(v*255 + 0.5)
	}
	const digits = "0123456789abcdef"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range c {
		x := toSRGB(v)
		b[1+2*i], b[2+2*i] = digits[x>>4], digits[x&15]
	}
	return string(b)
}
