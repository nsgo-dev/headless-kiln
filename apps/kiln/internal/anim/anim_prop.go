package anim

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// AnimPropType identifies a procedural looping prop animation preset.
type AnimPropType string

const (
	AnimPropSpin     AnimPropType = "spin"
	AnimPropBob      AnimPropType = "bob"
	AnimPropSpinBob  AnimPropType = "spin-bob"
	AnimPropPulse    AnimPropType = "pulse"
	AnimPropPendulum AnimPropType = "pendulum"
	AnimPropOrbit    AnimPropType = "orbit"
)

const (
	// DefaultAnimPropType is the default prop animation preset.
	DefaultAnimPropType = AnimPropSpinBob
	// DefaultAnimPropDuration is the default loop duration in seconds.
	DefaultAnimPropDuration = 2.0
	// DefaultAnimPropFPS is the default sampling rate in keyframes per second.
	DefaultAnimPropFPS = 30.0
	// MinAnimPropFPS is the minimum supported sampling rate.
	MinAnimPropFPS = 2.0
	// MaxAnimPropFPS is the maximum supported sampling rate.
	MaxAnimPropFPS = 120.0
	// DefaultAnimPropAxis is the default rotation axis for spin, spin-bob, and pendulum.
	DefaultAnimPropAxis = "y"
	// DefaultAnimPropTurns is the default full revolutions per loop for spin, spin-bob, and orbit.
	DefaultAnimPropTurns = 1

	// DefaultAnimPropAmpBob is the default vertical hover amplitude in meters for bob and spin-bob.
	DefaultAnimPropAmpBob = 0.15
	// DefaultAnimPropAmpPulse is the default scale delta for pulse.
	DefaultAnimPropAmpPulse = 0.1
	// DefaultAnimPropAmpPendulum is the default swing angle in degrees for pendulum.
	DefaultAnimPropAmpPendulum = 25.0
	// DefaultAnimPropAmpOrbit is the default XZ orbit radius in meters for orbit.
	DefaultAnimPropAmpOrbit = 1.0
)

var aprpTypes = []AnimPropType{
	AnimPropSpin,
	AnimPropBob,
	AnimPropSpinBob,
	AnimPropPulse,
	AnimPropPendulum,
	AnimPropOrbit,
}

// ListAnimPropTypes returns all supported AnimPropType presets in stable order.
func ListAnimPropTypes() []AnimPropType {
	return slices.Clone(aprpTypes)
}

// ParseAnimPropType parses a prop animation preset name (case-insensitive).
func ParseAnimPropType(raw string) (AnimPropType, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	switch AnimPropType(norm) {
	case AnimPropSpin, AnimPropBob, AnimPropSpinBob, AnimPropPulse, AnimPropPendulum, AnimPropOrbit:
		return AnimPropType(norm), nil
	default:
		names := make([]string, len(aprpTypes))
		for i, t := range aprpTypes {
			names[i] = string(t)
		}
		return "", fmt.Errorf("animprop: unknown preset %q (want one of %s)", raw, strings.Join(names, ", "))
	}
}

// AnimPropOptions configures GeneratePropAnimGLB.
type AnimPropOptions struct {
	// Type selects the procedural preset (default spin-bob).
	Type AnimPropType
	// Clip is the animation clip name (defaults to Type).
	Clip string
	// Node is an optional target node name or 0-based index; empty targets the default scene root node(s) or node 0.
	Node string
	// Duration is the loop duration in seconds (> 0, default 2.0).
	Duration float64
	// FPS is the sampling rate in keyframes per second (2..120, default 30.0).
	FPS float64
	// Axis is "x", "y" (default), or "z" for spin, spin-bob, and pendulum.
	Axis string
	// Amplitude is bob height in meters (bob/spin-bob, default 0.15), scale delta (pulse, default 0.1),
	// swing angle in degrees (pendulum, default 25), or orbit radius in meters (orbit, default 1.0) when <= 0.
	Amplitude float64
	// Turns is the number of full revolutions per loop for spin, spin-bob, and orbit (default 1).
	Turns int
	// Replace replaces an existing clip with the same name instead of appending.
	Replace bool
}

