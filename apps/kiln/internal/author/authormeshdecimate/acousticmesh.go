package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A level's acoustic mesh: the static triangles navcollide gathers, its small pieces dropped as navcollide drops them, and the rest simplified by the same QEM decimator with one part per acoustic material and the borders between materials locked, so every triangle keeps the material it had.

// AcousticMeshOptions configures BuildAcousticMesh.
type AcousticMeshOptions struct {
	// DropSmallerThan drops every connected piece of an object whose bounding box is smaller than this on all three axes, in metres.
	DropSmallerThan float64
	// MaxError is how far in metres simplification may move a surface.
	MaxError float64
}

// AcousticMeshInput is the triangles BuildAcousticMesh merges, each with the object it belongs to and its material, an index the caller defines.
type AcousticMeshInput struct {
	Tris        [][3][3]float64
	TriObject   []int
	TriMaterial []int
}

// AcousticMesh is a simplified acoustic mesh in world space, each triangle with the material index it came in with.
type AcousticMesh struct {
	Positions   [][3]float64
	Indices     []uint32
	TriMaterial []int
	// PiecesDropped and TrianglesDropped count what DropSmallerThan removed.
	PiecesDropped    int
	TrianglesDropped int
}

// BuildAcousticMesh merges in into one simplified mesh, keeping every triangle's material.
func BuildAcousticMesh(in AcousticMeshInput, opts AcousticMeshOptions) (*AcousticMesh, error) {
	if math.IsNaN(opts.MaxError) || math.IsInf(opts.MaxError, 0) || opts.MaxError <= 0 {
		return nil, fmt.Errorf("acoustics: max-error must be a finite number above 0, got %v", opts.MaxError)
	}
	if math.IsNaN(opts.DropSmallerThan) || math.IsInf(opts.DropSmallerThan, 0) || opts.DropSmallerThan < 0 {
		return nil, fmt.Errorf("acoustics: drop-smaller-than must be a finite number of at least 0, got %v", opts.DropSmallerThan)
	}
	if len(in.TriObject) != len(in.Tris) || len(in.TriMaterial) != len(in.Tris) {
		return nil, errors.New("acoustics: every triangle needs an object and a material")
	}
	tris := make([]ncolTri, 0, len(in.Tris))
	for i, t := range in.Tris {
		if _, area := mdcmTriangleNormalArea(t[0], t[1], t[2]); !(area > 0) {
			continue
		}
		tris = append(tris, ncolTri{p: t, piece: in.TriObject[i], tag: in.TriMaterial[i]})
	}
	if len(tris) == 0 {
		return nil, errors.New("acoustics: the level has no static visible triangles")
	}
	before := len(tris)
	out := &AcousticMesh{}
	tris, out.PiecesDropped = ncolDropClutter(tris, opts.DropSmallerThan)
	out.TrianglesDropped = before - len(tris)
	if len(tris) == 0 {
		return nil, fmt.Errorf("acoustics: every piece is smaller than drop-smaller-than %v", opts.DropSmallerThan)
	}

	// One part per material, in the order materials first appear.
	var order []int
	partOf := map[int]int{}
	var parts []scenemodel.Part
	var idx []map[[3]float32]uint32
	for _, t := range tris {
		pi, ok := partOf[t.tag]
		if !ok {
			pi = len(parts)
			partOf[t.tag] = pi
			order = append(order, t.tag)
			parts = append(parts, scenemodel.Part{MeshID: uint32(pi + 1), MaterialID: uint32(pi + 1)})
			idx = append(idx, map[[3]float32]uint32{})
		}
		p := &parts[pi]
		for _, v := range t.p {
			q := [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
			i, ok := idx[pi][q]
			if !ok {
				i = uint32(len(p.Mesh.Positions))
				idx[pi][q] = i
				p.Mesh.Positions = append(p.Mesh.Positions, math3d.Vec3{X: q[0], Y: q[1], Z: q[2]})
			}
			p.Mesh.Indices = append(p.Mesh.Indices, i)
		}
	}
	node := scene3d.NewNode("acoustics")
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: "acoustics", Parts: parts}}}
	dopts := DefaultMeshDecimateOptions()
	dopts.Ratio = mdcmMinRatio
	dopts.MaxError = opts.MaxError * opts.MaxError
	dopts.LockPartBorders = true
	dopts.RecomputeNormals = false
	if _, err := DecimateMeshBuilt(b, dopts); err != nil {
		return nil, err
	}

	weld := map[math3d.Vec3]uint32{}
	for pi, p := range b.Drawables[0].Parts {
		for _, t := range mdcmExtractTriangles(&p.Mesh) {
			var tri [3]uint32
			for c, vi := range t {
				v := p.Mesh.Positions[vi]
				i, ok := weld[v]
				if !ok {
					i = uint32(len(out.Positions))
					weld[v] = i
					out.Positions = append(out.Positions, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
				}
				tri[c] = i
			}
			if tri[0] == tri[1] || tri[1] == tri[2] || tri[2] == tri[0] {
				continue
			}
			out.Indices = append(out.Indices, tri[:]...)
			out.TriMaterial = append(out.TriMaterial, order[pi])
		}
	}
	if len(out.Indices) == 0 {
		return nil, errors.New("acoustics: simplification left no triangles")
	}
	return out, nil
}

// AcousticGLBMaterial is how EncodeAcousticGLB names and colours one material index.
type AcousticGLBMaterial struct {
	Name  string
	Color [3]float64
}

// EncodeAcousticGLB encodes m as a binary glTF with one node, acoustics, and one primitive per material, named and coloured by mats, which is indexed by the mesh's material indices.
func EncodeAcousticGLB(m *AcousticMesh, mats []AcousticGLBMaterial) ([]byte, error) {
	if m == nil || len(m.Indices) == 0 {
		return nil, errors.New("acoustics: empty mesh")
	}
	var parts []scenemodel.Part
	partOf := map[int]int{}
	remap := []map[uint32]uint32{}
	for ti, mi := range m.TriMaterial {
		if mi < 0 || mi >= len(mats) {
			return nil, fmt.Errorf("acoustics: triangle %d has material %d of %d", ti, mi, len(mats))
		}
		pi, ok := partOf[mi]
		if !ok {
			pi = len(parts)
			partOf[mi] = pi
			c := mats[mi].Color
			parts = append(parts, scenemodel.Part{
				MeshID:     uint32(pi + 1),
				MaterialID: uint32(pi + 1),
				Material: scenemodel.Material{
					Name:      mats[mi].Name,
					BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1},
					Roughness: 0.9,
				},
			})
			remap = append(remap, map[uint32]uint32{})
		}
		p := &parts[pi]
		for c := range 3 {
			vi := m.Indices[3*ti+c]
			ni, ok := remap[pi][vi]
			if !ok {
				ni = uint32(len(p.Mesh.Positions))
				remap[pi][vi] = ni
				v := m.Positions[vi]
				p.Mesh.Positions = append(p.Mesh.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
			}
			p.Mesh.Indices = append(p.Mesh.Indices, ni)
		}
	}
	for i := range parts {
		mdcmRecalcSmoothNormals(&parts[i].Mesh)
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("acoustics")
	if err := root.AddChild(n); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"acoustics": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "acoustics", Parts: parts}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return sceneexportglb.EncodeGLBFull(b, nil)
}
