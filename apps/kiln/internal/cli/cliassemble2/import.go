package cliassemble2

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

var ImportCommand = &Command{
	Name:    "import",
	Args:    "<model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm>",
	Summary: "Import an external 3D model (.glb, .gltf, .obj, .stl, or .fbx, USD .usda/.usdc/.usdz, Collada .dae, Alembic .abc cache, 3MF .3mf, Blender .blend, MagicaVoxel .vox, .ply mesh, Quake/Valve 220 .map level or VRM 0.x/1.0 .vrm avatar converted to a .glb beside it) into a ready-to-render NSGo Game *.scene.yaml with an auto-framed camera, lighting and a fading floor, for its own materials or, with -look toon, cel shading; a .map's entities become objects that kiln export -o <file>.map writes back, and a .vrm's expressions become morph targets named for them and its springs a VRMC_springBone setup that kiln vrm writes back",
	Define:  defineImport,
}

func defineImport(a *App, fs *flag.FlagSet) func(args []string) error {
	previewSz := clicore.Size{W: 480, H: 360}
	var (
		out           string
		preview       string
		center        bool
		ground        bool
		floor         bool
		normalizeSize float64
		unit, up      string
		lookName      string
		asJSON        bool
		mapScale      float64
		pose          string
		bakeSize      int
		pointCloud    string
		extras        bool
		evaluate      string
	)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <model dir>/<model stem>.scene.yaml)")
	fs.StringVar(&preview, "preview", "", "optional preview PNG `file` to render immediately after import")
	fs.Var(&previewSz, "size", "preview PNG size `N|WxH` (used with -preview)")
	fs.BoolVar(&center, "center", true, "center the imported model horizontally at X=0, Z=0 (default false for a .map, whose origin places its level, and a .blend file staged with -look blend)")
	fs.BoolVar(&ground, "ground", true, "place the bottom of the imported model at Y=0 (default false for a .map and a .blend file staged with -look blend)")
	fs.BoolVar(&floor, "floor", true, "add a ground plane under the imported model, wide enough for kiln turntable and fading out before its edge, with its material in <scene stem>.floor.material.yaml (default false for a .map, which has floors of its own, and a .blend file staged with -look blend)")
	fs.StringVar(&lookName, "look", "", "`look` of the lights, backdrop and materials: pbr renders the model's own materials under a physically based rig, and is refused for a model whose materials carry toon looks; toon lights it for toon shading and, unless every material of the model carries a toon look of its own (as kiln mesh -toon writes), lays <scene stem>.toon.material.yaml (two cel bands with a lavender shadow colour, an outline and a soft rim) over its textures with materialOverlay; blend, for a .blend file, stages its own scene as Cycles renders it, where the file places it: its world as an hdr sky and its volume or mist pass as fog, its view transform, exposure and gamma, its unit scale, and its cameras, lights with their light linking, sphere and volume light probes, speakers, whose sounds it writes beside the scene, and rigid bodies and constraints, as body3d, collider3d and joint3d objects (default blend for a .blend file with a world, camera, light, light probe, speaker or rigid body, toon for a model whose materials carry toon looks, else pbr)")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale the model so its largest dimension equals `metres` (0 keeps native size)")
	fs.StringVar(&unit, "unit", "", "length `unit` the model is in: m, cm, mm or in (default mm for .stl, which carries no unit, and m for the others; an .fbx, USD, Collada, 3MF or .blend file states its own)")
	fs.StringVar(&up, "up", "", "the model's up `axis`, y or z, turned to the scene's +Y (default z for .stl, as slicers and CAD tools write it, and y for the others; an .fbx, USD, Collada, 3MF or .blend file states its own)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	climesh.DefineMapScale(fs, &mapScale)
	climesh.DefinePose(fs, &pose)
	climesh.DefineBakeSize(fs, &bakeSize)
	climesh.DefinePointCloud(fs, &pointCloud)
	climesh.DefineExtras(fs, &extras)
	climesh.DefineEvaluate(fs, &evaluate)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("import takes one model file (.glb, .gltf, .obj, .stl, .fbx, .usda, .usdc, .usdz, .dae, .abc, .3mf, .blend, .vox, .ply, .map or .vrm), got %d arguments", len(args))
		}
		modelPath := args[0]
		ext := strings.ToLower(filepath.Ext(modelPath))
		if !clicore.IsMeshModel(modelPath) && !climesh.IsVRM(modelPath) {
			return clicore.Usagef("model %q must end with .glb, .gltf, .obj, .stl, .fbx, .usda, .usdc, .usdz, .usd, .dae, .abc, .3mf, .blend, .vox, .ply, .map or .vrm", modelPath)
		}
		if err := clikit.OnlyWith(fs, preview != "", "-preview", "size"); err != nil {
			return err
		}
		mapOpts, err := climesh.MapScaleOptions(fs, modelPath, mapScale)
		if err != nil {
			return err
		}
		blendOpts, err := climesh.BlendOptions(fs, modelPath, pose, bakeSize, pointCloud, extras, evaluate)
		if err != nil {
			return err
		}
		if ext == ".map" {
			if unit != "" || up != "" {
				return clicore.Usagef("-unit and -up do not apply to a .map, which is converted Y-up at -map-scale metres per unit")
			}
			// A level keeps its origin and needs no floor of import's, unless asked for.
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			center, ground, floor = center && set["center"], ground && set["ground"], floor && set["floor"]
		}
		if ext == ".fbx" && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to an .fbx, which states its unit and axes in its GlobalSettings")
		}
		if (climesh.IsUSD(modelPath) || climesh.IsCollada(modelPath)) && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to a USD or Collada file, which states its unit and up axis itself (metersPerUnit and upAxis, asset/unit and up_axis)")
		}
		if ext == ".vrm" && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to a .vrm, which is in metres with +Y up and is turned to face +Z")
		}
		if climesh.Is3MF(modelPath) && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to a 3MF package, which states its unit and is Z-up")
		}
		if climesh.IsBlend(modelPath) && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to a .blend file, which is in metres with Z up and is turned Y-up as Blender's glTF exporter turns it")
		}
		if ext == ".vox" && (unit != "" || up != "") {
			return clicore.Usagef("-unit and -up do not apply to a .vox, which is converted Y-up at %g m per voxel; convert it with kiln convert -voxel-size for another size", sceneboids.DefaultVoxelSize)
		}
		frame, err := scenecore7.MeshFrame(ext, unit, up)
		if err != nil {
			return clicore.Usagef("-unit must be m, cm, mm or in and -up y or z, got -unit %q -up %q", unit, up)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return clicore.Usagef("-normalize-size must be non-negative metres, got %v", normalizeSize)
		}
		lookName = strings.ToLower(strings.TrimSpace(lookName))
		if lookName == clibakemaps.LookBlend {
			if !climesh.IsBlend(modelPath) {
				return clicore.Usagef("-look blend stages a .blend file's own scene, and %s is not a .blend file", modelPath)
			}
		} else if lookName != "" {
			if _, err := clibakemaps.ParseLook(lookName); err != nil {
				return err
			}
		}
		absModel, err := filepath.Abs(modelPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(absModel); err != nil {
			return err
		}
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
		// -o is checked before a model that is converted writes its GLB beside it, which the scene then references from the same directory.
		if out == "" {
			out = filepath.Join(filepath.Dir(modelPath), stem+".scene.yaml")
		}
		absOut, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		outDir := filepath.Dir(absOut)
		if rel, err := filepath.Rel(outDir, absModel); err != nil || strings.HasPrefix(rel, "..") {
			return clicore.Usagef("-o %q must be in the model's directory or an ancestor of it so the scene can reference %q without '..'", out, modelPath)
		}
		var converted string
		var fbxRep *scenefbx.FBXReport
		var voxRep *sceneboids.VoxReport
		var plyRep *scenelighting.PLYReport
		var mapRep *scenepagoda.MapReport
		var usdRep, daeRep, abcRep, threeMFRep, blendRep *sceneimport.Report
		var vrmRep *scenelod.VRMImportReport
		if climesh.IsMap(absModel) {
			// As for a .vox, the scene draws the .map converted to <model>.map.glb beside it.
			glb, rep, err := climesh.ConvertMapFile(absModel, mapOpts)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			mapRep = &rep
		} else if climesh.IsVox(absModel) {
			// As for an .fbx, the scene draws the .vox converted to <model>.vox.glb beside it.
			glb, rep, err := climesh.ConvertVoxFile(absModel, sceneboids.VoxOptions{})
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			voxRep = &rep
		} else if climesh.IsPLY(absModel) {
			// As for a .vox, the scene draws the .ply converted to <model>.ply.glb beside it, placed by -unit and -up.
			glb, rep, err := climesh.ConvertPLYFile(absModel)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			plyRep = &rep
		} else if climesh.IsFBX(absModel) {
			// NSGo Game's scenes draw glTF, OBJ and STL, so the scene draws the .fbx converted to <model>.fbx.glb beside it.
			glb, rep, err := climesh.ConvertFBXFile(absModel)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			fbxRep = &rep
		} else if climesh.IsVRM(absModel) {
			// As for an .fbx, the scene draws the .vrm converted to <model>.vrm.glb beside it, which kiln vrm writes back as a VRM.
			glb, rep, err := climesh.ConvertVRMFile(absModel)
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			absModel += ".glb"
			vrmRep = &rep
		} else if climesh.IsUSD(absModel) || climesh.IsCollada(absModel) || climesh.IsAlembic(absModel) || climesh.Is3MF(absModel) || climesh.IsBlend(absModel) {
			// As for an .fbx, the scene draws the USD, Collada, Alembic, 3MF or .blend file converted to <model>.<ext>.glb beside it; an Alembic cache, which carries no unit or up axis, is then placed by -unit and -up.
			convert, rep := climesh.ConvertColladaFile, &daeRep
			switch {
			case climesh.IsUSD(absModel):
				convert, rep = climesh.ConvertUSDFile, &usdRep
			case climesh.IsAlembic(absModel):
				convert, rep = climesh.ConvertAlembicFile, &abcRep
			case climesh.Is3MF(absModel):
				convert, rep = climesh.Convert3MFFile, &threeMFRep
			case climesh.IsBlend(absModel):
				convert = func(p string) ([]byte, sceneimport.Report, error) { return climesh.ConvertBlendFile(p, blendOpts) }
				rep = &blendRep
			}
			glb, r, err := convert(absModel)
			if err == nil && climesh.IsBlend(absModel) && !r.Draws() {
				// The scene is staged around the model, which a .blend file of cameras, lights and empties alone does not give.
				err = sceneimport.ErrBlendDrawsNothing
			}
			if err != nil {
				return fmt.Errorf("%s: %w", modelPath, err)
			}
			converted = modelPath + ".glb"
			if err := mediaexr.WriteFile(converted, glb); err != nil {
				return err
			}
			if _, err := climesh.WriteBlendSidecars(converted, r); err != nil {
				return err
			}
			absModel += ".glb"
			*rep = &r
		}
		modelDir := filepath.Dir(absModel)
		relModel, err := filepath.Rel(outDir, absModel)
		if err != nil {
			return err
		}
		relModel = filepath.ToSlash(relModel)

		// Probe the raw model in-memory to measure exact bounds, counts and animation clips.
		probeYAML := fmt.Sprintf(`version: 4
name: Probe
layers:
  - name: main
    objects:
      - id: asset
%s        model: %q
`, frame.ObjectYAML("        ", 1), filepath.Base(absModel))
		probe := filepath.Join(modelDir, "_kiln_import_probe.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(probe, []byte(probeYAML), scenecore2.LoadOptions{FS: os.DirFS(modelDir)})
		ds = scenecore4.WrappedModelDiagnostics(probe, modelPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := clibakemaps.ImportResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "import", Diagnostics: ds},
			Model:      modelPath,
			Scale:      1,
			Converted:  converted,
			FBX:        fbxRep,
			Vox:        voxRep,
			PLY:        plyRep,
			Map:        mapRep,
			USD:        usdRep,
			Collada:    daeRep,
			VRM:        vrmRep,
			Alembic:    abcRep,
			ThreeMF:    threeMFRep,
			Blend:      blendRep,
		}
		if vrmRep != nil {
			doc.Diagnostics = append(doc.Diagnostics, VRMDroppedDiagnostics(modelPath, vrmRep.Dropped)...)
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		// A model whose materials carry toon looks draws them itself: it is staged for toon shading, and a material laid over it would replace them.
		ownToon := false
		if mdl := sc.Built.Models["asset"]; mdl != nil {
			ownToon = scenefbx.HasToonMaterials(mdl.Doc)
		}
		// A .blend file with a world, camera, light, light probe or speaker is staged as Blender renders it, where it places its objects.
		var stage *sceneimport.BlendStage
		if blendRep != nil && blendRep.Stage != nil && (lookName == clibakemaps.LookBlend || lookName == "" && !ownToon && blendRep.Stage.Stages()) {
			stage = blendRep.Stage
			lookName = clibakemaps.LookBlend
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			center, ground, floor = center && set["center"], ground && set["ground"], floor && set["floor"]
		}
		switch {
		case stage != nil:
		case lookName == "" && ownToon:
			lookName = clibakemaps.LookToon
		case lookName == "":
			lookName = clibakemaps.LookPBR
		case lookName == clibakemaps.LookPBR && ownToon:
			// Every render draws the looks a model's materials carry, which a physically based rig blows out to white.
			return clicore.Usagef("-look pbr cannot stage %s: its materials carry toon looks of their own (kiln mesh -toon), which every render draws; use -look toon, or import the model from before -toon", modelPath)
		}
		look := clibakemaps.StagedLook()
		if stage == nil {
			if look, err = clibakemaps.ParseLook(lookName); err != nil {
				return err
			}
		}
		if ownToon {
			look.Model = ""
		}

		// Measure bounds and animation clips.
		bounds, ok, _ := scenecore8.TargetBounds(sc.Built, "asset")
		scale := 1.0
		if stage != nil && stage.Render.UnitScale > 0 {
			// A Blender unit is the scene's unit scale in metres.
			scale = stage.Render.UnitScale
		}
		var offset [3]float64
		var finalBounds *scenecore4.Box
		if ok {
			sz := bounds.Size()
			if normalizeSize > 0 {
				maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
				if maxDim > 1e-6 {
					scale = normalizeSize / maxDim
				}
			}
			sMin := [3]float64{float64(bounds.Min.X) * scale, float64(bounds.Min.Y) * scale, float64(bounds.Min.Z) * scale}
			sMax := [3]float64{float64(bounds.Max.X) * scale, float64(bounds.Max.Y) * scale, float64(bounds.Max.Z) * scale}
			if center {
				offset[0] = -(sMin[0] + sMax[0]) * 0.5
				offset[2] = -(sMin[2] + sMax[2]) * 0.5
				if !ground {
					offset[1] = -(sMin[1] + sMax[1]) * 0.5
				}
			}
			if ground {
				offset[1] = -sMin[1]
			}
			fMin := scenecore2.Vec{clicore.Round4(float32(sMin[0] + offset[0])), clicore.Round4(float32(sMin[1] + offset[1])), clicore.Round4(float32(sMin[2] + offset[2]))}
			fMax := scenecore2.Vec{clicore.Round4(float32(sMax[0] + offset[0])), clicore.Round4(float32(sMax[1] + offset[1])), clicore.Round4(float32(sMax[2] + offset[2]))}
			finalBounds = &scenecore4.Box{Min: fMin, Max: fMax}
		}

		// Compute counts and animation names.
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				doc.Vertices += len(m.Positions)
				if len(m.Indices) >= 3 {
					doc.Triangles += len(m.Indices) / 3
				} else {
					doc.Triangles += len(m.Positions) / 3
				}
			}
		}
		doc.Meshes = sc.Built.Meshes
		doc.Materials = sc.Built.Materials
		if mdl := sc.Built.Models["asset"]; mdl != nil && mdl.Doc != nil {
			for i, an := range mdl.Doc.Animations {
				name := an.Name
				if name == "" {
					name = fmt.Sprintf("clip_%d", i)
				}
				doc.Animations = append(doc.Animations, name)
			}
		}
		doc.Bounds = finalBounds
		doc.Scale = clispatial.Sig6(frame.Scale * scale)
		doc.Offset = scenecore2.Vec{clicore.Round4(float32(offset[0])), clicore.Round4(float32(offset[1])), clicore.Round4(float32(offset[2]))}

		// Compute an auto-framed 3/4 camera position for the imported scene.
		var camPos [3]float64
		var camPitch, camYaw float64
		var floorSize float64 = 6
		var camNear *float32
		if finalBounds != nil {
			cx := (finalBounds.Min[0] + finalBounds.Max[0]) * 0.5
			cy := (finalBounds.Min[1] + finalBounds.Max[1]) * 0.5
			cz := (finalBounds.Min[2] + finalBounds.Max[2]) * 0.5
			dx := finalBounds.Max[0] - finalBounds.Min[0]
			dy := finalBounds.Max[1] - finalBounds.Min[1]
			dz := finalBounds.Max[2] - finalBounds.Min[2]
			rad := math.Max(math.Sqrt(dx*dx+dy*dy+dz*dz)*0.5, scenecore4.MinFrameRadius)
			dist := rad * 3.1
			dirX, dirY, dirZ := 0.58, 0.42, 0.70
			nLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
			dirX, dirY, dirZ = dirX/nLen, dirY/nLen, dirZ/nLen
			camPos = [3]float64{cx + dirX*dist, cy + dirY*dist, cz + dirZ*dist}
			// Camera local -Z points toward center: yaw around Y, pitch around X.
			toX, toY, toZ := cx-camPos[0], cy-camPos[1], cz-camPos[2]
			camYaw = math.Atan2(-toX, -toZ)
			horiz := math.Sqrt(toX*toX + toZ*toZ)
			camPitch = math.Atan2(toY, horiz)
			// The floor reaches past what an orbiting camera sees around the model, kiln turntable's included, and fades out well inside its edge.
			floorSize = math.Max(4, math.Ceil(rad*10))
			camNear = scenecore4.ImportCameraNear(dist)
		} else {
			camPos = [3]float64{2.2, 1.6, 2.8}
			camPitch, camYaw = -0.35, 0.65
		}

		// Emit a clean, schema-valid NSGo Game v4 scene YAML.
		sceneStem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(absOut), ".yaml"), ".scene")
		floorMat := sceneStem + ".floor.material.yaml"
		modelMat := sceneStem + ".toon.material.yaml"
		var b strings.Builder
		fmt.Fprintf(&b, "version: 4\nname: %s\n", scenecore8.YAMLName(clicore.SanitizeFilePart(stem)))
		b.WriteString(look.Environment)
		modelID := clicore.SanitizeFilePart(stem)
		// The model is named after its file, so the objects around it give way when the file has the name of one of them.
		stagedID := func(name string) string {
			return scenecore2.PreviewID(name, func(id string) bool { return id == modelID })
		}
		var staged, modelObjects []sceneformat.ObjectDoc
		var stageFiles []sceneimport.StageFile
		if stage != nil {
			used := map[string]bool{stagedID("cam"): !stage.HasCamera(), stagedID("ground"): floor, modelID: !stage.Split()}
			modelObjects = stage.ModelObjects(relModel, scale, offset, used)
			var env *sceneformat.EnvironmentDoc
			env, staged, stageFiles = stage.Docs(scale, offset, relModel+climesh.WorldSuffix, sceneStem+".", used)
			settings := map[string]any{"render": stage.Render.RenderDoc()}
			if ph := stage.Physics3D(scale); ph != nil {
				settings["physics3d"] = ph
			}
			y, err := stagedYAML(settings, "")
			if err != nil {
				return err
			}
			b.WriteString(y)
			y, err = stagedYAML(map[string]any{"environment": env}, "")
			if err != nil {
				return err
			}
			b.WriteString(y)
		}
		b.WriteString("layers:\n  - name: main\n    objects:\n")
		if stage == nil || !stage.HasCamera() {
			fmt.Fprintf(&b, "      - id: %s\n        x: %.4g\n        \"y\": %.4g\n        posZ: %.4g\n        rotX: %.4g\n        rotY: %.4g\n        camera:\n          fov: 40\n%s          current: true\n",
				stagedID("cam"), clicore.Round4(float32(camPos[0])), clicore.Round4(float32(camPos[1])), clicore.Round4(float32(camPos[2])),
				clicore.Round4(float32(camPitch)), clicore.Round4(float32(camYaw)), scenecore2.ImportCameraNearYAML(camNear))
		}
		b.WriteString(strings.ReplaceAll(look.Lights, "- id: "+modelID+"\n", "- id: "+stagedID(modelID)+"\n"))
		if floor {
			fmt.Fprintf(&b, "      - id: %s\n        scaleX: %.4g\n        scaleZ: %.4g\n        mesh: plane\n        material: %q\n", stagedID("ground"), floorSize, floorSize, floorMat)
		}
		var place strings.Builder
		if math.Abs(offset[0]) > 1e-4 {
			fmt.Fprintf(&place, "        x: %.4g\n", clicore.Round4(float32(offset[0])))
		}
		if math.Abs(offset[1]) > 1e-4 {
			fmt.Fprintf(&place, "        \"y\": %.4g\n", clicore.Round4(float32(offset[1])))
		}
		if math.Abs(offset[2]) > 1e-4 {
			fmt.Fprintf(&place, "        posZ: %.4g\n", clicore.Round4(float32(offset[2])))
		}
		place.WriteString(frame.ObjectYAML("        ", scale))
		if mapRep != nil {
			used := map[string]bool{}
			for _, line := range strings.Split(b.String(), "\n") {
				if id, ok := strings.CutPrefix(strings.TrimSpace(line), "- id: "); ok {
					used[id] = true
				}
			}
			b.WriteString(climesh.MapImportYAML(mapRep, modelID, place.String(), relModel, look.MaterialRef(modelMat), used))
		} else if len(modelObjects) > 0 {
			// Rigid bodies draw each root object of the model as an object of its own.
			y, err := stagedYAML(modelObjects, "      ")
			if err != nil {
				return err
			}
			b.WriteString(y)
		} else {
			fmt.Fprintf(&b, "      - id: %s\n", scenecore8.YAMLName(modelID))
			b.WriteString(place.String())
			fmt.Fprintf(&b, "        model: %q\n", relModel)
			b.WriteString(look.MaterialRef(modelMat))
			if stage != nil {
				// Light links put the model's nodes on the render layers of the lights that reach them.
				if masks := stage.NodeMasks(); masks != nil {
					y, err := stagedYAML(map[string]any{"nodeMasks": masks}, "        ")
					if err != nil {
						return err
					}
					b.WriteString(y)
				}
			}
		}
		if len(staged) > 0 {
			y, err := stagedYAML(staged, "      ")
			if err != nil {
				return err
			}
			b.WriteString(y)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for _, mf := range []struct{ name, body string }{{floorMat, look.Floor}, {modelMat, look.Model}} {
			if mf.body == "" || (mf.name == floorMat && !floor) {
				continue
			}
			p := filepath.Join(filepath.Dir(out), mf.name)
			if err := mediaexr.WriteFile(p, []byte(mf.body)); err != nil {
				return err
			}
			doc.MaterialFiles = append(doc.MaterialFiles, p)
		}
		for _, f := range stageFiles {
			p := filepath.Join(outDir, filepath.FromSlash(f.Path))
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			doc.SoundFiles = append(doc.SoundFiles, p)
		}
		if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
			return err
		}
		doc.Scene = out
		if stage != nil {
			blendRep.Dropped = append(blendRep.Dropped, stage.Dropped...)
		}
		switch {
		case blendRep == nil || len(blendRep.ActiveClips) == 0:
		case len(modelObjects) > 0:
			blendRep.Dropped = append(blendRep.Dropped, sceneimport.Drop{Kind: "animation", Target: stem, Detail: "the active actions are not played in a cutscene, as rigid bodies split the model into an object per root node"})
		case stage != nil:
			// The staged scene plays the scene's frame range once, as Blender renders its animation.
			offset, length := stage.ClipTiming()
			if doc.Cutscene, err = writeActiveClips(out, clicore.SanitizeFilePart(stem), blendRep.ActiveClips, offset, length); err != nil {
				return err
			}
		default:
			if doc.Cutscene, err = writeActiveClips(out, clicore.SanitizeFilePart(stem), blendRep.ActiveClips, 0, 0); err != nil {
				return err
			}
		}

		if preview != "" {
			psc, pds, perr := sceneclothedit1.Load(out, scenecore2.LoadOptions{})
			if perr != nil {
				return perr
			}
			doc.Diagnostics = append(doc.Diagnostics, pds...)
			if !diag.HasErrors(pds) && psc != nil && psc.Built != nil {
				// Depth of field, which a staged .blend camera may have, renders single-sampled.
				msaa := 4
				if rendercore.AnyCameraHasDOF(psc.Built) {
					msaa = 1
				}
				sess, serr := renderanime.NewSession(psc.Built, rendercore.Options{W: previewSz.W, H: previewSz.H, MSAA: msaa})
				if serr != nil {
					return serr
				}
				defer sess.Close()
				cam, ok := psc.Built.ActiveCamera(float32(previewSz.W) / float32(previewSz.H))
				if ok {
					img, _, ferr := sess.Frame(cam)
					if ferr == nil {
						if err := climesh.WritePNGFile(preview, img); err != nil {
							return err
						}
						doc.Preview = preview
					}
				}
			}
		}

		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			if doc.Cutscene != "" {
				fmt.Fprintln(a.Stdout, doc.Cutscene)
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// VRMDroppedDiagnostics warns, one export-attribute-dropped diagnostic each, of what converting the VRM at path left out.
func VRMDroppedDiagnostics(path string, dropped []scenelod.VRMDropped) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range dropped {
		out = append(out, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: path,
			Message: fmt.Sprintf("%s on %s: %s", d.Kind, d.Target, d.Detail)})
	}
	return out
}

