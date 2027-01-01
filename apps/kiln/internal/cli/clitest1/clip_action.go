package clitest1

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// clipEvents loads the rig in dir and returns the events NSGo Game reads from its clip name.
func ClipEvents(t *testing.T, dir, name string) []anim3d.ClipEvent {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range doc.Animations {
		if a.Name == name {
			c, err := anim3d.ClipFromGLTF(doc, i)
			if err != nil {
				t.Fatal(err)
			}
			return c.Events
		}
	}
	t.Fatalf("rig has no clip %q", name)
	return nil
}
