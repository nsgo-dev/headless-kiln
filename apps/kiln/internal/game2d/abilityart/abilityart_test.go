package abilityart

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo-game/pkg/stats"
	"github.com/nsgo-dev/nsgo/core"
)

const demo = `abilities:
  - id: fireball
    name: Fireball
    element: fire
    glyph: flame
    action: cast
    costs: [{resource: mana, amount: 20}]
    cooldown: 6s
    castTime: 500ms
    tags: [ability.spell]
    blockedBy: {any: [status.debuff.stun]}
    effects: [{effect: burn, to: target}]
  - id: frost-nova
    element: frost
    glyph: frost
    costs: [{resource: mana, amount: 30}]
    cooldown: 12s
    effects: [{effect: chill, to: target}]
  - id: strike
    glyph: sword
    action: attack
  - id: dash
    element: lightning
    glyph: haste
    charges: 2
    recharge: 4s
    params: {distance: 6}
statuses:
  - id: burn
    kind: debuff
    element: fire
    glyph: flame
    duration: 6s
    maxStacks: 5
    stacks: 3
    remaining: 0.4
  - id: chill
    kind: debuff
    element: frost
    glyph: slow
    duration: 4s
    remaining: 0.75
  - id: regen
    kind: buff
    element: nature
    glyph: heal
    duration: 10s
    maxStacks: 12
    stacks: 12
  - id: ward
    kind: buff
    element: holy
    glyph: shield
`

func parse(t *testing.T, src string) *Spec {
	t.Helper()
	s, err := ParseSpec([]byte(src))
	if err != nil {
		t.Fatalf("ParseSpec: %v", err)
	}
	return s
}

func build(t *testing.T, s *Spec, size int, frame string) *Set {
	t.Helper()
	set, err := Build(s, Options{Size: size, Frame: frame, Cooldown: 0.6, StepRate: 60})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return set
}

func frame(t *testing.T, s *Set, name string) *image.RGBA {
	t.Helper()
	img, ok := s.Image(name)
	if !ok {
		t.Fatalf("no frame %q", name)
	}
	return img
}

// TestDocumentsParse writes the ability set and the stats effects with NSGo Game's encoders, parses them back with its parsers, and resolves every ability's and status's icon in the atlas sprite.LoadAtlas reads.
func TestDocumentsParse(t *testing.T) {
	set := build(t, parse(t, demo), 32, FrameSquare)
	want := set.AbilitySet()
	data, err := ability.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ability.Parse(data)
	if err != nil {
		t.Fatalf("ability.Parse: %v\n%s", err, data)
	}
	if again, err := ability.Encode(got); err != nil || !bytes.Equal(again, data) {
		t.Errorf("ability set round trip: %v\n%s\n%s", err, data, again)
	}
	fb := got.Abilities[0]
	if fb.ID != "fireball" || fb.Name != "Fireball" || fb.Cooldown.Seconds() != 6 || len(fb.Costs) != 1 || fb.BlockedBy == nil || !reflect.DeepEqual(fb.Tags, []string{"ability.spell", "element.fire"}) {
		t.Errorf("fireball %+v", fb)
	}
	if v, ok := got.Abilities[3].Param("distance"); !ok || v != 6 {
		t.Errorf("dash params %v", got.Abilities[3].Params)
	}

	sf, ok := set.StatsFile()
	if !ok {
		t.Fatal("no stats file")
	}
	sdata, err := stats.Encode(sf)
	if err != nil {
		t.Fatal(err)
	}
	file, err := stats.Parse(sdata)
	if err != nil {
		t.Fatalf("stats.Parse: %v\n%s", err, sdata)
	}
	burn, ok := file.Effect("burn")
	if !ok || burn.Kind != stats.EffectTimed || burn.Steps != 360 || burn.Stacking == nil || burn.Stacking.Limit != 5 || !reflect.DeepEqual(burn.GrantTags, []string{"status.debuff.burn"}) {
		t.Errorf("burn %+v", burn)
	}
	if ward, _ := file.Effect("ward"); ward.Kind != stats.EffectInfinite || ward.Steps != 0 || ward.Stacking != nil {
		t.Errorf("ward %+v", ward)
	}
	if _, err := file.NewSheet(); err != nil {
		t.Errorf("NewSheet: %v", err)
	}
	for _, d := range got.Abilities {
		for _, e := range d.Effects {
			if _, ok := file.Effect(e.Effect); !ok {
				t.Errorf("%s applies %q, which the stats file lacks", d.ID, e.Effect)
			}
		}
	}

	_, meta, err := set.Sheet("a.png", 0)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:a.png"}, meta)
	if err != nil {
		t.Fatalf("LoadAtlas: %v", err)
	}
	for _, d := range got.Abilities {
		if _, ok := atlas.Frames[d.ID]; !ok {
			t.Errorf("ability %q has no atlas frame", d.ID)
		}
	}
	for _, e := range file.Effects {
		if _, ok := atlas.Frames[e.Name]; !ok {
			t.Errorf("status %q has no atlas frame", e.Name)
		}
	}
	for _, name := range []string{"fireball.cooldown", "fireball.disabled", "fireball.noresource", "strike.disabled", "dash.cooldown"} {
		if _, ok := atlas.Frames[name]; !ok {
			t.Errorf("no frame %q", name)
		}
	}
	for _, name := range []string{"strike.cooldown", "strike.noresource", "dash.noresource"} {
		if _, ok := atlas.Frames[name]; ok {
			t.Errorf("frame %q drawn for an ability without it", name)
		}
	}
	if len(atlas.Frames) != len(set.Frames) || len(set.Frames) != 4+4+2+3+4 {
		t.Errorf("%d atlas frames, %d drawn", len(atlas.Frames), len(set.Frames))
	}
}

