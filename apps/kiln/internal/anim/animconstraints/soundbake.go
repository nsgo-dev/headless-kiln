package animconstraints

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"go.yaml.in/yaml/v3"
)

// Defaults of kiln audiobake -signal band, as Blender's Sound to Samples operator.
const (
	DefaultSoundClip            = "sound"
	DefaultSoundFPS             = 30
	DefaultSoundHighFreq        = 100000.0
	DefaultSoundAttack          = 0.005
	DefaultSoundRelease         = 0.2
	DefaultSoundSquareThreshold = 0.1
	MaxSoundBands               = 64
	// soundBandFloorHz is the lowest band edge -bands uses when the low cut is 0, since log spacing needs a positive start.
	soundBandFloorHz = 20.0
)

// ErrSoundTarget marks a target that does not name a channel of the model.
var ErrSoundTarget = errors.New("sound target")

// SoundMap maps the envelope (0 silent, 1 full scale) linearly onto Target, so 0 writes Min and 1 writes Max.
type SoundMap struct {
	Target string  `json:"target"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

// SoundBakeOptions are the parameters of Blender's Sound to Samples and where the keys go.
type SoundBakeOptions struct {
	// Clip is written in place when the model has it, else appended.
	Clip string
	FPS  int
	// Start and End select seconds of the audio (End 0 is its end); the first key is at clip time 0.
	Start, End           float64
	LowFreq, HighFreq    float64
	Attack, Release      float64
	Threshold            float64
	Square               bool
	SquareThreshold      float64
	Accumulate, Additive bool
	// Bands above 1 split LowFreq..HighFreq into log-spaced bands, band i driving the i-th node, in name order, each target's glob matches.
	Bands int
	// Normalize scales each band so its loudest key is 1.
	Normalize bool
	Maps      []SoundMap
}

// SoundTargetReport is one driven channel.
type SoundTargetReport struct {
	Node    string  `json:"node"`
	Channel string  `json:"channel"`
	Band    int     `json:"band"`
	LowHz   float64 `json:"lowHz"`
	HighHz  float64 `json:"highHz"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// SoundBakeReport describes a bake.
type SoundBakeReport struct {
	Clip            string              `json:"clip"`
	Created         bool                `json:"created"`
	FPS             int                 `json:"fps"`
	Keys            int                 `json:"keys"`
	Duration        float64             `json:"durationSeconds"`
	SampleRate      int                 `json:"sampleRate"`
	AudioChannels   int                 `json:"audioChannels"`
	AudioSeconds    float64             `json:"audioSeconds"`
	Targets         []SoundTargetReport `json:"targets"`
	Channels        []string            `json:"channels"`
	TotalAnimations int                 `json:"totalAnimations"`
}

// ParseSoundMap parses "target=Bar*/scale.y, min=1, max=4"; min defaults to 0 and max to 1.
func ParseSoundMap(rule string) (SoundMap, error) {
	m := SoundMap{Max: 1}
	for part := range strings.SplitSeq(rule, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok {
			return m, fmt.Errorf("%q: want key=value", part)
		}
		switch k {
		case "target":
			m.Target = v
		case "min", "max":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return m, fmt.Errorf("%s=%q is not a finite number", k, v)
			}
			if k == "min" {
				m.Min = f
			} else {
				m.Max = f
			}
		default:
			return m, fmt.Errorf("unknown key %q (want target, min or max)", k)
		}
	}
	if m.Target == "" {
		return m, errors.New("missing target=<node>/<channel>")
	}
	return m, m.Check()
}

// soundMapEntry is one item of a sound map file, whose min and max may be left out.
type soundMapEntry struct {
	Target string   `yaml:"target"`
	Min    *float64 `yaml:"min"`
	Max    *float64 `yaml:"max"`
}

