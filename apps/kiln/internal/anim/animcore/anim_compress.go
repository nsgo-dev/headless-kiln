package animcore

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Default tolerances for CompressGLBAnimations.
const (
	DefaultCompressPosTol    = 0.001 // metres
	DefaultCompressRotTolDeg = 0.25  // degrees
	DefaultCompressScaleTol  = 0.001 // unitless scale delta
	DefaultCompressWeightTol = 0.002 // morph target weight delta
)

// AnimCompressOptions configures CompressGLBAnimations.
type AnimCompressOptions struct {
	// FPS optionally resamples every selected clip onto a uniform sample rate in Hz (> 0 enables).
	FPS float64
	// PosTol is the maximum translation error in metres for Douglas-Peucker decimation (negative uses DefaultCompressPosTol).
	PosTol float64
	// RotTolDeg is the maximum rotation error in degrees for SLERP Douglas-Peucker decimation (negative uses DefaultCompressRotTolDeg).
	RotTolDeg float64
	// ScaleTol is the maximum scale error for Douglas-Peucker decimation (negative uses DefaultCompressScaleTol).
	ScaleTol float64
	// WeightTol is the maximum morph weight error for Douglas-Peucker decimation (negative uses DefaultCompressWeightTol).
	WeightTol float64
	// StripStatic collapses constant tracks to a single 1-frame keyframe.
	StripStatic bool
	// DropRest strips constant tracks whose values match the target node's rest pose within tolerance.
	DropRest bool
	// Clips optionally restricts compression to the named clips, each a clip name or else a 0-based clip index; empty compresses all clips.
	Clips []string
	// Channels optionally restricts compression to these target paths (translation, rotation, scale, weights); channels of other paths keep their keys. Empty compresses every channel.
	Channels []string
}

// DefaultAnimCompressOptions returns the production default animation compression settings.
func DefaultAnimCompressOptions() AnimCompressOptions {
	return AnimCompressOptions{
		PosTol:      DefaultCompressPosTol,
		RotTolDeg:   DefaultCompressRotTolDeg,
		ScaleTol:    DefaultCompressScaleTol,
		WeightTol:   DefaultCompressWeightTol,
		StripStatic: true,
		DropRest:    false,
	}
}

// AnimCompressClipReport reports compression metrics and reconstruction error for one clip.
type AnimCompressClipReport struct {
	Name              string  `json:"name"`
	Duration          float64 `json:"duration"`
	ChannelsBefore    int     `json:"channelsBefore"`
	ChannelsAfter     int     `json:"channelsAfter"`
	ChannelsPruned    int     `json:"channelsPruned"`
	ChannelsCollapsed int     `json:"channelsCollapsed"`
	ChannelsDropped   int     `json:"channelsDropped"`
	KeyframesBefore   int     `json:"keyframesBefore"`
	KeyframesAfter    int     `json:"keyframesAfter"`
	ReductionPercent  float64 `json:"reductionPercent"`
	MaxPosError       float64 `json:"maxPosError"`
	RMSPosError       float64 `json:"rmsPosError"`
	MaxRotErrorDeg    float64 `json:"maxRotErrorDeg"`
	RMSRotErrorDeg    float64 `json:"rmsRotErrorDeg"`
	MaxScaleError     float64 `json:"maxScaleError"`
	RMSScaleError     float64 `json:"rmsScaleError"`
	MaxWeightError    float64 `json:"maxWeightError"`
	RMSWeightError    float64 `json:"rmsWeightError"`
}

// AnimCompressReport summarizes overall and per-clip animation compression results.
type AnimCompressReport struct {
	FPS                  float64                  `json:"fps,omitempty"`
	PosTol               float64                  `json:"posTol"`
	RotTolDeg            float64                  `json:"rotTolDeg"`
	ScaleTol             float64                  `json:"scaleTol"`
	WeightTol            float64                  `json:"weightTol"`
	StripStatic          bool                     `json:"stripStatic"`
	DropRest             bool                     `json:"dropRest"`
	KeyframesBefore      int                      `json:"keyframesBefore"`
	KeyframesAfter       int                      `json:"keyframesAfter"`
	ReductionPercent     float64                  `json:"reductionPercent"`
	BytesBefore          int                      `json:"bytesBefore"`
	BytesAfter           int                      `json:"bytesAfter"`
	ByteReductionPercent float64                  `json:"byteReductionPercent"`
	ChannelsBefore       int                      `json:"channelsBefore"`
	ChannelsAfter        int                      `json:"channelsAfter"`
	ChannelsPruned       int                      `json:"channelsPruned"`
	ChannelsCollapsed    int                      `json:"channelsCollapsed"`
	ChannelsDropped      int                      `json:"channelsDropped"`
	MaxPosError          float64                  `json:"maxPosError"`
	RMSPosError          float64                  `json:"rmsPosError"`
	MaxRotErrorDeg       float64                  `json:"maxRotErrorDeg"`
	RMSRotErrorDeg       float64                  `json:"rmsRotErrorDeg"`
	MaxScaleError        float64                  `json:"maxScaleError"`
	RMSScaleError        float64                  `json:"rmsScaleError"`
	MaxWeightError       float64                  `json:"maxWeightError"`
	RMSWeightError       float64                  `json:"rmsWeightError"`
	Clips                []AnimCompressClipReport `json:"clips"`
}

// compressedChannel holds one baked channel ready for GLB repacking.
type CompressedChannel struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
	Stride        int
}

// compressedAnimation holds one baked animation ready for GLB repacking.
type CompressedAnimation struct {
	Index    int
	Name     string
	Channels []CompressedChannel
}

type errorAccumulator struct {
	maxPos, sumSqPos       float64
	countPos               int
	maxRot, sumSqRot       float64
	countRot               int
	maxScale, sumSqScale   float64
	countScale             int
	maxWeight, sumSqWeight float64
	countWeight            int
}

