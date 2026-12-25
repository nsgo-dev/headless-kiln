package scenecore6

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// moStripsGLB is a .glb with one 16-bit index view for each of strips, the triangles of a strip that long.
func moStripsGLB(strips ...int) []byte {
	var bin []byte
	var views, accessors, prims []string
	for i, tris := range strips {
		views = append(views, fmt.Sprintf(`{"buffer":0,"byteOffset":%d,"byteLength":%d}`, len(bin), 6*tris))
		accessors = append(accessors, fmt.Sprintf(`{"bufferView":%d,"componentType":5123,"count":%d,"type":"SCALAR"}`, i, 3*tris))
		prims = append(prims, fmt.Sprintf(`{"attributes":{},"indices":%d}`, i))
		for k := range tris {
			a, b := k, k+1
			if k%2 == 1 {
				a, b = b, a
			}
			for _, v := range []int{a, b, k + 2} {
				bin = binary.LittleEndian.AppendUint16(bin, uint16(v))
			}
		}
	}
	return scenecore1.PackGLB([]byte(fmt.Sprintf(`{"asset":{"version":"2.0"},"buffers":[{"byteLength":%d}],"bufferViews":[%s],"accessors":[%s],"meshes":[{"primitives":[%s]}]}`,
		len(bin), strings.Join(views, ","), strings.Join(accessors, ","), strings.Join(prims, ","))), bin)
}

// TestMeshoptCompressGLBCountsJSON checks that a buffer view stays uncompressed when its stream saves fewer bytes than the extension adds to the JSON, though the stream itself is smaller.
func TestMeshoptCompressGLBCountsJSON(t *testing.T) {
	// Two index views of triangles: 3600 bytes, and 48, which the triangle codec also shrinks.
	glb := moStripsGLB(600, 8)
	for _, khr := range []bool{false, true} {
		out, rep, err := MeshoptCompressGLB(glb, khr)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Triangles != 1 || rep.Stored != 1 || len(out) >= len(glb) {
			t.Fatalf("khr %v: %d -> %d bytes, report %+v", khr, len(glb), len(out), rep)
		}
		var doc struct {
			BufferViews []struct {
				Buffer, ByteLength int
				Extensions         map[string]json.RawMessage
			}
		}
		if err := json.Unmarshal(out[20:20+binary.LittleEndian.Uint32(out[12:])], &doc); err != nil {
			t.Fatal(err)
		}
		if v := doc.BufferViews; v[0].Buffer != 1 || v[0].Extensions[rep.Extension] == nil || v[1].Buffer != 0 || v[1].ByteLength != 48 || v[1].Extensions != nil {
			t.Fatalf("khr %v: buffer views %+v", khr, v)
		}
	}
}

// TestMeshoptCompressGLBNeverGrows checks that a file comes back as it was, without the extension, until compressing its view saves more than the fallback buffer and the extension lists take.
func TestMeshoptCompressGLBNeverGrows(t *testing.T) {
	for _, khr := range []bool{false, true} {
		compressed := 0
		for tris := 1; tris <= 150; tris++ {
			glb := moStripsGLB(tris)
			out, rep, err := MeshoptCompressGLB(glb, khr)
			if err != nil {
				t.Fatal(err)
			}
			if rep.BytesBefore != len(glb) || rep.BytesAfter != len(out) {
				t.Fatalf("khr %v, %d triangles: %d -> %d bytes, report %+v", khr, tris, len(glb), len(out), rep)
			}
			if rep.Extension == "" {
				if !bytes.Equal(out, glb) || rep.Triangles != 0 || rep.Stored != 1 {
					t.Fatalf("khr %v, %d triangles: changed without the extension, report %+v", khr, tris, rep)
				}
				continue
			}
			compressed++
			if len(out) >= len(glb) || rep.Triangles != 1 {
				t.Fatalf("khr %v, %d triangles: %d -> %d bytes, report %+v", khr, tris, len(glb), len(out), rep)
			}
		}
		if compressed == 0 || compressed == 150 {
			t.Fatalf("khr %v: %d of 150 files compressed, want some", khr, compressed)
		}
	}
}
