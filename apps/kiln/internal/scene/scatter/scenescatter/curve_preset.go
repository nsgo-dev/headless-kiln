package scenescatter

import "math"

// CurvePresets are the names of the built-in pipe paths CurvePresetPoints returns, in the order kiln curve -preset lists them.
var CurvePresets = []string{"l-bend", "u-bend", "s-curve", "arch", "coil"}

// CurvePresetPoints returns the control points of the built-in pipe path name, in metres with +Y up, and whether name is one: an L bend, a U bend, an S curve, an arch or a coil of two turns.
func CurvePresetPoints(name string) ([]CurveControlPoint, bool) {
	var pts [][3]float64
	switch name {
	case "l-bend":
		pts = [][3]float64{{0, 0, 0}, {0, 1, 0}, {1, 1, 0}}
	case "u-bend":
		pts = [][3]float64{{0, 0, 0}, {0, 1.2, 0}, {1.0, 1.2, 0}, {1.0, 0, 0}}
	case "s-curve":
		pts = [][3]float64{{0, 0, 0}, {0, 0.8, 0.4}, {0.8, 1.6, 0.4}, {0.8, 2.4, 0}}
	case "arch":
		pts = [][3]float64{{-1.0, 0, 0}, {-1.0, 1.2, 0}, {0, 2.0, 0}, {1.0, 1.2, 0}, {1.0, 0, 0}}
	case "coil":
		const (
			turns   = 2
			perTurn = 8
			coilR   = 0.6
			height  = 1.6
		)
		total := turns*perTurn + 1
		pts = make([][3]float64, total)
		for i := range total {
			frac := float64(i) / float64(total-1)
			ang := 2 * math.Pi * turns * frac
			pts[i] = [3]float64{cleanCurveZero(coilR * math.Cos(ang)), cleanCurveZero(height * frac), cleanCurveZero(coilR * math.Sin(ang))}
		}
	default:
		return nil, false
	}
	out := make([]CurveControlPoint, len(pts))
	for i, p := range pts {
		out[i] = CurveControlPoint{Pos: p}
	}
	return out, true
}

// cleanCurveZero snaps values within 1e-12 of zero, including -0, to 0 so preset points print and hash the same everywhere.
func cleanCurveZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}
