package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// audiobakeTestWAV writes 2.5 s of stereo clicks at 120 bpm from 0.5 s at 22.05 kHz.
func audiobakeTestWAV(t *testing.T, path string) {
	t.Helper()
	const rate = 22050
	s := make([]float64, 2*rate*5/2)
	for i := range len(s) / 2 {
		tt := float64(i) / rate
		var v float64
		for c := 0.5; c < 2.5; c += 0.5 {
			if d := tt - c; d >= 0 && d < 0.05 {
				v += 0.8 * math.Exp(-d/0.004) * math.Sin(2*math.Pi*2000*d)
			}
		}
		s[2*i], s[2*i+1] = v, v
	}
	wav, err := sound.EncodeWAV(s, rate, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAudiobakeCLI(t *testing.T) {
	dir := t.TempDir()
	in, wav := filepath.Join(dir, "face.glb"), filepath.Join(dir, "clicks.wav")
	clitest2.ManmTestWriteMorphGLB(t, in)
	audiobakeTestWAV(t, wav)
	var outs, beats [2][]byte
	for i := range outs {
		out, beatsPath := filepath.Join(dir, "out.glb"), filepath.Join(dir, "beats", "beats.json")
		code, stdout, stderr := clitest1.RunCapture(t, "audiobake", in, "-sound", wav, "-signal", "onset", "-target", "Head/scale.y", "-target", "Head/morph:smile", "-min", "1", "-max", "1.4", "-beats-out", beatsPath, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("audiobake: %d %s", code, stderr)
		}
		var doc struct {
			OK      bool   `json:"ok"`
			Clip    string `json:"clip"`
			Signal  string `json:"signal"`
			Created bool   `json:"created"`
			Keys    int    `json:"keys"`
			Audio   struct {
				Onsets int     `json:"onsets"`
				BPM    float64 `json:"bpm"`
			} `json:"audio"`
			Targets []struct {
				Target   string
				Min, Max float64
			} `json:"targets"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Clip != "audio" || doc.Signal != "onset" || !doc.Created || doc.Keys != 75 || doc.Audio.Onsets != 4 || math.Abs(doc.Audio.BPM-120) > 1 || len(doc.Targets) != 2 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		if tg := doc.Targets[0]; tg.Target != "Head/scale.y" || tg.Min != 1 || tg.Max != 1.4 {
			t.Errorf("target %+v, want 1 at rest and 1.4 on the beat", tg)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
		if beats[i], err = os.ReadFile(beatsPath); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) || !bytes.Equal(beats[0], beats[1]) {
		t.Error("two runs differ")
	}
	var bf struct {
		FPS   int     `json:"fps"`
		BPM   float64 `json:"bpm"`
		Beats []struct {
			Time  float64 `json:"time"`
			Frame int     `json:"frame"`
		} `json:"beats"`
	}
	if err := json.Unmarshal(beats[0], &bf); err != nil || bf.FPS != 30 || math.Abs(bf.BPM-120) > 1 || len(bf.Beats) != 4 {
		t.Fatalf("beats %s (%v)", beats[0], err)
	}
	for i, b := range bf.Beats {
		if want := 15 * (i + 1); b.Frame != want || math.Abs(b.Time-float64(i+1)*0.5) > 1.0/30 {
			t.Errorf("beat %d at %gs frame %d, want frame %d", i, b.Time, b.Frame, want)
		}
	}
	doc, err := gltf.Load(outs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 || len(doc.Animations[0].Channels[0].Times) != 75 {
		t.Fatalf("animations %+v, want one clip with scale and weights keyed 75 times", doc.Animations)
	}
}

func TestAudiobakeCLIAnalyseOnly(t *testing.T) {
	dir := t.TempDir()
	wav, beatsPath := filepath.Join(dir, "clicks.wav"), filepath.Join(dir, "beats.json")
	audiobakeTestWAV(t, wav)
	code, stdout, stderr := clitest1.RunCapture(t, "audiobake", "-sound", wav, "-beats-out", beatsPath, "-fps", "60")
	if code != clicore.ExitOK {
		t.Fatalf("audiobake: %d %s", code, stderr)
	}
	if !bytes.Contains([]byte(stdout), []byte("4 onsets, 120.")) {
		t.Errorf("stdout %q", stdout)
	}
	if _, err := os.Stat(beatsPath); err != nil {
		t.Fatal(err)
	}
}

func TestAudiobakeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in, wav := filepath.Join(dir, "face.glb"), filepath.Join(dir, "clicks.wav")
	clitest2.ManmTestWriteMorphGLB(t, in)
	audiobakeTestWAV(t, wav)
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{in, "-target", "Head/scale.y", "-o", out},
		{in, "-sound", wav, "-o", out},
		{in, "-sound", wav, "-target", "Head/scale.y"},
		{"-sound", wav},
		{"-sound", wav, "-beats-out", filepath.Join(dir, "b.json"), "-target", "Head/scale.y"},
		{in, "-sound", wav, "-target", "Head/scale.y", "-signal", "bass", "-o", out},
		{in, "-sound", wav, "-target", "material:Skin.emissiveFactor", "-o", out},
		{in, "-sound", wav, "-target", "Nope/scale.y", "-o", out},
		{in, "-sound", wav, "-target", "Head/scale.y", "-low-hz", "5000", "-o", out},
		{in, "-sound", wav, "-target", "Head/scale.y", "-fps", "0", "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"audiobake"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("audiobake %v: exit %d, want usage", args, code)
		}
	}
}

// audiobakeBeatmapWAV writes 12 s of mono clicks at 120 bpm from 0.37 s at 44.1 kHz, every fourth louder.
func audiobakeBeatmapWAV(t *testing.T, path string) {
	t.Helper()
	const rate = 44100
	s := make([]float64, 12*rate)
	for k := 0; ; k++ {
		c := 0.37 + float64(k)*0.5
		if c > 11.5 {
			break
		}
		amp := 0.35
		if k%4 == 0 {
			amp = 0.8
		}
		i0 := int(math.Round(c * rate))
		for i := i0; i < i0+rate/20; i++ {
			d := float64(i-i0) / rate
			s[i] += amp * math.Exp(-d/0.004) * math.Sin(2*math.Pi*2000*d)
		}
	}
	wav, err := sound.EncodeWAV(s, rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAudiobakeCLIBeatmap(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "clicks.wav")
	audiobakeBeatmapWAV(t, wav)
	bm, notes, click := filepath.Join(dir, "out", "clicks.beatmap.yaml"), filepath.Join(dir, "out", "notes.json"), filepath.Join(dir, "out", "click.wav")
	var files [2][3][]byte
	for i := range files {
		code, stdout, stderr := clitest1.RunCapture(t, "audiobake", "-sound", wav, "-beatmap", bm, "-notes", notes, "-quantize", "1/8", "-click", click, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("audiobake: %d %s %s", code, stdout, stderr)
		}
		var doc struct {
			OK      bool `json:"ok"`
			Beatmap struct {
				Out      string  `json:"out"`
				Format   string  `json:"format"`
				OffsetMs float64 `json:"offsetMs"`
				Meter    struct {
					BeatsPerBar int  `json:"beatsPerBar"`
					Inferred    bool `json:"inferred"`
				} `json:"meter"`
				Segments []struct {
					BPM        float64 `json:"bpm"`
					Confidence float64 `json:"confidence"`
				} `json:"segments"`
				Notes  int `json:"notes"`
				Clicks int `json:"clicks"`
			} `json:"beatmap"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		b := doc.Beatmap
		if b.Out != bm || b.Format != "beatmap" || math.Abs(b.OffsetMs-370) > 10 || b.Meter.BeatsPerBar != 4 || !b.Meter.Inferred || len(b.Segments) != 1 || math.Abs(b.Segments[0].BPM-120) > 0.5 || b.Segments[0].Confidence < 0.95 || b.Notes != 23 || b.Clicks != 24 {
			t.Fatalf("beatmap report %+v", b)
		}
		for j, p := range []string{bm, notes, click} {
			var err error
			if files[i][j], err = os.ReadFile(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	for j := range files[0] {
		if !bytes.Equal(files[0][j], files[1][j]) {
			t.Errorf("output %d differs between runs", j)
		}
	}
	m, err := rhythm.ParseBeatMap(files[0][0])
	if err != nil {
		t.Fatalf("%v\n%s", err, files[0][0])
	}
	if again, err := rhythm.EncodeBeatMap(m); err != nil || !bytes.Equal(again, files[0][0]) {
		t.Errorf("beat map does not round-trip (%v):\n%s", err, files[0][0])
	}
	if m.Title != "clicks" || len(m.Tempos) != 1 || len(m.Meters) != 1 {
		t.Errorf("beat map %+v", m)
	}
	var nf struct {
		Quantize string `json:"quantize"`
		Notes    []struct {
			Beat float64 `json:"beat"`
			Bar  int     `json:"bar"`
		} `json:"notes"`
	}
	if err := json.Unmarshal(files[0][1], &nf); err != nil || nf.Quantize != "1/8" || len(nf.Notes) != 23 {
		t.Fatalf("notes %s (%v)", files[0][1], err)
	}
	for k, n := range nf.Notes {
		if n.Beat != float64(k) || n.Bar != k/4 {
			t.Errorf("note %d on beat %g bar %d", k, n.Beat, n.Bar)
		}
	}
	pcm, err := sound.DecodePCM(files[0][2])
	if err != nil || pcm.SampleRate != 44100 || pcm.Channels != 1 || pcm.Frames() != 12*44100 {
		t.Fatalf("click wav: %v", err)
	}

	// The markers as an NSGo Game chart beside the beat map, which NSGo Game loads with it.
	chart := filepath.Join(dir, "out", "clicks-easy.chart.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "audiobake", "-sound", wav, "-beatmap", bm, "-chart", chart, "-quantize", "1/8"); code != clicore.ExitOK || !strings.Contains(stdout, "wrote "+chart) {
		t.Fatalf("audiobake -chart: %d %s %s", code, stdout, stderr)
	}
	data, err := os.ReadFile(chart)
	if err != nil {
		t.Fatal(err)
	}
	c, err := rhythm.ParseChart(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if c.ID != "clicks-easy" || c.BeatMap != "clicks.beatmap.yaml" || c.Level != 1 || len(c.Notes) != 23 {
		t.Fatalf("chart %+v", c)
	}
	for k, n := range c.Notes {
		if n.Beat != float64(k) || n.Lane != 0 || n.Length != 0 {
			t.Errorf("chart note %d = %+v", k, n)
		}
	}
	if err := c.ValidatePlay(1, 24); err != nil {
		t.Error(err)
	}

	// osu! timing points, and text output.
	osu := filepath.Join(dir, "clicks.osu.txt")
	code, stdout, stderr := clitest1.RunCapture(t, "audiobake", "-sound", wav, "-beatmap", osu, "-format", "osu")
	if code != clicore.ExitOK {
		t.Fatalf("audiobake -format osu: %d %s", code, stderr)
	}
	if !strings.Contains(stdout, "4/4 (inferred), 1 tempo") || !strings.Contains(stdout, "wrote "+osu) {
		t.Errorf("stdout %q", stdout)
	}
	data, err = os.ReadFile(osu)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 2 || lines[0] != "[TimingPoints]" || !strings.HasSuffix(lines[1], ",4,0,0,100,1,0") {
		t.Errorf("osu timing points %q", data)
	}
}

func TestAudiobakeCLIBeatmapErrors(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "clicks.wav")
	audiobakeTestWAV(t, wav)
	bm := filepath.Join(dir, "b.beatmap.yaml")
	for _, args := range [][]string{
		{"-sound", wav, "-tempo-changes", "-beats-out", filepath.Join(dir, "b.json")},
		{"-sound", wav, "-beatmap", bm, "-format", "midi"},
		{"-sound", wav, "-notes", filepath.Join(dir, "n.json"), "-format", "osu"},
		{"-sound", wav, "-beatmap", bm, "-quantize", "1/8"},
		{"-sound", wav, "-notes", filepath.Join(dir, "n.json"), "-quantize", "1/3"},
		{"-sound", wav, "-beatmap", bm, "-min-bpm", "180", "-max-bpm", "90"},
		{"-sound", wav, "-click", filepath.Join(dir, "c.mp3")},
		{"-sound", wav, "-chart", filepath.Join(dir, "c.chart.yaml")},
		{"-sound", wav, "-beatmap", bm, "-chart", filepath.Join(dir, "charts", "c.chart.yaml")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"audiobake"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("audiobake %v: exit %d, want usage", args, code)
		}
	}
}
