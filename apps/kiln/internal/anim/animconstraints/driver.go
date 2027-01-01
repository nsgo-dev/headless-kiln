package animconstraints

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// DriverOptions configures ApplyDrivers.
type DriverOptions struct {
	// Clip names the clip to sample and write, by name or 0-based index; empty selects the only clip, and fails on a model of several.
	Clip string
	// FPS samples the clip at this rate; 0 samples at its key times.
	FPS int
	// Drivers are evaluated in order, after the RBF drivers; ApplyDriversFile uses the drivers and RBF drivers stored in the file when both are empty.
	Drivers []animrootmotion.Driver
	// RBF are RBF pose drivers, evaluated in order before Drivers, each adding its outputs to the posed channels.
	RBF []RBFDriver
	// PoseClips also writes each RBF driver's poses clip (see AddRBFPoseClips).
	PoseClips bool
	// Export also stores the drivers in the target nodes' extras.kiln_drivers (see ExportDrivers), and NoBake leaves the clip as it is.
	Export, NoBake bool
}

// DriverReport summarizes ApplyDrivers.
type DriverReport struct {
	Clip     string                        `json:"clip"`
	Duration float64                       `json:"durationSeconds"`
	Frames   int                           `json:"frames"`
	Outputs  []animrootmotion.DriverOutput `json:"outputs"`
	// Channels are the glTF channels rewritten, as node/path.
	Channels        []string `json:"channels"`
	TotalAnimations int      `json:"totalAnimations"`
	// Exported is what Export stored, in evaluation order, stored drivers kept beside the new ones included.
	Exported *animrootmotion.DriverExport `json:"exported,omitempty"`
	// RBF reports each RBF driver baked, and RBFExported what Export stored of them.
	RBF         []RBFReport `json:"rbf,omitempty"`
	RBFExported *RBFExport  `json:"rbfExported,omitempty"`
	// PoseClips names the poses clips written.
	PoseClips []string `json:"poseClips,omitempty"`
}

// ApplyDriversFile reads the .glb at in, bakes o.Drivers (or the drivers it stores) into its clip unless o.NoBake, stores them in its node extras with o.Export, and writes the result to out atomically.
func ApplyDriversFile(in, out string, o DriverOptions) (DriverReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return DriverReport{}, err
	}
	if len(o.Drivers) == 0 && len(o.RBF) == 0 {
		if o.Drivers, err = animrootmotion.ReadDrivers(glb); err != nil {
			return DriverReport{}, err
		}
		if o.RBF, err = ReadRBF(glb); err != nil {
			return DriverReport{}, err
		}
		if len(o.Drivers) == 0 && len(o.RBF) == 0 {
			return DriverReport{}, fmt.Errorf("no drivers given and %s stores none in extras.%s or extras.%s", in, animrootmotion.DriverExtrasKey, RBFExtrasKey)
		}
	}
	if o.NoBake && !o.Export && !o.PoseClips {
		return DriverReport{}, errors.New("nothing to do: NoBake without Export or PoseClips")
	}
	res, rep := glb, DriverReport{}
	if !o.NoBake {
		if res, rep, err = ApplyDrivers(glb, o); err != nil {
			return rep, err
		}
	}
	if o.Export && len(o.Drivers) > 0 {
		var exp animrootmotion.DriverExport
		if res, exp, err = animrootmotion.ExportDrivers(res, o.Drivers); err != nil {
			return rep, err
		}
		rep.Exported = &exp
	}
	if o.Export && len(o.RBF) > 0 {
		var exp RBFExport
		if res, exp, err = ExportRBF(res, o.RBF); err != nil {
			return rep, err
		}
		rep.RBFExported = &exp
	}
	if o.PoseClips && len(o.RBF) > 0 {
		if res, rep.PoseClips, err = AddRBFPoseClips(res, o.RBF); err != nil {
			return rep, err
		}
	}
	return rep, animrootmotion.ManmWriteFileAtomic(out, res)
}

