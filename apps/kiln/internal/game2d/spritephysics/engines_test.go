package spritephysics

import (
	"bytes"
	"encoding/json"
	"flag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the engine goldens in testdata")

// engineSheet traces two frames at tolerance 0, so their outlines are the exact marching-squares octagons: a is a 4x4 square in an untrimmed 8x8 frame with the default centre pivot, and b a ring trimmed out of a 12x10 sprite with its pivot at the bottom centre.
func engineSheet(t *testing.T) *Sheet {
	t.Helper()
	img := paint(16, 8, func(x, y int) bool {
		if x < 8 {
			return x >= 4 && y >= 2 && y < 6
		}
		return x >= 9 && x < 15 && y >= 1 && y < 7 && !(x >= 11 && x < 13 && y >= 3 && y < 5)
	})
	atlas := `{"frames":{
		"a":{"frame":{"x":0,"y":0,"w":8,"h":8},"rotated":false,"trimmed":false,"spriteSourceSize":{"x":0,"y":0,"w":8,"h":8},"sourceSize":{"w":8,"h":8}},
		"b":{"frame":{"x":8,"y":0,"w":8,"h":8},"rotated":false,"trimmed":true,"spriteSourceSize":{"x":3,"y":1,"w":8,"h":8},"sourceSize":{"w":12,"h":10},"pivot":{"x":0.5,"y":1}}}}`
	af, err := mediasprite.SpriteAtlasFrames([]byte(atlas), 16, 8)
	if err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	// The 2x2 hole's outline encloses 3.5 square pixels, below the default -min-area.
	opts.Tolerance, opts.MinArea = 0, 1
	s, err := Trace(img, "sheet.png", AtlasFrames(af, "sheet", nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the golden:\n%s", name, got)
	}
}

func TestEngineGoldens(t *testing.T) {
	s := engineSheet(t)
	if s.Frames[1].Stats.Holes != 1 {
		t.Fatalf("frame b should be a ring: %+v", s.Frames[1].Stats)
	}
	eo := EngineOptions{Body: BodyDynamic, PPU: 100}
	godot := EncodeGodot(s, "sheet", eo)
	unity, err := EncodeUnity(s, eo)
	if err != nil {
		t.Fatal(err)
	}
	phaser, err := EncodePhaser(s, eo)
	if err != nil {
		t.Fatal(err)
	}
	box2d, err := EncodeBox2D(s, eo)
	if err != nil {
		t.Fatal(err)
	}
	eo.Convex, eo.Body = true, BodyStatic
	godotConvex := EncodeGodot(s, "sheet", eo)
	unityConvex, err := EncodeUnity(s, eo)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "sheet.tscn", godot)
	golden(t, "sheet-convex.tscn", godotConvex)
	golden(t, "sheet.unity.json", unity)
	golden(t, "sheet-convex.unity.json", unityConvex)
	golden(t, "sheet.phaser.json", phaser)
	golden(t, "sheet.rube.json", box2d)

	// Frame a's top-left corner cut lies at (4.5, 2) in its 8x8 sprite: from the centre pivot (4, 4) that is (0.5, -2) in Godot (y down), (0.005, 0.02) metres in Box2D (y up), (4.5, 6) in Unity's rect space (y up from the bottom left) and (4.5, 2) in Phaser (y down from the top left).
	for name, want := range map[string]string{
		"godot":  "polygon = PackedVector2Array(0.5, -2, 3.5, -2,",
		"phaser": `"x": 4.5,`,
		"unity":  `"points": [`,
	} {
		doc := map[string][]byte{"godot": godot, "phaser": phaser, "unity": unity}[name]
		if !strings.Contains(string(doc), want) {
			t.Fatalf("%s lacks %q:\n%s", name, want, doc)
		}
	}
	var u struct {
		Frames []struct {
			Name  string
			Paths []struct{ Points []float64 }
		}
	}
	if err := json.Unmarshal(unity, &u); err != nil {
		t.Fatal(err)
	}
	if len(u.Frames) != 2 || len(u.Frames[1].Paths) != 2 || u.Frames[0].Paths[0].Points[0] != 4.5 || u.Frames[0].Paths[0].Points[1] != 6 {
		t.Fatalf("unity %+v", u)
	}
	// Frame b sits at (3, 1) in its sprite; its ring's outline starts at the trimmed frame's (1.5, 1), so (4.5, 2) in the sprite, which is (-1.5, 8) from the pivot (6, 10), and (1.5, 7) in Unity's 8x8 rect.
	if p := u.Frames[1].Paths[0].Points; p[0] != 1.5 || p[1] != 7 {
		t.Fatalf("unity frame b starts at %v", p[:2])
	}
	var r struct {
		Body []struct {
			Name    string
			Type    int
			Fixture []struct {
				Polygon struct {
					Vertices struct{ X, Y []float64 }
				}
			}
		}
	}
	if err := json.Unmarshal(box2d, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Body) != 2 || r.Body[0].Type != 2 || len(r.Body[1].Fixture) < 4 {
		t.Fatalf("box2d bodies %+v", r.Body)
	}
	for _, b := range r.Body {
		for _, f := range b.Fixture {
			v := f.Polygon.Vertices
			if len(v.X) < 3 || len(v.X) > 8 {
				t.Fatalf("box2d polygon of %d vertices", len(v.X))
			}
			area := 0.0
			for i := range v.X {
				j := (i + 1) % len(v.X)
				area += v.X[i]*v.Y[j] - v.X[j]*v.Y[i]
			}
			if area <= 0 {
				t.Fatalf("box2d polygon is not counter-clockwise: %+v", v)
			}
		}
	}
	a := r.Body[0].Fixture[0].Polygon.Vertices
	found := false
	for i := range a.X {
		found = found || a.X[i] == 0.005 && a.Y[i] == 0.02
	}
	if !found {
		t.Fatalf("box2d frame a lacks (0.005, 0.02): %+v", a)
	}
	if !strings.Contains(string(godotConvex), `type="StaticBody2D"`) || strings.Count(string(godot), "disabled = true") == 0 {
		t.Fatal("godot body type or disabled frames")
	}
}

func TestOverlayDraws(t *testing.T) {
	s := engineSheet(t)
	img := paint(16, 8, func(x, y int) bool { return false })
	out := Overlay(img, s)
	if k := OverlayScale(16, 8); out.Rect.Dx() != 16*k || k != 8 {
		t.Fatalf("overlay %v at scale %d", out.Rect, k)
	}
	// Frame a's pivot cross is magenta at (4, 4) x 8.
	if c := out.NRGBAAt(32, 32); c.R != 230 || c.B != 200 {
		t.Fatalf("pivot pixel %v", c)
	}
}
