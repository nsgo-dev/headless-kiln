package gltfvalidate

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	stdimage "image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

type (
	M = map[string]any
	A = []any
)

// fixture builds a small glTF asset in memory: a JSON document and the bytes of its one buffer. base returns one that validates without a single message, which each test then breaks in one place.
type fixture struct {
	doc M
	bin []byte
}

func f32s(v ...float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

func u16s(v ...uint16) []byte {
	b := make([]byte, 2*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint16(b[2*i:], x)
	}
	return b
}

func (f *fixture) list(key string) A {
	if a, ok := f.doc[key].(A); ok {
		return a
	}
	return nil
}

func (f *fixture) push(key string, v any) int {
	a := append(f.list(key), v)
	f.doc[key] = a
	return len(a) - 1
}

func (f *fixture) at(key string, i int) M { return f.list(key)[i].(M) }

// view appends data to the buffer, 4-byte aligned, and adds a buffer view over it; target and stride are left out when zero.
func (f *fixture) view(data []byte, target, stride int) int {
	for len(f.bin)%4 != 0 {
		f.bin = append(f.bin, 0)
	}
	bv := M{"buffer": 0, "byteOffset": len(f.bin), "byteLength": len(data)}
	if target != 0 {
		bv["target"] = target
	}
	if stride != 0 {
		bv["byteStride"] = stride
	}
	f.bin = append(f.bin, data...)
	return f.push("bufferViews", bv)
}

func (f *fixture) accessor(view, ct int, typ string, count int, extra M) int {
	a := M{"bufferView": view, "componentType": ct, "type": typ, "count": count}
	for k, v := range extra {
		a[k] = v
	}
	return f.push("accessors", a)
}

func (f *fixture) prim() M {
	return f.at("meshes", 0)["primitives"].(A)[0].(M)
}

func (f *fixture) attrs() M { return f.prim()["attributes"].(M) }

// vec3 adds a VEC3 float vertex attribute accessor in a view of its own.
func (f *fixture) vec3(v ...float32) int {
	return f.accessor(f.view(f32s(v...), targetArrayBuffer, 0), ctFloat, "VEC3", len(v)/3, nil)
}

// base is a triangle in a mesh a scene's node instances: positions on the three unit axes, so the position accessor also serves where a unit vector is needed.
func base() *fixture {
	f := &fixture{doc: M{"asset": M{"version": "2.0"}}}
	pos := f.accessor(f.view(f32s(1, 0, 0, 0, 1, 0, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC3", 3, M{"min": A{0, 0, 0}, "max": A{1, 1, 1}})
	idx := f.accessor(f.view(u16s(0, 1, 2), targetElementArrayBuffer, 0), ctUnsignedShort, "SCALAR", 3, nil)
	f.doc["meshes"] = A{M{"primitives": A{M{"attributes": M{"POSITION": pos}, "indices": idx}}}}
	f.doc["nodes"] = A{M{"mesh": 0}}
	f.doc["scenes"] = A{M{"nodes": A{0}}}
	f.doc["scene"] = 0
	return f
}

// skinned binds the triangle to a skin of two joints, node 1 and its child node 2, with one joint per vertex.
func skinned(f *fixture) *fixture {
	joints := f.accessor(f.view([]byte{0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}, targetArrayBuffer, 0), ctUnsignedByte, "VEC4", 3, nil)
	weights := f.accessor(f.view(f32s(1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0), targetArrayBuffer, 0), ctFloat, "VEC4", 3, nil)
	id := []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	ibm := f.accessor(f.view(f32s(append(append([]float32{}, id...), id...)...), 0, 0), ctFloat, "MAT4", 2, nil)
	f.attrs()["JOINTS_0"] = joints
	f.attrs()["WEIGHTS_0"] = weights
	f.at("nodes", 0)["skin"] = 0
	f.push("nodes", M{"children": A{2}})
	f.push("nodes", M{"translation": A{0, 1, 0}})
	f.doc["skins"] = A{M{"joints": A{1, 2}, "inverseBindMatrices": ibm}}
	f.at("scenes", 0)["nodes"] = A{0, 1}
	return f
}

// animated moves node 0 along a translation channel keyed at times.
func animated(f *fixture, times ...float32) *fixture {
	lo, hi := times[0], times[0]
	for _, t := range times {
		lo, hi = min(lo, t), max(hi, t)
	}
	in := f.accessor(f.view(f32s(times...), 0, 0), ctFloat, "SCALAR", len(times), M{"min": A{lo}, "max": A{hi}})
	vals := make([]float32, 3*(3*len(times)))
	out := f.accessor(f.view(f32s(vals...), 0, 0), ctFloat, "VEC3", len(times), nil)
	f.doc["animations"] = A{M{
		"channels": A{M{"sampler": 0, "target": M{"node": 0, "path": "translation"}}},
		"samplers": A{M{"input": in, "output": out}},
	}}
	return f
}

func pngBytes(w, h int) []byte {
	img := stdimage.NewNRGBA(stdimage.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}
	img.Set(0, 0, color.NRGBA{R: 10, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// textured gives the triangle two UV sets and a material whose base color is a PNG stored in a buffer view.
func textured(f *fixture, imageData []byte) *fixture {
	uv0 := f.accessor(f.view(f32s(0, 0, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC2", 3, nil)
	uv1 := f.accessor(f.view(f32s(0, 0, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC2", 3, nil)
	f.attrs()["TEXCOORD_0"] = uv0
	f.attrs()["TEXCOORD_1"] = uv1
	f.doc["images"] = A{M{"bufferView": f.view(imageData, 0, 0), "mimeType": "image/png"}}
	f.doc["samplers"] = A{M{"magFilter": 9729}}
	f.doc["textures"] = A{M{"source": 0, "sampler": 0}}
	f.doc["materials"] = A{M{"pbrMetallicRoughness": M{"baseColorTexture": M{"index": 0}}}}
	f.prim()["material"] = 0
	return f
}

// material gives the triangle a material.
func withMaterial(f *fixture, m M) *fixture {
	f.doc["materials"] = A{m}
	f.prim()["material"] = 0
	return f
}

func base64Std(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func (f *fixture) use(ext ...string) {
	for _, e := range ext {
		f.push("extensionsUsed", e)
	}
}

func (f *fixture) json(t testing.TB) []byte {
	b, err := json.Marshal(f.doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// glb serializes the fixture as a GLB, declaring buffers[0] as long as the buffer unless the document already declares it.
func (f *fixture) glb(t testing.TB) []byte {
	if len(f.bin) > 0 && f.doc["buffers"] == nil {
		f.doc["buffers"] = A{M{"byteLength": len(f.bin)}}
	}
	bin := append([]byte(nil), f.bin...)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	chunks := []glbChunk{{chunkJSON, padJSON(f.json(t))}}
	if len(bin) > 0 {
		chunks = append(chunks, glbChunk{chunkBIN, bin})
	}
	return assembleGLB(chunks...)
}

// gltf serializes the fixture as a .gltf whose buffer is a data URI.
func (f *fixture) gltf(t testing.TB) []byte {
	if f.doc["buffers"] == nil {
		f.doc["buffers"] = A{M{"byteLength": len(f.bin), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(f.bin)}}
	}
	return f.json(t)
}

type glbChunk struct {
	typ  uint32
	data []byte
}

func padJSON(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, ' ')
	}
	return b
}

// assembleGLB writes a GLB header and the chunks as given, without padding them.
func assembleGLB(chunks ...glbChunk) []byte {
	var out bytes.Buffer
	out.Write([]byte("glTF"))
	binary.Write(&out, binary.LittleEndian, uint32(2))
	binary.Write(&out, binary.LittleEndian, uint32(0))
	for _, c := range chunks {
		binary.Write(&out, binary.LittleEndian, uint32(len(c.data)))
		binary.Write(&out, binary.LittleEndian, c.typ)
		out.Write(c.data)
	}
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[8:], uint32(len(b)))
	return b
}

// assetOnly is the JSON chunk of an asset with nothing in it.
func assetOnly() []byte { return padJSON([]byte(`{"asset":{"version":"2.0"}}`)) }
