package authormeshcolorbake

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

func proxyBoxTris(minX, minY, minZ, maxX, maxY, maxZ float64) [][3]cadcore.Vec3 {
	v := [8]cadcore.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	idx := [12][3]int{
		{0, 2, 1}, {0, 3, 2}, // -Z
		{4, 5, 6}, {4, 6, 7}, // +Z
		{0, 1, 5}, {0, 5, 4}, // -Y
		{2, 6, 7}, {2, 7, 3}, // +Y
		{0, 4, 7}, {0, 7, 3}, // -X
		{1, 2, 6}, {1, 6, 5}, // +X
	}
	tris := make([][3]cadcore.Vec3, len(idx))
	for i, t := range idx {
		tris[i] = [3]cadcore.Vec3{v[t[0]], v[t[1]], v[t[2]]}
	}
	return tris
}

// proxyLShapeTris builds a concave L-shaped solid of two perpendicular arms:
// [0,2]x[0,1]x[0,0.6] and [0,0.6]x[0,1]x[0.6,2].
func proxyLShapeTris() [][3]cadcore.Vec3 {
	var tris [][3]cadcore.Vec3
	tris = append(tris, proxyBoxTris(0, 0, 0, 2.0, 1.0, 0.6)...)
	tris = append(tris, proxyBoxTris(0, 0, 0.6, 0.6, 1.0, 2.0)...)
	return tris
}

// proxyUVSphereTris builds a high-vertex convex UV sphere for testing max-hull-verts decimation.
func proxyUVSphereTris(radius float64, rings, segs int) [][3]cadcore.Vec3 {
	var tris [][3]cadcore.Vec3
	pt := func(r, s int) cadcore.Vec3 {
		phi := math.Pi * float64(r) / float64(rings)
		theta := 2 * math.Pi * float64(s%segs) / float64(segs)
		return cadcore.Vec3{
			X: radius * math.Sin(phi) * math.Cos(theta),
			Y: radius * math.Cos(phi),
			Z: radius * math.Sin(phi) * math.Sin(theta),
		}
	}
	for r := range rings {
		for s := range segs {
			p00 := pt(r, s)
			p01 := pt(r, s+1)
			p10 := pt(r+1, s)
			p11 := pt(r+1, s+1)
			if r > 0 {
				tris = append(tris, [3]cadcore.Vec3{p00, p01, p11})
			}
			if r < rings-1 {
				tris = append(tris, [3]cadcore.Vec3{p00, p11, p10})
			}
		}
	}
	return tris
}

func loadTestGLBScene(t *testing.T, path string) *sceneclothedit1.Scene {
	t.Helper()
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	wrapper := filepath.Join(dir, "wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("proxy", "proxy", base), scenecore2.LoadOptions{
		AssetRoot: dir,
	})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("loadTestGLBScene(%s): err=%v diags=%v", path, err, ds)
	}
	return sc
}

func TestBakePhysicsProxy_ConvexCubeStaysSingleHull(t *testing.T) {
	tris := proxyBoxTris(0, 0, 0, 1, 1, 1)
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:         authormeshchest.ProxyModeVHACD,
		MaxHulls:     8,
		MaxHullVerts: 64,
		Concavity:    0.05,
		Resolution:   24,
		Prefix:       "UCX",
		BaseName:     "Crate",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles: %v", err)
	}
	if m.HullCount != 1 || len(m.Hulls) != 1 {
		t.Fatalf("expected convex cube to stay 1 hull, got %d", m.HullCount)
	}
	h := m.Hulls[0]
	if h.Name != "UCX_Crate_00" {
		t.Fatalf("expected name UCX_Crate_00, got %q", h.Name)
	}
	if h.Kind != "convex" {
		t.Fatalf("expected kind convex, got %q", h.Kind)
	}
	if math.Abs(h.Volume-1.0) > 0.02 {
		t.Fatalf("expected cube hull volume ~1.0, got %v", h.Volume)
	}
	if h.Concavity > 0.05 {
		t.Fatalf("expected cube concavity <= 0.05, got %v", h.Concavity)
	}
}

