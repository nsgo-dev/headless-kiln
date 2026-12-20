package match3art

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/nsgo-game/pkg/match3"
)

// Options say what a set holds.
type Options struct {
	Colors []Color
	Style  Style
	// Size is a frame's width and height in pixels.
	Size int
	// Stages are the hit-point stages drawn of each blocker kind, 1 to Stages[kind]; a kind not listed gets DefaultStages.
	Stages map[match3.BlockerKind]int
	// PopFrames and HintFrames are the frames of each piece's pop and hint pulse; 0 draws none.
	PopFrames, HintFrames int
	// PopMS and HintMS are the milliseconds each frame of a pop and of a hint pulse shows.
	PopMS, HintMS int
}

// DefaultStages are the hit-point stages a blocker kind gets.
const DefaultStages = 3

// MaxStages is the most hit-point stages a blocker kind gets.
const MaxStages = 9

// Frame is one picture of a set. Its Name is how the atlas names it: for a still piece the piece's match3 level layout token (<color>, <color>:<special>, special:color or item), for a blocker <kind>:<hp>, and for an animation frame <piece>:<animation>:<n>, n from 1.
type Frame struct {
	Name string `json:"name"`
	// Piece is the match3 piece the frame draws, absent for a blocker.
	Piece *match3.Piece `json:"piece,omitempty"`
	// Blocker and HP are the blocker kind and hit points the frame draws.
	Blocker match3.BlockerKind `json:"blocker,omitempty"`
	HP      int                `json:"hp,omitempty"`
	// Animation is pop or hint for an animation frame.
	Animation string `json:"animation,omitempty"`
	// Duration is the milliseconds an animation frame shows.
	Duration int          `json:"duration,omitempty"`
	Image    *image.NRGBA `json:"-"`
}

