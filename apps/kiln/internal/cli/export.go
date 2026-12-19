package cli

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

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepagoda"
)

// exportCommand exports a built 3D scene (and optional timeline cutscenes or posed frame) to .glb, .obj, .stl, .3mf, .step, .fbx, .usda, .usdz or an Alembic .abc geometry cache.
var exportCommand = &command{
	name:    "export",
	args:    "<scene.yaml>",
	summary: "Export a 3D scene (and one or more timeline cutscenes as named glTF clips, or a posed frame) to .glb, .obj, .stl, .3mf, .step, .fbx, .usda or .usdz, or one clip to an Alembic .abc geometry cache, or its convex meshes as the brushes of a Valve 220 .map TrenchBroom opens, or as a Unity, Unreal, Godot or NSGo Game level of its prototypes",
	define:  defineExport,
}

type exportResult struct {
	result
	Scene          string         `json:"scene"`
	Anim           string         `json:"anim,omitempty"`
	Anims          []string       `json:"anims,omitempty"`
	Format         string         `json:"format"`
	File           string         `json:"file,omitempty"`
	Sidecars       []string       `json:"sidecars,omitempty"`
	Only           []string       `json:"only,omitempty"`
	Bytes          int            `json:"bytes,omitempty"`
	Triangles      int            `json:"triangles,omitempty"`
	Animations     int            `json:"animations,omitempty"`
	AnimationNames []string       `json:"animationNames,omitempty"`
	FPS            int            `json:"fps,omitempty"`
	Textures       *textureReport `json:"textures,omitempty"`
	// DeformOnly reports the bones -deform-only stripped.
	DeformOnly *animconstraints.DeformOnlyReport `json:"deformOnly,omitempty"`
	// Quantize reports the accessors -quantize rewrote.
	Quantize *scenecore2.QuantizeReport `json:"quantize,omitempty"`
	// QuantizeAnim reports the animation outputs -quantize-anim rewrote.
	QuantizeAnim *scenecore2.AnimQuantizeReport `json:"quantizeAnim,omitempty"`
	// Meshopt reports the buffer views -meshopt or -meshopt-khr compressed.
	Meshopt *scenecore2.MeshoptReport `json:"meshopt,omitempty"`
	// Cameras names the cutscene cameras -cameras wrote.
	Cameras []string `json:"cameras,omitempty"`
	// Sequence is what -sequence wrote.
	Sequence *exportSequenceReport `json:"sequence,omitempty"`
	// Import is what -import-sidecar found and wrote.
	Import *importSettingsReport `json:"import,omitempty"`
	// Alembic is what an .abc output sampled.
	Alembic *authorbuild.AlembicExportReport `json:"alembic,omitempty"`
	// Map is what a .map output wrote.
	Map *scenepagoda.MapExportReport `json:"map,omitempty"`
}

type exportAnimSpec struct {
	name string
	file string
}

// animListFlag collects repeatable (and/or comma-separated) -anim [name=]file.cutscene.yaml values.
type animListFlag struct {
	items []exportAnimSpec
}

func (a *animListFlag) String() string {
	var parts []string
	for _, it := range a.items {
		if it.name != "" {
			parts = append(parts, it.name+"="+it.file)
		} else {
			parts = append(parts, it.file)
		}
	}
	return strings.Join(parts, ",")
}

func (a *animListFlag) Set(val string) error {
	for _, raw := range strings.Split(val, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		var spec exportAnimSpec
		if eq := strings.IndexByte(tok, '='); eq >= 0 {
			spec.name = strings.TrimSpace(tok[:eq])
			spec.file = strings.TrimSpace(tok[eq+1:])
			if spec.name == "" || spec.file == "" {
				return fmt.Errorf("invalid -anim %q: want [name=]file.cutscene.yaml", tok)
			}
		} else {
			spec.file = tok
		}
		a.items = append(a.items, spec)
	}
	if len(a.items) == 0 {
		return fmt.Errorf("-anim %q names no cutscene file", val)
	}
	return nil
}

func cutsceneClipBase(path string) string {
	b := filepath.Base(path)
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(b, ext); ok {
			b = s
			break
		}
	}
	if s := strings.TrimSuffix(b, ".cutscene"); s != "" {
		b = s
	}
	return b
}