func TestAtlasRegions(t *testing.T) {
	set := build(t, parse(t, demo), 48, FrameHex)
	for _, cols := range []int{0, 1, 3, 100} {
		sheet, _, err := set.Sheet("a.png", cols)
		if err != nil {
			t.Fatal(err)
		}
		cells, _, _ := set.Layout(cols)
		var rects []image.Rectangle
		for i, c := range cells {
			r := image.Rect(c.Col*50, c.Row*50, c.Col*50+48, c.Row*50+48)
			if !r.In(sheet.Rect) {
				t.Errorf("columns %d: frame %d at %v outside the %v sheet", cols, i, r, sheet.Rect)
			}
			for j, o := range rects {
				if r.Overlaps(o) {
					t.Errorf("columns %d: frames %d and %d overlap", cols, i, j)
				}
			}
			rects = append(rects, r)
			if !bytes.Equal(sheet.Pix[sheet.PixOffset(r.Min.X+24, r.Min.Y+24):][:4], toNRGBA(set.Frames[i].Image).Pix[toNRGBA(set.Frames[i].Image).PixOffset(24, 24):][:4]) {
				t.Errorf("columns %d: frame %d not where the layout puts it", cols, i)
			}
		}
	}
	if _, w, h := set.Layout(0); w != 4 || h != 4+1 {
		t.Errorf("default layout %dx%d cells, want 4x5", w, h)
	}
}

func toNRGBA(img *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(img.Rect)
	draw.Draw(out, img.Rect, img, image.Point{}, draw.Src)
	return out
}

func luma(img *image.RGBA, x, y int) float64 {
	p := img.Pix[img.PixOffset(x, y):]
	return 0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])
}

