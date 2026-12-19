package scenelighting

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// cellSolidTris is the closed surface of the union of the set cells of a grid of unit cells from the origin, scaled by s.
func cellSolidTris(t *testing.T, cells []bool, dims [3]int, s float64) [][3][3]float64 {
	t.Helper()
	m, _ := greedyMeshOccluder(cells, dims[0], dims[1], dims[2], [3]float64{}, s, 0)
	tris := m.Triangles()
	if len(tris) == 0 {
		t.Fatal("empty test solid")
	}
	return tris
}

func boxTris(t *testing.T, lo, hi [3]float64) [][3][3]float64 {
	t.Helper()
	m := sceneobject.BoxOccluderMesh(lo, hi)
	return m.Triangles()
}

// lShapeTris is an L-shaped closed building, 12 x 6 x 12 m with a 6 x 6 m notch cut from one corner.
func lShapeTris(t *testing.T) [][3][3]float64 {
	dims := [3]int{2, 1, 2}
	cells := []bool{true, true, true, false}
	return cellSolidTris(t, cells, dims, 6)
}

// assertInside checks every occluder vertex and every triangle's edge midpoints and centroid lie inside tris.
func assertInside(t *testing.T, tris [][3][3]float64, oc sceneobject.ObjectOccluder) {
	t.Helper()
	if oc.Mesh == nil {
		t.Fatalf("%s: no occluder (%s)", oc.Mode, oc.Skipped)
	}
	valid, normals, _, _ := solidTriangles(tris)
	bvh := scenecore8.NewSurfaceBVH(valid)
	for _, tri := range oc.Mesh.Triangles() {
		pts := [][3]float64{tri[0], tri[1], tri[2]}
		for k := range 3 {
			a, b := tri[k], tri[(k+1)%3]
			pts = append(pts, scenesculpt.Scale3(scenecore1.Add3(a, b), 0.5))
		}
		pts = append(pts, scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(tri[0], tri[1]), tri[2]), 1.0/3))
		for _, p := range pts {
			if !isPointInsideSolid(bvh, normals, p) {
				t.Fatalf("%s: occluder point %v is outside the mesh", oc.Mode, p)
			}
		}
	}
}

func occluderOpts(mode string) sceneobject.ObjectOccluderOptions {
	return sceneobject.ObjectOccluderOptions{Mode: mode, Shrink: 0.05, MinSize: sceneobject.DefaultObjectOccluderMinSize}
}

var allOccluderModes = []string{sceneobject.ObjectOccluderBox, sceneobject.ObjectOccluderInnerHull, sceneobject.ObjectOccluderVoxel}

