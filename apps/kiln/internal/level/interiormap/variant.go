// Package interiormap bakes fake-interior room atlases and tags building facade windows so a game shader can draw a furnished room behind every window without modelling one.
package interiormap

import (
	"fmt"
	"math"
	"strings"
)

// Variant modifiers, joined with '+' in a variant name such as "lit+curtains".
const (
	ModLit      = "lit"
	ModUnlit    = "unlit"
	ModCurtains = "curtains"
	ModBlinds   = "blinds"
	ModOccupied = "occupied"
	ModEmpty    = "empty"
	ModWarm     = "warm"
	ModCool     = "cool"
)

// DefaultVariants is the variant list kiln interiormap bakes when none is given: one atlas row each.
const DefaultVariants = "unlit,lit,lit+curtains,lit+occupied"

// Variant is one atlas row: how every room of the atlas is dressed and lit.
type Variant struct {
	Name     string `json:"name"`
	Lit      bool   `json:"lit"`
	Curtains bool   `json:"curtains,omitempty"`
	Blinds   bool   `json:"blinds,omitempty"`
	Occupied bool   `json:"occupied,omitempty"`
	// Kelvin is the colour temperature of the room's lights when Lit.
	Kelvin float64 `json:"kelvin,omitempty"`
}

// Light colour temperatures: the plain lit variant, warm and cool.
const (
	litKelvin  = 3500
	warmKelvin = 2400
	coolKelvin = 6500
)

// ParseVariants parses a comma-separated list of '+'-joined modifiers.
func ParseVariants(raw string) ([]Variant, error) {
	var out []Variant
	seen := map[string]bool{}
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		v := Variant{Name: item}
		mods := map[string]bool{}
		for mod := range strings.SplitSeq(item, "+") {
			mod = strings.TrimSpace(mod)
			switch mod {
			case ModLit, ModUnlit, ModCurtains, ModBlinds, ModOccupied, ModEmpty, ModWarm, ModCool:
			default:
				return nil, fmt.Errorf("variant %q: unknown modifier %q (want lit, unlit, curtains, blinds, occupied, empty, warm or cool)", item, mod)
			}
			if mods[mod] {
				return nil, fmt.Errorf("variant %q repeats %q", item, mod)
			}
			mods[mod] = true
		}
		switch {
		case mods[ModLit] && mods[ModUnlit]:
			return nil, fmt.Errorf("variant %q is both lit and unlit", item)
		case mods[ModOccupied] && mods[ModEmpty]:
			return nil, fmt.Errorf("variant %q is both occupied and empty", item)
		case mods[ModCurtains] && mods[ModBlinds]:
			return nil, fmt.Errorf("variant %q has both curtains and blinds", item)
		case mods[ModWarm] && mods[ModCool]:
			return nil, fmt.Errorf("variant %q is both warm and cool", item)
		case (mods[ModWarm] || mods[ModCool]) && !mods[ModLit]:
			return nil, fmt.Errorf("variant %q: warm and cool tint the lights, so they need lit", item)
		}
		v.Lit = mods[ModLit]
		v.Curtains = mods[ModCurtains]
		v.Blinds = mods[ModBlinds]
		v.Occupied = mods[ModOccupied]
		if v.Lit {
			v.Kelvin = litKelvin
			if mods[ModWarm] {
				v.Kelvin = warmKelvin
			}
			if mods[ModCool] {
				v.Kelvin = coolKelvin
			}
		}
		if seen[item] {
			return nil, fmt.Errorf("variant %q is listed twice", item)
		}
		seen[item] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no variants in %q", raw)
	}
	return out, nil
}

// rng is a splitmix64 stream: every choice a seed makes comes from it, so the same seed gives the same rooms and window assignment on every machine.
type rng struct{ s uint64 }

func newRNG(seed int64, stream uint64) *rng {
	r := &rng{s: uint64(seed)*0x9e3779b97f4a7c15 ^ stream*0xbf58476d1ce4e5b9}
	r.next()
	return r
}

func (r *rng) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// float is uniform in [0, 1).
func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }

// intn is uniform in [0, n).
func (r *rng) intn(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) rangef(lo, hi float64) float64 { return lo + (hi-lo)*r.float() }

// srgb converts an sRGB #rrggbb colour to linear RGB.
func srgb(hex string) [3]float32 {
	var c [3]float32
	for i := range 3 {
		var v uint8
		fmt.Sscanf(hex[1+2*i:3+2*i], "%02x", &v)
		f := float64(v) / 255
		if f <= 0.04045 {
			f /= 12.92
		} else {
			f = math.Pow((f+0.055)/1.055, 2.4)
		}
		c[i] = float32(f)
	}
	return c
}
