package sceneclothedit3

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WorldMeshes returns one WorldMesh per visible object that draws triangles, owned as AnalyzeTopology owns them (the drawable's object, else its node's name), in the order the scene first draws each.
func WorldMeshes(s *sceneclothedit1.Scene) []sceneworldmesh.WorldMesh {
	return worldMeshes(s, "")
}

// ObjectWorldMesh evaluates just one visible object's triangles, excluding separately owned children.
func ObjectWorldMesh(s *sceneclothedit1.Scene, id string) sceneworldmesh.WorldMesh {
	if id != "" {
		if meshes := worldMeshes(s, id); len(meshes) > 0 {
			return meshes[0]
		}
	}
	return sceneworldmesh.WorldMesh{}
}

func worldMeshes(s *sceneclothedit1.Scene, only string) []sceneworldmesh.WorldMesh {
	meshes, _ := WorldMeshesParts(s, only, false)
	return meshes
}

// worldMeshesParts is worldMeshes with, when parts is set, the part each mesh's triangles come from, one slice per mesh.
func WorldMeshesParts(s *sceneclothedit1.Scene, only string, parts bool) ([]sceneworldmesh.WorldMesh, [][]*scenemodel.Part) {
	if s == nil || s.Built == nil {
		return nil, nil
	}
	var order []string
	byObj := make(map[string]*sceneworldmesh.WorldMeshBuilder)
	for _, d := range s.Built.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if id == "" || (only != "" && id != only) {
			continue
		}
		b := byObj[id]
		if b == nil {
			b = &sceneworldmesh.WorldMeshBuilder{M: sceneworldmesh.WorldMesh{Object: id}}
			if parts {
				b.TriParts = new([]*scenemodel.Part)
			}
			byObj[id] = b
			order = append(order, id)
		}
		b.Add(d)
	}
	out := make([]sceneworldmesh.WorldMesh, 0, len(order))
	var outParts [][]*scenemodel.Part
	for _, id := range order {
		if m := byObj[id].M; len(m.Tris) > 0 {
			out = append(out, m)
			if parts {
				outParts = append(outParts, *byObj[id].TriParts)
			}
		}
	}
	return out, outParts
}

// SubtreeMesh returns the visible triangles of object id and every object under it, and the object's world position, which stands in for an empty pivot that draws nothing.
func SubtreeMesh(s *sceneclothedit1.Scene, id string) (sceneworldmesh.WorldMesh, scenecore2.Vec, error) {
	if s == nil || s.Built == nil {
		return sceneworldmesh.WorldMesh{}, scenecore2.Vec{}, fmt.Errorf("scene is not built")
	}
	root := s.Built.Objects[id]
	if root == nil {
		return sceneworldmesh.WorldMesh{}, scenecore2.Vec{}, fmt.Errorf("unknown object id %q", id)
	}
	b := sceneworldmesh.WorldMeshBuilder{M: sceneworldmesh.WorldMesh{Object: id}}
	for _, d := range s.Built.Drawables {
		if d != nil && d.LODLevel() == 0 && d.Node != nil && scenecore4.NodeChainVisible(d.Node) && scenecore4.IsDescendantOrSelf(d.Node, root) {
			b.Add(d)
		}
	}
	p := root.WorldTransform().Pos
	return b.M, scenecore2.Vec{float64(p.X), float64(p.Y), float64(p.Z)}, nil
}

// LoadMeshTriangles loads the standalone model at path (.stl, .obj, .glb or .gltf) in its format's default frame (see MeshFrame) and returns the triangles of every visible object, in world metres with +Y up, welded by position as WorldMeshes welds them. It is the mesh loader of CAD mesh parts. Every coordinate is rounded to the power of ten nearest a millionth of the model's size, which removes the float32 noise of the frame's rotation and scale (an STL corner at 20 mm otherwise arrives as 0.020000003 m and its floor at 2e-9 m), so the CAD booleans meet the exact coincidences a file with round coordinates has instead of near misses they cannot resolve.
func LoadMeshTriangles(modelPath string) ([][3]float64, [][3]int32, error) {
	abs, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, nil, err
	}
	return LoadMeshTrianglesFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs))
}

// LoadMeshTrianglesFS is LoadMeshTriangles reading the standalone model name from fsys.
func LoadMeshTrianglesFS(fsys fs.FS, name string) ([][3]float64, [][3]int32, error) {
	sc, ds, err := sceneclothedit1.LoadModelFS(fsys, name, scenecore2.ImportOptions{})
	if err != nil {
		return nil, nil, err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return nil, nil, errors.New(d.Message)
		}
	}
	var verts [][3]float64
	var tris [][3]int32
	for _, m := range WorldMeshes(sc) {
		base := int32(len(verts))
		verts = append(verts, m.Verts...)
		for _, t := range m.Tris {
			tris = append(tris, [3]int32{t[0] + base, t[1] + base, t[2] + base})
		}
	}
	if len(tris) == 0 {
		return nil, nil, fmt.Errorf("%s has no visible triangles", path.Base(filepath.ToSlash(name)))
	}
	lo, hi := verts[0], verts[0]
	for _, v := range verts {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
		}
	}
	size := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	if size > 0 {
		// Dividing by the inverse, a whole number for any grid up to 1 m, gives the double nearest the rounded decimal.
		inv := math.Pow(10, -math.Round(math.Log10(1e-6*size)))
		for i := range verts {
			for k := range 3 {
				verts[i][k] = math.Round(verts[i][k]*inv) / inv
			}
		}
	}
	return verts, tris, nil
}
