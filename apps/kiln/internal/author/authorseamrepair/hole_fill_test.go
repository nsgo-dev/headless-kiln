package authorseamrepair

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeHFillCubeMesh builds a unit cube [0,1]^3 with split per-face vertices (hard edges & distinct UVs).
// If omitTop is true, the +Y top face is omitted leaving a 4-edge open boundary loop.
func makeHFillCubeMesh(omitTop bool) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		// -Y (bottom)
		{n: math3d.Vec3{Y: -1}, verts: [4]math3d.Vec3{v3(0, 0, 0), v3(1, 0, 0), v3(1, 0, 1), v3(0, 0, 1)}},
		// +Z (front)
		{n: math3d.Vec3{Z: 1}, verts: [4]math3d.Vec3{v3(0, 0, 1), v3(1, 0, 1), v3(1, 1, 1), v3(0, 1, 1)}},
		// -Z (back)
		{n: math3d.Vec3{Z: -1}, verts: [4]math3d.Vec3{v3(1, 0, 0), v3(0, 0, 0), v3(0, 1, 0), v3(1, 1, 0)}},
		// +X (right)
		{n: math3d.Vec3{X: 1}, verts: [4]math3d.Vec3{v3(1, 0, 1), v3(1, 0, 0), v3(1, 1, 0), v3(1, 1, 1)}},
		// -X (left)
		{n: math3d.Vec3{X: -1}, verts: [4]math3d.Vec3{v3(0, 0, 0), v3(0, 0, 1), v3(0, 1, 1), v3(0, 1, 0)}},
	}
	if !omitTop {
		// +Y (top)
		faces = append(faces, face{
			n:     math3d.Vec3{Y: 1},
			verts: [4]math3d.Vec3{v3(0, 1, 1), v3(1, 1, 1), v3(1, 1, 0), v3(0, 1, 0)},
		})
	}

	var m render3d.Mesh
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.verts[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvQuad[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// makeHFillOpenCylinder builds an open cylinder barrel (no top or bottom caps) with a UV seam split along angle 0.
func makeHFillOpenCylinder(segments int, radius, height float64) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= segments; i++ {
		u := float64(i) / float64(segments)
		ang := u * 2.0 * math.Pi
		cx, cz := math.Cos(ang), math.Sin(ang)
		px, pz := radius*cx, radius*cz
		n := math3d.Vec3{X: float32(cx), Y: 0, Z: float32(cz)}
		m.Positions = append(m.Positions,
			math3d.Vec3{X: float32(px), Y: 0, Z: float32(pz)},
			math3d.Vec3{X: float32(px), Y: float32(height), Z: float32(pz)},
		)
		m.Normals = append(m.Normals, n, n)
		m.UVs = append(m.UVs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := range segments {
		b0 := uint32(2 * i)
		t0 := uint32(2*i + 1)
		b1 := uint32(2 * (i + 1))
		t1 := uint32(2*(i+1) + 1)
		// Outward winding around +Y axis.
		m.Indices = append(m.Indices, b0, t0, t1, b0, t1, b1)
	}
	return m
}

// makeHFillOpenPrism builds an open-top, closed-bottom prism over a 2D CCW polygon in the XZ plane (looking from +Y).
func makeHFillOpenPrism(poly [][2]float64, height float64) render3d.Mesh {
	var m render3d.Mesh
	k := len(poly)
	// Side quads with outward normals.
	for i := range k {
		a := poly[i]
		b := poly[(i+1)%k]
		// Looking from +Y, CCW in (x, -z) means edge a->b has outward normal in XZ.
		dx := b[0] - a[0]
		dz := b[1] - a[1]
		// (dx, 0, dz) x (0, 1, 0) = (-dz, 0, dx)
		nx, nz := -dz, dx
		l := math.Hypot(nx, nz)
		if l > 1e-12 {
			nx /= l
			nz /= l
		}
		n := math3d.Vec3{X: float32(nx), Y: 0, Z: float32(nz)}
		base := uint32(len(m.Positions))
		m.Positions = append(m.Positions,
			math3d.Vec3{X: float32(a[0]), Y: 0, Z: float32(a[1])},
			math3d.Vec3{X: float32(b[0]), Y: 0, Z: float32(b[1])},
			math3d.Vec3{X: float32(b[0]), Y: float32(height), Z: float32(b[1])},
			math3d.Vec3{X: float32(a[0]), Y: float32(height), Z: float32(a[1])},
		)
		m.Normals = append(m.Normals, n, n, n, n)
		m.UVs = append(m.UVs,
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1},
		)
		// Bottom edge a->b, top edge b->a so outward normal matches (b-a) x (0,1,0) = (-dz, 0, dx).
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	// Close bottom face (y = 0) with outward -Y normal using earclipping on reversed polygon.
	bottomPts := make([][2]float64, k)
	for i := range k {
		bottomPts[i] = poly[i]
	}
	tris := hfillEarClip2D(bottomPts)
	base := uint32(len(m.Positions))
	for i := range k {
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(poly[i][0]), Y: 0, Z: float32(poly[i][1])})
		m.Normals = append(m.Normals, math3d.Vec3{Y: -1})
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(poly[i][0]), Y: float32(poly[i][1])})
	}
	for _, t := range tris {
		// Reversed relative to top (+Y) so bottom points -Y.
		m.Indices = append(m.Indices, base+uint32(t[0]), base+uint32(t[2]), base+uint32(t[1]))
	}
	return m
}

func hfillSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func hfillMergeMeshes(a, b render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{
		Positions: append(append([]math3d.Vec3(nil), a.Positions...), b.Positions...),
		Normals:   append(append([]math3d.Vec3(nil), a.Normals...), b.Normals...),
		UVs:       append(append([]math3d.Vec2(nil), a.UVs...), b.UVs...),
		Indices:   append([]uint32(nil), a.Indices...),
	}
	off := uint32(len(a.Positions))
	for _, idx := range b.Indices {
		out.Indices = append(out.Indices, idx+off)
	}
	return out
}

func TestHoleFillOpenCubeEarClipAndFan(t *testing.T) {
	openCube := makeHFillCubeMesh(true)
	origVerts := len(openCube.Positions)
	origTris := len(openCube.Indices) / 3

	// 1. Ear-clip mode (default).
	outEar, repEar, err := HoleFillMesh(openCube, DefaultHoleFillOptions())
	if err != nil {
		t.Fatalf("HoleFillMesh(earclip): %v", err)
	}
	if repEar.Mode != HoleFillModeEarClip {
		t.Fatalf("mode = %q, want %q", repEar.Mode, HoleFillModeEarClip)
	}
	if repEar.HolesFound != 1 || repEar.HolesFilled != 1 || repEar.HolesSkipped != 0 {
		t.Fatalf("earclip hole counts = %+v, want found=1 filled=1 skipped=0", repEar)
	}
	if repEar.BoundaryEdgesBefore != 4 || repEar.BoundaryEdgesAfter != 0 {
		t.Fatalf("earclip boundary edges = %d->%d, want 4->0", repEar.BoundaryEdgesBefore, repEar.BoundaryEdgesAfter)
	}
	if repEar.TrianglesAdded != 2 || repEar.VerticesAdded != 4 {
		t.Fatalf("earclip added = (%d tris, %d verts), want (2, 4)", repEar.TrianglesAdded, repEar.VerticesAdded)
	}
	if len(outEar.Indices)/3 != origTris+2 {
		t.Fatalf("earclip total tris = %d, want %d", len(outEar.Indices)/3, origTris+2)
	}
	volEar := hfillSignedVolume(outEar)
	if math.Abs(volEar-1.0) > 1e-4 {
		t.Fatalf("earclip signed volume = %.6f, want 1.0", volEar)
	}
	// Verify existing vertices are untouched and new cap vertices have +Y outward normals.
	for i := range origVerts {
		if outEar.Normals[i] != openCube.Normals[i] || outEar.UVs[i] != openCube.UVs[i] {
			t.Fatalf("existing vertex %d was modified", i)
		}
	}
	for i := origVerts; i < len(outEar.Normals); i++ {
		if math.Abs(float64(outEar.Normals[i].Y)-1.0) > 1e-4 {
			t.Fatalf("cap vertex %d normal = %+v, want (0, 1, 0)", i, outEar.Normals[i])
		}
	}

	// 2. Fan mode.
	outFan, repFan, err := HoleFillMesh(openCube, HoleFillOptions{Mode: HoleFillModeFan})
	if err != nil {
		t.Fatalf("HoleFillMesh(fan): %v", err)
	}
	if repFan.HolesFound != 1 || repFan.HolesFilled != 1 || repFan.BoundaryEdgesAfter != 0 {
		t.Fatalf("fan counts = %+v", repFan)
	}
	if repFan.TrianglesAdded != 4 || repFan.VerticesAdded != 5 {
		t.Fatalf("fan added = (%d tris, %d verts), want (4, 5)", repFan.TrianglesAdded, repFan.VerticesAdded)
	}
	volFan := hfillSignedVolume(outFan)
	if math.Abs(volFan-1.0) > 1e-4 {
		t.Fatalf("fan signed volume = %.6f, want 1.0", volFan)
	}
}

