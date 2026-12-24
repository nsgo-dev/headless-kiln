package acoustics

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// shoeboxLevel is one 6 x 3 x 4 m room with no acoustic mesh, so every wall takes the room's mean absorption.
func shoeboxLevel(rt, absorption Bands) *Level {
	return &Level{Enclosed: true, CellSize: 0.25, Rooms: []Room{{
		ID: 0, Name: "hall", Bounds: scenecore4.Box{Min: scenecore2.Vec{1, 0, -2}, Max: scenecore2.Vec{7, 3, 2}},
		Volume: 72, SurfaceArea: 108, Absorption: absorption, RT60: rt, Formula: "sabine",
	}}}
}

func roomIR(t *testing.T, lv *Level, room int, o IROptions) *ImpulseResponse {
	t.Helper()
	ir, err := RoomImpulseResponse(lv, room, o)
	if err != nil {
		t.Fatal(err)
	}
	return ir
}

// In a shoebox whose walls absorb the same in every band the bands add back to plain impulses, so the samples before the late tail are the image sources' gains at their arrivals, and the first-order arrivals are the mirror images' distances.
func TestIRShoeboxReflections(t *testing.T) {
	lv := shoeboxLevel(Bands{0.8, 0.8, 0.8}, Bands{0.2, 0.2, 0.2})
	o := DefaultIROptions()
	o.Order, o.Channels = 8, 1
	ir := roomIR(t, lv, 0, o)
	r := lv.Rooms[0]
	var src, lis [3]float64
	for k := range 3 {
		size := r.Bounds.Max[k] - r.Bounds.Min[k]
		src[k], lis[k] = r.Bounds.Min[k]+size*irSource[k], r.Bounds.Min[k]+size*irListener[k]
	}
	if dist(ir.Info.Source, src) > 1e-6 || dist(ir.Info.Listener, lis) > 1e-6 {
		t.Fatalf("source %v and listener %v, want %v and %v", ir.Info.Source, ir.Info.Listener, src, lis)
	}
	d0 := dist(src, lis)
	var want []float64
	for k := range 3 {
		for _, plane := range []float64{r.Bounds.Min[k], r.Bounds.Max[k]} {
			img := src
			img[k] = 2*plane - src[k]
			want = append(want, dist(img, lis))
		}
	}
	slices.Sort(want)
	var got []Reflection
	for _, rf := range ir.Reflections {
		if rf.Order == 1 {
			got = append(got, rf)
		}
	}
	if len(got) != 6 || ir.Reflections[0].Order != 0 || ir.Reflections[0].Time != 0 {
		t.Fatalf("%d first-order reflections after %+v, want 6 after the direct sound", len(got), ir.Reflections[0])
	}
	for i, rf := range got {
		if math.Abs(rf.Distance-want[i]) > 1e-9 || math.Abs(rf.Time-(want[i]-d0)/SpeedOfSound) > 1e-12 {
			t.Errorf("reflection %d at %v m, %v s; want %v m, %v s", i, rf.Distance, rf.Time, want[i], (want[i]-d0)/SpeedOfSound)
		}
		if g := d0 / want[i] * math.Sqrt(0.8); math.Abs(rf.Gain[1]-g) > 1e-12 {
			t.Errorf("reflection %d gain %v, want %v", i, rf.Gain[1], g)
		}
	}
	if ir.Info.Reflections != len(ir.Reflections)-1 {
		t.Errorf("%d reflections counted, %d listed", ir.Info.Reflections, len(ir.Reflections))
	}
	rate := float64(o.SampleRate)
	end := int((ir.Info.MixingTime - fadeIn - 0.01) * rate)
	if end <= int(got[5].Time*rate)+2 {
		t.Fatalf("the late tail starts at %v s, before the first-order reflections end", ir.Info.MixingTime)
	}
	expect := make([]float64, end)
	for _, rf := range ir.Reflections {
		pos := rf.Time * rate
		i := int(math.Floor(pos))
		f := pos - float64(i)
		if i < end {
			expect[i] += rf.Gain[1] * (1 - f)
		}
		if i+1 < end {
			expect[i+1] += rf.Gain[1] * f
		}
	}
	g := ir.Buf.Samples[0]
	if math.Abs(g-irPeak) > 1e-9 {
		t.Errorf("direct sound %v, want the %v peak", g, irPeak)
	}
	for j, e := range expect {
		if math.Abs(ir.Buf.Samples[j]-g*e) > 1e-9 {
			t.Fatalf("sample %d (%.2f ms) is %v, want %v", j, float64(j)/rate*1000, ir.Buf.Samples[j], g*e)
		}
	}
}

