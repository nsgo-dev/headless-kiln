// Package mediabuses lays out the mixer buses of kiln audiopack -buses, as FMOD and Wwise mixer buses and Unity AudioMixer snapshots do: it sorts clips into music, effects, voice, ambience and UI groups by folder or file name, sets each group's bus volume from the clips' measured loudness so the groups sit at fixed relative levels, ducks music and ambience under voice, and lays out the auxiliary reverb buses the sound zones of kiln acoustics -engine nsgo send to, each fitted to a room class's RT60. It writes the audio section of an NSGo Game game.yaml and checks it with NSGo Game's own parser.
package mediabuses

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
)

// The groups and the NSGo Game buses they play on. Effects is "effects" because that is the bus NSGo Game plays a sound resource without a bus on.
const (
	Music    = "music"
	Effects  = "effects"
	Voice    = "voice"
	Ambience = "ambience"
	UI       = "ui"
)

// Groups are the groups in the order their buses are declared.
var Groups = []string{Music, Effects, Voice, Ambience, UI}

// Levels are each group's loudness relative to voice in LU, the starting mix game audio guides give: dialogue on top, effects just under it, UI under those, music under the action and ambience as a bed.
var Levels = map[string]float64{
	Voice:    0,
	Effects:  -3,
	UI:       -6,
	Music:    -8,
	Ambience: -12,
}

// keywords map the words of folder and file names to groups.
var keywords = map[string]string{
	"music": Music, "mus": Music, "bgm": Music, "soundtrack": Music, "ost": Music, "score": Music, "stinger": Music, "stingers": Music, "jingle": Music, "jingles": Music,
	"sfx": Effects, "fx": Effects, "se": Effects, "effects": Effects, "effect": Effects, "foley": Effects,
	"voice": Voice, "voices": Voice, "vo": Voice, "vox": Voice, "dialogue": Voice, "dialogues": Voice, "dialog": Voice, "dlg": Voice, "speech": Voice, "bark": Voice, "barks": Voice, "narration": Voice, "narrator": Voice,
	"ambience": Ambience, "ambiences": Ambience, "ambiance": Ambience, "ambient": Ambience, "amb": Ambience, "atmos": Ambience, "atmosphere": Ambience, "roomtone": Ambience,
	"ui": UI, "gui": UI, "hud": UI, "menu": UI, "menus": UI, "interface": UI, "frontend": UI,
}

// Ducking of music and ambience under voice: the reduction in dB and the envelope.
const (
	MusicDuckDB    = -9.0
	AmbienceDuckDB = -6.0
	DuckAttack     = 200 * time.Millisecond
	DuckRelease    = 800 * time.Millisecond
)

// MaxSpreadLU is the widest loudness range one bus volume fixes: beyond it, the group's loudest and quietest clips sit more than 3 LU either side of its level.
const MaxSpreadLU = 6.0

