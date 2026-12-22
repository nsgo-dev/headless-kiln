package animrootmotion

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// FCurveGenerator is Blender's Generator modifier in its expanded polynomial form.
const FCurveGenerator = "generator"

// afcvMaxOrder caps the generator polynomial at c0..c9, past which frame powers overflow float32 keys.
const afcvMaxOrder = 9

// afcvSetSharedParam sets the parameters every modifier takes (influence and the restricted frame range) and the generator's own; ok is false for any other key.
func afcvSetSharedParam(m *FCurveModifier, key, val string) (ok bool, err error) {
	num := func() (float64, error) {
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, fmt.Errorf("%s must be a finite number, got %q", key, val)
		}
		return f, nil
	}
	set := func(dst **float64) (bool, error) {
		f, err := num()
		if err == nil {
			*dst = &f
		}
		return true, err
	}
	switch key {
	case "influence":
		return set(&m.Influence)
	case "start":
		return set(&m.Start)
	case "end":
		return set(&m.End)
	case "blendin", "blendout":
		f, err := num()
		if key == "blendin" {
			m.BlendIn = f
		} else {
			m.BlendOut = f
		}
		return true, err
	}
	if m.Kind != FCurveGenerator {
		return false, nil
	}
	switch key {
	case "additive":
		b, err := strconv.ParseBool(val)
		if err != nil {
			return true, fmt.Errorf("additive must be true or false, got %q", val)
		}
		m.Additive = b
		return true, nil
	case "index":
		n, err := strconv.Atoi(val)
		if err != nil {
			return true, fmt.Errorf("index must be an integer, got %q", val)
		}
		m.Index = &n
		return true, nil
	}
	if len(key) == 2 && key[0] == 'c' && key[1] >= '0' && key[1] <= '0'+afcvMaxOrder {
		f, err := num()
		i := int(key[1] - '0')
		for len(m.Coefficients) <= i {
			m.Coefficients = append(m.Coefficients, 0)
		}
		m.Coefficients[i] = f
		return true, err
	}
	return false, nil
}

func (m FCurveModifier) validateShared() error {
	if m.Kind == FCurveGenerator {
		if len(m.Coefficients) == 0 {
			return fmt.Errorf("generator needs at least one coefficient c0..c%d", afcvMaxOrder)
		}
		if len(m.Coefficients) > afcvMaxOrder+1 {
			return fmt.Errorf("generator takes at most %d coefficients, got %d", afcvMaxOrder+1, len(m.Coefficients))
		}
		if m.Index != nil && *m.Index < 0 {
			return fmt.Errorf("generator index must be >= 0, got %d", *m.Index)
		}
	}
	if m.Influence != nil && (*m.Influence < 0 || *m.Influence > 1) {
		return fmt.Errorf("%s influence must be in [0, 1], got %g", m.Kind, *m.Influence)
	}
	if m.BlendIn < 0 || m.BlendOut < 0 {
		return fmt.Errorf("%s blendin and blendout must be >= 0 frames", m.Kind)
	}
	if (m.BlendIn > 0 || m.BlendOut > 0) && (m.Start == nil || m.End == nil) {
		return fmt.Errorf("%s blendin and blendout need both start and end", m.Kind)
	}
	if m.Start != nil && m.End != nil {
		if *m.End < *m.Start {
			return fmt.Errorf("%s end %g is before start %g", m.Kind, *m.End, *m.Start)
		}
		if m.BlendIn+m.BlendOut > *m.End-*m.Start {
			return fmt.Errorf("%s blendin + blendout (%g) is longer than the range %g-%g", m.Kind, m.BlendIn+m.BlendOut, *m.Start, *m.End)
		}
	}
	return nil
}

// afcvWeighted reports whether the modifier's influence or frame range can leave it below full effect.
func (m FCurveModifier) afcvWeighted() bool {
	return (m.Influence != nil && *m.Influence != 1) || m.Start != nil || m.End != nil
}