// ApplyDrivers samples the clip of glb at its key times (or o.FPS), evaluates o.Drivers in order on each sample, each seeing the values the ones before it wrote, and rewrites the driven channels of the clip; its other channels, clips and data are kept.
func ApplyDrivers(glb []byte, o DriverOptions) ([]byte, DriverReport, error) {
	var rep DriverReport
	if len(o.Drivers) == 0 && len(o.RBF) == 0 {
		return nil, rep, errors.New("no drivers")
	}
	if o.FPS < 0 {
		return nil, rep, fmt.Errorf("fps must be >= 0, got %d", o.FPS)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("the model has no animation clip to drive; add one first (for example with kiln morphanim or kiln animprop)")
	}
	ai, err := animcore.OneClip(doc, o.Clip)
	if err != nil {
		return nil, rep, err
	}
	src := doc.Animations[ai]
	rep.Clip = src.Name

	drivers := make([]animrootmotion.DrvResolved, len(o.Drivers))
	for i, d := range o.Drivers {
		if drivers[i], err = animrootmotion.DrvResolve(doc, d); err != nil {
			return nil, rep, fmt.Errorf("drivers[%d]: %w", i, err)
		}
	}
	rbfs := make([]rbfResolved, len(o.RBF))
	for i, d := range o.RBF {
		if rbfs[i], err = rbfResolve(doc, d); err != nil {
			return nil, rep, fmt.Errorf("rbf[%d] (%s): %w", i, d.Name, err)
		}
	}

	dur := animcore.AsliceAnimDuration(src)
	var times []float64
	if o.FPS > 0 {
		times = animcore.FrameTimes(dur, o.FPS)
	} else {
		for _, ch := range src.Channels {
			for _, t := range ch.Times {
				times = append(times, float64(t))
			}
		}
		slices.Sort(times)
		times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })
	}
	if len(times) == 0 {
		times = []float64{0}
	}

	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	for _, r := range rbfs {
		for _, d := range r.outputs {
			if k := (key{d.Node, animrootmotion.DrvPath(d.Ch)}); !slices.Contains(driven, k) {
				driven = append(driven, k)
			}
		}
	}
	for _, d := range drivers {
		k := key{d.Node, animrootmotion.DrvPath(d.Ch)}
		if !slices.Contains(driven, k) {
			driven = append(driven, k)
		}
	}
	values := make([][]float32, len(driven))

	pose := animrootmotion.NewDrvPose(doc)
	for _, t := range times {
		pose.Reset()
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, float32(t)))
		}
		for i := range rbfs {
			rbfs[i].Apply(pose)
		}
		for i := range drivers {
			d := &drivers[i]
			v, err := pose.Evaluate(d)
			if err != nil {
				return nil, rep, fmt.Errorf("drivers[%d] (%s/%s) at %.4g s: %w", i, d.Src.Target.Node, d.Src.Target.Channel, t, err)
			}
			pose.Write(d, v)
			d.Lo, d.Hi = min(d.Lo, v), max(d.Hi, v)
		}
		for i, k := range driven {
			values[i] = append(values[i], pose.Get(k.node, k.path)...)
		}
	}

	clip := animcore.AsliceClip{Name: src.Name}
	written := make([]bool, len(driven))
	newChannel := func(i int) animcore.AsliceChannel {
		ch := animcore.AsliceChannel{Node: driven[i].node, Path: string(driven[i].path), Interpolation: "LINEAR", Values: values[i], Stride: len(values[i]) / len(times)}
		for _, t := range times {
			ch.Times = append(ch.Times, float32(t))
		}
		if driven[i].path == gltf.PathRotation {
			animcore.NormalizeAndUnwrapQuats(ch.Values)
		}
		written[i] = true
		return ch
	}
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if i := slices.Index(driven, key{ch.TargetNode, ch.Path}); i >= 0 {
			if !written[i] {
				clip.Channels = append(clip.Channels, newChannel(i))
			}
			continue
		}
		clip.Channels = append(clip.Channels, animcore.AsliceChannel{
			Node: ch.TargetNode, Path: string(ch.Path), Interpolation: string(ch.Interpolation),
			Times: slices.Clone(ch.Times), Values: slices.Clone(ch.Values), Stride: ch.Stride,
		})
	}
	for i := range driven {
		if !written[i] {
			clip.Channels = append(clip.Channels, newChannel(i))
		}
	}

	entries := make([]animcore.AsliceAnimEntry, len(doc.Animations))
	for i := range doc.Animations {
		entries[i] = animcore.AsliceAnimEntry{KeepIndex: i, ExtrasFrom: -1}
	}
	entries[ai] = animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip}
	out, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("repack glb: %w", err)
	}

	rep.Duration, rep.Frames, rep.TotalAnimations = animcore.R6(dur), len(times), len(doc.Animations)
	for _, d := range drivers {
		rep.Outputs = append(rep.Outputs, animrootmotion.DriverOutput{Node: animcore.AprpNodeDisplayName(doc, d.Node), Channel: d.Src.Target.Channel, Min: animcore.R6(d.Lo), Max: animcore.R6(d.Hi)})
	}
	for i := range rbfs {
		rep.RBF = append(rep.RBF, rbfs[i].Report(doc))
	}
	for _, k := range driven {
		rep.Channels = append(rep.Channels, animcore.AprpNodeDisplayName(doc, k.node)+"/"+string(k.path))
	}
	return out, rep, nil
}
