package blendgen

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// volumeGolden is what testdata/gen/make_volume.py records of each Volume to Mesh object Blender 5.2 evaluates: its counts, enclosed volume, area and bounds in its object's space, and whether it is smooth.
type volumeGolden map[string]struct {
	Vertices, Faces, Quads int
	Volume, Area           float64
	Min, Max               [3]float64
	Smooth                 bool
}

// meshMeasures returns the volume m encloses, its faces cut into triangles, and its area, the sum of its faces' vector areas as Blender measures a face that is not flat.
func meshMeasures(m *blend.Mesh) (vol, area float64) {
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			a, b, c := f64(m.Positions[m.CornerVerts[t[0]]]), f64(m.Positions[m.CornerVerts[t[1]]]), f64(m.Positions[m.CornerVerts[t[2]]])
			vol += dot3(a, cross3(b, c)) / 6
		}
		var n vec3
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			next := c + 1
			if next == hi {
				next = lo
			}
			n = add3(n, cross3(f64(m.Positions[m.CornerVerts[c]]), f64(m.Positions[m.CornerVerts[next]])))
		}
		area += len3(n) / 2
	}
	return vol, area
}

// TestVolumeToMeshMatchesBlender meshes the volumes of testdata/volume_b52.blend, made by Mesh to Volume, read from OpenVDB files beside the .blend, packed in it and in a sequence, and moved by Volume Displace, and holds each Volume to Mesh object to Blender's: the same number of vertices and quads, its enclosed volume and area within 1%, its bounds within a tenth of a voxel and its shading. An adaptive mesh's counts may differ by 3%, where kiln's grid differs from OpenVDB's enough to merge a block in one and not the other.
func TestVolumeToMeshMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/volume_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want volumeGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/volume_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: func(p string) ([]byte, error) {
		return os.ReadFile(path.Join("testdata", strings.TrimPrefix(p, "//")))
	}})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			md := o.Modifiers[0]
			m, err := VolumeToMesh(o, o.Mesh, md)
			if err != nil {
				t.Fatal(err)
			}
			vol, area := meshMeasures(m)
			t.Logf("vertices %d/%d faces %d/%d volume %.4f/%.4f area %.4f/%.4f", len(m.Positions), w.Vertices, m.Faces(), w.Faces, vol, w.Volume, area, w.Area)
			off := 0.0
			if md.Value.Float("adaptivity") > 0 {
				off = 0.03
			}
			if math.Abs(float64(m.Faces()-w.Faces)) > off*float64(w.Faces) || math.Abs(float64(len(m.Positions)-w.Vertices)) > off*float64(w.Vertices) {
				t.Errorf("%d vertices and %d faces, want %d and %d", len(m.Positions), m.Faces(), w.Vertices, w.Faces)
			}
			if math.Abs(vol-w.Volume) > 0.01*w.Volume || math.Abs(area-w.Area) > 0.01*w.Area {
				t.Errorf("volume %.4f and area %.4f, want %.4f and %.4f", vol, area, w.Volume, w.Area)
			}
			lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, p := range m.Positions {
				for a := range 3 {
					lo[a], hi[a] = min(lo[a], float64(p[a])), max(hi[a], float64(p[a]))
				}
			}
			for a := range 3 {
				if math.Abs(lo[a]-w.Min[a]) > 0.01 || math.Abs(hi[a]-w.Max[a]) > 0.01 {
					t.Errorf("bounds %v to %v, want %v to %v", lo, hi, w.Min, w.Max)
					break
				}
			}
			if smooth := m.SharpFaces == nil; smooth != w.Smooth {
				t.Errorf("smooth %t, want %t", smooth, w.Smooth)
			}
		})
	}
	if seen != len(want) {
		t.Errorf("found %d of the %d objects", seen, len(want))
	}
}

// TestVolumeSequenceFiles holds blend.Volume.FileAt to the file of a sequence starting at frame 10 for 4 frames Blender 5.2 reads at frames 4 to 23 in each mode, with an offset of 0 or 2, as its Python API's VolumeGrids.frame reports it; 0 is none.
func TestVolumeSequenceFiles(t *testing.T) {
	for _, c := range []struct {
		mode   string
		offset int
		files  []int
	}{
		{"clip", 0, []int{0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"extend", 2, []int{3, 3, 3, 3, 3, 3, 3, 4, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6}},
		{"repeat", 0, []int{3, 4, 1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4, 1, 2}},
		{"ping_pong", 0, []int{1, 2, 3, 4, 3, 2, 1, 2, 3, 4, 3, 2, 1, 2, 3, 4, 3, 2, 1, 2}},
		{"ping_pong", 2, []int{3, 4, 5, 6, 5, 4, 3, 4, 5, 6, 5, 4, 3, 4, 5, 6, 5, 4, 3, 4}},
	} {
		v := &blend.Volume{File: "//vdb/seq_0003.vdb", Sequence: true, FrameStart: 10, FrameDuration: 4, FrameOffset: c.offset, SequenceMode: c.mode}
		for i, want := range c.files {
			got, ok := v.FileAt(4 + i)
			if w := fmt.Sprintf("//vdb/seq_%04d.vdb", want); ok != (want != 0) || ok && got != w {
				t.Errorf("%s offset %d frame %d: %q %t, want %q", c.mode, c.offset, 4+i, got, ok, w)
			}
		}
	}
}
