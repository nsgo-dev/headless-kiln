package cliassemble3

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var ConvertCommand = &cliassemble2.Command{
	Name:    "convert",
	Args:    "<model.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm|.gltf|.obj|.stl|.glb>",
	Summary: "Convert a model to one .glb with its textures embedded: a binary .fbx (Mixamo, asset-store and DCC exports) with its hierarchy, materials, skins, blend shapes and animation stacks turned Y-up in metres, a USD .usda, .usdc or .usdz stage with its composed layers, references, meshes and UsdPreviewSurface materials, a Collada .dae with its node hierarchy, common-profile materials, skins, morph targets and node animations, an Ogawa Alembic .abc cache with its Xforms and PolyMeshes, moving points becoming one morph target per sample keyed by a clip, a 3MF .3mf package with its build items, components and base materials, a Blender .blend file with its objects, meshes, Principled BSDF materials and packed images, armatures and shape keys, a MagicaVoxel .vox greedy-meshed with its scene graph and materials, a .ply mesh with its vertex colours, normals and UVs, a Quake or Valve 220 .map (TrenchBroom) with a node per brush entity, its lights and an empty node per other point entity, a VRM 0.x or 1.0 .vrm avatar turned to face +Z with its bones named for their roles, its expressions baked into morph targets named for them and its springs as VRMC_springBone, reporting what each leaves out, or any other model kiln import reads",
	Note:    "To write .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc, .usdz or another format, use kiln export.",
	Define:  defineConvert,
}

type ConvertResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	// FBX is what the conversion of an .fbx read and left out.
	FBX *scenefbx.FBXReport `json:"fbx,omitempty"`
	// Vox is what the conversion of a .vox read and left out.
	Vox *sceneboids.VoxReport `json:"vox,omitempty"`
	// PLY is what the conversion of a .ply read and left out.
	PLY *scenelighting.PLYReport `json:"ply,omitempty"`
	// Map is what the conversion of a .map read and left out.
	Map *scenepagoda.MapReport `json:"map,omitempty"`
	// USD is what the conversion of a USD stage read and left out.
	USD *sceneimport.Report `json:"usd,omitempty"`
	// Collada is what the conversion of a .dae read and left out.
	Collada *sceneimport.Report `json:"collada,omitempty"`
	// VRM is what the conversion of a .vrm read and left out.
	VRM *scenelod.VRMImportReport `json:"vrm,omitempty"`
	// Alembic is what the conversion of an .abc read and left out.
	Alembic *sceneimport.Report `json:"alembic,omitempty"`
	// ThreeMF is what the conversion of a .3mf read and left out.
	ThreeMF *sceneimport.Report `json:"threeMF,omitempty"`
	// Blend is what the conversion of a .blend read and left out.
	Blend *sceneimport.Report `json:"blend,omitempty"`
	// Sidecars lists the files written beside the output: a .blend file's edge marks and UV seams.
	Sidecars []string `json:"sidecars,omitempty"`
}