func TestObjectOccluderClosedBuildingIsStrictlyInside(t *testing.T) {
	lo, hi := [3]float64{-5, 0, -4}, [3]float64{5, 6, 4}
	tris := boxTris(t, lo, hi)
	for _, mode := range allOccluderModes {
		oc, err := BuildObjectOccluder("house", tris, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		assertInside(t, tris, oc)
		for _, p := range oc.Mesh.Positions {
			for a := range 3 {
				if p[a] < lo[a]+0.05-1e-9 || p[a] > hi[a]-0.05+1e-9 {
					t.Fatalf("%s: vertex %v is closer than -shrink to the surface", mode, p)
				}
			}
		}
		if oc.VolumeRatio < 0.8 || oc.VolumeRatio >= 1 {
			t.Errorf("%s: volume ratio %v, want a tight occluder below 1", mode, oc.VolumeRatio)
		}
		if oc.AreaRatio <= 0 || oc.AreaRatio >= 1 {
			t.Errorf("%s: area ratio %v", mode, oc.AreaRatio)
		}
		if math.Abs(oc.MeshVolume-480) > 1e-6 {
			t.Errorf("%s: mesh volume %v, want 480", mode, oc.MeshVolume)
		}
	}
	box, _ := BuildObjectOccluder("house", tris, [3]float64{1, 1, 1}, occluderOpts(sceneobject.ObjectOccluderBox))
	want := [3]float64{9.9, 5.9, 7.9}
	for a := range 3 {
		if math.Abs(box.Size[a]-want[a]) > 1e-3 || math.Abs(box.Center[a]-(lo[a]+hi[a])/2) > 1e-3 {
			t.Errorf("box center %v size %v, want centered size %v", *box.Center, *box.Size, want)
		}
	}
	if box.Triangles != 12 {
		t.Errorf("box occluder has %d triangles, want 12", box.Triangles)
	}
}

func TestObjectOccluderConcaveBuildingStaysInside(t *testing.T) {
	tris := lShapeTris(t)
	for _, mode := range allOccluderModes {
		oc, err := BuildObjectOccluder("lhouse", tris, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		assertInside(t, tris, oc)
		t.Logf("%s: volume ratio %.3f, area ratio %.3f, %d triangles", mode, oc.VolumeRatio, oc.AreaRatio, oc.Triangles)
		// The notch takes a quarter of the bounds: a box or hull keeps at least one wing, and the voxel mesh loses at most a layer of cells along the notch.
		if oc.VolumeRatio < 0.6 {
			t.Errorf("%s: volume ratio %v, want at least 0.6", mode, oc.VolumeRatio)
		}
	}
}

func TestObjectOccluderThinAndSmallObjects(t *testing.T) {
	fence := boxTris(t, [3]float64{-2, 0, -0.025}, [3]float64{2, 2, 0.025})
	wall := [][3][3]float64{{{0, 0, 0}, {4, 0, 0}, {4, 3, 0}}, {{0, 0, 0}, {4, 3, 0}, {0, 3, 0}}}
	crate := boxTris(t, [3]float64{0, 0, 0}, [3]float64{1, 1, 1})
	for _, mode := range allOccluderModes {
		for name, tris := range map[string][][3][3]float64{"fence": fence, "wall": wall} {
			oc, err := BuildObjectOccluder(name, tris, [3]float64{1, 1, 1}, occluderOpts(mode))
			if err != nil {
				t.Fatal(err)
			}
			if oc.Mesh != nil {
				// A thin occluder is acceptable only inside the fence.
				assertInside(t, tris, oc)
				if name == "wall" {
					t.Errorf("%s: an open wall got an occluder", mode)
				}
			}
		}
		oc, err := BuildObjectOccluder("crate", crate, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		if oc.Mesh != nil || oc.Skipped == "" {
			t.Errorf("%s: a 1 m crate got an occluder", mode)
		}
		// The same crate scaled to 3 m in the scene is big enough.
		oc, err = BuildObjectOccluder("crate", crate, [3]float64{3, 3, 3}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		assertInside(t, crate, oc)
	}
}

func TestObjectOccluderDeterministic(t *testing.T) {
	tris := lShapeTris(t)
	for _, mode := range allOccluderModes {
		a, err := BuildObjectOccluder("lhouse", tris, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		b, err := BuildObjectOccluder("lhouse", tris, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: two runs differ", mode)
		}
	}
}

// sphereTris is a closed UV sphere of radius r, wound outward.
func sphereTris(r float64, rings, segs int) [][3][3]float64 {
	at := func(i, j int) [3]float64 {
		th := math.Pi * float64(i) / float64(rings)
		ph := 2 * math.Pi * float64(j) / float64(segs)
		return [3]float64{r * math.Sin(th) * math.Cos(ph), r * math.Cos(th), r * math.Sin(th) * math.Sin(ph)}
	}
	var tris [][3][3]float64
	for i := range rings {
		for j := range segs {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			if i > 0 {
				tris = append(tris, [3][3]float64{a, d, c})
			}
			if i < rings-1 {
				tris = append(tris, [3][3]float64{a, c, b})
			}
		}
	}
	return tris
}

func TestObjectOccluderRoundPropStaysInside(t *testing.T) {
	tris := sphereTris(3, 24, 48)
	for _, mode := range allOccluderModes {
		oc, err := BuildObjectOccluder("dome", tris, [3]float64{1, 1, 1}, occluderOpts(mode))
		if err != nil {
			t.Fatal(err)
		}
		assertInside(t, tris, oc)
		t.Logf("%s: volume ratio %.3f, %d triangles", mode, oc.VolumeRatio, oc.Triangles)
		if mode == sceneobject.ObjectOccluderInnerHull && oc.VolumeRatio < 0.9 {
			t.Errorf("inner hull of a sphere keeps %.3f of its volume, want at least 0.9", oc.VolumeRatio)
		}
	}
}
