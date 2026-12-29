package animcore

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// DefaultAnimWarnChannelKeys is the keyframe count of one channel above which InspectAnimStatGLB warns.
	DefaultAnimWarnChannelKeys = 1000
	// DefaultAnimConstantTol is the value tolerance within which InspectAnimStatGLB calls a channel constant.
	DefaultAnimConstantTol = 1e-5

	aaudUnitQuatTol = 1e-2
)

// AnimStatIssue is an error, a warning or a note about the clips of a model.
type AnimStatIssue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Clip     string `json:"clip,omitempty"`
	// Channel is the index of the channel in the clip, -1 for an issue of the whole clip or model.
	Channel  int    `json:"channel"`
	NodeName string `json:"nodeName,omitempty"`
	Message  string `json:"message"`
	// Gate reports that the issue is a failed budget or requirement of AnimStatOptions, which Violations lists too.
	Gate bool `json:"gate,omitempty"`
}

// aaudCheckChannel checks channel ci of a clip for broken key times and values, wasted keys and rotations off unit length. usable reports that its curve can be sampled, constant that every key holds the same value.
func aaudCheckChannel(doc *gltf.Document, clip string, ci int, ch gltf.AnimationChannel, warnKeys int, constTol float64) (issues []AnimStatIssue, usable, constant bool) {
	node := aaudNodeName(doc, ch.TargetNode)
	add := func(severity, code, format string, args ...any) {
		issues = append(issues, AnimStatIssue{Severity: severity, Code: code, Clip: clip, Channel: ci, NodeName: node,
			Message: fmt.Sprintf("channel %d (%s.%s) ", ci, node, ch.Path) + fmt.Sprintf(format, args...)})
	}
	nKeys := len(ch.Times)
	finite := true
	negative, firstBack := 0.0, -1
	for k, t := range ch.Times {
		ft := float64(t)
		if !aaudFinite(ft) {
			finite = false
			continue
		}
		negative = min(negative, ft)
		if k > 0 && firstBack < 0 && aaudFinite(float64(ch.Times[k-1])) && t <= ch.Times[k-1] {
			firstBack = k
		}
	}
	for _, v := range ch.Values {
		if !aaudFinite(float64(v)) {
			finite = false
			break
		}
	}

	if !finite {
		add("error", "nan_or_inf_value", "contains NaN or Inf values")
	}
	if negative < 0 {
		add("error", "negative_timestamp", "has negative timestamp %.6fs", negative)
	}
	if firstBack >= 0 {
		add("error", "non_monotonic_timestamps", "has non-monotonic timestamps at keyframe %d", firstBack)
	}
	if ch.Path == gltf.PathRotation && ch.Stride == 4 {
		if bad, maxDev := aaudCheckUnitQuats(ch); bad > 0 {
			add("error", "non_unit_quaternion", "has %d non-unit quaternion(s) (max |len-1|=%.4f); repair them with kiln animquatfix", bad, maxDev)
		}
	}
	if finite && aaudIsConstantChannel(ch, constTol) {
		constant = true
		add("warning", "constant_channel", "has %d redundant identical keyframes; kiln animfilter -collapse-constant collapses them", nKeys)
	}
	if nKeys > warnKeys {
		add("warning", "high_keyframe_count", "has %d keyframes (budget <= %d)", nKeys, warnKeys)
	}
	values := nKeys * ch.Stride
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		values *= 3
	}
	return issues, finite && firstBack < 0 && values > 0 && len(ch.Values) >= values, constant
}

func aaudFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// aaudKeyValues returns the value of key k of ch, without the tangents of a CUBICSPLINE key, or nil when the file holds too few values.
func aaudKeyValues(ch gltf.AnimationChannel, k int) []float32 {
	off := k * ch.Stride
	if ch.Interpolation == gltf.InterpolationCubicSpline && len(ch.Values) == 3*ch.Stride*len(ch.Times) {
		off = (3*k + 1) * ch.Stride
	}
	if off+ch.Stride > len(ch.Values) {
		return nil
	}
	return ch.Values[off : off+ch.Stride]
}

// aaudCheckUnitQuats counts the keys of a rotation channel whose length is off 1 by more than aaudUnitQuatTol, and the most any is off.
func aaudCheckUnitQuats(ch gltf.AnimationChannel) (bad int, maxDev float64) {
	for k := range ch.Times {
		q := aaudKeyValues(ch, k)
		if q == nil {
			continue
		}
		x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
		dev := math.Abs(math.Sqrt(x*x+y*y+z*z+w*w) - 1)
		if aaudFinite(dev) && dev > aaudUnitQuatTol {
			bad++
			maxDev = max(maxDev, dev)
		}
	}
	return bad, maxDev
}

