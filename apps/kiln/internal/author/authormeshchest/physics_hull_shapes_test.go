package authormeshchest

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// phullTestRotatedBoxMesh builds a 2 x 0.6 x 0.4 box turned 30 degrees about Y and lifted by 1 along Y.
func phullTestRotatedBoxMesh() render3d.Mesh {
	m := phullTestSubdividedBoxMesh(-1, -0.3, -0.2, 1, 0.3, 0.2, 2)
	c, s := math.Cos(math.Pi/6), math.Sin(math.Pi/6)
	for i, p := range m.Positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		m.Positions[i].X = float32(c*x + s*z)
		m.Positions[i].Y = float32(y + 1)
		m.Positions[i].Z = float32(-s*x + c*z)
	}
	return m
}

func phullTestPositions(m render3d.Mesh) []phullVec3 {
	pts := make([]phullVec3, len(m.Positions))
	for i, p := range m.Positions {
		pts[i] = phullVec3{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	return pts
}

func TestPhysicsHull_OBBFitsRotatedBox(t *testing.T) {
	mesh := phullTestRotatedBoxMesh()
	built := phullTestMakeBuilt([]render3d.Mesh{mesh})
	res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeOBB, Name: "plank"})
	if err != nil {
		t.Fatalf("GeneratePhysicsHullBuilt(obb): %v", err)
	}
	h := res.Report.Hulls[0]
	if h.Type != "obb" || h.Name != "UBX_plank_00" || len(h.Rotation) != 4 {
		t.Fatalf("unexpected obb entry: %+v", h)
	}
	// The box keeps the plank's own size, which an axis-aligned box of the turned plank exceeds.
	if math.Abs(h.Extents[0]-2) > 1e-4 || math.Abs(h.Extents[1]-0.6) > 1e-4 || math.Abs(h.Extents[2]-0.4) > 1e-4 {
		t.Fatalf("obb extents = %v, want [2 0.6 0.4]", h.Extents)
	}
	if math.Abs(h.Volume-0.48) > 1e-4 || res.Report.Tightness < 0.999 {
		t.Fatalf("obb volume %g tightness %g, want 0.48 and 1", h.Volume, res.Report.Tightness)
	}
	q := h.Rotation
	if l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]); math.Abs(l-1) > 1e-5 || q[3] < 0 {
		t.Fatalf("rotation %v is not a unit quaternion with w >= 0", q)
	}
	phullTestAssertWatertightAndEncloses(t, "obb", h, phullTestPositions(mesh))

	aabb, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeBox, Name: "plank"})
	if err != nil {
		t.Fatalf("GeneratePhysicsHullBuilt(box): %v", err)
	}
	if aabb.Report.Hulls[0].Volume <= h.Volume*1.5 {
		t.Fatalf("axis-aligned box volume %g should far exceed the oriented box's %g", aabb.Report.Hulls[0].Volume, h.Volume)
	}
}

func TestPhysicsHull_CylinderEnclosesAlongAxis(t *testing.T) {
	// A pillar 3 m tall along Y: auto picks Y, x forces a cylinder lying along X.
	mesh := phullTestSubdividedBoxMesh(-0.5, 0.0, -0.4, 0.5, 3.0, 0.4, 2)
	built := phullTestMakeBuilt([]render3d.Mesh{mesh})
	pts := phullTestPositions(mesh)
	for _, tc := range []struct {
		axis string
		want [3]float64
	}{
		{"auto", [3]float64{0, 1, 0}},
		{"y", [3]float64{0, 1, 0}},
		{"x", [3]float64{1, 0, 0}},
		{"z", [3]float64{0, 0, 1}},
	} {
		t.Run(tc.axis, func(t *testing.T) {
			res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeCylinder, Axis: tc.axis, Segments: 12, Margin: 0.01, Name: "pillar"})
			if err != nil {
				t.Fatalf("GeneratePhysicsHullBuilt(cylinder, %s): %v", tc.axis, err)
			}
			h := res.Report.Hulls[0]
			if h.Type != "cylinder" || h.Name != "UCX_pillar_00" || h.Axis != tc.want {
				t.Fatalf("unexpected cylinder entry: %+v", h)
			}
			if h.Vertices != 26 || h.Triangles != 48 {
				t.Fatalf("12-segment cylinder has %d verts and %d tris, want 26 and 48", h.Vertices, h.Triangles)
			}
			c := phullVec3{h.Center[0], h.Center[1], h.Center[2]}
			ax := phullVec3{h.Axis[0], h.Axis[1], h.Axis[2]}
			for i, p := range pts {
				d := p.Sub(c)
				along := d.Dot(ax)
				if math.Abs(along) > h.HalfHeight+1e-6 || d.Sub(ax.Scale(along)).Len() > h.Radius+1e-6 {
					t.Fatalf("cylinder (r=%g, hh=%g) misses vertex %d", h.Radius, h.HalfHeight, i)
				}
			}
			phullTestAssertWatertightAndEncloses(t, "cylinder "+tc.axis, h, pts)
		})
	}
}

