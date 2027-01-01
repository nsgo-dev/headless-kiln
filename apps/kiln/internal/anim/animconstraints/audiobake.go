package animconstraints

import (
	"errors"
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Defaults of kiln audiobake.
const (
	DefaultAudioClip           = "audio"
	DefaultAudioFPS            = 30
	DefaultAudioAttack         = 0.01
	DefaultAudioRelease        = 0.15
	DefaultAudioOnsetThreshold = 0.1
	DefaultAudioMinGap         = 0.08
	DefaultAudioLowHz          = 250.0
	DefaultAudioHighHz         = 4000.0
	// audioWindowSeconds sizes the analysis window: the power of two nearest 23 ms of samples, 1024 at 44.1 and 48 kHz, hopped by a quarter of it.
	audioWindowSeconds = 0.023
	// audioFluxGain compresses magnitudes as log(1 + gain*|X|) before the flux, so a quiet hit counts next to a loud one.
	audioFluxGain = 100.0
	// audioPeakSeconds is how far either side an onset must be the flux's largest value; audioMeanSeconds how far the adaptive threshold's mean reaches.
	audioPeakSeconds = 0.03
	audioMeanSeconds = 0.1
)

// Audio signals kiln audiobake can key.
const (
	AudioSignalEnvelope = "envelope"
	AudioSignalOnset    = "onset"
	AudioSignalLow      = "low"
	AudioSignalMid      = "mid"
	AudioSignalHigh     = "high"
	// AudioSignalBand is the amplitude of a frequency range at full scale, which BakeSound follows rather than an AudioAnalysis.
	AudioSignalBand = "band"
)

// AudioSignals lists the signals an AudioAnalysis holds in the order the CLI documents them.
var AudioSignals = []string{AudioSignalEnvelope, AudioSignalOnset, AudioSignalLow, AudioSignalMid, AudioSignalHigh}

// AudioAnalysisOptions tune AnalyzeAudio.
type AudioAnalysisOptions struct {
	// Attack and Release are the seconds the envelope and bands take to rise to 90% of a step and fall to 10% after it; Release is also how long an onset pulse takes to fall to 10%.
	Attack, Release float64
	// OnsetThreshold is how far above the local mean, as a fraction of the loudest flux, a peak must reach to be an onset.
	OnsetThreshold float64
	// MinGap is the shortest time in seconds between two onsets.
	MinGap float64
	// LowHz and HighHz split the spectrum into the low, mid and high bands.
	LowHz, HighHz float64
}

// AudioOnset is one detected onset.
type AudioOnset struct {
	Time float64 `json:"time"`
	// Strength is the spectral flux at the onset, 1 for the strongest of the sound.
	Strength float64 `json:"strength"`
}

// AudioAnalysis is a sound's signals on a grid of frames Hop samples apart, frame i centred on sample i*Hop. Each signal is scaled so its largest value is 1.
type AudioAnalysis struct {
	SampleRate int
	Samples    int
	Window     int
	Hop        int
	Release    float64
	// Envelope is the RMS level, Low, Mid and High the band amplitudes, all smoothed by Attack and Release; Flux is the unsmoothed rectified spectral flux.
	Envelope, Low, Mid, High, Flux []float64
	Onsets                         []AudioOnset
	// BPM is 60 over the median time between onsets, 0 with fewer than two.
	BPM float64
}

// Seconds is the length of the analysed sound.
func (a AudioAnalysis) Seconds() float64 { return float64(a.Samples) / float64(a.SampleRate) }

func (o AudioAnalysisOptions) Check() error {
	for _, c := range []struct {
		name string
		v    float64
	}{{"attack", o.Attack}, {"release", o.Release}, {"onset threshold", o.OnsetThreshold}, {"min gap", o.MinGap}} {
		if math.IsNaN(c.v) || math.IsInf(c.v, 0) || c.v < 0 {
			return fmt.Errorf("%s must be finite and >= 0, got %v", c.name, c.v)
		}
	}
	if !(o.LowHz > 0 && o.HighHz > o.LowHz) || math.IsInf(o.HighHz, 0) {
		return fmt.Errorf("want 0 < low split < high split, got %g and %g Hz", o.LowHz, o.HighHz)
	}
	return nil
}

// AnalyzeAudio computes the loudness envelope, the low, mid and high band amplitudes, the spectral flux and its onsets of mono samples at rate.
func AnalyzeAudio(mono []float64, rate int, o AudioAnalysisOptions) (AudioAnalysis, error) {
	a := AudioAnalysis{SampleRate: rate, Samples: len(mono), Release: o.Release}
	if rate <= 0 || len(mono) == 0 {
		return a, errors.New("the sound has no samples")
	}
	if err := o.Check(); err != nil {
		return a, err
	}
	a.Window = 1 << max(6, int(math.Round(math.Log2(float64(rate)*audioWindowSeconds))))
	a.Hop = a.Window / 4
	n, hop := a.Window, a.Hop
	frames := len(mono)/hop + 1
	fft, err := scenevertex.NewFFT(n)
	if err != nil {
		return a, err
	}
	win := make([]float64, n)
	var winSum float64
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		winSum += win[i]
	}
	binHz := float64(rate) / float64(n)
	half := n / 2
	buf := make([]complex128, n)
	prev := make([]float64, half+1)
	cur := make([]float64, half+1)
	a.Envelope = make([]float64, frames)
	a.Low, a.Mid, a.High = make([]float64, frames), make([]float64, frames), make([]float64, frames)
	a.Flux = make([]float64, frames)
	for f := range frames {
		start := f*hop - n/2
		var sq float64
		for i := range n {
			var x float64
			if j := start + i; j >= 0 && j < len(mono) {
				x = mono[j]
			}
			sq += x * x
			buf[i] = complex(x*win[i], 0)
		}
		a.Envelope[f] = math.Sqrt(sq / float64(n))
		fft.Transform(buf)
		var lo, mid, hi, flux float64
		for k := 1; k <= half; k++ {
			m := cmplx.Abs(buf[k]) * 2 / winSum
			switch hz := float64(k) * binHz; {
			case hz < o.LowHz:
				lo += m * m
			case hz < o.HighHz:
				mid += m * m
			default:
				hi += m * m
			}
			cur[k] = math.Log1p(audioFluxGain * m)
			flux += max(0, cur[k]-prev[k])
		}
		if start+n > len(mono) {
			// The zero padding past the end cuts off whatever still sounds there, which is no onset.
			flux = 0
		}
		a.Low[f], a.Mid[f], a.High[f], a.Flux[f] = math.Sqrt(lo), math.Sqrt(mid), math.Sqrt(hi), flux
		prev, cur = cur, prev
	}

	hopSec := float64(hop) / float64(rate)
	for _, s := range [][]float64{a.Envelope, a.Low, a.Mid, a.High} {
		audioFollow(s, hopSec, o.Attack, o.Release)
		audioNormalize(s)
	}
	audioNormalize(a.Flux)
	a.Onsets = audioPickOnsets(a.Flux, hopSec, o.OnsetThreshold, o.MinGap)
	if len(a.Onsets) >= 2 {
		gaps := make([]float64, len(a.Onsets)-1)
		for i := range gaps {
			gaps[i] = a.Onsets[i+1].Time - a.Onsets[i].Time
		}
		slices.Sort(gaps)
		m := gaps[len(gaps)/2]
		if len(gaps)%2 == 0 {
			m = (gaps[len(gaps)/2-1] + m) / 2
		}
		a.BPM = math.Round(6000/m) / 100
	}
	return a, nil
}

