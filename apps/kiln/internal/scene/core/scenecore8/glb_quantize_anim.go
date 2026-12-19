package scenecore8

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// QuantizeAnimationGLB stores the animation sampler outputs of glb that core glTF 2.0 lets be integers, as gltfpack does and as Blender's exporter has no option for: rotation keys as normalized int16 quaternions, renormalized first, and morph weight keys as normalized uint16, or int16 when a weight is negative. Translation and scale keys and every sampler input must stay float in glTF, so they are left as they are; so are cubic-spline rotations and weights outside [-1, 1]. No extension is needed. When nothing is rewritten glb is returned unchanged.
func QuantizeAnimationGLB(glb []byte) ([]byte, scenecore2.AnimQuantizeReport, error) {
	rep := scenecore2.AnimQuantizeReport{BytesBefore: len(glb), BytesAfter: len(glb)}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	if q == nil {
		return glb, rep, nil
	}
	q.CollectUses()

	// kind maps each sampler output accessor to, per sampler reading it, the path of the channels driven by that sampler: "" when none drives it or they disagree. cubic marks outputs a cubic-spline sampler reads.
	kind := map[int][]string{}
	cubic := map[int]bool{}
	for _, a := range scenecore4.QzObjects(q.Doc["animations"]) {
		samplers := scenecore4.QzObjects(a["samplers"])
		paths := make([]string, len(samplers))
		seen := make([]bool, len(samplers))
		for _, c := range scenecore4.QzObjects(a["channels"]) {
			si, ok := scenecore2.QzInt(c["sampler"])
			if !ok || si < 0 || si >= len(samplers) {
				continue
			}
			path := ""
			if t, _ := c["target"].(map[string]any); t != nil {
				path = fmt.Sprint(t["path"])
			}
			if seen[si] && paths[si] != path {
				path = ""
			}
			paths[si], seen[si] = path, true
		}
		for si, s := range samplers {
			ai, ok := scenecore2.QzInt(s["output"])
			if !ok {
				continue
			}
			kind[ai] = append(kind[ai], paths[si])
			if s["interpolation"] == "CUBICSPLINE" {
				cubic[ai] = true
			}
		}
	}
	outputs := make([]int, 0, len(kind))
	for ai := range kind {
		outputs = append(outputs, ai)
	}
	slices.Sort(outputs)

	for _, ai := range outputs {
		paths := kind[ai]
		path := paths[0]
		if path != "rotation" && path != "weights" {
			continue
		}
		vals, comps, ok := q.Floats(ai)
		// Every reference collectUses saw must be a sampler output of this one kind; a sampler without a channel, or an input sharing the accessor, keeps it float.
		single := ok && len(q.Uses[ai]) == len(paths) && !slices.ContainsFunc(paths, func(p string) bool { return p != path })
		switch path {
		case "rotation":
			if !single || comps != 4 || cubic[ai] {
				rep.FloatRotations++
				continue
			}
			data, maxDeg, ok := scenecore4.QzPackQuats(vals)
			if !ok {
				rep.FloatRotations++
				continue
			}
			q.ReplaceAnim(ai, data, scenecore2.QzShort)
			rep.Rotations++
			rep.MaxRotErrorDeg = max(rep.MaxRotErrorDeg, maxDeg)
		case "weights":
			if !single || comps != 1 {
				rep.FloatWeights++
				continue
			}
			lo, hi := slices.Min(vals), slices.Max(vals)
			var data []byte
			ct, scale := scenecore2.QzUnsignedShort, 65535.0
			switch {
			case lo >= 0 && hi <= 1:
				data = scenecore4.QzPackUnorm16(vals, 1, 1)
			case lo >= -1 && hi <= 1:
				data, ct, scale = scenecore4.QzPackSnorm16(vals, 1, 1), scenecore2.QzShort, 32767
			default:
				rep.FloatWeights++
				continue
			}
			for _, v := range vals {
				rep.MaxWeightError = max(rep.MaxWeightError, math.Abs(math.Round(v*scale)/scale-v))
			}
			q.ReplaceAnim(ai, data, ct)
			rep.Weights++
		}
	}
	if len(q.NewData) == 0 {
		return glb, rep, nil
	}
	out, err := q.Pack()
	if err != nil {
		return nil, rep, err
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}
