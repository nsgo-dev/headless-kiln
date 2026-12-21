package basebody

import (
	"fmt"
	"maps"
	"slices"
)

// The body templates basebody generates.
const (
	TemplateAnimeFemale = "anime-female"
	TemplateAnimeChibi  = "anime-chibi"
)

// Templates lists every body template basebody knows, the default first.
var Templates = []string{TemplateAnimeFemale, TemplateAnimeChibi}

// ValidTemplate reports whether name is a known body template.
func ValidTemplate(name string) bool {
	return slices.Contains(Templates, name)
}

func normalizeTemplate(name string) (string, error) {
	if name == "" {
		return TemplateAnimeFemale, nil
	}
	if !ValidTemplate(name) {
		return "", fmt.Errorf("basebody: unknown body template %q (want %s)", name, TemplateAnimeFemale+" or "+TemplateAnimeChibi)
	}
	return name, nil
}

// ChibiLandmarks are the anime-chibi template's own skeleton: a stylized 2.38-head chibi figure 1.00 m tall (head span 42% of total height, cranium 38%) in a neutral A-pose facing +Z with its left toward +X, its arms clear of the torso and skirt.
var ChibiLandmarks = map[string]V3{
	"hips": {0, 0.365, 0}, "spine": {0, 0.430, -0.003}, "chest": {0, 0.495, -0.005}, "neck": {0, 0.585, -0.006}, "head": {0, 0.625, -0.004}, "headTop": {0, 1.005, 0},
	"clavicle.L": {0.024, 0.555, 0}, "shoulder.L": {0.105, 0.545, -0.006}, "elbow.L": {0.175, 0.450, -0.012}, "wrist.L": {0.235, 0.365, -0.002}, "handTip.L": {0.278, 0.305, 0.008},
	"clavicle.R": {-0.024, 0.555, 0}, "shoulder.R": {-0.105, 0.545, -0.006}, "elbow.R": {-0.175, 0.450, -0.012}, "wrist.R": {-0.235, 0.365, -0.002}, "handTip.R": {-0.278, 0.305, 0.008},
	"hip.L": {0.064, 0.335, 0}, "knee.L": {0.068, 0.195, 0.008}, "ankle.L": {0.072, 0.060, -0.008}, "toe.L": {0.075, 0.005, 0.088},
	"hip.R": {-0.064, 0.335, 0}, "knee.R": {-0.068, 0.195, 0.008}, "ankle.R": {-0.072, 0.060, -0.008}, "toe.R": {-0.075, 0.005, 0.088},
}

// TemplateLandmarks returns a copy of the rest landmarks for template (empty means TemplateAnimeFemale).
func TemplateLandmarks(template string) (map[string]V3, error) {
	t, err := normalizeTemplate(template)
	if err != nil {
		return nil, err
	}
	switch t {
	case TemplateAnimeChibi:
		return maps.Clone(ChibiLandmarks), nil
	default:
		return maps.Clone(StandardLandmarks), nil
	}
}

type torsoStationSpec struct {
	a, b float64
}

// bodyStyle holds the per-template cross-section and hand proportions; every template shares the same tube and station counts so topology, UVs and downstream garment/hand tools remain invariant.
type bodyStyle struct {
	palmLength  float64
	palmWidth   float64
	palmDepth   float64
	fingerCurl  float64
	fingerFlat  float64
	thumbRadius float64
	fingers     [4]fingerShape

	torsoBottom float64
	torsoN      float64
	torso       [11]torsoStationSpec

	neckRadius  float64
	neckDepth   float64
	neckHeadExt float64

	arm         [14]limbStation
	wristRadius float64

	legTop float64
	leg    [20]limbStation

	footWidth float64
	footHeel  float64
	footTip   float64
	footN     float64

	headTopShare float64
	headA        float64
	headB        float64
	headZOff     float64
	headN        float64
}

var animeFemaleStyle = bodyStyle{
	palmLength:  palmLength,
	palmWidth:   palmWidth,
	palmDepth:   palmDepth,
	fingerCurl:  fingerCurl,
	fingerFlat:  fingerFlat,
	thumbRadius: 0.062,
	fingers:     fingerShapes,

	torsoBottom: 0.05,
	torsoN:      2.5,
	torso: [11]torsoStationSpec{
		{1.0, 0.78}, {1.42, 0.92}, {1.6, 0.98}, {1.45, 0.88}, {1.2, 0.78},
		{0.6, 0.48}, {0.68, 0.56}, {0.72, 0.55}, {0.74, 0.5}, {0.6, 0.42}, {0.32, 0.3},
	},

	neckRadius:  0.024,
	neckDepth:   0.92,
	neckHeadExt: 0.45,

	arm: [14]limbStation{
		{0, 0.35, 0.02, 0.9, "Shoulder"}, {0, 0.75, 0.024, 0.95, "Shoulder"},
		{1, 0, 0.025, 1, "UpperArm"}, {1, 0.12, 0.024, 1, "UpperArm"}, {1, 0.3, 0.022, 1, "UpperArm"}, {1, 0.5, 0.021, 1, "UpperArm"}, {1, 0.7, 0.019, 1, "UpperArm"}, {1, 0.88, 0.0165, 1, "UpperArm"},
		{2, 0, 0.016, 1, "LowerArm"}, {2, 0.12, 0.0165, 1, "LowerArm"}, {2, 0.3, 0.017, 0.95, "LowerArm"}, {2, 0.5, 0.016, 0.9, "LowerArm"}, {2, 0.7, 0.0145, 0.85, "LowerArm"}, {2, 0.88, 0.0128, 0.8, "LowerArm"},
	},
	wristRadius: 0.0122,

	legTop: 0.045,
	leg: [20]limbStation{
		{0, 0, 0.038, 0.9, "UpperLeg"},
		{1, 0, 0.041, 0.95, "UpperLeg"}, {1, 0.1, 0.040, 0.97, "UpperLeg"}, {1, 0.25, 0.037, 0.97, "UpperLeg"}, {1, 0.4, 0.034, 0.97, "UpperLeg"}, {1, 0.55, 0.031, 0.97, "UpperLeg"}, {1, 0.7, 0.028, 0.97, "UpperLeg"}, {1, 0.82, 0.0255, 0.98, "UpperLeg"}, {1, 0.92, 0.0245, 1, "UpperLeg"},
		{2, 0, 0.0245, 1, "LowerLeg"}, {2, 0.08, 0.025, 1, "LowerLeg"}, {2, 0.2, 0.0265, 1.02, "LowerLeg"}, {2, 0.35, 0.026, 1.02, "LowerLeg"}, {2, 0.5, 0.0235, 1, "LowerLeg"}, {2, 0.65, 0.0205, 0.98, "LowerLeg"}, {2, 0.8, 0.0175, 0.95, "LowerLeg"}, {2, 0.92, 0.0158, 0.95, "LowerLeg"},
		{3, 0, 0.0152, 1, "Foot"}, {3, 0.5, 0.0148, 1, "Foot"}, {3, 1, 0.011, 0.9, "Foot"},
	},

	footWidth: 0.03,
	footHeel:  0.32,
	footTip:   0.55,
	footN:     2.4,

	headTopShare: 0.24 / 1.55,
	headA:        0.085 / 1.55,
	headB:        0.10 / 1.55,
	headZOff:     0.01 / 1.55,
	headN:        2.0,
}