// The late tail decays at the room's RT60 in each band, measured by Schroeder integration of the IR and of its decoded WAV.
func TestIRRT60MatchesRoom(t *testing.T) {
	for _, tc := range []struct {
		name string
		rt   Bands
		bits int
	}{
		{"dry", Bands{1.1, 0.42, 0.37}, 24},
		{"live", Bands{2.4, 1.6, 0.9}, 24},
		{"bright", Bands{0.6, 0.9, 0.5}, 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultIROptions()
			o.Bits = tc.bits
			ir := roomIR(t, shoeboxLevel(tc.rt, Bands{0.15, 0.2, 0.25}), 0, o)
			for b := range 3 {
				near(t, fmt.Sprintf("band %d rt60", b), ir.Info.RT60[b], tc.rt[b], 0.1)
			}
			near(t, "seconds", ir.Info.Seconds, 1.5*max(tc.rt[0], tc.rt[1], tc.rt[2]), 0.001)
			data, err := ir.WAV()
			if err != nil {
				t.Fatal(err)
			}
			back, err := audioconv.DecodeWAV(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if back.Channels != 2 || back.SampleRate != DefaultIRRate || back.Frames() != ir.Buf.Frames() {
				t.Fatalf("decoded %d channels at %d Hz, %d frames", back.Channels, back.SampleRate, back.Frames())
			}
			// NSGo Game's convolution reverb loads the file as it is.
			if conv, err := sound.DecodeImpulseResponse(data); err != nil || conv.Channels != 2 || conv.Frames() != ir.Buf.Frames() {
				t.Fatalf("sound.DecodeImpulseResponse: %v", err)
			}
			rt := MeasureRT60(back, ir.Info.MixingTime)
			for b := range 3 {
				near(t, fmt.Sprintf("band %d rt60 of the WAV", b), rt[b], ir.Info.RT60[b], 0.02)
			}
		})
	}
}

