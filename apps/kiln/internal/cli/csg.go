package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
)

var csgCommand = &command{
	name:    "csg",
	args:    "<base.glb|.gltf|.obj|.stl>",
	summary: "Run exact watertight polyhedral boolean (union, subtract, intersect) and edge bevel operations on arbitrary triangle meshes",
	define:  defineCSG,
}

type csgResult struct {
	result
	Op          string          `json:"op"`
	Input       string          `json:"input"`
	Tool        string          `json:"tool,omitempty"`
	File        string          `json:"file,omitempty"`
	Sidecars    []string        `json:"sidecars,omitempty"`
	Format      string          `json:"format,omitempty"`
	Bytes       int             `json:"bytes,omitempty"`
	Triangles   int             `json:"triangles"`
	Vertices    int             `json:"vertices"`
	Volume      float64         `json:"volume"`
	SurfaceArea float64         `json:"surfaceArea"`
	Watertight  bool            `json:"watertight"`
	BevelEdges  int             `json:"bevelEdges,omitempty"`
	BevelWidth  float64         `json:"bevelWidth,omitempty"`
	Bounds      *scenecore4.Box `json:"bounds,omitempty"`
}

func defineCSG(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		op            string
		toolPath      string
		bevelWidth    float64
		bevelSegments int
		bevelAngle    float64
		repair        bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&op, "op", "", "CSG `operation`: union, subtract, intersect or bevel")
	fs.StringVar(&toolPath, "tool", "", "tool mesh `file` (.glb, .gltf, .obj or .stl) for union, subtract or intersect")
	fs.Float64Var(&bevelWidth, "bevel-width", 0, "edge bevel offset width in `metres` (required for -op bevel; optional post-boolean bevel)")
	fs.IntVar(&bevelSegments, "bevel-segments", 1, "bevel profile segments `N` (1 = flat chamfer, >= 2 = circular fillet)")
	fs.Float64Var(&bevelAngle, "bevel-angle", 30, "minimum dihedral angle in `degrees` for sharp-edge bevel selection")
	fs.BoolVar(&repair, "repair", true, "automatically weld, orient and close non-watertight input meshes before CSG")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-<op>.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("csg takes one base mesh file, got %d arguments", len(args))
		}
		basePath := args[0]

		op = strings.ToLower(strings.TrimSpace(op))
		switch op {
		case "union", "subtract", "intersect", "bevel":
		case "":
			return usagef("-op is required (union, subtract, intersect or bevel)")
		default:
			return usagef("-op must be union, subtract, intersect or bevel, got %q", op)
		}

		toolPath = strings.TrimSpace(toolPath)
		if op == "bevel" {
			if toolPath != "" {
				return usagef("-tool cannot be used with -op bevel")
			}
			if math.IsNaN(bevelWidth) || math.IsInf(bevelWidth, 0) || bevelWidth <= 0 {
				return usagef("-op bevel requires -bevel-width > 0, got %v", bevelWidth)
			}
		} else {
			if toolPath == "" {
				return usagef("-op %s requires -tool <file>", op)
			}
			if math.IsNaN(bevelWidth) || math.IsInf(bevelWidth, 0) || bevelWidth < 0 {
				return usagef("-bevel-width must be non-negative, got %v", bevelWidth)
			}
		}
		if bevelSegments < 1 {
			return usagef("-bevel-segments must be >= 1, got %d", bevelSegments)
		}
		if math.IsNaN(bevelAngle) || math.IsInf(bevelAngle, 0) || bevelAngle <= 0 || bevelAngle >= 180 {
			return usagef("-bevel-angle must be in (0, 180), got %v", bevelAngle)
		}

		stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(basePath), filepath.Ext(basePath)))
		if out == "" {
			out = filepath.Join("out", stem+"-"+op+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := csgResult{
			result: result{Version: jsonVersion, Command: "csg"},
			Op:     op,
			Input:  basePath,
			Tool:   toolPath,
			Format: format,
		}

		baseMesh, err := loadPolyMesh(basePath, repair)
		if err != nil {
			return err
		}

		var resMesh *cadcore.PolyMesh
		var bevRes cadcore.BevelResult
		if op == "bevel" {
			resMesh, bevRes, err = cadcore.Bevel(baseMesh, cadcore.BevelOptions{
				Edges:    cadcore.EdgeSelector{Kind: "sharp", MinAngleDeg: bevelAngle},
				Width:    bevelWidth,
				Segments: bevelSegments,
				Clamp:    true,
			})
			if err != nil {
				return err
			}
		} else {
			toolMesh, err := loadPolyMesh(toolPath, repair)
			if err != nil {
				return fmt.Errorf("-tool %s: %w", toolPath, err)
			}
			resMesh, err = cadcore.Boolean(baseMesh, toolMesh, cadcore.BooleanOp(op))
			if err != nil {
				return err
			}
			if bevelWidth > 0 {
				resMesh, bevRes, err = cadcore.Bevel(resMesh, cadcore.BevelOptions{
					Edges:    cadcore.EdgeSelector{Kind: "sharp", MinAngleDeg: bevelAngle},
					Width:    bevelWidth,
					Segments: bevelSegments,
					Clamp:    true,
				})
				if err != nil {
					return err
				}
			}
		}

		sc := polyMeshToScene(stem, resMesh)
		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, err = sceneexportglb.EncodeGLBFull(sc.Built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, basePath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		topo := resMesh.CheckTopology()
		doc.File = out
		doc.Bytes = len(outBytes)
		doc.Triangles = topo.Triangles
		doc.Vertices = topo.Vertices
		doc.Volume = sig6(topo.Volume)
		doc.SurfaceArea = sig6(topo.SurfaceArea)
		doc.Watertight = topo.Watertight
		if bevRes.Edges > 0 {
			doc.BevelEdges = bevRes.Edges
			doc.BevelWidth = sig6(bevRes.Width)
		}
		bb := resMesh.Bounds()
		if !bb.IsEmpty() {
			doc.Bounds = &scenecore4.Box{
				Min: v6(bb.Min),
				Max: v6(bb.Max),
			}
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %d triangles, watertight=%v, %d bytes)\n",
				out, op, doc.Triangles, doc.Watertight, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func loadPolyMesh(path string, repair bool) (*cadcore.PolyMesh, error) {
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(path)
	if err != nil {
		return nil, err
	}
	m := trianglesToPolyMesh(verts, tris)
	topo := m.CheckTopology()
	if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0 {
		return m, nil
	}
	if repair {
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range verts {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
			}
		}
		diagLen := cadcore.Vec3{X: hi[0] - lo[0], Y: hi[1] - lo[1], Z: hi[2] - lo[2]}.Len()
		res := meshrepair.Repair(verts, tris, meshrepair.Tolerance(diagLen))
		repairedTris := make([][3]int32, len(res.Tris))
		for i, t := range res.Tris {
			repairedTris[i] = t.V
		}
		m = trianglesToPolyMesh(res.Verts, repairedTris)
		topo = m.CheckTopology()
		if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0 {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%s is not a closed outward solid (boundary=%d, nonManifold=%d, orientErr=%d, volume=%.6g)",
		path, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
}

func trianglesToPolyMesh(verts [][3]float64, tris [][3]int32) *cadcore.PolyMesh {
	m := cadcore.NewPolyMesh()
	for _, v := range verts {
		m.AddVert(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	for _, t := range tris {
		m.AddFace([]int{int(t[0]), int(t[1]), int(t[2])}, "", false)
	}
	return m
}

func polyMeshToScene(name string, m *cadcore.PolyMesh) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)

	tris := m.Triangulate(cadcompile.DefaultMaterialName)
	defaultMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1.0},
		Roughness: 0.5,
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts:  make([]scenemodel.Part, 0, len(tris)),
	}
	for i, tp := range tris {
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:       tp.Mesh,
			MeshID:     uint32(i + 1),
			Material:   defaultMat,
			MaterialID: 1,
		})
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         b,
		MaterialNames: map[uint32]string{1: cadcompile.DefaultMaterialName},
	}
}
