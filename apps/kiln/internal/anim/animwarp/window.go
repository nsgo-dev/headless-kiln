// Package animwarp authors motion-warping windows behind kiln warpwin: spans of a clip whose root motion an engine bends at runtime so a named warp target lands on a point in the world, as Unreal's Motion Warping and Unity's MatchTarget do. It measures each window's root-motion delta and target offset, detects vault and lunge windows, validates them, stores them in glTF extras and sidecars, and holds the reference warping algorithm engines implement.
package animwarp

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Warped components, as glTF extras and sidecars name them. The names follow Unreal's Z-up convention: xy is the ground plane (glTF's x and z), z is height (glTF's y) and yaw is the turn about the up axis.
const (
	CompXY  = "xy"
	CompZ   = "z"
	CompYaw = "yaw"
)

// Window sources.
const (
	SourceManual  = "manual"
	SourceContact = "contact"
	SourceLunge   = "lunge"
)

// Mode is which components a window warps.
type Mode struct {
	XY, Z, Yaw bool
}

// Translation reports whether the mode warps any part of the root's position.
func (m Mode) Translation() bool { return m.XY || m.Z }

// Components lists the warped components in the order xy, z, yaw.
func (m Mode) Components() []string {
	var out []string
	if m.XY {
		out = append(out, CompXY)
	}
	if m.Z {
		out = append(out, CompZ)
	}
	if m.Yaw {
		out = append(out, CompYaw)
	}
	return out
}

// ModeNames are the -window mode words, which "+" joins.
var ModeNames = []string{"translation", "rotation", "both", "scale-xy", "scale-z"}

// ParseMode reads a -window mode: translation (xy and z), rotation (yaw), both, scale-xy (ground plane only) or scale-z (height only), joined with "+" to combine, such as scale-xy+rotation. An empty mode is both.
func ParseMode(s string) (Mode, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return Mode{XY: true, Z: true, Yaw: true}, nil
	}
	var m Mode
	for _, part := range strings.Split(s, "+") {
		switch strings.TrimSpace(part) {
		case "translation":
			m.XY, m.Z = true, true
		case "rotation":
			m.Yaw = true
		case "both":
			m = Mode{XY: true, Z: true, Yaw: true}
		case "scale-xy":
			m.XY = true
		case "scale-z":
			m.Z = true
		default:
			return Mode{}, fmt.Errorf("unknown warp mode %q (want %s, joined with +)", part, strings.Join(ModeNames, ", "))
		}
	}
	return m, nil
}

// modeFromComponents reads the warp list of extras and sidecars.
func modeFromComponents(comps []string) (Mode, error) {
	var m Mode
	for _, c := range comps {
		switch c {
		case CompXY:
			m.XY = true
		case CompZ:
			m.Z = true
		case CompYaw:
			m.Yaw = true
		default:
			return Mode{}, fmt.Errorf("unknown warp component %q (want xy, z or yaw)", c)
		}
	}
	if m == (Mode{}) {
		return Mode{}, errors.New("warp lists no components")
	}
	return m, nil
}

// Delta is a span's root motion in the root's frame at the span's start: Translation in meters with +x left, +y up and +z forward as glTF faces a character, and the turn about +y in degrees, counterclockwise seen from above.
type Delta struct {
	Translation [3]float64 `json:"translation"`
	YawDegrees  float64    `json:"yaw_degrees"`
}

// Window is one motion-warping window of a clip, in the shape glTF extras and sidecars store it.
type Window struct {
	// Target is the warp target's name, which the game sets a world transform for, as Unreal's WarpTargetName.
	Target string `json:"target"`
	// Start and End are seconds from the clip's start.
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Warp lists the warped components: xy, z, yaw.
	Warp []string `json:"warp"`
	// Source says how the window was found: manual, contact or lunge.
	Source string `json:"source"`
	// Effectors are the joints whose position at End defines TargetOffset, empty when the target is the root itself.
	Effectors []string `json:"effectors,omitempty"`
	// RootDelta is the authored root motion from Start to End.
	RootDelta Delta `json:"root_delta"`
	// TargetOffset is where the warp target sits relative to the root at End, in the root's frame then: the warp moves the root so that this point lands on the target.
	TargetOffset [3]float64 `json:"target_offset"`
}

// Mode returns the window's warped components.
func (w Window) Mode() (Mode, error) { return modeFromComponents(w.Warp) }

