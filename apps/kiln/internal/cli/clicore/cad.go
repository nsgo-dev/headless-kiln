package clicore

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportstep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type CadPartSummary struct {
	Name        string         `json:"name"`
	Material    string         `json:"material"`
	Triangles   int            `json:"triangles"`
	Vertices    int            `json:"vertices"`
	Volume      float64        `json:"volume"`
	SurfaceArea float64        `json:"surfaceArea"`
	Genus       int            `json:"genus"`
	Watertight  bool           `json:"watertight"`
	Bounds      scenecore4.Box `json:"bounds"`
}

type CadResult struct {
	JSONResult
	// DeviceDoc is the device that traced -bake-ao or -vertex-ao, absent without them.
	DeviceDoc
	Input         string                                `json:"input"`
	File          string                                `json:"file,omitempty"`
	Sidecars      []string                              `json:"sidecars,omitempty"`
	Format        string                                `json:"format,omitempty"`
	Preview       string                                `json:"preview,omitempty"`
	Fast          bool                                  `json:"fast,omitempty"`
	Bytes         int                                   `json:"bytes,omitempty"`
	Units         string                                `json:"units,omitempty"`
	Triangles     int                                   `json:"triangles"`
	Vertices      int                                   `json:"vertices"`
	UVCharts      int                                   `json:"uvCharts,omitempty"`
	UVCoverage    float64                               `json:"uvCoverage,omitempty"`
	Volume        float64                               `json:"volume"`
	SurfaceArea   float64                               `json:"surfaceArea"`
	Watertight    bool                                  `json:"watertight"`
	Bounds        *scenecore4.Box                       `json:"bounds,omitempty"`
	Parts         []CadPartSummary                      `json:"parts,omitempty"`
	Topology      map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	Contacts      []cadcore.PartContact                 `json:"contacts,omitempty"`
	Craftsmanship *cadcore.CraftsmanshipReport          `json:"craftsmanship,omitempty"`
	Collision     *CollisionReport                      `json:"collision,omitempty"`
	BakedAO       *sceneproject.CADBakeAOResult         `json:"bakedAO,omitempty"`
	// Nodes are the nodes and draw calls of a .glb.
	Nodes *partnodes.Count `json:"nodes,omitempty"`
}

func IsCADFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".cad.yaml") || strings.HasSuffix(l, ".cad.yml")
}

// uvAtlasMax is the largest texture size the UV charts may grow to: -uv-size when given, which they must fit, else scene.MaxCADUVSize.
func UvAtlasMax(fs *flag.FlagSet, size int) int {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "uv-size" })
	if set {
		return size
	}
	return max(size, scenemesh.MaxCADUVSize)
}

// unwrapCADUVs gives every part of a CAD scene the UVs kiln cad gives its .glb output (scene.UnwrapCADUVs), and its glazes and coats their maps.
func UnwrapCADUVs(sc *sceneclothedit1.Scene) error {
	if _, err := scenemeshops.UnwrapCADUVs(sc.Built); err != nil {
		return err
	}
	return authorbuild.SurfaceCAD(sc, 0)
}

// buildCADScene converts a compiled multi-part CAD assembly into a *scene.Scene
// with one Drawable per part and deterministic MeshID/MaterialID numbering.
func buildCADScene(asm *cadcompile.CompiledAssembly) *sceneclothedit1.Scene {
	sc, _, _ := BuildCADSceneNamed(asm)
	return sc
}

// buildCADSceneNamed is buildCADScene that also returns the CAD material names by MaterialID and the curved surfaces under each part's triangles.
func BuildCADSceneNamed(asm *cadcompile.CompiledAssembly) (*sceneclothedit1.Scene, map[uint32]string, map[*scenemodel.Drawable]scenecore.DrawableSurfaces) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node, len(asm.Parts)),
	}

	matIDByName := make(map[string]uint32, len(asm.Materials))
	matByName := make(map[string]scenemodel.Material, len(asm.Materials))
	var matNames []string
	var nextMeshID uint32 = 1
	surfaces := map[*scenemodel.Drawable]scenecore.DrawableSurfaces{}

	for _, cp := range asm.Parts {
		tris := cp.Triangulate()
		if len(tris) == 0 {
			continue
		}
		n := scene3d.NewNode(cp.Name)
		scenesurface.MarkWarp(n, cp.Warp)
		_ = root.AddChild(n)
		b.Objects[cp.Name] = n

		d := &scenemodel.Drawable{
			Node:   n,
			Object: cp.Name,
			Parts:  make([]scenemodel.Part, 0, len(tris)),
		}
		surfaces[d] = cadDrawableSurfaces(tris)
		for _, tp := range tris {
			mName := tp.Material
			if mName == "" {
				mName = cadcompile.DefaultMaterialName
			}
			mid, ok := matIDByName[mName]
			if !ok {
				mid = uint32(len(matNames) + 1)
				matIDByName[mName] = mid
				matNames = append(matNames, mName)
				if cm, exists := asm.MaterialMap[mName]; exists {
					matByName[mName] = cm.Material
				} else if cm, exists := asm.MaterialMap[cadcompile.DefaultMaterialName]; exists {
					matByName[mName] = cm.Material
				}
			}
			d.Parts = append(d.Parts, scenemodel.Part{
				Mesh:       tp.Mesh,
				MeshID:     nextMeshID,
				Material:   matByName[mName],
				MaterialID: mid,
			})
			nextMeshID++
		}
		b.Drawables = append(b.Drawables, d)
	}
	b.Meshes = int(nextMeshID - 1)
	b.Materials = len(matNames)
	glassdepth.Apply(b)
	names := make(map[uint32]string, len(matNames))
	for i, n := range matNames {
		names[uint32(i+1)] = n
	}
	return &sceneclothedit1.Scene{Path: asm.Name + ".cad.yaml", Built: b, MaterialNames: names}, names, surfaces
}

