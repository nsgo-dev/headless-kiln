package clispatial

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scatterplacement"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

type ScatterResult struct {
	clicore.JSONResult
	Surface        string                            `json:"surface"`
	Instances      []string                          `json:"instances,omitempty"`
	IncludeSurface bool                              `json:"includeSurface,omitempty"`
	PointsOnly     bool                              `json:"pointsOnly,omitempty"`
	File           string                            `json:"file,omitempty"`
	Bytes          int                               `json:"bytes,omitempty"`
	Meshes         int                               `json:"meshes,omitempty"`
	Materials      int                               `json:"materials,omitempty"`
	Rules          string                            `json:"rules,omitempty"`
	Layers         []scenescatter.ScatterLayerResult `json:"layers,omitempty"`
	Stats          scenescatter.ScatterStats         `json:"stats"`
	Points         []scenescatter.ScatterPoint       `json:"points"`
	Placement      *scatterplacement.Report          `json:"placement,omitempty"`
}

// scatterListFlag collects repeatable and/or comma-separated file paths.
type ScatterListFlag struct {
	Items []string `json:"-" yaml:"-" xml:"-"`
}

func (f *ScatterListFlag) String() string { return strings.Join(f.Items, ",") }

func (f *ScatterListFlag) Set(val string) error {
	added := 0
	for _, raw := range strings.Split(val, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		f.Items = append(f.Items, tok)
		added++
	}
	if added == 0 {
		return fmt.Errorf("empty list value %q", val)
	}
	return nil
}

func ParseScaleRange(s string) (float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, 0, fmt.Errorf("want positive scale or min,max, got %q", s)
		}
		return v, v, nil
	}
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want min,max, got %q", s)
	}
	lo, errLo := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	hi, errHi := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errLo != nil || errHi != nil || math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) || lo <= 0 || lo > hi {
		return 0, 0, fmt.Errorf("want 0 < min <= max, got %q", s)
	}
	return lo, hi, nil
}

func ParseFloatList(s string) ([]float64, error) {
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q", tok)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no numbers in %q", s)
	}
	return out, nil
}
