package authorcore

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// AxisSpan restricts a deformation to the vertices whose position along one world axis falls within a normalized span of the bounding box of the visible geometry; vertices outside the span stay where they are. The zero value, like Min 0 and Max 1, covers every vertex.
type AxisSpan struct {
	// Axis is the world axis index: 0 for x, 1 for y, 2 for z.
	Axis int
	// Min and Max bound the span as fractions in [0, 1] of the bounding box along Axis.
	Min, Max float64
}

// ParseAxisSpan parses an axis name (x, y or z; empty is y) and a "min,max" span with 0 <= min < max <= 1 (empty is 0,1) into an AxisSpan.
func ParseAxisSpan(axis, limits string) (AxisSpan, error) {
	var span AxisSpan
	switch strings.ToLower(strings.TrimSpace(axis)) {
	case "x":
		span.Axis = 0
	case "", "y":
		span.Axis = 1
	case "z":
		span.Axis = 2
	default:
		return AxisSpan{}, fmt.Errorf("unknown axis %q (want x, y or z)", axis)
	}
	limits = strings.TrimSpace(limits)
	if limits == "" {
		span.Max = 1
		return span, nil
	}
	lo, hi, ok := strings.Cut(limits, ",")
	if !ok {
		return AxisSpan{}, fmt.Errorf("limits must be \"min,max\" in [0, 1], got %q", limits)
	}
	var err error
	if span.Min, err = strconv.ParseFloat(strings.TrimSpace(lo), 64); err != nil || math.IsNaN(span.Min) || math.IsInf(span.Min, 0) {
		return AxisSpan{}, fmt.Errorf("invalid lower limit in %q", limits)
	}
	if span.Max, err = strconv.ParseFloat(strings.TrimSpace(hi), 64); err != nil || math.IsNaN(span.Max) || math.IsInf(span.Max, 0) {
		return AxisSpan{}, fmt.Errorf("invalid upper limit in %q", limits)
	}
	if span.Min < 0 || span.Max > 1 || span.Min >= span.Max {
		return AxisSpan{}, fmt.Errorf("limits must satisfy 0 <= min < max <= 1, got %v,%v", span.Min, span.Max)
	}
	return span, nil
}

// Whole reports whether the span covers every vertex.
func (s AxisSpan) Whole() bool {
	return (s.Min == 0 && s.Max == 0) || (s.Min <= 0 && s.Max >= 1)
}

// Contains reports whether the world position p lies within the span of the bounding box bMin..bMax; a flat box puts every vertex at the middle of the span.
func (s AxisSpan) Contains(p, bMin, bMax [3]float64) bool {
	if s.Whole() {
		return true
	}
	a := s.Axis
	t := 0.5
	if extent := bMax[a] - bMin[a]; extent >= 1e-12 {
		t = math.Min(math.Max((p[a]-bMin[a])/extent, 0), 1)
	}
	return t >= s.Min-1e-12 && t <= s.Max+1e-12
}
