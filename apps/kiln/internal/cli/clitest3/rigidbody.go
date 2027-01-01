package clitest3

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const RigidDropScene = `version: 4
name: Drop
layers:
  - name: main
    objects:
      - id: floor
        "y": -0.1
        scaleX: 4
        scaleY: 0.2
        scaleZ: 4
        mesh: box
      - id: crate
        "y": 2
        rotX: 0.3
        rotZ: 0.2
        mesh: box
`

func RigidClip(t *testing.T, path, name string) (*gltf.Document, *gltf.Animation) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range doc.Animations {
		if doc.Animations[i].Name == name {
			return doc, &doc.Animations[i]
		}
	}
	t.Fatalf("%s has no clip %q", path, name)
	return nil, nil
}

func WriteRigidBodies(t *testing.T, dir, content string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, "bodies-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return f.Name()
}
