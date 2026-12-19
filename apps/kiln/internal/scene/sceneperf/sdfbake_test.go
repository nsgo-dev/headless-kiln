package sceneperf

import (
	"math"
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeSDFTestSphere(radius float64) *scenemodel.Built {
	verts, idx := BuildGeodesicIcosphere(4)
	pos := make([]math3d.Vec3, len(verts))
	for i, v := range verts {
		pos[i] = math3d.Vec3{X: float32(v[0] * radius), Y: float32(v[1] * radius), Z: float32(v[2] * radius)}
	}
	sc := sceneclothedit2.WrapSculptAsScene("sphere", []scenemodel.Part{{Mesh: render3d.Mesh{Positions: pos, Indices: idx}}})
	return sc.Built
}

func sdfVoxelCentre(v *SDFVolume, i, j, k int) [3]float64 {
	return [3]float64{
		v.Min[0] + (float64(i)+0.5)*v.Voxel,
		v.Min[1] + (float64(j)+0.5)*v.Voxel,
		v.Min[2] + (float64(k)+0.5)*v.Voxel,
	}
}

// TestSDFBakeSphereMatchesAnalytic checks every voxel of a sphere bake against |p| - r within half a voxel, and the grid sizing: cubic voxels, the resolution on the longest axis, the padding margin.
func TestSDFBakeSphereMatchesAnalytic(t *testing.T) {
	const r = 0.5
	v, err := BakeSDFVolume(makeSDFTestSphere(r), SDFBakeOptions{Resolution: 24, Padding: 2})
	if err != nil {
		t.Fatal(err)
	}
	if v.Dims != [3]int{24, 24, 24} {
		t.Fatalf("dims = %v, want 24^3", v.Dims)
	}
	if want := 2 * r / 20; math.Abs(v.Voxel-want) > 1e-6 {
		t.Errorf("voxel = %v, want %v (span over resolution minus two padding voxels per side)", v.Voxel, want)
	}
	worst := 0.0
	for k := range v.Dims[2] {
		for j := range v.Dims[1] {
			for i := range v.Dims[0] {
				p := sdfVoxelCentre(v, i, j, k)
				want := math.Sqrt(p[0]*p[0]+p[1]*p[1]+p[2]*p[2]) - r
				got := float64(v.Distances[(k*v.Dims[1]+j)*v.Dims[0]+i])
				worst = max(worst, math.Abs(got-want))
			}
		}
	}
	if worst > 0.5*v.Voxel {
		t.Errorf("worst error %.5f m, want within half a voxel (%.5f m)", worst, 0.5*v.Voxel)
	}
	if v.Inside == 0 || v.MinDistance > -0.4 || v.MaxDistance < 0.45 {
		t.Errorf("inside=%d min=%v max=%v", v.Inside, v.MinDistance, v.MaxDistance)
	}
}

// TestSDFBakeOpenCubeKeepsInsideSign bakes a cube missing its top face: the generalized winding number still signs its interior negative where ray parity through the hole would call it outside.
func TestSDFBakeOpenCubeKeepsInsideSign(t *testing.T) {
	v, err := BakeSDFVolume(makeRemeshTestCube(0.5, true, false), SDFBakeOptions{Resolution: 20, Padding: 2})
	if err != nil {
		t.Fatal(err)
	}
	var inside, outside int
	for k := range v.Dims[2] {
		for j := range v.Dims[1] {
			for i := range v.Dims[0] {
				p := sdfVoxelCentre(v, i, j, k)
				d := v.Distances[(k*v.Dims[1]+j)*v.Dims[0]+i]
				deep := max(math.Abs(p[0]), math.Abs(p[1]), math.Abs(p[2]))
				switch {
				case deep < 0.5-v.Voxel && p[1] < 0.1:
					inside++
					if d >= 0 {
						t.Errorf("voxel at %v inside the open cube has distance %v, want negative", p, d)
					}
				case deep > 0.5+v.Voxel && p[1] < 0.5:
					outside++
					if d <= 0 {
						t.Errorf("voxel at %v outside the open cube has distance %v, want positive", p, d)
					}
				}
			}
		}
	}
	if inside == 0 || outside == 0 {
		t.Fatalf("checked %d inside and %d outside voxels", inside, outside)
	}
}

// TestSDFBakeNarrowBandAndAtlas checks the band clamp and that FillAtlas grows Z to a full tile grid on a flat box.
func TestSDFBakeNarrowBandAndAtlas(t *testing.T) {
	src := makeRemeshTestCube(0.5, false, false)
	src.Drawables[0].Node.SetScale(math3d.Vec3{X: 1, Y: 1, Z: 0.3})
	v, err := BakeSDFVolume(src, SDFBakeOptions{Resolution: 32, Padding: 3, NarrowBand: 0.05, FillAtlas: true})
	if err != nil {
		t.Fatal(err)
	}
	if v.Dims[0] != 32 || v.Dims[1] != 32 {
		t.Errorf("dims = %v, want 32 on X and Y", v.Dims)
	}
	if v.Columns*v.Rows != v.Dims[2] || v.Dims[2] < 13 {
		t.Errorf("z = %d with a %dx%d atlas, want a full grid of at least 13 slices", v.Dims[2], v.Columns, v.Rows)
	}
	if v.MinDistance < -0.05-1e-6 || v.MaxDistance > 0.05+1e-6 {
		t.Errorf("distances span [%v, %v], want within the ±0.05 band", v.MinDistance, v.MaxDistance)
	}
}

// TestSDFBakeDeterministic bakes the same mesh with one worker and with several and requires identical volumes.
func TestSDFBakeDeterministic(t *testing.T) {
	src := makeRemeshTestCube(0.5, true, false)
	opts := SDFBakeOptions{Resolution: 16, Padding: 2}
	prev := runtime.GOMAXPROCS(1)
	a, err := BakeSDFVolume(src, opts)
	runtime.GOMAXPROCS(max(prev, 4))
	if err != nil {
		t.Fatal(err)
	}
	b, err := BakeSDFVolume(src, opts)
	runtime.GOMAXPROCS(prev)
	if err != nil {
		t.Fatal(err)
	}
	if a.Dims != b.Dims || !slices.Equal(a.Distances, b.Distances) {
		t.Error("volumes differ between one worker and several")
	}
}

func TestSDFAtlasGrid(t *testing.T) {
	for _, c := range []struct{ z, cols, rows int }{{1, 1, 1}, {16, 4, 4}, {17, 5, 4}, {50, 8, 7}, {64, 8, 8}, {256, 16, 16}} {
		if cols, rows := SDFAtlasGrid(c.z); cols != c.cols || rows != c.rows {
			t.Errorf("SDFAtlasGrid(%d) = %dx%d, want %dx%d", c.z, cols, rows, c.cols, c.rows)
		}
	}
}

// TestMeshSDFMatchesBake holds Nearest to the baked volume at every voxel centre and its gradient to the sphere's radial direction.
func TestMeshSDFMatchesBake(t *testing.T) {
	const r = 0.5
	src := makeSDFTestSphere(r)
	v, err := BakeSDFVolume(src, SDFBakeOptions{Resolution: 12, Padding: 2})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewMeshSDF(src)
	if err != nil {
		t.Fatal(err)
	}
	for k := range v.Dims[2] {
		for j := range v.Dims[1] {
			for i := range v.Dims[0] {
				p := sdfVoxelCentre(v, i, j, k)
				d, g := s.Nearest(p, math.Inf(1))
				if want := v.Distances[(k*v.Dims[1]+j)*v.Dims[0]+i]; float32(d) != want {
					t.Fatalf("voxel %d,%d,%d: Nearest %v, bake %v", i, j, k, d, want)
				}
				if l := scenesculpt.Norm3(p); l > 0.1 {
					if c := scenecore3.Dot3(g, [3]float64{p[0] / l, p[1] / l, p[2] / l}); c < 0.95 {
						t.Fatalf("voxel %d,%d,%d at distance %v: gradient %v is not radial (cos %v)", i, j, k, d, g, c)
					}
				}
			}
		}
	}
	if d, g := s.Nearest([3]float64{3, 0, 0}, 0.1); d != 0.1 || g != ([3]float64{}) {
		t.Errorf("beyond the limit: %v %v, want 0.1 and no gradient", d, g)
	}
}