func TestIRDeterministic(t *testing.T) {
	lv := shoeboxLevel(Bands{1.2, 0.9, 0.6}, Bands{0.1, 0.15, 0.2})
	wav := func(o IROptions) []byte {
		data, err := roomIR(t, lv, 0, o).WAV()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	o := DefaultIROptions()
	a, b := wav(o), wav(o)
	if !bytes.Equal(a, b) {
		t.Fatal("two runs differ")
	}
	o.Seed = 2
	if bytes.Equal(a, wav(o)) {
		t.Error("seed 2 writes the bytes of seed 1")
	}
}

// The two channels' tails are independent noise, so they barely correlate, at equal energy.
func TestIRStereoDecorrelated(t *testing.T) {
	lv := shoeboxLevel(Bands{1.2, 0.9, 0.6}, Bands{0.1, 0.15, 0.2})
	ir := roomIR(t, lv, 0, DefaultIROptions())
	from := int((ir.Info.MixingTime + 0.01) * float64(ir.Buf.SampleRate))
	var ll, rr, lr float64
	for j := from; j < ir.Buf.Frames(); j++ {
		l, r := ir.Buf.Samples[2*j], ir.Buf.Samples[2*j+1]
		ll += l * l
		rr += r * r
		lr += l * r
	}
	if rho := lr / math.Sqrt(ll*rr); math.Abs(rho) > 0.1 {
		t.Errorf("tail correlation %v, want under 0.1", rho)
	}
	near(t, "right to left tail energy", rr/ll, 1, 0.2)
	o := DefaultIROptions()
	o.Channels = 1
	if mono := roomIR(t, lv, 0, o); mono.Buf.Channels != 1 || mono.Buf.Frames() != ir.Buf.Frames() {
		t.Errorf("mono: %d channels, %d frames", mono.Buf.Channels, mono.Buf.Frames())
	}
}

// The image sources reflect off the materials of the acoustic mesh: a carpet floor under a concrete shell.
func TestIRWallsFromMesh(t *testing.T) {
	floor, ceiling, walls := boxFaces([3]float64{0, 0, 0}, [3]float64{6, 3, 4})
	lv := analyze(t, []surface{{"floor", "Carpet", floor}, {"shell", "Concrete", append(append([][3][3]float64{}, ceiling...), walls...)}})
	ir := roomIR(t, lv, 0, DefaultIROptions())
	presets := Presets()
	carpet, concrete := presets[presetIndex("carpet")].Absorption, presets[presetIndex("concrete")].Absorption
	for f, w := range ir.Info.Walls {
		want := concrete
		if f == 2 {
			want = carpet
		}
		for b := range 3 {
			if math.Abs(w[b]-want[b]) > 0.005 {
				t.Errorf("wall %d absorption %v, want %v", f, w, want)
				break
			}
		}
	}
	for b := range 3 {
		near(t, fmt.Sprintf("band %d rt60", b), ir.Info.RT60[b], lv.Rooms[0].RT60[b], 0.1)
	}
}

func TestIROptionsErrors(t *testing.T) {
	lv := shoeboxLevel(Bands{1, 1, 1}, Bands{0.2, 0.2, 0.2})
	for name, edit := range map[string]func(*IROptions){
		"order":    func(o *IROptions) { o.Order = MaxIROrder + 1 },
		"channels": func(o *IROptions) { o.Channels = 3 },
		"rate":     func(o *IROptions) { o.SampleRate = 22050 },
		"bits":     func(o *IROptions) { o.Bits = 32 },
		"seconds":  func(o *IROptions) { o.Seconds = -1 },
		"nan":      func(o *IROptions) { o.Seconds = math.NaN() },
	} {
		o := DefaultIROptions()
		edit(&o)
		if _, err := RoomImpulseResponse(lv, 0, o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := RoomImpulseResponse(lv, 1, DefaultIROptions()); err == nil {
		t.Error("no error for a missing room")
	}
	lv.Rooms[0].RT60[2] = 0
	if _, err := RoomImpulseResponse(lv, 0, DefaultIROptions()); err == nil {
		t.Error("no error for a room without a high-band RT60")
	}
}

func TestIREngineReferences(t *testing.T) {
	lv := goldenLevel()
	for i := range lv.Rooms {
		lv.Rooms[i].IR = &RoomIR{File: "ir/" + IRFile("level", &lv.Rooms[i])}
	}
	for _, e := range []string{"wwise", "godot", "unity", "unreal"} {
		files, err := EngineFiles(lv, "level", e)
		if err != nil {
			t.Fatal(err)
		}
		var all strings.Builder
		for _, f := range files {
			all.Write(f.Data)
		}
		for _, want := range []string{"ir/level.room_0.ir.wav", "ir/level.room_1.ir.wav"} {
			if !strings.Contains(all.String(), want) {
				t.Errorf("%s files do not name %s", e, want)
			}
		}
	}
}

// TestPlotIR renders each test room's impulse response, its waveform over its energy decay curve per band against the target RT60, to $KILN_ACOUSTICS_IR_PLOTS for reviewing by eye.
func TestPlotIR(t *testing.T) {
	dir := os.Getenv("KILN_ACOUSTICS_IR_PLOTS")
	if dir == "" {
		t.Skip("set KILN_ACOUSTICS_IR_PLOTS to a directory to render the plots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	floor, ceiling, walls := boxFaces([3]float64{0, 0, 0}, [3]float64{6, 3, 4})
	for _, tc := range []struct {
		name string
		lv   *Level
	}{
		{"concrete-box", analyze(t, []surface{{"shell", "Concrete", append(append(append([][3][3]float64{}, floor...), ceiling...), walls...)}})},
		{"carpeted-box", analyze(t, []surface{{"floor", "Carpet", floor}, {"shell", "Concrete", append(append([][3][3]float64{}, ceiling...), walls...)}})},
		{"two-rooms", analyze(t, twoRooms())},
	} {
		for i := range tc.lv.Rooms {
			ir := roomIR(t, tc.lv, i, DefaultIROptions())
			img := plotIR(ir, &tc.lv.Rooms[i])
			p := filepath.Join(dir, fmt.Sprintf("%s-%s.png", tc.name, tc.lv.Rooms[i].Name))
			f, err := os.Create(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: target %v, measured %v", p, tc.lv.Rooms[i].RT60, ir.Info.RT60)
		}
	}
}

func plotIR(ir *ImpulseResponse, r *Room) *image.RGBA {
	const (
		w, waveH, edcH, gap = 1200, 220, 420, 30
		minDB               = -70.0
	)
	bg := color.RGBA{18, 20, 26, 255}
	grid := color.RGBA{52, 56, 66, 255}
	label := color.RGBA{230, 232, 238, 255}
	pill := color.RGBA{0, 0, 0, 170}
	bandColors := [3]color.RGBA{{255, 150, 90, 255}, {120, 226, 140, 255}, {96, 186, 255, 255}}
	h := gap + waveH + gap + edcH + gap
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, bg)
		}
	}
	buf := ir.Buf
	frames := buf.Frames()
	seconds := float64(frames) / float64(buf.SampleRate)
	xOf := func(t float64) int { return int(t / seconds * float64(w-1)) }
	// Waveform: the peak of each column, channel 0 above the axis and channel 1 below for stereo.
	top := gap
	mid := top + waveH/2
	for x := range w {
		img.SetRGBA(x, mid, grid)
	}
	for x := range w {
		j0, j1 := x*frames/w, (x+1)*frames/w
		for c := range buf.Channels {
			p := 0.0
			for j := j0; j < max(j1, j0+1) && j < frames; j++ {
				p = math.Max(p, math.Abs(buf.Samples[j*buf.Channels+c]))
			}
			n := int(p / irPeak * float64(waveH/2-2))
			for k := range n {
				y := mid - 1 - k
				if c == 1 {
					y = mid + 1 + k
				}
				img.SetRGBA(x, y, color.RGBA{200, 205, 215, 255})
			}
		}
	}
	mediacore.DrawLabel(img, image.Pt(10, 6), strings.ToUpper(fmt.Sprintf("%s  %.1f M3  %d CH  %d HZ  ORDER %d  %d REFLECTIONS  MIX %.0f MS", r.Name, r.Volume, buf.Channels, buf.SampleRate, ir.Info.Order, ir.Info.Reflections, ir.Info.MixingTime*1000)), 2, label, pill)
	// Energy decay curves per band in dB, with the target decay through each curve's level at the mixing time dashed.
	top = gap + waveH + gap
	yOf := func(db float64) int { return top + int(math.Min(-db/-minDB, 1)*float64(edcH-1)) }
	for db := 0.0; db >= minDB; db -= 10 {
		for x := range w {
			img.SetRGBA(x, yOf(db), grid)
		}
	}
	for s := 0.0; s <= seconds; s += 0.1 {
		for y := top; y < top+edcH; y++ {
			img.SetRGBA(xOf(s), y, grid)
		}
	}
	rate := float64(buf.SampleRate)
	for b := range 3 {
		curve := bandEDC(buf, b)
		ref := curve[int(ir.Info.MixingTime*rate)]
		for x := range w {
			j := min(x*frames/w, frames-1)
			if curve[j] > minDB {
				y := yOf(curve[j])
				img.SetRGBA(x, y, bandColors[b])
				img.SetRGBA(x, y+1, bandColors[b])
			}
			t := float64(j) / rate
			if t >= ir.Info.MixingTime && x%8 < 4 {
				if db := ref - 60*(t-ir.Info.MixingTime)/r.RT60[b]; db > minDB {
					img.SetRGBA(x, yOf(db), label)
				}
			}
		}
		mediacore.DrawLabel(img, image.Pt(w-330, top+34+b*26), fmt.Sprintf("%s  TARGET %.2f S  IR %.2f S", []string{"LOW", "MID", "HIGH"}[b], r.RT60[b], ir.Info.RT60[b]), 2, bandColors[b], pill)
	}
	mediacore.DrawLabel(img, image.Pt(w-330, top+8), "DASHED: TARGET RT60  0 TO -70 DB", 2, label, pill)
	return img
}

// bandEDC is the Schroeder decay curve of buf in band b's measuring octave, in dB from its start.
func bandEDC(buf *audioconv.Buffer, b int) []float64 {
	frames := buf.Frames()
	energy := octaveEnergy(buf, b, 0)
	out := make([]float64, frames)
	sum := 0.0
	for j := frames - 1; j >= 0; j-- {
		sum += energy[j]
		out[j] = sum
	}
	total := out[0]
	for j := range out {
		out[j] = 10 * math.Log10(math.Max(out[j]/total, 1e-30))
	}
	return out
}
