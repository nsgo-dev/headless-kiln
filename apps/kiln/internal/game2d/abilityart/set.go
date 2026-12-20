package abilityart

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"github.com/nsgo-dev/nsgo-game/pkg/stats"
)

// Ability states, the frames drawn for each ability.
const (
	// StateReady is the icon in full colour; its frame is named by the ability's ID.
	StateReady = "ready"
	// StateCooldown darkens the part of the icon still cooling down, drawn for an ability with a cooldown or a recharge.
	StateCooldown = "cooldown"
	// StateDisabled is the icon in gray.
	StateDisabled = "disabled"
	// StateNoResource tints the icon blue, drawn for an ability with costs.
	StateNoResource = "noresource"
)

// Options say how a set is drawn.
type Options struct {
	// Size is a frame's width and height in pixels, one of Sizes.
	Size int
	// Frame is the frames' shape, one of Frames.
	Frame string
	// Cooldown is the fraction of its cooldown an ability's cooldown frame shows left, above 0 and below 1.
	Cooldown float64
	// StepRate is the fixed steps a second a status's duration is counted in, as its stats.Effect's Steps.
	StepRate int
}

// Frame is one picture of a set. Its Name is how the atlas names it: the ability's or status's ID for a ready ability or a status, else <id>.<state>.
type Frame struct {
	Name  string      `json:"name"`
	ID    string      `json:"id"`
	State string      `json:"state"`
	Image *image.RGBA `json:"-"`
}

// Set is a drawn spec.
type Set struct {
	Spec    *Spec
	Options Options
	Frames  []Frame
	byName  map[string]int
}

// FrameName is the atlas name of an entry's frame in state; a ready ability's and a status's frame take the entry's ID.
func FrameName(id, state string) string {
	if state == StateReady || state == KindBuff || state == KindDebuff {
		return id
	}
	return id + "." + state
}

// AbilityStates are the states drawn for a: ready and disabled, cooldown with a cooldown or a recharge, and noresource with costs.
func AbilityStates(a *Ability) []string {
	states := []string{StateReady}
	if a.Cooldown > 0 || a.Recharge > 0 {
		states = append(states, StateCooldown)
	}
	states = append(states, StateDisabled)
	if len(a.Costs) > 0 {
		states = append(states, StateNoResource)
	}
	return states
}

// Build draws a checked spec: each ability's states in AbilityStates order, then each status.
func Build(s *Spec, o Options) (*Set, error) {
	switch {
	case !slices.Contains(Sizes, o.Size):
		return nil, fmt.Errorf("size must be one of %v pixels, got %d", Sizes, o.Size)
	case !slices.Contains(Frames, o.Frame):
		return nil, fmt.Errorf("frame must be round, square or hex, got %q", o.Frame)
	case !(o.Cooldown > 0 && o.Cooldown < 1):
		return nil, fmt.Errorf("cooldown must be above 0 and below 1, got %v", o.Cooldown)
	case o.StepRate < 1 || o.StepRate > 1000:
		return nil, fmt.Errorf("step rate must be 1 to 1000 steps a second, got %d", o.StepRate)
	}
	set := &Set{Spec: s, Options: o, byName: map[string]int{}}
	p := newPainter(o.Size, o.Frame)
	add := func(id, state string, img *image.RGBA) error {
		name := FrameName(id, state)
		if _, dup := set.byName[name]; dup {
			return fmt.Errorf("two frames named %q", name)
		}
		set.byName[name] = len(set.Frames)
		set.Frames = append(set.Frames, Frame{Name: name, ID: id, State: state, Image: img})
		return nil
	}
	for i := range s.Abilities {
		a := &s.Abilities[i]
		el, _ := elementOf(a.Element)
		item := p.item(a.Glyph, el)
		ready := p.ready(item, el)
		for _, st := range AbilityStates(a) {
			img := ready
			switch st {
			case StateCooldown:
				img = p.cooldown(ready, o.Cooldown)
			case StateDisabled:
				img = p.disabled(item, el)
			case StateNoResource:
				img = p.noResource(ready)
			}
			if err := add(a.ID, st, img); err != nil {
				return nil, err
			}
		}
	}
	for i := range s.Statuses {
		st := &s.Statuses[i]
		el, _ := elementOf(st.Element)
		img := p.status(p.ready(p.item(st.Glyph, el), el), st.Kind, *st.Remaining, st.Stacks)
		if err := add(st.ID, st.Kind, img); err != nil {
			return nil, err
		}
	}
	return set, nil
}

// Image is the frame named name.
func (s *Set) Image(name string) (*image.RGBA, bool) {
	i, ok := s.byName[name]
	if !ok {
		return nil, false
	}
	return s.Frames[i].Image, true
}

// elementTag is the gameplay tag an ability or a status of element carries.
func elementTag(element string) string { return "element." + element }

// StatusTag is the gameplay tag a status grants while it is on: status.buff.<id> or status.debuff.<id>.
func StatusTag(st *Status) string { return "status." + st.Kind + "." + st.ID }

