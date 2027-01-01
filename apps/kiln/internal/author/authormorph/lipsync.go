package authormorph

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Viseme identifies one of the 15 standard Oculus/VRM lip-sync mouth shapes.
type Viseme string

const (
	VisemeSIL Viseme = "SIL"
	VisemePP  Viseme = "PP"
	VisemeFF  Viseme = "FF"
	VisemeTH  Viseme = "TH"
	VisemeDD  Viseme = "DD"
	VisemeKK  Viseme = "KK"
	VisemeCH  Viseme = "CH"
	VisemeSS  Viseme = "SS"
	VisemeNN  Viseme = "NN"
	VisemeRR  Viseme = "RR"
	VisemeAA  Viseme = "AA"
	VisemeE   Viseme = "E"
	VisemeIH  Viseme = "IH"
	VisemeOH  Viseme = "OH"
	VisemeOU  Viseme = "OU"
)

// AllVisemes lists all 15 canonical Oculus/VRM lip-sync visemes in standard order.
var AllVisemes = []Viseme{
	VisemeSIL,
	VisemePP,
	VisemeFF,
	VisemeTH,
	VisemeDD,
	VisemeKK,
	VisemeCH,
	VisemeSS,
	VisemeNN,
	VisemeRR,
	VisemeAA,
	VisemeE,
	VisemeIH,
	VisemeOH,
	VisemeOU,
}

// Default lip-sync baking parameters.
const (
	DefaultLipSyncWPM           = 150.0
	DefaultLipSyncFPS           = 30
	MaxLipSyncFPS               = 240
	DefaultLipSyncIntensity     = 1.0
	DefaultLipSyncClipName      = "lipsync"
	DefaultLipSyncBlinkInterval = 3.2
)

// ErrNoFacialMorphTargets indicates the input mesh has no morph targets that map to lip-sync visemes and no jaw joint to turn.
var ErrNoFacialMorphTargets = errors.New("model has no facial or viseme morph targets and no jaw joint to drive (use -auto-morph, run kiln morph -pack facial first, or add a jaw with kiln rig -face-bones jaw)")

// VisemeCue is one timed viseme key on a lip-sync timeline.
type VisemeCue struct {
	Time   float64 `json:"time"`
	Viseme Viseme  `json:"viseme"`
	Word   string  `json:"word,omitempty"`
}

// LipSyncOptions configures procedural lip-sync animation baking.
type LipSyncOptions struct {
	// Text is dialogue converted to timed visemes via deterministic rules for Lang. Mutually exclusive with Cues.
	Text string
	// Lang is the language Text is read in, one of LipLangs; empty means English.
	Lang string
	// WPM is the speaking rate in words per minute when Text is set (defaults to 150).
	WPM float64
	// Cues is an explicit timed viseme track. Mutually exclusive with Text.
	Cues []VisemeCue
	// FPS is the animation sample rate in frames per second (defaults to 30).
	FPS int
	// Intensity scales viseme morph target weights before clamping to [0, 1] (defaults to 1.0).
	Intensity float64
	// ClipName is the name of the baked glTF animation clip (defaults to "lipsync").
	ClipName string
	// BlinkInterval is the period in seconds between natural eye blinks (defaults to 3.2).
	BlinkInterval float64
	// NoBlinks disables periodic eye blink animation when true.
	NoBlinks bool
	// Set restricts the driven morph targets to one shape set ("visemes" or "arkit"); empty maps every known naming scheme.
	Set string
	// Jaw is LipJawAuto (the default, when empty), LipJawOn or LipJawOff: whether to turn the rig's jaw joint with the visemes as well.
	Jaw string
	// JawMax is the jaw's widest opening in degrees; 0 means DefaultLipJawMax, or LipJawShapeFactor of it when viseme shapes are driven too.
	JawMax float64
	// JawAxis is the jaw joint's local axis to turn about: "x", "y" or "z", or "auto" (the default, when empty) for the one whose rotation moves the chin down most.
	JawAxis string
}

// LipSyncTimeline is the frame-accurate lip-sync data exported by -timeline for runtime dialogue engines.
type LipSyncTimeline struct {
	Version       int                  `json:"version"`
	ClipName      string               `json:"clipName"`
	FPS           int                  `json:"fps"`
	Duration      float64              `json:"duration"`
	FrameCount    int                  `json:"frameCount"`
	Text          string               `json:"text,omitempty"`
	Lang          string               `json:"lang,omitempty"`
	WPM           float64              `json:"wpm,omitempty"`
	Intensity     float64              `json:"intensity"`
	Scheme        string               `json:"scheme"`
	MappedTargets []string             `json:"mappedTargets"`
	Cues          []VisemeCue          `json:"cues"`
	Blinks        []float64            `json:"blinks,omitempty"`
	Times         []float64            `json:"times"`
	Curves        map[string][]float64 `json:"curves"`
	// JawJoint is the jaw joint the clip turns, JawAxis its signed local axis and JawMax the widest opening in degrees; Jaw is its angle in degrees at each of Times.
	JawJoint string    `json:"jawJoint,omitempty"`
	JawAxis  string    `json:"jawAxis,omitempty"`
	JawMax   float64   `json:"jawMax,omitempty"`
	Jaw      []float64 `json:"jaw,omitempty"`
}

// LipSyncResult holds the baked GLB bytes and timeline metadata returned by BakeLipSyncGLB. AnimatedNodes lists the nodes whose morph weights the clip drives, then the jaw joint it turns, if any.
type LipSyncResult struct {
	GLB           []byte
	Replaced      []string
	AnimatedNodes []int
	AutoMorphed   bool
	Timeline      LipSyncTimeline
}

// TargetWeight pairs a morph target index and name with a static weight contribution.
type TargetWeight struct {
	Index  int
	Name   string
	Weight float64
}

// LipSyncTargetMap maps visemes and blinks to concrete morph targets present on a mesh.
type LipSyncTargetMap struct {
	Scheme       string
	Visemes      map[Viseme][]TargetWeight
	BlinkTargets []TargetWeight
	UsedTargets  []string
}