func TestHoleFillOpenCylinder(t *testing.T) {
	const segments = 16
	const radius = 0.5
	const height = 2.0
	cyl := makeHFillOpenCylinder(segments, radius, height)
	expectedVol := float64(segments) * 0.5 * radius * radius * math.Sin(2.0*math.Pi/float64(segments)) * height

	for _, mode := range []string{HoleFillModeEarClip, HoleFillModeFan} {
		out, rep, err := HoleFillMesh(cyl, HoleFillOptions{Mode: mode})
		if err != nil {
			t.Fatalf("HoleFillMesh(%s): %v", mode, err)
		}
		if rep.HolesFound != 2 || rep.HolesFilled != 2 || rep.HolesSkipped != 0 {
			t.Fatalf("%s cylinder holes = %+v, want found=2 filled=2", mode, rep)
		}
		if rep.BoundaryEdgesBefore != 2*segments || rep.BoundaryEdgesAfter != 0 {
			t.Fatalf("%s cylinder boundary edges = %d->%d, want %d->0", mode, rep.BoundaryEdgesBefore, rep.BoundaryEdgesAfter, 2*segments)
		}
		vol := hfillSignedVolume(out)
		if math.Abs(vol-expectedVol) > 1e-3 {
			t.Fatalf("%s cylinder signed volume = %.6f, want %.6f", mode, vol, expectedVol)
		}
	}
}

func TestHoleFillConcaveLShapeEarClip(t *testing.T) {
	// L-shaped polygon in XZ plane (CCW when viewed from +Y: x right, z down -> (x, -z) CCW).
	// Area = 2*2 - 1*1 = 3.0; height = 1.0 -> exact volume = 3.0.
	poly := [][2]float64{
		{0, 0},
		{0, 2},
		{1, 2},
		{1, 1},
		{2, 1},
		{2, 0},
	}
	prism := makeHFillOpenPrism(poly, 1.0)

	out, rep, err := HoleFillMesh(prism, HoleFillOptions{Mode: HoleFillModeEarClip})
	if err != nil {
		t.Fatalf("HoleFillMesh(concave): %v", err)
	}
	if rep.HolesFound != 1 || rep.HolesFilled != 1 || rep.BoundaryEdgesAfter != 0 {
		t.Fatalf("concave report = %+v", rep)
	}
	if rep.TrianglesAdded != 4 {
		t.Fatalf("concave triangles added = %d, want 4", rep.TrianglesAdded)
	}
	vol := hfillSignedVolume(out)
	if math.Abs(vol-3.0) > 1e-4 {
		t.Fatalf("concave signed volume = %.6f, want 3.0", vol)
	}
}

