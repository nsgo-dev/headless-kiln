package animslice

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	aposDefaultDuration = 0.033333
	aposTimeEps         = 1e-6
)

// AnimPoseMode selects how ExtractAnimPoseGLB writes the sampled pose into the output GLB.
type AnimPoseMode string

const (
	// AnimPoseModeClip writes a compact 2-keyframe static pose animation clip.
	AnimPoseModeClip AnimPoseMode = "clip"
	// AnimPoseModeRest bakes the sampled pose directly into glTF node TRS and morph weights.
	AnimPoseModeRest AnimPoseMode = "rest"
)

// ParseAnimPoseMode parses a pose extraction mode ("clip" or "rest").
func ParseAnimPoseMode(s string) (AnimPoseMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(AnimPoseModeClip):
		return AnimPoseModeClip, nil
	case string(AnimPoseModeRest):
		return AnimPoseModeRest, nil
	default:
		return "", fmt.Errorf("unknown animpose mode %q (want clip or rest)", s)
	}
}

// AnimPoseOptions configures ExtractAnimPoseGLB.
type AnimPoseOptions struct {
	// Clip names the source animation clip to sample; empty selects clip 0.
	Clip string
	// Time is the sample instant in seconds, clamped to [0, duration].
	// Mutually exclusive with Phase.
	Time    float64
	HasTime bool
	// Phase is the normalized sample instant in [0, 1] (0.5 = exact mid-pose).
	// Mutually exclusive with Time.
	Phase    float64
	HasPhase bool
	// Mode selects "clip" (default) or "rest".
	Mode AnimPoseMode
	// Name sets the output clip name in clip mode (default "<clip>_pose").
	Name string
	// Duration sets the output static clip duration in seconds in clip mode
	// (0 defaults to 0.033333s, 1 frame at 30fps).
	Duration float64
	// Append keeps existing clips and appends the pose clip in clip mode.
	// When AppendExplicit is false, Append defaults to true.
	Append         bool
	AppendExplicit bool
	// StripAnims removes all animations from the output GLB when Mode is "rest".
	StripAnims bool
}

// DefaultAnimPoseOptions returns the default options for ExtractAnimPoseGLB.
func DefaultAnimPoseOptions() AnimPoseOptions {
	return AnimPoseOptions{
		Mode:           AnimPoseModeClip,
		Duration:       aposDefaultDuration,
		Append:         true,
		AppendExplicit: true,
	}
}

// AnimPoseReport summarizes the result of ExtractAnimPoseGLB.
type AnimPoseReport struct {
	Input           string       `json:"input"`
	Output          string       `json:"output"`
	SourceClip      string       `json:"sourceClip"`
	SourceDuration  float64      `json:"sourceDuration"`
	SampleTime      float64      `json:"sampleTime"`
	SamplePhase     float64      `json:"samplePhase"`
	Mode            AnimPoseMode `json:"mode"`
	OutputClip      string       `json:"outputClip,omitempty"`
	OutputDuration  float64      `json:"outputDuration,omitempty"`
	Append          bool         `json:"append,omitempty"`
	StripAnims      bool         `json:"stripAnims,omitempty"`
	ChannelsPosed   int          `json:"channelsPosed"`
	NodesPosed      int          `json:"nodesPosed"`
	TotalAnimations int          `json:"totalAnimations"`
}

type aposSampledChannel struct {
	node   int
	path   gltf.TargetPath
	stride int
	val    []float32
}

type aposNodePose struct {
	translation []float32
	rotation    []float32
	scale       []float32
	weights     []float32
}

