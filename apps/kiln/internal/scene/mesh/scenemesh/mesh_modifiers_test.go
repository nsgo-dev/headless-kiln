package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestWeightedNormalModes(t *testing.T) {
	// Two triangles meeting along edge (0,0,0)-(0,0,1):
	// Tri 0 is a huge horizontal face in XZ (+Y normal), area = 5.0.
	// Tri 1 is a tiny vertical bevel face in YZ (+X normal), area = 0.05.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},    // 0 (shared)
			{X: 0, Y: 0, Z: 1},    // 1 (shared)
			{X: -10, Y: 0, Z: 0},  // 2 (large face, normal +Y)
			{X: 0, Y: -0.1, Z: 0}, // 3 (small bevel, normal +X)
		},
		Indices: []uint32{
			0, 1, 2, // (0,0,1) x (-10,0,0) = (0, 10, 0) -> +Y, area = 5
			0, 3, 1, // (0,-0.1,0) x (0,0,1) = (-0.1, 0, 0) -> -X? Let's orient +X: 0,1,3 -> (0,0,1)x(0,-0.1,0) = (0.1,0,0) -> +X
		},
	}
	m.Indices = []uint32{0, 1, 2, 0, 1, 3}
	// Verify normals: tri0 (p1-p0)x(p2-p0) = (0,0,1)x(-10,0,0) = (0,-10,0)? Wait:
	// (0,0,1) x (-10,0,0) = (0*0-1*0, 1*(-10)-0*0, 0*0-0*(-10)) = (0, -10, 0).
	// Flip tri0 to (0, 2, 1) -> (-10,0,0) x (0,0,1) = (0, +10, 0) -> +Y!
	// Tri1 (0, 1, 3) -> (0,0,1) x (0,-0.1,0) = (+0.1, 0, 0) -> +X!
	m.Indices = []uint32{0, 2, 1, 0, 1, 3}

	areaMesh := WeightedNormalsMesh(m, WeightedNormalArea)
	angleMesh := WeightedNormalsMesh(m, WeightedNormalAngle)
	bothMesh := WeightedNormalsMesh(m, WeightedNormalAreaAngle)

	// At vertex 0, both corners are 90 degrees, so angle mode gives ~45 deg (0.707, 0.707, 0).
	// Area mode weights by 5.0 vs 0.05 (100:1), so Y component must be > 0.99.
	if areaMesh.Normals[0].Y < 0.99 {
		t.Fatalf("area mode normal[0] = %v, want strongly biased toward +Y (>0.99)", areaMesh.Normals[0])
	}
	if math.Abs(float64(angleMesh.Normals[0].Y-angleMesh.Normals[0].X)) > 1e-4 {
		t.Fatalf("angle mode normal[0] = %v, want equal X and Y for 90-degree corners", angleMesh.Normals[0])
	}
	if bothMesh.Normals[0].Y <= angleMesh.Normals[0].Y {
		t.Fatalf("area-angle mode normal[0] = %v, want more +Y than angle-only %v", bothMesh.Normals[0], angleMesh.Normals[0])
	}

	// Determinism check.
	areaMesh2 := WeightedNormalsMesh(m, WeightedNormalArea)
	for i := range areaMesh.Normals {
		if areaMesh.Normals[i] != areaMesh2.Normals[i] {
			t.Fatalf("weighted normals not deterministic at %d: %v vs %v", i, areaMesh.Normals[i], areaMesh2.Normals[i])
		}
	}
}

// TestNormalsOfSmallTriangles checks that the normals made from a mesh's triangles lie along its surface however small the triangles are: those of a finely sampled model have areas far below a square millimetre.
func TestNormalsOfSmallTriangles(t *testing.T) {
	for _, radius := range []float32{1, .03, .005} {
		m := ball(radius, 48)
		for name, out := range map[string]render3d.Mesh{
			"smoothed":      TaubinSmoothMesh(m, 2, false),
			"with creases":  TaubinSmoothMesh(m, 2, true),
			"by area":       WeightedNormalsMesh(m, WeightedNormalArea),
			"by both":       WeightedNormalsMesh(m, WeightedNormalAreaAngle),
			"by the angles": WeightedNormalsMesh(m, WeightedNormalAngle),
		} {
			off := 0
			for i, n := range out.Normals {
				if n.Dot(out.Positions[i].Norm()) < .87 {
					off++
				}
			}
			if off > 0 {
				t.Errorf("a ball of %g m, normals %s: %d of %d are more than 30 degrees off its surface", radius, name, off, len(out.Normals))
			}
		}
	}
}

// ball is a cube of n by n quads a side blown up to a sphere, with its normals. The sides share no vertices.
func ball(radius float32, n int) render3d.Mesh {
	var m render3d.Mesh
	for side := range 6 {
		first := uint32(len(m.Positions))
		for i := range n + 1 {
			for j := range n + 1 {
				u, v, w := 2*float32(i)/float32(n)-1, 2*float32(j)/float32(n)-1, float32(1)
				if side > 2 {
					u, w = -u, -w
				}
				d := [3]math3d.Vec3{{X: u, Y: v, Z: w}, {X: w, Y: u, Z: v}, {X: v, Y: w, Z: u}}[side%3].Norm()
				m.Positions, m.Normals = append(m.Positions, d.Scale(radius)), append(m.Normals, d)
			}
		}
		for i := range n {
			for j := range n {
				a := first + uint32(i*(n+1)+j)
				b := a + uint32(n) + 1
				m.Indices = append(m.Indices, a, b, b+1, a, b+1, a+1)
			}
		}
	}
	return m
}
