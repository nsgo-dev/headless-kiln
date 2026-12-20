package kitgridmap

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LibraryGLB writes the items as a mesh library: a .glb whose root holds one node per item, in order, named after it and drawing one mesh, each of its parts' models loaded with NSGo Game's scene model and baked into the item's frame. NSGo Game names a library item after its node and reads only the node's mesh, never its transform, which is why the parts are baked. Parts of one model file share its materials.
func LibraryGLB(items []Item) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	models := map[string][]modelPart{}
	type matKey struct {
		file string
		id   uint32
	}
	mats := map[matKey]uint32{}
	var meshes uint32
	for _, it := range items {
		if _, dup := built.Objects[it.Name]; dup || it.Name == "" {
			return nil, fmt.Errorf("kitgridmap: item %q is unnamed or listed twice", it.Name)
		}
		n := scene3d.NewNode(it.Name)
		if err := root.AddChild(n); err != nil {
			return nil, err
		}
		d := &scenemodel.Drawable{Node: n}
		for _, p := range it.Parts {
			src, ok := models[p.File]
			if !ok {
				var err error
				if src, err = loadModel(p.File); err != nil {
					return nil, fmt.Errorf("kitgridmap: item %s: %w", it.Name, err)
				}
				models[p.File] = src
			}
			for _, s := range src {
				part := scenemodel.Part{
					Mesh:         transformMesh(s.part.Mesh, p.Local.Mul(s.world)),
					VertexColors: s.part.VertexColors,
					Material:     s.part.Material,
					MeshID:       meshes,
				}
				part.Material.Name = s.part.MaterialExportName()
				k := matKey{p.File, s.part.MaterialID}
				id, ok := mats[k]
				if !ok {
					id = uint32(len(mats))
					mats[k] = id
				}
				part.MaterialID = id
				meshes++
				d.Parts = append(d.Parts, part)
			}
		}
		if len(d.Parts) == 0 {
			return nil, fmt.Errorf("kitgridmap: item %s draws nothing", it.Name)
		}
		built.Objects[it.Name] = n
		built.Drawables = append(built.Drawables, d)
	}
	built.Meshes, built.Materials = int(meshes), len(mats)
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, fmt.Errorf("kitgridmap: mesh library: %w", err)
	}
	return glb, nil
}

// modelPart is one part of a loaded model and the world transform of the node drawing it.
type modelPart struct {
	part  scenemodel.Part
	world math3d.Mat4
}

// loadModel builds the model file as a one-object NSGo Game scene, rooted at the file's directory, and lists the parts of its visible rigid drawables.
func loadModel(file string) ([]modelPart, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "piece",
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "piece", Model: filepath.Base(abs)}}}},
	}
	b, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(filepath.Dir(abs))))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var out []modelPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		if d.Skin != nil {
			return nil, fmt.Errorf("%s is skinned; a mesh library item is rigid", file)
		}
		w := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			if p.Skin != nil {
				return nil, fmt.Errorf("%s is skinned; a mesh library item is rigid", file)
			}
			out = append(out, modelPart{part: p, world: w})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s draws nothing", file)
	}
	return out, nil
}

// transformMesh is a copy of mesh with m baked in: positions by m, normals by its inverse transpose and tangents by its upper 3x3, renormalized, and the winding and tangent handedness flipped when m mirrors.
func transformMesh(mesh render3d.Mesh, m math3d.Mat4) render3d.Mesh {
	out := mesh
	var a [3][3]float64
	for r := range 3 {
		for c := range 3 {
			a[r][c] = float64(m[c*4+r])
		}
	}
	det := a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	// The inverse transpose is the cofactor matrix over the determinant; normalizing drops the determinant's magnitude but keeps its sign.
	var n [3][3]float64
	for r := range 3 {
		for c := range 3 {
			r1, r2, c1, c2 := (r+1)%3, (r+2)%3, (c+1)%3, (c+2)%3
			n[r][c] = (a[r1][c1]*a[r2][c2] - a[r1][c2]*a[r2][c1]) / det
		}
	}
	mul := func(mt [3][3]float64, v math3d.Vec3) [3]float64 {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		return [3]float64{mt[0][0]*x + mt[0][1]*y + mt[0][2]*z, mt[1][0]*x + mt[1][1]*y + mt[1][2]*z, mt[2][0]*x + mt[2][1]*y + mt[2][2]*z}
	}
	unit := func(v [3]float64) math3d.Vec3 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l == 0 {
			return math3d.Vec3{}
		}
		return math3d.Vec3{X: float32(v[0] / l), Y: float32(v[1] / l), Z: float32(v[2] / l)}
	}
	out.Positions = make([]math3d.Vec3, len(mesh.Positions))
	for i, p := range mesh.Positions {
		out.Positions[i] = m.TransformPoint(p)
	}
	if mesh.Normals != nil {
		out.Normals = make([]math3d.Vec3, len(mesh.Normals))
		for i, v := range mesh.Normals {
			out.Normals[i] = unit(mul(n, v))
		}
	}
	if mesh.Tangents != nil {
		out.Tangents = make([]math3d.Vec4, len(mesh.Tangents))
		for i, t := range mesh.Tangents {
			d := unit(mul(a, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}))
			w := t.W
			if det < 0 {
				w = -w
			}
			out.Tangents[i] = math3d.Vec4{X: d.X, Y: d.Y, Z: d.Z, W: w}
		}
	}
	if det < 0 {
		idx := mesh.Indices
		if len(idx) == 0 {
			// Without indices every three vertices are a triangle; indexing them lets the swap below flip them.
			idx = make([]uint32, len(mesh.Positions))
			for i := range idx {
				idx[i] = uint32(i)
			}
		}
		out.Indices = make([]uint32, len(idx))
		for i := 0; i+2 < len(idx); i += 3 {
			out.Indices[i], out.Indices[i+1], out.Indices[i+2] = idx[i], idx[i+2], idx[i+1]
		}
	}
	return out
}
