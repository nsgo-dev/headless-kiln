package sceneexportcamera

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxSphereScene is a smooth UV sphere of radius 1 on node "ball": a seam column that repeats the first one with other UVs, and one vertex per segment at each pole, all sharing positions and normals with their twins.
func fbxSphereScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	const rings, segs = 8, 12
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("ball")
	if err := root.AddChild(layer); err != nil {
		t.Fatal(err)
	}
	if err := layer.AddChild(n); err != nil {
		t.Fatal(err)
	}
	var m render3d.Mesh
	for i := range rings + 1 {
		theta := math.Pi * float64(i) / rings
		for j := range segs + 1 {
			phi := 2 * math.Pi * float64(j%segs) / segs
			p := math3d.Vec3{X: float32(math.Sin(theta) * math.Cos(phi)), Y: float32(math.Cos(theta)), Z: float32(math.Sin(theta) * math.Sin(phi))}
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, p)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / segs, Y: float32(i) / rings})
		}
	}
	at := func(i, j int) uint32 { return uint32(i*(segs+1) + j) }
	for i := range rings {
		for j := range segs {
			a, b, c, d := at(i, j), at(i, j+1), at(i+1, j+1), at(i+1, j)
			if i > 0 {
				m.Indices = append(m.Indices, a, b, c)
			}
			if i < rings-1 {
				m.Indices = append(m.Indices, a, c, d)
			}
		}
	}
	d := &scenemodel.Drawable{Node: n, Object: "ball", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, MaterialID: 1}}}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Nodes3D: nodes3D(layer, n)}
}

// fbxSmoothingOf encodes b with mode and returns its single mesh geometry and its smoothing element, nil when it has none.
func fbxSmoothingOf(t *testing.T, b *scenemodel.Built, mode scenefbx.FBXSmoothing, quads map[*scenemodel.Part]int) (geo, smoothing *scenefbx.FbxNode) {
	t.Helper()
	data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{FBXSmoothing: mode, Quads: quads})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	geos := d.Of("Geometry", "Mesh")
	if len(geos) != 1 {
		t.Fatalf("%d mesh geometries, want 1", len(geos))
	}
	geo = geos[0]
	smoothing = fbxChild(geo, "LayerElementSmoothing")
	var listed bool
	for _, le := range fbxAll(fbxChild(geo, "Layer"), "LayerElement") {
		listed = listed || fbxChild(le, "Type").Props[0] == "LayerElementSmoothing"
	}
	if listed != (smoothing != nil) {
		t.Errorf("layer lists smoothing %v, geometry has it %v", listed, smoothing != nil)
	}
	if smoothing != nil {
		if v := fbxChild(smoothing, "Version").Props[0]; v != int32(102) {
			t.Errorf("smoothing version %v, want 102", v)
		}
		if r := fbxChild(smoothing, "ReferenceInformationType").Props[0]; r != "Direct" {
			t.Errorf("smoothing reference %v, want Direct", r)
		}
	}
	return geo, smoothing
}

// fbxPolys splits a PolygonVertexIndex into polygons, each the polygon vertex index it starts at and its control points.
func fbxPolys(pvi []int32) (starts []int, polys [][]int) {
	var cur []int
	for i, v := range pvi {
		if len(cur) == 0 {
			starts = append(starts, i)
		}
		if v < 0 {
			polys = append(polys, append(cur, int(-v-1)))
			cur = nil
			continue
		}
		cur = append(cur, int(v))
	}
	return starts, polys
}

