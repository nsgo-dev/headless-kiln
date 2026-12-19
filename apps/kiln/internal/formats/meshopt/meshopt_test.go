package meshopt

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// decode runs stream through NSGo Game's glTF loader, the round-trip oracle: a document whose one bufferView is compressed into a fallback buffer.
func decode(t *testing.T, ext, mode, filter string, stride, count int, stream []byte) []byte {
	t.Helper()
	view := map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(stream), "byteStride": stride, "count": count, "mode": mode}
	if filter != "" {
		view["filter"] = filter
	}
	doc := map[string]any{
		"asset":              map[string]any{"version": "2.0"},
		"extensionsUsed":     []string{ext},
		"extensionsRequired": []string{ext},
		"buffers": []any{
			map[string]any{"byteLength": len(stream), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(stream)},
			map[string]any{"byteLength": stride * count, "extensions": map[string]any{ext: map[string]any{"fallback": true}}},
		},
		"bufferViews": []any{map[string]any{"buffer": 1, "byteLength": stride * count, "extensions": map[string]any{ext: view}}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := gltf.Load(js, nil)
	if err != nil {
		t.Fatalf("%s %s %s stride %d count %d: %v", ext, mode, filter, stride, count, err)
	}
	return d.Buffers[1].Data[:stride*count]
}

const (
	extEXT = "EXT_meshopt_compression"
	extKHR = "KHR_meshopt_compression"
)

// smoothVertices is mesh-like data: count elements of stride bytes holding a float32 grid surface with per-element attributes that change slowly, as positions, normals and UVs do.
func smoothVertices(count, stride int) []byte {
	out := make([]byte, count*stride)
	for i := 0; i < count; i++ {
		u, v := float64(i%37)/36, float64(i/37)/36
		vals := []float64{math.Cos(u * math.Pi), math.Sin(v * 2), u * v, u, v, 1 - u, math.Sin(u + v), 0.5}
		for k := 0; k < stride/4; k++ {
			binary.LittleEndian.PutUint32(out[i*stride+4*k:], math.Float32bits(float32(vals[k%len(vals)]*float64(1+k/len(vals)))))
		}
	}
	return out
}

func TestVertexBufferRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, version := range []int{0, 1} {
		ext := extEXT
		if version == 1 {
			ext = extKHR
		}
		for _, stride := range []int{4, 8, 12, 16, 20, 32, 64, 256} {
			for _, count := range []int{1, 2, 15, 16, 17, 255, 256, 257, 1000} {
				random := make([]byte, count*stride)
				for i := range random {
					random[i] = byte(rng.Uint32())
				}
				sparse := make([]byte, count*stride)
				for i := range sparse {
					if rng.IntN(8) == 0 {
						sparse[i] = byte(rng.IntN(5))
					}
				}
				for name, data := range map[string][]byte{"random": random, "sparse": sparse, "smooth": smoothVertices(count, stride)} {
					stream := EncodeVertexBuffer(data, count, stride, version)
					if got := decode(t, ext, "ATTRIBUTES", "", stride, count, stream); string(got) != string(data) {
						t.Fatalf("version %d %s stride %d count %d: decoded data differs", version, name, stride, count)
					}
				}
			}
		}
	}
}

func TestVertexBufferCompresses(t *testing.T) {
	data := smoothVertices(4096, 32)
	for _, version := range []int{0, 1} {
		if n := len(EncodeVertexBuffer(data, 4096, 32, version)); n >= len(data)*3/4 {
			t.Fatalf("version %d: %d bytes from %d, want under 3/4", version, n, len(data))
		}
	}
}

// gridTriangles is a w x h quad grid in row order, the index layout of a real mesh.
func gridTriangles(w, h int) []uint32 {
	var out []uint32
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint32(y*(w+1) + x)
			b, c, d := a+1, a+uint32(w+1), a+uint32(w+2)
			out = append(out, a, c, b, b, c, d)
		}
	}
	return out
}

