package sceneclothedit1

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildScatteredScene realizes placed ScatterPoints as instanced glTF nodes sharing each prop's
// MeshIDs and MaterialIDs (so ExportGLB writes each prop mesh once and instances it across nodes),
// optionally including the base surface scene.
func BuildScatteredScene(name string, surface *Scene, instances []*Scene, points []scenescatter.ScatterPoint, includeSurface bool) (*Scene, error) {
	if name == "" {
		name = "scatter"
	}
	if len(points) > 0 && len(instances) == 0 {
		return nil, errors.New("scene: scatter requires at least one instance mesh")
	}
	for i, inst := range instances {
		if inst == nil || inst.Built == nil {
			return nil, fmt.Errorf("scene: instance %d has no built scene", i)
		}
	}

	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1
	matIDs := map[scenemodel.Material]uint32{}
	matNames := map[uint32]string{}

	assignPartIDs := func(src *Scene, d *scenemodel.Drawable) []scenemodel.Part {
		parts := make([]scenemodel.Part, len(d.Parts))
		for pi := range d.Parts {
			p := d.Parts[pi]
			p.MeshID = nextMeshID
			nextMeshID++
			id, ok := matIDs[p.Material]
			if !ok {
				id = nextMatID
				nextMatID++
				matIDs[p.Material] = id
			}
			if src != nil {
				if nm, named := src.MaterialNames[p.MaterialID]; named && matNames[id] == "" {
					matNames[id] = nm
				}
			}
			p.MaterialID = id
			parts[pi] = p
		}
		return parts
	}

	// Optional base surface inclusion (cloned so caller's surface scene is not mutated).
	if includeSurface && surface != nil && surface.Built != nil {
		surfWrapper := scene3d.NewNode("surface")
		if err := root.AddChild(surfWrapper); err != nil {
			return nil, err
		}
		merged.Objects["surface"] = surfWrapper
		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(surface.Built, surfWrapper, nodeMap)
		for _, d := range surface.Built.Drawables {
			if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			cloned := nodeMap[d.Node]
			if cloned == nil {
				continue
			}
			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            cloned,
				Object:          "surface",
				Parts:           assignPartIDs(surface, d),
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	// Pre-assign shared MeshIDs and MaterialIDs once per template instance mesh so ExportGLB
	// deduplicates geometry accessors and glTF meshes across all scattered nodes.
	type instTemplate struct {
		sc        *Scene
		drawables []*scenemodel.Drawable
		parts     [][]scenemodel.Part
	}
	templates := make([]instTemplate, len(instances))
	for i, inst := range instances {
		tpl := instTemplate{sc: inst}
		for _, d := range inst.Built.Drawables {
			if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			tpl.drawables = append(tpl.drawables, d)
			tpl.parts = append(tpl.parts, assignPartIDs(inst, d))
		}
		if len(tpl.drawables) == 0 {
			return nil, fmt.Errorf("scene: instance %d has no visible geometry", i)
		}
		templates[i] = tpl
	}

	// Instantiate each placed point.
	for pi, pt := range points {
		if pt.InstanceIndex < 0 || pt.InstanceIndex >= len(templates) {
			return nil, fmt.Errorf("scene: scatter point %d has invalid instance index %d", pi, pt.InstanceIndex)
		}
		tpl := templates[pt.InstanceIndex]
		instName := fmt.Sprintf("scatter_%04d", pi)
		instNode := scene3d.NewNode(instName)
		instNode.SetPosition(math3d.Vec3{
			X: float32(pt.Pos[0]),
			Y: float32(pt.Pos[1]),
			Z: float32(pt.Pos[2]),
		})
		q := pt.Quat
		if q == ([4]float64{}) {
			q = [4]float64{0, 0, 0, 1}
		}
		instNode.SetRotation(math3d.Quat{
			X: float32(q[0]),
			Y: float32(q[1]),
			Z: float32(q[2]),
			W: float32(q[3]),
		})
		s := float32(pt.Scale)
		if s == 0 {
			s = 1
		}
		instNode.SetScale(math3d.Vec3{X: s, Y: s, Z: s})
		if err := root.AddChild(instNode); err != nil {
			return nil, err
		}
		merged.Objects[instName] = instNode

		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(tpl.sc.Built, instNode, nodeMap)
		for di, d := range tpl.drawables {
			cloned := nodeMap[d.Node]
			if cloned == nil {
				continue
			}
			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            cloned,
				Object:          instName,
				Parts:           tpl.parts[di],
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)
	if len(merged.Drawables) == 0 {
		return nil, errors.New("scene: scatter produced no drawable geometry")
	}
	return &Scene{Path: name + ".scatter.glb", Built: merged, MaterialNames: matNames}, nil
}