func TestEncodeFBXFaceSmoothingCube(t *testing.T) {
	b := fbxCubeScene(t)
	part := &b.Drawables[0].Parts[0]
	for _, tc := range []struct {
		name  string
		quads int
	}{{"triangles", 0}, {"quads", 6}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []scenefbx.FBXSmoothing{"", scenefbx.FBXSmoothingFace} {
				geo, sm := fbxSmoothingOf(t, b, mode, map[*scenemodel.Part]int{part: tc.quads})
				if sm == nil {
					t.Fatalf("mode %q wrote no smoothing", mode)
				}
				if m := fbxChild(sm, "MappingInformationType").Props[0]; m != "ByPolygon" {
					t.Errorf("mapping %v, want ByPolygon", m)
				}
				if fbxChild(geo, "Edges") != nil {
					t.Error("face smoothing wrote an Edges array")
				}
				pvi := fbxChild(geo, "PolygonVertexIndex").Props[0].([]int32)
				_, polys := fbxPolys(pvi)
				masks := fbxChild(sm, "Smoothing").Props[0].([]int32)
				if len(masks) != len(polys) {
					t.Fatalf("%d smoothing masks for %d polygons", len(masks), len(polys))
				}
				// Each cube face is one group; faces sharing an edge share no bit, and opposite faces never meet.
				faceMask := map[math3d.Vec3]int32{}
				for p, poly := range polys {
					nrm := part.Mesh.Normals[poly[0]]
					if masks[p] == 0 || masks[p]&(masks[p]-1) != 0 {
						t.Errorf("polygon %d mask %b, want one bit", p, masks[p])
					}
					if m, ok := faceMask[nrm]; ok && m != masks[p] {
						t.Errorf("face %v has masks %b and %b", nrm, m, masks[p])
					}
					faceMask[nrm] = masks[p]
				}
				for na, ma := range faceMask {
					for nb, mb := range faceMask {
						if na != nb && na.Dot(nb) == 0 && ma&mb != 0 {
							t.Errorf("adjacent faces %v and %v share bits %b", na, nb, ma&mb)
						}
					}
				}
			}
			var normals []math3d.Vec3
			var pvi []int32
			for _, poly := range sceneexportfbx.FbxPolygons(part.Mesh, tc.quads) {
				for k, v := range poly {
					idx := int32(v)
					if k == len(poly)-1 {
						idx = -idx - 1
					}
					pvi = append(pvi, idx)
					normals = append(normals, part.Mesh.Normals[v])
				}
			}
			if _, n := scenefbx.NewFBXTopology(part.Mesh.Positions, pvi, normals).Groups(); n != 6 {
				t.Errorf("%d smoothing groups, want 6", n)
			}
		})
	}
}

// fbxHardEdges returns the hard edges of an edge-smoothing geometry as welded position pairs, checking that Edges and Smoothing line up and that every edge starts at a polygon vertex.
func fbxHardEdges(t *testing.T, geo, sm *scenefbx.FbxNode) (hard map[[2]math3d.Vec3]bool, count int) {
	t.Helper()
	if m := fbxChild(sm, "MappingInformationType").Props[0]; m != "ByEdge" {
		t.Errorf("mapping %v, want ByEdge", m)
	}
	pvi := fbxChild(geo, "PolygonVertexIndex").Props[0].([]int32)
	verts := fbxChild(geo, "Vertices").Props[0].([]float64)
	edges := fbxChild(geo, "Edges").Props[0].([]int32)
	smooth := fbxChild(sm, "Smoothing").Props[0].([]int32)
	if len(edges) != len(smooth) {
		t.Fatalf("%d edges, %d smoothing flags", len(edges), len(smooth))
	}
	starts, polys := fbxPolys(pvi)
	// The edge a polygon vertex starts runs to the next corner of its polygon.
	edgeAt := map[int][2]int{}
	for p, poly := range polys {
		for k := range poly {
			edgeAt[starts[p]+k] = [2]int{poly[k], poly[(k+1)%len(poly)]}
		}
	}
	at := func(v int) math3d.Vec3 {
		return math3d.Vec3{X: float32(verts[3*v]), Y: float32(verts[3*v+1]), Z: float32(verts[3*v+2])}
	}
	seen := map[[2]int]bool{}
	hard = map[[2]math3d.Vec3]bool{}
	for i, e := range edges {
		cps, ok := edgeAt[int(e)]
		if !ok {
			t.Fatalf("edge %d names polygon vertex %d of %d", i, e, len(pvi))
		}
		key := [2]int{min(cps[0], cps[1]), max(cps[0], cps[1])}
		if seen[key] {
			t.Errorf("control point edge %v is listed twice", key)
		}
		seen[key] = true
		if smooth[i] != 0 && smooth[i] != 1 {
			t.Errorf("edge %d smoothing %d, want 0 or 1", i, smooth[i])
		}
		if smooth[i] == 0 {
			a, b := at(cps[0]), at(cps[1])
			if a.X > b.X || a.X == b.X && (a.Y > b.Y || a.Y == b.Y && a.Z > b.Z) {
				a, b = b, a
			}
			hard[[2]math3d.Vec3{a, b}] = true
			count++
		}
	}
	return hard, count
}

