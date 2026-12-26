package animslice

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// CropCurve returns the keys of ch over start to end seconds, at their own times, with a key at each cut that keeps the curve's value there and, on a CUBICSPLINE channel, its slope. It returns false for a curve that cannot be cut into keys: one with missing values, or a CUBICSPLINE rotation cut between keys, since a normalized quaternion key would change the polynomial on the remaining segment.
func CropCurve(ch gltf.AnimationChannel, start, end float32) (times, values []float32, ok bool) {
	switch ch.Interpolation {
	case gltf.InterpolationStep:
		return cropSteps(ch, start, end)
	case gltf.InterpolationCubicSpline:
		return cropCubic(ch, start, end)
	}
	return cropLinear(ch, start, end)
}

func cropTimes(times []float32, start, end float32) []float32 {
	first, exact := slices.BinarySearch(times, start)
	if exact {
		first++
	}
	last, _ := slices.BinarySearch(times, end)
	keys := make([]float32, 1, max(0, last-first)+2)
	keys[0] = start
	if first < last {
		keys = append(keys, times[first:last]...)
	}
	return append(keys, end)
}

func cropSteps(ch gltf.AnimationChannel, start, end float32) (times, values []float32, ok bool) {
	if len(ch.Times) == 0 || len(ch.Values) != len(ch.Times)*ch.Stride {
		return nil, nil, false
	}
	times = cropTimes(ch.Times, start, end)
	for _, t := range times {
		k, exact := slices.BinarySearch(ch.Times, t)
		if !exact {
			k = max(0, k-1)
		}
		values = append(values, ch.Values[k*ch.Stride:(k+1)*ch.Stride]...)
	}
	return times, values, true
}

func cropLinear(ch gltf.AnimationChannel, start, end float32) (times, values []float32, ok bool) {
	if len(ch.Times) == 0 || len(ch.Values) != len(ch.Times)*ch.Stride {
		return nil, nil, false
	}
	times = cropTimes(ch.Times, start, end)
	for _, t := range times {
		if i, exact := slices.BinarySearch(ch.Times, t); exact {
			values = append(values, ch.Values[i*ch.Stride:(i+1)*ch.Stride]...)
			continue
		}
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathRotation:
			v := s.Rotation
			values = append(values, v.X, v.Y, v.Z, v.W)
		case gltf.PathTranslation:
			v := s.Translation
			values = append(values, v.X, v.Y, v.Z)
		case gltf.PathScale:
			v := s.Scale
			values = append(values, v.X, v.Y, v.Z)
		case gltf.PathWeights:
			values = append(values, s.Weights...)
		default:
			return nil, nil, false
		}
	}
	return times, values, true
}

func cropCubic(ch gltf.AnimationChannel, start, end float32) (times, values []float32, ok bool) {
	w := ch.Stride
	if len(ch.Times) < 2 || len(ch.Values) != 3*w*len(ch.Times) {
		return nil, nil, false
	}
	times = cropTimes(ch.Times, start, end)
	values = make([]float32, 3*w*len(times))
	for i, t := range times {
		key := values[3*w*i : 3*w*(i+1)]
		k, exact := slices.BinarySearch(ch.Times, t)
		switch {
		case exact:
			copy(key, ch.Values[3*w*k:])
			// glTF clamps before the first key and after the last, regardless of unused endpoint tangents.
			if k == 0 && i != 0 {
				clear(key[:w])
			}
			if k == len(ch.Times)-1 && i != len(times)-1 {
				clear(key[2*w:])
			}
		case k == 0 || k == len(ch.Times):
			value := 3*w*min(k, len(ch.Times)-1) + w
			copy(key[w:2*w], ch.Values[value:])
		case ch.Path == gltf.PathRotation:
			return nil, nil, false
		default:
			cubicBoundary(key, ch, k, t)
		}
	}
	return times, values, true
}

// cubicBoundary evaluates a Hermite segment and its derivative at a cut between keys k-1 and k.
func cubicBoundary(key []float32, ch gltf.AnimationChannel, k int, t float32) {
	w := ch.Stride
	dt := float64(ch.Times[k]) - float64(ch.Times[k-1])
	u := (float64(t) - float64(ch.Times[k-1])) / dt
	left, right := ch.Values[3*w*(k-1):], ch.Values[3*w*k:]
	for j := range w {
		p, q := float64(left[w+j]), float64(right[w+j])
		m, n := float64(left[2*w+j])*dt, float64(right[j])*dt
		a, b := 2*(p-q)+m+n, 3*(q-p)-2*m-n
		key[w+j] = float32(((a*u+b)*u+m)*u + p)
		slope := float32(((3*a*u+2*b)*u + m) / dt)
		key[j], key[2*w+j] = slope, slope
	}
}
