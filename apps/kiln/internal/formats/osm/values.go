package osm

import (
	"math"
	"strconv"
	"strings"
)

// ParseLength reads a length tag such as height or width in metres: a bare number is metres, and "m", "km", "ft" and feet and inches written 12'6" are converted. It reports false for anything else, such as a list or a word.
func ParseLength(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if ft, rest, ok := strings.Cut(s, "'"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(ft), 64)
		if err != nil {
			return 0, false
		}
		in := 0.0
		if rest = strings.TrimSpace(strings.TrimSuffix(rest, `"`)); rest != "" {
			if in, err = strconv.ParseFloat(rest, 64); err != nil {
				return 0, false
			}
		}
		return finiteNonNegative((f*12 + in) * 0.0254)
	}
	scale := 1.0
	for _, u := range []struct {
		suffix string
		scale  float64
	}{{"km", 1000}, {"mi", 1609.344}, {"ft", 0.3048}, {"m", 1}} {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			s, scale = strings.TrimSpace(v), u.scale
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return finiteNonNegative(v * scale)
}

func finiteNonNegative(v float64) (float64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return v, true
}

// ParseCount reads a count tag such as lanes or building:levels: a non-negative number, rounded to the nearest whole one, so 2.5 levels (a half storey) count as 3. It reports false for anything else, such as "2;3".
func ParseCount(s string) (int, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || v < 0 || v > 1e6 {
		return 0, false
	}
	return int(math.Round(v)), true
}

// Yes reports whether a boolean tag such as bridge, tunnel or oneway is set: any value but no, false and 0, as the OSM wiki asks of keys whose values name a kind (bridge=viaduct, tunnel=culvert).
func Yes(s string) bool {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "", "no", "false", "0":
		return false
	}
	return true
}