// AnimPropReport summarizes a generated procedural prop animation clip.
type AnimPropReport struct {
	Input           string       `json:"input"`
	Output          string       `json:"output"`
	Type            AnimPropType `json:"type"`
	Clip            string       `json:"clip"`
	NodeIndex       int          `json:"nodeIndex"`
	NodeName        string       `json:"nodeName"`
	Duration        float64      `json:"duration"`
	FPS             float64      `json:"fps"`
	Channels        int          `json:"channels"`
	Keyframes       int          `json:"keyframes"`
	TotalAnimations int          `json:"totalAnimations"`
}

// GeneratePropAnimGLB reads inPath, attaches a seamless looping procedural glTF node animation
// onto the target node(s) while preserving existing rest transforms, meshes, materials, textures,
// skins, and untouched animations, and writes the updated GLB atomically to outPath.
func GeneratePropAnimGLB(inPath, outPath string, opts AnimPropOptions) (AnimPropReport, error) {
	var rep AnimPropReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animprop: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animprop: output path is required")
	}

	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animprop: read input: %w", err)
	}

	outBytes, rep, err := aprpGenerateBytes(inBytes, inPath, outPath, opts)
	if err != nil {
		return rep, err
	}

	if err := aprpWriteFileAtomic(outPath, outBytes); err != nil {
		return rep, fmt.Errorf("animprop: write output: %w", err)
	}
	return rep, nil
}

type aprpNormalizedOpts struct {
	propType  AnimPropType
	clip      string
	node      string
	duration  float64
	fps       float64
	axis      string
	amplitude float64
	turns     int
	replace   bool
}

func aprpDefaultAmplitude(t AnimPropType) float64 {
	switch t {
	case AnimPropBob, AnimPropSpinBob:
		return DefaultAnimPropAmpBob
	case AnimPropPulse:
		return DefaultAnimPropAmpPulse
	case AnimPropPendulum:
		return DefaultAnimPropAmpPendulum
	case AnimPropOrbit:
		return DefaultAnimPropAmpOrbit
	default:
		return 0
	}
}

func aprpNormalizeOptions(opts AnimPropOptions) (aprpNormalizedOpts, error) {
	propType := opts.Type
	if strings.TrimSpace(string(propType)) == "" {
		propType = DefaultAnimPropType
	} else {
		parsed, err := ParseAnimPropType(string(propType))
		if err != nil {
			return aprpNormalizedOpts{}, err
		}
		propType = parsed
	}

	clip := strings.TrimSpace(opts.Clip)
	if clip == "" {
		clip = string(propType)
	}

	duration := opts.Duration
	if duration == 0 {
		duration = DefaultAnimPropDuration
	}
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return aprpNormalizedOpts{}, fmt.Errorf("animprop: duration must be finite and > 0, got %v", opts.Duration)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultAnimPropFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < MinAnimPropFPS || fps > MaxAnimPropFPS {
		return aprpNormalizedOpts{}, fmt.Errorf("animprop: fps must be between %.0f and %.0f, got %v", MinAnimPropFPS, MaxAnimPropFPS, opts.FPS)
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = DefaultAnimPropAxis
	}
	if axis != "x" && axis != "y" && axis != "z" {
		return aprpNormalizedOpts{}, fmt.Errorf("animprop: axis must be x, y, or z, got %q", opts.Axis)
	}

	amp := opts.Amplitude
	if math.IsNaN(amp) || math.IsInf(amp, 0) {
		return aprpNormalizedOpts{}, fmt.Errorf("animprop: amplitude must be finite, got %v", opts.Amplitude)
	}
	if amp <= 0 {
		amp = aprpDefaultAmplitude(propType)
	}

	turns := opts.Turns
	if turns == 0 {
		turns = DefaultAnimPropTurns
	}
	if turns < 1 {
		return aprpNormalizedOpts{}, fmt.Errorf("animprop: turns must be >= 1, got %d", opts.Turns)
	}

	return aprpNormalizedOpts{
		propType:  propType,
		clip:      clip,
		node:      strings.TrimSpace(opts.Node),
		duration:  duration,
		fps:       fps,
		axis:      axis,
		amplitude: amp,
		turns:     turns,
		replace:   opts.Replace,
	}, nil
}