func TestHoleFillMaxEdgesFilter(t *testing.T) {
	// Combine a 4-edge open cube (shifted to x in [0,1]) and an 8-edge open-top octagonal prism (shifted to x in [3,5]).
	cube := makeHFillCubeMesh(true)

	oct := make([][2]float64, 8)
	for i := range 8 {
		ang := float64(i) * 2.0 * math.Pi / 8.0
		// CCW in (x, -z)
		oct[i] = [2]float64{4.0 + math.Cos(ang), -math.Sin(ang)}
	}
	prism := makeHFillOpenPrism(oct, 1.0)
	combined := hfillMergeMeshes(cube, prism)

	_, rep, err := HoleFillMesh(combined, HoleFillOptions{
		Mode:     HoleFillModeEarClip,
		MaxEdges: 4,
	})
	if err != nil {
		t.Fatalf("HoleFillMesh(max-edges=4): %v", err)
	}
	if rep.HolesFound != 2 || rep.HolesFilled != 1 || rep.HolesSkipped != 1 {
		t.Fatalf("max-edges=4 counts = %+v, want found=2 filled=1 skipped=1", rep)
	}
	if rep.BoundaryEdgesBefore != 12 || rep.BoundaryEdgesAfter != 8 {
		t.Fatalf("max-edges=4 boundary edges = %d->%d, want 12->8", rep.BoundaryEdgesBefore, rep.BoundaryEdgesAfter)
	}
}

func TestHoleFillClosedCubeUntouched(t *testing.T) {
	closed := makeHFillCubeMesh(false)
	out, rep, err := HoleFillMesh(closed, DefaultHoleFillOptions())
	if err != nil {
		t.Fatalf("HoleFillMesh(closed): %v", err)
	}
	if rep.HolesFound != 0 || rep.HolesFilled != 0 || rep.HolesSkipped != 0 {
		t.Fatalf("closed cube report = %+v, want 0 holes", rep)
	}
	if rep.BoundaryEdgesBefore != 0 || rep.BoundaryEdgesAfter != 0 || rep.TrianglesAdded != 0 || rep.VerticesAdded != 0 {
		t.Fatalf("closed cube modified unexpectedly: %+v", rep)
	}
	if len(out.Positions) != len(closed.Positions) || len(out.Indices) != len(closed.Indices) {
		t.Fatalf("closed cube geometry changed: verts %d->%d, indices %d->%d",
			len(closed.Positions), len(out.Positions), len(closed.Indices), len(out.Indices))
	}
}

