package clitests13

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// writeCaptionTone writes a quiet mono 44.1 kHz sine of seconds, looping over the whole clip when loop is set.
func writeCaptionTone(t *testing.T, path string, seconds, freq float64, loop bool) {
	t.Helper()
	const rate = 44100
	n := int(seconds * rate)
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 1, Samples: make([]float64, n)}
	for i := range buf.Samples {
		buf.Samples[i] = 0.1 * math.Sin(2*math.Pi*freq*float64(i)/rate)
	}
	if loop {
		buf.Loop = &audioconv.Loop{Start: 0, End: n}
	}
	if err := audioconv.WriteWAVFile(path, buf); err != nil {
		t.Fatal(err)
	}
}

// TestAudiopackCaptionsCLI runs kiln audiopack -captions from a project root and holds the .sound.yaml files and the string table it writes to goldens; the text output names each caption and the -json findings.
func TestAudiopackCaptionsCLI(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("clitests13", "testdata", "audiopack-captions"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("raw", 0o755); err != nil {
		t.Fatal(err)
	}
	writeCaptionTone(t, "raw/footstep_01.wav", 0.3, 200, false)
	writeCaptionTone(t, "raw/door_creak.wav", 1.2, 300, false)
	writeCaptionTone(t, "raw/amb_wind.wav", 2, 110, true)
	table := "captions:\n  - {sound: footstep_*, text: \"[footsteps]\", minInterval: 1s}\n  - {sound: amb_*, text: \"[wind howling]\", minInterval: 2s}\n"
	if err := os.WriteFile("sfx.captions.yaml", []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := clitest1.RunCapture(t, "audiopack", "raw", "-o", "audio/sfx", "-captions", "-captions-table", "sfx.captions.yaml", "-full")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{
		`footstep_01: caption "captions.footsteps" "[footsteps]" (sfx, every 1s at most, from sfx.captions.yaml:2) -> ` + filepath.Join("audio", "sfx", "footstep_01.sound.yaml"),
		`door_creak: caption "captions.door_creaks" "[door creaks]" (sfx, every 2.4s at most, derived, review it)`,
		"captions: 1 derived for review, 0 missing -> " + filepath.Join("audio", "sfx", "captions.en.yaml"),
		"info caption-derived",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	for _, name := range []string{"footstep_01.sound.yaml", "door_creak.sound.yaml", "amb_wind.sound.yaml", "captions.en.yaml"} {
		got, err := os.ReadFile(filepath.Join("audio", "sfx", name))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(golden, name)
		if *clitest1.Update {
			if err := os.MkdirAll(golden, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%v (run with -update to write it)", err)
		}
		if string(got) != string(want) {
			t.Errorf("%s differs from its golden:\n%s\nwant:\n%s", name, got, want)
		}
	}

	// -json carries the same captions, and a caption flag without -captions is a usage error.
	code, stdout, _ = clitest1.RunCapture(t, "audiopack", "raw", "-o", "audio/sfx", "-captions", "-captions-table", "sfx.captions.yaml", "-json")
	var doc struct {
		OK    bool `json:"ok"`
		Clips []struct {
			Name    string `json:"name"`
			Caption *struct {
				Key     string `json:"key"`
				Derived bool   `json:"derived"`
			} `json:"caption"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || code != clicore.ExitOK || !doc.OK || len(doc.Clips) != 3 {
		t.Fatalf("exit %d, %v: %s", code, err, stdout)
	}
	for _, c := range doc.Clips {
		if c.Caption == nil || c.Caption.Derived != (c.Name == "door_creak") {
			t.Errorf("%s caption %+v", c.Name, c.Caption)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "audiopack", "raw", "-o", "audio/sfx", "-captions-wpm", "180"); code != clicore.ExitUsage || !strings.Contains(stderr, "-captions-wpm needs -captions") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