// Animation is a tag of the atlas: Name is <piece>:<pop|hint>, over frames From to To of the atlas, counted from 0.
type Animation struct {
	Name  string `json:"name"`
	Piece string `json:"piece"`
	Kind  string `json:"kind"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Loop  bool   `json:"loop"`
}

// Set is the drawn art.
type Set struct {
	Colors     []Color
	Style      Style
	Size       int
	Frames     []Frame
	Animations []Animation
	// Stages are the hit-point stages drawn of each blocker kind.
	Stages map[match3.BlockerKind]int
	byName map[string]int
}

// Tokens are the pieces a set of colors draws, in its order: each colour's regular piece, then each colour's line_h, line_v and area specials, the colourless colour bomb and the bring-down item.
func tokens(colors []Color) []token {
	var out []token
	for _, c := range colors {
		out = append(out, token{name: c.Name, color: c})
	}
	for _, k := range SpecialKinds {
		if k == match3.SpecialColor {
			continue
		}
		for _, c := range colors {
			out = append(out, token{name: c.Name + ":" + string(k), color: c, special: k})
		}
	}
	return append(out, token{name: "special:" + string(match3.SpecialColor), special: match3.SpecialColor}, token{name: "item", item: true})
}

// Build draws the set.
func Build(o Options) (*Set, error) {
	if len(o.Colors) < 3 || len(o.Colors) > MaxColors {
		return nil, fmt.Errorf("a set has 3 to %d colours, got %d", MaxColors, len(o.Colors))
	}
	if !slices.Contains(Styles, o.Style) {
		return nil, fmt.Errorf("unknown style %q", o.Style)
	}
	if o.Size < 8 {
		return nil, fmt.Errorf("frames must be at least 8 pixels, got %d", o.Size)
	}
	if o.PopFrames == 1 || o.HintFrames == 1 || o.PopFrames < 0 || o.HintFrames < 0 {
		return nil, fmt.Errorf("an animation has 0 or at least 2 frames")
	}
	if (o.PopFrames > 0 && o.PopMS <= 0) || (o.HintFrames > 0 && o.HintMS <= 0) {
		return nil, fmt.Errorf("animation frames need a duration above 0")
	}
	s := &Set{Colors: o.Colors, Style: o.Style, Size: o.Size, Stages: map[match3.BlockerKind]int{}, byName: map[string]int{}}
	add := func(f Frame) error {
		if _, dup := s.byName[f.Name]; dup {
			return fmt.Errorf("two frames would be named %q; rename the colour", f.Name)
		}
		s.byName[f.Name] = len(s.Frames)
		s.Frames = append(s.Frames, f)
		return nil
	}
	toks := tokens(o.Colors)
	for _, t := range toks {
		p := t.piece()
		if err := add(Frame{Name: t.name, Piece: &p, Image: drawToken(o.Size, o.Style, o.Colors, t)}); err != nil {
			return nil, err
		}
	}
	for _, k := range BlockerKinds {
		n := o.Stages[k]
		if n == 0 {
			n = DefaultStages
		}
		if n < 1 || n > MaxStages {
			return nil, fmt.Errorf("%s has 1 to %d stages, got %d", k, MaxStages, n)
		}
		s.Stages[k] = n
		for hp := 1; hp <= n; hp++ {
			if err := add(Frame{Name: string(k) + ":" + strconv.Itoa(hp), Blocker: k, HP: hp, Image: drawBlocker(o.Size, o.Style, k, hp)}); err != nil {
				return nil, err
			}
		}
	}
	for _, t := range toks {
		p := t.piece()
		for _, a := range []struct {
			kind string
			n    int
			ms   int
			loop bool
			draw func(int, Style, []Color, token, int, int) *image.NRGBA
		}{{"pop", o.PopFrames, o.PopMS, false, drawPop}, {"hint", o.HintFrames, o.HintMS, true, drawHint}} {
			if a.n == 0 {
				continue
			}
			anim := Animation{Name: t.name + ":" + a.kind, Piece: t.name, Kind: a.kind, From: len(s.Frames), Loop: a.loop}
			for i := range a.n {
				f := Frame{Name: anim.Name + ":" + strconv.Itoa(i+1), Piece: &p, Animation: a.kind, Duration: a.ms, Image: a.draw(o.Size, o.Style, o.Colors, t, i, a.n)}
				if err := add(f); err != nil {
					return nil, err
				}
			}
			anim.To = len(s.Frames) - 1
			s.Animations = append(s.Animations, anim)
		}
	}
	return s, nil
}

// Image returns the still frame named name: a piece's layout token or <kind>:<hp>.
func (s *Set) Image(name string) (*image.NRGBA, bool) {
	i, ok := s.byName[name]
	if !ok {
		return nil, false
	}
	return s.Frames[i].Image, true
}

// PieceName is the frame name of p, the match3 layout token of the piece: "" for an empty cell.
func (s *Set) PieceName(p match3.Piece) string {
	switch {
	case p.Item:
		return "item"
	case p.Color == 0 && p.Special != match3.SpecialNone:
		return "special:" + string(p.Special)
	case p.Color < 1 || p.Color > len(s.Colors):
		return ""
	case p.Special != match3.SpecialNone:
		return s.Colors[p.Color-1].Name + ":" + string(p.Special)
	}
	return s.Colors[p.Color-1].Name
}

// BlockerName is the frame of kind at hp, the last stage drawn for hit points beyond it.
func (s *Set) BlockerName(kind match3.BlockerKind, hp int) string {
	return string(kind) + ":" + strconv.Itoa(min(max(hp, 1), s.Stages[kind]))
}

// sheetPad is the transparent gutter between frames, so filtering never samples a neighbour.
const sheetPad = 2

// Sheet packs the frames into a grid of columns frames a row (a square grid when 0) and returns the sheet and its TexturePacker JSON (Hash) atlas, which names the sheet name: every frame with its rectangle and a centred pivot, each animation frame with its duration, and each animation as an Aseprite frame tag in meta.frameTags, a pop playing once and a hint looping, which NSGo Game's sprite.LoadAtlas turns into Animations.
func (s *Set) Sheet(name string, columns int) (*image.NRGBA, []byte, error) {
	n := len(s.Frames)
	cols := columns
	if cols <= 0 {
		for cols = 1; cols*cols < n; cols++ {
		}
	}
	cols = min(cols, n)
	rows := (n + cols - 1) / cols
	stride := s.Size + sheetPad
	w, h := cols*stride-sheetPad, rows*stride-sheetPad
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a sheet of %d frames of %d pixels is %dx%d, beyond 8192 a side; lower -size or the animation frames", n, s.Size, w, h)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	at := &spritesheet.Atlas{
		Version: 1, Image: name, Width: w, Height: h, CellWidth: s.Size, CellHeight: s.Size,
		Directions: 1, FramesPerDir: n, Ortho: true,
	}
	for i, f := range s.Frames {
		x, y := (i%cols)*stride, (i/cols)*stride
		draw.Draw(sheet, image.Rect(x, y, x+s.Size, y+s.Size), f.Image, image.Point{}, draw.Src)
		at.Frames = append(at.Frames, spritesheet.Frame{
			Name: f.Name, Direction: spritesheet.DirectionName(0, 1), Frame: i + 1,
			X: x, Y: y, W: s.Size, H: s.Size, PivotX: 0.5, PivotY: 0.5, Duration: f.Duration,
		})
	}
	for _, a := range s.Animations {
		t := spritesheet.TagInfo{Name: a.Name, From: a.From, To: a.To, Direction: "forward"}
		if !a.Loop {
			t.Repeat = 1
		}
		at.Tags = append(at.Tags, t)
	}
	data, err := spritesheet.Encode(at, spritesheet.FormatTexturePacker)
	if err != nil {
		return nil, nil, err
	}
	return sheet, append(data, '\n'), nil
}
