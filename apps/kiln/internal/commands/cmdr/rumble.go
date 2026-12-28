package cmdr

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediarumble"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// RumbleCommand derives controller rumble and haptic patterns from sound effects.
var RumbleCommand = &clikit.Command{
	Name:    "rumble",
	Args:    "<file.wav|dir|sfx.json|sprite.json>...",
	Summary: "Derive controller rumble and haptic patterns from sound effects, as Core Haptics export tools, Nice Vibrations and Wwise motion do: the heavy and light motors follow the sound's low and high band envelopes with pulses at its transients, written as NSGo Game rumble steps (JSON and Go), Apple AHAP or Nice Vibrations .haptic, with a preview plot",
	Define:  rumbleDefine,
}

// rumbleFormats are the -format values and the extension each writes.
var rumbleFormats = map[string]string{"nsgo": ".rumble.yaml", "ahap": ".ahap", "unity": ".haptic"}

type rumbleClipResult struct {
	Name       string   `json:"name"`
	Input      string   `json:"input"`
	Output     string   `json:"output"`
	Preview    string   `json:"preview,omitempty"`
	SourceMs   int      `json:"sourceMs"`
	DurationMs int      `json:"durationMs"`
	Truncated  bool     `json:"truncated,omitempty"`
	Steps      int      `json:"steps"`
	Transients int      `json:"transients"`
	PeakLow    float64  `json:"peakLow"`
	PeakHigh   float64  `json:"peakHigh"`
	Notes      []string `json:"notes,omitempty"`
}

type rumbleResult struct {
	clikit.Result
	Format string             `json:"format"`
	Clips  []rumbleClipResult `json:"clips"`
	Go     string             `json:"go,omitempty"`
}

// rumbleClip is one sound to derive a pattern from.
type rumbleClip struct {
	name, input string
	buf         *audioconv.Buffer
}

func rumbleDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	d := mediarumble.DefaultOptions()
	var (
		o       = d
		outDir  string
		form    string
		goPath  string
		goPkg   string
		preview string
		asJSON  bool
	)
	fs.StringVar(&outDir, "o", ".", "output `dir` for each clip's pattern, <name>.rumble.yaml, <name>.ahap or <name>.haptic by -format")
	fs.StringVar(&form, "format", "nsgo", "pattern `format`: nsgo (an NSGo Game rumble pattern, which input.LoadRumblePatternFS reads for Haptics.PlayPattern), ahap (Apple Core Haptics) or unity (Nice Vibrations .haptic)")
	fs.StringVar(&goPath, "go", "", "also write every clip's steps as []input.RumbleStep variables for Haptics.PlayPattern to this .go `file`")
	fs.StringVar(&goPkg, "go-package", "rumble", "package `name` of the -go file")
	fs.StringVar(&preview, "preview", "", "plot the waveform, both motors and the transients to this `file` (.png); with several clips, <file>-<name>.png each")
	fs.IntVar(&o.StepMs, "step-ms", d.StepMs, "step length in `ms`; the motors change at most once a step (NSGo Game's 50 ms mobile pulse interval)")
	fs.IntVar(&o.MaxMs, "max-ms", d.MaxMs, "longest pattern in `ms`; the rest of a longer sound is left out (0 for no limit)")
	fs.Float64Var(&o.Gain, "gain", d.Gain, "`factor` on every strength after the envelope is normalized to the clip's peak; strengths stay within 0..1")
	fs.Float64Var(&o.Gamma, "gamma", d.Gamma, "`exponent` on the normalized envelope; below 1 lifts quiet tails, above 1 keeps only the loud part")
	fs.Float64Var(&o.Threshold, "threshold", d.Threshold, "turn a motor off below this `strength` (0..1)")
	fs.Float64Var(&o.CrossoverHz, "crossover", d.CrossoverHz, "`Hz` splitting the low band, which drives the heavy motor, from the high band, which drives the light motor")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		ext, ok := rumbleFormats[form]
		if !ok {
			return clikit.Usagef("-format must be nsgo, ahap or unity, got %q", form)
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		if goPath != "" && filepath.Ext(goPath) != ".go" {
			return clikit.Usagef("-go must end in .go, got %q", goPath)
		}
		if goPath != "" {
			// Before any pattern is written.
			if _, err := mediarumble.GoSource(goPkg, nil); err != nil {
				return clikit.Usagef("-go-package: %v", err)
			}
		}
		if len(args) == 0 {
			return clikit.Usagef("rumble takes WAV files, directories of them, kiln sfx params files or kiln audiopack sprite manifests")
		}
		clips, err := rumbleInputs(args)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		doc := rumbleResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "rumble", Diagnostics: []diag.Diagnostic{}}, Format: form, Clips: []rumbleClipResult{}}
		var goClips []mediarumble.GoClip
		for _, c := range clips {
			an, err := mediarumble.Analyze(c.buf, o)
			if err != nil {
				return clikit.Usagef("%s: %v", c.input, err)
			}
			var data []byte
			switch form {
			case "nsgo":
				data, err = mediarumble.NSGoYAML(an)
			case "ahap":
				data, err = mediarumble.AHAP(an, c.name+" from "+filepath.ToSlash(c.input)+" by kiln rumble")
			case "unity":
				data, err = mediarumble.Haptic(an, filepath.ToSlash(c.input))
			}
			if err != nil {
				return err
			}
			r := rumbleClipResult{Name: c.name, Input: c.input, Output: filepath.Join(outDir, c.name+ext), SourceMs: an.SourceMs, DurationMs: an.DurationMs, Truncated: an.Truncated, Steps: len(an.Steps), Transients: len(an.Transients)}
			if err := mediaexr.WriteFile(r.Output, data); err != nil {
				return err
			}
			for _, s := range an.Steps {
				r.PeakLow, r.PeakHigh = max(r.PeakLow, s.Low), max(r.PeakHigh, s.High)
			}
			if an.Truncated {
				r.Notes = append(r.Notes, fmt.Sprintf("the sound lasts %d ms; the pattern stops at -max-ms %d", an.SourceMs, an.DurationMs))
			}
			if len(an.Steps) == 0 {
				r.Notes = append(r.Notes, "the sound is silent or below -threshold, so the pattern has no steps")
			}
			if preview != "" {
				r.Preview = preview
				if len(clips) > 1 {
					r.Preview = strings.TrimSuffix(preview, filepath.Ext(preview)) + "-" + c.name + ".png"
				}
				if err := os.MkdirAll(filepath.Dir(r.Preview), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(r.Preview, mediarumble.Preview(an, strings.ToUpper(c.name))); err != nil {
					return err
				}
			}
			doc.Clips = append(doc.Clips, r)
			goClips = append(goClips, mediarumble.GoClip{Name: c.name, Source: filepath.ToSlash(c.input), Steps: an.Steps})
		}
		if goPath != "" {
			src, err := mediarumble.GoSource(goPkg, goClips)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(goPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(goPath, src); err != nil {
				return err
			}
			doc.Go = goPath
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, c := range doc.Clips {
				fmt.Fprintf(w, "%s: %d steps, %d transients over %d ms, peak low %.2f high %.2f -> %s", c.Name, c.Steps, c.Transients, c.DurationMs, c.PeakLow, c.PeakHigh, c.Output)
				if c.Preview != "" {
					fmt.Fprintf(w, ", %s", c.Preview)
				}
				fmt.Fprintln(w)
				for _, n := range c.Notes {
					fmt.Fprintf(w, "%s: %s\n", c.Name, n)
				}
			}
			if doc.Go != "" {
				fmt.Fprintf(w, "go: %d patterns -> %s\n", len(doc.Clips), doc.Go)
			}
		})
	}
}

