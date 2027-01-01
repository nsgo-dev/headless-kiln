package kitgridmap

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LibraryGLB writes the items as a mesh library: a .glb whose root holds one top node per item, in order, named after it, with a child node for each drawing node of each of its parts' models, loaded with NSGo Game's scene model, placed in the item's frame by the part's transform. NSGo Game names a library item after its top node and draws every mesh under it where the nodes place it (world3d.NewMeshLibraryFromNodes), so the top nodes keep no transform of their own. Every use of one model file shares its meshes and materials, across items too.
func LibraryGLB(items []Item) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	type model struct {
		drawables []modelDrawable
		// meshes holds the MeshID of each part of each drawable.
		meshes [][]uint32
	}
	models := map[string]*model{}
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
		children := 0
		for _, p := range it.Parts {
			src, ok := models[p.File]
			if !ok {
				ds, err := loadModel(p.File)
				if err != nil {
					return nil, fmt.Errorf("kitgridmap: item %s: %w", it.Name, err)
				}
				src = &model{drawables: ds, meshes: make([][]uint32, len(ds))}
				for di, d := range ds {
					for range d.parts {
						src.meshes[di] = append(src.meshes[di], meshes)
						meshes++
					}
				}
				models[p.File] = src
			}
			for di, sd := range src.drawables {
				pos, rot, scale, ok := p.Local.Mul(sd.world).Decompose()
				if !ok {
					return nil, fmt.Errorf("kitgridmap: item %s: %s is placed by a sheared or degenerate transform, which a mesh library node cannot hold", it.Name, p.File)
				}
				c := scene3d.NewNode(fmt.Sprintf("%s_%d", it.Name, children))
				children++
				c.Local = math3d.Transform{Pos: pos, Rot: rot, Scale: scale}
				if err := n.AddChild(c); err != nil {
					return nil, err
				}
				d := &scenemodel.Drawable{Node: c}
				for pi, sp := range sd.parts {
					part := scenemodel.Part{Mesh: sp.Mesh, VertexColors: sp.VertexColors, Material: sp.Material, MeshID: src.meshes[di][pi]}
					part.Material.Name = sp.MaterialExportName()
					k := matKey{p.File, sp.MaterialID}
					id, ok := mats[k]
					if !ok {
						id = uint32(len(mats))
						mats[k] = id
					}
					part.MaterialID = id
					d.Parts = append(d.Parts, part)
				}
				built.Drawables = append(built.Drawables, d)
			}
		}
		if children == 0 {
			return nil, fmt.Errorf("kitgridmap: item %s draws nothing", it.Name)
		}
		built.Objects[it.Name] = n
	}
	built.Meshes, built.Materials = int(meshes), len(mats)
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, fmt.Errorf("kitgridmap: mesh library: %w", err)
	}
	return glb, nil
}

// modelDrawable is the parts of one drawing node of a loaded model and the node's world transform.
type modelDrawable struct {
	parts []scenemodel.Part
	world math3d.Mat4
}

// loadModel builds the model file as a one-object NSGo Game scene, rooted at the file's directory, and lists its visible rigid drawables.
func loadModel(file string) ([]modelDrawable, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "piece",
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "piece", Model: filepath.Base(abs)}}}},
	}
	b, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(filepath.Dir(abs))).MaxDecodedBytes(modelfile.MaxDecodedBytes))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var out []modelDrawable
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		if d.Skin != nil {
			return nil, fmt.Errorf("%s is skinned; a mesh library item is rigid", file)
		}
		for _, p := range d.Parts {
			if p.Skin != nil {
				return nil, fmt.Errorf("%s is skinned; a mesh library item is rigid", file)
			}
		}
		if len(d.Parts) > 0 {
			out = append(out, modelDrawable{parts: d.Parts, world: d.Node.WorldMatrix()})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s draws nothing", file)
	}
	return out, nil
}