func aprpGenerateBytes(glb []byte, inPath, outPath string, opts AnimPropOptions) ([]byte, AnimPropReport, error) {
	var rep AnimPropReport

	norm, err := aprpNormalizeOptions(opts)
	if err != nil {
		return nil, rep, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animprop: load glb: %w", err)
	}

	targetNodes, err := aprpResolveTargetNodes(doc, norm.node)
	if err != nil {
		return nil, rep, err
	}

	steps := max(1, int(math.Round(norm.duration*norm.fps)))
	numKeys := steps + 1
	times := make([]float32, numKeys)
	for k := range numKeys {
		if k == steps {
			times[k] = aprpCleanZero(float32(norm.duration))
		} else {
			times[k] = aprpCleanZero(float32(norm.duration * float64(k) / float64(steps)))
		}
	}

	channels := make([]asliceChannel, 0, len(targetNodes)*2)
	for _, nodeIdx := range targetNodes {
		nodeChannels := aprpBuildNodeChannels(doc.Nodes[nodeIdx], nodeIdx, times, steps, norm)
		channels = append(channels, nodeChannels...)
	}

	newClip := asliceClip{
		Name:     norm.clip,
		Channels: channels,
	}

	entries := make([]asliceAnimEntry, 0, len(doc.Animations)+1)
	replaced := false
	for ai, existing := range doc.Animations {
		if norm.replace && !replaced && existing.Name == norm.clip {
			c := newClip
			entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
			replaced = true
			continue
		}
		entries = append(entries, asliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}
	if !replaced {
		c := newClip
		entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
	}

	outGLB, err := asliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animprop: repack glb: %w", err)
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animprop: verify output glb: %w", err)
	}

	primaryNode := targetNodes[0]
	rep = AnimPropReport{
		Input:           inPath,
		Output:          outPath,
		Type:            norm.propType,
		Clip:            norm.clip,
		NodeIndex:       primaryNode,
		NodeName:        aprpNodeDisplayName(doc, primaryNode),
		Duration:        r6(norm.duration),
		FPS:             r6(norm.fps),
		Channels:        len(channels),
		Keyframes:       numKeys,
		TotalAnimations: len(outDoc.Animations),
	}
	return outGLB, rep, nil
}

func aprpNodeDisplayName(doc *gltf.Document, idx int) string {
	if idx >= 0 && idx < len(doc.Nodes) && strings.TrimSpace(doc.Nodes[idx].Name) != "" {
		return doc.Nodes[idx].Name
	}
	return fmt.Sprintf("node_%d", idx)
}

func aprpResolveTargetNodes(doc *gltf.Document, spec string) ([]int, error) {
	if len(doc.Nodes) == 0 {
		return nil, errors.New("animprop: input GLB has no nodes")
	}

	if spec == "" {
		sceneIdx := doc.Scene
		if (sceneIdx < 0 || sceneIdx >= len(doc.Scenes)) && len(doc.Scenes) > 0 {
			sceneIdx = 0
		}
		if sceneIdx >= 0 && sceneIdx < len(doc.Scenes) {
			var roots []int
			for _, idx := range doc.Scenes[sceneIdx].Roots {
				if idx >= 0 && idx < len(doc.Nodes) && !slices.Contains(roots, idx) {
					roots = append(roots, idx)
				}
			}
			if len(roots) > 0 {
				return roots, nil
			}
		}
		return []int{0}, nil
	}

	// 1. Exact node name match.
	for i, n := range doc.Nodes {
		if n.Name == spec {
			return []int{i}, nil
		}
	}

	// 2. Case-insensitive node name match.
	for i, n := range doc.Nodes {
		if n.Name != "" && strings.EqualFold(n.Name, spec) {
			return []int{i}, nil
		}
	}

	// 3. 0-based integer node index.
	if idx, err := strconv.Atoi(spec); err == nil {
		if idx < 0 || idx >= len(doc.Nodes) {
			return nil, fmt.Errorf("animprop: node index %d out of range [0, %d)", idx, len(doc.Nodes))
		}
		return []int{idx}, nil
	}

	available := make([]string, len(doc.Nodes))
	for i := range doc.Nodes {
		available[i] = aprpNodeDisplayName(doc, i)
	}
	return nil, fmt.Errorf("animprop: node %q not found (available: %v)", spec, available)
}

