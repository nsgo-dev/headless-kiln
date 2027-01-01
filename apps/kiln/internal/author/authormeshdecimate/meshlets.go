package authormeshdecimate

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/meshopt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshletOptions configures BuildMeshletsGLB.
type MeshletOptions struct {
	// MaxVertices and MaxTriangles bound each meshlet; MaxTriangles is a multiple of 4.
	MaxVertices  int
	MaxTriangles int
	// ConeWeight in [0, 1] trades spatial compactness for normal coherence, which tightens the backface culling cones.
	ConeWeight float64
	// LOD also builds a Nanite-style cluster LOD DAG per primitive.
	LOD bool
}

// DefaultMeshletOptions returns the limits meshoptimizer recommends for mesh shaders on every vendor: 64 vertices, 124 triangles, and a cone weight of 0.25 for cone culling.
func DefaultMeshletOptions() MeshletOptions {
	return MeshletOptions{MaxVertices: 64, MaxTriangles: 124, ConeWeight: 0.25}
}

func (o MeshletOptions) Validate() error {
	if err := meshopt.ValidateMeshletLimits(o.MaxVertices, o.MaxTriangles); err != nil {
		return fmt.Errorf("meshlets: %w", err)
	}
	if math.IsNaN(o.ConeWeight) || o.ConeWeight < 0 || o.ConeWeight > 1 {
		return fmt.Errorf("meshlets: cone weight %v must be in [0, 1]", o.ConeWeight)
	}
	return nil
}

// MeshletReport summarises a BuildMeshletsGLB run.
type MeshletReport struct {
	Input      string `json:"input,omitempty"`
	Output     string `json:"output,omitempty"`
	Colors     string `json:"colors,omitempty"`
	Primitives int    `json:"primitives"`
	// Skipped counts primitives that are not triangle lists.
	Skipped   int `json:"skipped,omitempty"`
	Triangles int `json:"triangles"`
	Meshlets  int `json:"meshlets"`
	// VertexFill and TriangleFill are the average share of each meshlet's vertex and triangle slots in use.
	VertexFill   float64 `json:"vertexFill"`
	TriangleFill float64 `json:"triangleFill"`
	// ConeCutoff is the average cone cutoff, 1 for a meshlet with no usable cone; lower culls more.
	ConeCutoff float64 `json:"coneCutoff"`
	// Cullable counts meshlets with a usable cone.
	Cullable   int                `json:"cullable"`
	MeanRadius float64            `json:"meanRadius"`
	MaxRadius  float64            `json:"maxRadius"`
	LOD        *MeshletLODSummary `json:"lod,omitempty"`
}

// MeshletLODSummary summarises the cluster LOD DAGs of every primitive.
type MeshletLODSummary struct {
	Clusters int `json:"clusters"`
	Groups   int `json:"groups"`
	// LevelTriangles is the triangle count of every cluster at each level, summed over primitives.
	LevelTriangles []int   `json:"levelTriangles"`
	Roots          int     `json:"roots"`
	MaxError       float64 `json:"maxError"`
}