// words splits s into lower-case runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// GroupOf derives the group of the clip at path: a word of its folder or the folder above names it, the nearer first, or else the first word of its file name does, as in mus_title or vo_intro_01. rule says which, such as "folder sfx" or "name vo"; ok is false when neither names a group.
func GroupOf(path string) (group, rule string, ok bool) {
	dir := filepath.Dir(filepath.Clean(path))
	for range 2 {
		base := filepath.Base(dir)
		if base == "." || base == string(filepath.Separator) || base == ".." {
			break
		}
		for _, w := range words(base) {
			if g, ok := keywords[w]; ok {
				return g, "folder " + base, true
			}
		}
		dir = filepath.Dir(dir)
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if ws := words(name); len(ws) > 0 {
		if g, ok := keywords[ws[0]]; ok {
			return g, "name " + ws[0], true
		}
	}
	return "", "", false
}

// Clip is one processed clip: its name, input, integrated loudness in LUFS (-Inf when silent) and sample rate.
type Clip struct {
	Name  string
	Input string
	LUFS  float64
	Rate  int
}

// Options configures Build. Acoustics, when set, adds the reverb send buses of its rooms (PlanReverbs), or with Room set one SendBus bus fitted to the RT60 of the room it names.
type Options struct {
	Acoustics *Acoustics
	Room      string
}

// BusReport is how Build set one bus. LUFS is the median loudness of the group's clips that are not silent, nil when all are, and SpreadLU the loudest minus the quietest. LevelLU is the group's level relative to voice (Levels). Volume is the bus's default volume, a linear gain, and VolumeDB the same in dB; both are nil when the group has no loudness to set them from.
type BusReport struct {
	Name     string   `json:"name"`
	Clips    int      `json:"clips"`
	LUFS     *float64 `json:"lufs"`
	SpreadLU float64  `json:"spreadLU"`
	LevelLU  float64  `json:"levelLU"`
	Volume   *float32 `json:"volume"`
	VolumeDB *float64 `json:"volumeDB"`
}

// Layout is the audio section Build made and how. Assign maps each clip with a group to its bus, and Rules to the rule that gave its group (GroupOf).
type Layout struct {
	Audio       project.Audio
	Buses       []BusReport
	Reverbs     []ReverbBus
	Assign      map[string]string
	Rules       map[string]string
	Notes       []string
	Diagnostics []diag.Diagnostic
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// duckAmount is the NSGo Game duck amount, the fraction of the volume taken off, that lowers a bus by db.
func duckAmount(db float64) float32 {
	return float32(round(1-math.Pow(10, db/20), 3))
}

// Build sorts clips into groups and lays out their buses, ducking and reverb, with diagnostics: audio-bus-unassigned for a clip in no group, audio-bus-spread for a group too uneven for one volume, audio-bus-no-duck for a voice bus nothing ducks under and audio-bus-effect-range for a reverb bus the runtime cannot fit to its room.
func Build(clips []Clip, o Options) (*Layout, error) {
	l := &Layout{Assign: map[string]string{}, Rules: map[string]string{}}
	add := func(sev, code, file, object, field, msg, fix string) {
		l.Diagnostics = append(l.Diagnostics, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageInspect, File: file, Object: object, Field: field, Message: msg, Fix: fix})
	}
	members := map[string][]Clip{}
	for _, c := range clips {
		g, rule, ok := GroupOf(c.Input)
		if !ok {
			add(diag.Warning, diag.CodeAudioBusUnassigned, c.Input, c.Name, "", fmt.Sprintf("clip %q is in no folder and has no file name prefix that names a group, so it gets no bus; NSGo Game plays a sound resource without a bus on %q", c.Name, Effects), "put it in a folder named music, sfx, voice, ambience or ui, or start its name with one, such as mus_ or vo_")
			continue
		}
		members[g] = append(members[g], c)
		l.Assign[c.Name] = g
		l.Rules[c.Name] = rule
	}

	// Each group's gain is its level minus its loudness; the loudest gain is 0 dB so no volume passes 1.
	gains := map[string]float64{}
	top := math.Inf(-1)
	for _, g := range Groups {
		cs := members[g]
		if len(cs) == 0 {
			continue
		}
		r := BusReport{Name: g, Clips: len(cs), LevelLU: Levels[g]}
		var loud []float64
		var lo, hi Clip
		for _, c := range cs {
			if math.IsInf(c.LUFS, 0) || math.IsNaN(c.LUFS) {
				continue
			}
			if len(loud) == 0 || c.LUFS < lo.LUFS {
				lo = c
			}
			if len(loud) == 0 || c.LUFS > hi.LUFS {
				hi = c
			}
			loud = append(loud, c.LUFS)
		}
		if len(loud) > 0 {
			m := round(median(loud), 3)
			r.LUFS = &m
			r.SpreadLU = round(hi.LUFS-lo.LUFS, 3)
			gains[g] = Levels[g] - m
			top = max(top, gains[g])
			if r.SpreadLU > MaxSpreadLU {
				add(diag.Warning, diag.CodeAudioBusSpread, hi.Input, g, "", fmt.Sprintf("bus %q spans %.1f LU, from %q at %.1f LUFS to %q at %.1f LUFS, more than one bus volume fixes (%g LU)", g, r.SpreadLU, lo.Name, lo.LUFS, hi.Name, hi.LUFS, MaxSpreadLU), "normalize the clips with -lufs, or move the outliers to a group of their own")
			}
		} else {
			l.Notes = append(l.Notes, fmt.Sprintf("every clip of bus %q is silent, so its volume is left at 1", g))
		}
		l.Buses = append(l.Buses, r)
	}
	for i := range l.Buses {
		r := &l.Buses[i]
		bus := project.Bus{Name: r.Name}
		if g, ok := gains[r.Name]; ok {
			v := float32(round(math.Pow(10, (g-top)/20), 3))
			db := round(20*math.Log10(float64(v)), 2)
			r.Volume, r.VolumeDB = &v, &db
			bus.Volume = &v
		}
		l.Audio.Buses = append(l.Audio.Buses, bus)
	}

	if len(members[Voice]) > 0 {
		for _, d := range []struct {
			bus string
			db  float64
		}{{Music, MusicDuckDB}, {Ambience, AmbienceDuckDB}} {
			if len(members[d.bus]) > 0 {
				l.Audio.Duck = append(l.Audio.Duck, project.BusDuck{Bus: d.bus, By: Voice, Amount: duckAmount(d.db), Attack: DuckAttack, Release: DuckRelease})
			}
		}
		if len(l.Audio.Duck) == 0 {
			add(diag.Warning, diag.CodeAudioBusNoDuck, members[Voice][0].Input, Voice, "duck", fmt.Sprintf("bus %q has nothing ducked under it, since no clip is music or ambience, so a game's music would play over the dialogue at full level", Voice), "pack the music and ambience with the voice clips, or add audio.duck rules for the game's own music buses by hand")
		}
	}

	if a := o.Acoustics; a != nil {
		buses, err := reverbBuses(a, o.Room)
		if err != nil {
			return nil, err
		}
		if len(buses) == 0 {
			l.Notes = append(l.Notes, fmt.Sprintf("%s has no enclosed room with a reverberation time, so -acoustics adds no reverb bus", a.File))
		}
		for _, b := range buses {
			i := len(l.Audio.Buses)
			l.Audio.Buses = append(l.Audio.Buses, project.Bus{Name: b.Name, Effects: []project.Effect{{Reverb: &project.Reverb{RoomSize: b.Fit.RoomSize, Damping: b.Fit.Damping, Wet: b.Fit.Wet}}}})
			// The finding is on the written file, which the caller names.
			for _, p := range b.Fit.Clamped {
				add(diag.Warning, diag.CodeAudioBusEffectRange, "", b.Name, fmt.Sprintf("audio.buses[%d].effects[0].reverb.%s", i, p.Param), p.Message, p.Fix)
			}
		}
		l.Reverbs = buses
	}
	return l, nil
}

// reverbBuses are the reverb send buses of a: one per room class (PlanReverbs), or with room set one SendBus bus fitted to that room for every room.
func reverbBuses(a *Acoustics, room string) ([]ReverbBus, error) {
	if room == "" {
		buses, err := PlanReverbs(a.Rooms, MixRate)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.File, err)
		}
		return buses, nil
	}
	r, err := a.Pick(room)
	if err != nil {
		return nil, err
	}
	fit, err := FitReverb(r.Name, r.RT60, MixRate)
	if err != nil {
		return nil, fmt.Errorf("%s: room %q: %w", a.File, r.Name, err)
	}
	b := ReverbBus{Name: SendBus, Fit: fit}
	for i := range a.Rooms {
		if reverberant(&a.Rooms[i]) {
			b.Rooms = append(b.Rooms, a.Rooms[i].Name)
		}
	}
	return []ReverbBus{b}, nil
}
