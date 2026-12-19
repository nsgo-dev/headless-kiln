package mediasprite

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SplatMap names a terrain data map that a layer rule can test, as kiln terrain -maps writes them.
type SplatMap string

const (
	SplatMapFlow       SplatMap = "flow"
	SplatMapWear       SplatMap = "wear"
	SplatMapDeposition SplatMap = "deposition"
	SplatMapTalus      SplatMap = "talus"
)

var splatMaps = []SplatMap{SplatMapFlow, SplatMapWear, SplatMapDeposition, SplatMapTalus}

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

func (c SplatMapCondition) match(v, falloff float64) float64 {
	if c.Above {
		return bandMatch(v, c.Threshold, 1, falloff)
	}
	return bandMatch(v, 0, c.Threshold, falloff)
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
