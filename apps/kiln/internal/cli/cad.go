package cli

import (
	"context"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportstep"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetopology"
)

var cadCommand = &command{
	name:    "cad",
	args:    "<file.cad.yaml>",
	summary: "Build a watertight parametric polyhedral hard-surface assembly from a *.cad.yaml file and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD",
	define:  defineCAD,
}

type cadPartSummary struct {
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

type cadResult struct {
	result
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
	Parts         []cadPartSummary                      `json:"parts,omitempty"`
	Topology      map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	Contacts      []cadcore.PartContact                 `json:"contacts,omitempty"`
	Craftsmanship *cadcore.CraftsmanshipReport          `json:"craftsmanship,omitempty"`
	Collision     *collisionReport                      `json:"collision,omitempty"`
}

func isCADFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".cad.yaml") || strings.HasSuffix(l, ".cad.yml")
}

func defineCAD(a *app, fs *flag.FlagSet) func(args []string) error {
	prevSz := size{W: 480, H: 480}
	var (
		out          string
		preview      string
		fast         bool
		unwrapUV     bool
		paletteAtlas bool
		vertexAO     float64
		aoDistance   float64
		aoTriangles  int
		uvSize       int
		center       bool
		ground       bool
		critique     bool
		colStr       string
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.Var(&prevSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum vertex occlusion ray length in `metres` (0 uses 8% of the diagonal)")
	fs.IntVar(&aoTriangles, "ao-triangles", 0, "refine vertex occlusion up to `N` total GLB triangles without smoothing the shape (0 off)")
	fs.Float64Var(&vertexAO, "vertex-ao", 0, "bake ambient occlusion into linear COLOR_0 on a palette atlas, with `strength` from 0 (off) to 1")
	fs.BoolVar(&paletteAtlas, "palette-atlas", false, "pack opaque CAD parts into one .glb primitive with shared colour and metallic-roughness swatches, replacing part nodes and overlapping same-colour UV charts; refuses alpha, emission, transmission, coat, sheen and subsurface")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping UV charts on the exported mesh, planar or unfolded flat per part, whichever gives its least-resolved triangles more texels; .glb, .obj, .fbx, .usda and .usdz output always has them")
	fs.IntVar(&uvSize, "uv-size", defaultUVSize, "scale the UV charts to fill the UV square and keep 8 texels between them for a texture of `texels` per side, a power of two from 64 to 4096, whatever the size of the model; .stl, .3mf and .step output needs -unwrap-uv")
	fs.BoolVar(&center, "center", false, "center assembly at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift assembly vertically so minY == 0")
	fs.BoolVar(&critique, "critique", false, "emit craftsmanship warnings for intersecting parts, near-gaps and thin walls")
	fs.StringVar(&colStr, "collision", "", collisionUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	params := defineParam(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("cad takes one *.cad.yaml file, got %d arguments", len(args))
		}
		inPath := args[0]
		colMode, err := parseCollisionFlag(colStr)
		if err != nil {
			return err
		}
		if !isCADFile(inPath) {
			return usagef("%q is not a CAD file: kiln cad reads *.cad.yaml", inPath)
		}
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := cadResult{
			result: result{Version: jsonVersion, Command: "cad"},
			Input:  inPath,
		}

		parsed, diags := cadcore.Parse(inPath, raw)
		if len(diags) == 0 {
			diags = cadOverrides{values: *params}.apply(parsed, inPath)
		}
		if len(diags) == 0 {
			if diags, err = paletteLock(inPath); err != nil {
				return err
			}
		}
		if len(diags) > 0 {
			doc.Diagnostics = diags
			return a.finish(asJSON, &doc, &doc.result)
		}

		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".cad")
		if parsed.Name == "" {
			parsed.Name = sanitizeFilePart(stem)
		}
		if out == "" {
			out = filepath.Join("out", stem+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}
		if math.IsNaN(vertexAO) || vertexAO < 0 || vertexAO > 1 {
			return usagef("-vertex-ao must be in [0,1]")
		}
		if aoDistance < 0 || math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoTriangles < 0 {
			return usagef("-ao-distance and -ao-triangles must be finite and nonnegative")
		}
		if (aoDistance != 0 || aoTriangles != 0) && float32(vertexAO) == 0 {
			return usagef("-ao-distance and -ao-triangles need -vertex-ao")
		}
		if vertexAO > 0 && !paletteAtlas {
			return usagef("-vertex-ao needs -palette-atlas")
		}
		if paletteAtlas && format != "glb" {
			return usagef("-palette-atlas needs .glb output")
		}
		if colMode != nil && format != "glb" {
			return usagef("-collision needs a .glb output, which alone carries collision nodes")
		}
		// Formats that carry UVs always get them, so a CAD model takes a texture or a material remap without another step.
		unwrapUV = unwrapUV || sceneexportmesh.FormatKeepsUVs(format)
		if err := checkUVSize(fs, uvSize, unwrapUV); err != nil {
			return err
		}

		asm, compDiags := compileCAD(parsed)
		if len(compDiags) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, compDiags...)
			if diag.HasErrors(compDiags) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		sc, matNames, surfaces := buildCADSceneNamed(asm)
		if unwrapUV || center || ground {
			rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
				UnwrapUV:        unwrapUV,
				UnwrapAtlasSize: uvSize,
				UnwrapAtlasMax:  uvAtlasMax(fs, uvSize),
				UnwrapUnfold:    true,
				Center:          center,
				Ground:          ground,
			})
			if d, ok := uvSizeDiagnostic(err, inPath); ok {
				doc.Diagnostics = append(doc.Diagnostics, d)
				return a.finish(asJSON, &doc, &doc.result)
			}
			if err != nil {
				return err
			}
			doc.UVCharts = rep.UVCharts
			doc.UVCoverage = rep.UVCoverage
			sceneexportstep.TransformSurfaces(surfaces, rep.Transform)
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			scenelod.NameMaterials(sc.Built, sc.MaterialNames)
			built := sc.Built
			if paletteAtlas {
				built, err = sceneproject.PackCADPalette(context.Background(), sc.Built, parsed.Name, sceneproject.CADVertexAO{Strength: float32(vertexAO), Distance: aoDistance, Triangles: aoTriangles})
				if err != nil {
					return usagef("-palette-atlas: %v", err)
				}
			}
			if aoTriangles > 0 {
				mesh := built.Drawables[0].Parts[0].Mesh
				doc.Triangles, doc.Vertices = len(mesh.Indices)/3, len(mesh.Positions)
			}
			if outBytes, err = sceneexportglb.EncodeGLBFull(built, nil); err != nil {
				return err
			}
			if colMode != nil {
				col, err := fitCollision(sc, *colMode, parsed.Name)
				if err != nil {
					return usagef("%v", err)
				}
				if outBytes, err = col.apply(outBytes); err != nil {
					return err
				}
				doc.Collision = &col.report
				if !asJSON {
					col.summary(a.stdout)
				}
			}
		default:
			if len(asm.Materials) > 1 && !sceneexportmesh.FormatKeepsMaterials(format) {
				what := "PBR materials"
				if format == "3mf" || format == "step" {
					what = "the roughness and metallic of its materials, keeping their base colours"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodeExportAttributeDropped,
					Stage:    diag.StageExport,
					File:     inPath,
					Message:  fmt.Sprintf("%s: the %s output drops %s", parsed.Name, format, what),
					Fix:      "write .glb to keep per-part PBR materials",
				})
			}
			var eds []diag.Diagnostic
			// STL and OBJ declare no unit, so they keep the one kiln reads them back in (millimetres and metres) whatever the file's units.
			unit := asm.Units
			if format == "stl" || format == "obj" {
				unit = ""
			}
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Unit: unit, Name: parsed.Name, MaterialNames: matNames, Surfaces: surfaces})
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

		doc.File = out
		doc.Format = format
		doc.Bytes = len(outBytes)
		doc.Units = asm.Units
		if aoTriangles == 0 {
			doc.Triangles = asm.Triangles
			doc.Vertices = asm.Vertices
		}
		doc.Volume = sig6(asm.Volume)
		doc.SurfaceArea = sig6(asm.SurfaceArea)
		// The exported mesh, welded by position, is the one source of truth for watertightness: the top-level flag, each part's flag and topology always agree, and a part that only breaks once exported fails here.
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
		doc.Watertight = asm.Watertight
		exportedWatertight := make(map[string]bool, len(asm.Parts))
		for _, p := range asm.Parts {
			wt := p.Topology.Watertight
			if t, ok := doc.Topology[p.Name]; ok && !t.Watertight {
				wt = false
			}
			if d, ok := cadExportLeakDiagnostic(inPath, p, doc.Topology); ok {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			exportedWatertight[p.Name] = wt
			doc.Watertight = doc.Watertight && wt
		}
		diag.Sort(doc.Diagnostics)

		if asJSON || critique {
			craftOpts := cadcore.CraftsmanshipOptions{Units: asm.Units}
			craft := cadcompile.AnalyzeCraftsmanship(asm, craftOpts)
			for i := range craft.Contacts {
				craft.Contacts[i].Clearance = sig6(craft.Contacts[i].Clearance)
			}
			for i := range craft.Parts {
				w := &craft.Parts[i].WallThickness
				w.Min, w.P05, w.Median = sig6(w.Min), sig6(w.P05), sig6(w.Median)
				craft.Parts[i].MidSectionArea = sig6(craft.Parts[i].MidSectionArea)
			}
			doc.Contacts = craft.Contacts
			doc.Craftsmanship = craft
			if critique {
				doc.Diagnostics = append(doc.Diagnostics, cadcore.CritiqueDiagnostics(inPath, craft, craftOpts)...)
				diag.Sort(doc.Diagnostics)
			}
		}

		doc.Parts = make([]cadPartSummary, len(asm.Parts))
		for i, p := range asm.Parts {
			doc.Parts[i] = cadPartSummary{
				Name:        p.Name,
				Material:    p.Material,
				Triangles:   p.Topology.Triangles,
				Vertices:    p.Topology.Vertices,
				Volume:      sig6(p.Topology.Volume),
				SurfaceArea: sig6(p.Topology.SurfaceArea),
				Genus:       p.Topology.Genus,
				Watertight:  exportedWatertight[p.Name],
				Bounds: scenecore4.Box{
					Min: v6(p.Bounds.Min),
					Max: v6(p.Bounds.Max),
				},
			}
		}

		if wb, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
			doc.Bounds = &scenecore4.Box{
				Min: scenecore2.Vec{r6(float64(wb.Min.X)), r6(float64(wb.Min.Y)), r6(float64(wb.Min.Z))},
				Max: scenecore2.Vec{r6(float64(wb.Max.X)), r6(float64(wb.Max.Y)), r6(float64(wb.Max.Z))},
			}
			if preview != "" {
				cam := scenecore7.OrbitCamera(wb, 32, 22, 0, 38, float32(prevSz.W)/float32(prevSz.H))
				var img *image.RGBA
				if fast {
					img, _, _ = renderanime.FastPreview(sc.Built, cam, renderlookdev.FastPreviewOptions{
						W:       prevSz.W,
						H:       prevSz.H,
						Shading: rendercore.ShadingMatcap,
						Matcap:  renderlookdev.MatcapClay,
					})
					doc.Fast = true
				} else {
					img, _ = renderlookdev.RenderMatcap(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), renderlookdev.MatcapClay)
				}
				if err := writePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d parts, %d triangles, %d bytes)\n", out, len(asm.Parts), doc.Triangles, doc.Bytes)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// uvAtlasMax is the largest texture size the UV charts may grow to: -uv-size when given, which they must fit, else scene.MaxCADUVSize.