func TestHoleFillBuiltGLBRoundTripAndDeterminism(t *testing.T) {
	buildOpenScene := func() *scenemodel.Built {
		m := makeHFillCubeMesh(true)
		n := len(m.Positions)
		skin := &scenemodel.PartSkin{
			Joints:  make([][4]uint16, n),
			Weights: make([]math3d.Vec4, n),
		}
		vcols := make([]math3d.Vec4, n)
		for i := range n {
			skin.Joints[i] = [4]uint16{0, 1, 0, 0}
			skin.Weights[i] = math3d.Vec4{X: 0.75, Y: 0.25}
			vcols[i] = math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1}
		}
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("open_cube")
		root.AddChild(node)
		joint0 := scene3d.NewNode("joint0")
		joint1 := scene3d.NewNode("joint1")
		root.AddChild(joint0)
		joint0.AddChild(joint1)
		modelSkin := &scenemodel.Skin{
			Joints: []*scene3d.Node{joint0, joint1},
			InverseBind: []math3d.Mat4{
				math3d.Mat4Identity(),
				math3d.Mat4Identity(),
			},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"open_cube": node},
			Skins:   []*scenemodel.Skin{modelSkin},
			Drawables: []*scenemodel.Drawable{
				{
					Node:   node,
					Object: "open_cube",
					Skin:   modelSkin,
					Parts: []scenemodel.Part{
						{
							Mesh:         m,
							MeshID:       1,
							MaterialID:   1,
							Material:     scenemodel.Material{Name: "cube_mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
							VertexColors: vcols,
							Skin:         skin,
						},
					},
				},
			},
		}
	}

	opts := HoleFillOptions{
		Mode:           HoleFillModeFan,
		RecalcTangents: true,
	}

	b1 := buildOpenScene()
	rep1, err := HoleFillBuilt(b1, opts)
	if err != nil {
		t.Fatalf("HoleFillBuilt #1: %v", err)
	}
	if rep1.HolesFilled != 1 || rep1.BoundaryEdgesAfter != 0 {
		t.Fatalf("HoleFillBuilt #1 report = %+v", rep1)
	}
	part1 := b1.Drawables[0].Parts[0]
	if len(part1.Mesh.Tangents) != len(part1.Mesh.Positions) {
		t.Fatalf("tangents len = %d, want %d", len(part1.Mesh.Tangents), len(part1.Mesh.Positions))
	}
	if part1.Skin == nil || len(part1.Skin.Joints) != len(part1.Mesh.Positions) {
		t.Fatalf("skin len mismatch after hole fill")
	}
	if len(part1.VertexColors) != len(part1.Mesh.Positions) {
		t.Fatalf("vertexColors len = %d, want %d", len(part1.VertexColors), len(part1.Mesh.Positions))
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}
	if _, err := gltf.Load(glb1, nil); err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}

	b2 := buildOpenScene()
	if _, err := HoleFillBuilt(b2, opts); err != nil {
		t.Fatalf("HoleFillBuilt #2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

func TestHoleFillFlipFacesInward(t *testing.T) {
	openCube := makeHFillCubeMesh(true)
	origVerts := len(openCube.Positions)
	origTris := len(openCube.Indices) / 3
	for _, mode := range []string{HoleFillModeEarClip, HoleFillModeFan} {
		out, rep, err := HoleFillMesh(openCube, HoleFillOptions{Mode: mode, Flip: true})
		if err != nil {
			t.Fatalf("HoleFillMesh(%s, flip): %v", mode, err)
		}
		// The flipped cap's rim edges run the same way as the walls beside them, which is inconsistent winding and no open edge.
		if !rep.Flip || rep.HolesFilled != 1 || rep.BoundaryEdgesAfter != 0 {
			t.Fatalf("%s flip report = %+v", mode, rep)
		}
		for i := origVerts; i < len(out.Normals); i++ {
			if math.Abs(float64(out.Normals[i].Y)+1.0) > 1e-4 {
				t.Fatalf("%s flipped cap vertex %d normal = %+v, want (0, -1, 0)", mode, i, out.Normals[i])
			}
		}
		// Every cap triangle winds so that its geometric normal points down, into the cube.
		for tri := origTris; tri < len(out.Indices)/3; tri++ {
			a := out.Positions[out.Indices[tri*3]]
			b := out.Positions[out.Indices[tri*3+1]]
			c := out.Positions[out.Indices[tri*3+2]]
			if n := b.Sub(a).Cross(c.Sub(a)); n.Y >= 0 {
				t.Fatalf("%s flipped cap triangle %d geometric normal = %+v, want -Y", mode, tri, n)
			}
		}
	}
}

// hfillSplitParts returns m, placed by t, as a built object of two parts, the second with the triangles second picks.
func hfillSplitParts(m render3d.Mesh, t math3d.Transform, second func(tri int) bool) *scenemodel.Built {
	root, n := scene3d.NewNode("root"), scene3d.NewNode("box")
	root.AddChild(n)
	n.SetLocal(t)
	parts := make([]scenemodel.Part, 2)
	for i := range parts {
		pm := m
		pm.Indices = nil
		for ti := range len(m.Indices) / 3 {
			if second(ti) == (i == 1) {
				pm.Indices = append(pm.Indices, m.Indices[ti*3:ti*3+3]...)
			}
		}
		parts[i] = scenemodel.Part{Mesh: pm, MaterialID: uint32(i)}
	}
	return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"box": n}, Drawables: []*scenemodel.Drawable{{Object: "box", Node: n, Parts: parts}}}
}