// Spec is a window as -window gives it, before the clip measures it.
type Spec struct {
	Target     string
	Start, End float64
	Mode       Mode
}

// ParseSpec reads a -window value, name:start:end[:mode], with times in seconds or, with an f suffix, frames at fps.
func ParseSpec(s string, fps float64) (Spec, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 3 || len(parts) > 4 {
		return Spec{}, fmt.Errorf("window %q: want name:start:end[:mode]", s)
	}
	sp := Spec{Target: strings.TrimSpace(parts[0])}
	if sp.Target == "" {
		return Spec{}, fmt.Errorf("window %q: the warp target name is empty", s)
	}
	var err error
	if sp.Start, err = parseTime(parts[1], fps); err != nil {
		return Spec{}, fmt.Errorf("window %q start: %w", s, err)
	}
	if sp.End, err = parseTime(parts[2], fps); err != nil {
		return Spec{}, fmt.Errorf("window %q end: %w", s, err)
	}
	mode := ""
	if len(parts) == 4 {
		mode = parts[3]
	}
	if sp.Mode, err = ParseMode(mode); err != nil {
		return Spec{}, fmt.Errorf("window %q: %w", s, err)
	}
	return sp, nil
}

func parseTime(s string, fps float64) (float64, error) {
	s = strings.TrimSpace(s)
	frames := strings.HasSuffix(s, "f")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "f"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a time in seconds or frames (12f)", s)
	}
	if frames {
		if fps <= 0 {
			return 0, fmt.Errorf("%q counts frames but the frame rate is unknown", s)
		}
		v /= fps
	}
	return v, nil
}

// minMotion is the least root travel, in meters, a translation warp needs: a window that does not move the root has nothing to scale.
const minMotion = 1e-3

// Validate checks windows against a clip of length dur whose authored root track is tr: each window must lie inside the clip and end after it starts, two windows overlapping in time must not warp the same component, and a window warping translation must move the root in the components it warps. Errors name the windows they are about.
func Validate(windows []Window, dur float64, tr *Track) error {
	const eps = 1e-6
	var errs []error
	modes := make([]Mode, len(windows))
	for i, w := range windows {
		label := fmt.Sprintf("window %q [%gs, %gs]", w.Target, w.Start, w.End)
		m, err := w.Mode()
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
			continue
		}
		modes[i] = m
		if strings.TrimSpace(w.Target) == "" {
			errs = append(errs, fmt.Errorf("%s: the warp target name is empty", label))
		}
		if w.Start < -eps || w.End > dur+eps {
			errs = append(errs, fmt.Errorf("%s: outside the clip [0s, %gs]", label, r6(dur)))
			continue
		}
		if w.End-w.Start <= eps {
			errs = append(errs, fmt.Errorf("%s: ends before it starts", label))
			continue
		}
		if tr != nil {
			if m.XY && tr.PathLength(w.Start, w.End, true, false) < minMotion {
				errs = append(errs, fmt.Errorf("%s: warps xy translation but the root does not move along the ground in it", label))
			}
			if m.Z && tr.PathLength(w.Start, w.End, false, true) < minMotion {
				errs = append(errs, fmt.Errorf("%s: warps z translation but the root does not move up or down in it", label))
			}
		}
	}
	for i := range windows {
		for j := i + 1; j < len(windows); j++ {
			a, b := windows[i], windows[j]
			if a.End <= b.Start+eps || b.End <= a.Start+eps {
				continue
			}
			ma, mb := modes[i], modes[j]
			var shared []string
			for _, c := range []struct {
				name string
				on   bool
			}{{CompXY, ma.XY && mb.XY}, {CompZ, ma.Z && mb.Z}, {CompYaw, ma.Yaw && mb.Yaw}} {
				if c.on {
					shared = append(shared, c.name)
				}
			}
			if len(shared) > 0 {
				errs = append(errs, fmt.Errorf("windows %q [%gs, %gs] and %q [%gs, %gs] overlap and both warp %s", a.Target, a.Start, a.End, b.Target, b.Start, b.End, strings.Join(shared, ", ")))
			}
		}
	}
	return errors.Join(errs...)
}

// SortWindows orders windows by start, then target name.
func SortWindows(ws []Window) {
	slices.SortStableFunc(ws, func(a, b Window) int {
		if a.Start != b.Start {
			if a.Start < b.Start {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Target, b.Target)
	})
}

func r6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
