package mediastoryboard

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
)

// timing is the frame timing of a cutscene of length at fps, as animimport.Clip times it.
func timing(length time.Duration, fps int) Timing {
	return Timing{
		Frames: int(math.Round(length.Seconds() * float64(fps))),
		FPS:    fps,
		Length: length,
		Time: func(n int) time.Duration {
			return time.Duration(math.Round(float64(n-1) * float64(time.Second) / float64(fps)))
		},
	}
}

func clip(start, dur time.Duration, action cutscene.Action) cutscene.Clip {
	return cutscene.Clip{Start: cutscene.Duration(start), Duration: cutscene.Duration(dur), Action: action}
}

type span struct {
	start, end, frame int
	camera, track     string
}

func spans(shots []Shot) []span {
	out := make([]span, len(shots))
	for i, s := range shots {
		out[i] = span{s.Start, s.End, s.Frame, s.Camera, s.Track}
	}
	return out
}

func TestCuts(t *testing.T) {
	ms := time.Millisecond
	labelled := clip(1500*ms, 500*ms, cutscene.ActionShot)
	labelled.Label = "closeup"
	use := clip(0, time.Second, cutscene.ActionUseCamera)
	use.Target = "cam2"
	anim := cutscene.Track{ID: "spin", Kind: cutscene.TrackAnimation, Clips: []cutscene.Clip{clip(0, 2*time.Second, "")}}
	cases := []struct {
		name   string
		tracks []cutscene.Track
		want   []span
	}{
		{"no camera track", []cutscene.Track{anim}, []span{{1, 20, 10, "cam", ""}}},
		{
			"a move continues the shot and another track cuts",
			[]cutscene.Track{
				anim,
				{ID: "wide", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip(0, time.Second, cutscene.ActionShot), clip(time.Second, 500*ms, cutscene.ActionMove)}},
				{ID: "close", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{labelled}},
			},
			[]span{{1, 15, 8, "wide", "wide"}, {16, 20, 18, "closeup", "close"}},
		},
		{
			"the scene camera holds until the first clip and shot clips cut",
			[]cutscene.Track{{Name: "Main", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip(500*ms, 500*ms, cutscene.ActionMove), clip(time.Second, 500*ms, cutscene.ActionShot), clip(1500*ms, 500*ms, cutscene.ActionShake)}}},
			[]span{{1, 5, 3, "cam", ""}, {6, 10, 8, "Main", "Main"}, {11, 20, 15, "Main", "Main"}},
		},
		{
			"useCamera names its camera and an unnamed track goes by its path",
			[]cutscene.Track{anim, {Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{use, clip(time.Second, time.Second, cutscene.ActionShot)}}},
			[]span{{1, 10, 5, "cam2", "tracks[1]"}, {11, 20, 15, "tracks[1]", "tracks[1]"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shots := Cuts(cutscene.Cutscene{Length: cutscene.Duration(2 * time.Second), Tracks: tc.tracks}, timing(2*time.Second, 10), "cam")
			if got := spans(shots); !slices.Equal(got, tc.want) {
				t.Fatalf("shots %+v, want %+v", got, tc.want)
			}
			for i, s := range shots {
				if s.Index != i+1 {
					t.Errorf("shot %d has index %d", i+1, s.Index)
				}
				if want := float64(s.End-s.Start+1) / 10; math.Abs(s.Seconds-want) > 1e-9 || math.Abs(s.EndSeconds-s.StartSeconds-want) > 1e-9 {
					t.Errorf("shot %d holds %v s (%v-%v), want %v", s.Index, s.Seconds, s.StartSeconds, s.EndSeconds, want)
				}
			}
			if last := shots[len(shots)-1]; last.EndSeconds != 2 {
				t.Errorf("last shot ends at %v s, want the length, 2 s", last.EndSeconds)
			}
		})
	}
}