// ParseViseme parses a viseme name (case-insensitive, with optional "viseme_" prefix and VRM/Oculus aliases).
func ParseViseme(raw string) (Viseme, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("empty viseme name")
	}
	lower := strings.ToLower(s)
	lower = strings.TrimPrefix(lower, "viseme_")
	switch lower {
	case "sil", "silence", "rest", "neutral":
		return VisemeSIL, nil
	case "pp", "p", "b", "m":
		return VisemePP, nil
	case "ff", "f", "v":
		return VisemeFF, nil
	case "th":
		return VisemeTH, nil
	case "dd", "d", "t":
		return VisemeDD, nil
	case "kk", "k", "g":
		return VisemeKK, nil
	case "ch", "sh", "j":
		return VisemeCH, nil
	case "ss", "s", "z":
		return VisemeSS, nil
	case "nn", "n", "l":
		return VisemeNN, nil
	case "rr", "r":
		return VisemeRR, nil
	case "aa", "a":
		return VisemeAA, nil
	case "e", "ee":
		return VisemeE, nil
	case "ih", "i":
		return VisemeIH, nil
	case "oh", "o":
		return VisemeOH, nil
	case "ou", "u":
		return VisemeOU, nil
	default:
		return "", fmt.Errorf("unknown viseme %q (want one of SIL, PP, FF, TH, DD, KK, CH, SS, NN, RR, AA, E, IH, OH, OU)", raw)
	}
}

// ParseVisemeCues parses an explicit timed viseme cue string like "0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL".
func ParseVisemeCues(spec string) ([]VisemeCue, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return nil, fmt.Errorf("empty viseme cue specification")
	}
	parts := strings.Split(trimmed, ",")
	cues := make([]VisemeCue, 0, len(parts))
	prevTime := -1.0
	for i, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, fmt.Errorf("empty cue entry at index %d", i)
		}
		timeStr, visStr, ok := strings.Cut(item, ":")
		if !ok {
			return nil, fmt.Errorf("invalid cue %q (expected <seconds>:<viseme>, e.g. 0.2:AA)", item)
		}
		t, err := strconv.ParseFloat(strings.TrimSpace(timeStr), 64)
		if err != nil || math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return nil, fmt.Errorf("invalid cue timestamp %q in %q", timeStr, item)
		}
		if prevTime >= 0 && t < prevTime {
			return nil, fmt.Errorf("cue timestamps must be non-decreasing: %g follows %g", t, prevTime)
		}
		v, err := ParseViseme(visStr)
		if err != nil {
			return nil, fmt.Errorf("cue %q: %w", item, err)
		}
		cues = append(cues, VisemeCue{
			Time:   Round6(t),
			Viseme: v,
		})
		prevTime = t
	}
	if len(cues) == 0 {
		return nil, fmt.Errorf("no viseme cues parsed")
	}
	return cues, nil
}

// ParseVisemeCuesJSON parses timed viseme cues from JSON: an array of {time, viseme, word} as kiln lip -export-cues writes, or an object with such a "cues" array, as -timeline writes. Times must be finite, non-negative and non-decreasing.
func ParseVisemeCuesJSON(data []byte) ([]VisemeCue, error) {
	type rawCue struct {
		Time   *float64 `json:"time"`
		Viseme string   `json:"viseme"`
		Word   string   `json:"word"`
	}
	var raw []rawCue
	if err := json.Unmarshal(data, &raw); err != nil {
		var obj struct {
			Cues []rawCue `json:"cues"`
		}
		if oerr := json.Unmarshal(data, &obj); oerr != nil {
			return nil, fmt.Errorf("viseme cues JSON: want an array of cues or an object with \"cues\": %w", err)
		}
		raw = obj.Cues
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("no viseme cues parsed")
	}
	cues := make([]VisemeCue, len(raw))
	prev := -1.0
	for i, r := range raw {
		if r.Time == nil || math.IsNaN(*r.Time) || math.IsInf(*r.Time, 0) || *r.Time < 0 {
			return nil, fmt.Errorf("cue %d: time must be a finite number >= 0", i)
		}
		if *r.Time < prev {
			return nil, fmt.Errorf("cue %d: timestamps must be non-decreasing: %g follows %g", i, *r.Time, prev)
		}
		v, err := ParseViseme(r.Viseme)
		if err != nil {
			return nil, fmt.Errorf("cue %d: %w", i, err)
		}
		cues[i] = VisemeCue{Time: Round6(*r.Time), Viseme: v, Word: r.Word}
		prev = *r.Time
	}
	return cues, nil
}

// errLipNoText and errLipNoWords report dialogue with nothing to say; a subtitle cue that has none is skipped rather than refused.
var (
	errLipNoText  = errors.New("dialogue text is empty")
	errLipNoWords = errors.New("dialogue text contains no speakable words")
)

// TextToVisemes converts English dialogue text into a deterministic timed sequence of Oculus/VRM visemes.
func TextToVisemes(text string, wpm float64) ([]VisemeCue, error) {
	return textToVisemes(text, wpm, wordToVisemes)
}

// lipToken is a word of dialogue, or a pause of that many seconds.
type lipToken struct {
	word  string
	pause float64
}

