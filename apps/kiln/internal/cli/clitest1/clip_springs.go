package clitest1

import (
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// loadDoc loads the glTF document at path.
func LoadDoc(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return doc
}

// keyedNodes returns the names of the nodes the named animation of doc turns.
func KeyedNodes(t *testing.T, doc *gltf.Document, name string) []string {
	t.Helper()
	i := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("no animation %q", name)
	}
	var out []string
	for _, ch := range doc.Animations[i].Channels {
		if ch.Path == gltf.PathRotation && ch.TargetNode >= 0 {
			out = append(out, doc.Nodes[ch.TargetNode].Name)
		}
	}
	return out
}