func defineExport(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		animList   animListFlag
		onlyStr    string
		fps        int
		tSec       float64
		frameNum   int
		axes       meshAxisFlags
		asJSON     bool
		clipMode   string
		clipName   string
		textures   textureFlags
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
		focusOn    string
		seqFor     string
		usdMat     string
		mtlxShader string
		usdVars    bool
		usdLayers  string
		level      levelFlags
		mapScale   float64
		decompose  bool
	)
	fs.StringVar(&out, "o", "", "output `file` ending in "+exportFormatExts+" (default out/<scene name>.glb); an .abc is an Alembic geometry cache of one clip, the -anim cutscene or else the -clip model clip, sampled at -fps into an Xform and a PolyMesh for each mesh part, Y up in metres; a .map is a Valve 220 map of the scene's convex meshes as brushes, textured with their materials' names and UVs, and the objects whose properties carry a classname, as kiln import writes a .map's entities, as entities")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.Var(&animList, "anim", "timeline cutscene `spec` ([name=]file.cutscene.yaml); repeatable or comma-separated to embed multiple named animation clips into one .glb or .fbx (one animation stack each; a .usda or .usdz writes the one -clip names), or single clip posed via -t/-frame")
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to export (selection only)")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("cutscene sampling rate `N` in frames per second (%d-%d; needs -anim, except for an .abc, which samples a model clip at it too)", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS))
	fs.Float64Var(&tSec, "t", 0, "pose time in `seconds` before exporting static geometry (needs single -anim; excludes -frame)")
	fs.IntVar(&frameNum, "frame", 0, "1-based pose `frame` before exporting static geometry (needs single -anim; excludes -t)")
	axes.define(fs)
	textures.define(fs)
	fs.StringVar(&clipMode, "model-clips", "keep", "`mode` for the glTF animations the scene's models carry: keep writes them into a .glb or .fbx, or one into a .usda or .usdz, drop leaves them out")
	fs.StringVar(&clipName, "clip", "", "`name` of the clip, from -anim or the models, that a .usda or .usdz writes as time samples, or of the model clip an .abc samples (default the first)")
	fs.BoolVar(&deformOnly, "deform-only", false, "strip the bones no vertex is weighted to (control, IK target, pole and helper bones) from a .glb, .fbx, .usda or .usdz, reparenting what they held and baking every clip so the rest keep their world motion")
	fs.StringVar(&keepBones, "keep-bones", "", "comma-separated bone `names` -deform-only keeps although nothing is weighted to them, such as sockets")
	fs.BoolVar(&quantize, "quantize", false, "store a .glb's vertex data as KHR_mesh_quantization integers: positions int16, dequantized by the transform of the static, childless nodes drawing them (skinned, morphing and animated meshes keep float positions), normals and tangents int8, texture coordinates and colours uint16, and morph target deltas within [-1, 1] int16 positions and int8 normals and tangents")
	fs.BoolVar(&quantAnim, "quantize-anim", false, "store a .glb's animation rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float")
	fs.BoolVar(&meshoptEXT, "meshopt", false, "compress a .glb's geometry, skin and animation buffers with EXT_meshopt_compression after every other pass, which the file then lists as required: float data exactly, -quantize normals and tangents with its octahedral filter and -quantize-anim rotations with its quaternion filter")
	fs.BoolVar(&meshoptKHR, "meshopt-khr", false, "as -meshopt with KHR_meshopt_compression, its ratified successor, whose newer attribute codec compresses more and whose color filter takes -quantize colours, but which fewer readers support")
	fs.StringVar(&eventsFor, "events-sidecar", "", "also write the clips' events beside a .glb or .fbx for an engine's importer, as clip events -export does: `unity` (<stem>.events.unity.yaml), unreal (<stem>.events.unreal.json and .py) or godot (<stem>.events.tres)")
	fs.StringVar(&eventsRM, "events-curves", "", "-events-sidecar: comma-separated rootmotion -curve `files` whose velocity, speed and yaw-rate curves go with their clips as float curves")
	fs.StringVar(&importFor, "import-sidecar", "", "also write the .glb or .fbx's import settings, each clip's loop and root motion and a humanoid's avatar, as clip import-settings does, for "+importEnginesUsage+"; nsgo needs a .glb")
	fs.BoolVar(&cameras, "cameras", false, "write each camera track of the -anim cutscenes into a .fbx, .usda or .usdz as a camera with its animated transform and lens (focal length, film gate, clipping, focus distance, and f-stop in USD), for Unreal Sequencer or Unity Timeline; focus and f-stop come from the cutscene's lens sidecar (<stem>.lens.yaml, written by camtrack) or the point the camera looks at")
	fs.StringVar(&focusOn, "focus-target", "", "-cameras or -sequence: object `id` every camera keeps in focus, over the lens sidecar's focus target and the cutscene's look-at point")
	fs.StringVar(&seqFor, "sequence", "", "also write the -anim cutscene beside a .glb or .fbx as an engine cinematic of its cameras (transform, lens and focus keyed at -fps), camera cuts, the objects its tracks drive and its signal markers: `godot` (<stem>.sequence.tscn, a scene with an AnimationPlayer), unity (<stem>.sequence.anim, an AnimationClip, with .unity.json and an editor script building it) or unreal (<stem>.sequence.unreal.json and the .py that builds a Level Sequence)")
	fs.StringVar(&usdMat, "usd-material", sceneexportmtlx.USDMaterialPreview, "`mode` of a .usda or .usdz's materials: preview binds UsdPreviewSurface, materialx a MaterialX network in the mtlx render context, both binds the two, the preview surface staying the fallback of renderers without MaterialX")
	fs.StringVar(&mtlxShader, "mtlx-shader", sceneexportmtlx.MtlxOpenPBR, "MaterialX surface `shader` of -usd-material materialx or both: "+strings.Join(sceneexportmtlx.MtlxShaders, " or "))
	fs.BoolVar(&usdVars, "usd-variants", false, "write the KHR_materials_variants of the scene's .glb and .gltf models into a .usda or .usdz as the materialVariant variant set, each variant binding the materials it switches, and the LOD chains of rigid meshes, <node>_LOD<n> nodes or MSFT_lod alternates, as the lod variant set")
	fs.StringVar(&usdLayers, "usd-layers", "", "comma-separated `parts` of a .usda or .usdz written to sublayers of their own beside it, which its root layer lists: geometry and materials, and with -level usd also placements; each prototype's layer splits the same way")
	level.usdLayers = &usdLayers
	level.define(fs)
	defineMapScale(fs, &mapScale)
	fs.BoolVar(&decompose, "decompose", false, "with a .map output, split a mesh that is not one closed convex solid into convex brushes by voxel-guided convex decomposition (kiln collision -mode decompose), which approximates its shape; without it such a mesh is an error")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["level"] {
			if len(args) != 1 {
				return usagef("export takes one scene file, got %d arguments", len(args))
			}
			return runExportLevel(a, level, set, args[0], asJSON)
		}
		if set["out-dir"] || set["instance-threshold"] {
			return usagef("-out-dir and -instance-threshold need -level")
		}
		if clipMode != "keep" && clipMode != "drop" {
			return usagef("-model-clips must be keep or drop, got %q", clipMode)
		}
		if len(args) != 1 {
			return usagef("export takes one scene file, got %d arguments", len(args))
		}
		if isMap(out) {
			onlyIDs, err := parseListFlag("-only", onlyStr)
			if err != nil {
				return err
			}
			return runExportMap(a, exportMapOptions{set: set, scenePath: args[0], out: out, only: onlyIDs, scale: mapScale, decompose: decompose, asJSON: asJSON})
		}
		if set["map-scale"] || set["decompose"] {
			return usagef("-map-scale and -decompose apply only to a .map output")
		}
		if strings.EqualFold(filepath.Ext(out), ".abc") {
			onlyIDs, err := parseListFlag("-only", onlyStr)
			if err != nil {
				return err
			}
			return runExportAlembic(a, exportAlembicOptions{set: set, scenePath: args[0], out: out, anims: animList.items, only: onlyIDs, fps: fps, clip: clipName, clipMode: clipMode, asJSON: asJSON})
		}
		hasAnim := len(animList.items) > 0
		if set["fps"] && !hasAnim {
			return usagef("-fps needs -anim, the cutscene it samples")
		}
		if set["t"] && !hasAnim {
			return usagef("-t needs -anim")
		}
		if set["frame"] && !hasAnim {
			return usagef("-frame needs -anim")
		}
		if set["t"] && set["frame"] {
			return usagef("-t and -frame cannot be used together")
		}
		if len(animList.items) > 1 && (set["t"] || set["frame"]) {
			return usagef("multiple -anim clips cannot be combined with static pose flags -t or -frame")
		}
		if cameras && !hasAnim {
			return usagef("-cameras needs -anim, the cutscene whose cameras it writes")
		}
		if cameras && (set["t"] || set["frame"]) {
			return usagef("-cameras writes animated cameras and cannot be combined with static pose flags -t or -frame")
		}
		if set["focus-target"] && !cameras && seqFor == "" {
			return usagef("-focus-target needs -cameras or -sequence")
		}
		if seqFor != "" {
			if err := checkEngine("sequence", seqFor); err != nil {
				return err
			}
			if len(animList.items) != 1 {
				return usagef("-sequence needs one -anim, the cutscene it writes, got %d", len(animList.items))
			}
			if set["t"] || set["frame"] {
				return usagef("-sequence writes the animated cutscene and cannot be combined with static pose flags -t or -frame")
			}
		}
		if fps < cutscene.MinGLTFExportFPS || fps > cutscene.MaxGLTFExportFPS {
			return usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, fps)
		}
		if set["t"] && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
			return usagef("-t must be non-negative, got %v", tSec)
		}
		if set["frame"] && frameNum < 1 {
			return usagef("-frame must be at least 1, got %d", frameNum)
		}
		onlyIDs, err := parseListFlag("-only", onlyStr)
		if err != nil {
			return err
		}
		keepNames, err := parseListFlag("-keep-bones", keepBones)
		if err != nil {
			return err
		}
		if set["keep-bones"] && !deformOnly {
			return usagef("-keep-bones needs -deform-only")
		}

		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, exportFormatExts)
		}
		if err := axes.check(format); err != nil {
			return err
		}
		if deformOnly && !sceneexportmesh.FormatKeepsSkins(format) {
			return usagef("-deform-only needs a .glb, .fbx, .usda or .usdz output, which keep skins, not .%s", format)
		}
		if quantize && format != "glb" {
			return usagef("-quantize needs .glb output, not .%s", format)
		}
		if quantAnim && format != "glb" {
			return usagef("-quantize-anim needs .glb output, not .%s", format)
		}
		if meshoptEXT && meshoptKHR {
			return usagef("-meshopt and -meshopt-khr cannot be used together")
		}
		if (meshoptEXT || meshoptKHR) && format != "glb" {
			return usagef("-meshopt and -meshopt-khr need .glb output, not .%s", format)
		}
		if !sceneexportmesh.FormatKeepsSkins(format) && len(animList.items) > 1 {
			return usagef("multiple -anim clips are supported only for .glb, .fbx, .usda and .usdz export, not .%s", format)
		}
		if cameras && format != "fbx" && !isUSD(format) {
			return usagef("-cameras needs a .fbx, .usda or .usdz output, not .%s", format)
		}
		if set["clip"] && !isUSD(format) {
			return usagef("-clip applies only to .usda, .usdz and .abc outputs, got a .%s output", format)
		}
		if (set["usd-material"] || set["mtlx-shader"]) && !isUSD(format) {
			return usagef("-usd-material and -mtlx-shader apply only to .usda and .usdz outputs, got a .%s output", format)
		}
		if (usdVars || set["usd-layers"]) && !isUSD(format) {
			return usagef("-usd-variants and -usd-layers apply only to .usda and .usdz outputs, got a .%s output", format)
		}
		if usdVars && deformOnly {
			return usagef("-usd-variants cannot be combined with -deform-only, whose read-back model no longer pairs with the variants' scenes")
		}
		layers, err := parseListFlag("-usd-layers", usdLayers)
		if err != nil {
			return err
		}
		for _, p := range layers {
			if !slices.Contains(sceneexportusd.USDLayerParts, p) {
				return usagef("-usd-layers %q: want %s, or placements with -level usd", p, strings.Join(sceneexportusd.USDLayerParts, ", "))
			}
		}
		if !slices.Contains(sceneexportmtlx.USDMaterialModes, usdMat) {
			return usagef("-usd-material must be %s, got %q", strings.Join(sceneexportmtlx.USDMaterialModes, ", "), usdMat)
		}
		if !slices.Contains(sceneexportmtlx.MtlxShaders, mtlxShader) {
			return usagef("-mtlx-shader must be %s, got %q", strings.Join(sceneexportmtlx.MtlxShaders, " or "), mtlxShader)
		}
		if set["mtlx-shader"] && usdMat == sceneexportmtlx.USDMaterialPreview {
			return usagef("-mtlx-shader needs -usd-material materialx or both")
		}
		if set["clip"] && (set["t"] || set["frame"]) {
			return usagef("-clip cannot be combined with static pose flags -t or -frame")
		}
		if seqFor != "" && format != "glb" && format != "fbx" {
			return usagef("-sequence needs a .glb or .fbx output, which the sequence plays the object animation from, not .%s", format)
		}
		if eventsFor != "" {
			if err := checkEngine("events-sidecar", eventsFor); err != nil {
				return err
			}
			if format != "glb" && format != "fbx" {
				return usagef("-events-sidecar needs a .glb or .fbx output, not .%s", format)
			}
		} else if eventsRM != "" {
			return usagef("-events-curves needs -events-sidecar")
		}
		var importEngines []string
		if importFor != "" {
			if importEngines, err = parseImportEngines("import-sidecar", importFor); err != nil {
				return err
			}
			if format != "glb" && format != "fbx" {
				return usagef("-import-sidecar needs a .glb or .fbx output, not .%s", format)
			}
			if format == "fbx" && slices.Contains(importEngines, animimport.EngineNSGo) {
				return usagef("-import-sidecar nsgo needs a .glb output, which NSGo Game imports")
			}
		}
		eventCurves, err := loadRootMotionCurves("events-curves", eventsRM)
		if err != nil {
			return err
		}
		texOpts, err := textures.options(format)
		if err != nil {
			return err
		}

		var comp *usdCompositionInput
		if usdVars {
			comp = &usdCompositionInput{}
		}
		sc, ds, err := loadExportScene(scenePath, comp)
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			return err
		}
		if err != nil && !diag.HasErrors(ds) {
			return err
		}
		doc := exportResult{
			result: result{Version: jsonVersion, Command: "export", Diagnostics: ds},
			Scene:  scenePath,
			Format: format,
			Only:   onlyIDs,
		}
		if len(animList.items) == 1 {
			doc.Anim = animList.items[0].file
		} else if len(animList.items) > 1 {
			for _, it := range animList.items {
				doc.Anims = append(doc.Anims, it.file)
			}
		}
		if diag.HasErrors(ds) || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, onlyIDs, nil)
		if err != nil {
			return usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
		}
		defer restoreVis()
		defer scenecore5.IsolateCameras(sc.Built, onlyIDs)()

		type loadedClip struct {
			name string
			file string
			clip *animimport.Clip
		}
		var clips []loadedClip
		usedNames := map[string]bool{}
		for _, spec := range animList.items {
			clip, ads, lerr := animimport.Load(spec.file, sc, animimport.Options{FPS: fps})
			if lerr != nil {
				return lerr
			}
			doc.Diagnostics = append(doc.Diagnostics, ads...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(ads) || clip == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			clipName := spec.name
			if clipName == "" {
				clipName = cutsceneClipBase(spec.file)
			}
			if usedNames[clipName] {
				return usagef("duplicate -anim clip name %q; prefix with name=file.cutscene.yaml to disambiguate", clipName)
			}
			usedNames[clipName] = true
			clips = append(clips, loadedClip{name: clipName, file: spec.file, clip: clip})
		}
		// exportCams are the cutscene cameras -cameras writes, each keyed in its clip.
		var exportCams []scenecore.ExportCamera
		if cameras {
			for _, lc := range clips {
				lens, err := animimport.ReadLens(lc.file)
				if err != nil {
					return usagef("-cameras: %v", err)
				}
				cams, dropped, err := lc.clip.SampleCameras(fps, animimport.CameraOptions{Clip: lc.name, FocusTarget: focusOn, Lens: lens})
				if err != nil {
					return usagef("-cameras: %v", err)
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
			s, ds, err := exportSequence(clips[0].clip, clips[0].file, clips[0].name, fps, focusOn, format)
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
					return usagef("-frame %d is past the last frame (%d) of %s at -fps %d", frameNum, lc.clip.Frames, lc.file, fps)
				}
				t = lc.clip.Time(frameNum)
			case set["t"]:
				if tSec > lc.clip.Length().Seconds() {
					return usagef("-t %v is past the end of %s (%v)", tSec, lc.file, lc.clip.Length())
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
						d := animDropped(lc.file, sk.Target, gltfAnim.Name, sk.Detail)
						if sk.Target == cutscene.CutsceneCameraNodeName && format != "glb" {
							d.Fix = camerasFix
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
					doc.Diagnostics = append(doc.Diagnostics, animDropped(scenePath, dr.Object, dr.Clip, dr.What))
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
					doc.Diagnostics = append(doc.Diagnostics, pointerDropped(sc, scenePath, onlyIDs)...)
				}
			}
			return anims, nil
		}

		// stripped applies -deform-only to an .fbx or USD output by way of the .glb it strips: the export of the scene with anims, read back as a model with the clips that are left.
		stripped := func(anims []scenemodel.GLBAnimation) (*scenemodel.Built, []scenemodel.GLBAnimation, error) {
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
			if err != nil {
				return nil, nil, fmt.Errorf("export: %w", err)
			}
			glb, drep, err := animconstraints.DeformOnlyGLB(glb, animconstraints.DeformOnlyOptions{Keep: keepNames})
			if err != nil {
				if errors.Is(err, animconstraints.ErrNotAJoint) {
					return nil, nil, usagef("-keep-bones: %v", err)
				}
				return nil, nil, fmt.Errorf("export -deform-only: %w", err)
			}
			doc.DeformOnly = &drep
			rsc, err := loadGLBBytes(glb, sceneBase(scenePath))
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
		// built is the scene the .fbx and USD encoders write, and materials names its materials: -deform-only's read-back .glb keeps the names only in the file.
		built, materials := sc.Built, sceneobject.MaterialNames(sc)
		// written are the clips the .glb or .fbx holds, whose events -events-sidecar writes.
		var written []scenemodel.GLBAnimation
		// analysed is the .glb -import-sidecar reads the clips' loops and root motion from: the output before its storage passes, or for a .fbx the same scene and clips as a .glb.
		var analysed []byte

		switch format {
		case "glb", "fbx":
			if posed {
				if err := poseAt(); err != nil {
					return err
				}
			}
			anims, err := sampleClips()
			if err != nil {
				return err
			}
			if format == "fbx" {
				if deformOnly {
					if built, anims, err = stripped(anims); err != nil {
						return err
					}
					materials = nil
				}
				doc.Diagnostics = append(doc.Diagnostics, meshDropDiagnostics(built, format, scenePath)...)
				for _, a := range anims {
					for _, ch := range a.Channels {
						if ch.Node == nil && !(camerasWritten && ch.NodeName == cutscene.CutsceneCameraNodeName) {
							d := animDropped(scenePath, ch.NodeName, a.Name, fmt.Sprintf("the %s track of %s, which the .fbx has no node for", ch.Path, ch.NodeName))
							if ch.NodeName == cutscene.CutsceneCameraNodeName {
								d.Fix = camerasFix
							}
							doc.Diagnostics = append(doc.Diagnostics, d)
						}
					}
					doc.AnimationNames = append(doc.AnimationNames, a.Name)
				}
				doc.Animations = len(anims)
				written = anims
				opts := axes.set(sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: sceneBase(scenePath), MaterialNames: materials, MapPrefix: strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)), Cameras: exportCams})
				if outBytes, sidecars, doc.Triangles, err = sceneexportcamera.EncodeFBX(built, anims, opts); err != nil {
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
			outBytes, report, err = sceneexportglb.ExportGLB(sc.Built, anims)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
			if deformOnly {
				var drep animconstraints.DeformOnlyReport
				if outBytes, drep, err = animconstraints.DeformOnlyGLB(outBytes, animconstraints.DeformOnlyOptions{Keep: keepNames}); err != nil {
					if errors.Is(err, animconstraints.ErrNotAJoint) {
						return usagef("-keep-bones: %v", err)
					}
					return fmt.Errorf("export -deform-only: %w", err)
				}
				doc.DeformOnly = &drep
				anims = slices.DeleteFunc(anims, func(a scenemodel.GLBAnimation) bool { return slices.Contains(drep.DroppedClips, a.Name) })
				report.Animations -= len(drep.DroppedClips)
			}
			analysed = outBytes
			if outBytes, err = applyTextureOptions(outBytes, texOpts, &doc.Textures); err != nil {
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
			}
			for _, a := range anims {
				doc.AnimationNames = append(doc.AnimationNames, a.Name)
			}
			written = anims
			doc.Animations = report.Animations
			doc.Diagnostics = append(doc.Diagnostics, glbSkipDiagnostics(scenePath, report.Skipped, func(id string) bool { return scenecore5.WithinObjects(sc.Built, id, onlyIDs) })...)
			diag.Sort(doc.Diagnostics)
		default:
			opts := axes.set(sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: sceneBase(scenePath), Cameras: exportCams})
			if isUSD(format) {
				opts.USDMaterial, opts.MtlxShader = usdMat, mtlxShader
				opts.USDLayers = layers
				if comp != nil {
					opts.USDLODs = true
					if opts.USDVariants, err = comp.variants(); err != nil {
						return fmt.Errorf("export -usd-variants: %w", err)
					}
					doc.Diagnostics = append(doc.Diagnostics, comp.diagnostics...)
				}
			}
			if isUSD(format) && !posed {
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
					pick = slices.IndexFunc(anims, func(a scenemodel.GLBAnimation) bool { return a.Name == clipName })
					if pick < 0 {
						names := make([]string, len(anims))
						for i, a := range anims {
							names[i] = a.Name
						}
						if len(names) == 0 {
							return usagef("-clip %q names no clip: the scene has none and no -anim is given", clipName)
						}
						return usagef("-clip %q names no clip; the clips are %s", clipName, strings.Join(names, ", "))
					}
				}
				if len(anims) > 0 {
					opts.Animation, opts.FPS = &anims[pick], fps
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
			doc.Diagnostics = append(doc.Diagnostics, meshDropDiagnostics(built, format, scenePath)...)
			var eds []diag.Diagnostic
			outBytes, doc.Triangles, sidecars, eds, err = encodeMeshFile(built, format, scenePath, out, opts)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}
		engineClips := animimport.EngineClipsFromAnimations(written)
		if err := animimport.AttachRootMotionCurves(engineClips, eventCurves); err != nil {
			return usagef("-events-curves: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, outBytes, 0o644); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}
		if eventsFor != "" {
			rate := sceneexportfbx.FBXFrameRate(written)
			if rate == 0 {
				rate = float64(fps)
			}
			files, err := writeEngineEvents(eventsFor, engineClips, animimport.EngineEventsOptions{Model: filepath.Base(out), FPS: rate}, engineEventsPath(out, eventsFor))
			if err != nil {
				return err
			}
			doc.Sidecars = append(doc.Sidecars, files...)
		}
		if seq != nil {
			files, rep, err := writeExportSequence(seqFor, *seq, written, out)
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
			files, rep, err := writeImportSettings(importEngines, analysed, out, rate)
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
				fmt.Fprintf(a.stdout, "%s (%d bytes, %d clips: %s)\n", out, len(outBytes), doc.Animations, strings.Join(doc.AnimationNames, ", "))
			} else {
				fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(outBytes))
			}
			doc.Textures.summary(a.stdout)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// exportFormatExts lists the extensions export writes, the mesh formats, .abc and .map.
const exportFormatExts = ".glb, .obj, .stl, .3mf, .step, .fbx, .usda, .usdz, .abc or .map"

// meshDropDiagnostics is an export-attribute-dropped warning for each thing scene.MeshFormatDrops says a format output of b leaves out.
func meshDropDiagnostics(b *scenemodel.Built, format, file string) []diag.Diagnostic {
	fix := meshDropFix(format)
	var ds []diag.Diagnostic
	for _, dr := range sceneexportmesh.MeshFormatDrops(b, format) {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Object:   dr.Object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", dr.Object, format, dr.What),
			Fix:      fix,
		})
	}
	return ds
}

// camerasFix is the fix for the cutscene camera an .fbx or USD export drops without -cameras.
const camerasFix = "pass -cameras to write the cutscene's cameras as animated camera nodes with their lens"

// animDropped is the export-anim-dropped warning for what of clip a .glb leaves out.
func animDropped(file, object, clip, what string) diag.Diagnostic {
	msg := fmt.Sprintf("the .glb clip %q drops %s", clip, what)
	if object != "" {
		msg = object + ": " + msg
	}
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeExportAnimDropped,
		Stage:    diag.StageExport,
		File:     file,
		Object:   object,
		Message:  msg,
		Fix:      "a glTF clip keys node translation, rotation and scale only: key the effect as a transform, bake it into the meshes, or render the cutscene with kiln frames to see it",
	}
}

