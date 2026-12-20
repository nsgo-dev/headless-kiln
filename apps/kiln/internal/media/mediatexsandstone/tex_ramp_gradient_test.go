package mediatexsandstone

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func trmpGradientOpts(t *testing.T, stops string, gamma float64, smooth bool) TexRampOptions {
	t.Helper()
	o := DefaultTexRampOptions()
	s, err := ParseTexRampStops(stops)
	if err != nil {
		t.Fatal(err)
	}
	o.Stops, o.Gamma, o.Smooth = s, gamma, smooth
	return o
}

// TestTexRampGradientStops writes a plain ramp stop for stop, alpha and hard edges included, and NSGo Game's Gradient.At matches the ramp within a level.
func TestTexRampGradientStops(t *testing.T) {
	g, rep, err := TexRampGradient("fire", trmpGradientOpts(t, "#000000:0,#ff4000:0.4,#ffd080:0.4,#ffffff80:1", 1, false))
	if err != nil {
		t.Fatal(err)
	}
	want := []resource.GradientStop{{Offset: 0, Color: "#000000"}, {Offset: 0.4, Color: "#ff4000"}, {Offset: 0.4, Color: "#ffd080"}, {Offset: 1, Color: "#ffffff80"}}
	if len(g.Stops) != len(want) {
		t.Fatalf("stops %+v", g.Stops)
	}
	for i := range want {
		if g.Stops[i] != want[i] {
			t.Errorf("stop %d %+v, want %+v", i, g.Stops[i], want[i])
		}
	}
	if !rep.Exact || rep.Resampled != "" || rep.Stops != 4 || rep.MaxError > 1 {
		t.Errorf("report %+v", rep)
	}
	if c := g.At(1); trmpFromCore(c).A != 0x80 {
		t.Errorf("end alpha %08x", uint32(c))
	}
}

// TestTexRampGradientResamples splits the spans a gamma falloff or smoothstep bends into extra stops, within a level of the ramp at every sample.
func TestTexRampGradientResamples(t *testing.T) {
	for _, tc := range []struct {
		gamma  float64
		smooth bool
	}{{2.2, false}, {1, true}, {0.5, true}} {
		_, rep, err := TexRampGradient("glow", trmpGradientOpts(t, "#102040,#ff8000:0.3,#ffffff00", tc.gamma, tc.smooth))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("gamma %g smooth %v: %+v", tc.gamma, tc.smooth, rep)
		if rep.Exact || rep.Resampled == "" || rep.Stops <= 3 || rep.Stops > 200 || rep.MaxError > 2 {
			t.Errorf("gamma %g smooth %v: report %+v", tc.gamma, tc.smooth, rep)
		}
	}
	o := DefaultTexRampOptions()
	o.Type = TexRampChecker
	if _, _, err := TexRampGradient("c", o); err == nil {
		t.Error("a checker texture was written as a gradient")
	}
}

// TestWriteTexRampGradient writes a file NSGo Game parses back and re-encodes to the same bytes, the same every run, named after the file.
func TestWriteTexRampGradient(t *testing.T) {
	dir := t.TempDir()
	var files [2][]byte
	for i := range files {
		path := filepath.Join(dir, string(rune('a'+i)), "sky.gradient.yaml")
		rep, err := WriteTexRampGradient(path, trmpGradientOpts(t, "#203060,#f0a040:0.6,#ffffff", 1.6, true))
		if err != nil {
			t.Fatal(err)
		}
		if rep.File != path {
			t.Errorf("file %s", rep.File)
		}
		if files[i], err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("the gradient file differs between runs")
	}
	g, err := resource.ParseAs[*resource.Gradient](files[0])
	if err != nil || g.Name != "sky" {
		t.Fatalf("parse: %v\n%s", err, files[0])
	}
	if again, err := resource.Encode(g); err != nil || !bytes.Equal(again, files[0]) {
		t.Errorf("re-encode differs (%v)", err)
	}
	if _, err := WriteTexRampGradient(filepath.Join(dir, "sky.yaml"), DefaultTexRampOptions()); err == nil {
		t.Error("a path without .gradient.yaml was accepted")
	}
}
