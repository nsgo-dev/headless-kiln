package blendgen

import (
	"encoding/json"
	"errors"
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

// meshMeasures returns the volume m encloses and its area, its faces cut into triangles.
func meshMeasures(m *blend.Mesh) (vol, area float64) {
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			a, b, c := f64(m.Positions[m.CornerVerts[t[0]]]), f64(m.Positions[m.CornerVerts[t[1]]]), f64(m.Positions[m.CornerVerts[t[2]]])
			vol += dot3(a, cross3(b, c)) / 6
			area += len3(cross3(sub3(b, a), sub3(c, a))) / 2
		}
	}
	return vol, area
}

// TestVolumeToMeshMatchesBlender meshes the volumes testdata/volume_b52.blend makes with Mesh to Volume and holds each Volume to Mesh object to Blender's: the same number of quads, its enclosed volume and area within 1%, its bounds within a tenth of a voxel and its shading. The volume read from an OpenVDB file and the one a Volume Displace modifier moves are errors.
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
			switch o.Name {
			case "MeshCloud":
				if !errors.Is(err, ErrOpenVDB) {
					t.Errorf("error %v, want ErrOpenVDB", err)
				}
				return
			case "MeshDisplaced":
				if err == nil || !strings.Contains(err.Error(), "volumedisplace") {
					t.Errorf("error %v, want the displace modifier named", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			vol, area := meshMeasures(m)
			t.Logf("vertices %d/%d faces %d/%d volume %.4f/%.4f area %.4f/%.4f", len(m.Positions), w.Vertices, m.Faces(), w.Faces, vol, w.Volume, area, w.Area)
			if m.Faces() != w.Quads || len(m.Positions) != w.Vertices {
				t.Errorf("%d vertices and %d quads, want %d and %d", len(m.Positions), m.Faces(), w.Vertices, w.Quads)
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
