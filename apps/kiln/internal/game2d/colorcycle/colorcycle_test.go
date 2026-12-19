package colorcycle

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"slices"
	"testing"
)

// testPalette returns n distinct opaque colours.
func testPalette(n int) []color.NRGBA {
	pal := make([]color.NRGBA, n)
	for i := range pal {
		pal[i] = color.NRGBA{R: uint8(i * 13), G: uint8(255 - i*7), B: uint8(i * 29 % 256), A: 255}
	}
	return pal
}

func mustRange(t *testing.T, s string) Range {
	t.Helper()
	r, err := ParseRange(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParseRange(t *testing.T) {
	r := mustRange(t, "16:23:2.5:pingpong")
	if r.Start != 16 || r.End != 23 || r.Rate != (Rate{5, 2}) || r.Dir != PingPong || r.String() != "16:23:2.5:pingpong" {
		t.Errorf("got %+v (%s)", r, r)
	}
	if r := mustRange(t, "3:5"); r.Rate != (Rate{DefaultRate, 1}) || r.Dir != Forward {
		t.Errorf("defaults %+v", r)
	}
	if r := mustRange(t, "3:5::rev"); r.Rate != (Rate{DefaultRate, 1}) || r.Dir != Reverse {
		t.Errorf("empty rate %+v", r)
	}
	if r := mustRange(t, "0:1:.125"); r.Rate != (Rate{1, 8}) {
		t.Errorf("rate .125 = %+v", r.Rate)
	}
	for _, bad := range []string{"3", "5:3", "0:256", "a:3", "0:3:0", "0:3:-1", "0:3:1.2345", "0:3:2000", "0:3:1:up", "0:1:2:fwd:x"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("ParseRange(%q) accepted", bad)
		}
	}
}

func TestValidate(t *testing.T) {
	pal := testPalette(8)
	ok := Cycle{Palette: pal, FPS: 10, Ranges: []Range{mustRange(t, "0:3"), mustRange(t, "4:7")}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]Cycle{
		"overlap": {Palette: pal, FPS: 10, Ranges: []Range{mustRange(t, "0:4"), mustRange(t, "4:7")}},
		"beyond":  {Palette: pal, FPS: 10, Ranges: []Range{mustRange(t, "4:8")}},
		"fps":     {Palette: pal, FPS: 0, Ranges: []Range{mustRange(t, "0:3")}},
		"none":    {Palette: pal, FPS: 10},
	} {
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestOutsideRangesUnchanged holds every index outside the ranges to its colour on every frame of the loop, blended or not.
func TestOutsideRangesUnchanged(t *testing.T) {
	pal := testPalette(16)
	for _, blend := range []bool{false, true} {
		c := Cycle{Palette: pal, FPS: 12, Blend: blend, Ranges: []Range{mustRange(t, "2:5:3:fwd"), mustRange(t, "8:12:2.5:pingpong"), mustRange(t, "14:14:7:rev")}}
		n, exact := c.LoopFrames(1000)
		if !exact {
			t.Fatalf("blend=%v: loop not found", blend)
		}
		for f := range n + 3 {
			got := c.PaletteAt(f)
			for i := range pal {
				in := (i >= 2 && i <= 5) || (i >= 8 && i <= 12)
				if !in && got[i] != pal[i] {
					t.Fatalf("blend=%v frame %d: index %d is %v, want %v", blend, f, i, got[i], pal[i])
				}
			}
		}
	}
}

// TestRangeReturnsAfterPeriod moves one step a frame and holds each direction's range to its start after exactly its period, and to some other palette before.
func TestRangeReturnsAfterPeriod(t *testing.T) {
	pal := testPalette(8)
	for _, spec := range []string{"1:5:4:fwd", "1:5:4:rev", "1:5:4:pingpong"} {
		r := mustRange(t, spec)
		c := Cycle{Palette: pal, FPS: 4, Ranges: []Range{r}}
		period := int(r.PeriodSteps())
		if want := map[Direction]int{Forward: 5, Reverse: 5, PingPong: 8}[r.Dir]; period != want {
			t.Fatalf("%s: period %d steps, want %d", spec, period, want)
		}
		for k := 1; k < period; k++ {
			if slices.Equal(c.PaletteAt(k), pal) {
				t.Errorf("%s: back at the start after %d of %d steps", spec, k, period)
			}
		}
		if !slices.Equal(c.PaletteAt(period), pal) {
			t.Errorf("%s: not back at the start after %d steps", spec, period)
		}
	}
	// One step forward moves each colour to the next index.
	c := Cycle{Palette: pal, FPS: 4, Ranges: []Range{mustRange(t, "1:5:4:fwd")}}
	got := c.PaletteAt(1)
	if got[2] != pal[1] || got[1] != pal[5] {
		t.Errorf("forward step: index 2 %v (want %v), index 1 %v (want %v)", got[2], pal[1], got[1], pal[5])
	}
	c.Ranges[0].Dir = Reverse
	if got := c.PaletteAt(1); got[1] != pal[2] || got[5] != pal[1] {
		t.Errorf("reverse step: index 1 %v (want %v), index 5 %v (want %v)", got[1], pal[2], got[5], pal[1])
	}
	// A rate of 2.5 steps per second at 10 fps takes 16 frames for 4 steps.
	c = Cycle{Palette: pal, FPS: 10, Ranges: []Range{mustRange(t, "0:3:2.5")}}
	for f := 1; f < 16; f++ {
		if f%4 == 0 && slices.Equal(c.PaletteAt(f), pal) {
			t.Errorf("2.5/s: back at the start at frame %d", f)
		}
	}
	if !slices.Equal(c.PaletteAt(16), pal) {
		t.Error("2.5/s: not back at the start at frame 16")
	}
}

// TestPingPongSymmetric holds a ping-pong range's palette at step k to its palette at period-k, stepped and blended.
func TestPingPongSymmetric(t *testing.T) {
	pal := testPalette(10)
	for _, blend := range []bool{false, true} {
		// Stepped, one step a frame; blended, four frames a step, so the blend lands between steps.
		perStep := 1
		if blend {
			perStep = 4
		}
		c := Cycle{Palette: pal, FPS: 2 * perStep, Blend: blend, Ranges: []Range{mustRange(t, "2:7:2:pingpong")}}
		n := int(c.Ranges[0].PeriodSteps()) * perStep
		for k := 0; k <= n; k++ {
			if a, b := c.PaletteAt(k), c.PaletteAt(n-k); !slices.Equal(a, b) {
				t.Fatalf("blend=%v: frame %d %v differs from frame %d %v", blend, k, a, n-k, b)
			}
		}
		if got, _ := c.LoopFrames(1000); got != n {
			t.Errorf("blend=%v: loop %d frames, want %d", blend, got, n)
		}
	}
}

func TestLoopFrames(t *testing.T) {
	pal := testPalette(32)
	for _, tc := range []struct {
		ranges []string
		fps    int
		want   int
	}{
		{[]string{"0:3:1"}, 1, 4},
		{[]string{"0:3:1", "4:9:1"}, 1, 12},
		{[]string{"0:3:1:pingpong", "4:7:1"}, 1, 12},
		// 3 steps a second at 2 fps: 4 steps every 8/3 frames, whole after 8.
		{[]string{"0:3:3"}, 2, 8},
		// 4 steps at 2.5/s is 1.6 s; 6 steps at 4/s is 1.5 s; together 24 s, 240 frames at 10 fps.
		{[]string{"0:3:2.5", "4:9:4"}, 10, 240},
		// A range of one index never changes.
		{[]string{"0:3:2", "5:5:0.001"}, 4, 8},
	} {
		c := Cycle{Palette: pal, FPS: tc.fps}
		for _, s := range tc.ranges {
			c.Ranges = append(c.Ranges, mustRange(t, s))
		}
		got, exact := c.LoopFrames(10000)
		if got != tc.want || !exact {
			t.Errorf("%v at %d fps: loop %d (exact %v), want %d", tc.ranges, tc.fps, got, exact, tc.want)
			continue
		}
		for _, blend := range []bool{false, true} {
			c.Blend = blend
			for f := range 3 {
				if !slices.Equal(c.PaletteAt(f), c.PaletteAt(f+got)) {
					t.Errorf("%v blend=%v: frame %d differs from frame %d", tc.ranges, blend, f, f+got)
				}
			}
		}
		if capped, exact := c.LoopFrames(got - 1); capped != got-1 || exact {
			t.Errorf("%v: capped at %d gives %d, %v", tc.ranges, got-1, capped, exact)
		}
	}
}

// TestBlendBetweenNeighbours holds every blended colour between two neighbouring colours of its range, channel by channel, and checks that blending makes colours of its own.
func TestBlendBetweenNeighbours(t *testing.T) {
	pal := testPalette(12)
	r := mustRange(t, "3:9:3:fwd")
	for _, dir := range []Direction{Forward, Reverse, PingPong} {
		r.Dir = dir
		c := Cycle{Palette: pal, FPS: 20, Blend: true, Ranges: []Range{r}}
		n, _ := c.LoopFrames(1000)
		mixed := false
		for f := range n {
			got := c.PaletteAt(f)
			for i := r.Start; i <= r.End; i++ {
				col := got[i]
				if !slices.Contains(pal, col) {
					mixed = true
				}
				between := false
				for a := range r.Len() {
					c0, c1 := pal[r.Start+a], pal[r.Start+(a+1)%r.Len()]
					if within(col.R, c0.R, c1.R) && within(col.G, c0.G, c1.G) && within(col.B, c0.B, c1.B) && within(col.A, c0.A, c1.A) {
						between = true
						break
					}
				}
				if !between {
					t.Fatalf("%s frame %d index %d: %v lies between no two neighbouring colours", dir, f, i, col)
				}
			}
		}
		if !mixed {
			t.Errorf("%s: blending made no new colour", dir)
		}
	}
}

func within(v, a, b uint8) bool { return min(a, b) <= v && v <= max(a, b) }

func testImage() *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, 6, 3), nil)
	for i := range img.Pix {
		img.Pix[i] = uint8(i % 8)
	}
	return img
}

