package scenemarina

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// validateSculptDeforms validates a document or group's deform list.
// prefix is "" for the document or "groups[i]" for a group.
func ValidateSculptDeforms(prefix string, raw []scenesculpt.SculptDeform) error {
	if len(raw) == 0 {
		return nil
	}
	listField := "deform"
	if prefix != "" {
		listField = prefix + ".deform"
	}
	if len(raw) > scenesculpt.SculptMaxDeforms {
		return scenesculpt.SculptFieldErr(listField, "has %d deformers, at most %d are allowed", len(raw), scenesculpt.SculptMaxDeforms)
	}
	for i, d := range raw {
		field := func(key string) string {
			base := loaderr.Join(listField, i)
			if key == "" {
				return base
			}
			return loaderr.Join(base, key)
		}
		typ := strings.ToLower(strings.TrimSpace(d.Type))
		axStr := strings.ToLower(strings.TrimSpace(d.Axis))
		if axStr != "" && !slices.Contains(SculptAxes, axStr) {
			return scenesculpt.SculptFieldErr(field("axis"), "must be x, y or z, got %q", d.Axis)
		}
		ax := 1
		if axStr != "" {
			ax = scenesculpt.AxisIdx(axStr)
		}
		dirStr := strings.ToLower(strings.TrimSpace(d.Dir))
		if dirStr != "" && !slices.Contains(SculptAxes, dirStr) {
			return scenesculpt.SculptFieldErr(field("dir"), "must be x, y or z, got %q", d.Dir)
		}
		dirAx := scenesculpt.SculptDefaultPerpAxis(ax)
		if dirStr != "" {
			dirAx = scenesculpt.AxisIdx(dirStr)
		}
		if err := scenesculpt.CheckFinite(field("phase"), d.Phase); err != nil {
			return err
		}

		if typ != "billow" && (d.Pos != nil || d.Ribs != nil) {
			return scenesculpt.SculptFieldErr(field(""), "only billow takes pos or ribs")
		}

		switch typ {
		case "twist":
			if d.Dir != "" {
				return scenesculpt.SculptFieldErr(field("dir"), "twist does not take dir")
			}
			if d.Factor != nil {
				return scenesculpt.SculptFieldErr(field("factor"), "twist does not take factor")
			}
			if d.Amplitude != nil || d.Frequency != nil || d.Phase != 0 {
				return scenesculpt.SculptFieldErr(field(""), "twist does not take amplitude, frequency or phase")
			}
			if (d.Angle == nil) == (d.AngleDeg == nil) {
				return scenesculpt.SculptFieldErr(field("angle"), "twist requires exactly one of angle or angleDeg")
			}
			if d.Angle != nil {
				if err := scenesculpt.CheckFinite(field("angle"), *d.Angle); err != nil {
					return err
				}
			}
			if d.AngleDeg != nil {
				if err := scenesculpt.CheckFinite(field("angleDeg"), *d.AngleDeg); err != nil {
					return err
				}
			}
		case "bend":
			if dirAx == ax {
				return scenesculpt.SculptFieldErr(field("dir"), "bend dir must differ from axis")
			}
			if d.Factor != nil {
				return scenesculpt.SculptFieldErr(field("factor"), "bend does not take factor")
			}
			if d.Amplitude != nil || d.Frequency != nil || d.Phase != 0 {
				return scenesculpt.SculptFieldErr(field(""), "bend does not take amplitude, frequency or phase")
			}
			if (d.Angle == nil) == (d.AngleDeg == nil) {
				return scenesculpt.SculptFieldErr(field("angle"), "bend requires exactly one of angle or angleDeg")
			}
			var ang float64
			if d.Angle != nil {
				if err := scenesculpt.CheckFinite(field("angle"), *d.Angle); err != nil {
					return err
				}
				ang = *d.Angle
			} else {
				if err := scenesculpt.CheckFinite(field("angleDeg"), *d.AngleDeg); err != nil {
					return err
				}
				ang = *d.AngleDeg * math.Pi / 180
			}
			if math.Abs(ang) >= 2*math.Pi-1e-6 {
				return scenesculpt.SculptFieldErr(field("angle"), "bend angle must be strictly less than 360 degrees (2*pi rad)")
			}
		case "taper":
			if d.Dir != "" {
				return scenesculpt.SculptFieldErr(field("dir"), "taper does not take dir")
			}
			if d.Angle != nil || d.AngleDeg != nil {
				return scenesculpt.SculptFieldErr(field("angle"), "taper does not take angle or angleDeg")
			}
			if d.Amplitude != nil || d.Frequency != nil || d.Phase != 0 {
				return scenesculpt.SculptFieldErr(field(""), "taper does not take amplitude, frequency or phase")
			}
			if d.Factor == nil {
				return scenesculpt.SculptFieldErr(field("factor"), "taper requires factor")
			}
			if err := scenesculpt.CheckFinite(field("factor"), *d.Factor); err != nil {
				return err
			}
			if *d.Factor <= 0 {
				return scenesculpt.SculptFieldErr(field("factor"), "must be positive, got %v", *d.Factor)
			}
		case "wave":
			if dirAx == ax {
				return scenesculpt.SculptFieldErr(field("dir"), "wave dir must differ from axis")
			}
			if d.Angle != nil || d.AngleDeg != nil {
				return scenesculpt.SculptFieldErr(field("angle"), "wave does not take angle or angleDeg")
			}
			if d.Factor != nil {
				return scenesculpt.SculptFieldErr(field("factor"), "wave does not take factor")
			}
			if d.Amplitude == nil {
				return scenesculpt.SculptFieldErr(field("amplitude"), "wave requires amplitude")
			}
			if err := scenesculpt.CheckFinite(field("amplitude"), *d.Amplitude); err != nil {
				return err
			}
			if d.Frequency == nil {
				return scenesculpt.SculptFieldErr(field("frequency"), "wave requires frequency")
			}
			if err := scenesculpt.CheckFinite(field("frequency"), *d.Frequency); err != nil {
				return err
			}
			if *d.Frequency <= 0 {
				return scenesculpt.SculptFieldErr(field("frequency"), "must be positive, got %v", *d.Frequency)
			}
		case "billow":
			if d.Axis != "" || d.Dir != "" || d.Angle != nil || d.AngleDeg != nil || d.Factor != nil || d.Frequency != nil || d.Phase != 0 {
				return scenesculpt.SculptFieldErr(field(""), "billow takes only pos, ribs and amplitude")
			}
			if d.Amplitude == nil {
				return scenesculpt.SculptFieldErr(field("amplitude"), "billow requires amplitude")
			}
			if err := scenesculpt.CheckFinite(field("amplitude"), *d.Amplitude); err != nil {
				return err
			}
			if err := scenesculpt.ValidateBillow(&d, field); err != nil {
				return err
			}
		default:
			return scenesculpt.SculptFieldErr(field("type"), "unknown deform type %q (want twist, bend, taper, wave or billow)", d.Type)
		}
	}
	return nil
}