func aprpBuildNodeChannels(node gltf.Node, nodeIdx int, times []float32, steps int, norm aprpNormalizedOpts) []asliceChannel {
	restT := node.Translation
	restR := aprpRestQuat(node.Rotation)
	restS := aprpRestScale(node.Scale)
	axisVec := aprpAxisVector(norm.axis)

	switch norm.propType {
	case AnimPropSpin:
		return []asliceChannel{
			aprpBuildSpinChannel(nodeIdx, times, steps, restR, axisVec, norm.turns),
		}
	case AnimPropBob:
		return []asliceChannel{
			aprpBuildBobChannel(nodeIdx, times, steps, restT, norm.amplitude),
		}
	case AnimPropSpinBob:
		return []asliceChannel{
			aprpBuildBobChannel(nodeIdx, times, steps, restT, norm.amplitude),
			aprpBuildSpinChannel(nodeIdx, times, steps, restR, axisVec, norm.turns),
		}
	case AnimPropPulse:
		return []asliceChannel{
			aprpBuildPulseChannel(nodeIdx, times, steps, restS, norm.amplitude),
		}
	case AnimPropPendulum:
		return []asliceChannel{
			aprpBuildPendulumChannel(nodeIdx, times, steps, restR, axisVec, norm.amplitude),
		}
	case AnimPropOrbit:
		return []asliceChannel{
			aprpBuildOrbitChannel(nodeIdx, times, steps, restT, norm.amplitude, norm.turns),
		}
	default:
		return nil
	}
}

type aprpQuat64 struct {
	x, y, z, w float64
}

func aprpRestQuat(q math3d.Quat) aprpQuat64 {
	r := aprpQuat64{x: float64(q.X), y: float64(q.Y), z: float64(q.Z), w: float64(q.W)}
	l := math.Sqrt(r.x*r.x + r.y*r.y + r.z*r.z + r.w*r.w)
	if l < 1e-12 {
		return aprpQuat64{w: 1}
	}
	return aprpQuat64{x: r.x / l, y: r.y / l, z: r.z / l, w: r.w / l}
}

func aprpRestScale(s math3d.Vec3) math3d.Vec3 {
	if s.X == 0 && s.Y == 0 && s.Z == 0 {
		return math3d.Vec3{X: 1, Y: 1, Z: 1}
	}
	return s
}

func aprpAxisVector(axis string) [3]float64 {
	switch axis {
	case "x":
		return [3]float64{1, 0, 0}
	case "z":
		return [3]float64{0, 0, 1}
	default:
		return [3]float64{0, 1, 0}
	}
}

func aprpQuatAxisAngle(axis [3]float64, rad float64) aprpQuat64 {
	half := rad * 0.5
	s := math.Sin(half)
	c := math.Cos(half)
	return aprpQuat64{
		x: axis[0] * s,
		y: axis[1] * s,
		z: axis[2] * s,
		w: c,
	}
}

