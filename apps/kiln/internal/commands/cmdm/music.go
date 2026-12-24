package cmdm

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediamusic"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// MusicCommand composes and renders original, seeded, loopable chiptune game music.
var MusicCommand = &clikit.Command{
	Name:    "music",
	Summary: "Compose and render original, seeded, loopable game music in a retro chip style for jams, prototypes and placeholder tracks, as BeepBox and FamiTracker channel music does: a chord progression from a functional grammar per mood, a bass line on the roots, a lead melody of chord and passing tones in an A A' B A form, an arpeggio and drums, on two pulse channels, a triangle, a noise channel and an optional wave channel; writes a 16-bit WAV whose smpl loop starts after an optional intro with release tails wrapped into the loop's start, or split intro and loop files, per-channel stems, an NSGo Game beat map of the grid and a MIDI file; -adaptive writes intensity levels of one piece as layered looping stems, victory, danger and discovery stingers in its key and an NSGo Game music resource switching between them on the bar or beat, as FMOD and Wwise interactive music does",
	Define:  musicDefine,
}

// musicCeilingDBTP is the true-peak ceiling of the mix.
const musicCeilingDBTP = -1.0

type musicFiles struct {
	Audio   string            `json:"audio,omitempty"`
	Intro   string            `json:"intro,omitempty"`
	Loop    string            `json:"loop,omitempty"`
	BeatMap string            `json:"beatmap"`
	MIDI    string            `json:"midi,omitempty"`
	Stems   map[string]string `json:"stems,omitempty"`
	Music   string            `json:"music,omitempty"`
}

type musicResult struct {
	clikit.Result
	mediamusic.Summary
	Seed           uint64       `json:"seed"`
	Files          musicFiles   `json:"files"`
	LUFS           *float64     `json:"lufs,omitempty"`
	TruePeak       *float64     `json:"truePeak,omitempty"`
	Notes          []string     `json:"notes,omitempty"`
	Adaptive       *adaptiveDoc `json:"adaptive,omitempty"`
	ImportSidecars []string     `json:"importSidecars,omitempty"`
}

func musicDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		outDir, name, stems       string
		levels, sync, assetDir    string
		imports                   string
		lufs                      float64
		split, midi, asJSON, adpt bool
		o                         = mediamusic.DefaultOptions()
	)
	fs.StringVar(&o.Mood, "mood", o.Mood, "`mood` preset picking the tempo, key, scale, progression style and instrumentation: "+strings.Join(mediamusic.MoodNames(), ", "))
	fs.StringVar(&o.Key, "key", "", "tonic `note`, such as C, F# or Bb; empty uses the mood's")
	fs.StringVar(&o.Scale, "scale", "", "`scale`: "+strings.Join(mediamusic.ScaleNames(), ", ")+"; empty uses the mood's")
	fs.Float64Var(&o.BPM, "bpm", 0, fmt.Sprintf("tempo in `bpm`, %d..%d; 0 uses the mood's", mediamusic.MinBPM, mediamusic.MaxBPM))
	fs.IntVar(&o.Bars, "bars", o.Bars, "`bars` of 4/4 in the loop, a multiple of 4 for its A A' B A sections")
	fs.IntVar(&o.IntroBars, "intro-bars", 0, "`bars` of intro played once before the loop; its last bar leads into the loop as the loop's last bar does")
	fs.BoolVar(&o.Wave, "wave", false, "add a wave channel playing the chords' thirds and fifths")
	fs.Uint64Var(&o.Seed, "seed", o.Seed, "random `seed` of the progression, melody and variations; the same flags and seed write the same bytes")
	fs.IntVar(&o.Rate, "rate", o.Rate, "sample rate in `Hz`")
	fs.Float64Var(&lufs, "lufs", -16, fmt.Sprintf("integrated loudness of the mix in `LUFS`, -60..-5, under a %g dBTP ceiling; 0 keeps the synthesized level", musicCeilingDBTP))
	fs.BoolVar(&split, "split", false, "write the intro and the loop as <name>-intro.wav and <name>-loop.wav instead of one WAV looping after the intro")
	fs.StringVar(&stems, "stems", "", "also write each channel's stem to `dir` as <name>-<channel>.wav, sample-aligned with the mix and at its gain")
	fs.BoolVar(&midi, "midi", false, "also write the notes as a type 1 MIDI file <name>.mid, or with -adaptive one per level, <name>-<level>.mid")
	fs.BoolVar(&adpt, "adaptive", false, "write intensity levels of one piece sharing its key, tempo, chords and bar grid, each a looping clip of layered stems, the victory, danger and discovery stingers in its key, and <name>.music.yaml, an NSGo Game music resource switching between them on the grid; no intro")
	fs.StringVar(&levels, "levels", strings.Join(mediamusic.DefaultLevels, ","), fmt.Sprintf("-adaptive: comma-separated level `names`, %d to %d, lowest intensity first; the last plays the full arrangement", mediamusic.MinLevels, mediamusic.MaxLevels))
	fs.StringVar(&sync, "sync", mediamusic.SyncBar, "-adaptive: the `point` a level transition waits for, bar or beat")
	fs.StringVar(&assetDir, "asset-dir", "", "-adaptive: the slash-separated `path` of -o under the game's project root, which the music resource's clip paths start with; empty when -o is the root")
	fs.StringVar(&outDir, "o", ".", "output `dir`")
	fs.StringVar(&name, "name", "", "file name `prefix`; empty uses the mood's name")
	fs.StringVar(&imports, "import-sidecar", "", mediaaudioprep.ImportSidecarUsage+"; the level is set unless -lufs is 0")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("music takes no arguments, got %q", args)
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if !adpt {
			for _, f := range []string{"levels", "sync", "asset-dir"} {
				if set[f] {
					return clikit.Usagef("-%s needs -adaptive", f)
				}
			}
		} else {
			// NSGo Game's interactive music loops a clip's whole file: a music resource's clip has no loop point (pkg/resource/music.go:25) and InteractiveMusic loops each clip's whole Sound and reads no smpl loop (pkg/sound/interactive.go:1808, launchSoundClip), so an adaptive level cannot loop after an intro.
			for _, f := range []string{"intro-bars", "split", "stems"} {
				if set[f] {
					return clikit.Usagef("-%s does not combine with -adaptive, whose levels loop whole files and always write their stems", f)
				}
			}
		}
		if lufs != 0 && (lufs > -5 || lufs < -60) {
			return clikit.Usagef("-lufs must be -60..-5, or 0 to keep the level, got %g", lufs)
		}
		if split && o.IntroBars == 0 {
			return clikit.Usagef("-split needs an intro to split from the loop; set -intro-bars")
		}
		nsgo, err := mediaaudioprep.ParseImportSidecar("import-sidecar", imports)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if name == "" {
			name = o.Mood
		}
		if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		}
		if adpt {
			return musicAdaptive(a, musicAdaptiveArgs{o: o, levels: levels, sync: sync, assetDir: assetDir, outDir: outDir, name: name, lufs: lufs, midi: midi, nsgo: nsgo, asJSON: asJSON})
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		song := mediamusic.Compose(o)
		r, err := song.Render()
		if err != nil {
			return err
		}
		popts := mediaaudioprep.Options{Ceiling: true, CeilingDBTP: musicCeilingDBTP, Name: name}
		if lufs != 0 {
			popts.Normalize, popts.TargetLUFS = true, lufs
		}
		mix, rep, err := mediaaudioprep.Prepare(song.Buffer(r.Mix), popts)
		if err != nil {
			return err
		}
		doc := musicResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "music", Diagnostics: []diag.Diagnostic{}}, Summary: song.Summary(), Seed: o.Seed, Notes: rep.Notes}
		if v := rep.LUFSAfter; !math.IsInf(v, 0) && !math.IsNaN(v) {
			l := math.Round(v*100) / 100
			doc.LUFS = &l
		}
		if v := rep.TruePeakAfter; !math.IsInf(v, 0) && !math.IsNaN(v) {
			p := math.Round(v*100) / 100
			doc.TruePeak = &p
		}
		if rep.Limited {
			doc.Notes = append(doc.Notes, "the limiter worked on the mix, so its gain at the loop's end and start may differ slightly; a lower -lufs keeps the seam sample-exact")
		}

		writeWAV := func(path string, buf *audioconv.Buffer) error {
			var wav bytes.Buffer
			if err := audioconv.EncodeWAV(&wav, buf); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(path, wav.Bytes()); err != nil {
				return err
			}
			return doc.writeImportSidecar(nsgo, path, lufs != 0)
		}
		if split {
			ls := song.LoopStart
			intro := &audioconv.Buffer{SampleRate: mix.SampleRate, Channels: 1, Samples: mix.Samples[:ls]}
			loop := &audioconv.Buffer{SampleRate: mix.SampleRate, Channels: 1, Samples: mix.Samples[ls:], Loop: &audioconv.Loop{Start: 0, End: song.Frames - ls}}
			doc.Files.Intro, doc.Files.Loop = filepath.Join(outDir, name+"-intro.wav"), filepath.Join(outDir, name+"-loop.wav")
			if err := writeWAV(doc.Files.Intro, intro); err != nil {
				return err
			}
			if err := writeWAV(doc.Files.Loop, loop); err != nil {
				return err
			}
		} else {
			doc.Files.Audio = filepath.Join(outDir, name+".wav")
			if err := writeWAV(doc.Files.Audio, mix); err != nil {
				return err
			}
		}
		if stems != "" {
			if err := os.MkdirAll(stems, 0o755); err != nil {
				return err
			}
			gain := mediaaudioprep.FromDB(rep.GainDB)
			doc.Files.Stems = map[string]string{}
			for ch, x := range r.Stems {
				if x == nil {
					continue
				}
				y := make([]float64, len(x))
				for i, v := range x {
					y[i] = v * gain
				}
				p := filepath.Join(stems, name+"-"+mediamusic.ChannelNames[ch]+".wav")
				if err := writeWAV(p, song.Buffer(y)); err != nil {
					return err
				}
				doc.Files.Stems[mediamusic.ChannelNames[ch]] = p
			}
		}
		data, err := song.BeatMap(name)
		if err != nil {
			return err
		}
		doc.Files.BeatMap = filepath.Join(outDir, name+".beatmap.yaml")
		if err := mediaexr.WriteFile(doc.Files.BeatMap, data); err != nil {
			return err
		}
		if midi {
			doc.Files.MIDI = filepath.Join(outDir, name+".mid")
			if err := mediaexr.WriteFile(doc.Files.MIDI, song.MIDI()); err != nil {
				return err
			}
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			var prog []string
			for _, c := range doc.Chords {
				prog = append(prog, c.Name)
			}
			fmt.Fprintf(w, "%s: %s %s at %g bpm, %d bars of loop after %d of intro, %.3f s\n", doc.Mood, doc.Key, doc.Scale, doc.BPM, doc.Bars, doc.IntroBars, doc.Seconds)
			fmt.Fprintf(w, "chords: %s\n", strings.Join(prog, " "))
			fmt.Fprintf(w, "loop: frames %d..%d (%.3f s..%.3f s)\n", doc.Loop.StartFrame, doc.Loop.EndFrame, doc.Loop.StartSeconds, doc.Loop.EndSeconds)
			for _, f := range []string{doc.Files.Audio, doc.Files.Intro, doc.Files.Loop, doc.Files.BeatMap, doc.Files.MIDI} {
				if f != "" {
					fmt.Fprintln(w, "wrote", f)
				}
			}
			for _, ch := range mediamusic.ChannelNames {
				if p, ok := doc.Files.Stems[ch]; ok {
					fmt.Fprintln(w, "wrote", p)
				}
			}
			for _, p := range doc.ImportSidecars {
				fmt.Fprintln(w, "wrote", p)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(w, "note:", n)
			}
		})
	}
}

// writeImportSidecar writes the NSGo Game import sidecar of the WAV at path when nsgo is set, with the level when leveled is, and lists it in doc.
func (doc *musicResult) writeImportSidecar(nsgo bool, path string, leveled bool) error {
	if !nsgo {
		return nil
	}
	p, err := mediaaudioprep.WriteImportSidecar(path, leveled)
	if err != nil {
		return err
	}
	doc.ImportSidecars = append(doc.ImportSidecars, p)
	return nil
}