// ExtractAnimPoseGLB evaluates every channel of a source animation clip in inPath at an exact
// time or normalized phase (supporting LINEAR, STEP, and CUBICSPLINE interpolation with
// shortest-path quaternion SLERP), and either writes a compact 2-keyframe static pose clip
// (Mode "clip") or bakes the pose directly into glTF node rest TRS and morph weights
// (Mode "rest", optionally stripping animations). All meshes, materials, skins, hierarchy,
// and untouched animations are preserved, and the deterministic GLB is written atomically.
func ExtractAnimPoseGLB(inPath, outPath string, opts AnimPoseOptions) (AnimPoseReport, error) {
	var rep AnimPoseReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animpose: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animpose: output path is required")
	}
	if opts.HasTime && opts.HasPhase {
		return rep, errors.New("animpose: -time and -phase are mutually exclusive")
	}
	if math.IsNaN(opts.Time) || math.IsInf(opts.Time, 0) {
		return rep, fmt.Errorf("animpose: time must be finite, got %v", opts.Time)
	}
	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return rep, fmt.Errorf("animpose: phase must be finite, got %v", opts.Phase)
	}
	if math.IsNaN(opts.Duration) || math.IsInf(opts.Duration, 0) || opts.Duration < 0 {
		return rep, fmt.Errorf("animpose: duration must be finite and >= 0, got %v", opts.Duration)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = AnimPoseModeClip
	} else {
		parsed, err := ParseAnimPoseMode(string(mode))
		if err != nil {
			return rep, fmt.Errorf("animpose: %w", err)
		}
		mode = parsed
	}

	usePhase := opts.HasPhase || (!opts.HasTime && opts.Time == 0 && opts.Phase != 0)
	if usePhase && (opts.Phase < 0 || opts.Phase > 1) {
		return rep, fmt.Errorf("animpose: phase must be in [0, 1], got %v", opts.Phase)
	}

	outDur := opts.Duration
	if outDur == 0 {
		outDur = aposDefaultDuration
	}

	useAppend := true
	if opts.AppendExplicit {
		useAppend = opts.Append
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animpose: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animpose: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animpose: input GLB contains no animations")
	}

	srcIdx := 0
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		srcIdx = animcore.FindAnimationIndex(doc, clipName)
		if srcIdx < 0 {
			return rep, fmt.Errorf("animpose: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	srcAnim := doc.Animations[srcIdx]
	srcName := aposClipBaseName(srcAnim, srcIdx)
	srcDur := aposAnimDuration(srcAnim)

	var sampleTime, samplePhase float64
	if usePhase {
		samplePhase = opts.Phase
		sampleTime = samplePhase * srcDur
	} else {
		sampleTime = opts.Time
		if sampleTime < 0 {
			sampleTime = 0
		}
		if sampleTime > srcDur {
			sampleTime = srcDur
		}
		if srcDur > aposTimeEps {
			samplePhase = sampleTime / srcDur
		}
	}

	sampled := make([]aposSampledChannel, 0, len(srcAnim.Channels))
	nodeSet := make(map[int]struct{}, len(srcAnim.Channels))
	for _, ch := range srcAnim.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		val := aposCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(sampleTime)))
		if ch.Path == gltf.PathRotation && len(val) == 4 {
			val = aposNormalizeQuat(val)
		}
		sampled = append(sampled, aposSampledChannel{
			node:   ch.TargetNode,
			path:   ch.Path,
			stride: ch.Stride,
			val:    val,
		})
		nodeSet[ch.TargetNode] = struct{}{}
	}

	var (
		outGLB     []byte
		outputClip string
	)

	switch mode {
	case AnimPoseModeClip:
		outputClip = strings.TrimSpace(opts.Name)
		if outputClip == "" {
			outputClip = srcName + "_pose"
		}
		poseClip := aposBuildStaticClip(outputClip, outDur, sampled)
		entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
		if useAppend {
			for ai := range doc.Animations {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			}
		}
		c := poseClip
		// A held pose has no timeline for the source's events to fire on, so it keeps the other extras without them.
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: srcIdx, New: &c, Events: []animcore.AsliceEventSource{},
			Pointers: []animcore.PointerSpan{{Anim: srcIdx, From: sampleTime, To: sampleTime, Scale: 1}}})
		outGLB, err = AsliceRepackGLB(glb, entries)
		if err != nil {
			return rep, fmt.Errorf("animpose: repack glb: %w", err)
		}

	case AnimPoseModeRest:
		poses := make(map[int]*aposNodePose, len(nodeSet))
		for _, sc := range sampled {
			np, ok := poses[sc.node]
			if !ok {
				np = &aposNodePose{}
				poses[sc.node] = np
			}
			switch sc.path {
			case gltf.PathTranslation:
				if len(sc.val) >= 3 {
					np.translation = sc.val[:3]
				}
			case gltf.PathRotation:
				if len(sc.val) >= 4 {
					np.rotation = sc.val[:4]
				}
			case gltf.PathScale:
				if len(sc.val) >= 3 {
					np.scale = sc.val[:3]
				}
			case gltf.PathWeights:
				np.weights = sc.val
			}
		}

		baseGLB := glb
		if opts.StripAnims {
			baseGLB, err = AsliceRepackGLB(glb, nil)
			if err != nil {
				return rep, fmt.Errorf("animpose: strip animations: %w", err)
			}
		}
		outGLB, err = aposPatchGLBNodes(baseGLB, poses, opts.StripAnims)
		if err != nil {
			return rep, fmt.Errorf("animpose: bake rest pose: %w", err)
		}
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animpose: verify output glb: %w", err)
	}
	if err := aposWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animpose: write %q: %w", outPath, err)
	}

	rep = AnimPoseReport{
		Input:           inPath,
		Output:          outPath,
		SourceClip:      srcName,
		SourceDuration:  animcore.R6(srcDur),
		SampleTime:      animcore.R6(sampleTime),
		SamplePhase:     animcore.R6(samplePhase),
		Mode:            mode,
		ChannelsPosed:   len(sampled),
		NodesPosed:      len(nodeSet),
		TotalAnimations: len(outDoc.Animations),
	}
	if mode == AnimPoseModeClip {
		rep.OutputClip = outputClip
		rep.OutputDuration = animcore.R6(outDur)
		rep.Append = useAppend
	} else {
		rep.StripAnims = opts.StripAnims
	}
	return rep, nil
}

