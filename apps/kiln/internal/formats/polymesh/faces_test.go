package polymesh

import (
	"slices"
	"testing"
)

func TestReadFaces(t *testing.T) {
	obj := "# a quad and a triangle\nv 0 0 0\nv 1 0 0\nvt 0 0\nv 1 1 0\nv 0 1 0\nf 1/1 2/1 3/1 4/1\nv 2 0 0.5\nf -4 -1 -3\n"
	ply := "ply\nformat ascii 1.0\nelement vertex 5\nproperty float x\nproperty float y\nproperty float z\nelement face 2\nproperty list uchar int vertex_indices\nend_header\n0 0 0\n1 0 0\n1 1 0\n0 1 0\n2 0 0.5\n4 0 1 2 3\n3 1 4 2\n"
	for name, data := range map[string]string{"a.obj": obj, "A.PLY": ply} {
		f, ok := ReadFaces(name, []byte(data))
		if !ok || !slices.Equal(f.Offsets, []int32{0, 4, 7}) || !slices.Equal(f.Corners, []int32{0, 1, 2, 3, 1, 4, 2}) || f.Positions[4] != [3]float32{2, 0, 0.5} {
			t.Errorf("%s: %+v %v", name, f, ok)
		}
	}
	for name, data := range map[string]string{"a.stl": obj, "bad.obj": "v 0 0 0\nf 1 2 3\n", "word.obj": "v 0 0 zero\n", "none.obj": "v 0 0 0\n"} {
		if _, ok := ReadFaces(name, []byte(data)); ok {
			t.Errorf("%s: read as polygons", name)
		}
	}
}