// lipTokens splits text into lowercase words and the pauses its punctuation makes, at the speaking rate wpm (0 means DefaultLipSyncWPM); scale is DefaultLipSyncWPM / wpm, which stretches pauses and the silences around the line.
func lipTokens(text string, wpm float64) (tokens []lipToken, scale float64, err error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, 0, errLipNoText
	}
	if wpm == 0 {
		wpm = DefaultLipSyncWPM
	}
	if math.IsNaN(wpm) || math.IsInf(wpm, 0) || wpm <= 0 {
		return nil, 0, fmt.Errorf("wpm must be finite and > 0, got %v", wpm)
	}

	var cur strings.Builder
	flushWord := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, lipToken{word: cur.String()})
			cur.Reset()
		}
	}

	scale = DefaultLipSyncWPM / wpm
	runes := []rune(trimmed)
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r):
			cur.WriteRune(unicode.ToLower(r))
		case r == '\'' && cur.Len() > 0 && i+1 < len(runes) && unicode.IsLetter(runes[i+1]):
			// Keep contractions like "don't" as one word.
			cur.WriteRune(r)
		case r == '.' || r == '!' || r == '?':
			flushWord()
			if len(tokens) > 0 && tokens[len(tokens)-1].pause > 0 {
				tokens[len(tokens)-1].pause = max(tokens[len(tokens)-1].pause, 0.35*scale)
			} else {
				tokens = append(tokens, lipToken{pause: 0.35 * scale})
			}
		case r == ',' || r == ';' || r == ':':
			flushWord()
			if len(tokens) > 0 && tokens[len(tokens)-1].pause > 0 {
				tokens[len(tokens)-1].pause = max(tokens[len(tokens)-1].pause, 0.18*scale)
			} else {
				tokens = append(tokens, lipToken{pause: 0.18 * scale})
			}
		case r == '-' || r == '—' || r == '–':
			flushWord()
			if len(tokens) > 0 && tokens[len(tokens)-1].pause == 0 {
				tokens = append(tokens, lipToken{pause: 0.12 * scale})
			}
		default:
			flushWord()
		}
	}
	flushWord()

	hasWords := false
	for _, tok := range tokens {
		if tok.word != "" {
			hasWords = true
			break
		}
	}
	if !hasWords {
		return nil, 0, errLipNoWords
	}
	return tokens, scale, nil
}

// textToVisemes splits text into words and pauses and times the visemes readWord gives each word; a word it reads as none is skipped.
func textToVisemes(text string, wpm float64, readWord func(string) []Viseme) ([]VisemeCue, error) {
	tokens, scale, err := lipTokens(text, wpm)
	if err != nil {
		return nil, err
	}
	if wpm == 0 {
		wpm = DefaultLipSyncWPM
	}

	wordBaseDur := 60.0 / wpm
	cues := []VisemeCue{{Time: 0, Viseme: VisemeSIL}}
	t := 0.04 * min(scale, 1.5)

	for ti, tok := range tokens {
		if tok.pause > 0 {
			if cues[len(cues)-1].Viseme != VisemeSIL {
				cues = append(cues, VisemeCue{Time: Round6(t), Viseme: VisemeSIL})
			}
			t += tok.pause
			continue
		}
		visemes := readWord(tok.word)
		if len(visemes) == 0 {
			continue
		}
		// Scale word duration gently by phoneme count around a 4-viseme average word.
		wordDur := wordBaseDur * (0.45 + 0.55*(float64(len(visemes))/4.0))
		perVis := wordDur / float64(len(visemes))
		if perVis < 0.055*scale {
			perVis = 0.055 * scale
		}
		if perVis > 0.18*scale {
			perVis = 0.18 * scale
		}
		for vi, v := range visemes {
			wordLabel := ""
			if vi == 0 {
				wordLabel = tok.word
			}
			cues = append(cues, VisemeCue{
				Time:   Round6(t),
				Viseme: v,
				Word:   wordLabel,
			})
			t += perVis
		}
		// Small inter-word separation when another word follows directly.
		if ti+1 < len(tokens) && tokens[ti+1].word != "" {
			t += 0.03 * scale
		}
	}

	// Return cleanly to silence at the end of the utterance.
	endTime := t + 0.08*min(scale, 1.5)
	if cues[len(cues)-1].Viseme != VisemeSIL {
		cues = append(cues, VisemeCue{Time: Round6(endTime), Viseme: VisemeSIL})
	} else if endTime > cues[len(cues)-1].Time {
		cues = append(cues, VisemeCue{Time: Round6(endTime), Viseme: VisemeSIL})
	}

	return cues, nil
}

