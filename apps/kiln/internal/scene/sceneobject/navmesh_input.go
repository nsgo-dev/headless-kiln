package sceneobject

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NavMeshInputOf collects the visible triangles of sc as BuildNavMesh does, with the material each is drawn with.
func NavMeshInputOf(sc *sceneclothedit1.Scene) (scenescatter.NavMeshInput, error) {
	if sc == nil || sc.Built == nil {
		return scenescatter.NavMeshInput{}, errors.New("scene: nil built scene")
	}
	type gltfMat struct {
		name    string
		surface string
	}
	fromGLTF := map[*scenemodel.Part]gltfMat{}
	scenelod.WalkGLTFPartMaterials(sc.Built, func(string) {}, func(_ string, p *scenemodel.Part, mi int, mat *gltf.Material) {
		gm := gltfMat{name: mat.Name}
		if gm.name == "" {
			gm.name = fmt.Sprintf("material_%d", mi)
		}
		var extras map[string]json.RawMessage
		if json.Unmarshal(mat.Extras, &extras) == nil {
			_ = json.Unmarshal(extras[scenescatter.NavSurfaceExtrasKey], &gm.surface)
		}
		fromGLTF[p] = gm
	})
	fileNames := MaterialNames(sc)

	var in scenescatter.NavMeshInput
	index := map[scenescatter.NavMaterial]int{}
	material := func(p *scenemodel.Part) int {
		var m scenescatter.NavMaterial
		gm, isGLTF := fromGLTF[p]
		switch {
		case sc.MaterialNames[p.MaterialID] != "":
			m.Name = sc.MaterialNames[p.MaterialID]
		case fileNames[p.MaterialID] != "":
			m.Name = fileNames[p.MaterialID]
		case isGLTF:
			m.Name = gm.name
		case p.Material.Name != "":
			m.Name = p.Material.Name
		default:
			m.Name = fmt.Sprintf("material_%d", p.MaterialID)
		}
		m.Surface = gm.surface
		if i, ok := index[m]; ok {
			return i
		}
		index[m] = len(in.Materials)
		in.Materials = append(in.Materials, m)
		return len(in.Materials) - 1
	}

	meshes, parts := sceneclothedit3.WorldMeshesParts(sc, "", true)
	for mi, m := range meshes {
		for ti, t := range m.Tris {
			if int(t[0]) >= len(m.Verts) || int(t[1]) >= len(m.Verts) || int(t[2]) >= len(m.Verts) {
				continue
			}
			in.Tris = append(in.Tris, [3][3]float64{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]})
			in.TriMaterial = append(in.TriMaterial, material(parts[mi][ti]))
			in.TriObject = append(in.TriObject, m.Object)
		}
	}
	return in, nil
}
