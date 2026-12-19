package authormorph

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SubtitleCue is one timed line of a SubRip (.srt) or WebVTT (.vtt) file, times in seconds; Text keeps the cue's line breaks.
type SubtitleCue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// DefaultLipSubtitlePause is the shortest silence, in seconds, that ends a subtitle cue in LipSubtitles: longer than the pause after a comma at the default speaking rate, shorter than the one after a sentence.
const DefaultLipSubtitlePause = 0.3

var (
	subtitleTag    = regexp.MustCompile(`<[^>]*>|\{\\[^}]*\}`)
	subtitleEntity = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", " ", "&lrm;", "", "&rlm;", "", "&quot;", `"`, "&#39;", "'")
)

// ParseSubtitles reads a SubRip file, or a WebVTT one when format is "vtt" (a leading dot is ignored). Styling tags and entities are removed from the text, cues with no text left are dropped, and WebVTT NOTE, STYLE and REGION blocks are skipped.
func ParseSubtitles(data []byte, format string) ([]SubtitleCue, error) {
	vtt := strings.EqualFold(strings.TrimPrefix(format, "."), "vtt")
	text := string(bytes.TrimPrefix(data, []byte("\uFEFF")))
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var blocks [][]string
	var cur []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				blocks = append(blocks, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, strings.TrimRight(line, " \t"))
	}
	if len(cur) > 0 {
		blocks = append(blocks, cur)
	}
	if vtt {
		if len(blocks) == 0 || !(blocks[0][0] == "WEBVTT" || strings.HasPrefix(blocks[0][0], "WEBVTT ") || strings.HasPrefix(blocks[0][0], "WEBVTT\t")) {
			return nil, errors.New("a WebVTT file starts with WEBVTT")
		}
		blocks = blocks[1:]
	}
	var cues []SubtitleCue
	for n, b := range blocks {
		if vtt && (b[0] == "NOTE" || strings.HasPrefix(b[0], "NOTE ") || b[0] == "STYLE" || b[0] == "REGION") {
			continue
		}
		timing := slices.IndexFunc(b, func(l string) bool { return strings.Contains(l, "-->") })
		if timing < 0 || timing > 1 {
			return nil, fmt.Errorf("cue %d: no start --> end timing line", n+1)
		}
		startStr, rest, _ := strings.Cut(b[timing], "-->")
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return nil, fmt.Errorf("cue %d: no end time in %q", n+1, b[timing])
		}
		start, err := parseSubtitleTime(strings.TrimSpace(startStr))
		if err != nil {
			return nil, fmt.Errorf("cue %d: %w", n+1, err)
		}
		end, err := parseSubtitleTime(fields[0])
		if err != nil {
			return nil, fmt.Errorf("cue %d: %w", n+1, err)
		}
		if end < start {
			return nil, fmt.Errorf("cue %d ends at %s, before it starts at %s", n+1, fields[0], strings.TrimSpace(startStr))
		}
		var lines []string
		for _, l := range b[timing+1:] {
			if l = strings.TrimSpace(subtitleEntity.Replace(subtitleTag.ReplaceAllString(l, ""))); l != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) == 0 {
			continue
		}
		cues = append(cues, SubtitleCue{Start: start, End: end, Text: strings.Join(lines, "\n")})
	}
	if len(cues) == 0 {
		return nil, errors.New("no subtitle cues with text")
	}
	return cues, nil
}

// parseSubtitleTime reads hh:mm:ss,mmm (SubRip) or [hh:]mm:ss.mmm (WebVTT) as seconds, to the millisecond.
func parseSubtitleTime(s string) (float64, error) {
	bad := fmt.Errorf("invalid time %q (want hh:mm:ss,mmm or mm:ss.mmm)", s)
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, bad
	}
	secStr, fracStr, _ := strings.Cut(strings.Replace(parts[len(parts)-1], ",", ".", 1), ".")
	var ms int64
	for i, p := range append(parts[:len(parts)-1:len(parts)-1], secStr) {
		v, err := strconv.ParseUint(p, 10, 32)
		if err != nil || (i > 0 && v > 59) {
			return 0, bad
		}
		ms = ms*60 + int64(v)
	}
	ms *= 1000
	if fracStr != "" {
		if len(fracStr) > 3 {
			fracStr = fracStr[:3]
		}
		v, err := strconv.ParseUint(fracStr+strings.Repeat("0", 3-len(fracStr)), 10, 32)
		if err != nil {
			return 0, bad
		}
		ms += int64(v)
	}
	return float64(ms) / 1000, nil
}

// formatSubtitleTime writes seconds as hh:mm:ss followed by sep and milliseconds.
func formatSubtitleTime(t float64, sep string) string {
	ms := int64(math.Round(max(t, 0) * 1000))
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}

// FormatSRT writes cues as a SubRip file.
func FormatSRT(cues []SubtitleCue) []byte {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, formatSubtitleTime(c.Start, ","), formatSubtitleTime(c.End, ","), c.Text)
	}
	return []byte(b.String())
}

// FormatVTT writes cues as a WebVTT file.
func FormatVTT(cues []SubtitleCue) []byte {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", formatSubtitleTime(c.Start, "."), formatSubtitleTime(c.End, "."), c.Text)
	}
	return []byte(b.String())
}

// MaxLipSubtitleStretch is how much slower than its natural rate SubtitleVisemeCues speaks a line to fill a longer cue: subtitles usually stay up a little after the line ends, and up to this much slower still looks like speech, while a cue held longer than that would have the mouth crawl through the words.
const MaxLipSubtitleStretch = 1.2

// SubtitleVisemeCues reads each subtitle cue's text in lang at the rate wpm and fits its visemes to the cue's time span, starting at the cue's start. A line longer than its cue is compressed to close the mouth on the cue's end; a shorter one is stretched to fill it, by at most MaxLipSubtitleStretch, and then the mouth rests for the rest of the cue, unless fill stretches every line over its whole cue. The mouth rests between cues. Cues must not overlap, and a cue with no speakable words, such as a sound description, is skipped. The warnings are TextToVisemesLang's.
func SubtitleVisemeCues(subs []SubtitleCue, lang string, wpm float64, fill bool) ([]VisemeCue, []string, error) {
	out := []VisemeCue{{Time: 0, Viseme: VisemeSIL}}
	var warnings []string
	prevEnd := 0.0
	for i, s := range subs {
		if s.Start < prevEnd-1e-9 {
			return nil, warnings, fmt.Errorf("subtitle cue %d starts at %s, before the previous cue ends at %s; one speaker's lines cannot overlap", i+1, formatSubtitleTime(s.Start, "."), formatSubtitleTime(prevEnd, "."))
		}
		prevEnd = s.End
		cues, ws, err := TextToVisemesLang(s.Text, lang, wpm)
		for _, w := range ws {
			if !slices.Contains(warnings, w) {
				warnings = append(warnings, w)
			}
		}
		if errors.Is(err, errLipNoWords) || errors.Is(err, errLipNoText) {
			continue
		}
		if err != nil {
			return nil, warnings, fmt.Errorf("subtitle cue %d: %w", i+1, err)
		}
		span := s.End - s.Start
		if span <= 0 {
			return nil, warnings, fmt.Errorf("subtitle cue %d has no duration", i+1)
		}
		// The silence after the last word closes the mouth, on the cue's end unless the line would be stretched too far to reach it; a pause after it is dropped.
		lastWord := len(cues) - 1
		for cues[lastWord].Viseme == VisemeSIL {
			lastWord--
		}
		closing := cues[lastWord+1].Time
		scale := span / closing
		if !fill {
			scale = min(scale, MaxLipSubtitleStretch)
		}
		for _, c := range cues[:lastWord+2] {
			if c.Viseme == VisemeSIL && out[len(out)-1].Viseme == VisemeSIL {
				continue
			}
			c.Time = Round6(s.Start + c.Time*scale)
			out = append(out, c)
		}
	}
	if len(out) == 1 {
		return nil, warnings, errors.New("no subtitle cue has speakable words")
	}
	return out, warnings, nil
}

// LipSubtitles groups timed visemes into subtitle cues: a cue runs from its first viseme to the silence that ends it, a silence of at least pause seconds (or the end of the clip, at duration), and its text is the words its cues carry, joined by spaces. Visemes with no word, as -cues and -audio without text give, make no cue.
func LipSubtitles(cues []VisemeCue, duration, pause float64) []SubtitleCue {
	var (
		out   []SubtitleCue
		words []string
		start = -1.0
	)
	closeAt := func(t float64) {
		if start >= 0 && len(words) > 0 {
			out = append(out, SubtitleCue{Start: start, End: Round6(max(t, start)), Text: strings.Join(words, " ")})
		}
		start, words = -1, nil
	}
	for i, c := range cues {
		if c.Viseme == VisemeSIL {
			if start < 0 {
				continue
			}
			silenceEnd := duration
			for _, n := range cues[i+1:] {
				if n.Viseme != VisemeSIL {
					silenceEnd = n.Time
					break
				}
			}
			if silenceEnd-c.Time >= pause-1e-9 || i == len(cues)-1 {
				closeAt(c.Time)
			}
			continue
		}
		if start < 0 {
			start = c.Time
		}
		if c.Word != "" {
			words = append(words, c.Word)
		}
	}
	closeAt(duration)
	return out
}
