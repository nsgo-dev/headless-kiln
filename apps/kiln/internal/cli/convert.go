package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneboids"
)

var convertCommand = &command{
	name:    "convert",
	args:    "<model.fbx|.vox|.ply|.map|.gltf|.obj|.stl|.glb>",
	summary: "Convert a model to one .glb with its textures embedded: a binary .fbx (Mixamo, asset-store and DCC exports) with its hierarchy, materials, skins, blend shapes and animation stacks turned Y-up in metres, a MagicaVoxel .vox greedy-meshed with its scene graph and materials, a .ply mesh with its vertex colours, normals and UVs, a Quake or Valve 220 .map (TrenchBroom) with a node per brush entity, its lights and an empty node per other point entity, reporting what each leaves out, or any other model kiln import reads",
	define:  defineConvert,
}

type convertResult struct {
	result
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
}

func defineConvert(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		asJSON    bool
		voxelSize float64
		pivot     string
		colors    string
		mapScale  float64
	)
	fs.StringVar(&out, "o", "", "output .glb `file` (default <input dir>/<input stem>.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.Float64Var(&voxelSize, "voxel-size", sceneboids.DefaultVoxelSize, "edge of one voxel of a .vox in `metres`")
	fs.StringVar(&pivot, "voxel-pivot", string(sceneboids.VoxPivotBottomCenter), "where a .vox's voxels sit: bottom-center stands them on the origin, center centres them on it, origin keeps MagicaVoxel's")
	fs.StringVar(&colors, "voxel-colors", string(sceneboids.VoxColorsVertex), "how a .vox carries its palette: vertex colours, or texture, a 16x16 palette texture its faces' UVs point into")
	defineMapScale(fs, &mapScale)
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("convert takes one model file, got %d arguments", len(args))
		}
		in := args[0]
		if !isMeshModel(in) {
			return usagef("convert reads a .fbx, .vox, .ply, .map, .gltf, .obj, .stl or .glb model, got %q", in)
		}
		mapOpts, err := mapScaleOptions(fs, in, mapScale)
		if err != nil {
			return err
		}
		voxOpts := sceneboids.VoxOptions{VoxelSize: voxelSize, Pivot: sceneboids.VoxPivot(pivot), Colors: sceneboids.VoxColors(colors)}
		if isVox(in) {
			if voxelSize == 0 {
				return usagef("-voxel-size must be positive metres, got 0")
			}
			if err := voxOpts.Check(); err != nil {
				return usagef("%s", strings.TrimPrefix(err.Error(), "scene: "))
			}
		} else {
			var voxFlag string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "voxel-") {
					voxFlag = f.Name
				}
			})
			if voxFlag != "" {
				return usagef("-%s applies only to a .vox input", voxFlag)
			}
		}
		if out == "" {
			out = filepath.Join(filepath.Dir(in), strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		absIn, err := filepath.Abs(in)
		if err != nil {
			return err
		}
		if absOut, err := filepath.Abs(out); err != nil || absOut == absIn {
			return usagef("-o %q would overwrite the input; name another file", out)
		}
		doc := convertResult{result: result{Version: jsonVersion, Command: "convert"}, Input: in}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		var glb []byte
		if isMap(in) {
			data, rep, err := convertMapFile(in, mapOpts)
			doc.Map = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if isVox(in) {
			data, rep, err := convertVoxFile(in, voxOpts)
			doc.Vox = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if isPLY(in) {
			data, rep, err := convertPLYFile(in)
			doc.PLY = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else if isFBX(in) {
			data, rep, err := convertFBXFile(in)
			doc.FBX = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else {
			sc, ds, err := loadAssetScene(in)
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
		if err := mediaexr.WriteFile(out, glb); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes = out, len(glb)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(glb))
			if r := doc.FBX; r != nil {
				fmt.Fprintf(a.stdout, "  FBX %d, %s up, %g m per unit: %d meshes, %d triangles, %d materials, %d skins, %d morph targets, clips %s\n", r.Version, r.Up, r.UnitScale, r.Meshes, r.Triangles, r.Materials, r.Skins, r.MorphTargets, strings.Join(r.Clips, ", "))
				for _, d := range r.Dropped {
					fmt.Fprintf(a.stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
			if r := doc.PLY; r != nil {
				fmt.Fprintf(a.stdout, "  PLY %s: %d vertices, %d faces, %d triangles, normals %t, colours %t, UVs %t\n", r.Format, r.Vertices, r.Faces, r.Triangles, r.Normals, r.Colors, r.UVs)
				if len(r.Ignored) > 0 {
					fmt.Fprintf(a.stdout, "  left out %s\n", strings.Join(r.Ignored, ", "))
				}
			}
			if r := doc.Map; r != nil {
				printMapReport(a, r)
			}
			if r := doc.Vox; r != nil {
				fmt.Fprintf(a.stdout, "  vox %d: %d models, %d placed, %d voxels, %d triangles, %d materials, %.3g x %.3g x %.3g m\n", r.Version, r.Models, r.Instances, r.Voxels, r.Triangles, r.Materials, r.Size[0], r.Size[1], r.Size[2])
				for _, d := range r.Dropped {
					fmt.Fprintf(a.stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
