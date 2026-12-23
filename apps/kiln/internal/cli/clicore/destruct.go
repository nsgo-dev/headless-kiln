package clicore

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
)

type DestructResult struct {
	JSONResult
	Input         string `json:"input"`
	OutDir        string `json:"outDir"`
	IntactFile    string `json:"intactFile"`
	FracturedFile string `json:"fracturedFile"`
	// Sidecars are the files written beside a mesh -format that keeps materials apart, such as an .obj's .mtl.
	Sidecars               []string                                 `json:"sidecars,omitempty"`
	ManifestFile           string                                   `json:"manifestFile"`
	IntactBytes            int                                      `json:"intactBytes"`
	FracturedBytes         int                                      `json:"fracturedBytes"`
	ManifestBytes          int                                      `json:"manifestBytes"`
	MaterialPreset         authormeshislands.DestructMaterialPreset `json:"materialPreset"`
	ChunkCount             int                                      `json:"chunkCount"`
	TotalVolume            float64                                  `json:"totalVolume"`
	TotalMassKg            float64                                  `json:"totalMassKg"`
	RecommendedSwapImpulse float64                                  `json:"recommendedSwapImpulse"`
	Watertight             bool                                     `json:"watertight"`
	Manifest               authormeshislands.DestructManifest       `json:"manifest"`
	ExportFiles            []string                                 `json:"exportFiles,omitempty"`
}

// parseExportEngines parses a comma-separated -engine list of engines, each one of allowed.
func ParseExportEngines(list string, allowed []string) ([]string, error) {
	var out []string
	for e := range strings.SplitSeq(list, ",") {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		if !slices.Contains(allowed, e) {
			return nil, Usagef("-engine %q: want one of %s", e, strings.Join(allowed, ", "))
		}
		out = append(out, e)
	}
	return out, nil
}

// parseDestructList parses a comma-separated list of numbers.
func ParseDestructList(flagName, s string) ([]float64, error) {
	var out []float64
	for part := range strings.SplitSeq(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, Usagef("%s wants comma-separated numbers, got %q", flagName, s)
		}
		out = append(out, v)
	}
	return out, nil
}
