package clispatial

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

type DecalResult struct {
	clicore.JSONResult
	Target    string `json:"target"`
	DecalOnly bool   `json:"decalOnly,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Meshes    int    `json:"meshes,omitempty"`
	Materials int    `json:"materials,omitempty"`
	sceneobject.DecalReport
}

func ParseVec3CSV(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid coordinate %q", strings.TrimSpace(p))
		}
		out[i] = v
	}
	return out, nil
}

func ParseDecalSize(s string) ([2]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [2]float64{}, fmt.Errorf("want positive width,height or size, got %q", s)
		}
		return [2]float64{v, v}, nil
	}
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("want width,height, got %q", s)
	}
	w, errW := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	h, errH := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errW != nil || errH != nil || math.IsNaN(w) || math.IsInf(w, 0) || math.IsNaN(h) || math.IsInf(h, 0) || w <= 0 || h <= 0 {
		return [2]float64{}, fmt.Errorf("want positive finite width,height, got %q", s)
	}
	return [2]float64{w, h}, nil
}
