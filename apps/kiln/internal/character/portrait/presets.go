package portrait

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// DefaultPresets are the expressions kiln portrait draws when given none.
var DefaultPresets = []string{"neutral", "smile", "angry", "sad", "surprised", "blink"}

// preset is one expression preset in each naming family a model may carry: the VRM 1.0 expression of that name, else ARKit's blend shapes as kiln vrm mixes them for it, else the facial pack kiln morph -pack facial writes.
type preset struct {
	vrm    string
	facial map[string]float64
}

var presets = map[string]preset{
	"neutral":   {},
	"smile":     {vrm: "happy", facial: map[string]float64{"smile": 1}},
	"angry":     {vrm: "angry", facial: map[string]float64{"brow_down": 1, "frown": 0.6}},
	"sad":       {vrm: "sad", facial: map[string]float64{"brow_up": 0.7, "frown": 1}},
	"surprised": {vrm: "surprised", facial: map[string]float64{"brow_up": 1, "jaw_open": 0.4, "mouth_o": 0.7}},
	"blink":     {vrm: "blink", facial: map[string]float64{"blink_l": 1, "blink_r": 1}},
	"relaxed":   {vrm: "relaxed", facial: map[string]float64{"smile": 0.3, "blink_l": 0.3, "blink_r": 0.3}},
	"wink":      {vrm: "blinkLeft", facial: map[string]float64{"blink_l": 1}},
}

// Presets returns the preset names, the defaults first.
func Presets() []string {
	return append(slices.Clone(DefaultPresets), "relaxed", "wink")
}

// IsPreset reports whether name is a preset.
func IsPreset(name string) bool {
	_, ok := presets[name]
	return ok
}

// PresetWeights returns preset name's weights on a model whose morph targets are named targets: the VRM expression of its name when the model has one, else the ARKit mix kiln vrm uses for that expression, limited to the shapes the model has, else the kiln morph facial pack's. One family only, so a model carrying VRM and ARKit shapes that move the same face does not get the expression twice. Family is vrm, arkit, facial or "" when nothing matched.
func PresetWeights(name string, targets []string) (weights map[string]float64, family string) {
	p, ok := presets[name]
	if !ok || (p.vrm == "" && p.facial == nil) {
		return map[string]float64{}, ""
	}
	has := func(n string) bool { return slices.Contains(targets, n) }
	if has(p.vrm) {
		return map[string]float64{p.vrm: 1}, "vrm"
	}
	out := map[string]float64{}
	for _, f := range scenelod.VrmFallbacks[p.vrm] {
		if has(f.Shape) {
			out[f.Shape] = f.W
		}
	}
	if len(out) > 0 {
		return out, "arkit"
	}
	for k, w := range p.facial {
		if has(k) {
			out[k] = w
		}
	}
	if len(out) > 0 {
		return out, "facial"
	}
	return out, ""
}

// Bound is an expression resolved against a model: the weight of each morph target it sets, by name, and the family its preset matched.
type Bound struct {
	Weights map[string]float64
	Family  string
}

// Bind resolves e against a model whose morph targets are named targets: its preset's weights (the expression's own name when that is a preset), then its weights over them. A weight naming no target, or a preset other than neutral that finds no target, is an error.
func Bind(e Expression, targets []string) (Bound, error) {
	name := e.Preset
	if name == "" && IsPreset(e.Name) {
		name = e.Name
	}
	b := Bound{Weights: map[string]float64{}}
	if name != "" {
		w, fam := PresetWeights(name, targets)
		if fam == "" && name != "neutral" {
			return b, fmt.Errorf("expression %q: preset %q finds none of its VRM, ARKit or kiln morph facial targets on the model (it has %s); add them with kiln mesh -add-shapes arkit or kiln morph -pack facial, or give weights", e.Name, name, describeTargets(targets))
		}
		b.Weights, b.Family = w, fam
	}
	for _, k := range sortedKeys(e.Weights) {
		if !slices.Contains(targets, k) {
			return b, fmt.Errorf("expression %q: the model has no morph target %q (it has %s)", e.Name, k, describeTargets(targets))
		}
		b.Weights[k] = e.Weights[k]
	}
	return b, nil
}

func describeTargets(targets []string) string {
	if len(targets) == 0 {
		return "none"
	}
	const show = 12
	if len(targets) > show {
		return strings.Join(targets[:show], ", ") + fmt.Sprintf(" and %d more", len(targets)-show)
	}
	return strings.Join(targets, ", ")
}

// lookAngle is the eye turn in degrees that drives an eyeLook shape or VRM look expression to full weight.
const lookAngle = 30.0

// EyeLookWeights returns the morph weights that turn the eyes by t when the model has no eye joints: VRM's lookLeft, lookRight, lookUp and lookDown when it has them, else ARKit's eyeLook shapes, each at the turn's share of 30 degrees. Yaw toward the character's own left looks out of its left eye and in with its right.
func EyeLookWeights(t Turn, targets []string) map[string]float64 {
	out := map[string]float64{}
	has := func(n string) bool { return slices.Contains(targets, n) }
	share := func(v float64) float64 { return math.Min(1, math.Abs(v)/lookAngle) }
	set := func(w float64, vrm string, arkit ...string) {
		if w == 0 {
			return
		}
		if has(vrm) {
			out[vrm] = w
			return
		}
		for _, a := range arkit {
			if has(a) {
				out[a] = w
			}
		}
	}
	switch {
	case t.Yaw > 0:
		set(share(t.Yaw), "lookLeft", "eyeLookOutLeft", "eyeLookInRight")
	case t.Yaw < 0:
		set(share(t.Yaw), "lookRight", "eyeLookInLeft", "eyeLookOutRight")
	}
	switch {
	case t.Pitch > 0:
		set(share(t.Pitch), "lookUp", "eyeLookUpLeft", "eyeLookUpRight")
	case t.Pitch < 0:
		set(share(t.Pitch), "lookDown", "eyeLookDownLeft", "eyeLookDownRight")
	}
	return out
}
