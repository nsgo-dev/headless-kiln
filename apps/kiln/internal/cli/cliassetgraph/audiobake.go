package cliassetgraph

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

var audiobakeCommand = &cliassemble2.Command{
	Name:    "audiobake",
	Args:    "[input.glb]",
	Summary: "Analyse a .wav's loudness, beat onsets and low, mid and high bands and bake one of them, or a frequency range split into equalizer bars as Blender's Sound to Samples, onto node channels, morph weights or emissive strength, for speakers, music-reactive props and pulsing VFX; or export the beat times, a rhythm-game tempo map (NSGo Game beat map or osu! timing points), note markers and a click track",
	Define:  audiobakeDefine,
}

// audiobakeAudio summarises the analysed sound.
type audiobakeAudio struct {
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	Seconds    float64 `json:"seconds"`
	Onsets     int     `json:"onsets"`
	BPM        float64 `json:"bpm,omitempty"`
}

type audiobakeResult struct {
	clicore.JSONResult
	Audio *audiobakeAudio `json:"audio,omitempty"`
	*animconstraints.AudioBakeReport
	BeatsOut string            `json:"beatsOut,omitempty"`
	Beatmap  *audiobakeBeatmap `json:"beatmap,omitempty"`
}

// audiobakeBeat is one onset in the -beats-out file, with the key frame it falls on at -fps.
type audiobakeBeat struct {
	Time     float64 `json:"time"`
	Frame    int     `json:"frame"`
	Strength float64 `json:"strength"`
}

type audiobakeBeats struct {
	Version    int             `json:"version"`
	SampleRate int             `json:"sampleRate"`
	Seconds    float64         `json:"seconds"`
	FPS        int             `json:"fps"`
	BPM        float64         `json:"bpm"`
	Beats      []audiobakeBeat `json:"beats"`
}

func audiobakeDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		wav      string
		targets  clispatial.ConstraintRuleFlags
		ao       animconstraints.AudioAnalysisOptions
		o        animconstraints.AudioBakeOptions
		beatsOut string
		out      string
		asJSON   bool
		grid     audiobakeGridFlags
		band     audiobakeBandFlags
	)
	fs.StringVar(&wav, "sound", "", "16-bit PCM `file` (.wav), required; stereo is mixed to mono")
	fs.StringVar(&o.Signal, "signal", animconstraints.AudioSignalEnvelope, "`signal` to key: envelope (RMS loudness), onset (a pulse on each beat onset, falling over -release), low, mid or high (band amplitude), each 1 at its loudest; or band, the amplitude between -low-hz and -high-hz as Blender's Sound to Samples, 1 at full scale")
	fs.Var(&targets, "target", "`target` keyed from -min to -max (repeatable): <node>/translation.x|y|z, <node>/rotation.x|y|z (degrees composed onto the rotation), <node>/scale.x|y|z, <node>/morph:<name>, a node glob such as 'Bar*' driving every match, or a single-value pointer such as material:<name>.emissiveStrength or light:<node>.intensity")
	fs.Float64Var(&o.Min, "min", 0, "`value` written for silence")
	fs.Float64Var(&o.Max, "max", 1, "`value` written where the signal times -gain reaches 1")
	fs.Float64Var(&o.Gain, "gain", 1, "`factor` on the signal before it is clamped to 0..1 and mapped onto -min..-max")
	fs.Float64Var(&ao.Attack, "attack", animconstraints.DefaultAudioAttack, "envelope and band rise time in `seconds` to 90% of a step (default 0.005 with -signal band)")
	fs.Float64Var(&ao.Release, "release", animconstraints.DefaultAudioRelease, "envelope and band fall time, and onset pulse length, in `seconds` to 10% (default 0.2 with -signal band)")
	fs.Float64Var(&ao.OnsetThreshold, "onset-threshold", animconstraints.DefaultAudioOnsetThreshold, "how far the spectral flux must rise above its local mean to count as an onset, as a `fraction` of its peak; raise it to keep only strong beats")
	fs.Float64Var(&ao.MinGap, "min-gap", animconstraints.DefaultAudioMinGap, "shortest time in `seconds` between two onsets")
	fs.Float64Var(&ao.LowHz, "low-hz", animconstraints.DefaultAudioLowHz, "`Hz` where the low band ends and the mid band starts; -signal band: where the band starts (default 0)")
	fs.Float64Var(&ao.HighHz, "high-hz", animconstraints.DefaultAudioHighHz, "`Hz` where the mid band ends and the high band starts; -signal band: where the band ends (default half the sample rate)")
	fs.IntVar(&o.FPS, "fps", animconstraints.DefaultAudioFPS, "key `rate` per second (1-240), also the frame numbers in -beats-out")
	fs.StringVar(&o.Clip, "clip", animconstraints.DefaultAudioClip, "animation `clip` to key, rewritten in place when the model has it (keeping its other node channels), else appended")
	fs.StringVar(&beatsOut, "beats-out", "", "write the onsets as JSON to `file`: {bpm, beats: [{time, frame, strength}]}; with no input model, only analyse")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required with an input model")
	grid.define(fs)
	band.define(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("audiobake takes at most one .glb file, got %d arguments", len(args))
		}
		if wav == "" {
			return clicore.Usagef("audiobake requires -sound <file.wav>")
		}
		bake, banded := len(args) == 1, o.Signal == animconstraints.AudioSignalBand
		if !banded {
			if err := band.refuse(fs); err != nil {
				return err
			}
		}
		if bake {
			if !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
				return clicore.Usagef("audiobake input %q must be a .glb file", args[0])
			}
			if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("audiobake requires -o <output.glb>")
			}
			if len(targets) == 0 && !banded {
				return clicore.Usagef("audiobake needs -target")
			}
		} else {
			if beatsOut == "" && !grid.wanted() {
				return clicore.Usagef("audiobake needs an input .glb, or -beats-out, -beatmap, -notes or -click to only analyse")
			}
			if banded {
				return clicore.Usagef("-signal band needs an input .glb")
			}
			if out != "" || len(targets) > 0 {
				return clicore.Usagef("-o and -target need an input .glb")
			}
		}
		if !banded && !slices.Contains(animconstraints.AudioSignals, o.Signal) {
			return clicore.Usagef("-signal must be one of %s or band, got %q", strings.Join(animconstraints.AudioSignals, ", "), o.Signal)
		}
		for _, c := range []struct {
			name string
			v    float64
		}{{"-attack", ao.Attack}, {"-release", ao.Release}, {"-onset-threshold", ao.OnsetThreshold}, {"-min-gap", ao.MinGap}} {
			if math.IsNaN(c.v) || math.IsInf(c.v, 0) || c.v < 0 {
				return clicore.Usagef("%s must be finite and >= 0, got %v", c.name, c.v)
			}
		}
		if banded {
			o.Targets = targets
			if o.Clip = strings.TrimSpace(o.Clip); o.Clip == "" {
				return clicore.Usagef("-clip must not be empty")
			}
			if err := band.check(fs, ao, o); err != nil {
				return err
			}
			// The beats keep the bands of their own analysis.
			ao.LowHz, ao.HighHz = animconstraints.DefaultAudioLowHz, animconstraints.DefaultAudioHighHz
		}
		if !(ao.LowHz > 0 && ao.HighHz > ao.LowHz) || math.IsInf(ao.HighHz, 0) {
			return clicore.Usagef("want 0 < -low-hz < -high-hz, got %g and %g", ao.LowHz, ao.HighHz)
		}
		if o.FPS < 1 || o.FPS > 240 {
			return clicore.Usagef("-fps must be between 1 and 240, got %d", o.FPS)
		}
		for _, v := range []float64{o.Min, o.Max, o.Gain} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return clicore.Usagef("-min, -max and -gain must be finite")
			}
		}
		if o.Clip = strings.TrimSpace(o.Clip); o.Clip == "" {
			return clicore.Usagef("-clip must not be empty")
		}
		for _, t := range targets {
			if err := animconstraints.CheckAudioTarget(t); err != nil {
				return clicore.Usagef("-target: %v", err)
			}
		}
		o.Targets = targets
		if err := grid.check(); err != nil {
			return err
		}

		data, err := os.ReadFile(wav)
		if err != nil {
			return clicore.Usagef("-sound: %v", err)
		}
		pcm, err := sound.DecodePCM(data)
		if err != nil {
			return clicore.Usagef("-sound %s: %v", wav, err)
		}
		if pcm.Frames() == 0 || pcm.SampleRate <= 0 {
			return clicore.Usagef("-sound %s has no samples", wav)
		}
		if secs := float64(pcm.Frames()) / float64(pcm.SampleRate); band.o.Start >= secs {
			return clicore.Usagef("-start %g is past the end of the %.3g s sound", band.o.Start, secs)
		}

		doc := audiobakeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "audiobake"}}
		mono := animconstraints.SoundMono(pcm)
		an, err := animconstraints.AnalyzeAudio(mono, pcm.SampleRate, ao)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.Audio = &audiobakeAudio{SampleRate: pcm.SampleRate, Channels: pcm.Channels, Seconds: math.Round(an.Seconds()*1e6) / 1e6, Onsets: len(an.Onsets), BPM: an.BPM}

		var res []byte
		if bake {
			glb, err := os.ReadFile(args[0])
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			var rep animconstraints.AudioBakeReport
			if banded {
				res, rep, err = band.bake(glb, pcm)
			} else {
				res, rep, err = animconstraints.BakeAudio(glb, an, o)
			}
			if errors.Is(err, animconstraints.ErrSoundTarget) {
				return clicore.Usagef("%v", err)
			}
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			doc.AudioBakeReport = &rep
		}
		if beatsOut != "" {
			beats := audiobakeBeats{Version: 1, SampleRate: pcm.SampleRate, Seconds: doc.Audio.Seconds, FPS: o.FPS, BPM: an.BPM, Beats: []audiobakeBeat{}}
			for _, on := range an.Onsets {
				beats.Beats = append(beats.Beats, audiobakeBeat{Time: on.Time, Frame: int(math.Round(on.Time * float64(o.FPS))), Strength: on.Strength})
			}
			js, _ := json.MarshalIndent(beats, "", "  ")
			if err := writeFileMkdir(beatsOut, append(js, '\n')); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			doc.BeatsOut = beatsOut
		}
		if grid.wanted() {
			if doc.Beatmap, err = grid.run(wav, pcm, mono, an); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
		}
		if bake {
			if err := writeFileMkdir(out, res); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "audiobake: %.3fs at %d Hz, %d onsets", doc.Audio.Seconds, pcm.SampleRate, len(an.Onsets))
			if an.BPM > 0 {
				fmt.Fprintf(a.Stdout, ", %.2f bpm", an.BPM)
			}
			fmt.Fprintln(a.Stdout)
			if rep := doc.AudioBakeReport; rep != nil {
				verb := "keyed"
				if rep.Created {
					verb = "added"
				}
				fmt.Fprintf(a.Stdout, "%s clip=%q signal=%s keys=%d fps=%d duration=%.3fs\n", verb, rep.Clip, rep.Signal, rep.Keys, rep.FPS, rep.Duration)
				for _, t := range rep.Targets {
					hz := ""
					if t.Band != nil {
						hz = fmt.Sprintf(" (%.0f-%.0f Hz)", t.Band.LowHz, t.Band.HighHz)
					}
					fmt.Fprintf(a.Stdout, "  %s%s: %.4g..%.4g\n", t.Target, hz, t.Min, t.Max)
				}
				for _, w := range rep.Warnings {
					fmt.Fprintf(a.Stdout, "  warning: %s\n", w)
				}
			}
			if beatsOut != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", beatsOut)
			}
			if doc.Beatmap != nil {
				doc.Beatmap.print(a.Stdout)
			}
			if bake {
				fmt.Fprintf(a.Stdout, "wrote %s\n", out)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// writeFileMkdir writes data to path atomically, creating its directory.
func writeFileMkdir(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
