package cadcore

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// CanonicalUnits returns the short name of units (m, mm, cm or in) and the metres in one of them; units UnitScale does not accept are metres.
func CanonicalUnits(units string) (string, float64) {
	s, ok := UnitScale(units)
	switch {
	case !ok:
		return "m", 1
	case s == 0.001:
		return "mm", s
	case s == 0.01:
		return "cm", s
	case s == 0.0254:
		return "in", s
	}
	return "m", 1
}

// ParseLength reads a length in metres, or with a unit UnitScale accepts written after it, as 0.8mm or 0.8 mm.
func ParseLength(s string) (float64, error) {
	t := strings.TrimSpace(s)
	numPart := strings.TrimRightFunc(t, unicode.IsLetter)
	scale := 1.0
	if unit := t[len(numPart):]; unit != "" {
		sc, ok := UnitScale(unit)
		if !ok {
			return 0, fmt.Errorf("%q has unknown unit %q: use m, mm, cm or in", s, unit)
		}
		scale = sc
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(numPart), 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a length: write metres, or a number with m, mm, cm or in", s)
	}
	// Round away the binary residue of the conversion, so 0.8mm is exactly the 0.0008 a reader would write.
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v*scale, 'g', 15, 64), 64)
	return r, nil
}

// lengthDecimals keeps a micrometre in each unit's figures.
var lengthDecimals = map[string]float64{"m": 1e6, "cm": 1e4, "mm": 1e3, "in": 1e5}

// FormatLength writes a length in metres in units to the micrometre, followed by the unit: 0.8 mm.
func FormatLength(m float64, units string) string {
	return FormatNumber(m, units) + " " + unitName(units)
}

// FormatNumber writes a length in metres as a bare number in units, to the micrometre.
func FormatNumber(m float64, units string) string {
	name, scale := CanonicalUnits(units)
	d := lengthDecimals[name]
	r := math.Round(m/scale*d) / d
	if r == 0 {
		r = 0
	}
	return strconv.FormatFloat(r, 'g', -1, 64)
}

// FormatPoint writes a point in metres as [x, y, z] in units, to the micrometre.
func FormatPoint(p Vec3, units string) string {
	return "[" + FormatNumber(p.X, units) + ", " + FormatNumber(p.Y, units) + ", " + FormatNumber(p.Z, units) + "]"
}

// FormatArea writes an area in square metres in square units to 6 significant digits, followed by the unit: 12.5 mm2.
func FormatArea(m2 float64, units string) string {
	name, scale := CanonicalUnits(units)
	r, _ := strconv.ParseFloat(strconv.FormatFloat(m2/(scale*scale), 'g', 6, 64), 64)
	if r == 0 {
		r = 0
	}
	return strconv.FormatFloat(r, 'g', -1, 64) + " " + name + "2"
}

func unitName(units string) string {
	name, _ := CanonicalUnits(units)
	return name
}