func TestPhysicsHull_CapsuleAxisAndSegments(t *testing.T) {
	mesh := phullTestSubdividedBoxMesh(-0.5, 0.0, -0.4, 0.5, 3.0, 0.4, 2)
	built := phullTestMakeBuilt([]render3d.Mesh{mesh})

	def, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeCapsule, Name: "p"})
	if err != nil {
		t.Fatal(err)
	}
	same, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeCapsule, Segments: DefaultPhysicsHullSegments, Name: "p"})
	if err != nil {
		t.Fatal(err)
	}
	g1, _ := EncodePhysicsHullGLB(def)
	g2, _ := EncodePhysicsHullGLB(same)
	if !bytes.Equal(g1, g2) {
		t.Fatal("-segments 16 should build the default capsule")
	}

	res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeCapsule, Axis: "x", Segments: 8, Name: "p"})
	if err != nil {
		t.Fatal(err)
	}
	h := res.Report.Hulls[0]
	if h.Axis != [3]float64{1, 0, 0} {
		t.Fatalf("capsule axis = %v, want X", h.Axis)
	}
	// 8 segments and max(2, 8*3/8) = 3 rings per hemisphere: 2 poles and 6 rings of 8.
	if h.Vertices != 2+6*8 {
		t.Fatalf("capsule vertices = %d, want %d", h.Vertices, 2+6*8)
	}
	c := phullVec3{h.Center[0], h.Center[1], h.Center[2]}
	for i, p := range phullTestPositions(mesh) {
		along := max(-h.HalfHeight, min(h.HalfHeight, p.Sub(c).x))
		if d := p.dist(c.Add(phullVec3{along, 0, 0})); d > h.Radius+1e-4 {
			t.Fatalf("x capsule misses vertex %d by %g", i, d-h.Radius)
		}
	}
}

func TestPhysicsHull_SphereSegmentsBuildUVSphere(t *testing.T) {
	built := phullTestMakeBuilt([]render3d.Mesh{phullTestBoxMesh(0, 0, 0, 1, 1, 1)})
	res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeSphere, Segments: 10, Name: "s"})
	if err != nil {
		t.Fatal(err)
	}
	h := res.Report.Hulls[0]
	// 10 segments, 5 rings: 2 poles and 4 inner rings of 10.
	if h.Vertices != 42 || h.Triangles != 80 {
		t.Fatalf("UV sphere has %d verts and %d tris, want 42 and 80", h.Vertices, h.Triangles)
	}
	if sv := phullSignedVolume(h.verts, h.tris); sv <= 0 {
		t.Fatalf("UV sphere signed volume %g, want outward winding", sv)
	}
	glb, err := EncodePhysicsHullGLB(res)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(glb, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
}

func TestPhysicsHull_MeshVolumeAndTightness(t *testing.T) {
	built := phullTestMakeBuilt([]render3d.Mesh{phullTestBoxMesh(0, 0, 0, 2, 1, 1)})
	box, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{Mode: PhysicsHullModeBox, Margin: 0.5, Name: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(box.Report.MeshVolume-2) > 1e-6 {
		t.Fatalf("mesh volume = %g, want 2", box.Report.MeshVolume)
	}
	if want := 2.0 / (3 * 2 * 2); math.Abs(box.Report.Tightness-want) > 1e-5 {
		t.Fatalf("tightness = %g, want %g", box.Report.Tightness, want)
	}
}

func TestPhysicsHull_AxisAndSegmentsValidation(t *testing.T) {
	built := phullTestMakeBuilt([]render3d.Mesh{phullTestBoxMesh(0, 0, 0, 1, 1, 1)})
	for _, o := range []PhysicsHullOptions{
		{Mode: PhysicsHullModeCapsule, Axis: "w"},
		{Mode: PhysicsHullModeCylinder, Segments: 3},
		{Mode: PhysicsHullModeSphere, Segments: MaxPhysicsHullSegments + 1},
		{Mode: "cone"},
	} {
		if _, err := GeneratePhysicsHullBuilt(built, o); err == nil {
			t.Errorf("GeneratePhysicsHullBuilt(%+v) succeeded", o)
		}
	}
}

func TestPhysicsHull_NewModesDeterministic(t *testing.T) {
	built := phullTestMakeBuilt([]render3d.Mesh{phullTestRotatedBoxMesh(), phullTestBoxMesh(3, 0, 0, 3.5, 2, 0.5)})
	for _, mode := range []PhysicsHullMode{PhysicsHullModeOBB, PhysicsHullModeCylinder} {
		opts := PhysicsHullOptions{Mode: mode, PerPart: true, Margin: 0.01, Name: "det"}
		r1, err := GeneratePhysicsHullBuilt(built, opts)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		r2, err := GeneratePhysicsHullBuilt(built, opts)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		g1, _ := EncodePhysicsHullGLB(r1)
		g2, _ := EncodePhysicsHullGLB(r2)
		if r1.Report.HullsCount != 2 || !bytes.Equal(g1, g2) {
			t.Fatalf("%s: %d colliders, deterministic=%t", mode, r1.Report.HullsCount, bytes.Equal(g1, g2))
		}
	}
}