// audioFollow smooths s in place with an envelope follower that reaches 90% of a step within attack seconds and falls to 10% within release, frames dt seconds apart.
func audioFollow(s []float64, dt, attack, release float64) {
	coef := func(sec float64) float64 {
		if sec <= 0 {
			return 0
		}
		return math.Pow(0.1, dt/sec)
	}
	ca, cr := coef(attack), coef(release)
	var y float64
	for i, x := range s {
		c := cr
		if x > y {
			c = ca
		}
		y = x + c*(y-x)
		s[i] = y
	}
}

func audioNormalize(s []float64) {
	peak := 0.0
	for _, v := range s {
		peak = max(peak, v)
	}
	if peak <= 0 {
		return
	}
	for i := range s {
		s[i] /= peak
	}
}

// audioPickOnsets returns the frames of flux that are its largest value within audioPeakSeconds either side and exceed the mean within audioMeanSeconds by threshold, at least minGap seconds after the previous onset.
func audioPickOnsets(flux []float64, dt, threshold, minGap float64) []AudioOnset {
	peak := max(1, int(math.Round(audioPeakSeconds/dt)))
	reach := max(1, int(math.Round(audioMeanSeconds/dt)))
	var out []AudioOnset
	for i, v := range flux {
		if v <= 0 {
			continue
		}
		isPeak := true
		for j := max(0, i-peak); j <= min(len(flux)-1, i+peak) && isPeak; j++ {
			// Ties go to the earliest frame of a plateau.
			isPeak = flux[j] < v || (flux[j] == v && j >= i)
		}
		if !isPeak {
			continue
		}
		var sum float64
		lo, hi := max(0, i-reach), min(len(flux)-1, i+reach)
		for j := lo; j <= hi; j++ {
			sum += flux[j]
		}
		if v < sum/float64(hi-lo+1)+threshold {
			continue
		}
		t := float64(i) * dt
		if len(out) > 0 && t-out[len(out)-1].Time < minGap {
			continue
		}
		out = append(out, AudioOnset{Time: animcore.R6(t), Strength: animcore.R6(v)})
	}
	return out
}

