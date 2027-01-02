package cliassemble2

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportstep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

var CadCommand = &Command{
	Name:    "cad",
	Args:    "<file.cad.yaml>",
	Summary: "Build a watertight parametric hard-surface part or assembly from boxes, cylinders, cones, spheres, ISO screw threads, gears and other shapes in a *.cad.yaml file, with booleans, bevels and patterns, and export to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD",
	Define:  defineCAD,
}

func defineCAD(a *App, fs *flag.FlagSet) func(args []string) error {
	prevSz := clicore.Size{W: 480, H: 480}
	var (
		out          string
		preview      string
		fast         bool
		unwrapUV     bool
		paletteAtlas bool
		vertexAO     float64
		bakeAO       bool
		aoSize       int
		aoSamples    int
		aoStrength   float64
		aoDistance   float64
		aoTriangles  int
		uvSize       int
		center       bool
		ground       bool
		critique     bool
		colStr       string
		single       bool
		device       string
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.Var(&prevSz, "size", "preview PNG size `N|WxH` (used with -preview)")
	fs.BoolVar(&bakeAO, "bake-ao", false, "bake geometric crevice ambient occlusion per part into each .glb material's occlusion/ORM texture")
	fs.IntVar(&aoSize, "ao-size", sceneproject.DefaultCADBakeAOSize, "baked crevice occlusion texture size in `texels` per side of the largest part, a power of two from 64 to 4096; smaller parts get smaller ones (needs -bake-ao)")
	fs.IntVar(&aoSamples, "ao-samples", sceneproject.DefaultCADBakeAOSamples, "deterministic hemisphere ray samples per texel `N` for -bake-ao (1..256)")
	fs.Float64Var(&aoStrength, "ao-strength", 1, "glTF occlusionTexture `strength` in [0, 1] for -bake-ao")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum ambient occlusion ray length in `metres` (0 uses 8% of the diagonal for -vertex-ao or 15% for -bake-ao)")
	fs.IntVar(&aoTriangles, "ao-triangles", 0, "refine vertex occlusion up to `N` total GLB triangles without smoothing the shape (0 off)")
	fs.Float64Var(&vertexAO, "vertex-ao", 0, "bake ambient occlusion into linear COLOR_0 on a palette atlas, with `strength` from 0 (off) to 1")
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` that traces the -bake-ao and -vertex-ao rays: cpu (bit-exact per GOARCH, so the model is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Vulkan, Direct3D 11 or OpenGL renderer, with ray queries where it has them; faster, and its occlusion matches the cpu's but at rays grazing an edge; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). -preview always renders on the cpu")
	fs.BoolVar(&paletteAtlas, "palette-atlas", false, "pack opaque CAD parts into one .glb primitive with shared colour and metallic-roughness swatches, replacing part nodes and overlapping same-colour UV charts; refuses alpha, emission, transmission, coat, sheen and subsurface")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping UV charts on the exported mesh, planar or unfolded flat per part, whichever gives its least-resolved triangles more texels; .glb, .obj, .fbx, .usda, .usdc and .usdz output always has them")
	fs.IntVar(&uvSize, "uv-size", climesh.DefaultUVSize, "scale the UV charts to fill the UV square and keep 8 texels between them for a texture of `texels` per side, a power of two from 64 to 4096, whatever the size of the model; .stl, .3mf and .step output needs -unwrap-uv")
	fs.BoolVar(&center, "center", false, "center assembly at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift assembly vertically so minY == 0")
	fs.BoolVar(&critique, "critique", false, "emit craftsmanship warnings for intersecting parts, near-gaps and thin walls")
	fs.BoolVar(&single, "parts", false, "write each part as a node and draw call of its own in the .glb, called after its groups and itself (lid.handle), instead of one node for each entry of the file's parts with one primitive a material")
	fs.StringVar(&colStr, "collision", "", clicore.CollisionUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	params := clicore.DefineParam(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("cad takes one *.cad.yaml file, got %d arguments", len(args))
		}
		inPath := args[0]
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		colMode, err := clicore.ParseCollisionFlag("collision", colStr)
		if err != nil {
			return err
		}
		if !clicore.IsCADFile(inPath) {
			return clicore.Usagef("%q is not a CAD file: kiln cad reads *.cad.yaml", inPath)
		}
		var cache *clicore.BuildCache
		if !a.ForCache {
			cache = clicore.OpenDefaultBuildCache(fs, inPath, "cad", out, clicore.ModelVars{Params: *params})
		}
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := clicore.CadResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cad"},
			Input:      inPath,
		}
		if !a.ForCache {
			doc.NotWritten = cmp.Or(out, filepath.Join("out", clicore.CadStem(inPath)+".glb"))
		}

		parsed, diags := cadcore.Parse(inPath, raw)
		if len(diags) == 0 {
			diags = clicore.CadOverrides{Values: *params}.Apply(parsed, inPath)
		}
		if len(diags) == 0 {
			if diags, err = clicore.PaletteLock(inPath); err != nil {
				return err
			}
		}
		if len(diags) > 0 {
			doc.Diagnostics = diags
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".cad")
		if parsed.Name == "" {
			parsed.Name = clicore.SanitizeFilePart(stem)
		}
		if out == "" {
			out = filepath.Join("out", stem+".glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if math.IsNaN(vertexAO) || vertexAO < 0 || vertexAO > 1 {
			return clicore.Usagef("-vertex-ao must be in [0,1]")
		}
		if aoDistance < 0 || math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoTriangles < 0 {
			return clicore.Usagef("-ao-distance and -ao-triangles must be finite and nonnegative")
		}
		if aoTriangles != 0 && float32(vertexAO) == 0 {
			return clicore.Usagef("-ao-triangles needs -vertex-ao")
		}
		if aoDistance != 0 && float32(vertexAO) == 0 && !bakeAO {
			return clicore.Usagef("-ao-distance needs -vertex-ao or -bake-ao")
		}
		if vertexAO > 0 && !paletteAtlas {
			return clicore.Usagef("-vertex-ao needs -palette-atlas")
		}
		if paletteAtlas && format != "glb" {
			return clicore.Usagef("-palette-atlas needs .glb output")
		}
		if bakeAO && format != "glb" {
			return clicore.Usagef("-bake-ao needs .glb output")
		}
		if bakeAO && paletteAtlas {
			return clicore.Usagef("-bake-ao cannot be combined with -palette-atlas; use -vertex-ao with -palette-atlas")
		}
		for _, f := range []string{"ao-size", "ao-samples", "ao-strength"} {
			if set[f] && !bakeAO {
				return clicore.Usagef("-%s needs -bake-ao", f)
			}
		}
		if bakeAO {
			if !scenecore5.IsValidBakeSize(aoSize) {
				return clicore.Usagef("-ao-size must be a power of two from 64 to %d, got %d", scenecore3.MaxTextureSize, aoSize)
			}
			if aoSamples < 1 || aoSamples > 256 {
				return clicore.Usagef("-ao-samples must be between 1 and 256, got %d", aoSamples)
			}
			if math.IsNaN(aoStrength) || math.IsInf(aoStrength, 0) || aoStrength < 0 || aoStrength > 1 {
				return clicore.Usagef("-ao-strength must be in [0, 1], got %v", aoStrength)
			}
		}
		if colMode != nil && format != "glb" {
			return clicore.Usagef("-collision needs a .glb output, which alone carries collision nodes")
		}
		// Formats that carry UVs always get them, so a CAD model takes a texture or a material remap without another step.
		unwrapUV = unwrapUV || sceneexportmesh.FormatKeepsUVs(format)
		if err := climesh.CheckUVSize(fs, uvSize, unwrapUV); err != nil {
			return err
		}

		asm, compDiags := clicore.CompileCAD(parsed)
		if asm != nil && (format == "stl" || format == "3mf" || format == "step") {
			asm.RequireSolids(compDiags, "a ."+format)
		}
		compDiags = append(compDiags, formspec.AngleUnits(inPath, raw, "cad")...)
		if len(compDiags) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, compDiags...)
			if diag.HasErrors(compDiags) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		doc.Diagnostics = append(doc.Diagnostics, asm.BareJoints()...)

		sc, matNames, surfaces := clicore.BuildCADSceneNamed(asm)
		if unwrapUV || center || ground {
			unwrapAtlasSize := uvSize
			if bakeAO && !set["uv-size"] && aoSize < unwrapAtlasSize {
				unwrapAtlasSize = aoSize
			}
			rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
				UnwrapUV:            unwrapUV,
				UnwrapAtlasSize:     unwrapAtlasSize,
				UnwrapAtlasMax:      clicore.UvAtlasMax(fs, uvSize),
				UnwrapUnfold:        true,
				UnwrapAllowTextured: true,
				Center:              center,
				Ground:              ground,
			})
			if d, ok := climesh.UvSizeDiagnostic(err, inPath); ok {
				doc.Diagnostics = append(doc.Diagnostics, d)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err != nil {
				return err
			}
			doc.UVCharts = rep.UVCharts
			doc.UVCoverage = rep.UVCoverage
			sceneexportstep.TransformSurfaces(surfaces, rep.Transform)
			scenesurface.ShiftWarps(sc.Built, math3d.Vec3{X: rep.Transform[12], Y: rep.Transform[13], Z: rep.Transform[14]})
			asm.Nodes.Shift([3]float64{float64(rep.Transform[12]), float64(rep.Transform[13]), float64(rep.Transform[14])})
			if err := scenemeshops.EnsureNormalTangents(sc.Built); err != nil {
				return err
			}
			if unwrapUV {
				if err := authorbuild.SurfaceCAD(sc, 0); err != nil {
					d, ok := diag.FromLoadErr(err, diag.StageSchema)
					if !ok {
						return err
					}
					d.File = inPath
					d.Line, d.Column = diag.FindField(raw, d.Field)
					doc.Diagnostics = append(doc.Diagnostics, d)
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
			}
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			scenelod.NameMaterials(sc.Built, sc.MaterialNames)
			built := sc.Built
			if paletteAtlas {
				var info rendercore.DeviceInfo
				built, info, err = sceneproject.PackCADPalette(context.Background(), sc.Built, parsed.Name, sceneproject.CADVertexAO{Strength: float32(vertexAO), Distance: aoDistance, Triangles: aoTriangles, Device: device})
				if errors.Is(err, rendercore.ErrNoHardwareGPU) {
					return err
				}
				if err != nil {
					return clicore.Usagef("-palette-atlas: %v", err)
				}
				doc.DeviceDoc = clicore.DeviceDocOf(info)
			}
			if bakeAO {
				aoRes, err := sceneproject.BakeCADAO(context.Background(), built, sceneproject.CADBakeAOOptions{
					Size:        aoSize,
					Samples:     aoSamples,
					Distance:    aoDistance,
					Strength:    aoStrength,
					SetStrength: set["ao-strength"],
					Device:      device,
				})
				if err != nil {
					return err
				}
				doc.BakedAO = &aoRes
				doc.DeviceDoc = clicore.DeviceDocOf(aoRes.Device)
			}
			if aoTriangles > 0 {
				mesh := built.Drawables[0].Parts[0].Mesh
				doc.Triangles, doc.Vertices = len(mesh.Indices)/3, len(mesh.Positions)
			}
			if !paletteAtlas {
				// A node with the name of a socket draws nothing in NSGo Game.
				asm.Nodes.Rename(scenecore8.PartNodeName)
				for _, d := range built.Drawables {
					d.Node.Name = scenecore8.PartNodeName(d.Node.Name)
				}
			}
			if outBytes, err = sceneexportglb.EncodeGLBFull(built, nil); err != nil {
				return err
			}
			if !paletteAtlas {
				if outBytes, err = partnodes.Stage(outBytes, asm.Nodes); err != nil {
					return err
				}
				if !single {
					if outBytes, _, err = partnodes.Group(outBytes); err != nil {
						return err
					}
				}
				count, err := partnodes.CountOf(outBytes)
				if err != nil {
					return err
				}
				doc.Nodes = &count
				if outBytes, err = sceneautorig.SetPartNames(outBytes, clicore.CADPartNames(sc)); err != nil {
					return err
				}
			}
			if colMode != nil {
				col, err := clicore.FitCollision(sc, *colMode, parsed.Name)
				if err != nil {
					return clicore.Usagef("%v", err)
				}
				if outBytes, err = col.Apply(outBytes); err != nil {
					return err
				}
				doc.Collision = &col.Report
				if !asJSON {
					col.Summary(a.Stdout)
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
			// STL, OBJ and PLY declare no unit, so they keep the one kiln reads them back in (millimetres and metres) whatever the file's units, and Collada is written in metres.
			unit := asm.Units
			if format == "stl" || format == "obj" || format == "ply" || format == "dae" {
				unit = ""
			}
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Unit: unit, Name: parsed.Name, MaterialNames: matNames, Surfaces: surfaces})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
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
		doc.Volume = clispatial.Sig6(asm.Volume)
		doc.SurfaceArea = clispatial.Sig6(asm.SurfaceArea)
		// The exported mesh, welded by position, is the one source of truth for watertightness: the top-level flag, each part's flag and topology always agree, and a part that only breaks once exported fails here.
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
		doc.Watertight = asm.Watertight
		exportedWatertight := make(map[string]bool, len(asm.Parts))
		for _, p := range asm.Parts {
			wt := p.Topology.Watertight
			if t, ok := doc.Topology[p.Name]; ok && !t.Watertight {
				wt = false
			}
			if d, ok := clicore.CadExportLeakDiagnostic(inPath, p, doc.Topology); ok {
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
				craft.Contacts[i].Clearance = clispatial.Sig6(craft.Contacts[i].Clearance)
			}
			for i := range craft.Parts {
				w := &craft.Parts[i].WallThickness
				w.Min, w.P05, w.Median = clispatial.Sig6(w.Min), clispatial.Sig6(w.P05), clispatial.Sig6(w.Median)
				craft.Parts[i].MidSectionArea = clispatial.Sig6(craft.Parts[i].MidSectionArea)
			}
			doc.Contacts = craft.Contacts
			doc.Craftsmanship = craft
			if critique {
				doc.Diagnostics = append(doc.Diagnostics, cadcore.CritiqueDiagnostics(inPath, craft, craftOpts)...)
				diag.Sort(doc.Diagnostics)
			}
		}

		doc.Parts = make([]clicore.CadPartSummary, len(asm.Parts))
		for i, p := range asm.Parts {
			doc.Parts[i] = clicore.CadPartSummary{
				Name:        p.Name,
				Material:    p.Material,
				Triangles:   p.Topology.Triangles,
				Vertices:    p.Topology.Vertices,
				Volume:      clispatial.Sig6(p.Topology.Volume),
				SurfaceArea: clispatial.Sig6(p.Topology.SurfaceArea),
				Genus:       p.Topology.Genus,
				Watertight:  exportedWatertight[p.Name],
				Bounds: scenecore4.Box{
					Min: clispatial.V6(p.Bounds.Min),
					Max: clispatial.V6(p.Bounds.Max),
				},
			}
		}

		if wb, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
			doc.Bounds = &scenecore4.Box{
				Min: scenecore2.Vec{clispatial.R6(float64(wb.Min.X)), clispatial.R6(float64(wb.Min.Y)), clispatial.R6(float64(wb.Min.Z))},
				Max: scenecore2.Vec{clispatial.R6(float64(wb.Max.X)), clispatial.R6(float64(wb.Max.Y)), clispatial.R6(float64(wb.Max.Z))},
			}
			if preview != "" {
				cam := scenecore8.FittedOrbitCamera(sc.Built, "", wb, 32, 22, 38, float32(prevSz.W)/float32(prevSz.H))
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
				if err := climesh.WritePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON {
			parts := fmt.Sprintf("%d parts", len(asm.Parts))
			if doc.Nodes != nil {
				parts += ", " + doc.Nodes.String()
			}
			fmt.Fprintf(a.Stdout, "%s (%s, %d triangles, %d bytes)\n", out, parts, doc.Triangles, doc.Bytes)
			if doc.Nodes != nil && !single && doc.Nodes.Advice() != "" {
				fmt.Fprintln(a.Stdout, doc.Nodes.Advice())
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
		}
		cache.Store(out, doc.Diagnostics)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
