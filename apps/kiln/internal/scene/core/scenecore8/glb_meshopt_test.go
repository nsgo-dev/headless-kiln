package scenecore8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// moTestGLB writes a 20 x 20 quad grid as a triangle list and its columns as a line list, both with 16-bit indices, and an embedded image.
func moTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accs []map[string]any
	view := func(raw []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(raw)})
		bin = append(bin, raw...)
		return len(views) - 1
	}
	add := func(raw []byte, ct int, typ string, count int) int {
		accs = append(accs, map[string]any{"bufferView": view(raw), "componentType": ct, "count": count, "type": typ})
		return len(accs) - 1
	}
	const n = 21
	var pos, nrm, uv, tris, lines []byte
	f32 := func(b []byte, vals ...float32) []byte {
		for _, v := range vals {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		return b
	}
	for y := range n {
		for x := range n {
			fx, fy := float32(x)/(n-1), float32(y)/(n-1)
			pos = f32(pos, fx, float32(math.Sin(float64(fx*3)))*0.2, fy)
			nrm = f32(nrm, 0, 1, 0)
			uv = f32(uv, fx, fy)
		}
	}
	for y := range n - 1 {
		for x := range n - 1 {
			a := uint16(y*n + x)
			for _, i := range []uint16{a, a + n, a + 1, a + 1, a + n, a + n + 1} {
				tris = binary.LittleEndian.AppendUint16(tris, i)
			}
		}
		for x := range n {
			lines = binary.LittleEndian.AppendUint16(lines, uint16(y*n+x))
			lines = binary.LittleEndian.AppendUint16(lines, uint16(y*n+n+x))
		}
	}
	p, nm, tc := add(pos, 5126, "VEC3", n*n), add(nrm, 5126, "VEC3", n*n), add(uv, 5126, "VEC2", n*n)
	ti, li := add(tris, 5123, "SCALAR", len(tris)/2), add(lines, 5123, "SCALAR", len(lines)/2)
	img := view(bytes.Repeat([]byte("not a png "), 50))
	attrs := map[string]int{"POSITION": p, "NORMAL": nm, "TEXCOORD_0": tc}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "grid", "mesh": 0}},
		"meshes": []any{map[string]any{"name": "grid", "primitives": []any{
			map[string]any{"attributes": attrs, "indices": ti},
			map[string]any{"attributes": attrs, "indices": li, "mode": 1},
		}}},
		"images":      []any{map[string]any{"bufferView": img, "mimeType": "image/png"}},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin)
}

func TestMeshoptCompressGLB(t *testing.T) {
	in := moTestGLB(t)
	out, rep, err := scenecore6.MeshoptCompressGLB(in, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Extension != scenecore2.ExtMeshoptEXT || rep.Attributes != 3 || rep.Triangles != 1 || rep.Indices != 1 || rep.Stored != 1 || rep.BytesBefore != len(in) || rep.BytesAfter != len(out) || len(out) >= len(in) {
		t.Fatalf("report %+v", rep)
	}
	again, _, _ := scenecore6.MeshoptCompressGLB(in, false)
	if !bytes.Equal(out, again) {
		t.Fatal("two runs differ")
	}
	var doc struct {
		ExtensionsRequired []string `json:"extensionsRequired"`
		Buffers            []struct {
			URI        string `json:"uri"`
			ByteLength int    `json:"byteLength"`
			Extensions map[string]struct {
				Fallback bool `json:"fallback"`
			} `json:"extensions"`
		} `json:"buffers"`
	}
	jLen := binary.LittleEndian.Uint32(out[12:16])
	if err := json.Unmarshal(out[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Buffers) != 2 || doc.Buffers[1].URI != "" || !doc.Buffers[1].Extensions[scenecore2.ExtMeshoptEXT].Fallback || !slices.Contains(doc.ExtensionsRequired, scenecore2.ExtMeshoptEXT) {
		t.Fatalf("buffers %+v, extensionsRequired %v", doc.Buffers, doc.ExtensionsRequired)
	}
	want, err := gltf.Load(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load compressed: %v", err)
	}
	for pi, w := range want.Meshes[0].Primitives {
		g := got.Meshes[0].Primitives[pi]
		if !slices.Equal(w.Positions, g.Positions) || !slices.Equal(w.Normals, g.Normals) || !slices.Equal(w.TexCoords0, g.TexCoords0) || len(w.Indices) != len(g.Indices) {
			t.Fatalf("primitive %d differs after compression", pi)
		}
	}
	// The line list keeps its indices exactly; the triangle codec may rotate triangles.
	if !slices.Equal(want.Meshes[0].Primitives[1].Indices, got.Meshes[0].Primitives[1].Indices) {
		t.Fatal("line indices differ")
	}
	wi, gi := want.Meshes[0].Primitives[0].Indices, got.Meshes[0].Primitives[0].Indices
	for i := 0; i < len(wi); i += 3 {
		a, b, c := wi[i], wi[i+1], wi[i+2]
		x, y, z := gi[i], gi[i+1], gi[i+2]
		if !(x == a && y == b && z == c || x == b && y == c && z == a || x == c && y == a && z == b) {
			t.Fatalf("triangle %d is %d %d %d, want a rotation of %d %d %d", i/3, x, y, z, a, b, c)
		}
	}
	if wb, err := want.ImageBytes(0); err != nil {
		t.Fatal(err)
	} else if gb, err := got.ImageBytes(0); err != nil || !bytes.Equal(wb, gb) {
		t.Fatalf("image bytes differ: %v", err)
	}
	if small := qzTestGLB(t); func() bool {
		o, r, err := scenecore6.MeshoptCompressGLB(small, false)
		return err != nil || !bytes.Equal(o, small) || r.Stored != 6
	}() {
		t.Fatal("a model whose views do not shrink changed")
	}

	if _, _, err := scenecore6.MeshoptCompressGLB(out, true); err == nil || !strings.Contains(err.Error(), "already uses "+scenecore2.ExtMeshoptEXT) {
		t.Fatalf("compressing twice: %v", err)
	}
	empty := scenecore1.PackGLB([]byte(`{"asset":{"version":"2.0"}}`), nil)
	if same, _, err := scenecore6.MeshoptCompressGLB(empty, false); err != nil || !bytes.Equal(same, empty) {
		t.Fatalf("a model without buffers changed: %v", err)
	}
}