// aaudIsConstantChannel reports whether ch has more than the two keys a constant needs, all within tol of the first; a rotation and its negation are the same.
func aaudIsConstantChannel(ch gltf.AnimationChannel, tol float64) bool {
	n := len(ch.Times)
	if n <= 2 || ch.Stride <= 0 {
		return false
	}
	ref := aaudKeyValues(ch, 0)
	if ref == nil {
		return false
	}
	isRot := ch.Path == gltf.PathRotation && ch.Stride == 4
	for k := 1; k < n; k++ {
		cur := aaudKeyValues(ch, k)
		if cur == nil {
			return false
		}
		sign := 1.0
		if isRot {
			dot := float64(ref[0])*float64(cur[0]) + float64(ref[1])*float64(cur[1]) +
				float64(ref[2])*float64(cur[2]) + float64(ref[3])*float64(cur[3])
			if dot < 0 {
				sign = -1.0
			}
		}
		for c := range ch.Stride {
			if math.Abs(sign*float64(cur[c])-float64(ref[c])) > tol {
				return false
			}
		}
	}
	return true
}

func aaudNodeName(doc *gltf.Document, idx int) string {
	if idx < 0 || idx >= len(doc.Nodes) {
		return fmt.Sprintf("node#%d", idx)
	}
	if strings.TrimSpace(doc.Nodes[idx].Name) != "" {
		return doc.Nodes[idx].Name
	}
	return fmt.Sprintf("node#%d", idx)
}

func aaudNodeDepth(doc *gltf.Document, idx int) int {
	depth := 0
	seen := 0
	cur := idx
	for cur >= 0 && cur < len(doc.Nodes) && seen <= len(doc.Nodes) {
		p := doc.Nodes[cur].Parent
		if p < 0 || p >= len(doc.Nodes) || p == cur {
			break
		}
		depth++
		seen++
		cur = p
	}
	return depth
}

// aaudDetectRootNode returns the node whose motion moves the whole clip: the skin root joint that clip translates, itself or through a node above it, as the Root bone kiln rootmotion -mode extract adds, else the shallowest node it translates, or -1 when it translates none.
func aaudDetectRootNode(doc *gltf.Document, clip gltf.Animation) int {
	transNodes := make(map[int]bool)
	for _, ch := range clip.Channels {
		if ch.Path == gltf.PathTranslation && ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
			transNodes[ch.TargetNode] = true
		}
	}
	if len(transNodes) == 0 {
		return -1
	}

	pickShallowest := func(candidates []int) int {
		if len(candidates) == 0 {
			return -1
		}
		best := candidates[0]
		bestDepth := aaudNodeDepth(doc, best)
		for _, c := range candidates[1:] {
			d := aaudNodeDepth(doc, c)
			if d < bestDepth || (d == bestDepth && c < best) {
				best = c
				bestDepth = d
			}
		}
		return best
	}

	if len(doc.Skins) > 0 {
		jointSet := make(map[int]bool)
		for _, skin := range doc.Skins {
			for _, j := range skin.Joints {
				if j >= 0 && j < len(doc.Nodes) {
					jointSet[j] = true
				}
			}
		}
		var skinRootCands, anyJointCands []int
		for j := range jointSet {
			parent := doc.Nodes[j].Parent
			if parent < 0 || !jointSet[parent] {
				for n, seen := j, 0; n >= 0 && n < len(doc.Nodes) && seen <= len(doc.Nodes); n, seen = doc.Nodes[n].Parent, seen+1 {
					if transNodes[n] {
						skinRootCands = append(skinRootCands, j)
						break
					}
				}
			}
			if transNodes[j] {
				anyJointCands = append(anyJointCands, j)
			}
		}
		if idx := pickShallowest(skinRootCands); idx >= 0 {
			return idx
		}
		if idx := pickShallowest(anyJointCands); idx >= 0 {
			return idx
		}
	}

	allCands := make([]int, 0, len(transNodes))
	for n := range transNodes {
		allCands = append(allCands, n)
	}
	return pickShallowest(allCands)
}