// TestHoleFillBuiltAcrossParts holds that the border between two materials is no hole, and that a hole running along both is capped once, facing out, wherever and however the object stands.
func TestHoleFillBuiltAcrossParts(t *testing.T) {
	turned := math3d.TransformIdentity()
	turned.Pos = math3d.Vec3{X: 3, Y: -2, Z: 5}
	turned.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 0.7)
	mirrored := turned
	mirrored.Scale = math3d.Vec3{X: -2, Y: 1, Z: 1}
	for name, at := range map[string]math3d.Transform{"identity": math3d.TransformIdentity(), "turned": turned, "mirrored": mirrored} {
		t.Run(name, func(t *testing.T) {
			// The bottom and the front of the box are one material, the other faces the second.
			second := func(tri int) bool { return tri >= 4 }
			rep, err := HoleFillBuilt(hfillSplitParts(makeHFillCubeMesh(false), at, second), HoleFillOptions{Mode: HoleFillModeEarClip})
			if err != nil || rep.HolesFound != 0 || rep.TrianglesAdded != 0 || rep.BoundaryEdgesBefore != 0 {
				t.Errorf("closed box of two materials: %+v, %v; want no hole", rep, err)
			}

			b := hfillSplitParts(makeHFillCubeMesh(true), at, second)
			rep, err = HoleFillBuilt(b, HoleFillOptions{Mode: HoleFillModeEarClip})
			if err != nil || rep.HolesFound != 1 || rep.HolesFilled != 1 || rep.TrianglesAdded != 2 || rep.BoundaryEdgesBefore != 4 || rep.BoundaryEdgesAfter != 0 {
				t.Fatalf("open box of two materials: %+v, %v; want one hole of 4 edges capped", rep, err)
			}
			whole := hfillMergeMeshes(b.Drawables[0].Parts[0].Mesh, b.Drawables[0].Parts[1].Mesh)
			if v := hfillSignedVolume(whole); math.Abs(v-1) > 1e-5 {
				t.Errorf("the capped box encloses %v, want 1", v)
			}
			// Three of the open edges are the second part's, so the cap is too.
			if n := len(b.Drawables[0].Parts[1].Mesh.Indices) / 3; n != 8 {
				t.Errorf("the second part has %d triangles, want 8", n)
			}
		})
	}
}

// TestHoleFillSkipsCracks holds that a T-junction, where one side of an edge has a vertex the other lacks, gets no cap without area.
func TestHoleFillSkipsCracks(t *testing.T) {
	m := makeHFillCubeMesh(false)
	// The front face is triangles 2 and 3 with vertices 4..7; a vertex halfway along its lower edge splits triangle 2.
	mid := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: 0.5, Z: 1})
	m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
	m.UVs = append(m.UVs, math3d.Vec2{X: 0.5})
	m.Indices[7] = mid
	m.Indices = append(m.Indices, mid, 5, 6)
	for i := range 8 {
		turned, turn := m, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1, Y: 2, Z: 3}.Norm(), 0.7*float32(i))
		turned.Positions = nil
		for _, p := range m.Positions {
			turned.Positions = append(turned.Positions, turn.RotateVec3(p))
		}
		out, rep, err := HoleFillMesh(turned, HoleFillOptions{Mode: HoleFillModeEarClip})
		if err != nil || rep.TrianglesAdded != 0 || len(out.Indices) != len(m.Indices) {
			t.Fatalf("turn %d: report %+v, %v; want no cap over the crack", i, rep, err)
		}
	}
}

// TestHoleFillCapHasNoSlivers caps a hole whose rim has corners along straight sides, standing every which way so that rounding puts them a hair off the line, without triangles that have no area.
func TestHoleFillCapHasNoSlivers(t *testing.T) {
	rim := [][2]float64{{0, 0}, {0.3, 0}, {0.55, 0}, {1.1, 0}, {1.1, 0.27}, {1.1, 0.4}, {0.6, 0.4}, {0.6, 0.65}, {0.6, 0.8}, {0.17, 0.8}, {0, 0.8}, {0, 0.35}}
	for i := range 24 {
		m := makeHFillOpenPrism(rim, 1)
		turn := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1, Y: 2, Z: 3}.Norm(), 0.25*float32(i))
		for v := range m.Positions {
			m.Positions[v] = turn.RotateVec3(m.Positions[v])
		}
		before := len(m.Indices)
		out, rep, err := HoleFillMesh(m, HoleFillOptions{Mode: HoleFillModeEarClip})
		if err != nil || rep.HolesFilled != 1 || rep.TrianglesAdded != len(rim)-2 || rep.BoundaryEdgesAfter != 0 {
			t.Fatalf("turn %d: report %+v, %v", i, rep, err)
		}
		for k := before; k < len(out.Indices); k += 3 {
			a, b, c := out.Positions[out.Indices[k]], out.Positions[out.Indices[k+1]], out.Positions[out.Indices[k+2]]
			if area := b.Sub(a).Cross(c.Sub(a)).Len() / 2; area < 1e-3 {
				t.Errorf("turn %d: cap triangle %v %v %v has area %v", i, a, b, c, area)
			}
		}
	}
}
