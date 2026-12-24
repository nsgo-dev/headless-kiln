package cuekit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cues"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// Comfort defaults for camera shakes.
const (
	// DefaultMaxShake is the largest camera offset in world units a shake may reach, measured on cuefx's own shake.
	DefaultMaxShake = 12
	// DefaultMaxShakeTime is the longest a shake may last.
	DefaultMaxShakeTime = 500 * time.Millisecond
)

// Options configure Build. Manifest is the manifest's path, which diagnostics name and source files are relative to, "" for a preset pack alone, whose sources are presets. Out is the cue file to write; generated assets go in particles/ and sounds/ beside it. Root is the directory the cue file's paths are relative to, the game's asset root, "" for Out's directory. MaxShake and MaxShakeTime are the comfort limits, 0 for the defaults.
type Options struct {
	Manifest     string
	Out          string
	Root         string
	MaxShake     float64
	MaxShakeTime time.Duration
}

// Asset is a file Build made, for the caller to write.
type Asset struct {
	Path string
	Data []byte
}

// Result is what Build made and found. Cues report each cue written, in file order; Unmapped are the tags with no cue, events no cue covers and cues with no part; MaxShake and MaxShakeTime are the comfort limits the shakes were held to. Set and Data are the cue file, nil after an error, and Assets the files beside it. Background is the colour flashes were checked over, SpriteSize the particle frame size and Shakes each cue's shake as cuefx plays it, by tag, for the contact sheet.
type Result struct {
	Cues         []CueReport            `json:"cues"`
	Unmapped     []string               `json:"unmapped,omitempty"`
	MaxShake     float64                `json:"maxShake"`
	MaxShakeTime string                 `json:"maxShakeTime"`
	Set          *cues.Set              `json:"-"`
	Data         []byte                 `json:"-"`
	Assets       []Asset                `json:"-"`
	Diags        []diag.Diagnostic      `json:"-"`
	Background   string                 `json:"-"`
	SpriteSize   float64                `json:"-"`
	Shakes       map[string]*ShakeTrace `json:"-"`
}

// CueReport is one cue of the written file.
type CueReport struct {
	Tag         string           `json:"tag"`
	Once        bool             `json:"once,omitempty"`
	WhileActive bool             `json:"whileActive,omitempty"`
	Particles   *ParticlesReport `json:"particles,omitempty"`
	Sound       *SoundReport     `json:"sound,omitempty"`
	Shake       *ShakeReport     `json:"shake,omitempty"`
	Flash       *FlashReport     `json:"flash,omitempty"`
	Animation   string           `json:"animation,omitempty"`
}

// ParticlesReport is a cue's particle file: File the path the cue file names, Source the preset or file it came from, and Kind preset, emitter (a kiln emitter .json converted), copy or inplace (a file under the root, named where it is).
type ParticlesReport struct {
	File   string   `json:"file"`
	Source string   `json:"source"`
	Kind   string   `json:"kind"`
	Bursts int      `json:"bursts,omitempty"`
	Rate   float64  `json:"rate,omitempty"`
	Notes  []string `json:"notes,omitempty"`
}

