package cliassemble3

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibedrock"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportdae"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// exportCommand exports a built 3D scene or a model file (and optional timeline cutscenes or posed frame) to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc, .usdz or an Alembic .abc geometry cache.
var ExportCommand = &cliassemble2.Command{
	Name:    "export",
	Args:    "<scene.yaml|model>",
	Summary: "Export a 3D scene or a model with its clips (and one or more timeline cutscenes as named glTF clips, or a posed frame) to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc or .usdz, or one clip of a scene or model to an Alembic .abc geometry cache, or its convex meshes as the brushes of a Valve 220 .map TrenchBroom opens, or a scene or model as a Minecraft Bedrock .geo.json entity of cubes with its texture, animations and Blockbench .bbmodel, or as a Unity, Unreal, Godot or NSGo Game level of its prototypes",
	Note:    "To turn a model file into one .glb, with a report of what its format left out, use kiln convert.",
	Define:  defineExport,
}

func defineExport(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		animList   clibakemaps.AnimListFlag
		onlyStr    string
		hideStr    string
		fps        int
		tSec       float64
		frameNum   int
		axes       clibakemaps.MeshAxisFlags
		asJSON     bool
		clipMode   string
		clipName   string
		space      string
		textures   climesh.TextureFlags
		deformOnly bool
		keepBones  string
		quantize   bool
		quantAnim  bool
		meshoptEXT bool
		meshoptKHR bool
		eventsFor  string
		eventsRM   string
		importFor  string
		cameras    bool
		plyASCII   bool
		focusOn    string
		seqFor     string
		usdMat     string
		mtlxShader string
		usdVars    bool
		usdLayers  string
		level      clibakemaps.LevelFlags
		mapScale   float64
		decompose  bool
		bed        clibedrock.Flags
	)
	fs.StringVar(&out, "o", "", "output `file` ending in "+clibakemaps.ExportFormatExts+" (default out/<scene name>.glb); an .abc is an Alembic geometry cache of one clip, the -anim cutscene or else the -clip model clip, sampled at -fps into an Xform and a PolyMesh for each mesh part, Y up in metres; a .map is a Valve 220 map of the scene's convex meshes as brushes, textured with their materials' names and UVs, and the objects whose properties carry a classname, as kiln import writes a .map's entities, as entities; a .geo.json is a Minecraft Bedrock entity geometry of a scene or a model file (.glb, .gltf, .fbx, .obj, ...): a bone per node, axis-aligned boxes as cubes and other surfaces as voxel cubes or poly meshes, X mirrored, with <stem>.png and the model's clips as <stem>.animation.json beside it")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&plyASCII, "ply-ascii", false, "write a .ply output's body as ASCII text rather than binary little endian")
	fs.Var(&animList, "anim", "timeline cutscene `spec` ([name=]file.cutscene.yaml); repeatable or comma-separated to embed multiple named animation clips into one .glb, .fbx or .dae (one animation stack or clip each; a .usda, .usdc or .usdz writes the one -clip names), or single clip posed via -t/-frame")
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to export (selection only)")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` (and descendants) to leave out of a model file, such as the ceiling of a room to look into")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("cutscene sampling rate `N` in frames per second (%d-%d; needs -anim, except for an .abc, which samples a model clip at it too)", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS))
	fs.Float64Var(&tSec, "t", 0, "pose time in `seconds` before exporting static geometry (needs single -anim; excludes -frame)")
	fs.IntVar(&frameNum, "frame", 0, "1-based pose `frame` before exporting static geometry (needs single -anim; excludes -t)")
	axes.Define(fs)
	textures.Define(fs)
	fs.StringVar(&clipMode, "model-clips", "keep", "`mode` for the glTF animations the scene's models carry: keep writes them into a .glb, .fbx or .dae, one into a .usda, .usdc or .usdz, or each into a .geo.json's <stem>.animation.json, drop leaves them out")
	fs.StringVar(&space, "space", "object", "`space` of an .abc's meshes: object, each mesh in its node's space under an Xform carrying the node's world matrix, or world, every mesh in world space under an identity Xform")
	fs.StringVar(&clipName, "clip", "", "`name` or 0-based index of the clip, from -anim or the models, that a .usda, .usdc or .usdz writes as time samples, or of the model clip an .abc samples (the only clip when omitted; required when there are several)")
	fs.BoolVar(&deformOnly, "deform-only", false, "strip the bones no vertex is weighted to (control, IK target, pole and helper bones) from a .glb, .fbx, .dae, .usda, .usdc or .usdz, reparenting what they held and baking every clip so the rest keep their world motion")
	fs.StringVar(&keepBones, "keep-bones", "", "comma-separated bone `names` -deform-only keeps although nothing is weighted to them, such as sockets")
	fs.BoolVar(&quantize, "quantize", false, "store a .glb's vertex data as KHR_mesh_quantization integers: positions int16, dequantized by the transform of the static, childless nodes drawing them (skinned, morphing and animated meshes keep float positions), normals and tangents int8, texture coordinates and colours uint16, and morph target deltas within [-1, 1] int16 positions and int8 normals and tangents")
	fs.BoolVar(&quantAnim, "quantize-anim", false, "store a .glb's animation rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float")
	fs.BoolVar(&meshoptEXT, "meshopt", false, "compress a .glb's geometry, skin and animation buffers with EXT_meshopt_compression after every other pass, except a buffer it would not shrink: float data exactly, -quantize normals and tangents with its octahedral filter and -quantize-anim rotations with its quaternion filter; the file lists the extension as required unless it has no compressed buffer")
	fs.BoolVar(&meshoptKHR, "meshopt-khr", false, "as -meshopt with KHR_meshopt_compression, its ratified successor, whose newer attribute codec compresses more and whose color filter takes -quantize colours, but which fewer readers support")
	fs.StringVar(&eventsFor, "events-sidecar", "", "also write the clips' events beside a .glb or .fbx for an engine's importer, as clip events -engine does: `unity` (<stem>.events.unity.yaml), unreal (<stem>.events.unreal.json and .py) or godot (<stem>.events.tres)")
	fs.StringVar(&eventsRM, "events-curves", "", "-events-sidecar: comma-separated rootmotion -curve `files` whose velocity, speed and yaw-rate curves go with their clips as float curves")
	fs.StringVar(&importFor, "import-sidecar", "", "also write the .glb or .fbx's import settings, each clip's loop and root motion and a humanoid's avatar, as clip import-settings does, for "+clibakemaps.ImportEnginesUsage+"; nsgo needs a .glb")
	fs.BoolVar(&cameras, "cameras", false, "write each camera track of the -anim cutscenes into a .fbx, .usda, .usdc or .usdz as a camera with its animated transform and lens (focal length, film gate, clipping, focus distance, and f-stop in USD), for Unreal Sequencer or Unity Timeline; focus and f-stop come from the cutscene's lens sidecar (<stem>.lens.yaml, written by camtrack) or the point the camera looks at")
	fs.StringVar(&focusOn, "focus-target", "", "-cameras or -sequence: object `id` every camera keeps in focus, over the lens sidecar's focus target and the cutscene's look-at point")
	fs.StringVar(&seqFor, "sequence", "", "also write the -anim cutscene beside a .glb or .fbx as an engine cinematic of its cameras (transform, lens and focus keyed at -fps), camera cuts, the objects its tracks drive and its signal markers: `godot` (<stem>.sequence.tscn, a scene with an AnimationPlayer), unity (<stem>.sequence.anim, an AnimationClip, with .unity.json and an editor script building it) or unreal (<stem>.sequence.unreal.json and the .py that builds a Level Sequence)")
	fs.StringVar(&usdMat, "usd-material", sceneexportmtlx.USDMaterialPreview, "`mode` of a .usda, .usdc or .usdz's materials: preview binds UsdPreviewSurface, materialx a MaterialX network in the mtlx render context, both binds the two, the preview surface staying the fallback of renderers without MaterialX")
	fs.StringVar(&mtlxShader, "mtlx-shader", sceneexportmtlx.MtlxOpenPBR, "MaterialX surface `shader` of -usd-material materialx or both: "+strings.Join(sceneexportmtlx.MtlxShaders, " or "))
	fs.BoolVar(&usdVars, "usd-variants", false, "write the KHR_materials_variants of the scene's .glb and .gltf models into a .usda, .usdc or .usdz as the materialVariant variant set, each variant binding the materials it switches, and the LOD chains of rigid meshes, <node>_LOD<n> nodes or MSFT_lod alternates, as the lod variant set")
	fs.StringVar(&usdLayers, "usd-layers", "", "comma-separated `parts` of a .usda, .usdc or .usdz written to sublayers of their own beside it, which its root layer lists: geometry and materials, and with -level usd also placements; each prototype's layer splits the same way")
	level.UsdLayers = &usdLayers
	level.Define(fs)
	climesh.DefineMapScale(fs, &mapScale)
	fs.BoolVar(&decompose, "decompose", false, "with a .map output, split a mesh that is not one closed convex solid into convex brushes by voxel-guided convex decomposition (kiln collision -mode decompose), which approximates its shape; without it such a mesh is an error")
	bed.Define(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["level"] {
			if len(args) != 1 {
				return clicore.Usagef("export takes one scene file, got %d arguments", len(args))
			}
			if clicore.IsMeshModel(args[0]) {
				return clicore.Usagef("-level writes the prototypes a scene places and where it places them, and %q is a model; kiln import writes a scene around it", args[0])
			}
			return cliassemble2.RunExportLevel(a, level, set, args[0], asJSON)
		}
		if set["out-dir"] || set["instance-threshold"] || set["unitypackage"] || set["unity-root"] || set["data-layers"] {
			return clicore.Usagef("-out-dir, -instance-threshold, -unitypackage, -unity-root and -data-layers need -level")
		}
		if clipMode != "keep" && clipMode != "drop" {
			return clicore.Usagef("-model-clips must be keep or drop, got %q", clipMode)
		}
		if len(args) != 1 {
			return clicore.Usagef("export takes one scene or model file, got %d arguments", len(args))
		}
		isABC := strings.EqualFold(filepath.Ext(out), ".abc")
		if set["space"] && !isABC {
			return clicore.Usagef("-space applies only to an .abc output")
		}
		if clibedrock.IsBedrock(out) {
			onlyIDs, err := climesh.ParseListFlag("-only", onlyStr)
			if err != nil {
				return err
			}
			return clibedrock.RunExport(a, clibedrock.Options{Set: set, ScenePath: args[0], Out: out, Only: onlyIDs, ClipMode: clipMode, AsJSON: asJSON, Flags: bed})
		}
		for _, name := range clibedrock.Names {
			if set[name] {
				return clicore.Usagef("-%s applies only to a .geo.json output", name)
			}
		}
		if climesh.IsMap(out) {
			onlyIDs, err := climesh.ParseListFlag("-only", onlyStr)
			if err != nil {
				return err
			}
			return runExportMap(a, climesh.ExportMapOptions{Set: set, ScenePath: args[0], Out: out, Only: onlyIDs, Scale: mapScale, Decompose: decompose, AsJSON: asJSON})
		}
		if set["map-scale"] || set["decompose"] {
			return clicore.Usagef("-map-scale and -decompose apply only to a .map output")
		}
		if isABC {
			onlyIDs, err := climesh.ParseListFlag("-only", onlyStr)
			if err != nil {
				return err
			}
			return cliassemble2.RunExportAlembic(a, clibakemaps.ExportAlembicOptions{Set: set, ScenePath: args[0], Out: out, Anims: animList.Items, Only: onlyIDs, Fps: fps, Clip: clipName, ClipMode: clipMode, Space: space, AsJSON: asJSON})
		}
		hasAnim := len(animList.Items) > 0
		if set["fps"] && !hasAnim {
			return clicore.Usagef("-fps needs -anim, the cutscene it samples")
		}
		if set["t"] && !hasAnim {
			return clicore.Usagef("-t needs -anim")
		}
		if set["frame"] && !hasAnim {
			return clicore.Usagef("-frame needs -anim")
		}
		if set["t"] && set["frame"] {
			return clicore.Usagef("-t and -frame cannot be used together")
		}
		if len(animList.Items) > 1 && (set["t"] || set["frame"]) {
			return clicore.Usagef("multiple -anim clips cannot be combined with static pose flags -t or -frame")
		}
		if cameras && !hasAnim {
			return clicore.Usagef("-cameras needs -anim, the cutscene whose cameras it writes")
		}
		if cameras && (set["t"] || set["frame"]) {
			return clicore.Usagef("-cameras writes animated cameras and cannot be combined with static pose flags -t or -frame")
		}
		if set["focus-target"] && !cameras && seqFor == "" {
			return clicore.Usagef("-focus-target needs -cameras or -sequence")
		}
		if seqFor != "" {
			if err := clicore.CheckEngine("sequence", seqFor); err != nil {
				return err
			}
			if len(animList.Items) != 1 {
				return clicore.Usagef("-sequence needs one -anim, the cutscene it writes, got %d", len(animList.Items))
			}
			if set["t"] || set["frame"] {
				return clicore.Usagef("-sequence writes the animated cutscene and cannot be combined with static pose flags -t or -frame")
			}
		}
		if fps < cutscene.MinGLTFExportFPS || fps > cutscene.MaxGLTFExportFPS {
			return clicore.Usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, fps)
		}
		if set["t"] && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
			return clicore.Usagef("-t must be non-negative, got %v", tSec)
		}
		if set["frame"] && frameNum < 1 {
			return clicore.Usagef("-frame must be at least 1, got %d", frameNum)
		}
		onlyIDs, err := climesh.ParseListFlag("-only", onlyStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		keepNames, err := climesh.ParseListFlag("-keep-bones", keepBones)
		if err != nil {
			return err
		}
		if set["keep-bones"] && !deformOnly {
			return clicore.Usagef("-keep-bones needs -deform-only")
		}

		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(scenePath)+".glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.ExportFormatExts)
		}
		if err := axes.Check(format); err != nil {
			return err
		}
		if deformOnly && !sceneexportmesh.FormatKeepsSkins(format) {
			return clicore.Usagef("-deform-only needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output, which keep skins, not .%s", format)
		}
		if plyASCII && format != "ply" {
			return clicore.Usagef("-ply-ascii applies only to .ply outputs, got a .%s output", format)
		}
		if quantize && format != "glb" {
			return clicore.Usagef("-quantize needs .glb output, not .%s", format)
		}
		if quantAnim && format != "glb" {
			return clicore.Usagef("-quantize-anim needs .glb output, not .%s", format)
		}
		if meshoptEXT && meshoptKHR {
			return clicore.Usagef("-meshopt and -meshopt-khr cannot be used together")
		}
		if (meshoptEXT || meshoptKHR) && format != "glb" {
			return clicore.Usagef("-meshopt and -meshopt-khr need .glb output, not .%s", format)
		}
		if !sceneexportmesh.FormatKeepsSkins(format) && len(animList.Items) > 1 {
			return clicore.Usagef("multiple -anim clips are supported only for .glb, .fbx, .dae, .usda, .usdc and .usdz export, not .%s", format)
		}
		if cameras && format != "fbx" && !clibakemaps.IsUSD(format) {
			return clicore.Usagef("-cameras needs a .fbx, .usda, .usdc or .usdz output, not .%s", format)
		}
		if set["clip"] && !clibakemaps.IsUSD(format) {
			return clicore.Usagef("-clip applies only to .usda, .usdc, .usdz and .abc outputs, got a .%s output", format)
		}
		if (set["usd-material"] || set["mtlx-shader"]) && !clibakemaps.IsUSD(format) {
			return clicore.Usagef("-usd-material and -mtlx-shader apply only to .usda, .usdc and .usdz outputs, got a .%s output", format)
		}
		if (usdVars || set["usd-layers"]) && !clibakemaps.IsUSD(format) {
			return clicore.Usagef("-usd-variants and -usd-layers apply only to .usda, .usdc and .usdz outputs, got a .%s output", format)
		}
		if usdVars && deformOnly {
			return clicore.Usagef("-usd-variants cannot be combined with -deform-only, whose read-back model no longer pairs with the variants' scenes")
		}
		layers, err := climesh.ParseListFlag("-usd-layers", usdLayers)
		if err != nil {
			return err
		}
		for _, p := range layers {
			if !slices.Contains(sceneexportusd.USDLayerParts, p) {
				return clicore.Usagef("-usd-layers %q: want %s, or placements with -level usd", p, strings.Join(sceneexportusd.USDLayerParts, ", "))
			}
		}
		if !slices.Contains(sceneexportmtlx.USDMaterialModes, usdMat) {
			return clicore.Usagef("-usd-material must be %s, got %q", strings.Join(sceneexportmtlx.USDMaterialModes, ", "), usdMat)
		}
		if !slices.Contains(sceneexportmtlx.MtlxShaders, mtlxShader) {
			return clicore.Usagef("-mtlx-shader must be %s, got %q", strings.Join(sceneexportmtlx.MtlxShaders, " or "), mtlxShader)
		}
		if set["mtlx-shader"] && usdMat == sceneexportmtlx.USDMaterialPreview {
			return clicore.Usagef("-mtlx-shader needs -usd-material materialx or both")
		}
		if set["clip"] && (set["t"] || set["frame"]) {
			return clicore.Usagef("-clip cannot be combined with static pose flags -t or -frame")
		}
		if seqFor != "" && format != "glb" && format != "fbx" {
			return clicore.Usagef("-sequence needs a .glb or .fbx output, which the sequence plays the object animation from, not .%s", format)
		}
		if eventsFor != "" {
			if err := clicore.CheckEngine("events-sidecar", eventsFor); err != nil {
				return err
			}
			if format != "glb" && format != "fbx" {
				return clicore.Usagef("-events-sidecar needs a .glb or .fbx output, not .%s", format)
			}
		} else if eventsRM != "" {
			return clicore.Usagef("-events-curves needs -events-sidecar")
		}
		var importEngines []string
		if importFor != "" {
			if importEngines, err = clibakemaps.ParseImportEngines("import-sidecar", importFor); err != nil {
				return err
			}
			if format != "glb" && format != "fbx" {
				return clicore.Usagef("-import-sidecar needs a .glb or .fbx output, not .%s", format)
			}
			if format == "fbx" && slices.Contains(importEngines, animimport.EngineNSGo) {
				return clicore.Usagef("-import-sidecar nsgo needs a .glb output, which NSGo Game imports")
			}
		}
		eventCurves, err := clispatial.LoadRootMotionCurves("events-curves", eventsRM)
		if err != nil {
			return err
		}
		texOpts, err := textures.Options(format)
		if err != nil {
			return err
		}

		var comp *clibakemaps.UsdCompositionInput
		if usdVars {
			comp = &clibakemaps.UsdCompositionInput{}
		}
		sc, ds, err := clibakemaps.LoadExportScene(scenePath, comp, format == "glb")
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			return err
		}
		if err != nil && !diag.HasErrors(ds) {
			return err
		}
		doc := clibakemaps.ExportResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "export", Diagnostics: ds},
			Scene:      scenePath,
			Format:     format,
			Only:       onlyIDs,
		}
		if len(animList.Items) == 1 {
			doc.Anim = animList.Items[0].File
		} else if len(animList.Items) > 1 {
			for _, it := range animList.Items {
				doc.Anims = append(doc.Anims, it.File)
			}
		}
		if diag.HasErrors(ds) || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, onlyIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%s", strings.Replace(err.Error(), "-isolate", "-only", 1))
		}
		defer restoreVis()
		defer scenecore5.IsolateCameras(sc.Built, onlyIDs)()
		defer scenecore5.IsolateLights(sc.Built, onlyIDs)()

		type loadedClip struct {
			name string
			file string
			clip *animimport.Clip
		}
		var clips []loadedClip
		usedNames := map[string]bool{}
		for _, spec := range animList.Items {
			clip, ads, lerr := animimport.Load(spec.File, sc, animimport.Options{FPS: fps})
			if lerr != nil {
				return lerr
			}
			doc.Diagnostics = append(doc.Diagnostics, ads...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(ads) || clip == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			clipName := spec.Name
			if clipName == "" {
				clipName = clibakemaps.CutsceneClipBase(spec.File)
			}
			if usedNames[clipName] {
				return clicore.Usagef("duplicate -anim clip name %q; prefix with name=file.cutscene.yaml to disambiguate", clipName)
			}
			usedNames[clipName] = true
			clips = append(clips, loadedClip{name: clipName, file: spec.File, clip: clip})
		}
		// exportCams are the cutscene cameras -cameras writes, each keyed in its clip.
		var exportCams []scenecore.ExportCamera
		if cameras {
			for _, lc := range clips {
				lens, err := animimport.ReadLens(lc.file)
				if err != nil {
					return clicore.Usagef("-cameras: %v", err)
				}
				cams, dropped, err := lc.clip.SampleCameras(fps, animimport.CameraOptions{Clip: lc.name, FocusTarget: focusOn, Lens: lens})
				if err != nil {
					return clicore.Usagef("-cameras: %v", err)
				}
				for _, name := range dropped {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
						Severity: diag.Warning,
						Code:     diag.CodeExportAttributeDropped,
						Stage:    diag.StageExport,
						File:     lc.file,
						Object:   name,
						Message:  fmt.Sprintf("%s: the .%s output drops the orthographic camera; -cameras writes perspective cameras", name, format),
						Fix:      "give the camera track a field of view or focal length",
					})
				}
				for _, c := range cams {
					exportCams = append(exportCams, c)
					if !slices.Contains(doc.Cameras, c.Name) {
						doc.Cameras = append(doc.Cameras, c.Name)
					}
				}
			}
		}

		// seq is the cutscene -sequence writes; the export fills in its model and events.
		var seq *animimport.Sequence
		if seqFor != "" {
			s, ds, err := clibakemaps.ExportSequence(clips[0].clip, clips[0].file, clips[0].name, fps, focusOn, format)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			seq = &s
		}
		// camerasWritten says the cutscene's cameras reach the output with their lens, as -cameras nodes or in the -sequence.
		camerasWritten := cameras || seq != nil

		poseAt := func() error {
			if len(clips) == 0 {
				return nil
			}
			lc := clips[0]
			var t time.Duration
			switch {
			case set["frame"]:
				if frameNum > lc.clip.Frames {
					return clicore.Usagef("-frame %d is past the last frame (%d) of %s at -fps %d", frameNum, lc.clip.Frames, lc.file, fps)
				}
				t = lc.clip.Time(frameNum)
			case set["t"]:
				if tSec > lc.clip.Length().Seconds()+1e-6 {
					return clicore.Usagef("-t %v is past the end of %s (%v)", tSec, lc.file, lc.clip.Length())
				}
				t = min(time.Duration(math.Round(tSec*float64(time.Second))), lc.clip.Length())
			}
			lc.clip.Pose(t)
			return nil
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		posed := set["t"] || set["frame"]
		// sampleClips samples the -anim cutscenes and, with -model-clips keep, the models' own clips into glTF clips, reporting what they drop.
		sampleClips := func() ([]scenemodel.GLBAnimation, error) {
			var anims []scenemodel.GLBAnimation
			if len(clips) > 0 && !posed {
				for _, lc := range clips {
					gltfAnim, serr := lc.clip.SampleGLTFAnimation(fps)
					if serr != nil {
						return nil, fmt.Errorf("export %s: %w", lc.name, serr)
					}
					if lc.name != "" {
						gltfAnim.Name = lc.name
					}
					// Report the tracks the sampler skipped as export-anim-dropped here and clear them, so ExportGLB does not copy them into its report and repeat them as export-attribute-dropped.
					for _, sk := range gltfAnim.Skipped {
						if camerasWritten && sk.Target == cutscene.CutsceneCameraNodeName {
							continue // -cameras or -sequence writes the camera's lens.
						}
						d := clibakemaps.AnimDropped(lc.file, sk.Target, gltfAnim.Name, sk.Detail)
						if sk.Target == cutscene.CutsceneCameraNodeName && format != "glb" {
							d.Fix = clibakemaps.CamerasFix
						}
						doc.Diagnostics = append(doc.Diagnostics, d)
					}
					gltfAnim.Skipped = nil
					anims = append(anims, gltfAnim)
				}
				doc.FPS = fps
			}
			if !posed && clipMode == "keep" {
				modelClips, drops := scenefbx.ModelClips(sc.Built, fps)
				for _, dr := range drops {
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.AnimDropped(scenePath, dr.Object, dr.Clip, dr.What))
				}
				for _, mc := range modelClips {
					a := mc.Animation
					if usedNames[a.Name] {
						a.Name = mc.Object + "/" + a.Name
					}
					usedNames[a.Name] = true
					anims = append(anims, a)
				}
				if format == "glb" {
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.PointerDropped(sc, scenePath, onlyIDs)...)
				}
			}
			return anims, nil
		}

		// stripped applies -deform-only to an .fbx, Collada or USD output by way of the .glb it strips: the export of the scene with anims, read back as a model with the clips that are left.
		stripped := func(anims []scenemodel.GLBAnimation) (*scenemodel.Built, []scenemodel.GLBAnimation, error) {
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
			if err != nil {
				return nil, nil, fmt.Errorf("export: %w", err)
			}
			glb, drep, err := animconstraints.DeformOnlyGLB(glb, animconstraints.DeformOnlyOptions{Keep: keepNames})
			if err != nil {
				if errors.Is(err, animconstraints.ErrNotAJoint) {
					return nil, nil, clicore.Usagef("-keep-bones: %v", err)
				}
				return nil, nil, fmt.Errorf("export -deform-only: %w", err)
			}
			doc.DeformOnly = &drep
			rsc, err := clibakemaps.LoadGLBBytes(glb, clicore.SceneBase(scenePath))
			if err != nil {
				return nil, nil, fmt.Errorf("export -deform-only: %w", err)
			}
			var left []scenemodel.GLBAnimation
			modelClips, _ := scenefbx.ModelClips(rsc.Built, fps)
			for _, mc := range modelClips {
				left = append(left, mc.Animation)
			}
			return rsc.Built, left, nil
		}
		// built is the scene the .fbx, Collada and USD encoders write, and materials names its materials: -deform-only's read-back .glb keeps the names only in the file.
		built, materials := sc.Built, sceneobject.MaterialNames(sc)
		// written are the clips the .glb, .fbx or .dae holds, whose events -events-sidecar writes.
		var written []scenemodel.GLBAnimation
		// analysed is the .glb -import-sidecar reads the clips' loops and root motion from: the output before its storage passes, or for a .fbx the same scene and clips as a .glb.
		var analysed []byte

		switch format {
		case "glb", "fbx", "dae":
			if posed {
				if err := poseAt(); err != nil {
					return err
				}
			}
			anims, err := sampleClips()
			if err != nil {
				return err
			}
			if format == "fbx" || format == "dae" {
				if deformOnly {
					if built, anims, err = stripped(anims); err != nil {
						return err
					}
					materials = nil
				}
				doc.Diagnostics = append(doc.Diagnostics, clibakemaps.MeshDropDiagnostics(built, format, usdMat, scenePath)...)
				doc.Diagnostics = append(doc.Diagnostics, clibakemaps.ModelDrops(sc, format, scenePath, onlyIDs, false)...)
				if eventsFor == "" {
					fix := clibakemaps.EventsFix
					if format == "fbx" {
						fix = "add -events-sidecar unity, unreal or godot to write them for the engine's importer, or write .glb to keep them"
					}
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.EventsDropped(anims, format, scenePath, fix)...)
				}
				for _, a := range anims {
					for _, ch := range a.Channels {
						if ch.Node == nil && !(camerasWritten && ch.NodeName == cutscene.CutsceneCameraNodeName) {
							d := clibakemaps.AnimDropped(scenePath, ch.NodeName, a.Name, fmt.Sprintf("the %s track of %s, which the .%s has no node for", ch.Path, ch.NodeName, format))
							if ch.NodeName == cutscene.CutsceneCameraNodeName && format == "fbx" {
								d.Fix = clibakemaps.CamerasFix
							}
							doc.Diagnostics = append(doc.Diagnostics, d)
						}
					}
					doc.AnimationNames = append(doc.AnimationNames, a.Name)
				}
				doc.Animations = len(anims)
				written = anims
				opts := axes.InternalSet(sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: clicore.SceneBase(scenePath), MaterialNames: materials, MapPrefix: strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)), Cameras: exportCams})
				if format == "dae" {
					outBytes, sidecars, doc.Triangles, err = sceneexportdae.EncodeDAE(built, anims, opts)
				} else {
					outBytes, sidecars, doc.Triangles, err = sceneexportcamera.EncodeFBX(built, anims, opts)
				}
				if err != nil {
					return fmt.Errorf("export: %w", err)
				}
				if len(importEngines) > 0 {
					if analysed, _, err = sceneexportglb.ExportGLB(built, anims); err != nil {
						return fmt.Errorf("export -import-sidecar: %w", err)
					}
				}
				diag.Sort(doc.Diagnostics)
				break
			}
			var report scenemodel.ExportReport
			// A model or an authoring file has kiln's studio lights here, which are not its own.
			lower := strings.ToLower(scenePath)
			outBytes, report, err = sceneexportglb.ExportGLBWith(sc.Built, scenemodel.ExportOptions{Animations: anims, Cameras: true, Lights: strings.HasSuffix(lower, ".scene.yaml") || strings.HasSuffix(lower, ".scene.yml")})
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
			if deformOnly {
				var drep animconstraints.DeformOnlyReport
				if outBytes, drep, err = animconstraints.DeformOnlyGLB(outBytes, animconstraints.DeformOnlyOptions{Keep: keepNames}); err != nil {
					if errors.Is(err, animconstraints.ErrNotAJoint) {
						return clicore.Usagef("-keep-bones: %v", err)
					}
					return fmt.Errorf("export -deform-only: %w", err)
				}
				doc.DeformOnly = &drep
				anims = slices.DeleteFunc(anims, func(a scenemodel.GLBAnimation) bool { return slices.Contains(drep.DroppedClips, a.Name) })
				report.Animations -= len(drep.DroppedClips)
			}
			analysed = outBytes
			if outBytes, err = climesh.ApplyTextureOptions(outBytes, texOpts, &doc.Textures); err != nil {
				return fmt.Errorf("export: %w", err)
			}
			if quantize {
				var qrep scenecore2.QuantizeReport
				if outBytes, qrep, err = scenecore8.QuantizeGLB(outBytes); err != nil {
					return fmt.Errorf("export -quantize: %w", err)
				}
				doc.Quantize = &qrep
			}
			if quantAnim {
				var qrep scenecore2.AnimQuantizeReport
				if outBytes, qrep, err = scenecore8.QuantizeAnimationGLB(outBytes); err != nil {
					return fmt.Errorf("export -quantize-anim: %w", err)
				}
				doc.QuantizeAnim = &qrep
			}
			if meshoptEXT || meshoptKHR {
				var mrep scenecore2.MeshoptReport
				if outBytes, mrep, err = scenecore6.MeshoptCompressGLB(outBytes, meshoptKHR); err != nil {
					return fmt.Errorf("export: %w", err)
				}
				doc.Meshopt = &mrep
				doc.Diagnostics = append(doc.Diagnostics, climesh.MeshoptUnused(out, mrep)...)
			}
			for _, a := range anims {
				doc.AnimationNames = append(doc.AnimationNames, a.Name)
			}
			written = anims
			doc.Animations = report.Animations
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.GlbSkipDiagnostics(scenePath, report.Skipped, func(id string) bool { return scenecore5.WithinObjects(sc.Built, id, onlyIDs) })...)
			diag.Sort(doc.Diagnostics)
		default:
			opts := axes.InternalSet(sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: clicore.SceneBase(scenePath), Cameras: exportCams, PLYASCII: plyASCII})
			if clibakemaps.IsUSD(format) {
				opts.USDMaterial, opts.MtlxShader = usdMat, mtlxShader
				opts.USDLayers = layers
				if comp != nil {
					opts.USDLODs = true
					if opts.USDVariants, err = comp.Variants(); err != nil {
						return fmt.Errorf("export -usd-variants: %w", err)
					}
					doc.Diagnostics = append(doc.Diagnostics, comp.Diagnostics...)
				}
			}
			if clibakemaps.IsUSD(format) && !posed {
				anims, err := sampleClips()
				if err != nil {
					return err
				}
				if deformOnly {
					if built, anims, err = stripped(anims); err != nil {
						return err
					}
					materials = nil
				}
				pick := 0
				if set["clip"] {
					names := make([]string, len(anims))
					for i, a := range anims {
						names[i] = a.Name
					}
					if pick = animclipsel.Find(names, clipName); pick < 0 {
						if len(names) == 0 {
							return clicore.Usagef("-clip %q names no clip: the scene has none and no -anim is given", clipName)
						}
						return clicore.Usagef("-clip %q names no clip; the clips are %s", clipName, strings.Join(names, ", "))
					}
				} else if len(anims) > 1 {
					names := make([]string, len(anims))
					for i, a := range anims {
						names[i] = a.Name
					}
					return clicore.Usagef("the scene has %d clips (%s) and a .%s writes one; name it with -clip, or write .glb to keep every clip", len(anims), strings.Join(names, ", "), format)
				}
				if len(anims) > 0 {
					opts.Animation, opts.FPS = &anims[pick], fps
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.EventsDropped(anims[pick:pick+1], format, scenePath, clibakemaps.EventsFix)...)
					doc.AnimationNames = []string{anims[pick].Name}
					doc.Animations = 1
					var left []string
					for i, a := range anims {
						if i != pick {
							left = append(left, a.Name)
						}
					}
					if len(left) > 0 {
						doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
							Severity: diag.Info,
							Code:     diag.CodeExportAnimDropped,
							Stage:    diag.StageExport,
							File:     scenePath,
							Message:  fmt.Sprintf("the .%s output writes the clip %q and leaves out %s", format, anims[pick].Name, strings.Join(left, ", ")),
							Fix:      "pick another clip with -clip, or write .glb to keep every clip",
						})
					}
					doc.FPS = fps
				}
			} else {
				if err := poseAt(); err != nil {
					return err
				}
				if deformOnly {
					if built, _, err = stripped(nil); err != nil {
						return err
					}
					materials = nil
				}
			}
			opts.MaterialNames = materials
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.MeshDropDiagnostics(built, format, usdMat, scenePath)...)
			doc.Diagnostics = append(doc.Diagnostics, clibakemaps.ModelDrops(sc, format, scenePath, onlyIDs, usdVars)...)
			var eds []diag.Diagnostic
			outBytes, doc.Triangles, sidecars, eds, err = clibakemaps.EncodeStillMeshFile(built, format, scenePath, out, opts)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		engineClips := animimport.EngineClipsFromAnimations(written)
		if err := animimport.AttachRootMotionCurves(engineClips, eventCurves); err != nil {
			return clicore.Usagef("-events-curves: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, outBytes, 0o644); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}
		if eventsFor != "" {
			rate := sceneexportfbx.FBXFrameRate(written)
			if rate == 0 {
				rate = float64(fps)
			}
			if strings.EqualFold(filepath.Ext(scenePath), ".glb") {
				glb, err := os.ReadFile(scenePath)
				if err != nil {
					return err
				}
				if err := animimport.MarkLoops(glb, engineClips); err != nil {
					return fmt.Errorf("export: %w", err)
				}
			}
			files, err := clicore.WriteEngineEvents(eventsFor, engineClips, animimport.EngineEventsOptions{Model: filepath.Base(out), FPS: rate}, clicore.EngineEventsPath(out, eventsFor))
			if err != nil {
				return err
			}
			doc.Sidecars = append(doc.Sidecars, files...)
		}
		if seq != nil {
			files, rep, err := clibakemaps.WriteExportSequence(seqFor, *seq, written, out)
			if err != nil {
				return fmt.Errorf("export -sequence: %w", err)
			}
			doc.Sidecars = append(doc.Sidecars, files...)
			doc.Sequence = rep
		}
		if len(importEngines) > 0 {
			rate := sceneexportfbx.FBXFrameRate(written)
			if rate == 0 {
				rate = float64(fps)
			}
			files, rep, err := clibakemaps.WriteImportSettings(importEngines, analysed, out, rate, "")
			if err != nil {
				return fmt.Errorf("export -import-sidecar: %w", err)
			}
			doc.Sidecars = append(doc.Sidecars, files...)
			doc.Import = rep
		}
		doc.File = out
		doc.Bytes = len(outBytes)
		if !asJSON {
			if len(doc.AnimationNames) > 0 {
				fmt.Fprintf(a.Stdout, "%s (%d bytes, %d clips: %s)\n", out, len(outBytes), doc.Animations, strings.Join(doc.AnimationNames, ", "))
			} else {
				fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", out, len(outBytes))
			}
			doc.Textures.Summary(a.Stdout)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
