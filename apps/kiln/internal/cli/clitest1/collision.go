package clitest1

import (
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// loadGLTF reads path with NSGo Game's glTF loader.
func LoadGLTF(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load %s: %v", path, err)
	}
	return doc
}
