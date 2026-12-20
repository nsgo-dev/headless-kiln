package mediaaudioprep

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Caption sources, where a clip's caption came from.
const (
	CaptionFromTable   = "table"
	CaptionFromDerived = "derived"
	CaptionFromSound   = "sound.yaml"
)

// CaptionKeyPrefix starts every key Kiln makes.
const CaptionKeyPrefix = "captions."

// DefaultCaptionWPM is the reading rate the caption-too-long check assumes: the lower end of the 160 to 180 words per minute that the BBC Subtitle Guidelines give as their standard subtitle rate.
const DefaultCaptionWPM = 160

// MinCaptionDisplay is the least time the reading-time check grants a one-shot sound's caption, however short the sound.
const MinCaptionDisplay = time.Second

// ClipFacts is what a caption is derived from and checked against: the clip's name and analysis.
type ClipFacts struct {
	Name string
	// Input is the clip's source file, where findings about it are placed.
	Input string
	// Seconds is the processed clip's length; LoopSeconds its loop's, when Loop is set.
	Seconds     float64
	Loop        bool
	LoopSeconds float64
	// LUFS is the input's integrated loudness, -Inf when silent.
	LUFS float64
}

// Caption is the caption one clip gets.
type Caption struct {
	Key         string
	Text        string // "" for a caption kept from a *.sound.yaml whose text Kiln does not know
	Kind        string
	MinInterval time.Duration
	// Source is CaptionFromTable, CaptionFromDerived or CaptionFromSound; Entry is the table entry's index for CaptionFromTable.
	Source string
	Entry  int
}

// Derived reports whether Kiln made the caption up, so a writer should review it.
func (c Caption) Derived() bool { return c.Source == CaptionFromDerived }

// captionRule turns the words of a file name into a caption: every group must hold one of the name's words.
type captionRule struct {
	all      [][]string
	text     string
	kind     string
	interval time.Duration
}

// captionRules are tried in order; the first whose groups all match wins.
var captionRules = []captionRule{
	{all: [][]string{{"footstep", "footsteps", "step", "steps", "foot", "feet", "walk", "walking", "run", "running"}}, text: "[footsteps]", interval: time.Second},
	{all: [][]string{{"door", "doors", "gate"}, {"creak", "creaks", "creaking", "squeak", "squeaks"}}, text: "[door creaks]"},
	{all: [][]string{{"door", "doors", "gate"}, {"slam", "slams", "bang"}}, text: "[door slams]"},
	{all: [][]string{{"door", "doors", "gate"}, {"open", "opens", "opening"}}, text: "[door opens]"},
	{all: [][]string{{"door", "doors", "gate"}, {"close", "closes", "closing", "shut"}}, text: "[door closes]"},
	{all: [][]string{{"door", "doors"}}, text: "[door]"},
	{all: [][]string{{"explosion", "explosions", "explode", "explodes", "blast", "boom", "detonation", "grenade"}}, text: "[explosion]", kind: CaptionImportant},
	{all: [][]string{{"gunshot", "gunshots", "gun", "shot", "shoot", "rifle", "pistol", "shotgun"}}, text: "[gunshot]", kind: CaptionImportant},
	{all: [][]string{{"alarm", "siren", "alert"}}, text: "[alarm blaring]", kind: CaptionImportant},
	{all: [][]string{{"glass", "window"}, {"break", "breaks", "shatter", "shatters", "smash"}}, text: "[glass shatters]"},
	{all: [][]string{{"scream", "screams", "shout", "yell"}}, text: "[screaming]", kind: CaptionImportant},
	{all: [][]string{{"heartbeat", "heart"}}, text: "[heartbeat]"},
	{all: [][]string{{"thunder"}}, text: "[thunder]"},
	{all: [][]string{{"rain"}}, text: "[rain]"},
	{all: [][]string{{"wind"}}, text: "[wind howling]"},
	{all: [][]string{{"fire", "flame", "flames", "crackle"}}, text: "[fire crackling]"},
	{all: [][]string{{"water", "river", "stream", "waves"}}, text: "[water flowing]"},
	{all: [][]string{{"music", "mus", "bgm", "theme", "song", "score", "stinger"}}, text: "[music]", kind: CaptionMusic},
	{all: [][]string{{"chatter", "crowd", "murmur", "voices", "babble", "talking"}}, text: "[indistinct chatter]", kind: CaptionChatter},
	{all: [][]string{{"amb", "ambience", "ambient", "roomtone"}}, text: "[ambience]"},
}

