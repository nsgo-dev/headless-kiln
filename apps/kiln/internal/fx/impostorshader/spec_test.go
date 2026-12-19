package impostorshader

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"math"
	"math/rand/v2"
	"testing"
)

var testGrids = []int{2, 3, 5, 8, 16, 32}

func dist3(a, b [3]float64) float64 {
	d := [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
	return math.Sqrt(dot(d, d))
}

// TestBlendPicksBakedFrame looks from every direction the baker rendered a frame from and checks that the blend puts all its weight on that frame (or, on the full octahedron's folded border, on a frame baked from the same direction).
func TestBlendPicksBakedFrame(t *testing.T) {
	for _, hemi := range []bool{true, false} {
		for _, grid := range testGrids {
			cells, err := mediatexdelight.OctahedralGrid(grid, hemi)
			if err != nil {
				t.Fatal(err)
			}
			for _, cell := range cells {
				if got := FrameDirection(cell.Col, cell.Row, grid, hemi); dist3(got, cell.Direction) > 2e-6 {
					t.Fatalf("hemi=%v grid=%d: FrameDirection(%d,%d) = %v, baker %v", hemi, grid, cell.Col, cell.Row, got, cell.Direction)
				}
				var match float64
				for _, f := range Blend(cell.Direction, grid, hemi) {
					if f.Col < 0 || f.Row < 0 || f.Col >= grid || f.Row >= grid {
						t.Fatalf("hemi=%v grid=%d cell (%d,%d): frame (%d,%d) outside the grid", hemi, grid, cell.Col, cell.Row, f.Col, f.Row)
					}
					if dist3(FrameDirection(f.Col, f.Row, grid, hemi), cell.Direction) < 1e-4 {
						match += f.Weight
					}
				}
				if match < 1-1e-4 {
					t.Errorf("hemi=%v grid=%d cell (%d,%d): weight %v on its own direction, want ~1: %v", hemi, grid, cell.Col, cell.Row, match, Blend(cell.Direction, grid, hemi))
				}
			}
		}
	}
}

// TestBlendWeights checks that random views blend three in-grid frames with non-negative weights summing to 1 that interpolate the view's octahedral coordinates.
func TestBlendWeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, hemi := range []bool{true, false} {
		for _, grid := range testGrids {
			for range 500 {
				v := normalize([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
				if hemi {
					v[1] = math.Abs(v[1])
				}
				frames := Blend(v, grid, hemi)
				var sum, gu, gv float64
				for _, f := range frames {
					if f.Weight < -1e-12 || f.Col < 0 || f.Row < 0 || f.Col >= grid || f.Row >= grid {
						t.Fatalf("hemi=%v grid=%d view %v: bad frame %+v", hemi, grid, v, f)
					}
					sum += f.Weight
					gu += f.Weight * float64(f.Col)
					gv += f.Weight * float64(f.Row)
				}
				u, w := mediatexdelight.OctahedralEncode(v, hemi)
				n := float64(grid - 1)
				if math.Abs(sum-1) > 1e-12 || math.Abs(gu-u*n) > 1e-9 || math.Abs(gv-w*n) > 1e-9 {
					t.Fatalf("hemi=%v grid=%d view %v: weights sum %v, interpolate (%v,%v), want 1 and (%v,%v)", hemi, grid, v, sum, gu, gv, u*n, w*n)
				}
			}
		}
	}
}

// TestFrameUVParallax checks that a ray through a surface point, intersected with the frame plane at that point's height, lands where the frame's orthographic camera saw the point, from any view.
func TestFrameUVParallax(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	const radius = 1.7
	for range 200 {
		dir := normalize([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
		view := normalize(add(dir, scale([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}, 0.3)))
		if dot(view, dir) < 0.5 {
			continue
		}
		x := scale([3]float64{rng.Float64() - 0.5, rng.Float64() - 0.5, rng.Float64() - 0.5}, radius)
		ray := scale(view, -1)
		p := add(x, scale(ray, -dot(x, view))) // where the ray through x crosses the camera-facing plane through the center
		right, up := FrameBasis(dir)
		wantU := dot(x, right)/(2*radius) + 0.5
		wantV := 0.5 - dot(x, up)/(2*radius)
		u, v := FrameUV(dir, p, ray, radius, dot(x, dir))
		if math.Abs(u-wantU) > 1e-9 || math.Abs(v-wantV) > 1e-9 {
			t.Fatalf("FrameUV = (%v,%v), want (%v,%v)", u, v, wantU, wantV)
		}
	}
}

func TestHeightAndQuadScale(t *testing.T) {
	near, far := 2.0, 4.0
	if h := Height(0, near, far); h != 1 {
		t.Errorf("Height(0) = %v, want radius 1", h)
	}
	if h := Height(0.5, near, far); h != 0 {
		t.Errorf("Height(0.5) = %v, want 0", h)
	}
	if h := Height(1, near, far); h != -1 {
		t.Errorf("Height(1) = %v, want -1", h)
	}
	if s := QuadScale(1, 2); math.Abs(s-2/math.Sqrt(3)) > 1e-12 {
		t.Errorf("QuadScale(1, 2) = %v", s)
	}
	if s := QuadScale(1, 0.5); math.Abs(s-20) > 1e-9 {
		t.Errorf("QuadScale inside the sphere = %v, want 20", s)
	}
}

func TestMarch(t *testing.T) {
	// A slab whose top lies at height 0.25 under the ray from x 0 to 1, beside the silhouette elsewhere: the ray falls one unit per height step, so x is how far it has fallen below the top at 1.
	slab := func(x func(h float64) float64) func(h float64) float64 {
		return func(h float64) float64 {
			if px := x(h); px < 0 || px > 1 {
				return Beside
			}
			return 0.25 - h
		}
	}
	if h, state := March(1, 8, 4, 0.06, slab(func(h float64) float64 { return 0.5 })); state != 1 || math.Abs(h-0.25) > 2.0/8/16 {
		t.Errorf("ray through the top: height %v state %d, want 0.25 and 1", h, state)
	}
	if _, state := March(1, 8, 4, 0.06, slab(func(h float64) float64 { return 2 })); state != 0 {
		t.Errorf("ray beside the slab: state %d, want 0", state)
	}
	// Entering through the side at height -0.5, far below the top, is passing behind what the frame saw.
	if _, state := March(1, 8, 4, 0.06, slab(func(h float64) float64 { return -0.5 - h })); state != -1 {
		t.Errorf("ray into the side: state %d, want -1", state)
	}
	// Entering through the side just under the top, within the shell, is a hit.
	if h, state := March(1, 8, 4, 0.06, slab(func(h float64) float64 { return 0.22 - h })); state != 1 || h > 0.25 || h < 0.25-0.06 {
		t.Errorf("ray into the side within the shell: height %v state %d, want a hit just under 0.25", h, state)
	}
}