// SoundReport is a cue's sound file: Kind preset, params (a kiln sfx params .json rendered), copy or inplace; Params is the params file written beside a rendered WAV.
type SoundReport struct {
	File    string  `json:"file"`
	Source  string  `json:"source"`
	Kind    string  `json:"kind"`
	Params  string  `json:"params,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Loop    bool    `json:"loop,omitempty"`
}

// ShakeReport is a cue's shake and its measure: Peak the largest camera offset cuefx's shake reaches, in world units.
type ShakeReport struct {
	Preset      string  `json:"preset,omitempty"`
	Amplitude   float64 `json:"amplitude"`
	Duration    string  `json:"duration"`
	Peak        float64 `json:"peak"`
	Comfortable bool    `json:"comfortable"`
}

// FlashReport is a cue's flash and the photosensitivity analysis of it fired Rate times a second over Coverage of the screen.
type FlashReport struct {
	Preset     string              `json:"preset,omitempty"`
	Color      string              `json:"color"`
	Duration   string              `json:"duration"`
	Rate       float64             `json:"rate"`
	Coverage   float64             `json:"coverage"`
	Pass       bool                `json:"pass"`
	MaxFlashes float64             `json:"maxFlashes"`
	MaxArea    float64             `json:"maxArea"`
	Windows    []mediaflash.Window `json:"windows,omitempty"`
}

// errMissing marks a source that is not there.
var errMissing = errors.New("missing")

// ErrOutsideRoot is Build's error for a cue file outside its root, whose paths NSGo Game could not resolve.
var ErrOutsideRoot = errors.New("cuekit: the cue file lies outside the root")

// Build makes f's cue file and assets, checks the flashes and shakes, and returns the diagnostics: a missing source or a hazardous flash is an error, and then Data is nil.
func Build(f *File, o Options) (*Result, error) {
	if o.Out == "" {
		return nil, errors.New("cuekit: no output file")
	}
	outDir := filepath.Dir(o.Out)
	root := o.Root
	if root == "" {
		root = outDir
	}
	if o.MaxShake == 0 {
		o.MaxShake = DefaultMaxShake
	}
	if o.MaxShakeTime == 0 {
		o.MaxShakeTime = DefaultMaxShakeTime
	}
	b := &builder{f: f, o: o, outDir: outDir, root: root, srcDir: filepath.Dir(o.Manifest)}
	if o.Manifest == "" {
		b.srcDir = "."
	}
	b.res = &Result{Cues: []CueReport{}, MaxShake: o.MaxShake, MaxShakeTime: o.MaxShakeTime.String(), Background: f.Background, SpriteSize: f.SpriteSize, Shakes: map[string]*ShakeTrace{}}
	if b.res.Background == "" {
		b.res.Background = DefaultBackground
	}
	if b.res.SpriteSize == 0 {
		b.res.SpriteSize = DefaultSpriteSize
	}
	if _, err := relTo(root, o.Out); err != nil {
		return nil, fmt.Errorf("%w: %s is not under %s; set -root to the game's asset root", ErrOutsideRoot, o.Out, root)
	}
	set := &cues.Set{Version: cues.CurrentVersion, Cues: []cues.Cue{}}
	covered := map[string]bool{}
	for i, c := range f.Expand() {
		cc, rep, err := b.cue(i, c)
		if err != nil {
			return nil, err
		}
		if cc == nil {
			continue
		}
		set.Cues = append(set.Cues, *cc)
		b.res.Cues = append(b.res.Cues, *rep)
		covered[c.Tag] = true
	}
	for _, e := range f.Events {
		if !covered[e] {
			b.res.Unmapped = append(b.res.Unmapped, e)
			b.diag(diag.Warning, diag.CodeCueUnmappedTag, diag.StageInspect, e, fmt.Sprintf("the game fires %s, but no cue maps it, so it shows nothing", e), "add a cue for it to the manifest, or drop it from events")
		}
	}
	b.res.Set = set
	if len(set.Cues) == 0 && !diag.HasErrors(b.res.Diags) {
		b.diag(diag.Error, diag.CodeCueUnmappedTag, diag.StageInspect, "", "no cue has a particle, sound, shake, flash or animation, so there is no cue file to write", "give a cue at least one part")
	}
	if diag.HasErrors(b.res.Diags) {
		b.res.Assets = nil
		return b.res, nil
	}
	data, err := cues.Encode(set)
	if err != nil {
		return nil, fmt.Errorf("cuekit: %w", err)
	}
	if _, err := cues.Parse(data); err != nil {
		return nil, fmt.Errorf("cuekit: NSGo Game does not read the cue file back: %w", err)
	}
	b.res.Data = data
	return b.res, nil
}

type builder struct {
	f                    *File
	o                    Options
	outDir, root, srcDir string
	res                  *Result
}

func (b *builder) diag(sev, code, stage, tag, msg, fix string) {
	d := diag.Diagnostic{Severity: sev, Code: code, Stage: stage, Object: tag, Message: msg, Fix: fix}
	if b.o.Manifest != "" {
		d.File = b.o.Manifest
	}
	b.res.Diags = append(b.res.Diags, d)
}

func (b *builder) units() float64 {
	if b.f.UnitsPerMetre > 0 {
		return b.f.UnitsPerMetre
	}
	return DefaultUnitsPerMetre
}

// cue builds one cue; it returns nil when the cue has no part left.
func (b *builder) cue(i int, c Cue) (*cues.Cue, *CueReport, error) {
	once := !c.WhileActive
	if c.Once != nil {
		once = *c.Once
	}
	cc := &cues.Cue{Tag: c.Tag, Once: once, WhileActive: c.WhileActive, Animation: c.Animation}
	rep := &CueReport{Tag: c.Tag, Once: once, WhileActive: c.WhileActive, Animation: c.Animation}
	missing := false
	if p := c.Particles; p != nil {
		cp, pr, err := b.particles(c.Tag, p, once && !c.WhileActive)
		switch {
		case errors.Is(err, errMissing):
			missing = true
		case err != nil:
			return nil, nil, err
		default:
			cc.Particles, rep.Particles = cp, pr
		}
	}
	if s := c.Sound; s != nil {
		cs, sr, err := b.sound(c.Tag, s)
		switch {
		case errors.Is(err, errMissing):
			missing = true
		case err != nil:
			return nil, nil, err
		default:
			cc.Sound, rep.Sound = cs, sr
		}
	}
	if s := c.Shake; s != nil {
		cc.Shake, rep.Shake = b.shake(c.Tag, s)
	}
	if fl := c.Flash; fl != nil {
		cf, fr, err := b.flash(c.Tag, fl)
		if err != nil {
			return nil, nil, err
		}
		cc.Flash, rep.Flash = cf, fr
	}
	if cc.Particles == nil && cc.Sound == nil && cc.Shake == nil && cc.Flash == nil && cc.Animation == "" {
		if !missing {
			b.res.Unmapped = append(b.res.Unmapped, c.Tag)
			b.diag(diag.Warning, diag.CodeCueUnmappedTag, diag.StageInspect, c.Tag, fmt.Sprintf("cue %s has no particles, sound, shake, flash or animation, so it is left out of the cue file", c.Tag), "give it a part, or drop it")
		}
		return nil, nil, nil
	}
	return cc, rep, nil
}

// source reads a source file relative to the manifest, reporting a missing one.
func (b *builder) source(tag, part, file string) (string, []byte, error) {
	p := file
	if !filepath.IsAbs(p) {
		p = filepath.Join(b.srcDir, filepath.FromSlash(file))
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s %s file %s is not there", tag, part, file), "write it first, or fix the path, which is relative to the manifest")
			return p, nil, errMissing
		}
		return p, nil, err
	}
	return p, data, nil
}

// place returns where an asset generated for tag goes and the path the cue file names it by.
func (b *builder) place(dir, tag, suffix string) (string, string, error) {
	disk := filepath.Join(b.outDir, dir, tag+suffix)
	rel, err := relTo(b.root, disk)
	return disk, rel, err
}

// relTo is target's slash path under root, which NSGo Game's fs.FS loaders take.
func relTo(root, target string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s lies outside %s", target, root)
	}
	return path.Clean(rel), nil
}

// inPlace is the slash path under the root of a source file already there, or "" when it lies outside.
func (b *builder) inPlace(p string) string {
	rel, err := relTo(b.root, p)
	if err != nil {
		return ""
	}
	return rel
}

func (b *builder) particles(tag string, p *Particles, once bool) (*cues.Particles, *ParticlesReport, error) {
	out := &cues.Particles{Attach: p.Attach}
	if o := p.Offset; o != nil {
		out.Offset = &cues.Offset{X: o.X, Y: o.Y, Z: o.Z}
	}
	emit, _ := duration(p.Emit, true)
	if emit == 0 {
		emit = DefaultEmit
	}
	eo := emitterOptions{unitsPerMetre: b.units(), spriteSize: b.res.SpriteSize}
	var def scenevfx.EmitterDefinition
	rep := &ParticlesReport{}
	switch {
	case p.Preset != "":
		spec := scenevfx.EmitterSpec{Preset: p.Preset, Seed: p.Seed, Scale: p.Scale}
		r, err := scenevfx.BuildEmitter(spec)
		if err != nil {
			return nil, nil, fmt.Errorf("cuekit: cue %s: %w", tag, err)
		}
		def = r.Definition
		rep.Source, rep.Kind = p.Preset, "preset"
	case strings.EqualFold(ext(p.File), ".json"):
		_, data, err := b.source(tag, "particles", p.File)
		if err != nil {
			return nil, nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&def); err != nil || def.Version != scenevfx.EmitterSpecVersion {
			b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s particles file %s is no kiln emitter definition: %v", tag, p.File, errOr(err, "wrong version")), "write it with kiln emitter -o <file>.json")
			return nil, nil, errMissing
		}
		rep.Source, rep.Kind = p.File, "emitter"
	default:
		return b.copyParticles(tag, p, out)
	}
	cfg, notes := emitter2D(def, eo)
	data, err := particles.MarshalConfigYAML(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("cuekit: cue %s particles: %w", tag, err)
	}
	disk, rel, err := b.place("particles", tag, ".particles.yaml")
	if err != nil {
		return nil, nil, err
	}
	b.res.Assets = append(b.res.Assets, Asset{disk, data})
	out.File, rep.File, rep.Notes = rel, rel, notes
	if once && cfg.Rate > 0 {
		// A one-shot emits its rate for emit and then stops.
		out.Duration = cues.Duration(emit)
	}
	rep.Bursts, rep.Rate = len(cfg.Bursts), float64(cfg.Rate)
	return out, rep, nil
}

// copyParticles takes an NSGo Game particle file as it is.
func (b *builder) copyParticles(tag string, p *Particles, out *cues.Particles) (*cues.Particles, *ParticlesReport, error) {
	src, data, err := b.source(tag, "particles", p.File)
	if err != nil {
		return nil, nil, err
	}
	lower := strings.ToLower(p.File)
	suffix := ".particles.yaml"
	if strings.HasSuffix(lower, ".effect.yaml") || strings.HasSuffix(lower, ".effect.yml") {
		suffix = ".effect.yaml"
		eff, err := particles.UnmarshalEffectYAML(data)
		if err == nil {
			for _, em := range eff.Emitters {
				if em.File != "" && b.inPlace(src) == "" {
					err = fmt.Errorf("its emitter %s is a file of its own, which kiln cues does not copy", em.File)
					break
				}
			}
		}
		if err != nil {
			b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s particles file %s is no NSGo Game effect it can use: %v", tag, p.File, err), "write the effect's emitters inline, or keep it under -root")
			return nil, nil, errMissing
		}
	} else if _, err := particles.UnmarshalConfigYAML(data); err != nil {
		b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s particles file %s is no NSGo Game emitter: %v", tag, p.File, err), "give a .particles.yaml, an .effect.yaml or a kiln emitter .json")
		return nil, nil, errMissing
	}
	rep := &ParticlesReport{Source: p.File}
	if rel := b.inPlace(src); rel != "" {
		out.File, rep.File, rep.Kind = rel, rel, "inplace"
		return out, rep, nil
	}
	disk, rel, err := b.place("particles", tag, suffix)
	if err != nil {
		return nil, nil, err
	}
	b.res.Assets = append(b.res.Assets, Asset{disk, data})
	out.File, rep.File, rep.Kind = rel, rel, "copy"
	return out, rep, nil
}

func (b *builder) sound(tag string, s *Sound) (*cues.Sound, *SoundReport, error) {
	out := &cues.Sound{Loop: s.Loop}
	rep := &SoundReport{Loop: s.Loop}
	var snd mediasfx.Sound
	switch {
	case s.Preset != "":
		pr, _ := mediasfx.LookupPreset(s.Preset)
		seed := s.Seed
		if seed == 0 {
			seed = 1
		}
		snd = mediasfx.Sound{Version: mediasfx.SoundVersion, Preset: pr.Name, SampleRate: mediasfx.SynthRate, Bits: 16, Params: mediasfx.Generate(pr, seed)}
		rep.Source, rep.Kind = s.Preset, "preset"
	case strings.EqualFold(ext(s.File), ".json"):
		_, data, err := b.source(tag, "sound", s.File)
		if err != nil {
			return nil, nil, err
		}
		snd, err = mediasfx.DecodeSound(data)
		if err != nil {
			b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s sound file %s is no kiln sfx params file: %v", tag, s.File, err), "write it with kiln sfx")
			return nil, nil, errMissing
		}
		rep.Source, rep.Kind = s.File, "params"
	default:
		src, data, err := b.source(tag, "sound", s.File)
		if err != nil {
			return nil, nil, err
		}
		rep.Source = s.File
		if rel := b.inPlace(src); rel != "" {
			out.File, rep.File, rep.Kind = rel, rel, "inplace"
			return out, rep, nil
		}
		if strings.HasSuffix(strings.ToLower(s.File), ".sound.yaml") {
			b.diag(diag.Error, diag.CodeCueMissingSource, diag.StageInspect, tag, fmt.Sprintf("cue %s sound definition %s lies outside -root, and the clip it names would not come with a copy", tag, s.File), "keep the .sound.yaml under -root, or name its clip")
			return nil, nil, errMissing
		}
		disk, rel, err := b.place("sounds", tag, strings.ToLower(filepath.Ext(s.File)))
		if err != nil {
			return nil, nil, err
		}
		b.res.Assets = append(b.res.Assets, Asset{disk, data})
		out.File, rep.File, rep.Kind = rel, rel, "copy"
		return out, rep, nil
	}
	if s.LUFS != nil {
		v := *s.LUFS
		snd.LUFS = &v
	}
	r, err := mediasfx.Render(snd)
	if err != nil {
		return nil, nil, fmt.Errorf("cuekit: cue %s sound: %w", tag, err)
	}
	var wav bytes.Buffer
	if err := mediasfx.EncodeWAV(&wav, r.Buf, snd.Bits); err != nil {
		return nil, nil, err
	}
	params, err := snd.Encode()
	if err != nil {
		return nil, nil, err
	}
	disk, rel, err := b.place("sounds", tag, ".wav")
	if err != nil {
		return nil, nil, err
	}
	pdisk := strings.TrimSuffix(disk, ".wav") + ".json"
	b.res.Assets = append(b.res.Assets, Asset{disk, wav.Bytes()}, Asset{pdisk, params})
	out.File, rep.File, rep.Params = rel, rel, strings.TrimSuffix(rel, ".wav")+".json"
	rep.Seconds = round4(float64(r.Buf.Frames()) / float64(r.Buf.SampleRate))
	return out, rep, nil
}

func (b *builder) shake(tag string, s *Shake) (*cues.Shake, *ShakeReport) {
	spec := shakePresets[s.Preset]
	if s.Amplitude != nil {
		spec.amplitude = *s.Amplitude
	}
	if d, _ := duration(s.Duration, true); d > 0 {
		spec.duration = d
	}
	cs := &cues.Shake{Amplitude: spec.amplitude, Duration: cues.Duration(spec.duration)}
	tr := traceShake(tag, *cs)
	b.res.Shakes[tag] = tr
	rep := &ShakeReport{Preset: s.Preset, Amplitude: spec.amplitude, Duration: spec.duration.String(), Peak: round4(tr.Peak)}
	var over []string
	if tr.Peak > b.o.MaxShake {
		over = append(over, fmt.Sprintf("moves the camera %s world units, over -max-shake %s", fnum(tr.Peak), fnum(b.o.MaxShake)))
	}
	if spec.duration > b.o.MaxShakeTime {
		over = append(over, fmt.Sprintf("lasts %s, over -max-shake-time %s", spec.duration, b.o.MaxShakeTime))
	}
	rep.Comfortable = len(over) == 0
	if !rep.Comfortable {
		b.diag(diag.Warning, diag.CodeCueShakeStrong, diag.StageSweep, tag, fmt.Sprintf("cue %s's shake %s, which can make players motion sick", tag, strings.Join(over, " and ")), "lower its amplitude or duration, or offer a setting that scales shakes down")
	}
	return cs, rep
}

func (b *builder) flash(tag string, fl *Flash) (*cues.Flash, *FlashReport, error) {
	color, dur := fl.Color, time.Duration(0)
	if fl.Preset != "" {
		c, _ := FlashColor(fl.Preset)
		if color == "" {
			color = c
		}
		dur = flashPresets[fl.Preset]
	}
	if d, _ := duration(fl.Duration, true); d > 0 {
		dur = d
	}
	rate, cover := fl.Rate, fl.Coverage
	if rate == 0 {
		rate = DefaultFlashRate
	}
	if cover == 0 {
		cover = DefaultCoverage
	}
	cf := &cues.Flash{Color: color, Duration: cues.Duration(dur)}
	res, err := analyseFlash(tag, *cf, rate, cover, b.res.Background)
	if err != nil {
		return nil, nil, err
	}
	rep := &FlashReport{Preset: fl.Preset, Color: color, Duration: dur.String(), Rate: rate, Coverage: cover, Pass: res.Pass, MaxFlashes: max(res.General.MaxFlashes, res.Red.MaxFlashes), MaxArea: max(res.General.MaxArea, res.Red.MaxArea), Windows: res.Windows}
	if !res.Pass {
		kind := "general"
		if !res.Red.Pass {
			kind = "red"
		}
		b.diag(diag.Error, diag.CodeCueFlashHazard, diag.StageSweep, tag, fmt.Sprintf("cue %s's %s flash, fired %s times a second over %s%% of the screen, makes %s %s flashes a second over more than a quarter of it, which can trigger photosensitive seizures", tag, color, fnum(rate), fnum(100*cover), fnum(rep.MaxFlashes), kind), "shorten the flash, lower its contrast with the background, or let it fire at most 3 times a second")
	}
	return cf, rep, nil
}

func ext(file string) string { return filepath.Ext(file) }

func errOr(err error, s string) string {
	if err != nil {
		return err.Error()
	}
	return s
}