func TestEncodeFBXEdgeSmoothingCube(t *testing.T) {
	b := fbxCubeScene(t)
	part := &b.Drawables[0].Parts[0]
	for _, tc := range []struct {
		name         string
		quads, edges int
	}{{"triangles", 0, 30}, {"quads", 6, 24}} {
		t.Run(tc.name, func(t *testing.T) {
			geo, sm := fbxSmoothingOf(t, b, scenefbx.FBXSmoothingEdge, map[*scenemodel.Part]int{part: tc.quads})
			if sm == nil {
				t.Fatal("no smoothing written")
			}
			hard, count := fbxHardEdges(t, geo, sm)
			if len(hard) != 12 {
				t.Errorf("%d hard cube edges, want 12", len(hard))
			}
			// The unwelded faces list each cube edge once per face; in triangles the 6 face diagonals are the smooth edges.
			if n := len(fbxChild(geo, "Edges").Props[0].([]int32)); n != tc.edges || count != 24 {
				t.Errorf("%d edges, %d hard; want %d and 24", n, count, tc.edges)
			}
		})
	}
}

func TestEncodeFBXSmoothingSphere(t *testing.T) {
	b := fbxSphereScene(t)
	geo, sm := fbxSmoothingOf(t, b, scenefbx.FBXSmoothingFace, nil)
	masks := fbxChild(sm, "Smoothing").Props[0].([]int32)
	for p, m := range masks {
		if m != masks[0] {
			t.Fatalf("polygon %d mask %b, polygon 0 %b; want one group", p, m, masks[0])
		}
	}
	pvi := fbxChild(geo, "PolygonVertexIndex").Props[0].([]int32)
	m := b.Drawables[0].Parts[0].Mesh
	var normals []math3d.Vec3
	for _, v := range pvi {
		normals = append(normals, m.Normals[scenefbx.FbxControlPoint(v)])
	}
	if _, n := scenefbx.NewFBXTopology(m.Positions, pvi, normals).Groups(); n != 1 {
		t.Errorf("%d smoothing groups, want 1", n)
	}

	geo, sm = fbxSmoothingOf(t, b, scenefbx.FBXSmoothingEdge, nil)
	if hard, count := fbxHardEdges(t, geo, sm); count != 0 {
		t.Errorf("%d hard edges on a smooth sphere: %v", count, hard)
	}
}

func TestEncodeFBXSmoothingOff(t *testing.T) {
	geo, sm := fbxSmoothingOf(t, fbxCubeScene(t), scenefbx.FBXSmoothingOff, nil)
	if sm != nil || fbxChild(geo, "Edges") != nil {
		t.Error("smoothing off still wrote smoothing")
	}
	if _, _, _, err := EncodeFBX(fbxCubeScene(t), nil, sceneexportsolid.SolidOptions{FBXSmoothing: "groups"}); err == nil {
		t.Error("unknown smoothing mode accepted")
	}
}

func TestEncodeFBXSmoothingDeterministic(t *testing.T) {
	for _, mode := range []scenefbx.FBXSmoothing{scenefbx.FBXSmoothingFace, scenefbx.FBXSmoothingEdge} {
		enc := func() []byte {
			data, _, _, err := EncodeFBX(fbxSphereScene(t), nil, sceneexportsolid.SolidOptions{FBXSmoothing: mode})
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		if a, b := enc(), enc(); !bytes.Equal(a, b) {
			t.Errorf("two %s encodes of the same scene differ", mode)
		}
	}
}
