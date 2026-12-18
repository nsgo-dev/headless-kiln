package ply

import (
	"bytes"
	"strings"
	"testing"
)

// testHeader is a mesh of mixed scalar types and a face list.
func testHeader(f Format) Header {
	return Header{Format: f, Comments: []string{"made by a test"}, Elements: []Element{
		{Name: "vertex", Count: 3, Props: []Property{{Name: "x", Type: Float32}, {Name: "y", Type: Float64}, {Name: "z", Type: Float32}, {Name: "red", Type: Uint8}, {Name: "s", Type: Int16}, {Name: "id", Type: Uint32}}},
		{Name: "face", Count: 2, Props: []Property{{Name: "vertex_indices", Type: Int32, CountType: Uint8}, {Name: "flag", Type: Int8}}},
	}}
}

var testVerts = [][]float64{{0.5, -1.25, 3, 255, -7, 4000000000}, {1e-3, 2, -0.75, 0, 32767, 0}, {-2.5, 0.1, 9.5, 128, -32768, 1}}
var testFaces = [][]float64{{0, 1, 2}, {2, 1, 0, 1}}

func encode(t *testing.T, f Format) []byte {
	t.Helper()
	var buf bytes.Buffer
	err := Write(&buf, testHeader(f), func(e *Element, i int, row *Row) {
		if e.Name == "vertex" {
			copy(row.Values, testVerts[i])
			return
		}
		row.Lists[0] = testFaces[i]
		row.Values[1] = float64(-i)
	})
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRoundTrip(t *testing.T) {
	for _, f := range []Format{ASCII, BinaryLittleEndian, BinaryBigEndian} {
		t.Run(f.String(), func(t *testing.T) {
			data := encode(t, f)
			var verts, faces [][]float64
			var flags []float64
			h, err := Read(bytes.NewReader(data), func(e *Element, i int, row *Row) error {
				if e.Name == "vertex" {
					verts = append(verts, append([]float64(nil), row.Values...))
				} else {
					faces = append(faces, append([]float64(nil), row.Lists[0]...))
					flags = append(flags, row.Values[1])
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if h.Format != f || len(h.Comments) != 1 || h.Comments[0] != "made by a test" || len(h.Elements) != 2 || !h.Elements[1].Props[0].List() {
				t.Fatalf("header = %+v", h)
			}
			for i, v := range testVerts {
				for k, want := range v {
					got := verts[i][k]
					// x and z are float32 in the file.
					if (k == 0 || k == 2) && float32(got) == float32(want) {
						continue
					}
					if got != want {
						t.Errorf("vertex %d prop %d = %v, want %v", i, k, got, want)
					}
				}
			}
			for i, fc := range testFaces {
				if !equal(faces[i], fc) || flags[i] != float64(-i) {
					t.Errorf("face %d = %v flag %v, want %v flag %d", i, faces[i], flags[i], fc, -i)
				}
			}
		})
	}
}

func equal(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestReadASCIIFromOtherTools(t *testing.T) {
	// CRLF line endings, obj_info, a row split across lines and the vertex_index spelling.
	src := "ply\r\nformat ascii 1.0\r\nobj_info scanner\r\nelement vertex 3\r\nproperty float x\r\nproperty float y\r\nproperty float z\r\nelement face 1\r\nproperty list uchar int vertex_index\r\nend_header\r\n0 0 0\r\n1 0\r\n0\r\n0 1 0\r\n3 0 1 2\r\n"
	n := 0
	h, err := Read(strings.NewReader(src), func(e *Element, i int, row *Row) error {
		n++
		if e.Name == "vertex" && i == 1 && row.Values[0] != 1 {
			t.Errorf("vertex 1 = %v", row.Values)
		}
		return nil
	})
	if err != nil || n != 4 || h.Comments[0] != "scanner" {
		t.Fatalf("n=%d h=%+v err=%v", n, h, err)
	}
}

func TestReadErrors(t *testing.T) {
	for name, src := range map[string]string{
		"not ply":       "solid cube\n",
		"no end":        "ply\nformat ascii 1.0\nelement vertex 1\n",
		"no format":     "ply\nelement vertex 0\nend_header\n",
		"bad type":      "ply\nformat ascii 1.0\nelement vertex 1\nproperty quad x\nend_header\n",
		"float count":   "ply\nformat ascii 1.0\nelement face 1\nproperty list float int vertex_indices\nend_header\n",
		"short body":    "ply\nformat binary_little_endian 1.0\nelement vertex 2\nproperty float x\nend_header\n\x00\x00\x80\x3f",
		"bad number":    "ply\nformat ascii 1.0\nelement vertex 1\nproperty float x\nend_header\nabc\n",
		"huge list":     "ply\nformat ascii 1.0\nelement face 1\nproperty list int int vertex_indices\nend_header\n99999999 1\n",
		"prop no elem":  "ply\nformat ascii 1.0\nproperty float x\nend_header\n",
		"bad version":   "ply\nformat ascii 2.0\nend_header\n",
		"bad count":     "ply\nformat ascii 1.0\nelement vertex -1\nend_header\n",
		"unknown line":  "ply\nformat ascii 1.0\nbogus\nend_header\n",
		"bad list line": "ply\nformat ascii 1.0\nelement face 1\nproperty list uchar vertex_indices\nend_header\n",
	} {
		if _, err := Read(strings.NewReader(src), func(*Element, int, *Row) error { return nil }); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
