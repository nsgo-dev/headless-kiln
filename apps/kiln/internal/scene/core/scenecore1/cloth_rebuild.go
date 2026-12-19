package scenecore1

import (
	"math"
)

// ClothRegion is one flat colour of the rebuilt clothing.
type ClothRegion struct {
	Colour    string `json:"colour"`
	Triangles int    `json:"triangles"`
}

func Clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }
