package clitest1

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// cevrEvents returns the clip events NSGo Game reads from clip in path, by name.
func CevrEvents(t *testing.T, path, clip string) map[string][]float64 {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	ai := -1
	for i, a := range doc.Animations {
		if a.Name == clip {
			ai = i
		}
	}
	if ai < 0 {
		t.Fatalf("%s has no clip %q", path, clip)
	}
	c, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]float64{}
	for _, e := range c.Events {
		out[e.Name] = append(out[e.Name], float64(e.Time))
	}
	return out
}

func CevrNear(t *testing.T, what string, got []float64, want ...float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-4 {
			t.Fatalf("%s: got %v, want %v", what, got, want)
		}
	}
}