// wordToVisemes maps a lowercase English word to a sequence of visemes using deterministic grapheme rules.
func wordToVisemes(word string) []Viseme {
	clean := strings.ReplaceAll(word, "'", "")
	if clean == "" {
		return nil
	}
	var out []Viseme
	add := func(v Viseme) {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}

	n := len(clean)
	for i := 0; i < n; {
		rem := clean[i:]

		// 4-letter suffixes and clusters.
		if strings.HasPrefix(rem, "tion") || strings.HasPrefix(rem, "sion") {
			add(VisemeCH)
			add(VisemeAA)
			add(VisemeNN)
			i += 4
			continue
		}
		if strings.HasPrefix(rem, "eigh") {
			add(VisemeE)
			i += 4
			continue
		}

		// 3-letter clusters.
		if strings.HasPrefix(rem, "tch") {
			add(VisemeCH)
			i += 3
			continue
		}
		if strings.HasPrefix(rem, "igh") {
			add(VisemeAA)
			add(VisemeIH)
			i += 3
			continue
		}

		// 2-letter digraphs.
		if i+1 < n {
			di := rem[:2]
			switch di {
			case "th":
				add(VisemeTH)
				i += 2
				continue
			case "sh", "ch", "zh", "dg":
				add(VisemeCH)
				i += 2
				continue
			case "ph":
				add(VisemeFF)
				i += 2
				continue
			case "wh":
				add(VisemeOU)
				i += 2
				continue
			case "qu":
				add(VisemeKK)
				add(VisemeOU)
				i += 2
				continue
			case "ck":
				add(VisemeKK)
				i += 2
				continue
			case "ng":
				add(VisemeNN)
				i += 2
				continue
			case "gh":
				if i == 0 {
					add(VisemeKK)
				}
				i += 2
				continue
			case "kn", "gn":
				if i == 0 {
					add(VisemeNN)
					i += 2
					continue
				}
			case "wr":
				if i == 0 {
					add(VisemeRR)
					i += 2
					continue
				}
			case "mb":
				if i+2 == n {
					add(VisemePP)
					i += 2
					continue
				}
			case "oo", "ew", "ue", "ui":
				add(VisemeOU)
				i += 2
				continue
			case "ee", "ea", "ie", "ei":
				add(VisemeIH)
				i += 2
				continue
			case "ou", "ow", "aw", "au", "oa", "oe":
				add(VisemeOH)
				i += 2
				continue
			case "ai", "ay", "ey":
				add(VisemeE)
				i += 2
				continue
			case "oi", "oy":
				add(VisemeOH)
				add(VisemeIH)
				i += 2
				continue
			}
		}

		// Single graphemes.
		ch := clean[i]
		switch ch {
		case 'p', 'b', 'm':
			add(VisemePP)
		case 'f', 'v':
			add(VisemeFF)
		case 't', 'd':
			add(VisemeDD)
		case 'c':
			if i+1 < n && (clean[i+1] == 'e' || clean[i+1] == 'i' || clean[i+1] == 'y') {
				add(VisemeSS)
			} else {
				add(VisemeKK)
			}
		case 'k', 'g', 'q':
			add(VisemeKK)
		case 'j':
			add(VisemeCH)
		case 's', 'z':
			add(VisemeSS)
		case 'x':
			add(VisemeKK)
			add(VisemeSS)
		case 'n', 'l':
			add(VisemeNN)
		case 'r':
			add(VisemeRR)
		case 'w':
			add(VisemeOU)
		case 'y':
			add(VisemeIH)
		case 'h':
			// Silent aspirate in most positions; only emit a light open vowel if standalone.
			if n == 1 {
				add(VisemeAA)
			}
		case 'a':
			add(VisemeAA)
		case 'e':
			// Skip silent trailing 'e' in multi-letter words after a consonant.
			if i == n-1 && n > 2 && !isEnglishVowel(clean[i-1]) {
				i++
				continue
			}
			add(VisemeE)
		case 'i':
			add(VisemeIH)
		case 'o':
			add(VisemeOH)
		case 'u':
			add(VisemeOU)
		}
		i++
	}

	if len(out) == 0 {
		out = append(out, VisemeAA)
	}
	return out
}

func isEnglishVowel(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	default:
		return false
	}
}

// MapVisemeTargets inspects a mesh's morph target names and auto-maps all 15 visemes and blinks
// across Oculus viseme_*, VRM (aa/ih/ou/ee/oh), ARKit (jawOpen/mouthFunnel/etc.), and kiln morph facial targets.
func MapVisemeTargets(targetNames []string) LipSyncTargetMap {
	return MapVisemeTargetsSet(targetNames, "")
}

// LipSyncSets are the shape sets LipSyncOptions.Set accepts: the Oculus viseme_ shapes and ARKit's blend shapes.
var LipSyncSets = []string{"visemes", "arkit"}