// pointerDropped is the export-anim-dropped warning for each model clip whose KHR_animation_pointer channels the .glb leaves out. NSGo Game's exporter writes the pointers it is given as they are, against the exported file's indices, with LINEAR interpolation only and never for lights (https://github.com/nsgo-dev/nsgo-game/issues/4033), while the export renumbers and renames the materials, nodes and lights the model's channels point at, so Kiln does not pass them on.
func pointerDropped(sc *sceneclothedit1.Scene, file string, onlyIDs []string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, id := range sc.PointerObjects() {
		if !scenecore5.WithinObjects(sc.Built, id, onlyIDs) {
			continue
		}
		counts := map[string]int{}
		var clips []string
		for _, ch := range sc.PointerChannels(id) {
			if counts[ch.Clip] == 0 {
				clips = append(clips, ch.Clip)
			}
			counts[ch.Clip]++
		}
		for _, clip := range clips {
			n := counts[clip]
			what := fmt.Sprintf("%d KHR_animation_pointer channel", n)
			if n != 1 {
				what += "s"
			}
			d := animDropped(file, id, clip, what+" of material, light or camera properties, which the .glb export does not carry over (nsgo-game#4033)")
			d.Fix = "key them again on the exported .glb with kiln matanim"
			ds = append(ds, d)
		}
	}
	return ds
}