// TestCooldownSweep holds the darkened part of the cooldown frame, sampled around a circle, to the fraction of a turn the cooldown has left, ending at twelve o'clock.
func TestCooldownSweep(t *testing.T) {
	spec := parse(t, demo)
	for _, fr := range Frames {
		for _, left := range []float64{0.1, 0.25, 0.6, 0.9} {
			set, err := Build(spec, Options{Size: 64, Frame: fr, Cooldown: left, StepRate: 60})
			if err != nil {
				t.Fatal(err)
			}
			ready, cd := frame(t, set, "fireball"), frame(t, set, "fireball.cooldown")
			const n = 720
			dark, total := 0, 0
			for i := range n {
				a := (float64(i) + 0.5) / n * 2 * math.Pi
				x, y := int(32+20*math.Sin(a)), int(32-20*math.Cos(a))
				r, c := luma(ready, x, y), luma(cd, x, y)
				if r < 30 {
					// Too dark to tell darkened from not.
					continue
				}
				total++
				switch {
				case c < r*(1-CooldownDarken)+2:
					dark++
				case c < r-1:
					// Only the samples on the sweep's two edges may be partly dark.
					if d := min(math.Abs(a-(1-left)*2*math.Pi), a, 2*math.Pi-a); d > 0.06 {
						t.Errorf("%s %v: angle %.3f partly dark", fr, left, a)
					}
				}
			}
			if got := float64(dark) / float64(total); math.Abs(got-left) > 0.03 {
				t.Errorf("%s: %.3f of the circle dark, want %.2f", fr, got, left)
			}
		}
	}
}

func saturation(img *image.RGBA) (maxSpread int, mean float64) {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] < 128 {
			continue
		}
		p := img.Pix[i : i+3]
		s := int(max(p[0], p[1], p[2])) - int(min(p[0], p[1], p[2]))
		maxSpread = max(maxSpread, s)
		mean += float64(s)
		n++
	}
	return maxSpread, mean / float64(n)
}

func TestDisabledIsGray(t *testing.T) {
	set := build(t, parse(t, demo), 64, FrameRound)
	for _, a := range set.Spec.Abilities {
		ready, off := frame(t, set, a.ID), frame(t, set, FrameName(a.ID, StateDisabled))
		if s, _ := saturation(off); s != 0 {
			t.Errorf("%s disabled keeps colour, a spread of %d", a.ID, s)
		}
		if _, m := saturation(ready); m < 20 && a.Element != ElementPhysical {
			t.Errorf("%s ready has no colour, mean spread %.1f", a.ID, m)
		}
	}
}

func meanRGB(img *image.RGBA) (r, g, b float64) {
	n := 0.0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] == 255 {
			r, g, b, n = r+float64(img.Pix[i]), g+float64(img.Pix[i+1]), b+float64(img.Pix[i+2]), n+1
		}
	}
	return r / n, g / n, b / n
}

func TestNoResourceIsBlue(t *testing.T) {
	set := build(t, parse(t, demo), 64, FrameSquare)
	for _, id := range []string{"fireball", "frost-nova"} {
		r0, g0, b0 := meanRGB(frame(t, set, id))
		r1, g1, b1 := meanRGB(frame(t, set, id+".noresource"))
		if !(b1 > 1.5*r1 && b1 > 1.2*g1 && r1+g1+b1 < r0+g0+b0) {
			t.Errorf("%s: ready mean %.0f,%.0f,%.0f, noresource %.0f,%.0f,%.0f, want a blue tint", id, r0, g0, b0, r1, g1, b1)
		}
	}
}

// TestStatusRing holds a status's border to its kind's colour, bright over the fraction of a turn left and dim after, and its badge to stacks above 1.
func TestStatusRing(t *testing.T) {
	spec := parse(t, demo)
	for _, fr := range Frames {
		set := build(t, spec, 64, fr)
		p := newPainter(64, fr)
		for _, st := range spec.Statuses {
			img := frame(t, set, st.ID)
			el, _ := elementOf(st.Element)
			ready := p.ready(p.item(st.Glyph, el), el)
			col := BuffColor
			if st.Kind == KindDebuff {
				col = DebuffColor
			}
			lit, total, want := 0, 0, 0
			for i := range 360 {
				a := (float64(i) + 0.5) / 360 * 2 * math.Pi
				x, y, ok := bandPixel(p, a)
				if !ok {
					continue
				}
				cx, cy, r := p.badgeCenter()
				if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) < r+2 {
					continue
				}
				total++
				if a < *st.Remaining*2*math.Pi {
					want++
				}
				px := img.Pix[img.PixOffset(x, y):]
				if math.Abs(float64(px[0])-float64(col.R)) < 3 && math.Abs(float64(px[1])-float64(col.G)) < 3 && math.Abs(float64(px[2])-float64(col.B)) < 3 {
					lit++
				} else if math.Abs(float64(px[0])-float64(col.R)*statusDim) > 3 || math.Abs(float64(px[1])-float64(col.G)*statusDim) > 3 {
					if d := math.Abs(a - *st.Remaining*2*math.Pi); d > 0.05 && 2*math.Pi-a > 0.05 {
						t.Errorf("%s %s: border at angle %.2f is %v, neither lit nor dim %v", fr, st.ID, a, px[:3], col)
					}
				}
			}
			if got, w := float64(lit)/float64(total), float64(want)/float64(total); math.Abs(got-w) > 0.03 {
				t.Errorf("%s %s: %.2f of the border lit, want %.2f", fr, st.ID, got, w)
			}
			cx, cy, _ := p.badgeCenter()
			o := img.PixOffset(int(cx)-int(0.15*float64(p.size.W)), int(cy))
			badge := !bytes.Equal(img.Pix[o:o+4], ready.Pix[o:o+4])
			if badge != (st.Stacks > 1) {
				t.Errorf("%s %s: stacks %d, badge %v", fr, st.ID, st.Stacks, badge)
			}
		}
	}
}

