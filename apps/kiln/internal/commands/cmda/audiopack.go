package cmda

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabuses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// AudiopackCommand conditions game audio clips and packs them into audio sprites.
var AudiopackCommand = &clikit.Command{
	Name:    "audiopack",
	Args:    "<file.wav|file.ogg|dir>...",
	Summary: "Prepare game audio as Wwise and FMOD do on import: normalize to a BS.1770 loudness under a true-peak ceiling, trim silence at zero crossings, crossfade loops written as smpl loop points, downmix, resample and dither to 16 bits, and pack clips into a WAV audio sprite with Howler.js, Phaser and Kiln JSON",
	Define:  audiopackDefine,
}

type audiopackLoop struct {
	StartFrame    int      `json:"startFrame"`
	EndFrame      int      `json:"endFrame"`
	CrossfadeMs   float64  `json:"crossfadeMs,omitempty"`
	ZeroCrossing  bool     `json:"zeroCrossing"`
	SeamBeforeDB  *float64 `json:"seamBeforeDB,omitempty"`
	SeamAfterDB   *float64 `json:"seamAfterDB,omitempty"`
	SeamTypicalDB *float64 `json:"seamTypicalDB,omitempty"`
}

type audiopackClip struct {
	Name               string            `json:"name"`
	Input              string            `json:"input"`
	Output             string            `json:"output,omitempty"`
	InputSampleRate    int               `json:"inputSampleRate"`
	InputChannels      int               `json:"inputChannels"`
	InputSeconds       float64           `json:"inputSeconds"`
	SampleRate         int               `json:"sampleRate"`
	Channels           int               `json:"channels"`
	Frames             int               `json:"frames"`
	Seconds            float64           `json:"seconds"`
	LUFSBefore         *float64          `json:"lufsBefore"`
	LUFSAfter          *float64          `json:"lufsAfter"`
	TruePeakBefore     *float64          `json:"truePeakBefore"`
	TruePeakAfter      *float64          `json:"truePeakAfter"`
	GainDB             float64           `json:"gainDB"`
	Limited            bool              `json:"limited"`
	LimiterReductionDB float64           `json:"limiterReductionDB,omitempty"`
	TrimmedStartMs     *float64          `json:"trimmedStartMs,omitempty"`
	TrimmedEndMs       *float64          `json:"trimmedEndMs,omitempty"`
	Loop               *audiopackLoop    `json:"loop,omitempty"`
	Dithered           bool              `json:"dithered"`
	SpriteStartFrame   *int              `json:"spriteStartFrame,omitempty"`
	Notes              []string          `json:"notes,omitempty"`
	Caption            *audiopackCaption `json:"caption,omitempty"`
	Bus                string            `json:"bus,omitempty"`
	BusRule            string            `json:"busRule,omitempty"`
	SoundFile          string            `json:"soundFile,omitempty"`
}

type audiopackSprite struct {
	File       string  `json:"file"`
	Manifest   string  `json:"manifest"`
	Howler     string  `json:"howler"`
	Phaser     string  `json:"phaser"`
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	Frames     int     `json:"frames"`
	Seconds    float64 `json:"seconds"`
	GapFrames  int     `json:"gapFrames"`
}

type audiopackResult struct {
	clikit.Result
	Clips          []audiopackClip    `json:"clips"`
	Sprite         *audiopackSprite   `json:"sprite,omitempty"`
	Captions       *audiopackCaptions `json:"captions,omitempty"`
	Buses          *audiopackBuses    `json:"buses,omitempty"`
	ImportSidecars []string           `json:"importSidecars,omitempty"`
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

// parseDB reads a level such as -60dB, -60 dB or -60.
func parseDB(s string) (float64, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(t, "dB"), "db"))
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("want a level such as -60dB, got %q", s)
	}
	return v, nil
}

// parseLoop reads crossfade:<duration> or auto.
func parseLoop(s string) (*mediaaudioprep.LoopSpec, error) {
	if s == "auto" {
		return &mediaaudioprep.LoopSpec{Auto: true}, nil
	}
	d, ok := strings.CutPrefix(s, "crossfade:")
	if !ok {
		return nil, fmt.Errorf("want crossfade:<duration> (such as crossfade:50ms) or auto, got %q", s)
	}
	dur, err := time.ParseDuration(d)
	if err != nil || dur <= 0 {
		return nil, fmt.Errorf("crossfade wants a positive duration such as 50ms, got %q", d)
	}
	return &mediaaudioprep.LoopSpec{CrossfadeSeconds: dur.Seconds()}, nil
}

// audiopackInput says whether name is an input audiopack reads, a .wav or .ogg file.
func audiopackInput(name string) bool {
	ext := filepath.Ext(name)
	return strings.EqualFold(ext, ".wav") || strings.EqualFold(ext, ".ogg")
}

