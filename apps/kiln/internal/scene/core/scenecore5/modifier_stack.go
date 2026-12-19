package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// MaskSpec defines a Blender-style procedural vertex group / spatial mask producing weights in [0, 1] per vertex.
type MaskSpec struct {
	Type        scenecore2.MaskType `yaml:"type" json:"type"`
	Center      [3]float64          `yaml:"center,omitempty" json:"center,omitempty"`
	Radius      float64             `yaml:"radius,omitempty" json:"radius,omitempty"`
	Falloff     float64             `yaml:"falloff,omitempty" json:"falloff,omitempty"`
	Min         [3]float64          `yaml:"min,omitempty" json:"min,omitempty"`
	Max         [3]float64          `yaml:"max,omitempty" json:"max,omitempty"`
	MinY        float64             `yaml:"minY,omitempty" json:"minY,omitempty"`
	MaxY        float64             `yaml:"maxY,omitempty" json:"maxY,omitempty"`
	MinDot      float64             `yaml:"minDot,omitempty" json:"minDot,omitempty"`
	MaxDot      float64             `yaml:"maxDot,omitempty" json:"maxDot,omitempty"`
	Axis        string              `yaml:"axis,omitempty" json:"axis,omitempty"`
	InnerRadius float64             `yaml:"innerRadius,omitempty" json:"innerRadius,omitempty"`
	OuterRadius float64             `yaml:"outerRadius,omitempty" json:"outerRadius,omitempty"`
	Invert      bool                `yaml:"invert,omitempty" json:"invert,omitempty"`
}