// bandPixel is the pixel of a status ring's band at angle a clockwise from twelve o'clock: the first pixel inward from the frame's edge whose whole area is inside the band.
func bandPixel(p painter, a float64) (int, int, bool) {
	cx, cy := float64(p.size.W)/2, float64(p.size.H)/2
	bw := p.ringWidth()
	for r := cx; r > 0; r -= 0.25 {
		x, y := int(cx+r*math.Sin(a)), int(cy-r*math.Cos(a))
		d := mediaachieve.FrameDistance(p.size, p.frame, float64(x)+0.5, float64(y)+0.5)
		if d < -0.75 && d > -bw+0.75 {
			return x, y, true
		}
	}
	return 0, 0, false
}

func TestElementsDistinct(t *testing.T) {
	for i, a := range Elements {
		for _, b := range Elements[i+1:] {
			d := math.Sqrt(sq(float64(a.BG.R)-float64(b.BG.R)) + sq(float64(a.BG.G)-float64(b.BG.G)) + sq(float64(a.BG.B)-float64(b.BG.B)))
			if d < 60 {
				t.Errorf("%s and %s backdrops %.0f apart", a.ID, b.ID, d)
			}
		}
	}
	var b strings.Builder
	b.WriteString("abilities:\n")
	for _, e := range Elements {
		b.WriteString("  - {id: " + e.ID + ", element: " + e.ID + ", glyph: bolt}\n")
	}
	set := build(t, parse(t, b.String()), 32, FrameSquare)
	seen := map[[3]uint8]string{}
	for _, e := range Elements {
		img := frame(t, set, e.ID)
		var c [3]uint8
		copy(c[:], img.Pix[img.PixOffset(3, 3):][:3])
		if prev, dup := seen[c]; dup {
			t.Errorf("%s and %s draw the same backdrop %v", e.ID, prev, c)
		}
		seen[c] = e.ID
	}
}

func sq(v float64) float64 { return v * v }

func TestFrameShapes(t *testing.T) {
	spec := parse(t, "abilities:\n  - {id: a, glyph: shield}\n")
	alpha := func(img *image.RGBA, x, y int) uint8 { return img.Pix[img.PixOffset(x, y)+3] }
	for _, fr := range Frames {
		img := frame(t, build(t, spec, 64, fr), "a")
		// Each frame's alpha at the corner, near the corner, the middle of the left edge, near the top vertex and the centre.
		want := map[string][5]uint8{FrameRound: {0, 0, 255, 255, 255}, FrameSquare: {0, 255, 255, 255, 255}, FrameHex: {0, 0, 0, 255, 255}}[fr]
		got := [5]uint8{alpha(img, 0, 0), alpha(img, 6, 6), alpha(img, 1, 32), alpha(img, 32, 3), alpha(img, 32, 32)}
		if got != want {
			t.Errorf("%s: alpha %v, want %v", fr, got, want)
		}
	}
}