// glbSkipDiagnostics turns what scenemodel.ExportGLB reports it skipped into export-attribute-dropped diagnostics: a warning for each object's mesh or material data, and one info per kind of scene object a .glb has no place for, such as lights, among the objects selected reports in.
func glbSkipDiagnostics(file string, skipped []scenemodel.ExportSkipped, selected func(id string) bool) []diag.Diagnostic {
	var ds []diag.Diagnostic
	objects := map[string][]string{}
	var kinds []string
	for _, sk := range skipped {
		what := strings.ReplaceAll(sk.Kind, "_", " ")
		if meshSceneObjectKinds[sk.Kind] {
			if !selected(sk.Target) {
				continue
			}
			if _, ok := objects[what]; !ok {
				kinds = append(kinds, what)
			}
			objects[what] = append(objects[what], sk.Target)
			continue
		}
		if sk.Detail != "" {
			what += " (" + sk.Detail + ")"
		}
		msg := "the .glb output drops " + what
		if sk.Target != "" {
			msg = sk.Target + ": " + msg
		}
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: file, Object: sk.Target, Message: msg, Fix: meshSkipFix[sk.Kind]})
	}
	for _, kind := range kinds {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Message:  fmt.Sprintf("the .glb output has no %s: %s", kind, strings.Join(objects[kind], ", ")),
			Fix:      "recreate them in the engine that loads the .glb",
		})
	}
	return ds
}