// ParseSoundMapYAML parses a YAML or JSON list of {target, min, max}.
func ParseSoundMapYAML(data []byte) ([]SoundMap, error) {
	var raw []soundMapEntry
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("no targets")
	}
	out := make([]SoundMap, len(raw))
	for i, r := range raw {
		out[i] = SoundMap{Target: r.Target, Max: 1}
		if r.Min != nil {
			out[i].Min = *r.Min
		}
		if r.Max != nil {
			out[i].Max = *r.Max
		}
		if err := out[i].Check(); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return out, nil
}

func (m SoundMap) Check() error {
	if _, _, err := parseSoundTarget(m.Target); err != nil {
		return err
	}
	if math.IsNaN(m.Min) || math.IsInf(m.Min, 0) || math.IsNaN(m.Max) || math.IsInf(m.Max, 0) {
		return fmt.Errorf("%s: min and max must be finite", m.Target)
	}
	return nil
}

// sndChannel is a parsed target channel: kind 't', 'r', 's' or 'm' with an axis or a morph target name.
type sndChannel struct {
	Kind  byte   `json:"-" yaml:"-" xml:"-"`
	Axis  int    `json:"-" yaml:"-" xml:"-"`
	Morph string `json:"-" yaml:"-" xml:"-"`
}

func parseSoundTarget(s string) (string, sndChannel, error) {
	node, ch, err := animrootmotion.SplitNodeChannel(s)
	if err != nil {
		return "", sndChannel{}, err
	}
	if name, ok := strings.CutPrefix(ch, "morph:"); ok {
		if name = strings.TrimSpace(name); name == "" {
			return "", sndChannel{}, fmt.Errorf("%q: morph:<name> needs a target name", s)
		}
		return node, sndChannel{Kind: 'm', Morph: name}, nil
	}
	prop, axis, ok := strings.Cut(strings.ToLower(ch), ".")
	ax := strings.Index("xyz", axis)
	kinds := map[string]byte{"translation": 't', "rotation": 'r', "scale": 's'}
	if !ok || len(axis) != 1 || ax < 0 || kinds[prop] == 0 {
		return "", sndChannel{}, fmt.Errorf("%q: channel %q is not translation.x|y|z, rotation.x|y|z (degrees), scale.x|y|z or morph:<name>", s, ch)
	}
	if _, err := path.Match(node, ""); err != nil {
		return "", sndChannel{}, fmt.Errorf("%q: node glob: %w", s, err)
	}
	return node, sndChannel{Kind: kinds[prop], Axis: ax}, nil
}

func (c sndChannel) path() gltf.TargetPath {
	switch c.Kind {
	case 't':
		return gltf.PathTranslation
	case 'r':
		return gltf.PathRotation
	case 's':
		return gltf.PathScale
	}
	return gltf.PathWeights
}

// sndBinding is one target channel of one node, fed by one band.
type sndBinding struct {
	node, morph int
	ch          sndChannel
	band        int
	lo, hi      float64
	channel     string
	// from and to are the requested output range; seenLo and seenHi the range written.
	from, to       float64
	seenLo, seenHi float64
}

// sndResolveNodes returns the nodes spec names: every named node matching a glob in natural name order, else the one node drvResolveNode finds.
func sndResolveNodes(doc *gltf.Document, spec string) ([]int, error) {
	if !strings.ContainsAny(spec, "*?[") {
		i, err := animrootmotion.DrvResolveNode(doc, spec)
		if err != nil {
			return nil, err
		}
		return []int{i}, nil
	}
	var out []int
	for i, n := range doc.Nodes {
		if ok, _ := path.Match(spec, n.Name); ok && n.Name != "" {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no node matches %q", spec)
	}
	slices.SortStableFunc(out, func(a, b int) int { return NaturalCompare(doc.Nodes[a].Name, doc.Nodes[b].Name) })
	return out, nil
}

// NaturalCompare orders names with their digit runs compared as numbers, so Bar2 sorts before Bar10.
func NaturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digitPrefix(a), digitPrefix(b)
		if da > 0 && db > 0 {
			x, y := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := len(x) - len(y); c != 0 {
				return c
			}
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return int(a[0]) - int(b[0])
		}
		a, b = a[1:], b[1:]
	}
	return len(a) - len(b)
}

