package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

var SoundbakeCommand = &cliassemble2.Command{
	Name:    "soundbake",
	Args:    "<input.glb>",
	Summary: "Bake a .wav's band-passed loudness envelope onto node channels or morph weights, as Blender's Sound to Samples, for audio-reactive props and equalizer bars",
	Define:  soundbakeDefine,
}

type soundbakeResult struct {
	clicore.JSONResult
	*animconstraints.SoundBakeReport
}

func soundbakeDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		wav       string
		targets   clispatial.ConstraintRuleFlags
		maps      clispatial.ConstraintRuleFlags
		mapsFile  string
		outMin    float64
		outMax    float64
		o         animconstraints.SoundBakeOptions
		out       string
		asJSON    bool
		clipName  string
		bandCount int
	)
	fs.StringVar(&wav, "sound", "", "16-bit PCM `file` (.wav), required; stereo is mixed to mono")
	fs.Var(&targets, "target", "`target` channel driven from -min to -max (repeatable): <node>/translation.x|y|z, <node>/rotation.x|y|z (degrees composed onto the rotation), <node>/scale.x|y|z or <node>/morph:<name>; a node glob such as 'Bar*' drives every match")
	fs.Float64Var(&outMin, "min", 0, "`value` -target writes for silence")
	fs.Float64Var(&outMax, "max", 1, "`value` -target writes for a full-scale envelope")
	fs.Var(&maps, "map", "`rule` keying one target with its own range (repeatable), e.g. 'target=Speaker/scale.y, min=1, max=1.3'")
	fs.StringVar(&mapsFile, "maps", "", "YAML or JSON `file` listing {target, min, max}, read before -map and -target")
	fs.StringVar(&clipName, "clip", animconstraints.DefaultSoundClip, "animation `clip` to key, rewritten in place when the model has it (keeping its other channels), else appended")
	fs.IntVar(&o.FPS, "fps", animconstraints.DefaultSoundFPS, "key `rate` per second (1-240)")
	fs.Float64Var(&o.Start, "start", 0, "first `second` of the sound to bake; keys start at clip time 0")
	fs.Float64Var(&o.End, "end", 0, "last `second` of the sound to bake (0 bakes to its end)")
	fs.Float64Var(&o.LowFreq, "low-freq", 0, "high-pass cutoff in `Hz` (0 keeps the lows)")
	fs.Float64Var(&o.HighFreq, "high-freq", animconstraints.DefaultSoundHighFreq, "low-pass cutoff in `Hz` (at or above half the sample rate keeps the highs)")
	fs.Float64Var(&o.Attack, "attack", animconstraints.DefaultSoundAttack, "envelope rise time in `seconds` to 90% of a step")
	fs.Float64Var(&o.Release, "release", animconstraints.DefaultSoundRelease, "envelope fall time in `seconds` to 10% after a step")
	fs.Float64Var(&o.Threshold, "threshold", 0, "`amplitude` below which the input counts as silence")
	fs.BoolVar(&o.Square, "square", false, "gate the envelope to 0 or 1 at -square-threshold, keyed with step interpolation")
	fs.Float64Var(&o.SquareThreshold, "square-threshold", animconstraints.DefaultSoundSquareThreshold, "`level` at which -square switches on")
	fs.BoolVar(&o.Accumulate, "accumulate", false, "sum the envelope's rises so the value only grows")
	fs.BoolVar(&o.Additive, "additive", false, "with -accumulate, also follow the envelope's falls, as Blender's Additive")
	fs.IntVar(&bandCount, "bands", 1, fmt.Sprintf("split -low-freq..-high-freq into `N` log-spaced bands (1-%d), band i driving the i-th node, in name order, of each target's glob", animconstraints.MaxSoundBands))
	fs.BoolVar(&o.Normalize, "normalize", false, "scale each band so its loudest key reaches 1")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("soundbake takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("soundbake input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("soundbake requires -o <output.glb>")
		}
		if wav == "" {
			return clicore.Usagef("soundbake requires -sound <file.wav>")
		}
		finite := func(name string, v float64, lo float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < lo {
				return clicore.Usagef("%s must be finite and >= %g, got %v", name, lo, v)
			}
			return nil
		}
		for _, c := range []struct {
			name string
			v    float64
		}{{"-start", o.Start}, {"-end", o.End}, {"-low-freq", o.LowFreq}, {"-attack", o.Attack}, {"-release", o.Release}, {"-threshold", o.Threshold}, {"-square-threshold", o.SquareThreshold}} {
			if err := finite(c.name, c.v, 0); err != nil {
				return err
			}
		}
		if math.IsNaN(o.HighFreq) || o.HighFreq <= o.LowFreq {
			return clicore.Usagef("-low-freq %g must be below -high-freq %g", o.LowFreq, o.HighFreq)
		}
		if o.End != 0 && o.End <= o.Start {
			return clicore.Usagef("-end %g must be after -start %g", o.End, o.Start)
		}
		if o.FPS < 1 || o.FPS > 240 {
			return clicore.Usagef("-fps must be between 1 and 240, got %d", o.FPS)
		}
		if bandCount < 1 || bandCount > animconstraints.MaxSoundBands {
			return clicore.Usagef("-bands must be between 1 and %d, got %d", animconstraints.MaxSoundBands, bandCount)
		}
		if math.IsNaN(outMin) || math.IsInf(outMin, 0) || math.IsNaN(outMax) || math.IsInf(outMax, 0) {
			return clicore.Usagef("-min and -max must be finite")
		}
		if strings.TrimSpace(clipName) == "" {
			return clicore.Usagef("-clip must not be empty")
		}
		o.Clip, o.Bands = strings.TrimSpace(clipName), bandCount

		if mapsFile != "" {
			data, err := os.ReadFile(mapsFile)
			if err != nil {
				return clicore.Usagef("-maps: %v", err)
			}
			fromFile, err := animconstraints.ParseSoundMapYAML(data)
			if err != nil {
				return clicore.Usagef("%s: %v", mapsFile, err)
			}
			o.Maps = fromFile
		}
		for _, r := range maps {
			m, err := animconstraints.ParseSoundMap(r)
			if err != nil {
				return clicore.Usagef("-map: %v", err)
			}
			o.Maps = append(o.Maps, m)
		}
		for _, t := range targets {
			m := animconstraints.SoundMap{Target: t, Min: outMin, Max: outMax}
			if _, err := animconstraints.ParseSoundMap("target=" + t); err != nil {
				return clicore.Usagef("-target: %v", err)
			}
			o.Maps = append(o.Maps, m)
		}
		if len(o.Maps) == 0 {
			return clicore.Usagef("soundbake needs -target, -map or -maps")
		}

		data, err := os.ReadFile(wav)
		if err != nil {
			return clicore.Usagef("-sound: %v", err)
		}
		pcm, err := sound.DecodePCM(data)
		if err != nil {
			return clicore.Usagef("-sound %s: %v", wav, err)
		}
		if pcm.Frames() == 0 {
			return clicore.Usagef("-sound %s has no samples", wav)
		}
		if secs := float64(pcm.Frames()) / float64(pcm.SampleRate); o.Start >= secs {
			return clicore.Usagef("-start %g is past the end of the %.3g s sound", o.Start, secs)
		}

		doc := soundbakeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "soundbake"}}
		glb, err := os.ReadFile(in)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		res, rep, err := animconstraints.BakeSound(glb, pcm, o)
		if errors.Is(err, animconstraints.ErrSoundTarget) {
			return clicore.Usagef("%v", err)
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(out), 0o755)
		}
		if err == nil {
			err = mediaexr.WriteFile(out, res)
		}
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.SoundBakeReport = &rep
		if !asJSON {
			verb := "keyed"
			if rep.Created {
				verb = "added"
			}
			fmt.Fprintf(a.Stdout, "soundbake: %s clip=%q keys=%d fps=%d duration=%.3fs\n", verb, rep.Clip, rep.Keys, rep.FPS, rep.Duration)
			for _, t := range rep.Targets {
				fmt.Fprintf(a.Stdout, "  %s/%s (%.0f-%.0f Hz): %.4g..%.4g\n", t.Node, t.Channel, t.LowHz, t.HighHz, t.Min, t.Max)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