func TestBakePhysicsProxy_LShapeConcaveDecomposition(t *testing.T) {
	tris := proxyLShapeTris()
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:         authormeshchest.ProxyModeVHACD,
		MaxHulls:     8,
		MaxHullVerts: 64,
		Concavity:    0.05,
		Resolution:   32,
		Prefix:       "UCX",
		BaseName:     "LWall",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles: %v", err)
	}
	if m.HullCount < 2 {
		t.Fatalf("expected L-shape to decompose into >=2 hulls, got %d", m.HullCount)
	}
	if m.HullCount > 8 {
		t.Fatalf("expected <= max-hulls (8), got %d", m.HullCount)
	}
	if !(m.TotalColliderVolume < m.SingleHullVolume) {
		t.Fatalf("expected decomposed volume (%v) strictly lower than single hull (%v)", m.TotalColliderVolume, m.SingleHullVolume)
	}
	if !(m.ConcavityImprovementRatio > 0.1) {
		t.Fatalf("expected meaningful concavity improvement ratio (>0.1), got %v", m.ConcavityImprovementRatio)
	}
	for i, h := range m.Hulls {
		wantPrefix := "UCX_LWall_"
		if !strings.HasPrefix(h.Name, wantPrefix) {
			t.Errorf("hull %d: expected prefix %q, got %q", i, wantPrefix, h.Name)
		}
		if h.VertexCount < 4 || h.VertexCount > 64 {
			t.Errorf("hull %d: vertex count %d out of [4, 64]", i, h.VertexCount)
		}
		if h.TriangleCount < 4 {
			t.Errorf("hull %d: triangle count %d < 4", i, h.TriangleCount)
		}
	}
}

func TestBakePhysicsProxy_MaxHullVertsCompliance(t *testing.T) {
	// High-vertex UV sphere (>100 vertices) must be decimated to <= 16 vertices.
	tris := proxyUVSphereTris(1.0, 12, 16)
	const limit = 16
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:         authormeshchest.ProxyModeVHACD,
		MaxHulls:     4,
		MaxHullVerts: limit,
		Concavity:    0.1,
		Resolution:   20,
		Prefix:       "UCX",
		BaseName:     "Orb",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles: %v", err)
	}
	for i, h := range m.Hulls {
		if h.VertexCount > limit {
			t.Fatalf("hull %d exceeded max-hull-verts (%d): got %d", i, limit, h.VertexCount)
		}
		if h.VertexCount < 4 {
			t.Fatalf("hull %d has fewer than 4 vertices: %d", i, h.VertexCount)
		}
	}

	glb, err := authormeshchest.EncodePhysicsProxyGLB(m)
	if err != nil {
		t.Fatalf("EncodePhysicsProxyGLB: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "orb_proxy.glb")
	if err := os.WriteFile(tmp, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	sc := loadTestGLBScene(t, tmp)
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			if len(p.Mesh.Positions) > limit {
				t.Fatalf("GLB node %q has %d vertices, exceeding limit %d", d.Object, len(p.Mesh.Positions), limit)
			}
		}
	}
}

func TestBakePhysicsProxy_BoxesMode(t *testing.T) {
	tris := proxyLShapeTris()
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:       authormeshchest.ProxyModeBoxes,
		MaxHulls:   6,
		Concavity:  0.05,
		Resolution: 32,
		Prefix:     "UCX",
		BaseName:   "LWall",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles boxes: %v", err)
	}
	if m.HullCount < 2 {
		t.Fatalf("expected >=2 boxes for L-shape, got %d", m.HullCount)
	}
	if !(m.TotalColliderVolume < m.SingleHullVolume) {
		t.Fatalf("expected boxes volume (%v) < single hull volume (%v)", m.TotalColliderVolume, m.SingleHullVolume)
	}
	for i, h := range m.Hulls {
		if h.Kind != "box" {
			t.Errorf("hull %d: expected kind box, got %q", i, h.Kind)
		}
		if h.OBB == nil {
			t.Errorf("hull %d: missing OBB parameters", i)
		}
		if h.VertexCount != 8 || h.TriangleCount != 12 {
			t.Errorf("hull %d: expected 8 verts / 12 tris for box, got %d / %d", i, h.VertexCount, h.TriangleCount)
		}
	}
}