// MapVisemeTargetsSet is MapVisemeTargets restricted to one shape set: "visemes" drives only the Oculus viseme_ targets and "arkit" only the ARKit recipes, so a face carrying both is driven through the one asked for; empty tries every scheme.
func MapVisemeTargetsSet(targetNames []string, set string) LipSyncTargetMap {
	idxByLower := make(map[string]int, len(targetNames))
	for i, name := range targetNames {
		low := strings.ToLower(strings.TrimSpace(name))
		if _, exists := idxByLower[low]; !exists {
			idxByLower[low] = i
		}
	}

	lookup := func(candidates ...string) (int, string, bool) {
		for _, c := range candidates {
			if idx, ok := idxByLower[strings.ToLower(c)]; ok {
				return idx, targetNames[idx], true
			}
		}
		return -1, "", false
	}

	type recipeEntry struct {
		names  []string
		weight float64
	}
	resolveRecipe := func(entries []recipeEntry) []TargetWeight {
		var out []TargetWeight
		seen := map[int]bool{}
		for _, e := range entries {
			if idx, name, ok := lookup(e.names...); ok && !seen[idx] {
				seen[idx] = true
				out = append(out, TargetWeight{Index: idx, Name: name, Weight: e.weight})
			}
		}
		return out
	}

	// Oculus / Ready Player Me direct viseme_* targets.
	directNames := map[Viseme][]string{
		VisemePP: {"viseme_PP"},
		VisemeFF: {"viseme_FF"},
		VisemeTH: {"viseme_TH"},
		VisemeDD: {"viseme_DD"},
		VisemeKK: {"viseme_kk", "viseme_KK"},
		VisemeCH: {"viseme_CH"},
		VisemeSS: {"viseme_SS"},
		VisemeNN: {"viseme_nn", "viseme_NN"},
		VisemeRR: {"viseme_RR"},
		VisemeAA: {"viseme_aa", "viseme_AA"},
		VisemeE:  {"viseme_E"},
		VisemeIH: {"viseme_I", "viseme_IH"},
		VisemeOH: {"viseme_O", "viseme_OH"},
		VisemeOU: {"viseme_U", "viseme_OU"},
	}

	// VRM 1.0 / 0.x vowel targets.
	vrmRecipes := map[Viseme][]recipeEntry{
		VisemeAA: {{[]string{"aa", "vrc.v_aa", "a"}, 0.90}},
		VisemeE:  {{[]string{"ee", "vrc.v_e", "e"}, 0.80}, {[]string{"aa", "a"}, 0.20}},
		VisemeIH: {{[]string{"ih", "vrc.v_ih", "i"}, 0.85}},
		VisemeOH: {{[]string{"oh", "vrc.v_oh", "o"}, 0.90}},
		VisemeOU: {{[]string{"ou", "vrc.v_ou", "u"}, 0.90}},
		VisemePP: {{[]string{"ou", "u"}, 0.15}},
		VisemeFF: {{[]string{"ih", "i"}, 0.25}, {[]string{"ee", "e"}, 0.15}},
		VisemeTH: {{[]string{"aa", "a"}, 0.25}, {[]string{"ih", "i"}, 0.30}},
		VisemeDD: {{[]string{"aa", "a"}, 0.30}, {[]string{"ih", "i"}, 0.20}},
		VisemeKK: {{[]string{"aa", "a"}, 0.35}, {[]string{"oh", "o"}, 0.15}},
		VisemeCH: {{[]string{"ou", "u"}, 0.45}, {[]string{"ih", "i"}, 0.25}},
		VisemeSS: {{[]string{"ih", "i"}, 0.40}, {[]string{"ee", "e"}, 0.25}},
		VisemeNN: {{[]string{"aa", "a"}, 0.20}, {[]string{"ih", "i"}, 0.20}},
		VisemeRR: {{[]string{"oh", "o"}, 0.40}, {[]string{"ou", "u"}, 0.30}},
	}

	// ARKit 52 blendshape recipes.
	arkitRecipes := map[Viseme][]recipeEntry{
		VisemeAA: {
			{[]string{"jawOpen"}, 0.75},
			{[]string{"mouthLowerDownLeft"}, 0.25},
			{[]string{"mouthLowerDownRight"}, 0.25},
		},
		VisemeE: {
			{[]string{"jawOpen"}, 0.38},
			{[]string{"mouthSmileLeft"}, 0.35},
			{[]string{"mouthSmileRight"}, 0.35},
			{[]string{"mouthStretchLeft"}, 0.25},
			{[]string{"mouthStretchRight"}, 0.25},
		},
		VisemeIH: {
			{[]string{"jawOpen"}, 0.25},
			{[]string{"mouthSmileLeft"}, 0.45},
			{[]string{"mouthSmileRight"}, 0.45},
			{[]string{"mouthStretchLeft"}, 0.30},
			{[]string{"mouthStretchRight"}, 0.30},
		},
		VisemeOH: {
			{[]string{"jawOpen"}, 0.55},
			{[]string{"mouthFunnel"}, 0.65},
		},
		VisemeOU: {
			{[]string{"jawOpen"}, 0.25},
			{[]string{"mouthPucker"}, 0.80},
			{[]string{"mouthFunnel"}, 0.30},
		},
		VisemePP: {
			{[]string{"mouthClose"}, 0.65},
			{[]string{"mouthPressLeft"}, 0.55},
			{[]string{"mouthPressRight"}, 0.55},
		},
		VisemeFF: {
			{[]string{"mouthRollLower"}, 0.55},
			{[]string{"mouthUpperUpLeft"}, 0.20},
			{[]string{"mouthUpperUpRight"}, 0.20},
			{[]string{"jawOpen"}, 0.12},
		},
		VisemeTH: {
			{[]string{"jawOpen"}, 0.25},
			{[]string{"mouthLowerDownLeft"}, 0.20},
			{[]string{"mouthLowerDownRight"}, 0.20},
			{[]string{"mouthStretchLeft"}, 0.15},
			{[]string{"mouthStretchRight"}, 0.15},
		},
		VisemeDD: {
			{[]string{"jawOpen"}, 0.32},
			{[]string{"mouthShrugUpper"}, 0.15},
		},
		VisemeKK: {
			{[]string{"jawOpen"}, 0.40},
			{[]string{"mouthFunnel"}, 0.15},
		},
		VisemeCH: {
			{[]string{"jawOpen"}, 0.28},
			{[]string{"mouthFunnel"}, 0.55},
			{[]string{"mouthPucker"}, 0.25},
		},
		VisemeSS: {
			{[]string{"jawOpen"}, 0.14},
			{[]string{"mouthStretchLeft"}, 0.35},
			{[]string{"mouthStretchRight"}, 0.35},
			{[]string{"mouthSmileLeft"}, 0.20},
			{[]string{"mouthSmileRight"}, 0.20},
		},
		VisemeNN: {
			{[]string{"jawOpen"}, 0.22},
			{[]string{"mouthClose"}, 0.15},
		},
		VisemeRR: {
			{[]string{"jawOpen"}, 0.26},
			{[]string{"mouthFunnel"}, 0.45},
			{[]string{"mouthPucker"}, 0.35},
		},
	}

	// kiln morph -pack facial recipes.
	facialRecipes := map[Viseme][]recipeEntry{
		VisemeAA: {{[]string{"jaw_open"}, 0.80}},
		VisemeE:  {{[]string{"jaw_open"}, 0.40}, {[]string{"smile"}, 0.45}},
		VisemeIH: {{[]string{"jaw_open"}, 0.25}, {[]string{"smile"}, 0.55}},
		VisemeOH: {{[]string{"jaw_open"}, 0.50}, {[]string{"mouth_o"}, 0.70}},
		VisemeOU: {{[]string{"jaw_open"}, 0.22}, {[]string{"mouth_o"}, 0.85}},
		VisemePP: {{[]string{"frown"}, 0.18}},
		VisemeFF: {{[]string{"jaw_open"}, 0.12}, {[]string{"smile"}, 0.22}, {[]string{"frown"}, 0.15}},
		VisemeTH: {{[]string{"jaw_open"}, 0.28}, {[]string{"smile"}, 0.20}},
		VisemeDD: {{[]string{"jaw_open"}, 0.34}, {[]string{"smile"}, 0.12}},
		VisemeKK: {{[]string{"jaw_open"}, 0.42}, {[]string{"mouth_o"}, 0.15}},
		VisemeCH: {{[]string{"jaw_open"}, 0.26}, {[]string{"mouth_o"}, 0.55}},
		VisemeSS: {{[]string{"jaw_open"}, 0.15}, {[]string{"smile"}, 0.42}},
		VisemeNN: {{[]string{"jaw_open"}, 0.22}, {[]string{"smile"}, 0.12}},
		VisemeRR: {{[]string{"jaw_open"}, 0.28}, {[]string{"mouth_o"}, 0.48}},
	}

	res := LipSyncTargetMap{
		Visemes: make(map[Viseme][]TargetWeight, len(AllVisemes)),
	}
	schemeCounts := map[string]int{}
	usedSet := map[int]string{}

	for _, v := range AllVisemes {
		if v == VisemeSIL {
			res.Visemes[v] = nil
			continue
		}
		if set == "arkit" {
			if tw := resolveRecipe(arkitRecipes[v]); len(tw) > 0 {
				res.Visemes[v] = tw
				schemeCounts["arkit"]++
				for _, w := range tw {
					usedSet[w.Index] = w.Name
				}
			}
			continue
		}
		if idx, name, ok := lookup(directNames[v]...); ok {
			res.Visemes[v] = []TargetWeight{{Index: idx, Name: name, Weight: 1.0}}
			schemeCounts["visemes"]++
			usedSet[idx] = name
			continue
		}
		if set == "visemes" {
			continue
		}
		if tw := resolveRecipe(vrmRecipes[v]); len(tw) > 0 {
			res.Visemes[v] = tw
			schemeCounts["vrm"]++
			for _, w := range tw {
				usedSet[w.Index] = w.Name
			}
			continue
		}
		if tw := resolveRecipe(arkitRecipes[v]); len(tw) > 0 {
			res.Visemes[v] = tw
			schemeCounts["arkit"]++
			for _, w := range tw {
				usedSet[w.Index] = w.Name
			}
			continue
		}
		if tw := resolveRecipe(facialRecipes[v]); len(tw) > 0 {
			res.Visemes[v] = tw
			schemeCounts["facial"]++
			for _, w := range tw {
				usedSet[w.Index] = w.Name
			}
			continue
		}
	}

	// Map eye blink targets in priority order.
	blinkPairs := [][2]string{
		{"eyeBlinkLeft", "eyeBlinkRight"},
		{"blink_l", "blink_r"},
		{"blinkLeft", "blinkRight"},
	}
	for _, pair := range blinkPairs {
		var matched []TargetWeight
		if idx, name, ok := lookup(pair[0]); ok {
			matched = append(matched, TargetWeight{Index: idx, Name: name, Weight: 1.0})
		}
		if idx, name, ok := lookup(pair[1]); ok {
			matched = append(matched, TargetWeight{Index: idx, Name: name, Weight: 1.0})
		}
		if len(matched) > 0 {
			res.BlinkTargets = matched
			for _, w := range matched {
				usedSet[w.Index] = w.Name
			}
			break
		}
	}
	if len(res.BlinkTargets) == 0 {
		if idx, name, ok := lookup("blink"); ok {
			res.BlinkTargets = []TargetWeight{{Index: idx, Name: name, Weight: 1.0}}
			usedSet[idx] = name
		}
	}

	// Determine dominant naming scheme.
	switch len(schemeCounts) {
	case 0:
		res.Scheme = ""
	case 1:
		for k := range schemeCounts {
			res.Scheme = k
		}
	default:
		res.Scheme = "mixed"
	}

	// Collect used target names in original mesh order.
	for i, name := range targetNames {
		if _, ok := usedSet[i]; ok {
			res.UsedTargets = append(res.UsedTargets, name)
		}
	}
	return res
}