// afcvWeight is how much of the modifier applies at frame, as Blender's F-Curve modifier panel describes influence and restricted frame range: the influence, times 0 outside [Start, End] (each bound inclusive and optional), ramping linearly from 0 at Start to 1 over BlendIn frames and from 1 back to 0 at End over BlendOut frames. Blender's evaluation of a Generator under these settings, sampled through bpy, gives the same weights.
func (m FCurveModifier) afcvWeight(frame float64) float64 {
	w := 1.0
	if m.Influence != nil {
		w = *m.Influence
	}
	if m.Start != nil {
		in := frame - *m.Start
		if in < -afcvFrameEps {
			return 0
		}
		if m.BlendIn > 0 && in < m.BlendIn {
			w *= max(0, in) / m.BlendIn
		}
	}
	if m.End != nil {
		out := *m.End - frame
		if out < -afcvFrameEps {
			return 0
		}
		if m.BlendOut > 0 && out < m.BlendOut {
			w *= max(0, out) / m.BlendOut
		}
	}
	return w
}

// afcvBlend applies the modifier's weight between the curve before it and after it: a lerp for values, a shortest-arc slerp for rotations.
func afcvBlend(before, after afcvCurve, m FCurveModifier, fps float64, rotation bool) afcvCurve {
	if !m.afcvWeighted() {
		return after
	}
	return func(t float64) []float64 {
		w := m.afcvWeight(t * fps)
		if w <= 0 {
			return before(t)
		}
		b, a := before(t), after(t)
		if w >= 1 {
			return a
		}
		if rotation {
			qb := afcvQuat(b)
			q := qb.Mul(qb.Conj().Mul(afcvQuat(a)).Pow(w)).Norm()
			return []float64{q.X, q.Y, q.Z, q.W}
		}
		for c := range a {
			a[c] = b[c] + (a[c]-b[c])*w
		}
		return a
	}
}

// afcvSteppedWeighted is afcvStepped with Blender's time-modifier influence: the sampled frame moves from the evaluated frame towards the held one by the modifier's weight.
func afcvSteppedWeighted(prev afcvCurve, m FCurveModifier, fps float64) afcvCurve {
	if !m.afcvWeighted() {
		return afcvStepped(prev, m, fps)
	}
	return func(t float64) []float64 {
		frame := t * fps
		held := math.Floor((frame-m.Offset)/m.Step+afcvFrameEps)*m.Step + m.Offset
		w := m.afcvWeight(frame)
		return prev((frame + (held-frame)*w) / fps)
	}
}

// afcvGenerator evaluates c0 + c1*f + c2*f^2 + ... at frame f and adds it to (Additive) or puts it in place of the selected components; rotations take it as a local angle in radians about the selected axes, from identity when not additive.
func afcvGenerator(prev afcvCurve, m FCurveModifier, fps float64, rotation bool) afcvCurve {
	return func(t float64) []float64 {
		frame := t * fps
		g := 0.0
		for i := len(m.Coefficients) - 1; i >= 0; i-- {
			g = g*frame + m.Coefficients[i]
		}
		v := prev(t)
		pick := func(c int) bool { return m.Index == nil || *m.Index == c }
		if !rotation {
			for c := range v {
				if !pick(c) {
					continue
				}
				if m.Additive {
					v[c] += g
				} else {
					v[c] = g
				}
			}
			return v
		}
		var axis [3]float64
		for c := range axis {
			if pick(c) {
				axis[c] = g
			}
		}
		q := animcore.AfcvExpMap(axis[0], axis[1], axis[2])
		if m.Additive {
			q = afcvQuat(v).Mul(q)
		}
		q = q.Norm()
		return []float64{q.X, q.Y, q.Z, q.W}
	}
}

// afcvCheckIndex rejects a generator index past the channel's components (three local axes for rotations).
func afcvCheckIndex(ch gltf.AnimationChannel, mods []FCurveModifier, node string) error {
	width := ch.Stride
	if ch.Path == "rotation" {
		width = 3
	}
	for _, m := range mods {
		if m.Kind == FCurveGenerator && m.Index != nil && *m.Index >= width {
			return fmt.Errorf("generator index %d is past the %d components of %s %s", *m.Index, width, node, ch.Path)
		}
	}
	return nil
}
