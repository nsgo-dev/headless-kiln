package blendgeo

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestVolumeMeshes holds Grid to Mesh, Volume to Mesh, Mesh to Volume and Mesh to Density Grid to the meshes Blender 5.2 makes for testdata/gen/volume/make_volume_mesh_fixtures.py: the same vertex and face counts, the enclosed volume and area within 1% and the bounds within 0.01, flat shaded. Where kiln places a vertex in its cell differs from Blender by a fraction of a voxel, as with the Volume to Mesh modifier.
func TestVolumeMeshes(t *testing.T) { testVolumeMeshes(t, "volmesh_b52") }

// TestSDFMeshes holds Grid to Mesh and Volume to Mesh of SDF grids to the meshes Blender 5.2 makes for testdata/gen/volume/make_volume_sdfmesh_fixtures.py, as TestVolumeMeshes does: the surface of a sphere, a boolean, an offset or of points faces out, so it encloses a positive volume. As in Blender, a grid that grid math has made a plain one and a volume that Volume to Mesh resamples face the other way, and so does a grid mirrored by a negative voxel size.
func TestSDFMeshes(t *testing.T) { testVolumeMeshes(t, "volsdfmesh_b52") }

func testVolumeMeshes(t *testing.T, file string) {
	raw, err := os.ReadFile("testdata/grid/" + file + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]struct {
		Vertices, Faces int
		Volume, Area    float64
		Min, Max        [3]float64
		Smooth          bool
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/grid/" + file + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside("grid/" + file), FileName: file + ".blend"})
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
			g, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
			if err != nil {
				t.Fatal(err)
			}
			m := g.Mesh
			if m == nil {
				m = &gn.Mesh{FaceOffsets: []int32{0}}
			}
			ps := m.Positions()
			at := func(v int32) [3]float64 {
				p := ps.Vec(int(v))
				return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			vol, area := 0.0, 0.0
			lo, hi := [3]float64{}, [3]float64{}
			for f := range m.Faces() {
				s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
				a := at(m.CornerVerts[s])
				for c := s + 1; c+1 < e; c++ {
					b, d := at(m.CornerVerts[c]), at(m.CornerVerts[c+1])
					n := [3]float64{b[1]*d[2] - b[2]*d[1], b[2]*d[0] - b[0]*d[2], b[0]*d[1] - b[1]*d[0]}
					vol += (a[0]*n[0] + a[1]*n[1] + a[2]*n[2]) / 6
					u, v := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
					x := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
					area += math.Sqrt(x[0]*x[0]+x[1]*x[1]+x[2]*x[2]) / 2
				}
			}
			for i := range m.Verts() {
				p := at(int32(i))
				for a := range 3 {
					if i == 0 {
						lo[a], hi[a] = p[a], p[a]
					}
					lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
				}
			}
			t.Logf("vertices %d/%d faces %d/%d volume %.4f/%.4f area %.4f/%.4f", m.Verts(), w.Vertices, m.Faces(), w.Faces, vol, w.Volume, area, w.Area)
			if m.Verts() != w.Vertices || m.Faces() != w.Faces {
				t.Errorf("%d vertices and %d faces, want %d and %d", m.Verts(), m.Faces(), w.Vertices, w.Faces)
			}
			if math.Abs(vol-w.Volume) > 0.01*math.Abs(w.Volume) || math.Abs(area-w.Area) > 0.01*w.Area {
				t.Errorf("volume %.4f and area %.4f, want %.4f and %.4f", vol, area, w.Volume, w.Area)
			}
			for a := range 3 {
				if math.Abs(lo[a]-w.Min[a]) > 0.01 || math.Abs(hi[a]-w.Max[a]) > 0.01 {
					t.Errorf("bounds %v to %v, want %v to %v", lo, hi, w.Min, w.Max)
					break
				}
			}
			sharp := m.Get("sharp_face")
			if smooth := m.Faces() > 0 && (sharp == nil || !sharp.Data.B[0]); smooth != w.Smooth {
				t.Errorf("smooth %t, want %t", smooth, w.Smooth)
			}
		})
	}
	if seen != len(want) {
		t.Errorf("found %d of the %d objects", seen, len(want))
	}
}