// Keys samples signal at keys frame times k/fps: the smoothed signals by linear interpolation between analysis frames, the onset signal as a pulse of 1 on the key nearest each onset that falls to 10% within Release.
func (a AudioAnalysis) Keys(signal string, fps, keys int) ([]float64, error) {
	out := make([]float64, keys)
	if signal == AudioSignalOnset {
		for _, on := range a.Onsets {
			k0 := int(math.Round(on.Time * float64(fps)))
			for k := k0; k < keys; k++ {
				v := 1.0
				if k > k0 {
					if a.Release <= 0 {
						break
					}
					v = math.Pow(0.1, float64(k-k0)/(float64(fps)*a.Release))
				}
				if v < 1e-4 {
					break
				}
				out[k] = max(out[k], v)
			}
		}
		return out, nil
	}
	var s []float64
	switch signal {
	case AudioSignalEnvelope:
		s = a.Envelope
	case AudioSignalLow:
		s = a.Low
	case AudioSignalMid:
		s = a.Mid
	case AudioSignalHigh:
		s = a.High
	default:
		return nil, fmt.Errorf("unknown signal %q (want %s)", signal, strings.Join(AudioSignals, ", "))
	}
	for k := range out {
		p := float64(k) / float64(fps) * float64(a.SampleRate) / float64(a.Hop)
		i := min(int(p), len(s)-1)
		if i+1 >= len(s) {
			out[k] = s[len(s)-1]
			continue
		}
		f := p - float64(i)
		out[k] = s[i] + (s[i+1]-s[i])*f
	}
	return out, nil
}

// AudioBakeOptions say which signal to key onto which targets.
type AudioBakeOptions struct {
	// Clip is written in place when the model has it, else appended.
	Clip   string
	FPS    int
	Signal string
	// Targets are node channels (<node>/translation.x, rotation.y in degrees, scale.z, morph:<name>, a node glob driving every match) or single-float KHR_animation_pointer targets as kiln matanim takes them (material:<name>.emissiveStrength, light:<node>.intensity).
	Targets []string
	// The signal times Gain, clamped to 0..1, maps linearly onto Min..Max.
	Min, Max, Gain float64
}