func TestSplit(t *testing.T) {
	tm := timing(2*time.Second, 12)
	one := Shot{Start: 1, End: 24, Camera: "cam"}
	beats := Split(one, tm, 0, 6)
	if len(beats) != 6 {
		t.Fatalf("%d beats, want 6", len(beats))
	}
	for i, s := range beats {
		if s.Start != 1+4*i || s.End != 4+4*i || s.Frame != s.Start+1 || s.Camera != "cam" {
			t.Errorf("beat %d: %+v", i+1, s)
		}
	}
	if got := spans(Split(one, tm, 10, 0)); !slices.Equal(got, []span{{1, 10, 5, "cam", ""}, {11, 20, 15, "cam", ""}, {21, 24, 22, "cam", ""}}) {
		t.Errorf("-every 10: %+v", got)
	}
	if got := Split(Shot{Start: 1, End: 3}, timing(250*time.Millisecond, 12), 0, 6); len(got) != 3 {
		t.Errorf("6 beats of 3 frames gave %d panels, want one per frame", len(got))
	}
}

func TestDelaysKeepTheLength(t *testing.T) {
	tm := timing(2*time.Second, 24)
	shots := Split(Shot{Start: 1, End: tm.Frames}, tm, 0, 7)
	d := Delays(shots, tm.FPS)
	sum := 0
	for _, v := range d {
		sum += v
	}
	if sum != 200 {
		t.Fatalf("delays %v sum to %d cs, want the 2 s length", d, sum)
	}
	frames := make([]*image.RGBA, len(shots))
	for i := range frames {
		frames[i] = image.NewRGBA(image.Rect(0, 0, 4, 4))
		frames[i].Pix[0] = uint8(40 * i)
	}
	var buf bytes.Buffer
	if err := mediacore.EncodeGIFDelays(&buf, frames, d, true); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Delay, d) || g.LoopCount != 0 {
		t.Errorf("gif delays %v loop %d, want %v looping", g.Delay, g.LoopCount, d)
	}
	if err := mediacore.EncodeGIFDelays(&buf, frames, d[1:], true); err == nil {
		t.Error("a delay short: no error")
	}
}

func TestSheet(t *testing.T) {
	red := color.RGBA{R: 200, A: 255}
	panel := func() *image.RGBA {
		p := image.NewRGBA(image.Rect(0, 0, 40, 20))
		for i := 0; i < len(p.Pix); i += 4 {
			copy(p.Pix[i:], []uint8{red.R, red.G, red.B, red.A})
		}
		return p
	}
	tm := timing(time.Second, 10)
	shots := Split(Shot{Start: 1, End: 10, Camera: "a_very_long_camera_name"}, tm, 0, 2)
	sheet, err := Sheet([]*image.RGBA{panel(), panel()}, shots, 3)
	if err != nil {
		t.Fatal(err)
	}
	cellW, cellH := 40+2*border, 20+2*border+captionIn+captionH
	if want := image.Rect(0, 0, 2*margin+2*cellW+gap, 2*margin+cellH); sheet.Bounds() != want {
		t.Fatalf("sheet %v, want %v: -cols 3 shrinks to the 2 panels", sheet.Bounds(), want)
	}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{0, 0, paper},
		{margin, margin, ink},
		{margin + border + 5, margin + border + 5, red},
		{margin + cellW + gap + border + 39, margin + border + 19, red},
		{margin + cellW + gap/2, margin + cellH/2, paper},
	} {
		if got := sheet.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	// The caption is clipped to its cell: the gap between the cells' captions stays paper.
	for y := margin + cellH - captionH; y < margin+cellH; y++ {
		for x := margin + cellW; x < margin+cellW+gap; x++ {
			if got := sheet.RGBAAt(x, y); got != paper {
				t.Fatalf("caption spills into the gap at (%d,%d): %v", x, y, got)
			}
		}
	}
	inked := 0
	for y := margin + 20 + 2*border + captionIn; y < margin+cellH; y++ {
		for x := margin; x < margin+cellW; x++ {
			if sheet.RGBAAt(x, y) != paper {
				inked++
			}
		}
	}
	if inked == 0 {
		t.Error("the first caption drew nothing")
	}
	again, _ := Sheet([]*image.RGBA{panel(), panel()}, shots, 3)
	if !bytes.Equal(sheet.Pix, again.Pix) {
		t.Error("the same panels gave different sheets")
	}
	if _, err := Sheet([]*image.RGBA{panel(), image.NewRGBA(image.Rect(0, 0, 4, 4))}, shots, 3); err == nil {
		t.Error("panels of two sizes: no error")
	}
	if title, timing := Caption(shots[1]); title != "Shot 2  a_very_long_camera_name" || timing != "f 6-10  0.50-1.00s" {
		t.Errorf("caption %q / %q", title, timing)
	}
}