func (e *errorAccumulator) addPos(err float64) {
	if err > e.maxPos {
		e.maxPos = err
	}
	e.sumSqPos += err * err
	e.countPos++
}

func (e *errorAccumulator) addRot(errDeg float64) {
	if errDeg > e.maxRot {
		e.maxRot = errDeg
	}
	e.sumSqRot += errDeg * errDeg
	e.countRot++
}

func (e *errorAccumulator) addScale(err float64) {
	if err > e.maxScale {
		e.maxScale = err
	}
	e.sumSqScale += err * err
	e.countScale++
}

func (e *errorAccumulator) addWeight(err float64) {
	if err > e.maxWeight {
		e.maxWeight = err
	}
	e.sumSqWeight += err * err
	e.countWeight++
}

func (e *errorAccumulator) merge(o *errorAccumulator) {
	if o.maxPos > e.maxPos {
		e.maxPos = o.maxPos
	}
	e.sumSqPos += o.sumSqPos
	e.countPos += o.countPos
	if o.maxRot > e.maxRot {
		e.maxRot = o.maxRot
	}
	e.sumSqRot += o.sumSqRot
	e.countRot += o.countRot
	if o.maxScale > e.maxScale {
		e.maxScale = o.maxScale
	}
	e.sumSqScale += o.sumSqScale
	e.countScale += o.countScale
	if o.maxWeight > e.maxWeight {
		e.maxWeight = o.maxWeight
	}
	e.sumSqWeight += o.sumSqWeight
	e.countWeight += o.countWeight
}

func rmsOf(sumSq float64, count int) float64 {
	if count <= 0 {
		return 0
	}
	return math.Sqrt(sumSq / float64(count))
}