func aprpQuatMul(a, b aprpQuat64) aprpQuat64 {
	return aprpQuat64{
		x: a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		y: a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		z: a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		w: a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func aprpQuatNorm(q aprpQuat64) aprpQuat64 {
	l := math.Sqrt(q.x*q.x + q.y*q.y + q.z*q.z + q.w*q.w)
	if l < 1e-12 {
		return aprpQuat64{w: 1}
	}
	return aprpQuat64{x: q.x / l, y: q.y / l, z: q.z / l, w: q.w / l}
}

func aprpBuildSpinChannel(nodeIdx int, times []float32, steps int, restR aprpQuat64, axis [3]float64, turns int) asliceChannel {
	numKeys := steps + 1
	vals := make([]float32, numKeys*4)
	for k := range numKeys {
		var dq aprpQuat64
		switch k {
		case 0:
			dq = aprpQuat64{w: 1}
		case steps:
			if turns%2 == 0 {
				dq = aprpQuat64{w: 1}
			} else {
				dq = aprpQuat64{w: -1}
			}
		default:
			u := float64(k) / float64(steps)
			theta := 2.0 * math.Pi * float64(turns) * u
			dq = aprpQuatAxisAngle(axis, theta)
		}
		q := aprpQuatNorm(aprpQuatMul(dq, restR))
		base := k * 4
		vals[base+0] = aprpCleanZero(float32(q.x))
		vals[base+1] = aprpCleanZero(float32(q.y))
		vals[base+2] = aprpCleanZero(float32(q.z))
		vals[base+3] = aprpCleanZero(float32(q.w))
	}
	aprpUnwrapQuats(vals)
	return asliceChannel{
		Node:          nodeIdx,
		Path:          "rotation",
		Interpolation: "LINEAR",
		Times:         slices.Clone(times),
		Values:        vals,
		Stride:        4,
	}
}

func aprpBuildBobChannel(nodeIdx int, times []float32, steps int, restT math3d.Vec3, amp float64) asliceChannel {
	numKeys := steps + 1
	vals := make([]float32, numKeys*3)
	for k := range numKeys {
		var dy float64
		if k > 0 && k < steps {
			u := float64(k) / float64(steps)
			dy = amp * math.Sin(2.0*math.Pi*u)
		}
		base := k * 3
		vals[base+0] = aprpCleanZero(restT.X)
		vals[base+1] = aprpCleanZero(float32(float64(restT.Y) + dy))
		vals[base+2] = aprpCleanZero(restT.Z)
	}
	return asliceChannel{
		Node:          nodeIdx,
		Path:          "translation",
		Interpolation: "LINEAR",
		Times:         slices.Clone(times),
		Values:        vals,
		Stride:        3,
	}
}

func aprpBuildPulseChannel(nodeIdx int, times []float32, steps int, restS math3d.Vec3, amp float64) asliceChannel {
	numKeys := steps + 1
	vals := make([]float32, numKeys*3)
	for k := range numKeys {
		factor := 1.0
		if k > 0 && k < steps {
			u := float64(k) / float64(steps)
			factor = 1.0 + amp*math.Sin(2.0*math.Pi*u)
			if factor < 1e-4 {
				factor = 1e-4
			}
		}
		base := k * 3
		vals[base+0] = aprpCleanZero(float32(float64(restS.X) * factor))
		vals[base+1] = aprpCleanZero(float32(float64(restS.Y) * factor))
		vals[base+2] = aprpCleanZero(float32(float64(restS.Z) * factor))
	}
	return asliceChannel{
		Node:          nodeIdx,
		Path:          "scale",
		Interpolation: "LINEAR",
		Times:         slices.Clone(times),
		Values:        vals,
		Stride:        3,
	}
}

func aprpBuildPendulumChannel(nodeIdx int, times []float32, steps int, restR aprpQuat64, axis [3]float64, ampDeg float64) asliceChannel {
	numKeys := steps + 1
	ampRad := ampDeg * math.Pi / 180.0
	vals := make([]float32, numKeys*4)
	for k := range numKeys {
		var dq aprpQuat64
		if k == 0 || k == steps {
			dq = aprpQuat64{w: 1}
		} else {
			u := float64(k) / float64(steps)
			theta := ampRad * math.Sin(2.0*math.Pi*u)
			dq = aprpQuatAxisAngle(axis, theta)
		}
		q := aprpQuatNorm(aprpQuatMul(dq, restR))
		base := k * 4
		vals[base+0] = aprpCleanZero(float32(q.x))
		vals[base+1] = aprpCleanZero(float32(q.y))
		vals[base+2] = aprpCleanZero(float32(q.z))
		vals[base+3] = aprpCleanZero(float32(q.w))
	}
	aprpUnwrapQuats(vals)
	return asliceChannel{
		Node:          nodeIdx,
		Path:          "rotation",
		Interpolation: "LINEAR",
		Times:         slices.Clone(times),
		Values:        vals,
		Stride:        4,
	}
}

func aprpBuildOrbitChannel(nodeIdx int, times []float32, steps int, restT math3d.Vec3, radius float64, turns int) asliceChannel {
	numKeys := steps + 1
	vals := make([]float32, numKeys*3)
	for k := range numKeys {
		var dx, dz float64
		if k == 0 || k == steps {
			dx = radius
			dz = 0
		} else {
			u := float64(k) / float64(steps)
			theta := 2.0 * math.Pi * float64(turns) * u
			dx = radius * math.Cos(theta)
			dz = radius * math.Sin(theta)
		}
		base := k * 3
		vals[base+0] = aprpCleanZero(float32(float64(restT.X) + dx))
		vals[base+1] = aprpCleanZero(restT.Y)
		vals[base+2] = aprpCleanZero(float32(float64(restT.Z) + dz))
	}
	return asliceChannel{
		Node:          nodeIdx,
		Path:          "translation",
		Interpolation: "LINEAR",
		Times:         slices.Clone(times),
		Values:        vals,
		Stride:        3,
	}
}

func aprpUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aprpCleanZero(-vals[i])
			vals[i+1] = aprpCleanZero(-vals[i+1])
			vals[i+2] = aprpCleanZero(-vals[i+2])
			vals[i+3] = aprpCleanZero(-vals[i+3])
		}
	}
}

func aprpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aprpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".animprop-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