// writeActiveClips writes <scene stem>.cutscene.yaml beside the scene at scenePath: a track per clip that plays it on the model object target from the start, so kiln frames -anim plays what Blender plays. With a length, the cutscene plays that long from offset into each clip once, as Blender renders the scene's frame range; without one, each clip loops from its start, the cutscene as long as the longest. It plays them in a cutscene rather than on a gltfAnimation component by design: that component poses the model at its startTime whenever the scene builds (scenemodel/gltf_animation.go buildGLTFAnimation), while Kiln keeps the GLB's rest pose for static renders and exports (https://github.com/nsgo-dev/nsgo-game/issues/4819).
func writeActiveClips(scenePath, target string, clips []sceneimport.ActiveClip, offset, length float64) (string, error) {
	sec := func(d float64) string { return strconv.FormatFloat(d, 'f', -1, 64) + "s" }
	ranged := length > 0
	if !ranged {
		for _, c := range clips {
			length = max(length, c.Duration)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "version: 2\nkind: timeline\nscene: %q\nlength: %s\ntracks:\n", filepath.Base(scenePath), sec(length))
	for i, c := range clips {
		fmt.Fprintf(&b, "  - id: active%d\n    kind: animation\n    target: %s\n    clips:\n", i+1, target)
		if ranged {
			// A clip holds its last key past its end, as Blender holds an action's.
			fmt.Fprintf(&b, "      - {start: 0s, duration: %s, gltfClip: %q, clipOffset: %s}\n", sec(length), c.Name, sec(min(offset, c.Duration)))
		} else {
			fmt.Fprintf(&b, "      - {start: 0s, duration: %s, gltfClip: %q, loop: true}\n", sec(c.Duration), c.Name)
		}
	}
	base := filepath.Base(scenePath)
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".scene")
	p := filepath.Join(filepath.Dir(scenePath), stem+".cutscene.yaml")
	return p, os.WriteFile(p, []byte(b.String()), 0o644)
}

// stagedYAML writes v as YAML indented two spaces a level, each line after indent.
func stagedYAML(v any, indent string) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	var b strings.Builder
	for line := range strings.Lines(buf.String()) {
		b.WriteString(indent + line)
	}
	return b.String(), nil
}