// AbilitySet is the spec's abilities as an NSGo Game version 2 ability set, each with its element's tag, element.<element>, added to its tags. A Def has no icon field, so a game finds an ability's icon by its ID, the name of its ready frame.
func (s *Set) AbilitySet() *ability.Set {
	out := &ability.Set{Version: ability.CurrentVersion, Abilities: []ability.Def{}}
	for _, a := range s.Spec.Abilities {
		d := a.Def.Clone()
		if t := elementTag(a.Element); !slices.Contains(d.Tags, t) {
			d.Tags = append(d.Tags, t)
		}
		out.Abilities = append(out.Abilities, d)
	}
	return out
}

// StatsFile is the spec's statuses as the effects of an NSGo Game version 2 stats file without stats, false when there are none: each a timed effect of its duration in steps, rounded up, or an infinite one without a duration, tagged with its element, granting its StatusTag and stacking to its maxStacks. The effects change no stats; a game adds its modifiers.
func (s *Set) StatsFile() (*stats.File, bool) {
	if len(s.Spec.Statuses) == 0 {
		return nil, false
	}
	f := &stats.File{Version: stats.CurrentVersion, Stats: []stats.Def{}}
	for i := range s.Spec.Statuses {
		st := &s.Spec.Statuses[i]
		e := stats.Effect{Name: st.ID, Kind: stats.EffectInfinite, Tags: []string{elementTag(st.Element)}, GrantTags: []string{StatusTag(st)}}
		if st.Duration > 0 {
			e.Kind, e.Steps = stats.EffectTimed, Steps(st.Duration, s.Options.StepRate)
		}
		if st.MaxStacks > 1 {
			e.Stacking = &stats.Stacking{Limit: st.MaxStacks}
		}
		f.Effects = append(f.Effects, e)
	}
	return f, true
}

// Steps is d in fixed steps at rate a second, rounded up as NSGo Game's ability.Caster rounds a duration.
func Steps(d time.Duration, rate int) int {
	return int(math.Ceil(d.Seconds()*float64(rate) - 1e-9))
}

// sheetPad is the transparent gutter between frames, so filtering never samples a neighbour.
const sheetPad = 2

// Cell is where a frame goes on the sheet, in cells.
type Cell struct{ Col, Row int }

// Layout places the frames: with columns 0, one row per ability holding its states and the statuses after them in rows as wide as the widest ability row (4 when there are no abilities); else a grid columns wide in frame order.
func (s *Set) Layout(columns int) ([]Cell, int, int) {
	cells := make([]Cell, len(s.Frames))
	if columns > 0 {
		cols := min(columns, len(s.Frames))
		for i := range cells {
			cells[i] = Cell{i % cols, i / cols}
		}
		return cells, cols, (len(s.Frames) + cols - 1) / cols
	}
	cols, row, i := 0, 0, 0
	for _, a := range s.Spec.Abilities {
		n := len(AbilityStates(&a))
		cols = max(cols, n)
		for c := range n {
			cells[i] = Cell{c, row}
			i++
		}
		row++
	}
	if cols == 0 {
		cols = 4
	}
	for k := range s.Spec.Statuses {
		cells[i] = Cell{k % cols, row + k/cols}
		i++
	}
	rows := row + (len(s.Spec.Statuses)+cols-1)/cols
	return cells, cols, rows
}

// Sheet packs the frames as Layout places them and returns the sheet and its TexturePacker JSON (Hash) atlas, which names the sheet name: every frame with its rectangle and a centred pivot, which NSGo Game's sprite.LoadAtlas reads.
func (s *Set) Sheet(name string, columns int) (*image.NRGBA, []byte, error) {
	if len(s.Frames) == 0 {
		return nil, nil, errors.New("no frames")
	}
	cells, cols, rows := s.Layout(columns)
	size := s.Options.Size
	stride := size + sheetPad
	w, h := cols*stride-sheetPad, rows*stride-sheetPad
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a sheet of %d frames of %d pixels is %dx%d, beyond 8192 a side; lower -size or set -columns", len(s.Frames), size, w, h)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	at := &spritesheet.Atlas{
		Version: 1, Image: name, Width: w, Height: h, CellWidth: size, CellHeight: size,
		Directions: 1, FramesPerDir: len(s.Frames), Ortho: true,
	}
	for i, f := range s.Frames {
		x, y := cells[i].Col*stride, cells[i].Row*stride
		draw.Draw(sheet, image.Rect(x, y, x+size, y+size), f.Image, image.Point{}, draw.Src)
		at.Frames = append(at.Frames, spritesheet.Frame{
			Name: f.Name, Direction: spritesheet.DirectionName(0, 1), Frame: i + 1,
			X: x, Y: y, W: size, H: size, PivotX: 0.5, PivotY: 0.5,
		})
	}
	data, err := spritesheet.Encode(at, spritesheet.FormatTexturePacker)
	if err != nil {
		return nil, nil, err
	}
	return sheet, append(data, '\n'), nil
}
