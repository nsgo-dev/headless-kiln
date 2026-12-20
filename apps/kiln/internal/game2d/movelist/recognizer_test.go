package movelist

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
)

// frame is one step of synthetic input, its direction relative to a fighter facing right.
type frame struct {
	dir  fighting.Direction
	held []string // button actions held
}

func neutral(n int) []frame { return hold(fighting.Neutral, n) }

func hold(d fighting.Direction, n int) []frame {
	out := make([]frame, n)
	for i := range out {
		out[i].dir = d
	}
	return out
}

func digit(s string) fighting.Direction { return fighting.Direction(s[0] - '0') }

// perform is the quickest clean input of a move: its charge held for its steps, one step on each motion entry, and every button pressed on the motion's last step, or on a neutral step without a motion.
func perform(f *File, set *fighting.MoveSet, i int) []frame {
	m := set.Moves[i]
	n := f.Moves[i].notation
	out := neutral(3)
	if m.Charge != nil {
		out = append(out, hold(digit(n.Charge), m.Charge.Steps)...)
	}
	for _, e := range m.Motion {
		out = append(out, frame{dir: digit(e)})
	}
	if len(m.Motion) == 0 {
		out = append(out, frame{dir: fighting.Neutral})
	}
	out[len(out)-1].held = m.Press
	return out
}

// run feeds the frames, mirrored for a fighter facing left, and returns each step's result.
func run(t *testing.T, set *fighting.MoveSet, frames []frame, facing fighting.Facing) []fighting.Result {
	t.Helper()
	r, err := fighting.NewRecognizer(set)
	if err != nil {
		t.Fatal(err)
	}
	bit := map[string]uint32{}
	for k, b := range r.Buttons() {
		bit[b] = 1 << k
	}
	var out []fighting.Result
	for _, fr := range frames {
		var held uint32
		for _, b := range fr.held {
			held |= bit[b]
		}
		raw := fr.dir
		if facing == fighting.FaceLeft {
			raw = raw.Mirror()
		}
		res := r.Feed(raw, held, facing)
		res.Moves = slices.Clone(res.Moves)
		res.Combos = slices.Clone(res.Combos)
		out = append(out, res)
	}
	return out
}

func names(ms []fighting.Match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Name)
	}
	return out
}

func fired(rs []fighting.Result, name string) bool {
	for _, r := range rs {
		if slices.Contains(names(r.Moves), name) || slices.Contains(names(r.Combos), name) {
			return true
		}
	}
	return false
}

// TestEveryMoveComesOut performs each move of both samples facing right and facing left, and requires the Recognizer to rank exactly that move first on the last step and to complete it on no earlier step.
func TestEveryMoveComesOut(t *testing.T) {
	for _, file := range []string{"sample.movelist.yaml", "sample.movelist.txt"} {
		f, _ := mustLoad(t, file)
		set := mustSet(t, f)
		for i, m := range set.Moves {
			for _, facing := range []fighting.Facing{fighting.FaceRight, fighting.FaceLeft} {
				t.Run(fmt.Sprintf("%s/%s/%d", file, m.Name, facing), func(t *testing.T) {
					rs := run(t, set, perform(f, set, i), facing)
					last := rs[len(rs)-1]
					if len(last.Moves) == 0 || last.Moves[0].Name != m.Name {
						t.Fatalf("last step completes %v, want %s first", names(last.Moves), m.Name)
					}
					if fired(rs[:len(rs)-1], m.Name) {
						t.Errorf("%s completes before its last step", m.Name)
					}
				})
			}
		}
	}
}

// TestFacingMirrors performs the fireball with the absolute directions of a fighter facing right while the fighter faces left, which is 214, a backward quarter circle, so it does not come out.
func TestFacingMirrors(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	set := mustSet(t, f)
	frames := perform(f, set, moveIndex(t, set, "Fireball"))
	for i := range frames {
		frames[i].dir = frames[i].dir.Mirror()
	}
	if rs := run(t, set, frames, fighting.FaceRight); fired(rs, "Fireball") {
		t.Error("214P facing right comes out as Fireball")
	}
	if rs := run(t, set, frames, fighting.FaceLeft); fired(rs, "Fireball") {
		t.Error("absolute 236P facing left comes out as Fireball")
	}
}

func moveIndex(t *testing.T, set *fighting.MoveSet, name string) int {
	t.Helper()
	for i, m := range set.Moves {
		if m.Name == name {
			return i
		}
	}
	t.Fatalf("no move %s", name)
	return 0
}