func digitPrefix(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// BakeSoundFile reads the .glb at in and the .wav at wav, bakes the sound into the clip and writes the result to out atomically.
func BakeSoundFile(in, wav, out string, o SoundBakeOptions) (SoundBakeReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return SoundBakeReport{}, err
	}
	data, err := os.ReadFile(wav)
	if err != nil {
		return SoundBakeReport{}, err
	}
	pcm, err := sound.DecodePCM(data)
	if err != nil {
		return SoundBakeReport{}, err
	}
	res, rep, err := BakeSound(glb, pcm, o)
	if err != nil {
		return rep, err
	}
	return rep, animrootmotion.ManmWriteFileAtomic(out, res)
}

// BakeSound is Blender's Sound to Samples: it band-passes pcm, follows its envelope, optionally accumulates and gates it, samples it at o.FPS and keys o.Maps into the clip o.Clip of glb, keeping its other channels, clips and data.
func BakeSound(glb []byte, pcm sound.PCM, o SoundBakeOptions) ([]byte, SoundBakeReport, error) {
	rep := SoundBakeReport{Clip: o.Clip, FPS: o.FPS, SampleRate: pcm.SampleRate, AudioChannels: pcm.Channels}
	if o.Clip == "" {
		rep.Clip = DefaultSoundClip
	}
	frames := pcm.Frames()
	if frames == 0 || pcm.SampleRate <= 0 {
		return nil, rep, errors.New("the sound has no samples")
	}
	if len(o.Maps) == 0 {
		return nil, rep, errors.New("no targets")
	}
	if o.FPS < 1 {
		return nil, rep, fmt.Errorf("fps must be >= 1, got %d", o.FPS)
	}
	if o.LowFreq < 0 || o.HighFreq <= o.LowFreq {
		return nil, rep, fmt.Errorf("want 0 <= low frequency < high frequency, got %g and %g Hz", o.LowFreq, o.HighFreq)
	}
	bands := max(o.Bands, 1)
	if bands > MaxSoundBands {
		return nil, rep, fmt.Errorf("bands must be at most %d, got %d", MaxSoundBands, bands)
	}
	sr := float64(pcm.SampleRate)
	rep.AudioSeconds = animcore.R6(float64(frames) / sr)
	end := o.End
	if end <= 0 || end > rep.AudioSeconds {
		end = rep.AudioSeconds
	}
	if o.Start < 0 || o.Start >= end {
		return nil, rep, fmt.Errorf("start %g s must lie in the sound's 0..%g s", o.Start, end)
	}
	keys := max(1, scenecore2.FramesCovering(end-o.Start, float64(o.FPS)))

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	ai := animcore.FindAnimationIndex(doc, rep.Clip)
	rep.Created = ai < 0

	edges := soundBandEdges(o.LowFreq, min(o.HighFreq, sr/2), bands)
	var binds []sndBinding
	for _, m := range o.Maps {
		spec, ch, err := parseSoundTarget(m.Target)
		if err != nil {
			return nil, rep, err
		}
		nodes, err := sndResolveNodes(doc, spec)
		if err != nil {
			return nil, rep, fmt.Errorf("%w %q: %w", ErrSoundTarget, m.Target, err)
		}
		if bands > 1 && len(nodes) != bands {
			return nil, rep, fmt.Errorf("%w %q: matches %d nodes, want one per band (%d)", ErrSoundTarget, m.Target, len(nodes), bands)
		}
		for k, n := range nodes {
			b, err := sndBindNode(doc, m.Target, ch, n, m.Min, m.Max)
			if err != nil {
				return nil, rep, err
			}
			if bands > 1 {
				b.band = k
			}
			b.lo, b.hi = edges[b.band], edges[b.band+1]
			binds = append(binds, b)
		}
	}

	mono := SoundMono(pcm)
	env := make([][]float64, bands)
	for b := range bands {
		env[b] = soundEnvelopeKeys(mono, pcm.SampleRate, edges[b], edges[b+1], o, keys)
	}

	times := make([]float64, keys)
	for k := range times {
		times[k] = float64(k) / float64(o.FPS)
	}
	interp := "LINEAR"
	if o.Square {
		interp = "STEP"
	}
	out, channels, total, _, err := sndKeyClip(glb, doc, ai, rep.Clip, binds, times, interp, func(b *sndBinding, k int) float64 {
		return b.from + (b.to-b.from)*env[b.band][k]
	})
	if err != nil {
		return nil, rep, err
	}

	rep.Keys, rep.Duration, rep.TotalAnimations, rep.Channels = keys, animcore.R6(times[keys-1]), total, channels
	for _, b := range binds {
		rep.Targets = append(rep.Targets, SoundTargetReport{
			Node: animcore.AprpNodeDisplayName(doc, b.node), Channel: b.channel, Band: b.band,
			LowHz: animcore.R6(b.lo), HighHz: animcore.R6(b.hi), Min: animcore.R6(b.seenLo), Max: animcore.R6(b.seenHi),
		})
	}
	return out, rep, nil
}