// captionNoise are name words that say nothing about the sound, such as take and variant markers.
var captionNoise = []string{"sfx", "snd", "sound", "fx", "wav", "loop", "lp", "oneshot", "take", "alt", "var", "variant", "mono", "stereo", "final", "v"}

// captionWords splits a clip name into lowercase words at separators, case changes and digits, dropping numbers, single letters and noise words.
func captionWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case unicode.IsLetter(r):
			if len(cur) > 0 {
				prev := cur[len(cur)-1]
				// A capital starts a word after a lowercase letter, and before a lowercase letter after capitals (HTTPServer -> http server).
				if unicode.IsUpper(r) && (unicode.IsLower(prev) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]) && unicode.IsUpper(prev))) {
					flush()
				}
				if unicode.IsDigit(prev) {
					flush()
				}
			}
			cur = append(cur, r)
		case unicode.IsDigit(r):
			if len(cur) > 0 && !unicode.IsDigit(cur[len(cur)-1]) {
				flush()
			}
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	out := words[:0]
	for _, w := range words {
		if strings.IndexFunc(w, unicode.IsLetter) < 0 || len([]rune(w)) < 2 || slices.Contains(captionNoise, w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// DeriveCaption makes a caption up from the clip's file name and analysis. The text comes from the first keyword rule the name's words match, else from the words themselves in brackets ([metal clang] from metal_clang_03). The kind is the rule's, else important for a loud one-shot (at least -12 LUFS and at most 2 s), else sfx. MinInterval is the loop's length for a loop, at least a second, so a loop restarted within one cycle does not caption again; else twice the clip's length within 0.5 to 3 s, or the rule's. ok is false when the name holds no word to caption.
func DeriveCaption(f ClipFacts) (c Caption, ok bool) {
	words := captionWords(f.Name)
	if len(words) == 0 {
		return Caption{}, false
	}
	c = Caption{Source: CaptionFromDerived, Entry: -1, Kind: CaptionSFX}
	var rule *captionRule
	for i := range captionRules {
		r := &captionRules[i]
		matched := true
		for _, group := range r.all {
			if !slices.ContainsFunc(words, func(w string) bool { return slices.Contains(group, w) }) {
				matched = false
				break
			}
		}
		if matched {
			rule = r
			break
		}
	}
	if rule != nil {
		c.Text = rule.text
		if rule.kind != "" {
			c.Kind = rule.kind
		}
	} else {
		c.Text = "[" + strings.Join(words, " ") + "]"
	}
	if (rule == nil || rule.kind == "") && !f.Loop && f.Seconds <= 2 && !math.IsInf(f.LUFS, -1) && f.LUFS >= -12 {
		c.Kind = CaptionImportant
	}
	switch {
	case f.Loop:
		c.MinInterval = max(time.Second, roundUp(time.Duration(f.LoopSeconds*float64(time.Second)), 100*time.Millisecond))
	case rule != nil && rule.interval > 0:
		c.MinInterval = rule.interval
	default:
		c.MinInterval = min(3*time.Second, max(500*time.Millisecond, roundUp(time.Duration(2*f.Seconds*float64(time.Second)), 50*time.Millisecond)))
	}
	c.Key = CaptionKey(c.Text, f.Name)
	return c, true
}

func roundUp(d, step time.Duration) time.Duration {
	return (d + step - 1) / step * step
}

// CaptionKey is the string table key Kiln gives a caption without one: CaptionKeyPrefix and the text as a lowercase slug, so equal texts share a key, a translation and a repeat interval; the clip name's slug when the text has no letter or digit.
func CaptionKey(text, name string) string {
	s := slug(text)
	if s == "" {
		s = slug(name)
	}
	if s == "" {
		s = "sound"
	}
	return CaptionKeyPrefix + s
}

func slug(s string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if under && b.Len() > 0 {
				b.WriteByte('_')
			}
			under = false
			b.WriteRune(r)
			continue
		}
		under = true
	}
	return b.String()
}

// FromEntry is the caption a table entry gives a clip.
func FromEntry(e CaptionEntry, i int, name string) Caption {
	c := Caption{Text: e.Text, Kind: e.Kind, MinInterval: e.Interval, Key: e.Key, Source: CaptionFromTable, Entry: i}
	if c.Kind == "" {
		c.Kind = CaptionSFX
	}
	if c.Key == "" {
		c.Key = CaptionKey(e.Text, name)
	}
	return c
}

// CaptionWords counts a caption's words for reading time, ignoring the brackets around a sound description.
func CaptionWords(text string) int {
	return len(strings.Fields(strings.NewReplacer("[", " ", "]", " ", "(", " ", ")", " ").Replace(text)))
}

