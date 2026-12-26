package mediasprite

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SplatMap names a terrain data map that a layer rule can test: the erosion maps kiln terrain -maps writes, and latitude, which kiln gen kit planet supplies from each vertex's distance from the equator (0) to a pole (1).
type SplatMap string

const (
	SplatMapFlow       SplatMap = "flow"
	SplatMapWear       SplatMap = "wear"
	SplatMapDeposition SplatMap = "deposition"
	SplatMapTalus      SplatMap = "talus"
	SplatMapLatitude   SplatMap = "latitude"
)

var splatMaps = []SplatMap{SplatMapFlow, SplatMapWear, SplatMapDeposition, SplatMapTalus, SplatMapLatitude}

// SplatMaps returns the data map names in canonical order.
func SplatMaps() []string {
	out := make([]string, len(splatMaps))
	for i, m := range splatMaps {
		out[i] = string(m)
	}
	return out
}

// ParseSplatMap validates a data map name; "deposit" is short for deposition.
func ParseSplatMap(name string) (SplatMap, error) {
	m := SplatMap(strings.ToLower(strings.TrimSpace(name)))
	if m == "deposit" {
		m = SplatMapDeposition
	}
	if !slices.Contains(splatMaps, m) {
		return "", fmt.Errorf("unknown data map %q (want %s)", name, strings.Join(SplatMaps(), ", "))
	}
	return m, nil
}

// SplatMapCondition keeps a layer where a data map is above, or below, a threshold, softened by the rule's falloff like its altitude and slope bands.
type SplatMapCondition struct {
	Map       SplatMap `json:"map"`
	Above     bool     `json:"above"`
	Threshold float64  `json:"threshold"`
}

// isSplatMapCondition reports whether a rule field is a data map condition rather than a positional field.
func isSplatMapCondition(field string) bool {
	return strings.ContainsAny(field, "<>")
}

// parseSplatMapCondition parses "map>t" or "map<t" with 0 < t < 1, so every condition excludes something.
func parseSplatMapCondition(field string) (SplatMapCondition, error) {
	i := strings.IndexAny(field, "<>")
	m, err := ParseSplatMap(field[:i])
	if err != nil {
		return SplatMapCondition{}, err
	}
	t, err := strconv.ParseFloat(strings.TrimSpace(field[i+1:]), 64)
	if err != nil || math.IsNaN(t) || t <= 0 || t >= 1 {
		return SplatMapCondition{}, fmt.Errorf("condition %q: want map>t or map<t with 0 < t < 1", field)
	}
	return SplatMapCondition{Map: m, Above: field[i] == '>', Threshold: t}, nil
}

// ParseSplatMapCondition parses one data map condition as a layer rule's trailing fields take it, "map>t" or "map<t" with 0 < t < 1.
func ParseSplatMapCondition(s string) (SplatMapCondition, error) {
	if !isSplatMapCondition(s) {
		return SplatMapCondition{}, fmt.Errorf("condition %q: want map>t or map<t with 0 < t < 1", s)
	}
	return parseSplatMapCondition(s)
}

// Match is how strongly a data map value v in [0, 1] meets c, softened by falloff on each side of the threshold as a layer rule's bands are; a falloff of 0 gives a hard cut.
func (c SplatMapCondition) Match(v, falloff float64) float64 {
	return c.match(v, falloff)
}

func (c SplatMapCondition) match(v, falloff float64) float64 {
	if c.Above {
		return bandMatch(v, c.Threshold, 1, falloff)
	}
	return bandMatch(v, 0, c.Threshold, falloff)
}

// Score is how strongly r claims a sample at normalized altitude alt and slope in [0, 1] and concavity in [-1, 1], where values[k] is the value of the data map r.Conditions[k] tests there; GenerateSplatmap scores each texel the same way before adding its noise breakup.
func (r SplatLayerRule) Score(alt, slope, concavity float64, values []float64) float64 {
	falloff := r.Falloff
	if falloff <= 0 {
		falloff = 0.12
	}
	wt := r.Weight
	if wt <= 0 {
		wt = 1.0
	}
	concFactor := max(1.0+r.ConcavityBias*concavity, 0.05)
	score := wt * bandMatch(alt, r.MinAltitude, r.MaxAltitude, falloff) * bandMatch(slope, r.MinSlope, r.MaxSlope, falloff) * concFactor
	for k, c := range r.Conditions {
		score *= c.match(values[k], falloff)
	}
	return max(score, 0)
}

// SplatRulesMaps returns the data maps that rules test, in canonical order.
func SplatRulesMaps(rules []SplatLayerRule) []SplatMap {
	var out []SplatMap
	for _, m := range splatMaps {
		for _, r := range rules {
			if slices.ContainsFunc(r.Conditions, func(c SplatMapCondition) bool { return c.Map == m }) {
				out = append(out, m)
				break
			}
		}
	}
	return out
}

// splatConditionGrids reads the data maps rules test, which must match the heightmap's w x h, and returns each rule's grids in the order of its conditions.
func splatConditionGrids(rules []SplatLayerRule, maps map[SplatMap]image.Image, w, h int) ([][][]float64, error) {
	grids := map[SplatMap][]float64{}
	for _, m := range SplatRulesMaps(rules) {
		img := maps[m]
		if img == nil {
			return nil, fmt.Errorf("splat: a layer rule tests %s but no %s map was given", m, m)
		}
		g, gw, gh, err := extractHeightGrid(img)
		if err != nil {
			return nil, fmt.Errorf("splat: %s map: %w", m, err)
		}
		if gw != w || gh != h {
			return nil, fmt.Errorf("splat: %s map is %dx%d, the heightmap %dx%d", m, gw, gh, w, h)
		}
		grids[m] = g
	}
	out := make([][][]float64, len(rules))
	for i, r := range rules {
		for _, c := range r.Conditions {
			out[i] = append(out[i], grids[c.Map])
		}
	}
	return out, nil
}