func indexBytes(indices []uint32, size int) []byte {
	out := make([]byte, len(indices)*size)
	for i, v := range indices {
		if size == 2 {
			binary.LittleEndian.PutUint16(out[2*i:], uint16(v))
		} else {
			binary.LittleEndian.PutUint32(out[4*i:], v)
		}
	}
	return out
}

func readIndices(b []byte, size int) []uint32 {
	out := make([]uint32, len(b)/size)
	for i := range out {
		if size == 2 {
			out[i] = uint32(binary.LittleEndian.Uint16(b[2*i:]))
		} else {
			out[i] = binary.LittleEndian.Uint32(b[4*i:])
		}
	}
	return out
}

func triangleLists() map[string][]uint32 {
	rng := rand.New(rand.NewPCG(3, 4))
	random := make([]uint32, 3*500)
	for i := range random {
		random[i] = uint32(rng.IntN(300))
	}
	wide := make([]uint32, 3*200)
	for i := range wide {
		wide[i] = uint32(rng.IntN(1 << 20))
	}
	grid := gridTriangles(40, 30)
	// A second grid restarting at 0, 1, 2 exercises the reset code, and degenerate triangles the free-index paths.
	restart := append(append([]uint32{0, 1, 2}, gridTriangles(5, 5)...), []uint32{0, 1, 2, 7, 7, 7, 9, 8, 9}...)
	strip := []uint32{}
	for i := uint32(0); i < 100; i++ {
		strip = append(strip, i, i+1, i+2)
	}
	return map[string][]uint32{"random": random, "wide": wide, "grid": grid, "restart": append(grid[:60:60], restart...), "strip": strip, "one": {5, 9, 2}}
}

func TestIndexBufferRoundTrip(t *testing.T) {
	for name, tris := range triangleLists() {
		for _, size := range []int{2, 4} {
			if name == "wide" && size == 2 {
				continue
			}
			stream := EncodeIndexBuffer(tris)
			for _, ext := range []string{extEXT, extKHR} {
				got := readIndices(decode(t, ext, "TRIANGLES", "", size, len(tris), stream), size)
				for i := 0; i < len(tris); i += 3 {
					a, b, c := tris[i], tris[i+1], tris[i+2]
					x, y, z := got[i], got[i+1], got[i+2]
					if !(x == a && y == b && z == c || x == b && y == c && z == a || x == c && y == a && z == b) {
						t.Fatalf("%s size %d: triangle %d is %d %d %d, want a rotation of %d %d %d", name, size, i/3, x, y, z, a, b, c)
					}
				}
			}
		}
	}
}

func TestIndexSequenceRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	lists := triangleLists()
	jumpy := make([]uint32, 777)
	for i := range jumpy {
		jumpy[i] = uint32(rng.IntN(70000))
	}
	lists["jumpy"] = jumpy
	lists["lines"] = []uint32{0, 1, 1, 2, 2, 3, 100, 101, 3, 0}
	for name, indices := range lists {
		for _, size := range []int{2, 4} {
			if (name == "wide" || name == "jumpy") && size == 2 {
				continue
			}
			want := indexBytes(indices, size)
			if got := decode(t, extEXT, "INDICES", "", size, len(indices), EncodeIndexSequence(indices)); string(got) != string(want) {
				t.Fatalf("%s size %d: decoded indices differ", name, size)
			}
		}
	}
}

func unitVectors(n int, rng *rand.Rand) []float32 {
	out := make([]float32, 4*n)
	for i := 0; i < n; i++ {
		x, y, z := rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()
		l := math.Sqrt(x*x + y*y + z*z)
		w := 1.0
		if i%2 == 1 {
			w = -1
		}
		out[4*i], out[4*i+1], out[4*i+2], out[4*i+3] = float32(x/l), float32(y/l), float32(z/l), float32(w)
	}
	// Axis-aligned vectors, the octahedron's corners and edges.
	copy(out, []float32{0, 0, 1, 1, 0, 0, -1, 1, 1, 0, 0, 1, 0, -1, 0, 1})
	return out
}