func aposBuildStaticClip(name string, dur float64, sampled []aposSampledChannel) animcore.AsliceClip {
	tEnd := aposCleanZero(float32(dur))
	channels := make([]animcore.AsliceChannel, 0, len(sampled))
	for _, sc := range sampled {
		times := []float32{0, tEnd}
		vals := make([]float32, 2*sc.stride)
		copy(vals[:sc.stride], sc.val)
		copy(vals[sc.stride:], sc.val)
		channels = append(channels, animcore.AsliceChannel{
			Node:          sc.node,
			Path:          string(sc.path),
			Interpolation: "LINEAR",
			Times:         times,
			Values:        vals,
			Stride:        sc.stride,
		})
	}
	return animcore.AsliceClip{
		Name:     name,
		Channels: channels,
	}
}

func aposPatchGLBNodes(glb []byte, poses map[int]*aposNodePose, stripAnims bool) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var binChunk []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		binChunk = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}

	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("nodes: %w", err)
		}
	}

	for nodeIdx, np := range poses {
		if nodeIdx < 0 || nodeIdx >= len(nodes) {
			continue
		}
		nd := nodes[nodeIdx]
		hasTRS := np.translation != nil || np.rotation != nil || np.scale != nil

		if hasTRS {
			if matRaw, hasMat := nd["matrix"]; hasMat {
				var m [16]float64
				if err := json.Unmarshal(matRaw, &m); err == nil {
					t, r, s := aposDecomposeMatrix(m)
					delete(nd, "matrix")
					if np.translation == nil {
						nd["translation"], _ = json.Marshal(t)
					}
					if np.rotation == nil {
						nd["rotation"], _ = json.Marshal(r)
					}
					if np.scale == nil {
						nd["scale"], _ = json.Marshal(s)
					}
				} else {
					delete(nd, "matrix")
				}
			}
		}

		if np.translation != nil {
			nd["translation"], _ = json.Marshal(aposCleanSlice(np.translation))
		}
		if np.rotation != nil {
			nd["rotation"], _ = json.Marshal(aposNormalizeQuat(np.rotation))
		}
		if np.scale != nil {
			nd["scale"], _ = json.Marshal(aposCleanSlice(np.scale))
		}
		if np.weights != nil {
			nd["weights"], _ = json.Marshal(aposCleanSlice(np.weights))
		}
		nodes[nodeIdx] = nd
	}

	if len(nodes) > 0 {
		rawNodes, err := json.Marshal(nodes)
		if err != nil {
			return nil, err
		}
		doc["nodes"] = rawNodes
	}
	if stripAnims {
		delete(doc, "animations")
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return animcore.PackAnimGLB(jb, binChunk), nil
}

