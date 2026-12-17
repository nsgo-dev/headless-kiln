package scene

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
)

// AnimQuantizeReport summarizes QuantizeAnimationGLB. The counts are sampler output accessors.
type AnimQuantizeReport struct {
	Rotations int `json:"rotations"`
	Weights   int `json:"weights"`
	// FloatRotations and FloatWeights count outputs left float: cubic-spline rotations, whose tangents are not unit, weights outside [-1, 1], and accessors something other than one kind of sampler output also reads.
	FloatRotations int `json:"floatRotations,omitempty"`
	FloatWeights   int `json:"floatWeights,omitempty"`
	// MaxRotErrorDeg is the largest angle between a stored rotation and the renormalized integer one replacing it.
	MaxRotErrorDeg float64 `json:"maxRotErrorDeg"`
	MaxWeightError float64 `json:"maxWeightError"`
	BytesBefore    int     `json:"bytesBefore"`
	BytesAfter     int     `json:"bytesAfter"`
}

// QuantizeAnimationGLB stores the animation sampler outputs of glb that core glTF 2.0 lets be integers, as gltfpack does and as Blender's exporter has no option for: rotation keys as normalized int16 quaternions, renormalized first, and morph weight keys as normalized uint16, or int16 when a weight is negative. Translation and scale keys and every sampler input must stay float in glTF, so they are left as they are; so are cubic-spline rotations and weights outside [-1, 1]. No extension is needed. When nothing is rewritten glb is returned unchanged.
func QuantizeAnimationGLB(glb []byte) ([]byte, AnimQuantizeReport, error) {
	rep := AnimQuantizeReport{BytesBefore: len(glb), BytesAfter: len(glb)}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	if q == nil {
		return glb, rep, nil
	}
	q.collectUses()

	// kind maps each sampler output accessor to, per sampler reading it, the path of the channels driven by that sampler: "" when none drives it or they disagree. cubic marks outputs a cubic-spline sampler reads.
	kind := map[int][]string{}
	cubic := map[int]bool{}
	for _, a := range qzObjects(q.doc["animations"]) {
		samplers := qzObjects(a["samplers"])
		paths := make([]string, len(samplers))
		seen := make([]bool, len(samplers))
		for _, c := range qzObjects(a["channels"]) {
			si, ok := qzInt(c["sampler"])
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
			ai, ok := qzInt(s["output"])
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
		vals, comps, ok := q.floats(ai)
		// Every reference collectUses saw must be a sampler output of this one kind; a sampler without a channel, or an input sharing the accessor, keeps it float.
		single := ok && len(q.uses[ai]) == len(paths) && !slices.ContainsFunc(paths, func(p string) bool { return p != path })
		switch path {
		case "rotation":
			if !single || comps != 4 || cubic[ai] {
				rep.FloatRotations++
				continue
			}
			data, maxDeg, ok := qzPackQuats(vals)
			if !ok {
				rep.FloatRotations++
				continue
			}
			q.replaceAnim(ai, data, qzShort)
			rep.Rotations++
			rep.MaxRotErrorDeg = max(rep.MaxRotErrorDeg, maxDeg)
		case "weights":
			if !single || comps != 1 {
				rep.FloatWeights++
				continue
			}
			lo, hi := slices.Min(vals), slices.Max(vals)
			var data []byte
			ct, scale := qzUnsignedShort, 65535.0
			switch {
			case lo >= 0 && hi <= 1:
				data = qzPackUnorm16(vals, 1, 1)
			case lo >= -1 && hi <= 1:
				data, ct, scale = qzPackSnorm16(vals, 1, 1), qzShort, 32767
			default:
				rep.FloatWeights++
				continue
			}
			for _, v := range vals {
				rep.MaxWeightError = max(rep.MaxWeightError, math.Abs(math.Round(v*scale)/scale-v))
			}
			q.replaceAnim(ai, data, ct)
			rep.Weights++
		}
	}
	if len(q.newData) == 0 {
		return glb, rep, nil
	}
	out, err := q.pack()
	if err != nil {
		return nil, rep, err
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// replaceAnim is replace for a sampler output, whose buffer view takes no vertex target.
func (q *quantizer) replaceAnim(ai int, data []byte, componentType int) {
	q.replace(ai, data, componentType, q.elementSize(ai, componentType))
	delete(q.views[len(q.views)-1], "target")
}

// qzPackQuats writes quaternions, renormalized, as normalized int16 and returns the largest angle in degrees between one and its stored value, or ok false for a zero quaternion.
func qzPackQuats(vals []float64) (data []byte, maxDeg float64, ok bool) {
	data = make([]byte, 0, len(vals)*2)
	for i := 0; i+4 <= len(vals); i += 4 {
		l := math.Sqrt(vals[i]*vals[i] + vals[i+1]*vals[i+1] + vals[i+2]*vals[i+2] + vals[i+3]*vals[i+3])
		if l == 0 {
			return nil, 0, false
		}
		var iq [4]int
		var dl float64
		for c := range 4 {
			iq[c] = qzRound(vals[i+c]/l*32767, -32767, 32767)
			d := float64(iq[c]) / 32767
			dl += d * d
			data = binary.LittleEndian.AppendUint16(data, uint16(int16(iq[c])))
		}
		dot := 0.0
		for c := range 4 {
			dot += vals[i+c] / l * float64(iq[c]) / 32767
		}
		dot = min(math.Abs(dot)/math.Sqrt(dl), 1)
		maxDeg = max(maxDeg, 2*math.Acos(dot)*180/math.Pi)
	}
	return data, maxDeg, true
}
