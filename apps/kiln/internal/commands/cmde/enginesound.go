package cmde

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaengine"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// EnginesoundCommand synthesizes seamless vehicle engine loops at RPM steps for crossfading at runtime.
var EnginesoundCommand = &clikit.Command{
	Name:    "enginesound",
	Summary: "Synthesize a set of seamless vehicle engine loops at RPM steps for runtime crossfading, as FMOD and Wwise engine designers and REV-style loop sets do: firing pulses with per-cylinder jitter through exhaust resonances, with intake and mechanical noise, each loop a whole number of engine cycles, written as 16-bit WAVs with loop points and a YAML manifest of each loop's RPM and the crossfade ranges between neighbours",
	Define:  enginesoundDefine,
}

// Playback rates NSGo's audio Playback.SetRate accepts (nsgo core/audioplayback.go).
const (
	minPlaybackRate = 0.5
	maxPlaybackRate = 2.0
)

type enginesoundResult struct {
	clikit.Result
	Manifest   string                     `json:"manifest"`
	SoundBlend string                     `json:"soundBlend"`
	Engine     mediaengine.ManifestEngine `json:"engine"`
	SampleRate int                        `json:"sampleRate"`
	Loops      []mediaengine.ManifestLoop `json:"loops"`
	Crossfades []mediaengine.ManifestFade `json:"crossfades"`
	Notes      []string                   `json:"notes,omitempty"`
}

func enginesoundDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset    string
		cylinders int
		idle, top float64
		load      string
		outDir    string
		name      string
		asJSON    bool
		o         = mediaengine.DefaultOptions(mediaengine.Engine{})
	)
	fs.StringVar(&preset, "preset", "inline4", "engine `name`: "+strings.Join(mediaengine.PresetNames(), ", "))
	fs.IntVar(&cylinders, "cylinders", 0, "cylinder `count` (pole pairs for electric); 0 keeps the preset's, another count fires evenly")
	fs.Float64Var(&idle, "idle-rpm", 0, "lowest step's `rpm`; 0 keeps the preset's")
	fs.Float64Var(&top, "max-rpm", 0, "highest step's `rpm`; 0 keeps the preset's")
	fs.IntVar(&o.Steps, "steps", o.Steps, "`number` of RPM steps from idle to max, spaced by equal pitch ratios")
	fs.StringVar(&load, "load", "on", "`load` of the loops: on (throttle open), off (coasting, with afterfire pops) or both")
	fs.IntVar(&o.LoopMs, "loop-ms", o.LoopMs, "length each loop aims at in `ms`, rounded to whole engine cycles")
	fs.IntVar(&o.Rate, "rate", o.Rate, "sample rate in `Hz`")
	fs.Float64Var(&o.Crossfade, "crossfade", o.Crossfade, "`share` of each pitch interval between neighbouring steps that they crossfade over (0..1)")
	fs.Uint64Var(&o.Seed, "seed", o.Seed, "random `seed`; the same flags and seed write the same bytes")
	fs.StringVar(&outDir, "o", ".", "output `dir` for the loops, <name>.engine.yaml and <name>.soundblend.yaml")
	fs.StringVar(&name, "name", "", "file name `prefix` of the loops and manifest; empty uses the preset's name")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("enginesound takes no arguments, got %q; pick the engine with -preset", args)
		}
		e, ok := mediaengine.LookupPreset(preset)
		if !ok {
			return clikit.Usagef("-preset must be one of %s, got %q", strings.Join(mediaengine.PresetNames(), ", "), preset)
		}
		if cylinders != 0 {
			e = e.WithCylinders(cylinders)
		}
		if idle != 0 {
			e.IdleRPM = idle
		}
		if top != 0 {
			e.MaxRPM = top
		}
		switch load {
		case "on":
			o.OnLoad, o.OffLoad = true, false
		case "off":
			o.OnLoad, o.OffLoad = false, true
		case "both":
			o.OnLoad, o.OffLoad = true, true
		default:
			return clikit.Usagef("-load must be on, off or both, got %q", load)
		}
		if name == "" {
			name = e.Name
		}
		if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		}
		o.Engine = e
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		loops := mediaengine.Synthesize(o)
		m := mediaengine.BuildManifest(o, name, loops)
		for _, l := range loops {
			var wav bytes.Buffer
			if err := audioconv.EncodeWAV(&wav, l.Buf); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(filepath.Join(outDir, mediaengine.LoopFile(name, l)), wav.Bytes()); err != nil {
				return err
			}
		}
		data, err := m.Encode()
		if err != nil {
			return err
		}
		manifest := filepath.Join(outDir, name+".engine.yaml")
		if err := mediaexr.WriteFile(manifest, data); err != nil {
			return err
		}
		blend, notes, err := writeSoundBlend(outDir, name, data)
		if err != nil {
			return err
		}

		doc := enginesoundResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "enginesound", Diagnostics: []diag.Diagnostic{}}, Manifest: manifest, SoundBlend: blend, Engine: m.Engine, SampleRate: m.SampleRate, Loops: m.Loops, Crossfades: m.Crossfades, Notes: notes}
		for _, l := range m.Loops {
			if l.MinRate < minPlaybackRate || l.MaxRate > maxPlaybackRate {
				doc.Notes = append(doc.Notes, fmt.Sprintf("%s plays at rates %.2f..%.2f, outside the %g..%g NSGo's Playback.SetRate accepts; use more -steps", l.File, l.MinRate, l.MaxRate, minPlaybackRate, maxPlaybackRate))
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, l := range doc.Loops {
				fmt.Fprintf(w, "%s: %s load, %.1f rpm, %d cycles (%d firings at %.2f Hz) in %.3f s, plays %.0f..%.0f rpm\n", l.File, l.Load, l.RPM, l.Cycles, l.Firings, l.FiringHz, l.Seconds, l.MinRPM, l.MaxRPM)
			}
			fmt.Fprintf(w, "manifest: %d loops, %d crossfades -> %s\n", len(doc.Loops), len(doc.Crossfades), doc.Manifest)
			fmt.Fprintf(w, "sound blend: %s\n", doc.SoundBlend)
			for _, n := range doc.Notes {
				fmt.Fprintln(w, "note:", n)
			}
		})
	}
}

// writeSoundBlend writes <name>.soundblend.yaml into outDir, the NSGo Game sound blend resource.ParseKilnEngine reads from the manifest, its layers named from the project root: the nearest directory at or above outDir holding game.yaml, else outDir itself, which the note says.
func writeSoundBlend(outDir, name string, manifest []byte) (string, []string, error) {
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return "", nil, err
	}
	root, found := abs, false
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			root, found = d, true
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	var notes []string
	if !found {
		notes = append(notes, fmt.Sprintf("nsgo: no %s at or above %s, so %s.soundblend.yaml names its loops relative to %s, as if it were the project's root", project.FileName, outDir, name, outDir))
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", nil, err
	}
	blend, err := resource.ParseKilnEngine(manifest, filepath.ToSlash(rel))
	if err != nil {
		return "", nil, fmt.Errorf("enginesound: NSGo Game does not read the manifest: %w", err)
	}
	data, err := resource.Encode(blend)
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(outDir, name+".soundblend.yaml")
	return path, notes, mediaexr.WriteFile(path, data)
}
