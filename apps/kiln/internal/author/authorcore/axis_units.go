package authorcore

import (
	"fmt"
	"math"
	"strings"
)

// UnitPresets names the unit conversions of kiln pivot, in help order, each with the factor it scales positions by.
var UnitPresets = []struct {
	Name   string
	Factor float64
}{
	{"none", 1},
	{"cm-to-m", 0.01},
	{"mm-to-m", 0.001},
	{"m-to-cm", 100},
	{"m-to-mm", 1000},
	{"in-to-m", 0.0254},
	{"ft-to-m", 0.3048},
}

// unitPresetAliases maps older names to those of UnitPresets.
var unitPresetAliases = map[string]string{"": "none", "m": "none", "inch-to-m": "in-to-m"}

// UnitPresetNames lists the UnitPresets names, comma-separated, for help text.
func UnitPresetNames() string {
	names := make([]string, len(UnitPresets))
	for i, p := range UnitPresets {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

// ParseUnitPreset returns the UnitPresets name s stands for, case-insensitively, and the factor it scales by.
func ParseUnitPreset(s string) (string, float64, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if alias, ok := unitPresetAliases[v]; ok {
		v = alias
	}
	for _, p := range UnitPresets {
		if p.Name == v {
			return p.Name, p.Factor, nil
		}
	}
	return "", 0, fmt.Errorf("units %q must be one of %s", s, UnitPresetNames())
}

// AxisConvertPresets names the axis conversions of kiln pivot, in help order, each as the row-major matrix it applies to positions.
var AxisConvertPresets = []struct {
	Name   string
	Matrix [3][3]float64
}{
	{"none", [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}},
	// -90 degrees about X: (x, y, z) -> (x, z, -y).
	{"z-up-to-y-up", [3][3]float64{{1, 0, 0}, {0, 0, 1}, {0, -1, 0}}},
	// +90 degrees about X: (x, y, z) -> (x, -z, y).
	{"y-up-to-z-up", [3][3]float64{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}}},
	{"flip-z", [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, -1}}},
	// 180 degrees about Y: (x, y, z) -> (-x, y, -z).
	{"flip-front", [3][3]float64{{-1, 0, 0}, {0, 1, 0}, {0, 0, -1}}},
	// +90 degrees about Y: (x, y, z) -> (z, y, -x).
	{"quarter-y", [3][3]float64{{0, 0, 1}, {0, 1, 0}, {-1, 0, 0}}},
	// -90 degrees about Y: (x, y, z) -> (-z, y, x).
	{"neg-quarter-y", [3][3]float64{{0, 0, -1}, {0, 1, 0}, {1, 0, 0}}},
}

// AxisConvertNames lists the AxisConvertPresets names, comma-separated, for help text.
func AxisConvertNames() string {
	names := make([]string, len(AxisConvertPresets))
	for i, p := range AxisConvertPresets {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

// ParseAxisConvert returns the AxisConvertPresets name s stands for, case-insensitively, empty meaning none, and its matrix.
func ParseAxisConvert(s string) (string, [3][3]float64, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		v = "none"
	}
	for _, p := range AxisConvertPresets {
		if p.Name == v {
			return p.Name, p.Matrix, nil
		}
	}
	return "", [3][3]float64{}, fmt.Errorf("axis-convert %q must be one of %s", s, AxisConvertNames())
}

// EulerXYZ returns the row-major matrix that turns by deg degrees about X, then Y, then Z; quarter turns are exact.
func EulerXYZ(deg [3]float64) [3][3]float64 {
	sx, cx := sinCosDeg(deg[0])
	sy, cy := sinCosDeg(deg[1])
	sz, cz := sinCosDeg(deg[2])
	rx := [3][3]float64{{1, 0, 0}, {0, cx, -sx}, {0, sx, cx}}
	ry := [3][3]float64{{cy, 0, sy}, {0, 1, 0}, {-sy, 0, cy}}
	rz := [3][3]float64{{cz, -sz, 0}, {sz, cz, 0}, {0, 0, 1}}
	return Mul3x3(rz, Mul3x3(ry, rx))
}

// Mul3x3 returns the product a*b of two row-major matrices, which applies b first.
func Mul3x3(a, b [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			out[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return out
}

func sinCosDeg(deg float64) (sin, cos float64) {
	rem := math.Mod(deg, 360)
	if rem < 0 {
		rem += 360
	}
	switch rem {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	return math.Sincos(deg * math.Pi / 180)
}
