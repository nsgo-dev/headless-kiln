package mediaaudioprep

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// pcm16Scale is the full-scale value of a 16-bit sample k, which audioconv decodes as k/pcm16Scale and EncodeWAV writes back as exactly k.
const pcm16Scale = 32768.0

// Options are the steps Prepare runs, in this order: downmix, resample, trim, loop, gain and true-peak limiting, then 16-bit quantization.
type Options struct {
	// Mono mixes a clip down to one channel: stereo as the mean of left and right, and more channels as audioconv.ConvertChannels does. Without it a clip of more than two channels is folded down to stereo, as NSGo Game folds an Ogg Vorbis file of more channels.
	Mono bool
	// Rate resamples to this many Hz when above 0.
	Rate int
	// Trim cuts leading and trailing frames below TrimDB dBFS, keeping Preroll seconds before the first loud frame.
	Trim    bool
	TrimDB  float64
	Preroll float64
	// Loop makes the clip loop when non-nil; CrossfadeSeconds is ignored when Auto is set. Without it, a loop the input's smpl chunk holds is kept, moved with the trim and scaled with the rate.
	Loop *LoopSpec
	// Normalize applies the gain that brings the integrated loudness to TargetLUFS.
	Normalize  bool
	TargetLUFS float64
	// Ceiling keeps the true peak at or below CeilingDBTP, with a limiter where the gain alone would pass it.
	Ceiling     bool
	CeilingDBTP float64
	// Name seeds the dither, so a clip dithers the same however many others it is processed with.
	Name string
}

// LoopSpec is how a clip loops.
type LoopSpec struct {
	CrossfadeSeconds float64
	Auto             bool
}

// Report is what Prepare measured and did. Loudness and peak values are -Inf for silence.
type Report struct {
	InputRate, InputChannels, InputFrames int

	LUFSBefore, LUFSAfter         float64
	TruePeakBefore, TruePeakAfter float64 // dBTP
	GainDB                        float64
	// Limited is true when the gain alone would have put the true peak over the ceiling; LimiterReductionDB is the most the limiter took off.
	Limited            bool
	LimiterReductionDB float64

	// Trim is set when trimming ran.
	Trim *TrimReport
	// Loop is set when the clip was looped.
	Loop *LoopReport

	Rate, Channels, Frames int
	// Dithered is false when the samples were already 16-bit and no step changed them, so they were written as they were.
	Dithered bool
	Notes    []string
}

// TrimReport is how much Trim cut from each end, in milliseconds of the trimmed clip's rate.
type TrimReport struct {
	StartMs, EndMs float64
	Silent         bool
}

// LoopReport is the loop Prepare made and its seam before and after, in dBFS (SeamReport's measures).
type LoopReport struct {
	StartFrame, EndFrame, CrossfadeFrames int
	ZeroCrossing                          bool
	SeamBeforeDB, SeamAfterDB, TypicalDB  float64
}

// gainAttempts bounds the retries that absorb the dither and quantization after the limiter and make up the loudness it takes.
const gainAttempts = 8

