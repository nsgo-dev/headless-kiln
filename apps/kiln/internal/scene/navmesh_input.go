package scene

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// navSurfaceExtrasKey is author.SurfaceExtrasKey, the glTF material extras key `kiln surfacetype` writes; author imports scene, so the name is repeated here and the CLI test TestNavMeshAreasCLI, reading surfacetype's tags back, holds the two together.
const navSurfaceExtrasKey = "kiln_surface"

// NavMaterial is a material the walkable triangles are drawn with: its name and the surface `kiln surfacetype` tagged it with, empty when untagged.
type NavMaterial struct {
	Name    string `json:"name"`
	Surface string `json:"surface,omitempty"`
}

// NavMeshInput is the world-space triangles BuildNavMesh reads, in the same order, each with the index of its material in Materials and the object that draws it.
type NavMeshInput struct {
	Tris        [][3][3]float64
	TriMaterial []int
	Materials   []NavMaterial
	// TriObject is the id of the object each triangle belongs to, as WorldMeshes owns it.
	TriObject []string
}

// NavMeshInputOf collects the visible triangles of sc as BuildNavMesh does, with the material each is drawn with.
func NavMeshInputOf(sc *Scene) (NavMeshInput, error) {
	if sc == nil || sc.Built == nil {
		return NavMeshInput{}, errors.New("scene: nil built scene")
	}
	type gltfMat struct {
		name    string
		surface string
	}
	fromGLTF := map[*scenemodel.Part]gltfMat{}
	walkGLTFPartMaterials(sc.Built, func(string) {}, func(_ string, p *scenemodel.Part, mi int, mat *gltf.Material) {
		gm := gltfMat{name: mat.Name}
		if gm.name == "" {
			gm.name = fmt.Sprintf("material_%d", mi)
		}
		var extras map[string]json.RawMessage
		if json.Unmarshal(mat.Extras, &extras) == nil {
			_ = json.Unmarshal(extras[navSurfaceExtrasKey], &gm.surface)
		}
		fromGLTF[p] = gm
	})
	fileNames := MaterialNames(sc)

	var in NavMeshInput
	index := map[NavMaterial]int{}
	material := func(p *scenemodel.Part) int {
		var m NavMaterial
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

	meshes, parts := worldMeshesParts(sc, "", true)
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