// HasSpeechTargets reports whether at least one non-SIL viseme mapped to a morph target.
func (m LipSyncTargetMap) HasSpeechTargets() bool {
	for v, weights := range m.Visemes {
		if v != VisemeSIL && len(weights) > 0 {
			return true
		}
	}
	return false
}

// SampleLipSyncCurves samples smooth co-articulated morph target weights and optional blinks at fps.
func SampleLipSyncCurves(
	cues []VisemeCue,
	targetMap LipSyncTargetMap,
	fps int,
	intensity float64,
	blinkInterval float64,
	noBlinks bool,
) (times []float64, curves map[string][]float64, blinks []float64, duration float64) {
	if len(cues) == 0 {
		return nil, nil, nil, 0
	}
	duration = cues[len(cues)-1].Time
	if cues[len(cues)-1].Viseme != VisemeSIL {
		duration += 0.15
	}
	if duration < 0.1 {
		duration = 0.5
	}
	duration = Round6(duration)

	nFrames := max(2, scenecore2.FramesCovering(duration, float64(fps))+1)
	times = make([]float64, nFrames)
	for i := range nFrames {
		t := float64(i) / float64(fps)
		if i == nFrames-1 {
			t = duration
		}
		times[i] = Round6(t)
	}

	// Schedule natural periodic eye blinks deterministically.
	const (
		blinkClose = 0.06
		blinkHold  = 0.03
		blinkOpen  = 0.09
		blinkDur   = blinkClose + blinkHold + blinkOpen
	)
	if !noBlinks && blinkInterval > 0 && len(targetMap.BlinkTargets) > 0 {
		for tBlink := 0.5 * blinkInterval; tBlink+blinkDur <= duration+1e-6; tBlink += blinkInterval {
			blinks = append(blinks, Round6(tBlink))
		}
	}

	curves = make(map[string][]float64, len(targetMap.UsedTargets))
	for _, name := range targetMap.UsedTargets {
		curves[name] = make([]float64, nFrames)
	}

	for fi, t := range times {
		// Evaluate co-articulated viseme weights at time t.
		visWeights := evalCoarticulatedVisemes(cues, t)
		for v, vw := range visWeights {
			if vw <= 1e-6 {
				continue
			}
			for _, tw := range targetMap.Visemes[v] {
				curves[tw.Name][fi] += vw * tw.Weight * intensity
			}
		}

		// Layer periodic eye blinks.
		if len(blinks) > 0 {
			var blinkVal float64
			for _, bt := range blinks {
				if bv := evalBlinkEnvelope(t-bt, blinkClose, blinkHold, blinkOpen); bv > blinkVal {
					blinkVal = bv
				}
			}
			if blinkVal > 0 {
				for _, bw := range targetMap.BlinkTargets {
					if v := blinkVal * bw.Weight; v > curves[bw.Name][fi] {
						curves[bw.Name][fi] = v
					}
				}
			}
		}

		// Clamp every weight strictly to [0, 1] and round cleanly.
		for _, name := range targetMap.UsedTargets {
			curves[name][fi] = Round6(Clamp01(curves[name][fi]))
		}
	}

	return times, curves, blinks, duration
}