// sndBindNode binds the channel ch of node n, named by target, to the output range from..to.
func sndBindNode(doc *gltf.Document, target string, ch sndChannel, n int, from, to float64) (sndBinding, error) {
	b := sndBinding{node: n, morph: -1, ch: ch, from: from, to: to, seenLo: math.Inf(1), seenHi: math.Inf(-1)}
	if ch.Kind == 'm' {
		var err error
		if b.morph, err = animrootmotion.DrvResolveMorph(doc, n, ch.Morph); err != nil {
			return b, fmt.Errorf("%w %q: %w", ErrSoundTarget, target, err)
		}
		b.channel = "morph:" + ch.Morph
		return b, nil
	}
	if doc.Nodes[n].MatrixNotTRS {
		return b, fmt.Errorf("%w %q: node %q has a matrix that is not a translation, rotation and scale", ErrSoundTarget, target, animcore.AprpNodeDisplayName(doc, n))
	}
	_, c, _ := animrootmotion.SplitNodeChannel(target)
	b.channel = strings.ToLower(c)
	return b, nil
}

// sndKeyClip keys binds at times into the clip ai of glb (doc), or a new clip named name when ai < 0, with value giving a binding's value at key k, and keeps the clip's other node channels, the other clips and the rest of the file. It returns the file, the driven node channels, the number of clips and a note for each KHR_animation_pointer channel of the rewritten clip that was dropped.
func sndKeyClip(glb []byte, doc *gltf.Document, ai int, name string, binds []sndBinding, times []float64, interp string, value func(b *sndBinding, k int) float64) ([]byte, []string, int, []string, error) {
	keys := len(times)
	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	for _, b := range binds {
		if k := (key{b.node, b.ch.path()}); !slices.Contains(driven, k) {
			driven = append(driven, k)
		}
	}
	values := make([][]float32, len(driven))

	pose := animrootmotion.NewDrvPose(doc)
	var src gltf.Animation
	if ai >= 0 {
		src = doc.Animations[ai]
	}
	for k, t := range times {
		pose.Reset()
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, float32(t)))
		}
		for i := range binds {
			b := &binds[i]
			v := value(b, k)
			b.seenLo, b.seenHi = min(b.seenLo, v), max(b.seenHi, v)
			n := b.node
			switch b.ch.Kind {
			case 'm':
				pose.W[n][b.morph] = v
			case 't':
				pose.T[n][b.ch.Axis] = v
			case 's':
				pose.S[n][b.ch.Axis] = v
			case 'r':
				pose.R[n] = animrootmotion.QuatMul64(pose.R[n], animrootmotion.AxisQuat(b.ch.Axis, v*math.Pi/180)).Norm()
			}
		}
		for i, d := range driven {
			values[i] = append(values[i], pose.Get(d.node, d.path)...)
		}
	}

	clip := animcore.AsliceClip{Name: name}
	written := make([]bool, len(driven))
	newChannel := func(i int) animcore.AsliceChannel {
		ch := animcore.AsliceChannel{Node: driven[i].node, Path: string(driven[i].path), Interpolation: interp, Values: values[i], Stride: len(values[i]) / keys}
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
	if ai >= 0 {
		entries[ai] = animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip}
	} else {
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clip})
	}
	out, notes, err := animslice.AsliceRepackGLBNotes(glb, entries)
	if err != nil {
		return nil, nil, 0, nil, fmt.Errorf("repack glb: %w", err)
	}
	channels := make([]string, len(driven))
	for i, d := range driven {
		channels[i] = animcore.AprpNodeDisplayName(doc, d.node) + "/" + string(d.path)
	}
	return out, channels, len(entries), notes, nil
}

