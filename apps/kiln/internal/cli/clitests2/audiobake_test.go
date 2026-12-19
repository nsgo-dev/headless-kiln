package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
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
