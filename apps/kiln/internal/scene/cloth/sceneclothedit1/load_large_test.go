package sceneclothedit1

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestLoadLargeModel loads a model whose primitives share one list of vertices and decode to more than NSGo Game's default limit.
func TestLoadLargeModel(t *testing.T) {
	const vertices, primitives = 1 << 20, 12
	if vertices*primitives*12 <= gltf.DefaultMaxDecodedBytes {
		t.Fatal("the model is within the default limit")
	}
	bin := make([]byte, vertices*12+12)
	binary.LittleEndian.PutUint32(bin[12:], 0x3f800000)
	binary.LittleEndian.PutUint32(bin[28:], 0x3f800000)
	binary.LittleEndian.PutUint32(bin[vertices*12+4:], 1)
	binary.LittleEndian.PutUint32(bin[vertices*12+8:], 2)
	doc := fmt.Sprintf(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],"buffers":[{"byteLength":%d}],"bufferViews":[{"buffer":0,"byteLength":%d},{"buffer":0,"byteOffset":%d,"byteLength":12}],"accessors":[{"bufferView":0,"componentType":5126,"count":%d,"type":"VEC3","min":[0,0,0],"max":[1,1,0]},{"bufferView":1,"componentType":5125,"count":3,"type":"SCALAR"}],"meshes":[{"primitives":[%s]}]}`,
		len(bin), vertices*12, vertices*12, vertices, strings.TrimSuffix(strings.Repeat(`{"attributes":{"POSITION":0},"indices":1},`, primitives), ","))
	doc += strings.Repeat(" ", -len(doc)&3)
	var glb []byte
	for _, v := range []uint32{0x46546C67, 2, uint32(28 + len(doc) + len(bin)), uint32(len(doc)), 0x4E4F534A} {
		glb = binary.LittleEndian.AppendUint32(glb, v)
	}
	glb = append(glb, doc...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	if _, err := gltf.Load(glb, nil); err == nil {
		t.Fatal("NSGo Game loads the model within its default limit")
	}
	scene := "version: 4\nname: Large\nlayers:\n  - name: main\n    objects:\n      - {id: large, model: large.glb}\n"
	if _, ds, err := LoadBytes("large.scene.yaml", []byte(scene), scenecore2.LoadOptions{FS: fstest.MapFS{"large.glb": {Data: glb}}}); err != nil {
		t.Fatalf("%v %v", err, ds)
	}
}
