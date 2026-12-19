package clitest3

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// glbDocJSON returns the JSON chunk of the binary glTF at path.
func GlbDocJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 20 {
		t.Fatalf("%s is not a binary glTF", path)
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func GltfNodeWorld(t *testing.T, doc *gltf.Document, name string) math3d.Vec3 {
	t.Helper()
	for _, n := range doc.Nodes {
		if n.Name == name {
			return n.WorldMatrix.TransformPoint(math3d.Vec3{})
		}
	}
	t.Fatalf("no node %s", name)
	return math3d.Vec3{}
}