func TestBakePhysicsProxy_CapsulesMode(t *testing.T) {
	// Two elongated perpendicular arms forming an L-shape.
	tris := proxyLShapeTris()
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:       authormeshchest.ProxyModeCapsules,
		MaxHulls:   6,
		Concavity:  0.05,
		Resolution: 24,
		Prefix:     "UCX",
		BaseName:   "Pipe",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles capsules: %v", err)
	}
	if m.HullCount < 2 {
		t.Fatalf("expected >=2 capsules/spheres for L-shape, got %d", m.HullCount)
	}
	for i, h := range m.Hulls {
		if h.Kind != "capsule" && h.Kind != "sphere" {
			t.Errorf("hull %d: expected capsule or sphere, got %q", i, h.Kind)
		}
		if h.Kind == "capsule" && (h.Capsule == nil || h.Capsule.Radius <= 0) {
			t.Errorf("hull %d: invalid capsule params %+v", i, h.Capsule)
		}
		if h.Kind == "sphere" && (h.Sphere == nil || h.Sphere.Radius <= 0) {
			t.Errorf("hull %d: invalid sphere params %+v", i, h.Sphere)
		}
	}
}

func TestBakePhysicsProxy_GLBRoundTripAndOutwardNormals(t *testing.T) {
	tris := proxyLShapeTris()
	m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{
		Mode:         authormeshchest.ProxyModeVHACD,
		MaxHulls:     8,
		MaxHullVerts: 64,
		Concavity:    0.05,
		Resolution:   32,
		Prefix:       "UCX",
		BaseName:     "Arch",
	})
	if err != nil {
		t.Fatalf("BakePhysicsProxyTriangles: %v", err)
	}
	glb, err := authormeshchest.EncodePhysicsProxyGLB(m)
	if err != nil {
		t.Fatalf("EncodePhysicsProxyGLB: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "colliders.glb")
	if err := os.WriteFile(tmp, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	sc := loadTestGLBScene(t, tmp)
	if len(sc.Built.Drawables) != m.HullCount {
		t.Fatalf("expected %d drawables in GLB, got %d", m.HullCount, len(sc.Built.Drawables))
	}

	seen := make(map[string]bool)
	for _, d := range sc.Built.Drawables {
		nodeName := ""
		if d.Node != nil {
			nodeName = d.Node.Name
		}
		seen[nodeName] = true
		if len(d.Parts) != 1 {
			t.Fatalf("node %q: expected 1 part, got %d", nodeName, len(d.Parts))
		}
		mesh := d.Parts[0].Mesh
		if len(mesh.Positions) == 0 || len(mesh.Normals) != len(mesh.Positions) || len(mesh.Indices) == 0 {
			t.Fatalf("node %q: invalid mesh buffers (pos=%d norm=%d idx=%d)", nodeName, len(mesh.Positions), len(mesh.Normals), len(mesh.Indices))
		}
		var cx, cy, cz float64
		for _, p := range mesh.Positions {
			cx += float64(p.X)
			cy += float64(p.Y)
			cz += float64(p.Z)
		}
		nPos := float64(len(mesh.Positions))
		cx, cy, cz = cx/nPos, cy/nPos, cz/nPos
		for i, p := range mesh.Positions {
			n := mesh.Normals[i]
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Errorf("node %q vert %d: normal not unit length (%v)", nodeName, i, nLen)
			}
			dx, dy, dz := float64(p.X)-cx, float64(p.Y)-cy, float64(p.Z)-cz
			dot := dx*float64(n.X) + dy*float64(n.Y) + dz*float64(n.Z)
			if dot <= 0 {
				t.Errorf("node %q vert %d: normal points inward (dot=%v)", nodeName, i, dot)
			}
		}
	}
	for _, h := range m.Hulls {
		if !seen[h.Name] {
			t.Errorf("missing expected GLB node %q (have %v)", h.Name, seen)
		}
	}
}

func TestBakePhysicsProxy_Deterministic(t *testing.T) {
	tris := proxyLShapeTris()
	opts := authormeshchest.ProxyOptions{
		Mode:         authormeshchest.ProxyModeVHACD,
		MaxHulls:     8,
		MaxHullVerts: 64,
		Concavity:    0.05,
		Resolution:   24,
		Prefix:       "UCX",
		BaseName:     "Det",
	}
	m1, err := authormeshchest.BakePhysicsProxyTriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	m2, err := authormeshchest.BakePhysicsProxyTriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	j1, _ := json.Marshal(m1)
	j2, _ := json.Marshal(m2)
	if !bytes.Equal(j1, j2) {
		t.Fatalf("non-deterministic manifest:\n1: %s\n2: %s", j1, j2)
	}
	g1, err := authormeshchest.EncodePhysicsProxyGLB(m1)
	if err != nil {
		t.Fatalf("glb 1: %v", err)
	}
	g2, err := authormeshchest.EncodePhysicsProxyGLB(m2)
	if err != nil {
		t.Fatalf("glb 2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("non-deterministic GLB bytes (len1=%d len2=%d)", len(g1), len(g2))
	}
}

// proxyFourArmTris is a closed smooth body with four thick arms of different directions and lengths, about 4*segs*segs triangles.
func proxyFourArmTris(segs int) [][3]cadcore.Vec3 {
	pt := func(i, j int) cadcore.Vec3 {
		lat, lon := math.Pi*float64(i)/float64(segs), math.Pi*float64(j%(2*segs))/float64(segs)
		u := cadcore.Vec3{X: math.Sin(lat) * math.Cos(lon), Y: math.Cos(lat), Z: -math.Sin(lat) * math.Sin(lon)}
		if i == 0 || i == segs {
			u = cadcore.Vec3{Y: math.Copysign(1, math.Cos(lat))}
		}
		r := 0.35
		for _, arm := range []cadcore.Vec3{{X: 1, Y: 0.1, Z: 0.2}, {X: -0.6, Y: 0.9, Z: 0.1}, {X: -0.3, Y: -0.5, Z: 0.8}, {X: 0.1, Y: -0.8, Z: -0.9}} {
			r += arm.Len() * math.Exp(14*(u.Dot(arm.Norm())-1))
		}
		return u.Scale(r)
	}
	var tris [][3]cadcore.Vec3
	for i := range segs {
		for j := range 2 * segs {
			a, b, c, d := pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1)
			if i < segs-1 {
				tris = append(tris, [3]cadcore.Vec3{a, b, c})
			}
			if i > 0 {
				tris = append(tris, [3]cadcore.Vec3{a, c, d})
			}
		}
	}
	return tris
}

// TestBakePhysicsProxy_DenseMesh bakes a smooth body of 20,000 triangles, enough for the search to weigh the cuts by the farthest points of their sides instead of by exact hulls. The hulls must be those of the same body with 3,500 triangles, whose cuts are weighed exactly, and all colliders the same on one CPU core as on several.
func TestBakePhysicsProxy_DenseMesh(t *testing.T) {
	coarse, dense := proxyFourArmTris(30), proxyFourArmTris(72)
	if 3*len(dense) < collision.CutterMinCorners {
		t.Fatalf("%d triangles are too few to weigh cuts by farthest points", len(dense))
	}
	bake := func(tris [][3]cadcore.Vec3, mode authormeshchest.ProxyMode, hulls int) *authormeshchest.PhysicsProxyManifest {
		t.Helper()
		m, err := authormeshchest.BakePhysicsProxyTriangles(tris, authormeshchest.ProxyOptions{Mode: mode, MaxHulls: hulls, Concavity: 0.05})
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		return m
	}
	a, b := bake(coarse, authormeshchest.ProxyModeVHACD, 4), bake(dense, authormeshchest.ProxyModeVHACD, 4)
	if a.HullCount != b.HullCount || math.Abs(b.TotalColliderVolume/a.TotalColliderVolume-1) > 0.03 {
		t.Errorf("%d hulls of %g m³ on the dense body, %d of %g m³ on the coarse one", b.HullCount, b.TotalColliderVolume, a.HullCount, a.TotalColliderVolume)
	}
	for mode, hulls := range map[authormeshchest.ProxyMode]int{authormeshchest.ProxyModeVHACD: 2, authormeshchest.ProxyModeBoxes: 2, authormeshchest.ProxyModeCapsules: 2} {
		parallel := bake(dense, mode, hulls)
		cores := runtime.GOMAXPROCS(1)
		serial := bake(dense, mode, hulls)
		runtime.GOMAXPROCS(cores)
		if !reflect.DeepEqual(serial, parallel) {
			t.Errorf("%s: the colliders depend on the number of CPU cores", mode)
		}
	}
}