// TestNearMissesDoNotComeOut feeds inputs one mistake away from a move: the wrong order, too slow, a charge too short, the button too late, a chord too far apart.
func TestNearMissesDoNotComeOut(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	set := mustSet(t, f)
	tests := []struct {
		name, move string
		frames     []frame
	}{
		{name: "wrong order 263P", move: "Fireball", frames: append(neutral(3), frame{dir: 2}, frame{dir: 6}, frame{dir: 3, held: []string{"p"}})},
		{name: "reversed 632P", move: "Fireball", frames: append(neutral(3), frame{dir: 6}, frame{dir: 3}, frame{dir: 2, held: []string{"p"}})},
		{name: "wrong order 326K", move: "Dragon Punch", frames: append(neutral(3), frame{dir: 3}, frame{dir: 2}, frame{dir: 6, held: []string{"k"}})},
		{name: "too slow 236P", move: "Fireball", frames: func() []frame {
			out := append(neutral(3), frame{dir: 2})
			out = append(out, hold(3, 12)...)
			return append(out, frame{dir: 6, held: []string{"p"}})
		}()},
		{name: "too slow 41236HS", move: "Super", frames: func() []frame {
			out := append(neutral(3), frame{dir: 4}, frame{dir: 1})
			out = append(out, hold(2, 22)...)
			return append(out, frame{dir: 3}, frame{dir: 6, held: []string{"heavy"}})
		}()},
		{name: "slow dash", move: "Forward Dash", frames: append(append(neutral(3), frame{dir: 6}), append(neutral(12), frame{dir: 6})...)},
		{name: "held forward", move: "Forward Dash", frames: append(neutral(3), hold(6, 8)...)},
		{name: "charge too short", move: "Sonic Boom", frames: append(append(neutral(3), hold(4, 39)...), frame{dir: 6, held: []string{"p"}})},
		{name: "charge released early", move: "Sonic Boom", frames: append(append(append(neutral(3), hold(4, 40)...), neutral(DefaultChargeGrace+1)...), frame{dir: 6, held: []string{"p"}})},
		{name: "flash kick charge too short", move: "Flash Kick", frames: append(append(neutral(3), hold(2, DefaultCharge-1)...), frame{dir: 8, held: []string{"k"}})},
		{name: "button too late", move: "Fireball", frames: append(append(neutral(3), frame{dir: 2}, frame{dir: 3}, frame{dir: 6}), append(neutral(DefaultBuffer), frame{dir: 5, held: []string{"p"}})...)},
		{name: "wrong button", move: "Fireball", frames: append(neutral(3), frame{dir: 2}, frame{dir: 3}, frame{dir: 6, held: []string{"k"}})},
		{name: "low kick standing", move: "Low Kick", frames: append(append(neutral(3), frame{dir: 2}), frame{dir: 5, held: []string{"k"}})},
		{name: "chord too far apart", move: "Throw", frames: func() []frame {
			// P is held from its press on, so only K is new on the last step, a step past the chord's window.
			out := neutral(3)
			for range DefaultPressWindow + 1 {
				out = append(out, frame{dir: 5, held: []string{"p"}})
			}
			return append(out, frame{dir: 5, held: []string{"p", "k"}})
		}()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, facing := range []fighting.Facing{fighting.FaceRight, fighting.FaceLeft} {
				if rs := run(t, set, tt.frames, facing); fired(rs, tt.move) {
					t.Errorf("facing %d: %s comes out", facing, tt.move)
				}
			}
		})
	}
}

// TestCombos chains the target combo and the cancel within their gaps, and drops them when the next move comes a step too late.
func TestCombos(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	set := mustSet(t, f)
	seq := func(gap int, a, b string) []frame {
		first := perform(f, set, moveIndex(t, set, a))
		second := perform(f, set, moveIndex(t, set, b))[3:]
		out := append(first, neutral(gap-len(second))...)
		return append(out, second...)
	}
	for _, tt := range []struct {
		combo, a, b string
		gap         int
	}{{"Target Combo", "Punch", "Slash", DefaultGap}, {"Fireball Cancel", "Low Kick", "Fireball", 16}} {
		for _, facing := range []fighting.Facing{fighting.FaceRight, fighting.FaceLeft} {
			rs := run(t, set, seq(tt.gap, tt.a, tt.b), facing)
			if last := rs[len(rs)-1]; !slices.Equal(names(last.Combos), []string{tt.combo}) {
				t.Errorf("%s facing %d: last step completes combos %v", tt.combo, facing, names(last.Combos))
			}
			if rs := run(t, set, seq(tt.gap+1, tt.a, tt.b), facing); fired(rs, tt.combo) {
				t.Errorf("%s facing %d: completes a step past its gap", tt.combo, facing)
			}
		}
	}
}
