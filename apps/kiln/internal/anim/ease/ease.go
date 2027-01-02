// Package ease has the easing curves of animations, by the names Blender gives them.
package ease

import (
	"fmt"
	"math"
	"strings"
)

// Supported Blender easing curve families and directions.
const (
	DirIn    = "in"
	DirOut   = "out"
	DirInOut = "in-out"
)

// Parse parses a Blender easing specification such as "linear", "step", "constant",
// "cubic" (defaults to "in-out"), "cubic-in", "back-out", "expo-out", or "quad-in-out".
// An empty string defaults to ("linear", "in-out").
func Parse(spec string) (curve, dir string, err error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if s == "" {
		return "linear", DirInOut, nil
	}
	s = strings.ReplaceAll(s, "_", "-")

	dir = DirInOut
	switch {
	case strings.HasSuffix(s, "-in-out"):
		dir = DirInOut
		s = strings.TrimSuffix(s, "-in-out")
	case strings.HasSuffix(s, "-inout"):
		dir = DirInOut
		s = strings.TrimSuffix(s, "-inout")
	case strings.HasSuffix(s, "-out"):
		dir = DirOut
		s = strings.TrimSuffix(s, "-out")
	case strings.HasSuffix(s, "-in"):
		dir = DirIn
		s = strings.TrimSuffix(s, "-in")
	}

	switch s {
	case "linear", "step", "constant",
		"sine", "quad", "cubic", "quart", "quint",
		"expo", "circ", "back", "bounce", "elastic":
		return s, dir, nil
	default:
		return "", "", fmt.Errorf("unknown easing curve %q (want linear, step, constant, sine, quad, cubic, quart, quint, expo, circ, back, bounce, elastic with optional -in, -out, -in-out)", spec)
	}
}

// Eval evaluates a named Blender easing curve at normalized time t in [0, 1].
func Eval(spec string, t float64) (float64, error) {
	curve, dir, err := Parse(spec)
	if err != nil {
		return 0, err
	}
	return EvalCurve(curve, dir, t)
}

// EvalCurve evaluates the given Blender easing curve family and direction at normalized time t.
func EvalCurve(curve, dir string, t float64) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) {
		return 0, fmt.Errorf("ease time must be finite, got %g", t)
	}
	if dir == "" {
		dir = DirInOut
	}
	if dir != DirIn && dir != DirOut && dir != DirInOut {
		return 0, fmt.Errorf("unknown easing direction %q (want in, out, or in-out)", dir)
	}

	switch curve {
	case "step", "constant":
		if t >= 1 {
			return 1, nil
		}
		return 0, nil
	case "linear":
		if t <= 0 {
			return 0, nil
		}
		if t >= 1 {
			return 1, nil
		}
		return t, nil
	}

	if t <= 0 {
		return 0, nil
	}
	if t >= 1 {
		return 1, nil
	}

	switch curve {
	case "sine":
		switch dir {
		case DirIn:
			return 1 - math.Cos(t*math.Pi/2), nil
		case DirOut:
			return math.Sin(t * math.Pi / 2), nil
		default:
			return 0.5 * (1 - math.Cos(math.Pi*t)), nil
		}
	case "quad":
		return evalPolyEase(t, 2, dir), nil
	case "cubic":
		return evalPolyEase(t, 3, dir), nil
	case "quart":
		return evalPolyEase(t, 4, dir), nil
	case "quint":
		return evalPolyEase(t, 5, dir), nil
	case "expo":
		switch dir {
		case DirIn:
			return math.Pow(2, 10*(t-1)), nil
		case DirOut:
			return 1 - math.Pow(2, -10*t), nil
		default:
			if t < 0.5 {
				return 0.5 * math.Pow(2, 20*t-10), nil
			}
			return 1 - 0.5*math.Pow(2, -20*t+10), nil
		}
	case "circ":
		switch dir {
		case DirIn:
			return 1 - math.Sqrt(max(0, 1-t*t)), nil
		case DirOut:
			u := t - 1
			return math.Sqrt(max(0, 1-u*u)), nil
		default:
			if t < 0.5 {
				return 0.5 * (1 - math.Sqrt(max(0, 1-4*t*t))), nil
			}
			u := 2*t - 2
			return 0.5 * (math.Sqrt(max(0, 1-u*u)) + 1), nil
		}
	case "back":
		const s = 1.70158
		switch dir {
		case DirIn:
			return t * t * ((s+1)*t - s), nil
		case DirOut:
			u := t - 1
			return u*u*((s+1)*u+s) + 1, nil
		default:
			const s2 = s * 1.525
			if t < 0.5 {
				u := 2 * t
				return 0.5 * (u * u * ((s2+1)*u - s2)), nil
			}
			u := 2*t - 2
			return 0.5 * (u*u*((s2+1)*u+s2) + 2), nil
		}
	case "bounce":
		switch dir {
		case DirIn:
			return 1 - bounceOut(1-t), nil
		case DirOut:
			return bounceOut(t), nil
		default:
			if t < 0.5 {
				return 0.5 * (1 - bounceOut(1-2*t)), nil
			}
			return 0.5 * (1 + bounceOut(2*t-1)), nil
		}
	case "elastic":
		switch dir {
		case DirIn:
			const p = 0.3
			const s = p / 4
			u := t - 1
			return -(math.Pow(2, 10*u) * math.Sin((u-s)*(2*math.Pi)/p)), nil
		case DirOut:
			const p = 0.3
			const s = p / 4
			return math.Pow(2, -10*t)*math.Sin((t-s)*(2*math.Pi)/p) + 1, nil
		default:
			const p = 0.45
			const s = p / 4
			u := 2*t - 1
			if u < 0 {
				return -0.5 * (math.Pow(2, 10*u) * math.Sin((u-s)*(2*math.Pi)/p)), nil
			}
			return 0.5*(math.Pow(2, -10*u)*math.Sin((u-s)*(2*math.Pi)/p)) + 1, nil
		}
	default:
		return 0, fmt.Errorf("unknown easing curve %q", curve)
	}
}

func evalPolyEase(t float64, power int, dir string) float64 {
	pow := func(x float64) float64 {
		r := 1.0
		for range power {
			r *= x
		}
		return r
	}
	switch dir {
	case DirIn:
		return pow(t)
	case DirOut:
		return 1 - pow(1-t)
	default:
		if t < 0.5 {
			return 0.5 * pow(2*t)
		}
		return 1 - 0.5*pow(2*(1-t))
	}
}

func bounceOut(t float64) float64 {
	const n1 = 7.5625
	const d1 = 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		u := t - 1.5/d1
		return n1*u*u + 0.75
	case t < 2.5/d1:
		u := t - 2.25/d1
		return n1*u*u + 0.9375
	default:
		u := t - 2.625/d1
		return n1*u*u + 0.984375
	}
}