// Prepare runs o on in and returns the 16-bit result, with its loop when o.Loop is set, and the report. in is not changed.
func Prepare(in *audioconv.Buffer, o Options) (*audioconv.Buffer, Report, error) {
	if err := in.Validate(); err != nil {
		return nil, Report{}, err
	}
	rep := Report{InputRate: in.SampleRate, InputChannels: in.Channels, InputFrames: in.Frames()}
	buf := in.Clone()
	if o.Loop != nil {
		buf.Loop = nil
	}
	changed := false
	var err error
	// IntegratedLoudness weighs every channel the same, which BS.1770 does only for the front left, right and centre, so a clip of more than two channels is measured once it is folded down.
	if to := 2; buf.Channels > 2 || (o.Mono && buf.Channels == 2) {
		if o.Mono {
			to = 1
		}
		if buf, err = audioconv.ConvertChannels(buf, to); err != nil {
			return nil, rep, err
		}
		if in.Channels > 2 {
			rep.Notes = append(rep.Notes, fmt.Sprintf("folded %d channels down to %d", in.Channels, to))
			// The fold's gains can sum past full scale; scale it back so it cannot clip, as NSGo Game scales an Ogg Vorbis fold.
			if p := buf.Peak(); p > 1 {
				for i := range buf.Samples {
					buf.Samples[i] /= p
				}
				rep.Notes = append(rep.Notes, fmt.Sprintf("the fold peaked at %+.2f dBFS and was scaled to full scale", DB(p)))
			}
		}
		changed = true
	}
	measured := in
	if in.Channels > 2 {
		measured = buf
	}
	rep.LUFSBefore, rep.TruePeakBefore = IntegratedLoudness(measured), DB(TruePeak(measured))
	if o.Rate > 0 && o.Rate != buf.SampleRate {
		if buf, err = Resample(buf, o.Rate); err != nil {
			return nil, rep, err
		}
		changed = true
	}
	rate := float64(buf.SampleRate)
	if o.Trim {
		frames := buf.Frames()
		var tr TrimResult
		loop := buf.Loop
		buf, tr = Trim(buf, FromDB(o.TrimDB), int(math.Round(o.Preroll*rate)))
		if loop != nil {
			s, e := max(0, loop.Start-tr.Start), min(buf.Frames(), loop.End-tr.Start)
			if e > s {
				buf.Loop = &audioconv.Loop{Start: s, End: e}
			} else {
				rep.Notes = append(rep.Notes, "the input's loop lies in the trimmed silence and was dropped")
			}
		}
		rep.Trim = &TrimReport{StartMs: 1000 * float64(tr.Start) / rate, EndMs: 1000 * float64(frames-tr.End) / rate, Silent: tr.Silent}
		if tr.Silent {
			rep.Notes = append(rep.Notes, fmt.Sprintf("nothing rises above %g dBFS, so nothing was trimmed", o.TrimDB))
		}
	}
	if o.Loop != nil {
		before := Seam(buf, 0, buf.Frames())
		lo := LoopOptions{Auto: o.Loop.Auto}
		if !o.Loop.Auto {
			lo.Crossfade = max(1, int(math.Round(o.Loop.CrossfadeSeconds*rate)))
		}
		var lr LoopResult
		if buf, lr, err = Loop(buf, lo); err != nil {
			return nil, rep, err
		}
		changed = true
		rep.Loop = &LoopReport{StartFrame: lr.Start, EndFrame: lr.End, CrossfadeFrames: lr.Crossfade, ZeroCrossing: lr.ZeroCrossing, SeamBeforeDB: DB(before.Seam)}
		if !lr.ZeroCrossing {
			rep.Notes = append(rep.Notes, "no zero crossing with the head's slope near the loop end; the loop ends without one")
		}
	}

	var gain float64
	if o.Normalize {
		l := IntegratedLoudness(buf)
		if math.IsInf(l, -1) {
			rep.Notes = append(rep.Notes, "the clip is silent below the -70 LUFS gate, so no gain was applied")
		} else {
			gain = o.TargetLUFS - l
		}
	}
	if gain != 0 {
		changed = true
	}

	h := fnv.New64a()
	h.Write([]byte(o.Name))
	seed := h.Sum64()
	margin := 0.1
	srcPeak := DB(TruePeak(buf))
	var out *audioconv.Buffer
	for attempt := range gainAttempts {
		work := buf.Clone()
		if gain != 0 {
			g := FromDB(gain)
			for i := range work.Samples {
				work.Samples[i] *= g
			}
		}
		limited, reduction := false, 1.0
		if o.Ceiling && TruePeak(work) > FromDB(o.CeilingDBTP-margin) {
			reduction = limit(work, FromDB(o.CeilingDBTP-margin))
			limited = reduction < 1
			changed = changed || limited
		}
		out, rep.Dithered = quantize(work, seed, changed)
		rep.Limited, rep.LimiterReductionDB, rep.GainDB = limited, -DB(reduction), gain
		last := attempt == gainAttempts-1
		if o.Ceiling {
			if over := DB(TruePeak(out)) - o.CeilingDBTP; over > 0 {
				if last {
					rep.Notes = append(rep.Notes, fmt.Sprintf("the true peak stayed %.3f dB over the ceiling after %d attempts", over, gainAttempts))
					break
				}
				margin += over + 0.05
				continue
			}
		}
		// The limiter lowers the loudness it was given; make the shortfall up with more gain, which the limiter then holds under the ceiling again.
		if o.Normalize && limited {
			if short := o.TargetLUFS - IntegratedLoudness(out); math.Abs(short) > 0.05 {
				if last {
					rep.Notes = append(rep.Notes, fmt.Sprintf("under the ceiling the loudness reaches only %.2f LUFS", o.TargetLUFS-short))
					break
				}
				gain += short
				continue
			}
		}
		break
	}
	if rep.Limited {
		rep.Notes = append(rep.Notes, fmt.Sprintf("a gain of %+.2f dB alone peaks at %.2f dBTP, over the %g dBTP ceiling, so a true-peak limiter took off up to %.2f dB", rep.GainDB, srcPeak+rep.GainDB, o.CeilingDBTP, rep.LimiterReductionDB))
	}

	rep.LUFSAfter = IntegratedLoudness(out)
	rep.TruePeakAfter = DB(TruePeak(out))
	if rep.Loop != nil {
		after := Seam(out, out.Loop.Start, out.Loop.End)
		rep.Loop.SeamAfterDB, rep.Loop.TypicalDB = DB(after.Seam), DB(after.Typical)
	}
	rep.Rate, rep.Channels, rep.Frames = out.SampleRate, out.Channels, out.Frames()
	return out, rep, nil
}

// quantize returns buf rounded to 16 bits with TPDF dither of one least significant bit peak (the sum of two uniform variables, from a PCG generator seeded with seed) and clipped to the 16-bit range, stored as k/pcm16Scale. When changed is false and every sample is already a 16-bit value, as audioconv decodes 16-bit files, the values are kept without dither and dithered is false.
func quantize(buf *audioconv.Buffer, seed uint64, changed bool) (out *audioconv.Buffer, dithered bool) {
	out = buf.Clone()
	if !changed {
		exact := true
		for _, s := range buf.Samples {
			if k := s * pcm16Scale; k != math.Trunc(k) || k < -32768 || k > 32767 {
				exact = false
				break
			}
		}
		if exact {
			return out, false
		}
	}
	rng := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	for i, s := range buf.Samples {
		d := rng.Float64() + rng.Float64() - 1
		k := math.Round(s*pcm16Scale + d)
		k = min(max(k, -32768), 32767)
		out.Samples[i] = k / pcm16Scale
	}
	return out, true
}