// soundBandEdges returns bands+1 edges: lo and hi for one band, else log-spaced from lo (or soundBandFloorHz when lo is 0) to hi.
func soundBandEdges(lo, hi float64, bands int) []float64 {
	if bands <= 1 {
		return []float64{lo, hi}
	}
	start := lo
	if start <= 0 {
		start = min(soundBandFloorHz, hi/2)
	}
	edges := make([]float64, bands+1)
	for i := range edges {
		edges[i] = start * math.Pow(hi/start, float64(i)/float64(bands))
	}
	edges[bands] = hi
	return edges
}

// SoundMono averages the channels of pcm.
func SoundMono(pcm sound.PCM) []float64 {
	n, c := pcm.Frames(), pcm.Channels
	out := make([]float64, n)
	for i := range n {
		var s float64
		for j := range c {
			s += pcm.Samples[i*c+j]
		}
		out[i] = s / float64(c)
	}
	return out
}

// soundEnvelopeKeys runs Blender's chain on a copy of mono: high-pass at lo and low-pass at hi (each a fourth-order cascade of two RBJ biquads), envelope follower, accumulator, square gate; then it picks the sample nearest each of keys frame times from o.Start and normalizes them when asked.
func soundEnvelopeKeys(mono []float64, rate int, lo, hi float64, o SoundBakeOptions, keys int) []float64 {
	s := slices.Clone(mono)
	var chain []sound.BusEffect
	if lo > 0 {
		chain = append(chain, sound.HighPass(lo, 0), sound.HighPass(lo, 0))
	}
	if hi < float64(rate)/2 {
		chain = append(chain, sound.LowPass(hi, 0), sound.LowPass(hi, 0))
	}
	sound.ProcessSamples(s, rate, 1, chain...)

	// The follower reaches 90% of a step within attack seconds and falls to 10% within release, as audaspace's EnvelopeReader.
	coef := func(sec float64) float64 {
		if sec <= 0 {
			return 0
		}
		return math.Pow(0.1, 1/(float64(rate)*sec))
	}
	ca, cr := coef(o.Attack), coef(o.Release)
	var y float64
	for i, x := range s {
		v := math.Abs(x)
		if v < o.Threshold {
			v = 0
		}
		c := cr
		if v > y {
			c = ca
		}
		y = v + c*(y-v)
		s[i] = y
	}
	if o.Accumulate {
		var acc, last float64
		for i, in := range s {
			if o.Additive {
				acc += in - last
			}
			if in > last {
				acc += in - last
			}
			last = in
			s[i] = acc
		}
	}
	if o.Square {
		for i, v := range s {
			switch {
			case v >= o.SquareThreshold:
				s[i] = 1
			case v <= -o.SquareThreshold:
				s[i] = -1
			default:
				s[i] = 0
			}
		}
	}

	out := make([]float64, keys)
	var peak float64
	for k := range out {
		i := int(math.Round((o.Start + float64(k)/float64(o.FPS)) * float64(rate)))
		out[k] = s[min(max(i, 0), len(s)-1)]
		peak = max(peak, math.Abs(out[k]))
	}
	if o.Normalize && peak > 0 {
		for k := range out {
			out[k] /= peak
		}
	}
	return out
}