// evalCoarticulatedVisemes blends active visemes at time t with smooth cubic ease-in/out transitions
// and subtle anticipation of upcoming visemes for natural speech co-articulation.
func evalCoarticulatedVisemes(cues []VisemeCue, t float64) map[Viseme]float64 {
	out := make(map[Viseme]float64, 3)
	n := len(cues)
	if n == 0 {
		return out
	}
	if t <= cues[0].Time {
		if cues[0].Viseme != VisemeSIL {
			out[cues[0].Viseme] = 1.0
		}
		return out
	}
	if t >= cues[n-1].Time {
		if cues[n-1].Viseme == VisemeSIL {
			return out
		}
		// Smooth release back to silence after the last non-SIL cue.
		u := Clamp01((t - cues[n-1].Time) / 0.15)
		w := 1.0 - smoothstep(u)
		if w > 0 {
			out[cues[n-1].Viseme] = w
		}
		return out
	}

	// Find segment [k, k+1] containing t.
	k := 0
	for i := 0; i < n-1; i++ {
		if cues[i].Time <= t && t <= cues[i+1].Time {
			k = i
			break
		}
	}
	t0, t1 := cues[k].Time, cues[k+1].Time
	span := t1 - t0
	var u float64
	if span > 1e-9 {
		u = Clamp01((t - t0) / span)
	}
	s := smoothstep(u)
	w0 := 1.0 - s
	w1 := s

	// Anticipatory co-articulation: when a third cue follows closely (within 0.25s),
	// bleed a subtle 15% anticipation of the upcoming viseme near the end of the segment.
	var w2 float64
	if k+2 < n && cues[k+2].Viseme != VisemeSIL && cues[k+2].Time-t1 <= 0.25 && cues[k+2].Viseme != cues[k+1].Viseme {
		antic := 0.15 * smoothstep(Clamp01((u-0.4)/0.6))
		w2 = antic
		scale := 1.0 - antic
		w0 *= scale
		w1 *= scale
	}

	if cues[k].Viseme != VisemeSIL && w0 > 0 {
		out[cues[k].Viseme] += w0
	}
	if cues[k+1].Viseme != VisemeSIL && w1 > 0 {
		out[cues[k+1].Viseme] += w1
	}
	if w2 > 0 && k+2 < n && cues[k+2].Viseme != VisemeSIL {
		out[cues[k+2].Viseme] += w2
	}
	return out
}

func smoothstep(u float64) float64 {
	u = Clamp01(u)
	return u * u * (3.0 - 2.0*u)
}

func evalBlinkEnvelope(dt, closeDur, holdDur, openDur float64) float64 {
	if dt <= 0 || dt >= closeDur+holdDur+openDur {
		return 0
	}
	if dt < closeDur {
		return smoothstep(dt / closeDur)
	}
	if dt < closeDur+holdDur {
		return 1.0
	}
	return 1.0 - smoothstep((dt-closeDur-holdDur)/openDur)
}