// The sidecar BuildMeshletsGLB writes, <model>.meshlets.json, is one JSON object:
//
//	format, version   "kiln-meshlets", 1
//	source            the model file's base name
//	maxVertices, maxTriangles, coneWeight
//	primitives[]      one entry per triangle-list primitive, in glTF mesh and primitive order:
//	  mesh, primitive   glTF indices; vertices index that primitive's decoded vertex attributes
//	  vertexCount, triangleCount
//	  meshlets        4 uints per meshlet: vertexOffset, triangleOffset (into triangles, in entries), vertexCount, triangleCount
//	  vertices        meshlet-local to primitive vertex indices
//	  triangles       3 meshlet-local vertex indices (0-255) per triangle
//	  bounds          11 floats per meshlet: sphere centre xyz and radius, cone apex xyz, cone axis xyz, cone cutoff
//	  lod             only with -lod; the cluster DAG over position-welded geometry:
//	    positions       3 floats per DAG vertex; the first len(sourceVertices) are the welded input vertices
//	    sourceVertices  the lowest primitive vertex index each welded input vertex came from
//	    clusters, vertices, triangles, bounds   as above, over positions
//	    level           per cluster, 0 for the input meshlets
//	    error, parentError                      per cluster: object-space error of the cluster and of the group that replaces it (3.4028235e+38, the float32 maximum, for roots)
//	    lodBounds, parentLodBounds              4 floats per cluster: the spheres to project those errors from
//	    group, parentGroup                      per cluster: the group that made it (-1 at level 0) and the group that consumes it (-1 for roots)
//
// A runtime draws cluster c when error(c) <= t < parentError(c) for a projected threshold t; every cluster of a group shares its error and sphere, so any t picks a watertight cut.
type meshletSidecar struct {
	Format       string             `json:"format"`
	Version      int                `json:"version"`
	Source       string             `json:"source"`
	MaxVertices  int                `json:"maxVertices"`
	MaxTriangles int                `json:"maxTriangles"`
	ConeWeight   float64            `json:"coneWeight"`
	Primitives   []meshletPrimitive `json:"primitives"`
}

type meshletPrimitive struct {
	Mesh          int    `json:"mesh"`
	Primitive     int    `json:"primitive"`
	Name          string `json:"name,omitempty"`
	VertexCount   int    `json:"vertexCount"`
	TriangleCount int    `json:"triangleCount"`
	meshletArrays
	LOD *lodDAG `json:"lod,omitempty"`
}

type meshletArrays struct {
	Meshlets  []uint32  `json:"meshlets"`
	Vertices  []uint32  `json:"vertices"`
	Triangles []uint16  `json:"triangles"`
	Bounds    []float32 `json:"bounds"`
}

// MeshletBoundsStride is the number of floats per meshlet in the sidecar's bounds arrays.
const MeshletBoundsStride = 11

func newMeshletArrays(ms meshopt.Meshlets, positions [][3]float32) (meshletArrays, []meshopt.Bounds) {
	a := meshletArrays{
		Meshlets:  make([]uint32, 0, 4*len(ms.Meshlets)),
		Vertices:  ms.Vertices,
		Triangles: make([]uint16, len(ms.Triangles)),
		Bounds:    make([]float32, 0, MeshletBoundsStride*len(ms.Meshlets)),
	}
	for i, t := range ms.Triangles {
		a.Triangles[i] = uint16(t)
	}
	bounds := make([]meshopt.Bounds, len(ms.Meshlets))
	for i, m := range ms.Meshlets {
		a.Meshlets = append(a.Meshlets, m.VertexOffset, m.TriangleOffset, m.VertexCount, m.TriangleCount)
		b := meshopt.ComputeMeshletBounds(ms, m, positions)
		bounds[i] = b
		a.Bounds = append(a.Bounds, b.Center[0], b.Center[1], b.Center[2], b.Radius,
			b.ConeApex[0], b.ConeApex[1], b.ConeApex[2], b.ConeAxis[0], b.ConeAxis[1], b.ConeAxis[2], b.ConeCutoff)
	}
	return a, bounds
}

