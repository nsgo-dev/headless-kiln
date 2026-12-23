package authorcore

import (
	"fmt"
	"strings"
)

// UnitPresets names the unit conversions kiln meshtransform and kiln pivot share, in help order, each with the factor it scales positions by.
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

// unitPresetAliases maps the names one of the two commands took before they shared UnitPresets to the shared name.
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

// AxisConvertPresets names the axis conversions kiln meshtransform and kiln pivot share, in help order, each as the row-major matrix it applies to positions.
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
