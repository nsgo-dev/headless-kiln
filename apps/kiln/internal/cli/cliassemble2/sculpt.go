package cliassemble2

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

func DefineSculpt(a *App, fs *flag.FlagSet) func(args []string) error {
	prevSz := clicore.Size{W: 480, H: 480}
	def := clibakemaps.DefaultSculptOptions()
	var (
		out           string
		preview       string
		previewBy     string
		fast          bool
		view          string
		resolution    int
		smoothIters   int
		decimate      float64
		targetTris    int
		unwrapUV      bool
		center        bool
		ground        bool
		normalizeSize float64
		colorTexture  string
		normalMap     string
		aoMap         string
		ormMap        string
		aoRadius      float64
		aoStrength    float64
		asJSON        bool
		device        string
		pose          string
		draft         bool
		previewShape  string
		vars          clicore.ModelVars
	)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.Var(&vars.Seed, "seed", clicore.SeedUsage)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.StringVar(&previewBy, "preview-by", "", "colour the -preview by the `owner` of each vertex, primitive, group, material or bone, from a fixed palette, and write a legend next to it, its name ending .legend.json in place of .png, naming each colour with its source line, vertex share and place in the image")
	fs.StringVar(&view, "view", "", "look at the -preview from the `preset` front, back, right (or side), left, top, bottom, isometric, dimetric (orthographic) or iso, or from az,el in degrees (azimuth 0 = +Z, 90 = +X; elevation -89 to 89), instead of the studio camera at 32,22")
	fs.Var(&prevSz, "size", "preview PNG size `N|WxH` (used with -preview)")
	fs.StringVar(&previewShape, "preview-shape", "", "draw the -preview with the shape `name` from the file's shapes at full weight; the file still writes every shape at weight 0")
	fs.StringVar(&pose, "pose", "", "apply the pose `name` from the file's poses, which replaces the pos and rot of the frames it lists")
	fs.IntVar(&resolution, "resolution", 0, "override voxel grid `resolution` along the longest axis (12-1024; 0 uses file value or 48)")
	fs.BoolVar(&draft, "draft", false, "for a look, not for a model to hand in: sample each surface at half its resolution, or at what its thinnest part needs, several times faster; the baked maps still carry the detail, and maps of 1024 texels grow to 2048 where a close-up would blur them. kiln review builds so without -glb")
	fs.IntVar(&smoothIters, "smooth", def.Smooth, "post-extraction Taubin smoothing iterations `N` (0-50) of the main surface; a separate group's shells take the group's smooth")
	fs.Float64Var(&decimate, "decimate", 0, "optional QEM decimation target triangle `ratio` in (0, 1), instead of the file's triangles (excludes -target-tris)")
	fs.IntVar(&targetTris, "target-tris", 0, "optional QEM decimation target triangle count `N`, overriding the file's triangles (excludes -decimate)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts on the sculpted mesh")
	fs.BoolVar(&center, "center", false, "center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift sculpted geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale sculpted geometry so its largest dimension equals `metres`")
	fs.StringVar(&colorTexture, "color-texture", def.ColorTexture, "bake the blended colours into a base-colour texture of `size` texels, sampling the sculpt per texel so colour edges stay crisp: auto (512, or up to 2048 while the UV charts do not fit or a paint has fewer than 6 texels across it, only when an op: paint is finer than the triangles can draw, a baked AO or ORM map darkens the colours with aoDarken or a material has a surface or coats), off (keep them as vertex colours), or a power of two from 64 to 4096 (forces -unwrap-uv; bakes only when the colours differ)")
	fs.StringVar(&normalMap, "normal-map", def.NormalMap, "bake the surface detail the mesh does not hold, the 'layer: normal' detail layers and any finer than the grid, into a tangent-space normal map of `size` texels: auto (1024, or 2048 when the UV charts do not fit or 1024 gives a normal layer fewer than 2 texels across its finest octave, for a .glb, .fbx, .dae or USD sculpt with a normal detail layer or a material with a surface or coats), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with -color-texture)")
	fs.StringVar(&aoMap, "ao-map", def.AOMap, "bake deterministic SDF ambient occlusion into an occlusion map (or into the R channel of -orm-map) of `size` texels: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets aoRadius, aoStrength or aoDarken, or when -orm-map bakes), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.StringVar(&ormMap, "orm-map", def.ORMMap, "bake a packed occlusion/roughness/metallic (ORM) map of `size` texels, blending per-material roughness and metallic smoothly across colorBlend with optional curvature modulation: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets curvatureRoughness or has a material with a surface or coats), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.Float64Var(&aoRadius, "ao-radius", 0, "override SDF ambient-occlusion marching radius in `metres` (0 uses the file's aoRadius or an automatic radius from the sculpt's size)")
	fs.Float64Var(&aoStrength, "ao-strength", def.AOStrength, "override glTF occlusionTexture `strength` in [0, 1] (-1 uses the file's aoStrength or 1)")
	fs.BoolVar(&vars.NoCache, "no-cache", false, "build the file afresh instead of taking up the surfaces, and what the maps measured on them, of an earlier run that differs in colours, materials and paints only; the output is the same either way")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&device, "device", rendercore.DeviceCPU, "`device` that samples the field, places the mesh's vertices and bakes its maps: cpu (bit-exact per GOARCH, so the model is the same on every machine), gpu (compute shaders on the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; many times faster on large sculpts, and its vertices match the cpu's within float32 rounding; what it cannot evaluate, conform panels, sharpWith seams and deforms, stays on the cpu; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback)")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("sculpt takes one *.sculpt.yaml file, got %d arguments", len(args))
		}
		// A sculpt file may have any name but that of another kind of file, whose keys would all be called unknown.
		if l := strings.ToLower(args[0]); clicore.IsCADFile(l) || clicore.IsAssemblyFile(l) || strings.HasSuffix(l, ".scene.yaml") || clicore.IsMeshModel(l) {
			return clicore.Usagef("%q is not a sculpt file: kiln sculpt reads *.sculpt.yaml", args[0])
		}
		opts := clicore.SculptOptions{
			Resolution: resolution, Smooth: smoothIters, Decimate: decimate, TargetTris: targetTris,
			UnwrapUV: unwrapUV, Center: center, Ground: ground, NormalizeSize: normalizeSize,
			ColorTexture: colorTexture, NormalMap: normalMap, AOMap: aoMap, ORMMap: ormMap,
			AORadius: aoRadius, AOStrength: aoStrength, Pose: pose, PreviewShape: previewShape, Draft: draft,
			Vars: vars.SceneVars(),
		}
		var err error
		if opts.Device, err = clicore.ParseDeviceFlag(device); err != nil {
			return err
		}
		if err := opts.Validate(); err != nil {
			if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
				return clicore.Usagef("%s", ue.Msg)
			}
			return err
		}
		switch previewBy {
		case "", scenesculpt.SculptOwnerPrimitive, scenesculpt.SculptOwnerGroup, scenesculpt.SculptOwnerMaterial, scenesculpt.SculptOwnerBone:
		default:
			return clicore.Usagef("-preview-by must be primitive, group, material or bone, got %q", previewBy)
		}
		if previewBy != "" && preview == "" {
			return clicore.Usagef("-preview-by colours the -preview, so it needs -preview <file>")
		}
		if previewShape != "" && preview == "" {
			return clicore.Usagef("-preview-shape changes the -preview, so it needs -preview <file>")
		}
		var viewPreset string
		var viewAz, viewEl float32
		if view != "" {
			if preview == "" {
				return clicore.Usagef("-view turns the -preview, so it needs -preview <file>")
			}
			var err error
			if viewPreset, viewAz, viewEl, err = clibakemaps.ParseSculptView(view); err != nil {
				return err
			}
		}

		inPath := args[0]
		var cache *clicore.BuildCache
		if !a.ForCache {
			cache = clicore.OpenDefaultBuildCache(fs, inPath, "sculpt", out, vars)
		}
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		doc := clicore.SculptResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "sculpt"},
			Input:      inPath,
		}
		if out == "" {
			out = filepath.Join("out", clicore.SculptStem(inPath)+".glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		opts.Format = format
		if !a.ForCache {
			doc.NotWritten = out
		}
		if doc.Diagnostics, err = clicore.PaletteLock(inPath); err != nil || diag.HasErrors(doc.Diagnostics) {
			if err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if !vars.NoCache {
			opts.Kept = clicore.SculptKept(inPath)
		}
		b, err := clicore.BuildSculpt(inPath, raw, opts, &doc)
		if err != nil {
			return err
		}
		if b == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		sc, field, rep, paint, own := b.Scene, b.Field, b.Process, b.Paint, b.Own

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			if outBytes, err = authorglb.EncodeSculptGLB(sc, own.PartNames(sc, field)); err != nil {
				return err
			}
		default:
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.SculptFormatDrops(sc, field, format, paint)...)
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: b.Name, MaterialNames: clibakemaps.SculptMaterialNames(sc, paint)})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			if diag.HasErrors(eds) {
				diag.Sort(doc.Diagnostics)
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

		// The counts, bounds and preview are of the surface itself, which its fur would hide.
		furcoat.Undress(sc.Built)
		doc.File = out
		doc.Format = format
		doc.Bytes = len(outBytes)
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
		if wb, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
			doc.Bounds = &scenecore4.Box{
				Min: scenecore2.Vec{clicore.Round4(wb.Min.X), clicore.Round4(wb.Min.Y), clicore.Round4(wb.Min.Z)},
				Max: scenecore2.Vec{clicore.Round4(wb.Max.X), clicore.Round4(wb.Max.Y), clicore.Round4(wb.Max.Z)},
			}
			if preview != "" {
				// Owners are read at rest, where the field the mesh came from has them.
				var ids [][]int32
				var legend []scenesculpt.SculptLegendEntry
				if previewBy != "" {
					if ids, legend, err = own.View(sc, field, rep.Transform, raw, previewBy); err != nil {
						return err
					}
				}
				if b.ShapeIdx >= 0 {
					// The camera frames the mesh at rest, so previews of different shapes line up.
					b.Morphs.Apply(sc, b.ShapeIdx, 1)
					doc.PreviewShape = previewShape
				}
				aspect := float32(prevSz.W) / float32(prevSz.H)
				cam := scenecore8.FittedOrbitCamera(sc.Built, "", wb, 32, 22, 38, aspect)
				switch {
				case viewPreset != "":
					if cam, err = scenecore8.FittedViewCamera(sc.Built, "", wb, viewPreset, aspect); err != nil {
						return err
					}
				case view != "":
					cam = scenecore8.FittedOrbitCamera(sc.Built, "", wb, viewAz, viewEl, 38, aspect)
				}
				var img *image.RGBA
				if previewBy == "" {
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
				} else {
					img, _ = renderlookdev.RenderTinted(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), func(_, p, _ int, idx [3]int) [3]uint8 {
						return scenesculpt.SculptOwnerRGB(int(clibakemaps.MajorityOwner(ids[p], idx)))
					})
					clibakemaps.PlaceLegend(sc, cam, prevSz, ids, legend)
					doc.Legend = strings.TrimSuffix(preview, filepath.Ext(preview)) + ".legend.json"
					lb, err := json.MarshalIndent(clibakemaps.SculptLegend{By: previewBy, View: view, Preview: preview, Width: prevSz.W, Height: prevSz.H, Owners: legend}, "", "  ")
					if err != nil {
						return err
					}
					if err := mediaexr.WriteFile(doc.Legend, append(lb, '\n')); err != nil {
						return err
					}
				}
				if err := climesh.WritePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d triangles, %d bytes)\n", out, doc.Triangles, doc.Bytes)
			for _, f := range doc.Fur {
				why := ""
				if f.Named {
					why = ", grown for the name of the material; fur: none leaves it out"
				}
				what, in := fmt.Sprintf("%d shells", f.Shells), "one primitive"
				if f.Locks > 0 {
					what, in = fmt.Sprintf("%d locks of hair over short fur", f.Locks), "two primitives"
				}
				fmt.Fprintf(a.Stdout, "  fur on %s: %s, %d triangles in %s%s\n", strings.Join(f.Materials, ", "), what, f.Triangles, in, why)
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
			if doc.Legend != "" {
				fmt.Fprintln(a.Stdout, doc.Legend)
			}
		}
		cache.Store(out, doc.Diagnostics)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
