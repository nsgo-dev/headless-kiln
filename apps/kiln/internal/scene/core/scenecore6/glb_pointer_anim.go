package scenecore6

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// PointerProperties lists the animatable properties of a target kind, sorted.
func PointerProperties(kind string) []string {
	props := make([]string, 0, len(scenecore4.PointerProps[kind]))
	for p := range scenecore4.PointerProps[kind] {
		props = append(props, p)
	}
	slices.Sort(props)
	return props
}

func CheckPointerTrack(tr scenecore4.PointerTrack) error {
	if tr.Target.Width < 1 || tr.Target.Width > 4 {
		return fmt.Errorf("%s: width %d", tr.Target, tr.Target.Width)
	}
	if tr.Interpolation != "LINEAR" && tr.Interpolation != "STEP" {
		return fmt.Errorf("%s: interpolation %q (want LINEAR or STEP)", tr.Target, tr.Interpolation)
	}
	if len(tr.Times) == 0 {
		return fmt.Errorf("%s: no keys", tr.Target)
	}
	if len(tr.Values) != len(tr.Times)*tr.Target.Width {
		return fmt.Errorf("%s: %d values for %d keys of %d", tr.Target, len(tr.Values), len(tr.Times), tr.Target.Width)
	}
	for i, t := range tr.Times {
		if math.IsNaN(float64(t)) || math.IsInf(float64(t), 0) || t < 0 || (i > 0 && t <= tr.Times[i-1]) {
			return fmt.Errorf("%s: key times must be finite, >= 0 and increasing, got %g at key %d", tr.Target, t, i)
		}
	}
	for _, v := range tr.Values {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fmt.Errorf("%s: values must be finite", tr.Target)
		}
	}
	return nil
}

// materialWarnings reports keys that the material's alpha mode ignores.
func MaterialWarnings(t scenecore2.PointerTarget, mat map[string]any, tr scenecore4.PointerTrack) []string {
	mode, _ := mat["alphaMode"].(string)
	if mode == "" {
		mode = "OPAQUE"
	}
	switch t.Property {
	case "baseColorFactor":
		if mode != "OPAQUE" {
			return nil
		}
		for i := 3; i < len(tr.Values); i += 4 {
			if tr.Values[i] < 1 {
				return []string{fmt.Sprintf("%s: alpha keys below 1 have no effect while alphaMode is OPAQUE; set it to BLEND or MASK", t)}
			}
		}
	case "alphaCutoff":
		if mode != "MASK" {
			return []string{fmt.Sprintf("%s: alphaCutoff only applies when alphaMode is MASK, not %s", t, mode)}
		}
	}
	return nil
}