// audiopackInputs expands the arguments into WAV and Ogg Vorbis files: a directory adds its *.wav and *.ogg files (not its subdirectories) in name order.
func audiopackInputs(args []string) ([]string, error) {
	var files []string
	for _, a := range args {
		st, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if st.IsDir() {
			entries, err := os.ReadDir(a)
			if err != nil {
				return nil, err
			}
			var found []string
			for _, e := range entries {
				if !e.IsDir() && audiopackInput(e.Name()) {
					found = append(found, filepath.Join(a, e.Name()))
				}
			}
			if len(found) == 0 {
				return nil, clikit.Usagef("%s holds no .wav or .ogg files", a)
			}
			slices.Sort(found)
			files = append(files, found...)
			continue
		}
		if !audiopackInput(a) {
			return nil, clikit.Usagef("%s: audiopack reads WAV (PCM 8, 16, 24 or 32-bit, or 32 or 64-bit float) and Ogg Vorbis only, as NSGo Game decodes no MP3; convert it first", a)
		}
		files = append(files, a)
	}
	return files, nil
}

func finiteOrNil(v float64) *float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return nil
	}
	r := math.Round(v*1000) / 1000
	return &r
}

func writeWAV(path string, buf *audioconv.Buffer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return audioconv.EncodeWAV(w, buf) })
}

func audiopackDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		outDir  string
		lufs    optFloat
		peak    optFloat
		trim    string
		preroll time.Duration
		loop    string
		mono    bool
		rate    int
		sprite  string
		gap     time.Duration
		imports string
		asJSON  bool
	)
	fs.StringVar(&outDir, "o", "", "output `dir` for the processed clips, one <name>.wav each; -o or -sprite is required")
	fs.Var(&lufs, "lufs", "normalize to this integrated `loudness` in LUFS (ITU-R BS.1770-4, EBU R128), such as -16 for mobile or -23 for broadcast")
	fs.Var(&peak, "true-peak", "true-peak ceiling in `dBTP` (4x oversampled); a limiter acts only where the gain alone would pass it (default -1 with -lufs, none without)")
	fs.StringVar(&trim, "trim", "", "trim leading and trailing silence below this `level`, such as -60dB, cutting at zero crossings")
	fs.DurationVar(&preroll, "preroll", 10*time.Millisecond, "`duration` kept before the first frame above -trim")
	fs.StringVar(&loop, "loop", "", "make each clip loop by `spec`: crossfade:<duration> folds that much of the tail into the head with an equal-power crossfade, auto picks the length; the loop end is a zero crossing with the head's slope")
	fs.BoolVar(&mono, "mono", false, "mix clips down to mono")
	fs.IntVar(&rate, "rate", 0, "resample to this sample `rate` in Hz with a band-limited windowed-sinc filter (0 keeps each clip's)")
	fs.StringVar(&sprite, "sprite", "", "also concatenate the processed clips into this audio sprite `file` (.wav), with <name>.json, <name>.howler.json and <name>.phaser.json beside it")
	fs.DurationVar(&gap, "gap", 250*time.Millisecond, "`duration` of silence between clips in -sprite")
	caps := defineCaptionFlags(fs)
	busf := defineBusFlags(fs)
	fs.StringVar(&imports, "import-sidecar", "", mediaaudioprep.ImportSidecarUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("audiopack takes one or more .wav or .ogg files or directories")
		}
		if outDir == "" && sprite == "" && busf.out == "" {
			return clikit.Usagef("audiopack needs -o <dir>, -sprite <file.wav>, -buses <file.yaml> or several")
		}
		if sprite != "" && !strings.EqualFold(filepath.Ext(sprite), ".wav") {
			return clikit.Usagef("-sprite must end in .wav, got %q", sprite)
		}
		if rate < 0 || rate > 384000 {
			return clikit.Usagef("-rate must be 0 or a sample rate up to 384000, got %d", rate)
		}
		if preroll < 0 {
			return clikit.Usagef("-preroll must not be negative, got %v", preroll)
		}
		if gap < 0 {
			return clikit.Usagef("-gap must not be negative, got %v", gap)
		}
		nsgo, err := mediaaudioprep.ParseImportSidecar("import-sidecar", imports)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		o := mediaaudioprep.Options{Mono: mono, Rate: rate, Preroll: preroll.Seconds()}
		if trim != "" {
			db, err := parseDB(trim)
			if err != nil {
				return clikit.Usagef("-trim: %v", err)
			}
			if db >= 0 {
				return clikit.Usagef("-trim must be below 0 dB, got %g", db)
			}
			o.Trim, o.TrimDB = true, db
		}
		if loop != "" {
			spec, err := parseLoop(loop)
			if err != nil {
				return clikit.Usagef("-loop: %v", err)
			}
			o.Loop = spec
		}
		if lufs.set {
			if lufs.v >= 0 || lufs.v < -70 {
				return clikit.Usagef("-lufs must be between -70 and 0, got %g", lufs.v)
			}
			o.Normalize, o.TargetLUFS = true, lufs.v
			o.Ceiling, o.CeilingDBTP = true, -1
		}
		if peak.set {
			if peak.v > 0 {
				return clikit.Usagef("-true-peak must be at most 0 dBTP, got %g", peak.v)
			}
			o.Ceiling, o.CeilingDBTP = true, peak.v
		}
		cr, err := startCaptions(caps, fs, outDir)
		if err != nil {
			return err
		}
		bo, err := startBuses(busf)
		if err != nil {
			return err
		}
		files, err := audiopackInputs(args)
		if err != nil {
			return err
		}

		doc := audiopackResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "audiopack", Diagnostics: []diag.Diagnostic{}}, Clips: []audiopackClip{}}
		// The level is Kiln's when -lufs or -true-peak set it, so only then does the sidecar pin it.
		write := writeWAV
		if nsgo {
			write = func(path string, buf *audioconv.Buffer) error {
				if err := writeWAV(path, buf); err != nil {
					return err
				}
				p, err := mediaaudioprep.WriteImportSidecar(path, o.Normalize || o.Ceiling)
				if err != nil {
					return err
				}
				doc.ImportSidecars = append(doc.ImportSidecars, p)
				return nil
			}
		}
		names := map[string]string{}
		var spriteIn []mediaaudioprep.SpriteClip
		var busIn []mediabuses.Clip
		for _, in := range files {
			name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			if prev, ok := names[name]; ok {
				return clikit.Usagef("%s and %s both make a clip named %q", prev, in, name)
			}
			names[name] = in
			src, err := audioconv.ReadFile(in)
			if err != nil {
				return lfsguard.Explain(in, fmt.Errorf("%s: %w", in, err))
			}
			co := o
			co.Name = name
			out, rep, err := mediaaudioprep.Prepare(src, co)
			if err != nil {
				return fmt.Errorf("%s: %w", in, err)
			}
			clip := audiopackClip{
				Name: name, Input: in,
				InputSampleRate: rep.InputRate, InputChannels: rep.InputChannels, InputSeconds: float64(rep.InputFrames) / float64(rep.InputRate),
				SampleRate: rep.Rate, Channels: rep.Channels, Frames: rep.Frames, Seconds: float64(rep.Frames) / float64(rep.Rate),
				LUFSBefore: finiteOrNil(rep.LUFSBefore), LUFSAfter: finiteOrNil(rep.LUFSAfter),
				TruePeakBefore: finiteOrNil(rep.TruePeakBefore), TruePeakAfter: finiteOrNil(rep.TruePeakAfter),
				GainDB: math.Round(rep.GainDB*1000) / 1000, Limited: rep.Limited, Dithered: rep.Dithered, Notes: rep.Notes,
			}
			if rep.Limited {
				clip.LimiterReductionDB = math.Round(rep.LimiterReductionDB*1000) / 1000
			}
			if rep.Trim != nil {
				clip.TrimmedStartMs, clip.TrimmedEndMs = finiteOrNil(rep.Trim.StartMs), finiteOrNil(rep.Trim.EndMs)
			}
			if out.Loop != nil {
				l := &audiopackLoop{StartFrame: out.Loop.Start, EndFrame: out.Loop.End, ZeroCrossing: true}
				if r := rep.Loop; r != nil {
					l.CrossfadeMs = math.Round(1e6*float64(r.CrossfadeFrames)/float64(rep.Rate)) / 1000
					l.ZeroCrossing = r.ZeroCrossing
					l.SeamBeforeDB, l.SeamAfterDB, l.SeamTypicalDB = finiteOrNil(r.SeamBeforeDB), finiteOrNil(r.SeamAfterDB), finiteOrNil(r.TypicalDB)
				}
				clip.Loop = l
			}
			if outDir != "" {
				p := filepath.Join(outDir, name+".wav")
				if same, _ := samePath(p, in); same {
					return clikit.Usagef("-o %s would overwrite the input %s", outDir, in)
				}
				if err := write(p, out); err != nil {
					return err
				}
				clip.Output = p
				if cr != nil {
					f := mediaaudioprep.ClipFacts{Name: name, Input: in, Seconds: clip.Seconds, LUFS: rep.LUFSBefore}
					if out.Loop != nil {
						f.Loop, f.LoopSeconds = true, float64(out.Loop.End-out.Loop.Start)/float64(out.SampleRate)
					}
					if clip.Caption, err = cr.clip(f, p); err != nil {
						return err
					}
				}
			}
			doc.Clips = append(doc.Clips, clip)
			spriteIn = append(spriteIn, mediaaudioprep.SpriteClip{Name: name, Buf: out})
			busIn = append(busIn, mediabuses.Clip{Name: name, Input: in, LUFS: rep.LUFSAfter, Rate: rep.Rate})
		}

		if sprite != "" {
			gapFrames := int(math.Round(gap.Seconds() * float64(spriteIn[0].Buf.SampleRate)))
			buf, entries, err := mediaaudioprep.BuildSprite(spriteIn, gapFrames)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			for i := range entries {
				start := entries[i].StartFrame
				doc.Clips[i].SpriteStartFrame = &start
			}
			files, err := mediaaudioprep.WriteSprite(sprite, buf, gapFrames, entries, write)
			if err != nil {
				return err
			}
			s := &audiopackSprite{File: files.File, Manifest: files.Manifest, Howler: files.Howler, Phaser: files.Phaser, SampleRate: buf.SampleRate, Channels: buf.Channels, Frames: buf.Frames(), Seconds: float64(buf.Frames()) / float64(buf.SampleRate), GapFrames: gapFrames}
			doc.Sprite = s
		}
		if cr != nil {
			sum, ds, err := cr.finish()
			if err != nil {
				return err
			}
			doc.Captions = sum
			doc.Diagnostics = append(doc.Diagnostics, ds...)
		}
		if bo != nil {
			if err := writeBuses(&doc, busIn, bo, busf.out, outDir); err != nil {
				return err
			}
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, c := range doc.Clips {
				fmt.Fprintf(w, "%s: %s -> %s LUFS, %s dBTP, %+.2f dB", c.Name, fmtLevel(c.LUFSBefore), fmtLevel(c.LUFSAfter), fmtLevel(c.TruePeakAfter), c.GainDB)
				if c.Limited {
					fmt.Fprintf(w, ", limited by up to %.2f dB", c.LimiterReductionDB)
				}
				if c.TrimmedStartMs != nil && c.TrimmedEndMs != nil {
					fmt.Fprintf(w, ", trimmed %.1f + %.1f ms", *c.TrimmedStartMs, *c.TrimmedEndMs)
				}
				if c.Loop != nil {
					fmt.Fprintf(w, ", loop %d..%d", c.Loop.StartFrame, c.Loop.EndFrame)
					if c.Loop.SeamBeforeDB != nil || c.Loop.SeamAfterDB != nil {
						fmt.Fprintf(w, " (seam %s -> %s dB, typical %s)", fmtLevel(c.Loop.SeamBeforeDB), fmtLevel(c.Loop.SeamAfterDB), fmtLevel(c.Loop.SeamTypicalDB))
					}
				}
				fmt.Fprintf(w, ", %d Hz %d ch %.3f s", c.SampleRate, c.Channels, c.Seconds)
				if c.Output != "" {
					fmt.Fprintf(w, " -> %s", c.Output)
				}
				fmt.Fprintln(w)
				for _, n := range c.Notes {
					fmt.Fprintf(w, "%s: %s\n", c.Name, n)
				}
				if c.Caption != nil {
					fmt.Fprintf(w, "%s: %s\n", c.Name, captionSummary(c.Caption))
				}
				if c.Bus != "" {
					fmt.Fprintf(w, "%s: bus %s (%s)", c.Name, c.Bus, c.BusRule)
					if c.SoundFile != "" {
						fmt.Fprintf(w, " -> %s", c.SoundFile)
					}
					fmt.Fprintln(w)
				}
			}
			if s := doc.Sprite; s != nil {
				fmt.Fprintf(w, "sprite: %d clips, %.3f s -> %s, %s, %s, %s\n", len(doc.Clips), s.Seconds, s.File, s.Manifest, s.Howler, s.Phaser)
			}
			if c := doc.Captions; c != nil {
				fmt.Fprintf(w, "captions: %d derived for review, %d missing", c.Derived, c.Missing)
				if c.Strings != "" {
					fmt.Fprintf(w, " -> %s", c.Strings)
				}
				if c.Merged != "" {
					fmt.Fprintf(w, ", merged into %s", c.Merged)
				}
				fmt.Fprintln(w)
			}
			if doc.Buses != nil {
				busesSummary(w, doc.Buses)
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

// samePath reports whether a and b name the same file.
func samePath(a, b string) (bool, error) {
	aa, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	bb, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return aa == bb, nil
}
