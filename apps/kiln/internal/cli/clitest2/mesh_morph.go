package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func LoadGLBDoc(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