// ReadingTime is how long text takes to read at wpm words per minute.
func ReadingTime(text string, wpm float64) time.Duration {
	return time.Duration(float64(CaptionWords(text)) * 60 / wpm * float64(time.Second))
}

// CaptionCheck is one clip's caption, or its lack, for CheckCaptions. Caption is nil when the clip has none.
type CaptionCheck struct {
	Facts   ClipFacts
	Caption *Caption
}

// CheckCaptions reports, in clip order, every clip without a caption (caption-missing), every derived caption (caption-derived, for review), captions that take longer to read at wpm than a one-shot sound lasts, or MinCaptionDisplay when it is shorter (caption-too-long), loops whose caption has no repeat interval (caption-loop-interval), keys given two texts (caption-duplicate-key) and table entries no clip used (caption-unused). Findings about a table entry are placed on its line; the rest on the clip's input.
func CheckCaptions(clips []CaptionCheck, table *CaptionTable, wpm float64) []diag.Diagnostic {
	var ds []diag.Diagnostic
	at := func(c CaptionCheck) (file string, line int) {
		if c.Caption != nil && c.Caption.Source == CaptionFromTable && table != nil {
			e := table.Captions[c.Caption.Entry]
			return e.File, e.Line
		}
		return c.Facts.Input, 0
	}
	add := func(c CaptionCheck, sev, code, field, msg, fix string) {
		file, line := at(c)
		ds = append(ds, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageInspect, File: file, Line: line, Field: field, Object: c.Facts.Name, Message: msg, Fix: fix})
	}
	type keyUse struct {
		text string
		clip string
	}
	keys := map[string]keyUse{}
	var used []bool
	if table != nil {
		used = make([]bool, len(table.Captions))
	}
	for _, c := range clips {
		cp := c.Caption
		if cp == nil {
			add(c, diag.Warning, diag.CodeCaptionMissing, "", fmt.Sprintf("sound %q has no caption, so players who cannot hear it miss it", c.Facts.Name), "add it to -captions-table, or a caption to its .sound.yaml")
			continue
		}
		if cp.Source == CaptionFromTable {
			used[cp.Entry] = true
		}
		if cp.Derived() {
			add(c, diag.Info, diag.CodeCaptionDerived, "caption", fmt.Sprintf("sound %q got the caption %q (%s), derived from its file name; have a writer review it", c.Facts.Name, cp.Text, cp.Kind), "add the reviewed text to -captions-table")
		}
		if cp.Text != "" && !c.Facts.Loop {
			read := ReadingTime(cp.Text, wpm)
			budget := max(MinCaptionDisplay, time.Duration(c.Facts.Seconds*float64(time.Second)))
			if read > budget {
				add(c, diag.Warning, diag.CodeCaptionTooLong, "text", fmt.Sprintf("caption %q of sound %q has %d words, %.1f s to read at %g words per minute, but the sound lasts %.2f s", cp.Text, c.Facts.Name, CaptionWords(cp.Text), read.Seconds(), wpm, c.Facts.Seconds), fmt.Sprintf("shorten it to %d words or fewer", max(1, int(budget.Seconds()*wpm/60))))
			}
		}
		if c.Facts.Loop && cp.MinInterval == 0 {
			add(c, diag.Warning, diag.CodeCaptionLoopInterval, "minInterval", fmt.Sprintf("sound %q loops but its caption %q has no minInterval, so every restart captions it again", c.Facts.Name, cp.Key), fmt.Sprintf("set minInterval to at least the loop's %.1f s", c.Facts.LoopSeconds))
		}
		if cp.Text != "" {
			if prev, ok := keys[cp.Key]; ok && prev.text != cp.Text {
				add(c, diag.Error, diag.CodeCaptionDuplicateKey, "key", fmt.Sprintf("key %q of sound %q holds %q, but sound %q gave it %q; one string table key holds one text", cp.Key, c.Facts.Name, cp.Text, prev.clip, prev.text), "give one of them another key, or the same text")
			} else if !ok {
				keys[cp.Key] = keyUse{cp.Text, c.Facts.Name}
			}
		}
	}
	if table != nil {
		for i, u := range used {
			if !u {
				e := table.Captions[i]
				ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCaptionUnused, Stage: diag.StageInspect, File: e.File, Line: e.Line, Field: "sound", Message: fmt.Sprintf("caption entry %q matches no packed sound", e.Sound), Fix: "fix the name or glob, or remove the entry"})
			}
		}
	}
	return ds
}