// CompressGLBAnimations resamples, decimates and prunes skeletal TRS and morph weight tracks
// in a binary glTF (.glb), repacking the BIN chunk so unused animation buffers are reclaimed
// while preserving all meshes, skins, materials, sockets, extensions and non-animation data.
func CompressGLBAnimations(glb []byte, opts AnimCompressOptions) ([]byte, AnimCompressReport, error) {
	if opts.FPS < 0 || math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) {
		return nil, AnimCompressReport{}, fmt.Errorf("animcompress: fps must be finite and >= 0, got %v", opts.FPS)
	}
	if opts.PosTol < 0 {
		opts.PosTol = DefaultCompressPosTol
	}
	if opts.RotTolDeg < 0 {
		opts.RotTolDeg = DefaultCompressRotTolDeg
	}
	if opts.ScaleTol < 0 {
		opts.ScaleTol = DefaultCompressScaleTol
	}
	if opts.WeightTol < 0 {
		opts.WeightTol = DefaultCompressWeightTol
	}
	for name, v := range map[string]float64{
		"pos-tol":    opts.PosTol,
		"rot-tol":    opts.RotTolDeg,
		"scale-tol":  opts.ScaleTol,
		"weight-tol": opts.WeightTol,
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, AnimCompressReport{}, fmt.Errorf("animcompress: %s must be finite, got %v", name, v)
		}
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, AnimCompressReport{}, fmt.Errorf("animcompress: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, AnimCompressReport{}, errors.New("animcompress: input GLB contains no animations")
	}

	selected, err := CompressSelectClips(doc, opts.Clips)
	if err != nil {
		return nil, AnimCompressReport{}, err
	}
	paths, err := compressChannelSet(opts.Channels)
	if err != nil {
		return nil, AnimCompressReport{}, err
	}

	rep := AnimCompressReport{
		FPS:         opts.FPS,
		PosTol:      opts.PosTol,
		RotTolDeg:   opts.RotTolDeg,
		ScaleTol:    opts.ScaleTol,
		WeightTol:   opts.WeightTol,
		StripStatic: opts.StripStatic,
		DropRest:    opts.DropRest,
		BytesBefore: len(glb),
	}

	var totalErr errorAccumulator
	compressedAnims := make(map[int]CompressedAnimation)

	for ai, animClip := range doc.Animations {
		if !selected[ai] {
			continue
		}
		clipRep := AnimCompressClipReport{
			Name:           animClip.Name,
			Duration:       R6(float64(animClip.Duration)),
			ChannelsBefore: len(animClip.Channels),
		}
		var clipErr errorAccumulator
		outChannels := make([]CompressedChannel, 0, len(animClip.Channels))

		for _, ch := range animClip.Channels {
			origKeys := len(ch.Times)
			clipRep.KeyframesBefore += origKeys
			if origKeys == 0 || ch.Stride <= 0 {
				continue
			}

			path := string(ch.Path)
			if !paths[path] {
				// A path outside Channels keeps its keys, tangents and interpolation.
				interp := string(ch.Interpolation)
				if interp == "" {
					interp = "LINEAR"
				}
				outChannels = append(outChannels, CompressedChannel{
					Node:          ch.TargetNode,
					Path:          path,
					Interpolation: interp,
					Times:         slices.Clone(ch.Times),
					Values:        slices.Clone(ch.Values),
					Stride:        ch.Stride,
				})
				clipRep.KeyframesAfter += origKeys
				continue
			}
			tol := ToleranceForPath(path, opts)

			// Step 1: Extract or uniformly resample the channel.
			times, vals, interp := PrepareChannelSamples(ch, opts.FPS)

			// Step 2: Check rest-pose identity pruning (-drop-rest).
			if opts.DropRest {
				rest := NodeRestValue(doc, ch.TargetNode, path, ch.Stride)
				if rest != nil && channelMatchesConstant(path, vals, ch.Stride, rest, tol) {
					clipRep.ChannelsDropped++
					clipRep.ChannelsPruned++
					evalDroppedChannelError(ch, rest, &clipErr)
					continue
				}
			}

			// Step 3: Static & constant track collapsing (-strip-static).
			collapsed := false
			if opts.StripStatic && len(times) > 1 {
				firstVal := vals[:ch.Stride]
				if channelMatchesConstant(path, vals, ch.Stride, firstVal, tol) {
					times = []float32{times[0]}
					vals = slices.Clone(firstVal)
					if path == "rotation" {
						q := ReadQuat64(vals, 0).Norm()
						vals = []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
					}
					collapsed = true
					clipRep.ChannelsCollapsed++
					clipRep.ChannelsPruned++
				}
			}

			// Step 4: Douglas-Peucker / SLERP keyframe decimation.
			if !collapsed && len(times) > 2 {
				var keep []int
				if interp == "STEP" {
					keep = compressStepIndices(path, vals, len(times), ch.Stride, tol)
				} else {
					keep = compressRDPIndices(path, times, vals, ch.Stride, 0, len(times)-1, tol)
				}
				newTimes := make([]float32, len(keep))
				newVals := make([]float32, 0, len(keep)*ch.Stride)
				var prev Quat64
				for outIdx, k := range keep {
					newTimes[outIdx] = times[k]
					if path == "rotation" {
						q := ReadQuat64(vals, k).Norm()
						if outIdx > 0 && prev.Dot(q) < 0 {
							q = q.Neg()
						}
						prev = q
						newVals = append(newVals, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
					} else {
						newVals = append(newVals, vals[k*ch.Stride:(k+1)*ch.Stride]...)
					}
				}
				times = newTimes
				vals = newVals
			} else if path == "rotation" {
				NormalizeAndUnwrapQuats(vals)
			}

			outCh := CompressedChannel{
				Node:          ch.TargetNode,
				Path:          path,
				Interpolation: interp,
				Times:         times,
				Values:        vals,
				Stride:        ch.Stride,
			}
			outChannels = append(outChannels, outCh)
			clipRep.KeyframesAfter += len(times)

			// Step 5: Exact error evaluation across all original timestamps.
			evalChannelError(ch, outCh, &clipErr)
		}

		clipRep.ChannelsAfter = len(outChannels)
		if clipRep.KeyframesBefore > 0 {
			clipRep.ReductionPercent = R6(100.0 * (1.0 - float64(clipRep.KeyframesAfter)/float64(clipRep.KeyframesBefore)))
		}
		clipRep.MaxPosError = clipErr.maxPos
		clipRep.RMSPosError = rmsOf(clipErr.sumSqPos, clipErr.countPos)
		clipRep.MaxRotErrorDeg = clipErr.maxRot
		clipRep.RMSRotErrorDeg = rmsOf(clipErr.sumSqRot, clipErr.countRot)
		clipRep.MaxScaleError = clipErr.maxScale
		clipRep.RMSScaleError = rmsOf(clipErr.sumSqScale, clipErr.countScale)
		clipRep.MaxWeightError = clipErr.maxWeight
		clipRep.RMSWeightError = rmsOf(clipErr.sumSqWeight, clipErr.countWeight)

		rep.Clips = append(rep.Clips, clipRep)
		rep.KeyframesBefore += clipRep.KeyframesBefore
		rep.KeyframesAfter += clipRep.KeyframesAfter
		rep.ChannelsBefore += clipRep.ChannelsBefore
		rep.ChannelsAfter += clipRep.ChannelsAfter
		rep.ChannelsPruned += clipRep.ChannelsPruned
		rep.ChannelsCollapsed += clipRep.ChannelsCollapsed
		rep.ChannelsDropped += clipRep.ChannelsDropped
		totalErr.merge(&clipErr)

		compressedAnims[ai] = CompressedAnimation{
			Index:    ai,
			Name:     animClip.Name,
			Channels: outChannels,
		}
	}

	outGLB, err := RepackGLBAnimations(glb, compressedAnims)
	if err != nil {
		return nil, AnimCompressReport{}, fmt.Errorf("animcompress: repack glb: %w", err)
	}

	rep.BytesAfter = len(outGLB)
	if rep.KeyframesBefore > 0 {
		rep.ReductionPercent = R6(100.0 * (1.0 - float64(rep.KeyframesAfter)/float64(rep.KeyframesBefore)))
	}
	if rep.BytesBefore > 0 {
		rep.ByteReductionPercent = R6(100.0 * (1.0 - float64(rep.BytesAfter)/float64(rep.BytesBefore)))
	}
	rep.MaxPosError = totalErr.maxPos
	rep.RMSPosError = rmsOf(totalErr.sumSqPos, totalErr.countPos)
	rep.MaxRotErrorDeg = totalErr.maxRot
	rep.RMSRotErrorDeg = rmsOf(totalErr.sumSqRot, totalErr.countRot)
	rep.MaxScaleError = totalErr.maxScale
	rep.RMSScaleError = rmsOf(totalErr.sumSqScale, totalErr.countScale)
	rep.MaxWeightError = totalErr.maxWeight
	rep.RMSWeightError = rmsOf(totalErr.sumSqWeight, totalErr.countWeight)

	return outGLB, rep, nil
}

// CompressSelectClips marks the clips of doc that the clip selectors name, each a clip name or else a 0-based clip index, or every clip when there are none.
func CompressSelectClips(doc *gltf.Document, clips []string) ([]bool, error) {
	selected := make([]bool, len(doc.Animations))
	if len(clips) == 0 {
		for i := range selected {
			selected[i] = true
		}
		return selected, nil
	}
	for _, want := range clips {
		found := false
		for i, a := range doc.Animations {
			if a.Name == want {
				selected[i] = true
				found = true
			}
		}
		if found {
			continue
		}
		if i := FindClipIndex(doc, want); i >= 0 {
			selected[i] = true
			continue
		}
		var have []string
		for _, a := range doc.Animations {
			have = append(have, a.Name)
		}
		return nil, diag.Usagef("animcompress: clip %q not found (available: %v)", want, have)
	}
	return selected, nil
}