// rumbleInputs expands the arguments into clips: a WAV is one clip; a directory adds its *.wav files in name order, splitting a kiln audiopack or kiln sfx sprite into its clips when its manifest sits beside it; a .json is a sprite manifest, split into its clips, or a kiln sfx params file, rendered as kiln sfx renders it.
func rumbleInputs(args []string) ([]rumbleClip, error) {
	var clips []rumbleClip
	for _, arg := range args {
		st, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		switch {
		case st.IsDir():
			entries, err := os.ReadDir(arg)
			if err != nil {
				return nil, err
			}
			var wavs []string
			for _, e := range entries {
				if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".wav") {
					wavs = append(wavs, e.Name())
				}
			}
			if len(wavs) == 0 {
				return nil, clikit.Usagef("%s holds no .wav files", arg)
			}
			slices.Sort(wavs)
			for _, w := range wavs {
				path := filepath.Join(arg, w)
				manifest := strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
				if m, ok := readSpriteManifest(manifest); ok && m.File == w {
					cs, err := spriteClips(manifest, m)
					if err != nil {
						return nil, err
					}
					clips = append(clips, cs...)
					continue
				}
				c, err := wavClip(path)
				if err != nil {
					return nil, err
				}
				clips = append(clips, c)
			}
		case strings.EqualFold(filepath.Ext(arg), ".json"):
			if m, ok := readSpriteManifest(arg); ok {
				cs, err := spriteClips(arg, m)
				if err != nil {
					return nil, err
				}
				clips = append(clips, cs...)
				continue
			}
			data, err := os.ReadFile(arg)
			if err != nil {
				return nil, err
			}
			s, err := mediasfx.DecodeSound(data)
			if err != nil {
				return nil, clikit.Usagef("%s is neither a kiln audiopack sprite manifest nor a kiln sfx params file: %v", arg, err)
			}
			r, err := mediasfx.Render(s)
			if err != nil {
				return nil, err
			}
			clips = append(clips, rumbleClip{name: baseName(arg), input: arg, buf: r.Buf})
		case strings.EqualFold(filepath.Ext(arg), ".wav"):
			c, err := wavClip(arg)
			if err != nil {
				return nil, err
			}
			clips = append(clips, c)
		default:
			return nil, clikit.Usagef("%s: rumble reads WAV, a kiln sfx params .json or a kiln audiopack sprite manifest .json; NSGo Game decodes no OGG or MP3, so convert it to WAV first", arg)
		}
	}
	seen := map[string]string{}
	for _, c := range clips {
		if prev, dup := seen[c.name]; dup {
			return nil, clikit.Usagef("two clips are named %s (%s and %s), and their patterns would overwrite each other; rumble them into separate -o directories", c.name, prev, c.input)
		}
		seen[c.name] = c.input
	}
	return clips, nil
}

func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func wavClip(path string) (rumbleClip, error) {
	buf, err := audioconv.ReadWAVFile(path)
	if err != nil {
		return rumbleClip{}, lfsguard.Explain(path, clikit.Usagef("%s: %v", path, err))
	}
	return rumbleClip{name: baseName(path), input: path, buf: buf}, nil
}

// readSpriteManifest reads path as the Kiln sprite manifest kiln audiopack -sprite and kiln sfx -sprite write, reporting false for anything else.
func readSpriteManifest(path string) (mediaaudioprep.SpriteManifest, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return mediaaudioprep.SpriteManifest{}, false
	}
	var m mediaaudioprep.SpriteManifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&m) != nil || m.Version != 1 || m.File == "" || m.Clips == nil {
		return mediaaudioprep.SpriteManifest{}, false
	}
	return m, true
}

// spriteClips cuts the sprite a manifest describes into its clips.
func spriteClips(manifest string, m mediaaudioprep.SpriteManifest) ([]rumbleClip, error) {
	wav := filepath.Join(filepath.Dir(manifest), filepath.FromSlash(m.File))
	buf, err := audioconv.ReadWAVFile(wav)
	if err != nil {
		return nil, lfsguard.Explain(wav, clikit.Usagef("%s: sprite %s: %v", manifest, wav, err))
	}
	var out []rumbleClip
	for _, e := range m.Clips {
		if e.StartFrame < 0 || e.Frames < 0 || e.StartFrame+e.Frames > buf.Frames() {
			return nil, clikit.Usagef("%s: clip %s spans frames %d..%d, past the sprite's %d", manifest, e.Name, e.StartFrame, e.StartFrame+e.Frames, buf.Frames())
		}
		if e.Name == "" || e.Name != filepath.Base(e.Name) || strings.ContainsAny(e.Name, `/\`) || e.Name == "." || e.Name == ".." {
			return nil, clikit.Usagef("%s: clip name %q is not a plain file name", manifest, e.Name)
		}
		c := &audioconv.Buffer{SampleRate: buf.SampleRate, Channels: buf.Channels}
		c.Samples = slices.Clone(buf.Samples[e.StartFrame*buf.Channels : (e.StartFrame+e.Frames)*buf.Channels])
		out = append(out, rumbleClip{name: e.Name, input: manifest + "#" + e.Name, buf: c})
	}
	return out, nil
}