// AudioTargetReport is one keyed channel and the range written to it.
type AudioTargetReport struct {
	Target  string  `json:"target"`
	Node    string  `json:"node,omitempty"`
	Channel string  `json:"channel,omitempty"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	// Band is the frequency range that drives the channel with the band signal.
	Band *AudioBand `json:"band,omitempty"`
}

// AudioBand is one of the bands a frequency range is split into.
type AudioBand struct {
	Index  int     `json:"index"`
	LowHz  float64 `json:"lowHz"`
	HighHz float64 `json:"highHz"`
}

// AudioBakeReport describes a bake.
type AudioBakeReport struct {
	Clip            string              `json:"clip"`
	Created         bool                `json:"created"`
	Signal          string              `json:"signal"`
	FPS             int                 `json:"fps"`
	Keys            int                 `json:"keys"`
	Duration        float64             `json:"durationSeconds"`
	Targets         []AudioTargetReport `json:"targets"`
	Channels        []string            `json:"channels"`
	TotalAnimations int                 `json:"totalAnimations"`
	Warnings        []string            `json:"warnings,omitempty"`
}

// IsPointerTarget reports whether target names a KHR_animation_pointer property rather than a node channel.
func IsPointerTarget(target string) bool {
	kind, _, ok := strings.Cut(target, ":")
	if !ok || strings.Contains(kind, "/") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case scenecore2.PointerMaterial, scenecore2.PointerLight, scenecore2.PointerCamera:
		return true
	}
	return false
}

// CheckAudioTarget validates a target on its own, without a model.
func CheckAudioTarget(target string) error {
	if IsPointerTarget(target) {
		t, err := scenecore7.ParsePointerTarget(target)
		if err == nil && t.Width != 1 {
			err = fmt.Errorf("%s takes %d values; audiobake keys single-value properties such as emissiveStrength", t, t.Width)
		}
		return err
	}
	_, _, err := parseSoundTarget(target)
	return err
}

// BakeAudio keys signal o.Signal of a, mapped onto o.Min..o.Max, at o.FPS for the sound's length into the clip o.Clip of glb: node channels as BakeSound writes them, keeping the clip's other node channels, and pointer targets as KHR_animation_pointer channels as kiln matanim writes them.
func BakeAudio(glb []byte, a AudioAnalysis, o AudioBakeOptions) ([]byte, AudioBakeReport, error) {
	rep := AudioBakeReport{Clip: o.Clip, Signal: o.Signal, FPS: o.FPS}
	if rep.Clip == "" {
		rep.Clip = DefaultAudioClip
	}
	if o.FPS < 1 {
		return nil, rep, fmt.Errorf("fps must be >= 1, got %d", o.FPS)
	}
	if len(o.Targets) == 0 {
		return nil, rep, errors.New("no targets")
	}
	for _, v := range []float64{o.Min, o.Max, o.Gain} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, rep, errors.New("min, max and gain must be finite")
		}
	}
	keys := max(1, int(math.Ceil(a.Seconds()*float64(o.FPS)-1e-9)))
	sig, err := a.Keys(o.Signal, o.FPS, keys)
	if err != nil {
		return nil, rep, err
	}
	mapped := make([]float64, keys)
	for k, s := range sig {
		mapped[k] = o.Min + (o.Max-o.Min)*min(max(o.Gain*s, 0), 1)
	}
	times := make([]float64, keys)
	for k := range times {
		times[k] = float64(k) / float64(o.FPS)
	}
	lo, hi := slices.Min(mapped), slices.Max(mapped)

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	var binds []sndBinding
	var tracks []scenecore4.PointerTrack
	for _, target := range o.Targets {
		if err := CheckAudioTarget(target); err != nil {
			return nil, rep, fmt.Errorf("%w %q: %w", ErrSoundTarget, target, err)
		}
		if IsPointerTarget(target) {
			pt, _ := scenecore7.ParsePointerTarget(target)
			tr := scenecore4.PointerTrack{Target: pt, Interpolation: "LINEAR"}
			for k, t := range times {
				tr.Times = append(tr.Times, float32(t))
				tr.Values = append(tr.Values, float32(mapped[k]))
			}
			tracks = append(tracks, tr)
			rep.Targets = append(rep.Targets, AudioTargetReport{Target: pt.String(), Min: animcore.R6(lo), Max: animcore.R6(hi)})
			continue
		}
		spec, ch, _ := parseSoundTarget(target)
		nodes, err := sndResolveNodes(doc, spec)
		if err != nil {
			return nil, rep, fmt.Errorf("%w %q: %w", ErrSoundTarget, target, err)
		}
		for _, n := range nodes {
			b, err := sndBindNode(doc, target, ch, n, o.Min, o.Max)
			if err != nil {
				return nil, rep, err
			}
			binds = append(binds, b)
		}
	}

	out := glb
	ai := animcore.FindAnimationIndex(doc, rep.Clip)
	rep.Created = ai < 0
	rep.TotalAnimations = len(doc.Animations)
	if rep.Created {
		rep.TotalAnimations++
	}
	if len(binds) > 0 {
		var notes []string
		out, rep.Channels, rep.TotalAnimations, notes, err = sndKeyClip(glb, doc, ai, rep.Clip, binds, times, "LINEAR", func(_ *sndBinding, k int) float64 { return mapped[k] })
		if err != nil {
			return nil, rep, err
		}
		rep.Warnings = append(rep.Warnings, notes...)
		nodeReports := make([]AudioTargetReport, 0, len(binds))
		for _, b := range binds {
			node := animcore.AprpNodeDisplayName(doc, b.node)
			nodeReports = append(nodeReports, AudioTargetReport{Target: node + "/" + b.channel, Node: node, Channel: b.channel, Min: animcore.R6(b.seenLo), Max: animcore.R6(b.seenHi)})
		}
		rep.Targets = append(nodeReports, rep.Targets...)
	}
	if len(tracks) > 0 {
		var prep scenecore4.PointerAnimationReport
		out, prep, err = scenecore8.WritePointerAnimationGLB(out, rep.Clip, tracks)
		if err != nil {
			return nil, rep, fmt.Errorf("%w: %w", ErrSoundTarget, err)
		}
		for _, c := range prep.Channels {
			rep.Channels = append(rep.Channels, c.Target)
		}
		rep.Warnings = append(rep.Warnings, prep.Warnings...)
	}
	rep.Keys, rep.Duration = keys, animcore.R6(times[keys-1])
	return out, rep, nil
}
