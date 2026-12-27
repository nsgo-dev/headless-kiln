package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// audiobakeBandFlags are the flags of audiobake -signal band, Blender's Sound to Samples.
type audiobakeBandFlags struct {
	maps     clispatial.ConstraintRuleFlags
	mapsFile string
	o        animconstraints.SoundBakeOptions
	names    []string
}

func (b *audiobakeBandFlags) define(fs *flag.FlagSet) {
	add := func(name string) string {
		b.names = append(b.names, name)
		return name
	}
	fs.IntVar(&b.o.Bands, add("bands"), 1, fmt.Sprintf("-signal band: split -low-hz..-high-hz into `N` log-spaced bands (1-%d), band i driving the i-th node, in name order, of each target's glob", animconstraints.MaxSoundBands))
	fs.Var(&b.maps, add("map"), "-signal band: `rule` keying one target with its own range (repeatable), e.g. 'target=Speaker/scale.y, min=1, max=1.3'")
	fs.StringVar(&b.mapsFile, add("maps"), "", "-signal band: YAML or JSON `file` listing {target, min, max}, read before -map and -target")
	fs.Float64Var(&b.o.Start, add("start"), 0, "-signal band: first `second` of the sound to bake; keys start at clip time 0")
	fs.Float64Var(&b.o.End, add("end"), 0, "-signal band: last `second` of the sound to bake (0 bakes to its end)")
	fs.Float64Var(&b.o.Threshold, add("threshold"), 0, "-signal band: `amplitude` below which the input counts as silence")
	fs.BoolVar(&b.o.Square, add("square"), false, "-signal band: gate the envelope to 0 or 1 at -square-threshold, keyed with step interpolation")
	fs.Float64Var(&b.o.SquareThreshold, add("square-threshold"), animconstraints.DefaultSoundSquareThreshold, "-signal band: `level` at which -square switches on")
	fs.BoolVar(&b.o.Accumulate, add("accumulate"), false, "-signal band: sum the envelope's rises so the value only grows")
	fs.BoolVar(&b.o.Additive, add("additive"), false, "-signal band: with -accumulate, also follow the envelope's falls, as Blender's Additive")
	fs.BoolVar(&b.o.Normalize, add("normalize"), false, "-signal band: scale each band so its loudest key reaches 1")
}

// refuse returns an error naming the flags given that only -signal band takes.
func (b *audiobakeBandFlags) refuse(fs *flag.FlagSet) error {
	var given []string
	fs.Visit(func(f *flag.Flag) {
		if slices.Contains(b.names, f.Name) {
			given = append(given, "-"+f.Name)
		}
	})
	if len(given) > 0 {
		return clicore.Usagef("%s go with -signal band", strings.Join(given, ", "))
	}
	return nil
}

// check completes the options from audiobake's own: the band's edges and smoothing as given, or Blender's defaults, and the targets with their ranges.
func (b *audiobakeBandFlags) check(fs *flag.FlagSet, ao animconstraints.AudioAnalysisOptions, o animconstraints.AudioBakeOptions) error {
	if clicore.FlagSet(fs, "gain") {
		return clicore.Usagef("-gain is not for -signal band; give the range with -max, or -normalize")
	}
	b.o.Clip, b.o.FPS = o.Clip, o.FPS
	b.o.LowFreq, b.o.HighFreq, b.o.Attack, b.o.Release = 0, animconstraints.DefaultSoundHighFreq, animconstraints.DefaultSoundAttack, animconstraints.DefaultSoundRelease
	for name, v := range map[string]struct {
		dst  *float64
		from float64
	}{"low-hz": {&b.o.LowFreq, ao.LowHz}, "high-hz": {&b.o.HighFreq, ao.HighHz}, "attack": {&b.o.Attack, ao.Attack}, "release": {&b.o.Release, ao.Release}} {
		if clicore.FlagSet(fs, name) {
			*v.dst = v.from
		}
	}
	for _, c := range []struct {
		name string
		v    float64
	}{{"-start", b.o.Start}, {"-end", b.o.End}, {"-low-hz", b.o.LowFreq}, {"-threshold", b.o.Threshold}, {"-square-threshold", b.o.SquareThreshold}} {
		if math.IsNaN(c.v) || math.IsInf(c.v, 0) || c.v < 0 {
			return clicore.Usagef("%s must be finite and >= 0, got %v", c.name, c.v)
		}
	}
	if math.IsNaN(b.o.HighFreq) || b.o.HighFreq <= b.o.LowFreq {
		return clicore.Usagef("-low-hz %g must be below -high-hz %g", b.o.LowFreq, b.o.HighFreq)
	}
	if b.o.End != 0 && b.o.End <= b.o.Start {
		return clicore.Usagef("-end %g must be after -start %g", b.o.End, b.o.Start)
	}
	if b.o.Bands < 1 || b.o.Bands > animconstraints.MaxSoundBands {
		return clicore.Usagef("-bands must be between 1 and %d, got %d", animconstraints.MaxSoundBands, b.o.Bands)
	}
	if b.mapsFile != "" {
		data, err := os.ReadFile(b.mapsFile)
		if err != nil {
			return clicore.Usagef("-maps: %v", err)
		}
		if b.o.Maps, err = animconstraints.ParseSoundMapYAML(data); err != nil {
			return clicore.Usagef("%s: %v", b.mapsFile, err)
		}
	}
	for _, r := range b.maps {
		m, err := animconstraints.ParseSoundMap(r)
		if err != nil {
			return clicore.Usagef("-map: %v", err)
		}
		b.o.Maps = append(b.o.Maps, m)
	}
	for _, t := range o.Targets {
		m := animconstraints.SoundMap{Target: t, Min: o.Min, Max: o.Max}
		if err := m.Check(); err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		b.o.Maps = append(b.o.Maps, m)
	}
	if len(b.o.Maps) == 0 {
		return clicore.Usagef("audiobake -signal band needs -target, -map or -maps")
	}
	return nil
}

// bake keys the bands of pcm into glb.
func (b *audiobakeBandFlags) bake(glb []byte, pcm sound.PCM) ([]byte, animconstraints.AudioBakeReport, error) {
	res, r, err := animconstraints.BakeSound(glb, pcm, b.o)
	rep := animconstraints.AudioBakeReport{Clip: r.Clip, Created: r.Created, Signal: animconstraints.AudioSignalBand, FPS: r.FPS, Keys: r.Keys, Duration: r.Duration, Channels: r.Channels, TotalAnimations: r.TotalAnimations}
	for _, t := range r.Targets {
		rep.Targets = append(rep.Targets, animconstraints.AudioTargetReport{
			Target: t.Node + "/" + t.Channel, Node: t.Node, Channel: t.Channel, Min: t.Min, Max: t.Max,
			Band: &animconstraints.AudioBand{Index: t.Band, LowHz: t.LowHz, HighHz: t.HighHz},
		})
	}
	return res, rep, err
}