// CADPartNames names the solids of sc, a scene BuildCADSceneNamed made, after their parts and the groups those are in, for kiln rig to tell a figure's plates from its body by; nil for a model that is no figure.
func CADPartNames(sc *sceneclothedit1.Scene) *autorig.PartNames {
	var m autorig.Mesh
	var owner []string
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			at := int32(len(m.Positions))
			for _, q := range p.Mesh.Positions {
				m.Positions = append(m.Positions, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
				owner = append(owner, d.Object)
			}
			for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
				m.Triangles = append(m.Triangles, [3]int32{at + int32(p.Mesh.Indices[t]), at + int32(p.Mesh.Indices[t+1]), at + int32(p.Mesh.Indices[t+2])})
			}
		}
	}
	return autorig.NameNested(m, func(v int) []string { return strings.Split(owner[v], ".") })
}

// cadDrawableSurfaces lists the distinct curved surfaces of one part's triangulated material groups and which one each triangle lies on. Every CAD part gets an entry, so that STEP export takes its provenance, even of no curved surface, over recognising features on its facets.
func cadDrawableSurfaces(tris []cadcore.TriangulatedPart) scenecore.DrawableSurfaces {
	var ds scenecore.DrawableSurfaces
	index := map[*cadcore.Surface]int32{}
	for _, tp := range tris {
		var ids []int32
		if tp.Surfaces != nil {
			ids = make([]int32, len(tp.Surfaces))
			for i, s := range tp.Surfaces {
				ids[i] = -1
				if s == nil {
					continue
				}
				id, ok := index[s]
				if !ok {
					id = int32(len(ds.Surfaces))
					index[s] = id
					ds.Surfaces = append(ds.Surfaces, sceneSurface(s))
				}
				ids[i] = id
			}
		}
		ds.Parts = append(ds.Parts, ids)
	}
	return ds
}

// sceneSurface converts a CAD surface to the scene's.
func sceneSurface(s *cadcore.Surface) scenecore.Surface {
	kind := map[cadcore.SurfaceKind]scenecore.SurfaceKind{
		cadcore.SurfaceCylinder: sceneexportstep.SurfaceCylinder,
		cadcore.SurfaceCone:     sceneexportstep.SurfaceCone,
		cadcore.SurfaceSphere:   sceneexportstep.SurfaceSphere,
		cadcore.SurfaceTorus:    sceneexportstep.SurfaceTorus,
	}[s.Kind]
	v := func(p cadcore.Vec3) [3]float64 { return [3]float64{p.X, p.Y, p.Z} }
	return scenecore.Surface{Kind: kind, Origin: v(s.Origin), Axis: v(s.Axis), Ref: v(s.Ref), Radius: s.Radius, Minor: s.Minor, Slope: s.Slope}
}

// cadExportLeakDiagnostic reports a part that compiled watertight but is not once exported, with topo the exported mesh's topology.
func CadExportLeakDiagnostic(inPath string, p cadcompile.CompiledPart, topo map[string]scenetopology.TopologyInfo) (diag.Diagnostic, bool) {
	t, ok := topo[p.Name]
	if !ok || t.Watertight || !p.Topology.Watertight {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeCADNonManifold,
		Stage:    diag.StageCAD,
		File:     inPath,
		Line:     p.Span.Line,
		Column:   p.Span.Col,
		Object:   p.Name,
		Message: fmt.Sprintf("part %q is not watertight once exported (boundary=%d, nonManifold=%d): vertices closer than 0.01 mm merge in the exported mesh",
			p.Name, t.BoundaryEdges, t.NonManifoldEdges),
		Fix: "remove features thinner than 0.01 mm, or check the units",
	}, true
}

// compileCAD compiles doc, reading the files of its mesh parts with scene's model loader.
func CompileCAD(doc *cadcore.Doc) (*cadcompile.CompiledAssembly, []diag.Diagnostic) {
	return cadcompile.CompileWith(doc, cadcompile.CompileOptions{
		LoadMesh:          sceneclothedit3.LoadMeshTriangles,
		SynthesizeTexture: authorbuild.SynthesizeCADTexture(0),
		Stuff:             authorbuild.JointStuff,
		Planks:            authorbuild.JointPlanks,
	})
}