// BuildMeshletsGLB splits every triangle primitive of the glTF model at inPath into meshlets and writes them, with their culling bounds and, when opts.LOD is set, a cluster LOD DAG, to the JSON sidecar outPath (default <model>.meshlets.json). colorsPath, when set, receives a copy of the model coloured by meshlet for inspection.
func BuildMeshletsGLB(inPath, outPath, colorsPath string, opts MeshletOptions) (MeshletReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshletReport{}, errors.New("meshlets: input path is required")
	}
	if err := opts.Validate(); err != nil {
		return MeshletReport{}, err
	}
	if outPath == "" {
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + ".meshlets.json"
	}
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshletReport{}, fmt.Errorf("meshlets: resolve %s: %w", inPath, err)
	}
	doc, err := modelfile.LoadFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn))
	if err != nil {
		return MeshletReport{}, fmt.Errorf("meshlets: load %s: %w", inPath, err)
	}

	side := meshletSidecar{
		Format: "kiln-meshlets", Version: 1, Source: filepath.Base(inPath),
		MaxVertices: opts.MaxVertices, MaxTriangles: opts.MaxTriangles, ConeWeight: opts.ConeWeight,
	}
	rep := MeshletReport{Input: inPath}
	var vertSum, triSum, radiusSum float64
	for mi, mesh := range doc.Meshes {
		for pi, prim := range mesh.Primitives {
			if prim.Mode != gltf.ModeTriangles || len(prim.Positions) == 0 {
				rep.Skipped++
				continue
			}
			positions := meshletPositions(prim.Positions)
			indices := prim.Indices
			if indices == nil {
				indices = make([]uint32, len(positions)-len(positions)%3)
				for i := range indices {
					indices[i] = uint32(i)
				}
			}
			ms, err := meshopt.BuildMeshlets(indices, positions, opts.MaxVertices, opts.MaxTriangles, float32(opts.ConeWeight))
			if err != nil {
				return MeshletReport{}, fmt.Errorf("meshlets: mesh %d primitive %d: %w", mi, pi, err)
			}
			arrays, bounds := newMeshletArrays(ms, positions)
			mp := meshletPrimitive{Mesh: mi, Primitive: pi, Name: mesh.Name, VertexCount: len(positions), TriangleCount: len(indices) / 3, meshletArrays: arrays}
			rep.Primitives++
			rep.Triangles += len(indices) / 3
			rep.Meshlets += len(ms.Meshlets)
			for i, m := range ms.Meshlets {
				vertSum += float64(m.VertexCount) / float64(opts.MaxVertices)
				triSum += float64(m.TriangleCount) / float64(opts.MaxTriangles)
				b := bounds[i]
				rep.ConeCutoff += float64(b.ConeCutoff)
				if b.ConeCutoff < 1 {
					rep.Cullable++
				}
				radiusSum += float64(b.Radius)
				rep.MaxRadius = math.Max(rep.MaxRadius, float64(b.Radius))
			}
			if opts.LOD {
				dag, err := buildClusterLOD(indices, positions, opts)
				if err != nil {
					return MeshletReport{}, fmt.Errorf("meshlets: mesh %d primitive %d: %w", mi, pi, err)
				}
				mp.LOD = dag.sidecar()
				rep.LOD = dag.summarize(rep.LOD)
			}
			side.Primitives = append(side.Primitives, mp)
		}
	}
	if rep.Primitives == 0 {
		return MeshletReport{}, fmt.Errorf("meshlets: %s has no triangle primitives", inPath)
	}
	if n := float64(rep.Meshlets); n > 0 {
		rep.VertexFill, rep.TriangleFill = vertSum/n, triSum/n
		rep.ConeCutoff /= n
		rep.MeanRadius = radiusSum / n
	}

	data, err := json.Marshal(side)
	if err != nil {
		return MeshletReport{}, fmt.Errorf("meshlets: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshletReport{}, fmt.Errorf("meshlets: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := moptWriteFileAtomic(outPath, append(data, '\n')); err != nil {
		return MeshletReport{}, fmt.Errorf("meshlets: write %s: %w", outPath, err)
	}
	rep.Output = outPath

	if colorsPath != "" {
		if err := writeMeshletColorsGLB(absIn, colorsPath, opts); err != nil {
			return MeshletReport{}, err
		}
		rep.Colors = colorsPath
	}
	return rep, nil
}

func meshletPositions(ps []math3d.Vec3) [][3]float32 {
	out := make([][3]float32, len(ps))
	for i, p := range ps {
		out[i] = [3]float32{p.X, p.Y, p.Z}
	}
	return out
}

// writeMeshletColorsGLB writes the model at absIn to outPath with every meshlet of every part in its own flat colour, its vertices split per meshlet, to show the clustering in any viewer. Morph targets, LODs and lightmaps are dropped and every part shares one white material, so only the colours vary.
func writeMeshletColorsGLB(absIn, outPath string, opts MeshletOptions) error {
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return fmt.Errorf("meshlets: load %s: %w", absIn, err)
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return fmt.Errorf("meshlets: load %s: %s", absIn, d.Message)
		}
	}
	if sc == nil || sc.Built == nil {
		return fmt.Errorf("meshlets: load %s: empty scene", absIn)
	}
	id := 0
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := p.Mesh
			if len(src.Positions) == 0 {
				continue
			}
			idx := src.Indices
			if idx == nil {
				idx = make([]uint32, len(src.Positions)-len(src.Positions)%3)
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			ms, err := meshopt.BuildMeshlets(idx, meshletPositions(src.Positions), opts.MaxVertices, opts.MaxTriangles, float32(opts.ConeWeight))
			if err != nil {
				return fmt.Errorf("meshlets: %s part %d: %w", d.Object, pi, err)
			}
			if err := d.SetMorphTargets(pi, nil); err != nil {
				return fmt.Errorf("meshlets: %s part %d: %w", d.Object, pi, err)
			}
			var out render3d.Mesh
			var skin *scenemodel.PartSkin
			hasSkin := p.Skin != nil && len(p.Skin.Joints) == len(src.Positions) && len(p.Skin.Weights) == len(src.Positions)
			if hasSkin {
				skin = &scenemodel.PartSkin{}
			}
			for _, m := range ms.Meshlets {
				col := meshletColor(id)
				id++
				verts := ms.Vertices[m.VertexOffset : m.VertexOffset+m.VertexCount]
				for _, l := range ms.Triangles[m.TriangleOffset : m.TriangleOffset+3*m.TriangleCount] {
					v := verts[l]
					out.Indices = append(out.Indices, uint32(len(out.Positions)))
					out.Positions = append(out.Positions, src.Positions[v])
					if len(src.Normals) == len(src.Positions) {
						out.Normals = append(out.Normals, src.Normals[v])
					}
					if len(src.UVs) == len(src.Positions) {
						out.UVs = append(out.UVs, src.UVs[v])
					}
					out.LinearColors = append(out.LinearColors, col)
					if hasSkin {
						skin.Joints = append(skin.Joints, p.Skin.Joints[v])
						skin.Weights = append(skin.Weights, p.Skin.Weights[v])
					}
				}
			}
			p.Mesh = out
			p.VertexColors = out.LinearColors
			p.Skin = skin
			p.LODs = nil
			p.Lightmap = nil
			p.MaterialID = 0
			p.Material = scenemodel.Material{Name: "meshlets", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8}
		}
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return fmt.Errorf("meshlets: export %s: %w", outPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("meshlets: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := moptWriteFileAtomic(outPath, glb); err != nil {
		return fmt.Errorf("meshlets: write %s: %w", outPath, err)
	}
	return nil
}

// meshletColor spreads hues by the golden angle so neighbouring meshlet ids get distinct colours; the result is linear RGBA.
func meshletColor(id int) math3d.Vec4 {
	h := math.Mod(float64(id)*0.618033988749895, 1) * 6
	s, v := 0.65, 0.95
	if id%2 == 1 {
		v = 0.75
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	var r, g, bl float64
	switch int(h) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, bl = c, x
	case 3:
		g, bl = x, c
	case 4:
		r, bl = x, c
	default:
		r, bl = c, x
	}
	lin := func(u float64) float32 { return float32(math.Pow(u+v-c, 2.2)) }
	return math3d.Vec4{X: lin(r), Y: lin(g), Z: lin(bl), W: 1}
}

func moptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlets-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