func TestGlyphsDistinct(t *testing.T) {
	var b strings.Builder
	b.WriteString("abilities:\n")
	for _, g := range Glyphs {
		b.WriteString("  - {id: g-" + g + ", glyph: " + g + "}\n")
	}
	set := build(t, parse(t, b.String()), 32, FrameSquare)
	for i, g := range Glyphs {
		item := drawGlyph(g, Elements[0], 64)
		cover := 0
		for k := 3; k < len(item.Pix); k += 4 {
			if item.Pix[k] > 128 {
				cover++
			}
		}
		if f := float64(cover) / (64 * 64); f < 0.12 || f > 0.75 {
			t.Errorf("%s covers %.2f of its square", g, f)
		}
		for _, h := range Glyphs[i+1:] {
			if bytes.Equal(frame(t, set, "g-"+g).Pix, frame(t, set, "g-"+h).Pix) {
				t.Errorf("%s and %s draw alike", g, h)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	encode := func() []byte {
		sheet, meta, err := build(t, parse(t, demo), 48, FrameRound).Sheet("a.png", 0)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, sheet); err != nil {
			t.Fatal(err)
		}
		return append(buf.Bytes(), meta...)
	}
	if !bytes.Equal(encode(), encode()) {
		t.Error("two builds of one spec differ")
	}
}

func TestParseSpecRefuses(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"", "empty spec"},
		{"abilities: []\n", "no abilities or statuses"},
		{"abilities:\n  - {id: a, glyph: sword, colour: red}\n", "field colour not found"},
		{"abilities:\n  - {id: a, glyph: axe}\n", "glyph must be one of"},
		{"abilities:\n  - {id: a, glyph: sword, element: water}\n", "element must be one of"},
		{"abilities:\n  - {id: a.b, glyph: sword}\n", `has '.'`},
		{"abilities:\n  - {id: 1a, glyph: sword}\n", "must start with a letter"},
		{"abilities:\n  - {id: a, glyph: sword}\nstatuses:\n  - {id: a, kind: buff, glyph: heal}\n", "also abilities[0]"},
		{"abilities:\n  - {id: a, glyph: sword, charges: 3}\n", "charges need a recharge"},
		{"abilities:\n  - {id: a, glyph: sword, conditions: [x]}\n", "version 2 does not support conditions"},
		{"statuses:\n  - {id: s, kind: aura, glyph: heal}\n", "kind must be buff or debuff"},
		{"statuses:\n  - {id: s, kind: buff, glyph: heal, maxStacks: 2, stacks: 3}\n", "stacks must be 1 to maxStacks 2"},
		{"statuses:\n  - {id: s, kind: buff, glyph: heal, duration: 2s, remaining: 1.5}\n", "remaining must be 0 to 1"},
		{"statuses:\n  - {id: s, kind: buff, glyph: heal, remaining: 0.5}\n", "remaining needs a duration"},
		{"statuses:\n  - {id: s, kind: buff, glyph: heal}\n---\nabilities: []\n", "one YAML document"},
	} {
		_, err := ParseSpec([]byte(tc.src))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err %v, want %q", tc.src, err, tc.want)
		}
	}
	spec := parse(t, demo)
	for _, o := range []Options{{Size: 40, Frame: FrameSquare, Cooldown: 0.5, StepRate: 60}, {Size: 32, Frame: "star", Cooldown: 0.5, StepRate: 60}, {Size: 32, Frame: FrameHex, Cooldown: 1, StepRate: 60}, {Size: 32, Frame: FrameHex, Cooldown: 0.5}} {
		if _, err := Build(spec, o); err == nil {
			t.Errorf("Build %+v: no error", o)
		}
	}
}

// TestGolden holds a fireball cooling down and a stacked burn, at 32 pixels in square and hex frames.
func TestGolden(t *testing.T) {
	spec := parse(t, demo)
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	draw.Draw(img, image.Rect(0, 0, 32, 32), frame(t, build(t, spec, 32, FrameSquare), "fireball.cooldown"), image.Point{}, draw.Over)
	draw.Draw(img, image.Rect(32, 0, 64, 32), frame(t, build(t, spec, 32, FrameHex), "burn"), image.Point{}, draw.Over)
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "states.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
