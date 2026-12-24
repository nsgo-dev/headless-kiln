package cmdb

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediababble"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/dialogue"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// BabbleCommand synthesizes non-verbal character voices timed to a typewriter's text reveal.
var BabbleCommand = &clikit.Command{
	Name:    "babble",
	Args:    "[lines.txt | subtitles.srt | subtitles.vtt | dialogue.yarn]",
	Summary: "Synthesize non-verbal character voices for dialogue text, as the voice blips and syllable babble of indie and retro dialogue boxes do: a short blip per revealed character or a vowel-formant syllable per vowel group with consonant bursts, the same word always sounding the same, with punctuation pauses and a question's rising end, timed to NSGo Game's typewriter; writes a 16-bit WAV per line or one audio sprite, and a cue JSON per line of each glyph's reveal time and each sound's start and end",
	Define:  babbleDefine,
}

// babbleSpriteGap is the silence between lines of an audio sprite, in seconds.
const babbleSpriteGap = 0.1

type babbleLine struct {
	text, speaker string
	subtitle      *mediababble.CueSpan
}

type babbleLineReport struct {
	Index   int      `json:"index"`
	Text    string   `json:"text"`
	Speaker string   `json:"speaker,omitempty"`
	Voice   string   `json:"voice"`
	Mode    string   `json:"mode"`
	Speed   float64  `json:"speed"`
	Audio   string   `json:"audio"`
	Cue     string   `json:"cue"`
	Glyphs  int      `json:"glyphs"`
	Blips   int      `json:"blips"`
	Seconds float64  `json:"seconds"`
	LUFS    *float64 `json:"lufs,omitempty"`
}

type babbleSprite struct {
	File     string `json:"file"`
	Manifest string `json:"manifest"`
	Howler   string `json:"howler"`
	Phaser   string `json:"phaser"`
	Frames   int    `json:"frames"`
}

type babbleResult struct {
	clikit.Result
	SampleRate int                `json:"sampleRate"`
	Lines      []babbleLineReport `json:"lines"`
	Sprite     *babbleSprite      `json:"sprite,omitempty"`
	Notes      []string           `json:"notes,omitempty"`
}

func babbleDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		line, preset, mode, wave, pauses, castFile, outDir, name string
		pitch, pitchVar, formant, lufs                           float64
		sprite, asJSON                                           bool
		o                                                        = mediababble.DefaultOptions()
	)
	fs.StringVar(&line, "text", "", "a dialogue `line` to voice, instead of a file")
	fs.StringVar(&preset, "voice", "squeak", "voice `preset`: "+strings.Join(mediababble.PresetNames(), ", "))
	fs.StringVar(&mode, "mode", "", "speech `mode`: blip (a blip per character) or syllable (a vowel-formant syllable per vowel group); empty uses the voice's")
	fs.Float64Var(&pitch, "pitch", 0, "fundamental `Hz` letters vary around; 0 keeps the voice's")
	fs.Float64Var(&pitchVar, "pitch-var", -1, "`semitones` up or down a letter or syllable moves the pitch; -1 keeps the voice's")
	fs.Float64Var(&formant, "formant", 0, "vowel formant `scale`: above 1 a smaller, brighter head, below 1 a larger, darker one; 0 keeps the voice's")
	fs.StringVar(&wave, "wave", "", "oscillator `wave`: "+strings.Join(mediababble.Waves, ", ")+"; empty keeps the voice's")
	fs.Float64Var(&o.Speed, "speed", o.Speed, "typewriter reveal rate in `characters` per second")
	fs.IntVar(&o.Every, "every", o.Every, "in blip mode, blip on every `n`th voiced character")
	fs.StringVar(&pauses, "pauses", "default", "punctuation `pauses`: default (NSGo Game's text.DefaultPunctuationPause) or none")
	fs.StringVar(&castFile, "cast", "", "cast `file` (YAML) mapping speaker names, given as \"Name: text\" line prefixes or the speakers of a Yarn file, to voices")
	fs.Uint64Var(&o.Seed, "seed", o.Seed, "random `seed` of the letters' pitches and the noise; the same input, flags and seed write the same bytes")
	fs.IntVar(&o.Rate, "rate", o.Rate, "sample rate in `Hz`")
	fs.Float64Var(&lufs, "lufs", -18, "integrated loudness each line is normalized to, in `LUFS`, under a -1 dBTP ceiling; 0 keeps the synthesized level")
	fs.BoolVar(&sprite, "sprite", false, "write one audio sprite <name>.wav with its offsets in <name>.json, .howler.json and .phaser.json instead of a WAV per line")
	fs.StringVar(&outDir, "o", ".", "output `dir`")
	fs.StringVar(&name, "name", "", "file name `prefix`; empty uses the input file's name, or babble for -text")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) > 1 || (len(args) == 1) == set["text"] {
			return clikit.Usagef("babble takes either -text or one lines.txt, .srt, .vtt or .yarn file")
		}
		base, ok := mediababble.LookupPreset(preset)
		if !ok {
			return clikit.Usagef("-voice must be one of %s, got %q", strings.Join(mediababble.PresetNames(), ", "), preset)
		}
		if mode != "" {
			base.Mode = mode
		}
		if wave != "" {
			base.Wave = wave
		}
		if pitch != 0 {
			base.Pitch = pitch
		}
		if pitchVar != -1 {
			base.PitchVar = pitchVar
		}
		if formant != 0 {
			base.Formant = formant
		}
		if err := base.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		switch pauses {
		case "default":
		case "none":
			o.Pauses = nil
		default:
			return clikit.Usagef("-pauses must be default or none, got %q", pauses)
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if lufs > -5 || lufs < -60 {
			if lufs != 0 {
				return clikit.Usagef("-lufs must be -60..-5, or 0 to keep the level, got %g", lufs)
			}
		}

		var cast mediababble.Cast
		if castFile != "" {
			data, err := os.ReadFile(castFile)
			if err != nil {
				return err
			}
			if cast, err = mediababble.ParseCast(data); err != nil {
				return fmt.Errorf("%s: %w", castFile, err)
			}
		}

		var lines []babbleLine
		if set["text"] {
			lines = []babbleLine{{text: line}}
			if name == "" {
				name = "babble"
			}
		} else {
			data, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			ext := strings.ToLower(filepath.Ext(args[0]))
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
			}
			switch ext {
			case ".yarn":
				script, err := dialogue.ParseYarn(string(data))
				if err != nil {
					return fmt.Errorf("%s: %w", args[0], err)
				}
				// The spoken lines, in source order through every branch; choice options are what the player picks, not what a character says.
				for _, sl := range script.Lines() {
					if !sl.Option && strings.TrimSpace(sl.Text) != "" {
						lines = append(lines, babbleLine{text: sl.Text, speaker: sl.Speaker})
					}
				}
			case ".srt", ".vtt":
				cues, err := authormorph.ParseSubtitles(data, ext)
				if err != nil {
					return fmt.Errorf("%s: %w", args[0], err)
				}
				for _, c := range cues {
					lines = append(lines, babbleLine{text: c.Text, subtitle: &mediababble.CueSpan{Start: c.Start, End: c.End}})
				}
			default:
				for l := range strings.SplitSeq(strings.ReplaceAll(string(bytes.TrimPrefix(data, []byte("\uFEFF"))), "\r\n", "\n"), "\n") {
					if l = strings.TrimSpace(l); l != "" {
						lines = append(lines, babbleLine{text: l})
					}
				}
			}
		}
		if len(lines) == 0 {
			return fmt.Errorf("%s has no lines", args[0])
		}
		if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		doc := babbleResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "babble", Diagnostics: []diag.Diagnostic{}}, SampleRate: o.Rate, Lines: []babbleLineReport{}}
		type rendered struct {
			report babbleLineReport
			cue    mediababble.Cue
			buf    *audioconv.Buffer
		}
		var out []rendered
		for i, l := range lines {
			text, speaker := l.text, l.speaker
			v, lo := base, o
			if castFile != "" {
				if speaker == "" {
					speaker, text = cast.SplitSpeaker(l.text)
				}
				if cv, ok := cast.Speakers[speaker]; ok && speaker != "" {
					v = cv.Resolve()
					if cv.Speed != nil {
						lo.Speed = *cv.Speed
					}
					if cv.Every != nil {
						lo.Every = *cv.Every
					}
				}
			}
			clip := fmt.Sprintf("%s-%03d", name, i+1)
			res, err := mediababble.Synthesize(text, v, "", lo)
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			if s := l.subtitle; s != nil {
				// Speed the reveal up until the line has appeared by the subtitle's end.
				for range 16 {
					d, end := s.End-s.Start, mediababble.RevealEnd(res.Glyphs)
					if end <= d || d <= 0 {
						break
					}
					lo.Speed = math.Ceil(lo.Speed*end/d*100+1) / 100
					if res, err = mediababble.Synthesize(text, v, "", lo); err != nil {
						return fmt.Errorf("line %d: %w", i+1, err)
					}
				}
				if lo.Speed != o.Speed {
					doc.Notes = append(doc.Notes, fmt.Sprintf("%s reveals at %g characters per second to finish within its %.3f s subtitle", clip, float32(lo.Speed), s.End-s.Start))
				}
				if mediababble.RevealEnd(res.Glyphs) > s.End-s.Start {
					doc.Notes = append(doc.Notes, fmt.Sprintf("%s cannot finish revealing within its %.3f s subtitle at up to %g characters per second", clip, s.End-s.Start, float32(lo.Speed)))
				}
			}
			popts := mediaaudioprep.Options{Ceiling: true, CeilingDBTP: -1, Name: clip}
			if lufs != 0 && len(res.Events) > 0 {
				popts.Normalize, popts.TargetLUFS = true, lufs
			}
			buf, rep, err := mediaaudioprep.Prepare(res.Buf, popts)
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			if len(res.Events) == 0 {
				doc.Notes = append(doc.Notes, fmt.Sprintf("%s voices nothing: it has no letters, digits or symbols", clip))
			}
			cue := mediababble.NewCue(l.text, speaker, v, v.Mode, lo, res, buf.Frames())
			cue.Subtitle = l.subtitle
			r := babbleLineReport{Index: i + 1, Text: l.text, Speaker: speaker, Voice: v.Name, Mode: v.Mode, Speed: cue.Speed, Audio: clip + ".wav", Cue: filepath.Join(outDir, clip+".cue.json"), Glyphs: len(res.Glyphs), Blips: len(res.Events), Seconds: cue.Seconds}
			if !math.IsInf(rep.LUFSAfter, 0) && !math.IsNaN(rep.LUFSAfter) {
				l := math.Round(rep.LUFSAfter*100) / 100
				r.LUFS = &l
			}
			out = append(out, rendered{report: r, cue: cue, buf: buf})
		}

		writeWAV := func(path string, buf *audioconv.Buffer) error {
			var wav bytes.Buffer
			if err := audioconv.EncodeWAV(&wav, buf); err != nil {
				return err
			}
			return mediaexr.WriteFile(path, wav.Bytes())
		}
		if sprite {
			clips := make([]mediaaudioprep.SpriteClip, len(out))
			for i, r := range out {
				clips[i] = mediaaudioprep.SpriteClip{Name: strings.TrimSuffix(r.report.Audio, ".wav"), Buf: r.buf}
			}
			gap := int(math.Round(babbleSpriteGap * float64(o.Rate)))
			sbuf, entries, err := mediaaudioprep.BuildSprite(clips, gap)
			if err != nil {
				return err
			}
			files, err := mediaaudioprep.WriteSprite(filepath.Join(outDir, name+".wav"), sbuf, gap, entries, writeWAV)
			if err != nil {
				return err
			}
			doc.Sprite = &babbleSprite{File: files.File, Manifest: files.Manifest, Howler: files.Howler, Phaser: files.Phaser, Frames: sbuf.Frames()}
			for i := range out {
				start := math.Round(float64(entries[i].StartFrame)/float64(o.Rate)*1e6) / 1e6
				out[i].cue.Audio, out[i].cue.SpriteStart = name+".wav", &start
				out[i].report.Audio = files.File
			}
		} else {
			for i := range out {
				out[i].cue.Audio = out[i].report.Audio
				path := filepath.Join(outDir, out[i].report.Audio)
				if err := writeWAV(path, out[i].buf); err != nil {
					return err
				}
				out[i].report.Audio = path
			}
		}
		for _, r := range out {
			data, err := r.cue.Encode()
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(r.report.Cue, data); err != nil {
				return err
			}
			doc.Lines = append(doc.Lines, r.report)
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			for _, l := range doc.Lines {
				who := l.Voice
				if l.Speaker != "" {
					who = l.Speaker + " (" + l.Voice + ")"
				}
				fmt.Fprintf(w, "%s: %d glyphs, %d %s sounds by %s at %g cps, %.3f s -> %s\n", l.Audio, l.Glyphs, l.Blips, l.Mode, who, l.Speed, l.Seconds, l.Cue)
			}
			if doc.Sprite != nil {
				fmt.Fprintf(w, "sprite: %d lines in %s, offsets in %s\n", len(doc.Lines), doc.Sprite.File, doc.Sprite.Manifest)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(w, "note:", n)
			}
		})
	}
}