// aaudWorldPos is the world position of node at t seconds into clip, through the usable channels of the node and of every node above it.
func aaudWorldPos(doc *gltf.Document, clip gltf.Animation, usable []bool, node int, t float32) [3]float64 {
	pose := map[int]*math3d.Transform{}
	at := func(n int) *math3d.Transform {
		if pose[n] == nil {
			nd := &doc.Nodes[n]
			tr := math3d.Transform{Pos: nd.Translation, Rot: nd.Rotation, Scale: nd.Scale}
			// The raw reader leaves nodes without their transforms.
			if tr.Rot.LenSq() == 0 {
				tr.Rot = math3d.QuatIdentity()
			}
			if tr.Scale == (math3d.Vec3{}) {
				tr.Scale = math3d.Vec3{X: 1, Y: 1, Z: 1}
			}
			pose[n] = &tr
		}
		return pose[n]
	}
	above := map[int]bool{}
	for n := node; n >= 0 && n < len(doc.Nodes) && !above[n]; n = doc.Nodes[n].Parent {
		above[n] = true
	}
	for ci, ch := range clip.Channels {
		if !usable[ci] || !above[ch.TargetNode] {
			continue
		}
		v := SampleOrigChannelFlat(ch, t)
		switch {
		case ch.Path == gltf.PathTranslation && len(v) >= 3:
			at(ch.TargetNode).Pos = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
		case ch.Path == gltf.PathRotation && len(v) >= 4:
			at(ch.TargetNode).Rot = math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}.Norm()
		case ch.Path == gltf.PathScale && len(v) >= 3:
			at(ch.TargetNode).Scale = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
		}
	}
	var p math3d.Vec3
	seen := map[int]bool{}
	for n := node; n >= 0 && n < len(doc.Nodes) && !seen[n]; n = doc.Nodes[n].Parent {
		seen[n] = true
		p = at(n).TransformPoint(p)
	}
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
}

type aaudRawGLTF struct {
	Nodes []struct {
		Name     string `json:"name"`
		Children []int  `json:"children"`
	} `json:"nodes"`
	Skins []struct {
		Joints []int `json:"joints"`
	} `json:"skins"`
	BufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
	Accessors []struct {
		BufferView    *int   `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Normalized    bool   `json:"normalized"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	} `json:"accessors"`
	Animations []struct {
		Name     string `json:"name"`
		Samplers []struct {
			Input         *int   `json:"input"`
			Output        *int   `json:"output"`
			Interpolation string `json:"interpolation"`
		} `json:"samplers"`
		Channels []struct {
			Sampler *int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		} `json:"channels"`
	} `json:"animations"`
}

