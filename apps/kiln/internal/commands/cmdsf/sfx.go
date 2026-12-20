package cmdsf

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// SfxCommand synthesizes retro sound effects with sfxr's model.
var SfxCommand = &clikit.Command{
	Name:    "sfx",
	Args:    "<preset|params.json> | mutate <params.json>",
	Summary: "Synthesize retro game sound effects as sfxr does (pickup, laser, explosion, powerup, hit, jump, blip, random), with seeded variants and their NSGo Game sound cue, an optional audio sprite and loudness normalization, writing each WAV with a params file that renders it again byte for byte",
	Define:  sfxDefine,
}

// maxVariants bounds -variants.
const maxVariants = 999

type sfxFile struct {
	Name             string   `json:"name"`
	Variant          int      `json:"variant"`
	WAV              string   `json:"wav"`
	Params           string   `json:"params"`
	Preset           string   `json:"preset,omitempty"`
	Wave             string   `json:"wave"`
	StartHz          float64  `json:"startHz"`
	SampleRate       int      `json:"sampleRate"`
	Bits             int      `json:"bits"`
	Frames           int      `json:"frames"`
	Seconds          float64  `json:"seconds"`
	PeakDBFS         *float64 `json:"peakDBFS"`
	TruePeakDBTP     *float64 `json:"truePeakDBTP"`
	LUFS             *float64 `json:"lufs"`
	GainDB           float64  `json:"gainDB,omitempty"`
	Limited          bool     `json:"limited,omitempty"`
	SpriteStartFrame *int     `json:"spriteStartFrame,omitempty"`
	Notes            []string `json:"notes,omitempty"`
}

type sfxSprite struct {
	File       string  `json:"file"`
	Manifest   string  `json:"manifest"`
	Howler     string  `json:"howler"`
	Phaser     string  `json:"phaser"`
	SampleRate int     `json:"sampleRate"`
	Frames     int     `json:"frames"`
	Seconds    float64 `json:"seconds"`
	GapFrames  int     `json:"gapFrames"`
}

type sfxResult struct {
	clikit.Result
	Files          []sfxFile  `json:"files"`
	Sprite         *sfxSprite `json:"sprite,omitempty"`
	Cue            *sfxCue    `json:"cue,omitempty"`
	Notes          []string   `json:"notes,omitempty"`
	ImportSidecars []string   `json:"importSidecars,omitempty"`
}

// optFloat is a float flag that records whether it was given.
type optFloat struct {
	set bool
	v   float64
}

func (o *optFloat) String() string {
	if o == nil || !o.set {
		return ""
	}
	return strconv.FormatFloat(o.v, 'g', -1, 64)
}

func (o *optFloat) Set(s string) error {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("want a finite number, got %q", s)
	}
	o.set, o.v = true, v
	return nil
}

func level(v float64) *float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return nil
	}
	r := math.Round(v*1000) / 1000
	return &r
}

func readSound(path string) (mediasfx.Sound, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return mediasfx.Sound{}, err
	}
	s, err := mediasfx.DecodeSound(data)
	if err != nil {
		return mediasfx.Sound{}, clikit.Usagef("%s: %v", path, err)
	}
	return s, nil
}

func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func writeWAV(bits int) func(string, *audioconv.Buffer) error {
	return func(path string, buf *audioconv.Buffer) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return mediasfx.EncodeWAV(w, buf, bits) })
	}
}

func sfxDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		outDir   string
		name     string
		seed     int64
		variants int
		amount   float64
		rate     int
		bits     int
		lufs     optFloat
		sprite   string
		gap      time.Duration
		cue      bool
		spatial  cueSpatial
		imports  string
		asJSON   bool
	)
	fs.StringVar(&outDir, "o", ".", "output `dir` for <name>.wav and its <name>.json params file")
	fs.StringVar(&name, "name", "", "base `name` of the files (default the preset as typed, the params file's name, or <params>-mutant for mutate)")
	fs.Int64Var(&seed, "seed", 1, "`seed` of the preset, random and mutate draws and of the variants; the same seed writes the same bytes")
	fs.IntVar(&variants, "variants", 1, "write `N` sounds, <name>-1 to <name>-N with the numbers zero-padded to one width: the first is the sound itself and the rest are seeded mutations of it")
	fs.Float64Var(&amount, "mutate", 0.05, "how far a mutation moves each parameter it changes, up to this `amount` either way (sfxr's 0.05), for mutate and -variants")
	fs.IntVar(&rate, "rate", mediasfx.SynthRate, "sample `rate` in Hz; sfxr synthesizes at 44100 and other rates are resampled with a band-limited filter (default the params file's, else 44100)")
	fs.IntVar(&bits, "bits", 16, "`bits` per sample, 8 or 16, both dithered with TPDF dither (default the params file's, else 16)")
	fs.Var(&lufs, "lufs", "normalize each sound to this integrated `loudness` in LUFS under a -1 dBTP true-peak ceiling, as kiln audiopack does (default the params file's, else none)")
	fs.StringVar(&sprite, "sprite", "", "also pack the sounds into this audio sprite `file` (.wav), with <name>.json, <name>.howler.json and <name>.phaser.json beside it, as kiln audiopack -sprite does")
	fs.DurationVar(&gap, "gap", 250*time.Millisecond, "`duration` of silence between sounds in -sprite")
	fs.BoolVar(&cue, "cue", true, "with -variants above 1, also write <name>.sound.yaml, an NSGo Game sound cue playing the variants at random without repeats, with the preset's pitch and volume jitter and voice limit, naming them from the project root, the nearest directory at or above -o holding game.yaml")
	fs.Var(&spatial, "spatial", "give the -cue a 3D falloff: full volume within the first of these `near,far` distances, falling inversely to silence at the second")
	fs.StringVar(&imports, "import-sidecar", "", mediaaudioprep.ImportSidecarUsage+"; the level is set with -lufs or a params file's lufs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		presets := strings.Join(mediasfx.PresetNames(), ", ")
		var (
			base     mediasfx.Sound
			defName  string
			fromFile bool
		)
		switch {
		case len(args) == 2 && args[0] == "mutate":
			src, err := readSound(args[1])
			if err != nil {
				return err
			}
			base = src
			base.Params = mediasfx.Mutate(src.Params, amount, seed)
			defName = baseName(args[1]) + "-mutant"
			fromFile = true
		case len(args) == 1 && args[0] == "mutate":
			return clikit.Usagef("mutate takes the params file of the sound to mutate, such as kiln sfx mutate out/laser.json")
		case len(args) == 1 && strings.EqualFold(filepath.Ext(args[0]), ".json"):
			src, err := readSound(args[0])
			if err != nil {
				return err
			}
			base, defName, fromFile = src, baseName(args[0]), true
		case len(args) == 1:
			p, ok := mediasfx.LookupPreset(args[0])
			if !ok {
				return clikit.Usagef("no preset %q; the presets are %s, and mutate <params.json>", args[0], presets)
			}
			base = mediasfx.Sound{Version: mediasfx.SoundVersion, Preset: p.Name, Params: mediasfx.Generate(p, seed)}
			defName = strings.ToLower(args[0])
		default:
			return clikit.Usagef("sfx takes one preset (%s), a params .json file, or mutate <params.json>", presets)
		}
		if !fromFile || set["rate"] {
			base.SampleRate = rate
		}
		if !fromFile || set["bits"] {
			base.Bits = bits
		}
		if lufs.set {
			v := lufs.v
			base.LUFS = &v
		}
		if name == "" {
			name = defName
		}
		if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		}
		if variants < 1 || variants > maxVariants {
			return clikit.Usagef("-variants must lie in 1..%d, got %d", maxVariants, variants)
		}
		if math.IsNaN(amount) || amount <= 0 || amount > 1 {
			return clikit.Usagef("-mutate must lie in 0..1 and above 0, got %g", amount)
		}
		if sprite != "" && !strings.EqualFold(filepath.Ext(sprite), ".wav") {
			return clikit.Usagef("-sprite must end in .wav, got %q", sprite)
		}
		if spatial.set && (!cue || variants < 2) {
			return clikit.Usagef("-spatial needs a cue: -variants above 1 and -cue")
		}
		if gap < 0 {
			return clikit.Usagef("-gap must not be negative, got %v", gap)
		}
		if err := base.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		nsgo, err := mediaaudioprep.ParseImportSidecar("import-sidecar", imports)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		doc := sfxResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "sfx", Diagnostics: []diag.Diagnostic{}}, Files: []sfxFile{}}
		width := len(strconv.Itoa(variants))
		var clips []mediaaudioprep.SpriteClip
		var wavs []string
		write := func(bits int) func(string, *audioconv.Buffer) error {
			w := writeWAV(bits)
			if !nsgo {
				return w
			}
			return func(path string, buf *audioconv.Buffer) error {
				if err := w(path, buf); err != nil {
					return err
				}
				p, err := mediaaudioprep.WriteImportSidecar(path, base.LUFS != nil)
				if err != nil {
					return err
				}
				doc.ImportSidecars = append(doc.ImportSidecars, p)
				return nil
			}
		}
		for i := 1; i <= variants; i++ {
			s := base
			s.Params = mediasfx.Variant(base.Params, seed, i, amount)
			n := name
			if variants > 1 {
				n = fmt.Sprintf("%s-%0*d", name, width, i)
			}
			r, err := mediasfx.Render(s)
			if err != nil {
				return err
			}
			params, err := s.Encode()
			if err != nil {
				return err
			}
			wav, js := filepath.Join(outDir, n+".wav"), filepath.Join(outDir, n+".json")
			if err := write(s.Bits)(wav, r.Buf); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(js, params); err != nil {
				return err
			}
			f := sfxFile{
				Name: n, Variant: i, WAV: wav, Params: js, Preset: s.Preset, Wave: string(s.Params.Wave),
				StartHz:    math.Round(mediasfx.Hz(s.Params.Frequency)*100) / 100,
				SampleRate: r.Buf.SampleRate, Bits: s.Bits, Frames: r.Buf.Frames(), Seconds: float64(r.Buf.Frames()) / float64(r.Buf.SampleRate),
				PeakDBFS: level(r.Buf.PeakDBFS()), TruePeakDBTP: level(mediaaudioprep.DB(mediaaudioprep.TruePeak(r.Buf))), LUFS: level(mediaaudioprep.IntegratedLoudness(r.Buf)),
				GainDB: math.Round(r.Prep.GainDB*1000) / 1000, Limited: r.Prep.Limited, Notes: r.Prep.Notes,
			}
			if f.PeakDBFS == nil {
				f.Notes = append(f.Notes, "the sound is silent")
			}
			doc.Files = append(doc.Files, f)
			clips = append(clips, mediaaudioprep.SpriteClip{Name: n, Buf: r.Buf})
			wavs = append(wavs, wav)
		}

		if cue && variants > 1 {
			c, notes, err := writeSfxCue(outDir, name, base.Preset, wavs, spatial)
			if err != nil {
				return err
			}
			doc.Cue, doc.Notes = c, notes
		}

		if sprite != "" {
			gapFrames := int(math.Round(gap.Seconds() * float64(base.SampleRate)))
			buf, entries, err := mediaaudioprep.BuildSprite(clips, gapFrames)
			if err != nil {
				return err
			}
			files, err := mediaaudioprep.WriteSprite(sprite, buf, gapFrames, entries, write(base.Bits))
			if err != nil {
				return err
			}
			for i := range entries {
				start := entries[i].StartFrame
				doc.Files[i].SpriteStartFrame = &start
			}
			doc.Sprite = &sfxSprite{File: files.File, Manifest: files.Manifest, Howler: files.Howler, Phaser: files.Phaser, SampleRate: buf.SampleRate, Frames: buf.Frames(), Seconds: float64(buf.Frames()) / float64(buf.SampleRate), GapFrames: gapFrames}
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, f := range doc.Files {
				fmt.Fprintf(w, "%s: %s from %.0f Hz, %.3f s, peak %s dBFS, %s LUFS, %d Hz %d-bit -> %s, %s\n", f.Name, f.Wave, f.StartHz, f.Seconds, fmtLevel(f.PeakDBFS), fmtLevel(f.LUFS), f.SampleRate, f.Bits, f.WAV, f.Params)
				for _, n := range f.Notes {
					fmt.Fprintf(w, "%s: %s\n", f.Name, n)
				}
			}
			if s := doc.Sprite; s != nil {
				fmt.Fprintf(w, "sprite: %d sounds, %.3f s -> %s, %s, %s, %s\n", len(doc.Files), s.Seconds, s.File, s.Manifest, s.Howler, s.Phaser)
			}
			if c := doc.Cue; c != nil {
				fmt.Fprintf(w, "cue: %d variants, pitch %g to %g, volume %g to %g, %d voices each -> %s\n", len(c.Sources), c.Pitch[0], c.Pitch[1], c.Volume[0], c.Volume[1], c.Limit, c.File)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(w, n)
			}
			for _, p := range doc.ImportSidecars {
				fmt.Fprintln(w, "wrote", p)
			}
		})
	}
}

func fmtLevel(v *float64) string {
	if v == nil {
		return "-inf"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}
