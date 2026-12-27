package clitests10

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
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// soundbakeTestWAV writes 2 s of a 100 Hz burst between 0.5 and 1.5 s at 16 kHz in stereo.
func soundbakeTestWAV(t *testing.T, path string) {
	t.Helper()
	const rate = 16000
	s := make([]float64, 2*2*rate)
	for i := range 2 * rate {
		if tt := float64(i) / rate; tt >= 0.5 && tt < 1.5 {
			v := 0.8 * math.Sin(2*math.Pi*100*tt)
			s[2*i], s[2*i+1] = v, v
		}
	}
	wav, err := sound.EncodeWAV(s, rate, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAudiobakeBandCLI keys what the removed kiln soundbake keyed, with the flags its message names.
func TestAudiobakeBandCLI(t *testing.T) {
	dir := t.TempDir()
	in, wav := filepath.Join(dir, "face.glb"), filepath.Join(dir, "line.wav")
	clitest2.ManmTestWriteMorphGLB(t, in)
	soundbakeTestWAV(t, wav)
	maps := filepath.Join(dir, "maps.yaml")
	if err := os.WriteFile(maps, []byte("- {target: Head/scale.y, min: 1, max: 1.5}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "out.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "audiobake", in, "-signal", "band", "-clip", "sound", "-sound", wav, "-maps", maps, "-target", "Head/morph:smile", "-low-hz", "50", "-high-hz", "200", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("audiobake: %d %s", code, stderr)
		}
		var doc struct {
			OK      bool   `json:"ok"`
			Clip    string `json:"clip"`
			Created bool   `json:"created"`
			Keys    int    `json:"keys"`
			Targets []struct {
				Channel  string
				Min, Max float64
				Band     struct {
					LowHz, HighHz float64
				}
			} `json:"targets"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Clip != "sound" || !doc.Created || doc.Keys != 60 || len(doc.Targets) != 2 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		if tg := doc.Targets[0]; tg.Channel != "scale.y" || tg.Band.LowHz != 50 || tg.Band.HighHz != 200 || tg.Min != 1 || tg.Max < 1.3 || tg.Max > 1.5 {
			t.Errorf("scale target %+v, want 1 at rest rising toward 1.5", tg)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs differ")
	}
	doc, err := gltf.Load(outs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 || len(doc.Animations[0].Channels[0].Times) != 60 {
		t.Fatalf("animations %+v, want one clip with scale and weights keyed 60 times", doc.Animations)
	}
}

func TestAudiobakeBandCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in, wav := filepath.Join(dir, "face.glb"), filepath.Join(dir, "line.wav")
	clitest2.ManmTestWriteMorphGLB(t, in)
	soundbakeTestWAV(t, wav)
	bad := filepath.Join(dir, "bad.wav")
	if err := os.WriteFile(bad, []byte("RIFF....WAVEjunk"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"audiobake", in, "-signal", "band", "-sound", wav, "-target", "Head/scale.y"},
		{"audiobake", in, "-signal", "band", "-o", out, "-target", "Head/scale.y"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out},
		{"audiobake", in, "-signal", "band", "-sound", bad, "-o", out, "-target", "Head/scale.y"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/scale.y", "-low-hz", "500", "-high-hz", "500"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Tail/scale.y"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/morph:frown"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/size.y"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-map", "target=Head/scale.y, gain=2"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/scale.y", "-bands", "2"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/scale.y", "-fps", "0"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/scale.y", "-start", "5"},
		{"audiobake", in, "-signal", "band", "-sound", wav, "-o", out, "-target", "Head/scale.y", "-gain", "2"},
		{"audiobake", in, "-sound", wav, "-o", out, "-target", "Head/scale.y", "-bands", "2"},
		{"audiobake", "-signal", "band", "-sound", wav, "-beats-out", out},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "audiobake", in, "-signal", "band", "-clip", "sound", "-sound", filepath.Join(dir, "none.wav"), "-o", out, "-target", "Head/scale.y"); code != clicore.ExitFailed || !strings.Contains(stderr, "-sound: ") {
		t.Errorf("missing -sound file = %d, want ExitFailed; stderr=%s", code, stderr)
	}
}