// TestGIFRoundTrip decodes the GIF back and holds every frame to the image's indices and the frame's palette.
func TestGIFRoundTrip(t *testing.T) {
	pal := testPalette(8)
	pal[7] = color.NRGBA{}
	img := testImage()
	c := Cycle{Palette: pal, FPS: 12, Ranges: []Range{mustRange(t, "0:3:6"), mustRange(t, "4:6:12:pingpong")}}
	n, _ := c.LoopFrames(100)
	var buf bytes.Buffer
	if err := EncodeGIF(&buf, img, c, n); err != nil {
		t.Fatal(err)
	}
	var again bytes.Buffer
	if err := EncodeGIF(&again, img, c, n); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), again.Bytes()) {
		t.Error("two encodings differ")
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != n || g.LoopCount != 0 {
		t.Fatalf("%d frames, loop count %d; want %d, 0", len(g.Image), g.LoopCount, n)
	}
	for f, frame := range g.Image {
		if !slices.Equal(frame.Pix, img.Pix) {
			t.Errorf("frame %d indices %v, want %v", f, frame.Pix, img.Pix)
		}
		want := GIFPalette(c.PaletteAt(f))
		for i, w := range want {
			gr, gg, gb, ga := frame.Palette[i].RGBA()
			wr, wg, wb, wa := w.RGBA()
			if [4]uint32{gr, gg, gb, ga} != [4]uint32{wr, wg, wb, wa} {
				t.Errorf("frame %d colour %d is %v, want %v", f, i, frame.Palette[i], w)
			}
		}
		if g.Delay[f] != 8 {
			t.Errorf("frame %d delay %d, want 8", f, g.Delay[f])
		}
	}
}

func TestRender(t *testing.T) {
	pal := testPalette(8)
	img := testImage()
	c := Cycle{Palette: pal, FPS: 1, Ranges: []Range{mustRange(t, "0:3:1")}}
	frames := c.Frames(img, 2)
	for i, p := range img.Pix {
		x, y := i%6, i/6
		if got, want := frames[0].NRGBAAt(x, y), pal[p]; got != want {
			t.Fatalf("frame 0 at %d,%d: %v, want %v", x, y, got, want)
		}
		if got, want := frames[1].NRGBAAt(x, y), c.PaletteAt(1)[p]; got != want {
			t.Fatalf("frame 1 at %d,%d: %v, want %v", x, y, got, want)
		}
	}
}
