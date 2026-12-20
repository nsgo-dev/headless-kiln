package framedata

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	nsfd "github.com/nsgo-dev/nsgo-game/pkg/framedata"
)

// nsgoReport is a ten-frame jab whose fist is out on frames 3 and 4 and again on 7, from 0, and whose body is a hurtbox from frame 2, after two invulnerable frames, standing 0.5 m along +Z from the world origin.
func nsgoReport() *Report {
	fist := func(k int, lo, hi [3]float64) Box {
		return Box{Frame: k, Volume: "fist", Shape: ShapeSphere, Min: lo, Max: hi}
	}
	m := Move{
		Clip: "jab", Frames: 10, Startup: 3, Active: 3, Recovery: 2,
		ActiveWindows: []Window{{3, 4}, {7, 7}}, Invulnerable: []Window{{0, 1}}, Volumes: []string{"fist"},
		Boxes: []Box{
			fist(3, [3]float64{-0.05, 1, 0.8}, [3]float64{0.05, 1.2, 1}),
			fist(4, [3]float64{-0.05, 1, 0.8}, [3]float64{0.05, 1.2, 1}),
			fist(7, [3]float64{-0.05, 0.9, 0.9}, [3]float64{0.05, 1.1, 1.1}),
		},
		origin: [3]float64{0, 0, 0.5},
	}
	for k := 2; k < 10; k++ {
		m.hurt = append(m.hurt, Box{Frame: k, Volume: "body", Shape: ShapeBox, Min: [3]float64{-0.2, 0, 0.3}, Max: [3]float64{0.2, 1.6, 0.7}})
	}
	return &Report{FPS: 60, Moves: []Move{m}}
}

func TestNSGoDocument(t *testing.T) {
	o := NSGoOptions{Damage: 30, Hitstun: 14, Blockstun: 9, KnockbackX: 2.5, Animations: map[string]string{"jab": "jab_front"}}
	data, err := NSGo(nsgoReport(), o)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := nsfd.Parse(data)
	if err != nil {
		t.Fatalf("NSGo's Parse refuses the document: %v\n%s", err, data)
	}
	hit := func(start, end int, x, y float32, group int) nsfd.Box {
		return nsfd.Box{Kind: nsfd.KindHit, Start: start, End: end, X: x, Y: y, Width: 20, Height: 20, Group: group, Damage: 30, Hitstun: 14, Blockstun: 9, KnockbackX: 2.5}
	}
	want := &nsfd.Doc{Version: 1, Moves: []nsfd.Move{{
		Name: "jab", Animation: "jab_front", Length: 10,
		Boxes: []nsfd.Box{
			// The body never changes, so its eight frames after the invulnerable two are one box.
			{Kind: nsfd.KindHurt, Start: 3, End: 10, X: -20, Y: -160, Width: 40, Height: 160},
			hit(4, 5, 30, -120, 0),
			hit(8, 8, 40, -110, 1),
		},
	}}}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("document\n%s\nwant %+v", data, want)
	}
	fd, ok := doc.Moves[0].FrameData()
	if !ok || fd.Startup != 4 || fd.Active != 5 || fd.Recovery != 2 {
		t.Fatalf("NSGo frame data %+v", fd)
	}
	again, err := nsfd.Encode(doc)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("Encode after Parse changed the document: %v\n%s\n%s", err, again, data)
	}
	if b, _ := NSGo(nsgoReport(), o); !bytes.Equal(b, data) {
		t.Fatal("a second run wrote other bytes")
	}

	// Facing -Z mirrors the boxes about the origin.
	mirrored, err := nsgoDoc(nsgoReport(), NSGoOptions{Facing: "-z", Scale: 200})
	if err != nil {
		t.Fatal(err)
	}
	if b := mirrored.Moves[0].Boxes[1]; b.X != -100 || b.Width != 40 || b.Y != -240 || b.Height != 40 || b.Damage != 0 {
		t.Fatalf("-z hitbox at scale 200: %+v", b)
	}
	if _, err := NSGo(nsgoReport(), NSGoOptions{Facing: "up"}); err == nil || !strings.Contains(err.Error(), "+z") {
		t.Fatalf("unknown facing: %v", err)
	}
}

func TestNSGoWorld(t *testing.T) {
	doc, err := nsgoDoc(nsgoReport(), NSGoOptions{Hitstun: 1})
	if err != nil {
		t.Fatal(err)
	}
	victim := &nsfd.Doc{Version: 1, Moves: []nsfd.Move{{Name: "stand", Length: 1, Loop: true, Boxes: []nsfd.Box{{Kind: nsfd.KindHurt, Start: 1, End: 1, X: -12, Y: -200, Width: 24, Height: 200}}}}}
	a := &nsfd.Fighter{Moves: doc}
	v := &nsfd.Fighter{Moves: victim, Neutral: "stand", X: 40, FacingLeft: true}
	w := &nsfd.World{Fighters: []*nsfd.Fighter{a, v}}
	if err := a.Force("jab"); err != nil {
		t.Fatal(err)
	}
	var hitFrames, hurtFrames []int
	for range 10 {
		for _, h := range w.Step() {
			if h.Attacker == a {
				hitFrames = append(hitFrames, h.Frame)
			}
		}
		for _, b := range a.Boxes(nil) {
			if b.Kind == nsfd.KindHurt {
				hurtFrames = append(hurtFrames, a.Frame())
			}
		}
	}
	// Each active window is its own hit group, so the jab lands on the first frame of each.
	if !reflect.DeepEqual(hitFrames, []int{4, 8}) {
		t.Fatalf("hits on frames %v, want 4 and 8", hitFrames)
	}
	if len(hurtFrames) != 8 || hurtFrames[0] != 3 || hurtFrames[7] != 10 {
		t.Fatalf("hurtbox on frames %v, want 3 to 10", hurtFrames)
	}
}

func TestSpriteAnimations(t *testing.T) {
	rep := nsgoReport()
	a := &spritesheet.Atlas{Clips: []spritesheet.ClipInfo{{Name: "jab", Frames: 2}}, Frames: []spritesheet.Frame{
		{Name: "jab_W_0001", Clip: "jab", Direction: "W", DirIndex: 1, Frame: 1},
		{Name: "jab_S_0001", Clip: "jab", Direction: "S", DirIndex: 0, Frame: 1},
	}}
	if got := SpriteAnimations(a, rep); got["jab"] != "jab_S" {
		t.Fatalf("animations %v", got)
	}
	// One clip names the one move whatever its name.
	a.Clips[0].Name = "punch"
	for i := range a.Frames {
		a.Frames[i].Clip = "punch"
	}
	if got := SpriteAnimations(a, rep); got["jab"] != "jab_S" {
		t.Fatalf("animations of a one-clip atlas %v", got)
	}
}