// compressChannelSet returns the target paths channels selects, all four when it names none.
func compressChannelSet(channels []string) (map[string]bool, error) {
	all := []string{"translation", "rotation", "scale", "weights"}
	set := map[string]bool{}
	for _, c := range channels {
		c = strings.ToLower(strings.TrimSpace(c))
		switch {
		case c == "":
		case c == "all":
			for _, p := range all {
				set[p] = true
			}
		case slices.Contains(all, c):
			set[c] = true
		default:
			return nil, diag.Usagef("-channels: invalid channel %q (want all, translation, rotation, scale or weights)", c)
		}
	}
	if len(set) == 0 {
		for _, p := range all {
			set[p] = true
		}
	}
	return set, nil
}

func ToleranceForPath(path string, opts AnimCompressOptions) float64 {
	switch path {
	case "translation":
		return opts.PosTol
	case "rotation":
		return opts.RotTolDeg
	case "scale":
		return opts.ScaleTol
	default:
		return opts.WeightTol
	}
}

// prepareChannelSamples returns the (times, flat values, interpolation) working arrays for a channel.
// When fps > 0, the channel is uniformly resampled using linear lerp and shortest-arc SLERP.
func PrepareChannelSamples(ch gltf.AnimationChannel, fps float64) ([]float32, []float32, string) {
	n := len(ch.Times)
	stride := ch.Stride
	path := string(ch.Path)

	if fps > 0 {
		tStart := float64(ch.Times[0])
		tEnd := float64(ch.Times[n-1])
		if n == 1 || tEnd <= tStart {
			v := SampleOrigChannelFlat(ch, ch.Times[0])
			return []float32{ch.Times[0]}, v, "LINEAR"
		}
		dt := 1.0 / fps
		var times []float32
		for step := 0; ; step++ {
			t := tStart + float64(step)*dt
			if t >= tEnd-1e-5*dt {
				times = append(times, float32(tEnd))
				break
			}
			times = append(times, float32(t))
		}
		vals := make([]float32, 0, len(times)*stride)
		var prev Quat64
		for i, t := range times {
			v := SampleOrigChannelFlat(ch, t)
			if path == "rotation" {
				q := ReadQuat64(v, 0).Norm()
				if i > 0 && prev.Dot(q) < 0 {
					q = q.Neg()
				}
				prev = q
				vals = append(vals, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
			} else {
				vals = append(vals, v...)
			}
		}
		return times, vals, "LINEAR"
	}

	times := slices.Clone(ch.Times)
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		// Extract the value component from [inTangent, value, outTangent] triples.
		vals := make([]float32, n*stride)
		for k := range n {
			srcOff := k*3*stride + stride
			copy(vals[k*stride:(k+1)*stride], ch.Values[srcOff:srcOff+stride])
		}
		if path == "rotation" {
			NormalizeAndUnwrapQuats(vals)
		}
		return times, vals, "LINEAR"
	}

	vals := slices.Clone(ch.Values)
	if path == "rotation" {
		NormalizeAndUnwrapQuats(vals)
	}
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	return times, vals, interp
}

// sampleOrigChannelFlat evaluates an original gltf.AnimationChannel at time t and returns a flat float32 slice of length ch.Stride.
func SampleOrigChannelFlat(ch gltf.AnimationChannel, t float32) []float32 {
	stride := ch.Stride
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			return []float32{s.Translation.X, s.Translation.Y, s.Translation.Z}
		case gltf.PathRotation:
			q := s.Rotation.Norm()
			return []float32{q.X, q.Y, q.Z, q.W}
		case gltf.PathScale:
			return []float32{s.Scale.X, s.Scale.Y, s.Scale.Z}
		default:
			if len(s.Weights) == stride {
				return slices.Clone(s.Weights)
			}
			return make([]float32, stride)
		}
	}
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	return EvalFlatChannel(string(ch.Path), interp, ch.Times, ch.Values, stride, t)
}

// evalFlatChannel evaluates a LINEAR or STEP flat-values channel at time t using linear lerp or shortest-arc SLERP.
func EvalFlatChannel(path, interp string, times, values []float32, stride int, t float32) []float32 {
	n := len(times)
	if n == 0 {
		return make([]float32, stride)
	}
	if n == 1 || t <= times[0] {
		out := slices.Clone(values[:stride])
		if path == "rotation" {
			q := ReadQuat64(out, 0).Norm()
			out[0], out[1], out[2], out[3] = float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)
		}
		return out
	}
	if t >= times[n-1] {
		out := slices.Clone(values[(n-1)*stride : n*stride])
		if path == "rotation" {
			q := ReadQuat64(out, 0).Norm()
			out[0], out[1], out[2], out[3] = float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)
		}
		return out
	}
	// Binary search for segment [idx, idx+1] containing t.
	idx, found := slices.BinarySearch(times, t)
	if found {
		out := slices.Clone(values[idx*stride : (idx+1)*stride])
		if path == "rotation" {
			q := ReadQuat64(out, 0).Norm()
			out[0], out[1], out[2], out[3] = float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)
		}
		return out
	}
	a := idx - 1
	b := idx
	if interp == "STEP" {
		return slices.Clone(values[a*stride : (a+1)*stride])
	}
	dt := float64(times[b]) - float64(times[a])
	var u float64
	if dt > 0 {
		u = (float64(t) - float64(times[a])) / dt
	}
	if path == "rotation" {
		qa := ReadQuat64(values, a).Norm()
		qb := ReadQuat64(values, b).Norm()
		q := QuatSlerp64(qa, qb, u)
		return []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
	}
	out := make([]float32, stride)
	oa, ob := a*stride, b*stride
	for m := range stride {
		va := float64(values[oa+m])
		vb := float64(values[ob+m])
		out[m] = float32(va + (vb-va)*u)
	}
	return out
}