var animeChibiStyle = bodyStyle{
	palmLength:  0.48,
	palmWidth:   0.48,
	palmDepth:   0.19,
	fingerCurl:  0.14,
	fingerFlat:  0.76,
	thumbRadius: 0.082,
	fingers: [4]fingerShape{
		{0.155, 0.04, 0.45, 0.078, 0},
		{0.052, 0.02, 0.49, 0.080, 0},
		{-0.052, -0.04, 0.46, 0.075, 0.05},
		{-0.150, -0.09, 0.38, 0.068, 0.10},
	},

	torsoBottom: 0.045,
	torsoN:      2.2,
	torso: [11]torsoStationSpec{
		{0.95, 0.80}, {1.32, 0.96}, {1.48, 1.05}, {1.38, 0.98}, {1.28, 0.94},
		{0.74, 0.60}, {0.78, 0.64}, {0.78, 0.62}, {0.76, 0.58}, {0.64, 0.50}, {0.40, 0.38},
	},

	neckRadius:  0.040,
	neckDepth:   0.95,
	neckHeadExt: 0.55,

	arm: [14]limbStation{
		{0, 0.35, 0.025, 0.92, "Shoulder"}, {0, 0.75, 0.029, 0.96, "Shoulder"},
		{1, 0, 0.031, 1, "UpperArm"}, {1, 0.12, 0.0305, 1, "UpperArm"}, {1, 0.3, 0.0295, 1, "UpperArm"}, {1, 0.5, 0.0285, 1, "UpperArm"}, {1, 0.7, 0.0275, 1, "UpperArm"}, {1, 0.88, 0.026, 1, "UpperArm"},
		{2, 0, 0.0255, 1, "LowerArm"}, {2, 0.12, 0.0255, 0.98, "LowerArm"}, {2, 0.3, 0.025, 0.96, "LowerArm"}, {2, 0.5, 0.024, 0.94, "LowerArm"}, {2, 0.7, 0.0225, 0.92, "LowerArm"}, {2, 0.88, 0.0205, 0.88, "LowerArm"},
	},
	wristRadius: 0.0195,

	legTop: 0.040,
	leg: [20]limbStation{
		{0, 0, 0.045, 0.94, "UpperLeg"},
		{1, 0, 0.048, 0.96, "UpperLeg"}, {1, 0.1, 0.0475, 0.98, "UpperLeg"}, {1, 0.25, 0.046, 0.98, "UpperLeg"}, {1, 0.4, 0.0445, 0.98, "UpperLeg"}, {1, 0.55, 0.0425, 0.98, "UpperLeg"}, {1, 0.7, 0.0405, 0.98, "UpperLeg"}, {1, 0.82, 0.0385, 0.99, "UpperLeg"}, {1, 0.92, 0.0375, 1, "UpperLeg"},
		{2, 0, 0.037, 1, "LowerLeg"}, {2, 0.08, 0.0365, 1, "LowerLeg"}, {2, 0.2, 0.0365, 1.01, "LowerLeg"}, {2, 0.35, 0.0355, 1.01, "LowerLeg"}, {2, 0.5, 0.034, 1, "LowerLeg"}, {2, 0.65, 0.0315, 0.98, "LowerLeg"}, {2, 0.8, 0.0285, 0.96, "LowerLeg"}, {2, 0.92, 0.0265, 0.96, "LowerLeg"},
		{3, 0, 0.0255, 1, "Foot"}, {3, 0.5, 0.0245, 0.98, "Foot"}, {3, 1, 0.019, 0.92, "Foot"},
	},

	footWidth: 0.038,
	footHeel:  0.30,
	footTip:   0.42,
	footN:     2.2,

	headTopShare: 0.380,
	headA:        0.185,
	headB:        0.190,
	headZOff:     0.014,
	headN:        2.15,
}

func styleFor(template string) *bodyStyle {
	if template == TemplateAnimeChibi {
		return &animeChibiStyle
	}
	return &animeFemaleStyle
}