// aposDecomposeMatrix decomposes a column-major 4x4 TRS matrix into translation, unit quaternion
// rotation (x,y,z,w), and scale.
func aposDecomposeMatrix(m [16]float64) ([]float32, []float32, []float32) {
	t := []float32{
		aposCleanZero(float32(m[12])),
		aposCleanZero(float32(m[13])),
		aposCleanZero(float32(m[14])),
	}
	sx := math.Sqrt(m[0]*m[0] + m[1]*m[1] + m[2]*m[2])
	sy := math.Sqrt(m[4]*m[4] + m[5]*m[5] + m[6]*m[6])
	sz := math.Sqrt(m[8]*m[8] + m[9]*m[9] + m[10]*m[10])

	det := m[0]*(m[5]*m[10]-m[6]*m[9]) -
		m[4]*(m[1]*m[10]-m[2]*m[9]) +
		m[8]*(m[1]*m[6]-m[2]*m[5])
	if det < 0 {
		sx = -sx
	}

	var r00, r01, r02, r10, r11, r12, r20, r21, r22 float64
	if math.Abs(sx) > 1e-12 {
		r00, r10, r20 = m[0]/sx, m[1]/sx, m[2]/sx
	} else {
		r00 = 1
	}
	if math.Abs(sy) > 1e-12 {
		r01, r11, r21 = m[4]/sy, m[5]/sy, m[6]/sy
	} else {
		r11 = 1
	}
	if math.Abs(sz) > 1e-12 {
		r02, r12, r22 = m[8]/sz, m[9]/sz, m[10]/sz
	} else {
		r22 = 1
	}

	var qx, qy, qz, qw float64
	trace := r00 + r11 + r22
	switch {
	case trace > 0:
		k := math.Sqrt(trace+1.0) * 2
		qw = 0.25 * k
		qx = (r21 - r12) / k
		qy = (r02 - r20) / k
		qz = (r10 - r01) / k
	case r00 > r11 && r00 > r22:
		k := math.Sqrt(1.0+r00-r11-r22) * 2
		qw = (r21 - r12) / k
		qx = 0.25 * k
		qy = (r01 + r10) / k
		qz = (r02 + r20) / k
	case r11 > r22:
		k := math.Sqrt(1.0+r11-r00-r22) * 2
		qw = (r02 - r20) / k
		qx = (r01 + r10) / k
		qy = 0.25 * k
		qz = (r12 + r21) / k
	default:
		k := math.Sqrt(1.0+r22-r00-r11) * 2
		qw = (r10 - r01) / k
		qx = (r02 + r20) / k
		qy = (r12 + r21) / k
		qz = 0.25 * k
	}

	r := aposNormalizeQuat([]float32{float32(qx), float32(qy), float32(qz), float32(qw)})
	s := []float32{
		aposCleanZero(float32(sx)),
		aposCleanZero(float32(sy)),
		aposCleanZero(float32(sz)),
	}
	return t, r, s
}

func aposAnimDuration(a gltf.Animation) float64 {
	var dur float64
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}

func aposClipBaseName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("anim_%d", idx)
}

func aposNormalizeQuat(v []float32) []float32 {
	x := float64(v[0])
	y := float64(v[1])
	z := float64(v[2])
	w := float64(v[3])
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n < 1e-12 {
		return []float32{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return []float32{
		aposCleanZero(float32(x * inv)),
		aposCleanZero(float32(y * inv)),
		aposCleanZero(float32(z * inv)),
		aposCleanZero(float32(w * inv)),
	}
}

func aposCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = aposCleanZero(v)
	}
	return out
}

func aposCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aposWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animpose-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