func NodeRestValue(doc *gltf.Document, nodeIdx int, path string, stride int) []float32 {
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return nil
	}
	nd := doc.Nodes[nodeIdx]
	switch path {
	case "translation":
		return []float32{nd.Translation.X, nd.Translation.Y, nd.Translation.Z}
	case "rotation":
		q := nd.Rotation
		if q == (math3d.Quat{}) {
			q = math3d.Quat{W: 1}
		} else {
			q = q.Norm()
		}
		return []float32{q.X, q.Y, q.Z, q.W}
	case "scale":
		s := nd.Scale
		if s == (math3d.Vec3{}) && !nd.HasMatrix {
			s = math3d.Vec3{X: 1, Y: 1, Z: 1}
		}
		return []float32{s.X, s.Y, s.Z}
	case "weights":
		if len(nd.Weights) == stride {
			return slices.Clone(nd.Weights)
		}
		if nd.Mesh >= 0 && nd.Mesh < len(doc.Meshes) && len(doc.Meshes[nd.Mesh].Weights) == stride {
			return slices.Clone(doc.Meshes[nd.Mesh].Weights)
		}
		return make([]float32, stride)
	default:
		return nil
	}
}

func channelMatchesConstant(path string, values []float32, stride int, target []float32, tol float64) bool {
	n := len(values) / stride
	for k := range n {
		if SampleDistance(path, values[k*stride:(k+1)*stride], target) > tol {
			return false
		}
	}
	return true
}

func evalDroppedChannelError(orig gltf.AnimationChannel, rest []float32, acc *errorAccumulator) {
	path := string(orig.Path)
	for k, t := range orig.Times {
		var origVal []float32
		if orig.Interpolation == gltf.InterpolationCubicSpline {
			origVal = SampleOrigChannelFlat(orig, t)
		} else {
			origVal = orig.Values[k*orig.Stride : (k+1)*orig.Stride]
		}
		recordPathError(path, SampleDistance(path, origVal, rest), acc)
	}
}

func evalChannelError(orig gltf.AnimationChannel, comp CompressedChannel, acc *errorAccumulator) {
	path := string(orig.Path)
	for k, t := range orig.Times {
		var origVal []float32
		if orig.Interpolation == gltf.InterpolationCubicSpline {
			origVal = SampleOrigChannelFlat(orig, t)
		} else {
			origVal = orig.Values[k*orig.Stride : (k+1)*orig.Stride]
		}
		compVal := EvalFlatChannel(comp.Path, comp.Interpolation, comp.Times, comp.Values, comp.Stride, t)
		recordPathError(path, SampleDistance(path, origVal, compVal), acc)
	}
}

func recordPathError(path string, err float64, acc *errorAccumulator) {
	switch path {
	case "translation":
		acc.addPos(err)
	case "rotation":
		acc.addRot(err)
	case "scale":
		acc.addScale(err)
	default:
		acc.addWeight(err)
	}
}

// compressStepIndices drops redundant consecutive STEP keys within tolerance while keeping endpoints.
func compressStepIndices(path string, values []float32, n, stride int, tol float64) []int {
	keep := []int{0}
	last := 0
	for k := 1; k < n-1; k++ {
		if SampleDistance(path, values[last*stride:(last+1)*stride], values[k*stride:(k+1)*stride]) > tol {
			keep = append(keep, k)
			last = k
		}
	}
	return append(keep, n-1)
}

// compressRDPIndices returns sorted kept keyframe indices in [a, b] via Douglas-Peucker / SLERP decimation.
func compressRDPIndices(path string, times, values []float32, stride, a, b int, tol float64) []int {
	if b <= a+1 {
		return []int{a, b}
	}
	dt := float64(times[b]) - float64(times[a])
	bestIdx := -1
	maxErr := -1.0
	for i := a + 1; i < b; i++ {
		var u float64
		if dt > 0 {
			u = (float64(times[i]) - float64(times[a])) / dt
		}
		e := segmentKeyError(path, values, stride, a, b, i, u)
		if e > maxErr {
			maxErr = e
			bestIdx = i
		}
	}
	if maxErr > tol && bestIdx > a && bestIdx < b {
		left := compressRDPIndices(path, times, values, stride, a, bestIdx, tol)
		right := compressRDPIndices(path, times, values, stride, bestIdx, b, tol)
		return append(left[:len(left)-1], right...)
	}
	return []int{a, b}
}