// BakeLipSyncGLB bakes a smooth co-articulated lip-sync weights animation clip into a binary glTF (.glb),
// preserving all existing geometry, skinning, materials, and other animations.
func BakeLipSyncGLB(glb []byte, opts LipSyncOptions) (*LipSyncResult, error) {
	if len(glb) == 0 {
		return nil, fmt.Errorf("empty GLB input")
	}

	hasText := strings.TrimSpace(opts.Text) != ""
	hasCues := len(opts.Cues) > 0
	if hasText && hasCues {
		return nil, fmt.Errorf("specify either Text or Cues, not both")
	}
	if !hasText && !hasCues {
		return nil, fmt.Errorf("specify either Text or Cues")
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultLipSyncFPS
	}
	if fps < 1 || fps > MaxLipSyncFPS {
		return nil, fmt.Errorf("fps must be between 1 and %d, got %d", MaxLipSyncFPS, fps)
	}

	intensity := opts.Intensity
	if intensity == 0 {
		intensity = DefaultLipSyncIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 {
		return nil, fmt.Errorf("intensity must be finite and > 0, got %v", intensity)
	}

	clipName := strings.TrimSpace(opts.ClipName)
	if clipName == "" {
		clipName = DefaultLipSyncClipName
	}
	if opts.Set != "" && !slices.Contains(LipSyncSets, opts.Set) {
		return nil, fmt.Errorf("unknown shape set %q (want %s)", opts.Set, strings.Join(LipSyncSets, " or "))
	}
	if err := checkLipJawOptions(opts); err != nil {
		return nil, err
	}

	blinkInterval := opts.BlinkInterval
	if !opts.NoBlinks {
		if blinkInterval == 0 {
			blinkInterval = DefaultLipSyncBlinkInterval
		}
		if math.IsNaN(blinkInterval) || math.IsInf(blinkInterval, 0) || blinkInterval <= 0 {
			return nil, fmt.Errorf("blink-interval must be finite and > 0, got %v", blinkInterval)
		}
	}

	var cues []VisemeCue
	var wpm float64
	if hasText {
		wpm = opts.WPM
		if wpm == 0 {
			wpm = DefaultLipSyncWPM
		}
		var err error
		cues, _, err = TextToVisemesLang(opts.Text, opts.Lang, wpm)
		if err != nil {
			return nil, err
		}
	} else {
		cues = slices.Clone(opts.Cues)
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("parse GLB: %w", err)
	}

	var (
		channels      []scenecore2.GLBNodeChannel
		animatedNodes []int
		primaryTimes  []float64
		primaryCurves map[string][]float64
		primaryBlinks []float64
		primaryDur    float64
		primaryMap    LipSyncTargetMap
	)

	for nodeIdx, node := range doc.Nodes {
		if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		names := doc.Meshes[node.Mesh].MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		tmap := MapVisemeTargetsSet(names, opts.Set)
		if !tmap.HasSpeechTargets() {
			continue
		}
		rest := gltf.ResolveWeights(doc, nodeIdx)
		width := len(rest)
		if width == 0 {
			width = len(names)
			rest = make([]float32, width)
		}

		times, curves, blinks, dur := SampleLipSyncCurves(cues, tmap, fps, intensity, blinkInterval, opts.NoBlinks)
		nFrames := len(times)
		if width > math.MaxUint32/4/nFrames {
			return nil, fmt.Errorf("lip-sync track exceeds GLB buffer limit")
		}

		values := make([]float32, 0, width*nFrames)
		for fi := range nFrames {
			frameWeights := slices.Clone(rest)
			for ti, name := range names {
				if ti >= width {
					break
				}
				if curve, ok := curves[name]; ok {
					frameWeights[ti] = float32(curve[fi])
				}
			}
			values = append(values, frameWeights...)
		}

		channels = append(channels, scenecore2.GLBNodeChannel{
			Node:          nodeIdx,
			Path:          "weights",
			Values:        values,
			Interpolation: "LINEAR",
		})
		animatedNodes = append(animatedNodes, nodeIdx)

		if len(primaryTimes) == 0 {
			primaryTimes = times
			primaryCurves = curves
			primaryBlinks = blinks
			primaryDur = dur
			primaryMap = tmap
		}
	}

	var jaw *lipJaw
	if opts.Jaw != LipJawOff {
		jaw = findLipJaw(doc, opts.JawAxis)
		switch {
		case jaw == nil && opts.Jaw == LipJawOn:
			return nil, errors.New("-jaw on: the rig has no jaw joint (add one with kiln rig -face-bones jaw)")
		case jaw != nil && doc.Nodes[jaw.node].HasMatrix:
			return nil, fmt.Errorf("jaw joint %s has a matrix transform, which a glTF animation cannot turn; pass -jaw off", jaw.name)
		case jaw != nil && opts.Jaw != LipJawOn && lipJawAnimated(doc, clipName, jaw.node):
			return nil, fmt.Errorf("clip %q already animates the jaw joint %s; pass -jaw on to replace the clip with one that turns the jaw from the visemes, or -jaw off to leave the jaw out", clipName, jaw.name)
		}
	}

	if len(channels) == 0 && opts.Set != "" {
		return nil, fmt.Errorf("model has no %s morph targets (add them with kiln mesh -add-shapes %s)", opts.Set, opts.Set)
	}
	if len(channels) == 0 && jaw == nil {
		return nil, ErrNoFacialMorphTargets
	}

	var (
		jawDeg []float64
		jawMax float64
	)
	if jaw != nil {
		if len(primaryTimes) == 0 {
			primaryTimes, _, _, primaryDur = SampleLipSyncCurves(cues, LipSyncTargetMap{}, fps, intensity, 0, true)
			primaryCurves = map[string][]float64{}
		}
		jawMax = opts.JawMax
		if jawMax == 0 {
			jawMax = DefaultLipJawMax
			if len(channels) > 0 {
				jawMax *= LipJawShapeFactor
			}
		}
		var rot []float32
		rot, jawDeg = lipJawChannel(jaw, cues, primaryTimes, jawMax)
		channels = append(channels, scenecore2.GLBNodeChannel{Node: jaw.node, Path: "rotation", Values: rot, Interpolation: "LINEAR"})
		animatedNodes = append(animatedNodes, jaw.node)
	}

	times32 := make([]float32, len(primaryTimes))
	for i, t := range primaryTimes {
		times32[i] = float32(t)
	}

	outGLB, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:     clipName,
		Times:    times32,
		Channels: channels,
	}})
	if err != nil {
		return nil, fmt.Errorf("bake lip-sync animation: %w", err)
	}

	res := &LipSyncResult{
		GLB:           outGLB,
		Replaced:      replaced,
		AnimatedNodes: animatedNodes,
		Timeline: LipSyncTimeline{
			Version:       1,
			ClipName:      clipName,
			FPS:           fps,
			Duration:      primaryDur,
			FrameCount:    len(primaryTimes),
			Text:          strings.TrimSpace(opts.Text),
			Lang:          lipTimelineLang(opts.Lang),
			WPM:           wpm,
			Intensity:     intensity,
			Scheme:        primaryMap.Scheme,
			MappedTargets: primaryMap.UsedTargets,
			Cues:          cues,
			Blinks:        primaryBlinks,
			Times:         primaryTimes,
			Curves:        primaryCurves,
		},
	}
	if jaw != nil {
		res.Timeline.JawJoint, res.Timeline.JawAxis, res.Timeline.JawMax, res.Timeline.Jaw = jaw.name, jaw.label, jawMax, jawDeg
	}
	return res, nil
}

// EnsureFacialMorphTargetsGLB checks whether built has any speech-mappable morph targets; if not,
// it synthesizes the facial morph pack via GenerateMorphTargets and exports a GLB preserving embedded animations.
func EnsureFacialMorphTargetsGLB(b *scenemodel.Built) ([]byte, bool, error) {
	if b == nil {
		return nil, false, fmt.Errorf("nil built scene")
	}
	hasSpeech := false
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if MapVisemeTargets(d.MorphTargetNames()).HasSpeechTargets() {
			hasSpeech = true
			break
		}
	}
	autoMorphed := false
	if !hasSpeech {
		if _, err := GenerateMorphTargets(b, MorphGenOptions{
			Pack:     MorphPackFacial,
			Strength: 1.0,
			Normals:  true,
		}); err != nil {
			return nil, false, fmt.Errorf("auto-morph facial targets: %w", err)
		}
		autoMorphed = true
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, DefaultLipSyncFPS)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	glb, _, err := sceneexportglb.ExportGLB(b, modelAnims)
	if err != nil {
		return nil, autoMorphed, err
	}
	return glb, autoMorphed, nil
}