func component(b []byte, i, stride int) float64 {
	if stride == 4 {
		return float64(int8(b[i]))
	}
	return float64(int16(binary.LittleEndian.Uint16(b[2*i:])))
}

func TestFilterOctRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	const n = 300
	vecs := unitVectors(n, rng)
	for _, c := range []struct{ stride, bits int }{{4, 8}, {8, 16}, {8, 12}} {
		enc := make([]byte, n*c.stride)
		EncodeFilterOct(enc, n, c.stride, c.bits, vecs)
		got := decode(t, extEXT, "ATTRIBUTES", "OCTAHEDRAL", c.stride, n, EncodeVertexBuffer(enc, n, c.stride, 0))
		maxV := 127.0
		if c.stride == 8 {
			maxV = 32767
		}
		tol := 2.5 / float64(int(1)<<(c.bits-1)-1)
		for i := 0; i < n; i++ {
			e := got[i*c.stride:]
			for k := 0; k < 3; k++ {
				if d := math.Abs(component(e, k, c.stride)/maxV - float64(vecs[4*i+k])); d > tol {
					t.Fatalf("stride %d bits %d: vector %d component %d off by %g (tolerance %g)", c.stride, c.bits, i, k, d, tol)
				}
			}
			if w := component(e, 3, c.stride) / maxV; w != float64(vecs[4*i+3]) {
				t.Fatalf("stride %d: vector %d w is %g, want %g", c.stride, i, w, vecs[4*i+3])
			}
		}
	}
}

func TestFilterQuatRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	const n = 300
	quats := unitVectors(n, rng)
	for i := 0; i < n; i++ {
		w := rng.Float64()*2 - 1
		s := float32(math.Sqrt(1 - w*w))
		quats[4*i], quats[4*i+1], quats[4*i+2], quats[4*i+3] = quats[4*i]*s, quats[4*i+1]*s, quats[4*i+2]*s, float32(w)
	}
	copy(quats, []float32{0, 0, 0, 1, 0, 0, 0, -1, 1, 0, 0, 0})
	for _, bits := range []int{16, 12} {
		enc := make([]byte, n*8)
		EncodeFilterQuat(enc, n, 8, bits, quats)
		got := decode(t, extEXT, "ATTRIBUTES", "QUATERNION", 8, n, EncodeVertexBuffer(enc, n, 8, 0))
		tol := 3 / float64(int(1)<<(bits-1)-1)
		for i := 0; i < n; i++ {
			var dot float64
			for k := 0; k < 4; k++ {
				dot += component(got[8*i:], k, 8) / 32767 * float64(quats[4*i+k])
			}
			if math.Abs(dot) < 1-tol {
				t.Fatalf("bits %d: quaternion %d decodes with |dot| %g", bits, i, math.Abs(dot))
			}
		}
	}
}

func TestFilterExpRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	const n, stride = 200, 12
	vals := make([]float32, n*stride/4)
	for i := range vals {
		vals[i] = float32(rng.NormFloat64() * math.Pow(10, float64(rng.IntN(7)-3)))
	}
	vals[0], vals[1] = 0, -0.0
	for _, mode := range []ExpMode{ExpSeparate, ExpSharedVector, ExpSharedComponent, ExpClamped} {
		for _, bits := range []int{24, 15} {
			enc := make([]byte, n*stride)
			EncodeFilterExp(enc, n, stride, bits, vals, mode)
			got := decode(t, extEXT, "ATTRIBUTES", "EXPONENTIAL", stride, n, EncodeVertexBuffer(enc, n, stride, 0))
			for i, want := range vals {
				g := math.Float32frombits(binary.LittleEndian.Uint32(got[4*i:]))
				// The error is half a step of the exponent the mode chose; bound it by the element's largest magnitude.
				var scale float64
				switch mode {
				case ExpSeparate:
					scale = math.Abs(float64(want))
				case ExpClamped:
					scale = max(1, math.Abs(float64(want)))
				case ExpSharedVector:
					e := i / (stride / 4) * (stride / 4)
					for _, v := range vals[e : e+stride/4] {
						scale = max(scale, math.Abs(float64(v)))
					}
				case ExpSharedComponent:
					for j := i % (stride / 4); j < len(vals); j += stride / 4 {
						scale = max(scale, math.Abs(float64(vals[j])))
					}
				}
				if d := math.Abs(float64(g) - float64(want)); d > scale*math.Pow(2, float64(2-bits)) {
					t.Fatalf("mode %d bits %d: value %d decodes as %g, want %g", mode, bits, i, g, want)
				}
			}
		}
	}
}

func TestFilterColorRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 14))
	const n = 300
	cols := make([]float32, 4*n)
	for i := range cols {
		cols[i] = rng.Float32()
	}
	copy(cols, []float32{0, 0, 0, 0, 1, 1, 1, 1, 1, 0, 0, 1})
	for _, c := range []struct{ stride, bits int }{{4, 8}, {8, 16}, {8, 10}} {
		enc := make([]byte, n*c.stride)
		EncodeFilterColor(enc, n, c.stride, c.bits, cols)
		got := decode(t, extKHR, "ATTRIBUTES", "COLOR", c.stride, n, EncodeVertexBuffer(enc, n, c.stride, 1))
		maxV := 255.0
		if c.stride == 8 {
			maxV = 65535
		}
		tol := 2.5 / float64(int(1)<<(c.bits-1))
		for i := 0; i < n; i++ {
			for k := 0; k < 4; k++ {
				var v float64
				if c.stride == 4 {
					v = float64(got[i*4+k])
				} else {
					v = float64(binary.LittleEndian.Uint16(got[i*8+2*k:]))
				}
				if d := math.Abs(v/maxV - float64(cols[4*i+k])); d > tol {
					t.Fatalf("stride %d bits %d: color %d channel %d off by %g", c.stride, c.bits, i, k, d)
				}
			}
		}
	}
}

// TestEncodersGolden pins the bytes every encoder writes for fixed inputs, so that output drifting between architectures fails CI.
func TestEncodersGolden(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 16))
	h := sha256.New()
	write := func(name string, b []byte) {
		fmt.Fprintf(h, "%s:%d:", name, len(b))
		h.Write(b)
	}
	verts := smoothVertices(600, 32)
	write("vertex0", EncodeVertexBuffer(verts, 600, 32, 0))
	write("vertex1", EncodeVertexBuffer(verts, 600, 32, 1))
	tris := gridTriangles(20, 20)
	write("triangles", EncodeIndexBuffer(tris))
	write("indices", EncodeIndexSequence(tris))
	vecs := unitVectors(200, rng)
	oct := make([]byte, 200*8)
	EncodeFilterOct(oct, 200, 8, 16, vecs)
	write("oct", oct)
	quat := make([]byte, 200*8)
	EncodeFilterQuat(quat, 200, 8, 12, vecs)
	write("quat", quat)
	floats := make([]float32, 300)
	for i := range floats {
		floats[i] = float32(rng.NormFloat64() * 37.5)
	}
	exp := make([]byte, 300*4)
	EncodeFilterExp(exp, 100, 12, 15, floats, ExpSharedVector)
	write("exp", exp)
	col := make([]byte, 75*8)
	EncodeFilterColor(col, 75, 8, 12, floats[:300])
	write("color", col)
	const want = "ca5660362136d3f96b38bbca51b1988a04ae62f7e2d530efa83ad70e5e59a9ef"
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Fatalf("encoder output hash %s, want %s", got, want)
	}
}

func TestEncodeDeterministic(t *testing.T) {
	data := smoothVertices(1000, 16)
	a, b := EncodeVertexBuffer(data, 1000, 16, 1), EncodeVertexBuffer(data, 1000, 16, 1)
	if string(a) != string(b) {
		t.Fatal("two encodings of the same data differ")
	}
}