// segmentKeyError measures the reconstruction error of key i against linear/SLERP interpolation between keys a and b at fraction u.
func segmentKeyError(path string, values []float32, stride, a, b, i int, u float64) float64 {
	switch path {
	case "rotation":
		qa := ReadQuat64(values, a).Norm()
		qb := ReadQuat64(values, b).Norm()
		interp := QuatSlerp64(qa, qb, u)
		qi := ReadQuat64(values, i).Norm()
		return QuatAngleDeg64(qi, interp)
	case "translation", "scale":
		oa, ob, oi := a*3, b*3, i*3
		dx := float64(values[oi]) - (float64(values[oa]) + (float64(values[ob])-float64(values[oa]))*u)
		dy := float64(values[oi+1]) - (float64(values[oa+1]) + (float64(values[ob+1])-float64(values[oa+1]))*u)
		dz := float64(values[oi+2]) - (float64(values[oa+2]) + (float64(values[ob+2])-float64(values[oa+2]))*u)
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	default:
		var maxDiff float64
		oa, ob, oi := a*stride, b*stride, i*stride
		for m := range stride {
			interp := float64(values[oa+m]) + (float64(values[ob+m])-float64(values[oa+m]))*u
			d := math.Abs(float64(values[oi+m]) - interp)
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

func SampleDistance(path string, a, b []float32) float64 {
	switch path {
	case "rotation":
		return QuatAngleDeg64(ReadQuat64(a, 0).Norm(), ReadQuat64(b, 0).Norm())
	case "translation", "scale":
		dx := float64(a[0]) - float64(b[0])
		dy := float64(a[1]) - float64(b[1])
		dz := float64(a[2]) - float64(b[2])
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	default:
		var maxDiff float64
		for i := range a {
			d := math.Abs(float64(a[i]) - float64(b[i]))
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

// Double-precision quaternion helpers for numerically exact SLERP and small-angle error.
type Quat64 struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

func ReadQuat64(values []float32, k int) Quat64 {
	o := k * 4
	return Quat64{X: float64(values[o]), Y: float64(values[o+1]), Z: float64(values[o+2]), W: float64(values[o+3])}
}

func (q Quat64) Norm() Quat64 {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l == 0 {
		return Quat64{W: 1}
	}
	return Quat64{X: q.X / l, Y: q.Y / l, Z: q.Z / l, W: q.W / l}
}

func (q Quat64) Dot(o Quat64) float64 {
	return q.X*o.X + q.Y*o.Y + q.Z*o.Z + q.W*o.W
}

func (q Quat64) Neg() Quat64 {
	return Quat64{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
}

func QuatSlerp64(a, b Quat64, u float64) Quat64 {
	dot := a.Dot(b)
	if dot < 0 {
		b = b.Neg()
		dot = -dot
	}
	if dot > 0.999999 {
		return Quat64{
			X: a.X + (b.X-a.X)*u,
			Y: a.Y + (b.Y-a.Y)*u,
			Z: a.Z + (b.Z-a.Z)*u,
			W: a.W + (b.W-a.W)*u,
		}.Norm()
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1-u)*theta) / sinTheta
	wb := math.Sin(u*theta) / sinTheta
	return Quat64{
		X: a.X*wa + b.X*wb,
		Y: a.Y*wa + b.Y*wb,
		Z: a.Z*wa + b.Z*wb,
		W: a.W*wa + b.W*wb,
	}.Norm()
}

// quatAngleDeg64 returns the shortest-arc angle in degrees between two unit quaternions
// using 2 * atan2(||a-b||, ||a+b||) for full precision near zero.
func QuatAngleDeg64(a, b Quat64) float64 {
	if a.Dot(b) < 0 {
		b = b.Neg()
	}
	dm := math.Sqrt((a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) + (a.Z-b.Z)*(a.Z-b.Z) + (a.W-b.W)*(a.W-b.W))
	dp := math.Sqrt((a.X+b.X)*(a.X+b.X) + (a.Y+b.Y)*(a.Y+b.Y) + (a.Z+b.Z)*(a.Z+b.Z) + (a.W+b.W)*(a.W+b.W))
	return 2.0 * math.Atan2(dm, dp) * 180.0 / math.Pi
}

func NormalizeAndUnwrapQuats(vals []float32) {
	n := len(vals) / 4
	var prev Quat64
	for k := range n {
		q := ReadQuat64(vals, k).Norm()
		if k > 0 && prev.Dot(q) < 0 {
			q = q.Neg()
		}
		prev = q
		o := k * 4
		vals[o], vals[o+1], vals[o+2], vals[o+3] = float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)
	}
}

// repackGLBAnimations replaces the selected animations in glb, reclaiming unused animation
// bufferViews and accessors from the BIN chunk while preserving all non-animation data
// (meshes, skins, materials, images, sockets, extensions, extras) with stable indices.
func RepackGLBAnimations(glb []byte, replaced map[int]CompressedAnimation) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var oldBin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		oldBin = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}

	var (
		buffers     []map[string]json.RawMessage
		bufferViews []map[string]json.RawMessage
		accessors   []map[string]json.RawMessage
		animations  []map[string]json.RawMessage
	)
	for key, dst := range map[string]any{
		"buffers":     &buffers,
		"bufferViews": &bufferViews,
		"accessors":   &accessors,
		"animations":  &animations,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	} else if _, external := buffers[0]["uri"]; external {
		return nil, errors.New("the first buffer has a uri, so it is not the GLB's BIN chunk")
	}

	// Collect accessors and bufferViews that are referenced by anything other than replaced animations.
	keptAcc := make([]bool, len(accessors))
	keptBV := make([]bool, len(bufferViews))

	markAccessor := func(idx int) {
		if idx >= 0 && idx < len(keptAcc) {
			keptAcc[idx] = true
		}
	}
	markBV := func(idx int) {
		if idx >= 0 && idx < len(keptBV) {
			keptBV[idx] = true
		}
	}

	// 1. Meshes (attributes, indices, morph targets).
	if raw, ok := doc["meshes"]; ok {
		var meshes []struct {
			Primitives []struct {
				Attributes map[string]int   `json:"attributes"`
				Indices    *int             `json:"indices"`
				Targets    []map[string]int `json:"targets"`
			} `json:"primitives"`
		}
		if err := json.Unmarshal(raw, &meshes); err == nil {
			for _, m := range meshes {
				for _, p := range m.Primitives {
					for _, acc := range p.Attributes {
						markAccessor(acc)
					}
					if p.Indices != nil {
						markAccessor(*p.Indices)
					}
					for _, t := range p.Targets {
						for _, acc := range t {
							markAccessor(acc)
						}
					}
				}
			}
		}
	}
	// 2. Skins (inverseBindMatrices).
	if raw, ok := doc["skins"]; ok {
		var skins []struct {
			InverseBindMatrices *int `json:"inverseBindMatrices"`
		}
		if err := json.Unmarshal(raw, &skins); err == nil {
			for _, s := range skins {
				if s.InverseBindMatrices != nil {
					markAccessor(*s.InverseBindMatrices)
				}
			}
		}
	}
	// 3. Unselected animations (kept verbatim).
	for ai, rawAnim := range animations {
		if _, isReplaced := replaced[ai]; isReplaced {
			continue
		}
		if sRaw, ok := rawAnim["samplers"]; ok {
			var samplers []struct {
				Input  int `json:"input"`
				Output int `json:"output"`
			}
			if err := json.Unmarshal(sRaw, &samplers); err == nil {
				for _, s := range samplers {
					markAccessor(s.Input)
					markAccessor(s.Output)
				}
			}
		}
	}
	// 4. Conservative walk over all non-animation top-level sections for any bufferView or GPU-instancing accessor references.
	for k, raw := range doc {
		if k == "animations" || k == "accessors" || k == "bufferViews" || k == "buffers" {
			continue
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err == nil {
			CollectJSONBufferViews(tree, markBV, markAccessor)
		}
	}
	// 5. Mark bufferViews used by kept accessors (including sparse accessors).
	for i, acc := range accessors {
		if !keptAcc[i] {
			continue
		}
		if bvRaw, ok := acc["bufferView"]; ok {
			var bv int
			if err := json.Unmarshal(bvRaw, &bv); err == nil {
				markBV(bv)
			}
		}
		if spRaw, ok := acc["sparse"]; ok {
			var sp struct {
				Indices struct {
					BufferView *int `json:"bufferView"`
				} `json:"indices"`
				Values struct {
					BufferView *int `json:"bufferView"`
				} `json:"values"`
			}
			if err := json.Unmarshal(spRaw, &sp); err == nil {
				if sp.Indices.BufferView != nil {
					markBV(*sp.Indices.BufferView)
				}
				if sp.Values.BufferView != nil {
					markBV(*sp.Values.BufferView)
				}
			}
		}
	}

	// Compact BIN chunk with only kept bufferViews.
	var newBin []byte
	for i, bv := range bufferViews {
		if !keptBV[i] {
			continue
		}
		bufIdx := 0
		if raw, ok := bv["buffer"]; ok {
			_ = json.Unmarshal(raw, &bufIdx)
		}
		if bufIdx != 0 {
			continue
		}
		byteOff, byteLen := 0, 0
		if raw, ok := bv["byteOffset"]; ok {
			_ = json.Unmarshal(raw, &byteOff)
		}
		if raw, ok := bv["byteLength"]; ok {
			_ = json.Unmarshal(raw, &byteLen)
		}
		if byteOff < 0 || byteLen < 0 || byteOff+byteLen > len(oldBin) {
			return nil, fmt.Errorf("bufferView %d out of BIN bounds", i)
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		newOff := len(newBin)
		newBin = append(newBin, oldBin[byteOff:byteOff+byteLen]...)
		bv["byteOffset"], _ = json.Marshal(newOff)
	}

	// Collect reusable slots from replaced animation bufferViews and accessors.
	var freeBVs []int
	for i, kept := range keptBV {
		if !kept {
			freeBVs = append(freeBVs, i)
		}
	}
	var freeAccs []int
	for i, kept := range keptAcc {
		if !kept {
			freeAccs = append(freeAccs, i)
		}
	}

	allocBV := func(bvObj map[string]json.RawMessage) int {
		if len(freeBVs) > 0 {
			idx := freeBVs[0]
			freeBVs = freeBVs[1:]
			bufferViews[idx] = bvObj
			keptBV[idx] = true
			return idx
		}
		bufferViews = append(bufferViews, bvObj)
		keptBV = append(keptBV, true)
		return len(bufferViews) - 1
	}

	allocAcc := func(accObj map[string]json.RawMessage) int {
		if len(freeAccs) > 0 {
			idx := freeAccs[0]
			freeAccs = freeAccs[1:]
			accessors[idx] = accObj
			keptAcc[idx] = true
			return idx
		}
		accessors = append(accessors, accObj)
		keptAcc = append(keptAcc, true)
		return len(accessors) - 1
	}

	addFloatAccessor := func(values []float32, typ string, comps int, minmax bool) int {
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		off := len(newBin)
		for _, v := range values {
			newBin = binary.LittleEndian.AppendUint32(newBin, math.Float32bits(v))
		}
		bvMap := map[string]json.RawMessage{}
		bvMap["buffer"], _ = json.Marshal(0)
		bvMap["byteOffset"], _ = json.Marshal(off)
		bvMap["byteLength"], _ = json.Marshal(4 * len(values))
		bvIdx := allocBV(bvMap)

		accMap := map[string]json.RawMessage{}
		accMap["bufferView"], _ = json.Marshal(bvIdx)
		accMap["componentType"], _ = json.Marshal(5126)
		accMap["count"], _ = json.Marshal(len(values) / comps)
		accMap["type"], _ = json.Marshal(typ)
		if minmax && len(values) > 0 {
			lo, hi := values[0], values[0]
			for _, v := range values[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			accMap["min"], _ = json.Marshal([]float32{lo})
			accMap["max"], _ = json.Marshal([]float32{hi})
		}
		return allocAcc(accMap)
	}

	// Deduplicate shared timestamp accessors across all compressed channels.
	timeCache := make(map[string]int)
	getTimeAccessor := func(times []float32) int {
		buf := make([]byte, len(times)*4)
		for i, t := range times {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(t))
		}
		key := string(buf)
		if idx, ok := timeCache[key]; ok {
			return idx
		}
		idx := addFloatAccessor(times, "SCALAR", 1, true)
		timeCache[key] = idx
		return idx
	}

	type gltfSampler struct {
		Input         int    `json:"input"`
		Output        int    `json:"output"`
		Interpolation string `json:"interpolation"`
	}
	type gltfTarget struct {
		Node int    `json:"node"`
		Path string `json:"path"`
	}
	type gltfChannel struct {
		Sampler int        `json:"sampler"`
		Target  gltfTarget `json:"target"`
	}

	// Rewrite each replaced animation in deterministic index order, preserving extras and extensions.
	var pointers AsliceSourcePointers
	for ai := range animations {
		comp, ok := replaced[ai]
		if !ok {
			continue
		}
		// The rewrite keeps the clip's timing, so its pointer channels stay as they are.
		ptrs, err := pointers.of(glb, ai)
		if err != nil {
			return nil, fmt.Errorf("pointer channels: %w", err)
		}
		samplers := make([]gltfSampler, 0, len(comp.Channels))
		channels := make([]gltfChannel, 0, len(comp.Channels))
		for _, ch := range comp.Channels {
			inputAcc := getTimeAccessor(ch.Times)
			typ, comps := "VEC3", 3
			switch ch.Path {
			case "translation", "scale":
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			outputAcc := addFloatAccessor(ch.Values, typ, comps, false)
			samplers = append(samplers, gltfSampler{
				Input:         inputAcc,
				Output:        outputAcc,
				Interpolation: ch.Interpolation,
			})
			channels = append(channels, gltfChannel{
				Sampler: len(samplers) - 1,
				Target:  gltfTarget{Node: ch.Node, Path: ch.Path},
			})
		}
		animations[ai]["samplers"], animations[ai]["channels"] = MarshalWithPointers(samplers, channels, ptrs, getTimeAccessor, addFloatAccessor)
	}

	// Trim trailing unused accessors and bufferViews so the JSON table shrinks cleanly.
	for len(accessors) > 0 && !keptAcc[len(accessors)-1] {
		accessors = accessors[:len(accessors)-1]
		keptAcc = keptAcc[:len(keptAcc)-1]
	}
	for len(bufferViews) > 0 && !keptBV[len(bufferViews)-1] {
		bufferViews = bufferViews[:len(bufferViews)-1]
		keptBV = keptBV[:len(keptBV)-1]
	}
	// If any freed slots remain in the middle (before a kept non-animation slot), keep them spec-valid
	// with a shared 4-byte zero payload so no non-animation indices ever shift.
	var dummyBV = -1
	ensureDummyBV := func() int {
		if dummyBV >= 0 {
			return dummyBV
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		off := len(newBin)
		newBin = append(newBin, 0, 0, 0, 0)
		bvMap := map[string]json.RawMessage{}
		bvMap["buffer"], _ = json.Marshal(0)
		bvMap["byteOffset"], _ = json.Marshal(off)
		bvMap["byteLength"], _ = json.Marshal(4)
		bufferViews = append(bufferViews, bvMap)
		keptBV = append(keptBV, true)
		dummyBV = len(bufferViews) - 1
		return dummyBV
	}
	for i := range keptBV {
		if !keptBV[i] {
			bvMap := map[string]json.RawMessage{}
			bvMap["buffer"], _ = json.Marshal(0)
			bvMap["byteOffset"], _ = json.Marshal(0)
			bvMap["byteLength"], _ = json.Marshal(min(4, len(newBin)))
			bufferViews[i] = bvMap
		}
	}
	for i := range keptAcc {
		if !keptAcc[i] {
			bvIdx := ensureDummyBV()
			accMap := map[string]json.RawMessage{}
			accMap["bufferView"], _ = json.Marshal(bvIdx)
			accMap["componentType"], _ = json.Marshal(5126)
			accMap["count"], _ = json.Marshal(1)
			accMap["type"], _ = json.Marshal("SCALAR")
			accessors[i] = accMap
		}
	}

	buffers[0]["byteLength"], _ = json.Marshal(len(newBin))
	for key, v := range map[string]any{
		"buffers":     buffers,
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"animations":  animations,
	} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return PackAnimGLB(jb, newBin), nil
}

// collectJSONBufferViews recursively walks arbitrary glTF JSON structures outside animations/accessors/bufferViews
// to mark any "bufferView" integer references (images, Draco, custom extensions) and EXT_mesh_gpu_instancing accessors.
func CollectJSONBufferViews(v any, markBV, markAcc func(int)) {
	switch x := v.(type) {
	case map[string]any:
		if bv, ok := x["bufferView"].(float64); ok {
			markBV(int(bv))
		}
		if ext, ok := x["EXT_mesh_gpu_instancing"].(map[string]any); ok {
			if attrs, ok := ext["attributes"].(map[string]any); ok {
				for _, av := range attrs {
					if idx, ok := av.(float64); ok {
						markAcc(int(idx))
					}
				}
			}
		}
		for _, child := range x {
			CollectJSONBufferViews(child, markBV, markAcc)
		}
	case []any:
		for _, child := range x {
			CollectJSONBufferViews(child, markBV, markAcc)
		}
	}
}

func PackAnimGLB(jsonBytes, binBytes []byte) []byte {
	jPad := (4 - len(jsonBytes)%4) % 4
	bPad := (4 - len(binBytes)%4) % 4
	jLen := len(jsonBytes) + jPad
	bLen := len(binBytes) + bPad
	total := 12 + 8 + jLen
	if len(binBytes) > 0 {
		total += 8 + bLen
	}
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(ch[4:8], 0x4E4F534A)
	out = append(out, ch[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}
	if len(binBytes) > 0 {
		binary.LittleEndian.PutUint32(ch[0:4], uint32(bLen))
		binary.LittleEndian.PutUint32(ch[4:8], 0x004E4942)
		out = append(out, ch[:]...)
		out = append(out, binBytes...)
		for range bPad {
			out = append(out, 0x00)
		}
	}
	return out
}