func defineConvert(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		asJSON     bool
		voxelSize  float64
		pivot      string
		colors     string
		mapScale   float64
		pose       string
		bakeSize   int
		pointCloud string
		extras     bool
		evaluate   string
	)
	fs.StringVar(&out, "o", "", "output .glb `file` (default <input dir>/<input stem>.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.Float64Var(&voxelSize, "voxel-size", sceneboids.DefaultVoxelSize, "edge of one voxel of a .vox in `metres`")
	fs.StringVar(&pivot, "voxel-pivot", string(sceneboids.VoxPivotBottomCenter), "where a .vox's voxels sit: bottom-center stands them on the origin, center centres them on it, origin keeps MagicaVoxel's")
	fs.StringVar(&colors, "voxel-colors", string(sceneboids.VoxColorsVertex), "how a .vox carries its palette: vertex colours, or texture, a 16x16 palette texture its faces' UVs point into")
	climesh.DefineMapScale(fs, &mapScale)
	climesh.DefinePose(fs, &pose)
	climesh.DefineBakeSize(fs, &bakeSize)
	climesh.DefinePointCloud(fs, &pointCloud)
	climesh.DefineExtras(fs, &extras)
	climesh.DefineEvaluate(fs, &evaluate)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("convert takes one model file, got %d arguments", len(args))
		}
		in := args[0]
		if !clicore.IsMeshModel(in) && !climesh.IsVRM(in) {
			return clicore.Usagef("convert reads a .fbx, .usda, .usdc, .usdz, .usd, .dae, .abc, .3mf, .blend, .vox, .ply, .map, .vrm, .gltf, .obj, .stl or .glb model, got %q", in)
		}
		mapOpts, err := climesh.MapScaleOptions(fs, in, mapScale)
		if err != nil {
			return err
		}
		blendOpts, err := climesh.BlendOptions(fs, in, pose, bakeSize, pointCloud, extras, evaluate)
		if err != nil {
			return err
		}
		voxOpts := sceneboids.VoxOptions{VoxelSize: voxelSize, Pivot: sceneboids.VoxPivot(pivot), Colors: sceneboids.VoxColors(colors)}
		if climesh.IsVox(in) {
			if voxelSize == 0 {
				return clicore.Usagef("-voxel-size must be positive metres, got 0")
			}
			if err := voxOpts.Check(); err != nil {
				return clicore.Usagef("%s", strings.TrimPrefix(err.Error(), "scene: "))
			}
		} else {
			var voxFlag string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "voxel-") {
					voxFlag = f.Name
				}
			})
			if voxFlag != "" {
				return clicore.Usagef("-%s applies only to a .vox input", voxFlag)
			}
		}
		if out == "" {
			out = filepath.Join(filepath.Dir(in), strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb, which kiln convert writes; kiln export %s -o %s writes the other formats", out, in, out)
		}
		absIn, err := filepath.Abs(in)
		if err != nil {
			return err
		}
		if absOut, err := filepath.Abs(out); err != nil || absOut == absIn {
			return clicore.Usagef("-o %q would overwrite the input; name another file", out)
		}
		doc := ConvertResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "convert"}, Input: in}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		var glb []byte
		// A scene drew the model, so the diagnostics already name its meshes at sockets.
		sceneChecked := false
		if climesh.IsMap(in) {
			data, rep, err := climesh.ConvertMapFile(in, mapOpts)
			doc.Map = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsVox(in) {
			data, rep, err := climesh.ConvertVoxFile(in, voxOpts)
			doc.Vox = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsPLY(in) {
			data, rep, err := climesh.ConvertPLYFile(in)
			doc.PLY = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsFBX(in) {
			data, rep, err := climesh.ConvertFBXFile(in)
			doc.FBX = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsUSD(in) {
			data, rep, err := climesh.ConvertUSDFile(in)
			doc.USD = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsVRM(in) {
			data, rep, err := climesh.ConvertVRMFile(in)
			if err != nil {
				return fail(err)
			}
			doc.VRM = &rep
			doc.Diagnostics = append(doc.Diagnostics, cliassemble2.VRMDroppedDiagnostics(in, rep.Dropped)...)
			glb = data
		} else if climesh.IsCollada(in) {
			data, rep, err := climesh.ConvertColladaFile(in)
			doc.Collada = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsAlembic(in) {
			data, rep, err := climesh.ConvertAlembicFile(in)
			doc.Alembic = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.Is3MF(in) {
			data, rep, err := climesh.Convert3MFFile(in)
			doc.ThreeMF = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if climesh.IsBlend(in) {
			data, rep, err := climesh.ConvertBlendFile(in, blendOpts)
			doc.Blend = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else {
			sceneChecked = true
			sc, ds, err := climesh.LoadAssetScene(in)
			doc.Diagnostics = ds
			if err != nil {
				return fail(err)
			}
			var anims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				anims = append(anims, mc.Animation)
			}
			if glb, _, err = sceneexportglb.ExportGLB(sc.Built, anims); err != nil {
				return fail(err)
			}
		}
		if !sceneChecked {
			if d, ok := sceneclothedit1.CheckGLBSockets(in, glb); ok {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		if err := mediaexr.WriteFile(out, glb); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes = out, len(glb)
		if doc.Blend != nil {
			if doc.Sidecars, err = climesh.WriteBlendSidecars(out, *doc.Blend); err != nil {
				return fail(err)
			}
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", out, len(glb))
			if r := doc.FBX; r != nil {
				fmt.Fprintf(a.Stdout, "  FBX %d, %s up, %g m per unit: %d meshes, %d triangles, %d materials, %d skins, %d morph targets, clips %s\n", r.Version, r.Up, r.UnitScale, r.Meshes, r.Triangles, r.Materials, r.Skins, r.MorphTargets, strings.Join(r.Clips, ", "))
				for _, d := range r.Dropped {
					fmt.Fprintf(a.Stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
			for _, r := range []*sceneimport.Report{doc.USD, doc.Collada, doc.Alembic, doc.ThreeMF, doc.Blend} {
				if r == nil {
					continue
				}
				name := "USD"
				switch r.Format {
				case "collada":
					name = strings.TrimSpace("Collada " + r.Version)
				case "alembic":
					name = strings.TrimSpace("Alembic from " + r.Creator)
					if r.Creator == "" {
						name = "Alembic"
					}
					if r.Frames > 0 {
						name += fmt.Sprintf(", %d samples at %g fps", r.Frames, r.FPS)
					}
				case "3mf":
					name = "3MF"
				case "blend":
					name = r.Creator
				}
				fmt.Fprintf(a.Stdout, "  %s, %s up, %g m per unit: %d meshes, %d triangles, %d materials, %d textures, %d skins, clips %s\n", name, r.Up, r.UnitScale, r.Meshes, r.Triangles, r.Materials, r.Textures, r.Skins, strings.Join(r.Clips, ", "))
				for _, d := range r.Dropped {
					fmt.Fprintf(a.Stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
			for _, p := range doc.Sidecars {
				fmt.Fprintf(a.Stdout, "  wrote %s\n", p)
			}
			if r := doc.PLY; r != nil {
				fmt.Fprintf(a.Stdout, "  PLY %s: %d vertices, %d faces, %d triangles, normals %t, colours %t, UVs %t\n", r.Format, r.Vertices, r.Faces, r.Triangles, r.Normals, r.Colors, r.UVs)
				if len(r.Ignored) > 0 {
					fmt.Fprintf(a.Stdout, "  left out %s\n", strings.Join(r.Ignored, ", "))
				}
			}
			if r := doc.Map; r != nil {
				printMapReport(a, r)
			}
			if r := doc.VRM; r != nil {
				fmt.Fprintf(a.Stdout, "  VRM %s: %d bones, %d expressions, %d springs, %d colliders\n", r.Version, len(r.Bones), len(r.Expressions), r.Springs, r.Colliders)
				for _, d := range r.Dropped {
					fmt.Fprintf(a.Stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
			if r := doc.Vox; r != nil {
				fmt.Fprintf(a.Stdout, "  vox %d: %d models, %d placed, %d voxels, %d triangles, %d materials, %.3g x %.3g x %.3g m\n", r.Version, r.Models, r.Instances, r.Voxels, r.Triangles, r.Materials, r.Size[0], r.Size[1], r.Size[2])
				for _, d := range r.Dropped {
					fmt.Fprintf(a.Stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