// aaudParseRawGLB reads the nodes, skins and clips of a GLB without checking them, so that a file gltf.Load refuses, such as one with negative or non-monotonic key times, can still be reported on.
func aaudParseRawGLB(raw []byte) (*gltf.Document, error) {
	if len(raw) < 20 {
		return nil, errors.New("truncated glb header")
	}
	magic := binary.LittleEndian.Uint32(raw[0:4])
	version := binary.LittleEndian.Uint32(raw[4:8])
	totalLen := binary.LittleEndian.Uint32(raw[8:12])
	if magic != 0x46546C67 || version != 2 || int(totalLen) > len(raw) || totalLen < 20 {
		return nil, errors.New("invalid glb header")
	}

	var jsonChunk, binChunk []byte
	pos := 12
	for pos+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		chunkType := binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
		pos += 8
		if chunkLen < 0 || pos+chunkLen > int(totalLen) {
			return nil, errors.New("truncated glb chunk")
		}
		data := raw[pos : pos+chunkLen]
		pos += chunkLen
		switch chunkType {
		case 0x4E4F534A:
			if jsonChunk == nil {
				jsonChunk = data
			}
		case 0x004E4942:
			if binChunk == nil {
				binChunk = data
			}
		}
	}
	if len(jsonChunk) == 0 {
		return nil, errors.New("missing glb json chunk")
	}

	var parsed aaudRawGLTF
	if err := json.Unmarshal(jsonChunk, &parsed); err != nil {
		return nil, err
	}

	nodes := make([]gltf.Node, len(parsed.Nodes))
	for i, n := range parsed.Nodes {
		nodes[i] = gltf.Node{Name: n.Name, Parent: -1}
	}
	for i, n := range parsed.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(nodes) {
				nodes[c].Parent = i
			}
		}
	}

	skins := make([]gltf.Skin, len(parsed.Skins))
	for i, s := range parsed.Skins {
		skins[i] = gltf.Skin{Joints: s.Joints}
	}

	readFloats := func(accIdx int) ([]float32, error) {
		if accIdx < 0 || accIdx >= len(parsed.Accessors) {
			return nil, fmt.Errorf("accessor %d out of range", accIdx)
		}
		acc := parsed.Accessors[accIdx]
		if acc.BufferView == nil || *acc.BufferView < 0 || *acc.BufferView >= len(parsed.BufferViews) {
			return nil, fmt.Errorf("accessor %d missing bufferView", accIdx)
		}
		bv := parsed.BufferViews[*acc.BufferView]
		comps := aaudTypeComps(acc.Type)
		if comps == 0 || acc.Count < 0 || acc.Count > len(binChunk) {
			return nil, fmt.Errorf("accessor %d unsupported type %q or count", accIdx, acc.Type)
		}
		compSize := aaudCompByteSize(acc.ComponentType)
		if compSize == 0 {
			return nil, fmt.Errorf("accessor %d unsupported componentType %d", accIdx, acc.ComponentType)
		}
		elemStride := bv.ByteStride
		if elemStride == 0 {
			elemStride = comps * compSize
		}
		base := bv.ByteOffset + acc.ByteOffset
		out := make([]float32, 0, acc.Count*comps)
		for i := range acc.Count {
			elemOff := base + i*elemStride
			if elemOff < 0 || elemOff+comps*compSize > len(binChunk) {
				return nil, fmt.Errorf("accessor %d out of binary buffer bounds", accIdx)
			}
			for c := range comps {
				off := elemOff + c*compSize
				out = append(out, aaudDecodeComp(binChunk[off:off+compSize], acc.ComponentType, acc.Normalized))
			}
		}
		return out, nil
	}

	anims := make([]gltf.Animation, len(parsed.Animations))
	for ai, ra := range parsed.Animations {
		chans := make([]gltf.AnimationChannel, 0, len(ra.Channels))
		for _, rc := range ra.Channels {
			if rc.Sampler == nil || *rc.Sampler < 0 || *rc.Sampler >= len(ra.Samplers) {
				continue
			}
			rs := ra.Samplers[*rc.Sampler]
			if rs.Input == nil || rs.Output == nil {
				continue
			}
			times, err := readFloats(*rs.Input)
			if err != nil {
				return nil, err
			}
			vals, err := readFloats(*rs.Output)
			if err != nil {
				return nil, err
			}
			interp := rs.Interpolation
			if interp == "" {
				interp = string(gltf.InterpolationLinear)
			}
			targetNode := -1
			if rc.Target.Node != nil {
				targetNode = *rc.Target.Node
			}
			keyMult := 1
			if interp == string(gltf.InterpolationCubicSpline) {
				keyMult = 3
			}
			var stride int
			switch rc.Target.Path {
			case string(gltf.PathTranslation), string(gltf.PathScale):
				stride = 3
			case string(gltf.PathRotation):
				stride = 4
			case string(gltf.PathWeights):
				if denom := len(times) * keyMult; denom > 0 && len(vals)%denom == 0 {
					stride = len(vals) / denom
				}
			}
			chans = append(chans, gltf.AnimationChannel{
				TargetNode:    targetNode,
				Path:          gltf.TargetPath(rc.Target.Path),
				Interpolation: gltf.Interpolation(interp),
				Times:         times,
				Values:        vals,
				Stride:        stride,
			})
		}
		anims[ai] = gltf.Animation{Name: ra.Name, Channels: chans}
	}

	return &gltf.Document{Nodes: nodes, Skins: skins, Animations: anims}, nil
}

func aaudTypeComps(typ string) int {
	switch typ {
	case "SCALAR":
		return 1
	case "VEC2":
		return 2
	case "VEC3":
		return 3
	case "VEC4":
		return 4
	default:
		return 0
	}
}

func aaudCompByteSize(ct int) int {
	switch ct {
	case 5120, 5121:
		return 1
	case 5122, 5123:
		return 2
	case 5126:
		return 4
	default:
		return 0
	}
}

func aaudDecodeComp(b []byte, ct int, normalized bool) float32 {
	switch ct {
	case 5126:
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	case 5120:
		v := float32(int8(b[0]))
		if normalized {
			return max(v/127.0, -1.0)
		}
		return v
	case 5121:
		v := float32(b[0])
		if normalized {
			return v / 255.0
		}
		return v
	case 5122:
		v := float32(int16(binary.LittleEndian.Uint16(b)))
		if normalized {
			return max(v/32767.0, -1.0)
		}
		return v
	case 5123:
		v := float32(binary.LittleEndian.Uint16(b))
		if normalized {
			return v / 65535.0
		}
		return v
	default:
		return 0
	}
}
