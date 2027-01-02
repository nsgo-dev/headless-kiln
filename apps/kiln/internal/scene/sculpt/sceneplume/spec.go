package sceneplume

import (
	"fmt"
	"math"
)

// Spec is what a sculpt's feathers key says of a wing, a fan, a plume or a plumage, each of which reads the keys it has a use for.
type Spec struct {
	// Fold closes a wing, from 0 spread to 1 folded on the body.
	Fold float64 `yaml:"fold"`
	// Count is how many feathers a fan or a plume has and in how many columns those of a plumage lie, and the three after it how many of each kind a wing has.
	Count       *int `yaml:"count"`
	Primaries   *int `yaml:"primaries"`
	Secondaries *int `yaml:"secondaries"`
	Tertials    *int `yaml:"tertials"`
	// Size is how long a plumage's feathers are, [at the head, at the tail], and Range and Around the stretch of the body they cover, as fractions of the way from head to tail and radians from the top.
	Size   *[2]float64 `yaml:"size"`
	Range  *[2]float64 `yaml:"range"`
	Around *[2]float64 `yaml:"around"`
	// Width is a feather's width as a share of its length, Spread how far a fan or a plume opens, in radians, and Pointed how much longer a wing's outer or a tail's middle feathers are, -1 to 1.
	Width   *float64 `yaml:"width"`
	Spread  *float64 `yaml:"spread"`
	Pointed *float64 `yaml:"pointed"`
	// Lift multiplies how far the feathers stand off each other, Ruffle is how much they differ from one another and Splits how many of them have a split vane, both 0 to 1, and Arm the radius of a wing's leading edge as a share of its length.
	Lift   *float64 `yaml:"lift"`
	Ruffle *float64 `yaml:"ruffle"`
	Splits *float64 `yaml:"splits"`
	Arm    *float64 `yaml:"arm"`
	// Style is soft for feathers, plate for sheet metal cut to their outline or scale for the keeled scales of a reptile.
	Style string `yaml:"style"`
	// Colors run from a wing's shoulder to its tips, a plumage's head to its tail, a fan's root to its feathers or a plume's root to its tip; Tip, Edge, Shaft and Bar colour those parts of each feather, with Bars bars across it.
	Colors []string `yaml:"colors"`
	Tip    string   `yaml:"tip"`
	Edge   string   `yaml:"edge"`
	Shaft  string   `yaml:"shaft"`
	Bar    string   `yaml:"bar"`
	Bars   int      `yaml:"bars"`
	// grow is how many times as large as written the feathers of a plumage and the coverts of a wing are laid, to make them fewer.
	grow float64
}

// Shapes are the sculpt shapes made of feathers, and Crystals.
var Shapes = []string{"wing", "fan", "plume", "plumage", Crystals}

// Error is a mistake at Key, a key of the feathers or of the primitive itself when Own, and the change that resolves it.
type Error struct {
	Key string
	Own bool
	Msg string
	Fix string
}

func (e *Error) Error() string { return e.Key + ": " + e.Msg }

func bad(key, fix, msg string, args ...any) error {
	return &Error{Key: key, Msg: fmt.Sprintf(msg, args...), Fix: fix}
}

// uses are the keys of Spec each shape reads, beside the ones all of them do.
var uses = map[string][]string{
	"wing":    {"fold", "primaries", "secondaries", "tertials", "pointed", "arm"},
	"fan":     {"count", "spread", "pointed", "width"},
	"plume":   {"count", "spread", "width"},
	"plumage": {"count", "size", "range", "around", "width"},
}

// check refuses a value out of its range and a key the shape has no use for.
func (s *Spec) check(shape string) error {
	set := map[string]bool{
		"fold": s.Fold != 0, "count": s.Count != nil, "primaries": s.Primaries != nil, "secondaries": s.Secondaries != nil, "tertials": s.Tertials != nil, "size": s.Size != nil, "range": s.Range != nil, "around": s.Around != nil,
		"width": s.Width != nil, "spread": s.Spread != nil, "pointed": s.Pointed != nil, "arm": s.Arm != nil,
	}
	for _, key := range []string{"fold", "count", "primaries", "secondaries", "tertials", "size", "range", "around", "width", "spread", "pointed", "arm"} {
		used := false
		for _, k := range uses[shape] {
			used = used || k == key
		}
		if set[key] && !used {
			return bad(key, "drop "+key, "a %s takes no %s", shape, key)
		}
	}
	switch s.Style {
	case "", "soft", "plate", "scale":
	default:
		return bad("style", "use soft, plate or scale", "unknown style %q (want soft, plate or scale)", s.Style)
	}
	for _, n := range []struct {
		key    string
		v      *int
		lo, hi int
	}{{"count", s.Count, 1, 64}, {"primaries", s.Primaries, 3, 16}, {"secondaries", s.Secondaries, 3, 32}, {"tertials", s.Tertials, 0, 8}, {"bars", &s.Bars, 0, 24}} {
		if n.v != nil && (*n.v < n.lo || *n.v > n.hi) {
			return bad(n.key, fmt.Sprintf("use a number from %d to %d", n.lo, n.hi), "must be from %d to %d, got %d", n.lo, n.hi, *n.v)
		}
	}
	for _, n := range []struct {
		key    string
		v      *float64
		lo, hi float64
	}{
		{"fold", &s.Fold, 0, 1}, {"width", s.Width, .02, 1.2}, {"spread", s.Spread, 0, 3}, {"pointed", s.Pointed, -1, 1}, {"lift", s.Lift, .2, 5}, {"ruffle", s.Ruffle, 0, 1}, {"splits", s.Splits, 0, 1}, {"arm", s.Arm, 0, .1},
	} {
		if n.v != nil && !(*n.v >= n.lo && *n.v <= n.hi) {
			return bad(n.key, fmt.Sprintf("use a number from %g to %g", n.lo, n.hi), "must be from %g to %g, got %v", n.lo, n.hi, *n.v)
		}
	}
	if v := s.Size; v != nil && !(v[0] > 0 && v[1] > 0 && v[0] < 100 && v[1] < 100) {
		return bad("size", "give [at the head, at the tail] in metres", "must both be positive, got [%v, %v]", v[0], v[1])
	}
	if v := s.Range; v != nil && !(v[0] >= 0 && v[0] < v[1] && v[1] <= 1) {
		return bad("range", "give [from, to], 0 at the head and 1 at the tail", "must run from a smaller to a larger number within 0 to 1, got [%v, %v]", v[0], v[1])
	}
	if v := s.Around; v != nil && !(v[0] < v[1] && v[1]-v[0] <= 2*math.Pi+1e-6 && math.Abs(v[0]) < 10) {
		return bad("around", "give [from, to] in radians, 0 on top and 1.57 on the left side", "must run from a smaller to a larger angle, at most once round, got [%v, %v]", v[0], v[1])
	}
	return nil
}

func or(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

func orInt(v *int, d int) int {
	if v == nil {
		return d
	}
	return *v
}

func (s *Spec) plate() bool { return s.Style == "plate" }

func (s *Spec) scale() bool { return s.Style == "scale" }

// ruffle and splits are what the feathers differ by: plates are all cut alike, and scales lie in rows and have no barbs to part.
func (s *Spec) ruffle() float64 {
	if s.plate() {
		return or(s.Ruffle, 0)
	}
	if s.scale() {
		return or(s.Ruffle, .2)
	}
	return or(s.Ruffle, .35)
}

func (s *Spec) splits() float64 {
	if s.plate() || s.scale() {
		return or(s.Splits, 0)
	}
	return or(s.Splits, .25)
}