func uvAtlasMax(fs *flag.FlagSet, size int) int {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "uv-size" })
	if set {
		return size
	}
	return max(size, scenemesh.MaxCADUVSize)
}

// unwrapCADUVs gives every part of a CAD scene the UVs kiln cad gives its .glb output (scene.UnwrapCADUVs).
func unwrapCADUVs(sc *sceneclothedit1.Scene) error {
	_, err := scenemeshops.UnwrapCADUVs(sc.Built)
	return err
}

// buildCADScene converts a compiled multi-part CAD assembly into a *scene.Scene
// with one Drawable per part and deterministic MeshID/MaterialID numbering.
func buildCADScene(asm *cadcompile.CompiledAssembly) *sceneclothedit1.Scene {
	sc, _, _ := buildCADSceneNamed(asm)
	return sc
}

// buildCADSceneNamed is buildCADScene that also returns the CAD material names by MaterialID and the curved surfaces under each part's triangles.
func buildCADSceneNamed(asm *cadcompile.CompiledAssembly) (*sceneclothedit1.Scene, map[uint32]string, map[*scenemodel.Drawable]scenecore.DrawableSurfaces) {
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
		tris := cp.Mesh.Triangulate(cp.Material)
		if len(tris) == 0 {
			continue
		}
		n := scene3d.NewNode(cp.Name)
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
	names := make(map[uint32]string, len(matNames))
	for i, n := range matNames {
		names[uint32(i+1)] = n
	}
	return &sceneclothedit1.Scene{Path: asm.Name + ".cad.yaml", Built: b, MaterialNames: names}, names, surfaces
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
func cadExportLeakDiagnostic(inPath string, p cadcompile.CompiledPart, topo map[string]scenetopology.TopologyInfo) (diag.Diagnostic, bool) {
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
func compileCAD(doc *cadcore.Doc) (*cadcompile.CompiledAssembly, []diag.Diagnostic) {
	return cadcompile.CompileWith(doc, cadcompile.CompileOptions{LoadMesh: sceneclothedit3.LoadMeshTriangles})
}
