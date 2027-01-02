package cliassemble3

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshCommand = &cliassemble2.Command{
	Name:    "mesh",
	OutExts: []string{".glb", ".obj", ".stl", ".ply", ".3mf", ".step", ".fbx", ".dae", ".usda", ".usdc", ".usdz", ""},
	Args:    "<scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Run several geometry modifiers in one pass (repair, weld, Loop subdivision, mirror, Taubin smoothing, taper, twist, bend, lattice, cast, wave, shear, stretch, displace, shrinkwrap, solidify, array, QEM decimation, LOD chains, auto-UV unwrap, edge-split, weighted-normal, center, ground, normalize-size) and export to .glb, which keeps skins, vertex colours and PBR maps, or .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD, which warn about what they drop",
	Define:  defineMesh,
}

func defineMesh(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out                string
		onlyStr            string
		repair             bool
		subdivide          int
		decimate           float64
		targetTris         int
		lodsStr            string
		lodShapes          int
		maxError           float64
		mirrorAxis         string
		smoothIters        int
		taperStr           string
		twistStr           string
		bendStr            string
		weldDist           float64
		latticePath        string
		castStr            string
		waveStr            string
		waveAxisStr        string
		shearStr           string
		stretchStr         string
		displaceStr        string
		shrinkwrapTarget   string
		shrinkwrapOffset   float64
		solidifyThickness  float64
		solidifyOffset     float64
		arrayCount         int
		arrayOffsetStr     string
		arrayRadialStr     string
		edgeSplitDeg       float64
		weightedNormal     bool
		weightedNormalMode string
		unwrapUV           bool
		uvSize             int
		center             bool
		ground             bool
		normalizeSize      float64
		normHeight         float64
		axes               clibakemaps.MeshAxisFlags
		clipMode           string
		collisionStr       string
		protectStr         string
		cleanupStr         string
		minIsland          float64
		reportPath         string
		freeSeams          bool
		keepHidden         bool
		keepSeams          bool
		lodLayout          string
		textures           climesh.TextureFlags
		addShapes          climesh.ShapeFlag
		presetsStr         string
		bodyOffsets        string
		facePartsPath      string
		faceBlush          bool
		hairPartsPath      string
		hairKinds          string
		hairFrom           string
		keepSurface        bool
		toon               bool
		toonFace           float64
		toonRing           float64
		toonLines          float64
		toonFlat           float64
		toonFlatKeep       string
		toonDebug          bool
		toonShadow         bool
		asJSON             bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-processed.glb, or out/<name>-lods/<name>.glb with -lods); with -lods also a directory for <name>.glb")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to process from a scene file")
	fs.BoolVar(&repair, "repair", false, "before the other modifiers, weld vertices within 0.01 mm (or a millionth of the model's size), drop degenerate and duplicate triangles, orient each object's surface consistently and outward and fill its holes (planar ones by ear clipping, others as a fan); refused on skinned parts; kiln meshclean cleans a whole model and picks the passes")
	fs.IntVar(&subdivide, "subdivide", 0, fmt.Sprintf("Loop subdivision levels `N` (1-%d)", render3d.MaxSubdivideLevels))
	fs.Float64Var(&decimate, "decimate", 0, "QEM decimation target triangle `ratio` in (0, 1) (excludes -target-tris and -lods)")
	fs.IntVar(&targetTris, "target-tris", 0, "QEM decimation target triangle count `N` for the whole model, shared among its mesh parts by the error each would suffer (excludes -decimate and -lods)")
	fs.StringVar(&lodsStr, "lods", "", "comma-separated `levels` of a LOD chain, finest first, each a triangle ratio in (0, 1] or a whole triangle count above 1 for the whole model (e.g. 1.0,0.5,0.25,0.1 or 30000,15000,5000): a .glb holds every level as <node>_LOD<n> nodes (see -lod-layout) sharing one copy of the textures, with a <file>.import.yaml giving NSGo Game the screen-ratio thresholds; other formats write a file per level and lods.json; excludes -decimate and -target-tris; kiln lodgen makes a chain with far cards, skeleton and material LODs, and kiln lodpack one with a collider, an icon and a manifest")
	fs.IntVar(&lodShapes, "lod-shapes", 0, "keep morph targets on the `N` finest levels of -lods only, so a face's expressions, which only show up close, do not multiply the file by the level count; face decals keep theirs on every level, so a painted face still blinks and speaks at a distance (0 keeps them on every level)")
	fs.Float64Var(&maxError, "max-error", 0, "maximum object-space geometric error in `metres` during decimation (0 unlimited)")
	fs.StringVar(&mirrorAxis, "mirror", "", "mirror across the plane through the origin normal to `axis` (x, y or z): keeps the side holding most of the geometry, cuts it at the plane, drops faces lying in the plane and welds the seam, interpolating vertex colours, UVs, normals and tangents at the cut; refused on skinned parts, whose joints have no left/right map")
	fs.IntVar(&smoothIters, "smooth", 0, "Taubin volume-preserving smoothing iterations `N` (0-50) for organic rounding")
	fs.StringVar(&taperStr, "taper", "", "linearly taper cross-section along `axis:factor` (e.g. y:-0.4 narrows top to 60%, y:0.5 flares top to 150%)")
	fs.StringVar(&twistStr, "twist", "", "twist geometry smoothly around `axis:degrees` (e.g. y:90)")
	fs.StringVar(&bendStr, "bend", "", "bend geometry into an arc along `axis:degrees` (e.g. y:45)")
	fs.Float64Var(&weldDist, "weld", 0, "merge vertices within `distance` (metres) without hole filling or reorientation, remapping indices and dropping degenerate triangles")
	fs.StringVar(&latticePath, "lattice", "", "apply a 3D FFD lattice grid from YAML `file` (dims, interp: linear|bernstein, points or sparse offsets) mapped onto the mesh's world bounds")
	fs.StringVar(&castStr, "cast", "", "morph vertices toward a sphere, cylinder or cuboid `shape:factor[:radius]` (factor in [-1, 2]; radius defaults to mesh bounds)")
	fs.StringVar(&waveStr, "wave", "", "apply sine-wave displacement along +Y `height:width[:speed[:offset]]` (height and width in metres, width > 0; default speed 1, offset 0)")
	fs.StringVar(&waveAxisStr, "wave-axis", "radial", "with -wave, wave travel `axis`: radial, x, y or z")
	fs.StringVar(&shearStr, "shear", "", "linearly shear vertices along `axis:dir:amount` proportional to normalized position along axis (e.g. y:x:0.3)")
	fs.StringVar(&stretchStr, "stretch", "", "apply volume-preserving squash-and-stretch along `axis:factor` (factor > -1; e.g. y:0.4 elongates Y and narrows X/Z)")
	fs.StringVar(&displaceStr, "displace", "", "displace vertices along smoothed normals using deterministic procedural noise `type:strength[:scale]` (type is fbm, voronoi or wave; strength in metres; default scale 1)")
	fs.StringVar(&shrinkwrapTarget, "shrinkwrap", "", "project vertices onto the nearest surface point of target mesh `file` (.glb, .gltf, .obj or .stl)")
	fs.Float64Var(&shrinkwrapOffset, "shrinkwrap-offset", 0, "with -shrinkwrap, offset projected vertices along the target surface normal by `distance` (metres)")
	fs.Float64Var(&solidifyThickness, "solidify", 0, "add shell `thickness` (metres) along smoothed vertex normals with a reversed inner shell and stitched rim quads")
	fs.Float64Var(&solidifyOffset, "solidify-offset", -1, "with -solidify, shell placement `offset` in [-1, 1] (-1 inward, 0 centered, 1 outward)")
	fs.IntVar(&arrayCount, "array", 0, "instance each visible part `count` times (>= 2) merged into the part, linearly (-array-offset) or radially (-array-radial)")
	fs.StringVar(&arrayOffsetStr, "array-offset", "", "with -array, per-copy linear translation `x,y,z` in metres (defaults to X bounding extent when omitted without -array-radial)")
	fs.StringVar(&arrayRadialStr, "array-radial", "", "with -array, per-copy rotation around `axis:degrees` (e.g. y:60 with -array 6 places 6 copies around 360 degrees)")
	fs.Float64Var(&edgeSplitDeg, "edge-split", -1, "split vertices along sharp edges whose dihedral angle exceeds `degrees` in [0, 180] and recompute per-group normals")
	fs.BoolVar(&weightedNormal, "weighted-normal", false, "recompute vertex normals weighted by face area and/or corner angle within each smoothing group")
	fs.StringVar(&weightedNormalMode, "weighted-normal-mode", "area", "weighting `mode` for -weighted-normal: area, angle or area-angle")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts and replace UVs/UV2s; refused on parts whose material samples texture maps through UVs")
	fs.IntVar(&uvSize, "uv-size", climesh.DefaultUVSize, climesh.UvSizeUsage)
	fs.BoolVar(&center, "center", false, "center world-space geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift world-space geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale geometry so its largest dimension equals `metres`")
	fs.Float64Var(&normHeight, "normalize-height", 0, "uniformly scale geometry so its height (Y extent) equals `metres`, however wide its arms or props reach (excludes -normalize-size)")
	axes.Define(fs)
	fs.StringVar(&clipMode, "model-clips", "keep", "`mode` for the glTF animations the models carry: keep writes them into a .glb, .fbx or .dae and the first into a .usda, .usdc or .usdz, drop leaves them out")
	fs.StringVar(&collisionStr, "collision", "", clicore.CollisionUsage)
	fs.StringVar(&protectStr, "protect", "", climesh.ProtectUsage)
	fs.StringVar(&lodLayout, "lod-layout", climesh.LodLayoutAuto, climesh.LodLayoutUsage)
	fs.BoolVar(&keepSeams, "keep-seams", false, "with a .glb -lods chain, keep every level's UV seams even when they hold a level well past its target; without it, such a level is decimated across them as -free-seams does, and the level's freeSeams in the JSON says so")
	fs.BoolVar(&keepHidden, "keep-hidden", false, "keep the separate shells nothing outside the model sees, such as washers under bolt heads, which -decimate, -target-tris and the coarser -lods leave out; a scene whose camera goes inside may need them")
	fs.BoolVar(&freeSeams, "free-seams", false, "decimate across UV seams and give each new triangle the UVs of the source chart under it, so a model cut into many small charts, as image-to-3D generators unwrap theirs, reaches small budgets with its own textures; the texture stretches a little along seams where decimation moved the surface")
	fs.StringVar(&cleanupStr, "cleanup", "", climesh.CleanupUsage)
	visibleFrom := climesh.DefineVisibleFrom(fs, "the triangles")
	fs.Float64Var(&minIsland, "min-island", scenemesh.DefaultMinIsland, "with -cleanup islands, the `share` of its object's bounding box diagonal, in (0, 1), under which a shell other than the largest is an island")
	fs.StringVar(&reportPath, "report-out", "", "with -decimate, -target-tris or -lods, also write a PNG `file` comparing the model before decimation with each result from the front, the side and at the head, labelled with triangle counts and the largest sampled deviation from the source in millimetres")
	textures.Define(fs)
	fs.Var(&addShapes, "add-shape", "add a morph target `name=file` (repeatable) that moves each vertex to where file, the model deformed with the same meshes and vertices (such as a kiln mesh -bend output or a posed copy from another tool), holds it at rest, before the other modifiers, so decimation and -lods carry it; needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output")
	fs.StringVar(&presetsStr, "add-shapes", "", "add preset morph target `sets`, comma-separated: visemes (the 15 Oculus viseme_ shapes), arkit (ARKit's 52 blend shapes) and vrm (VRM's 17 expressions, for a face painted on the base colour texture or in vertex colours, drawing lids and a mouth over it), generated procedurally on the face found on the model's head (Y up, facing +Z or -Z), and body (character-creator sliders body_weight, body_muscle, body_height_torso, body_chest, body_hips, body_waist, body_shoulders, body_arm_length, body_leg_length and body_belly) generated from the skin weights of a rigged humanoid model file whose bones kiln retargetmap maps, the length sliders with bone offsets in -json and -body-offsets; after any -add-shape and before the other modifiers; approximations for an artist to refine; needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output")
	fs.StringVar(&bodyOffsets, "body-offsets", "", "with -add-shapes body, write the sliders' humanoid bones and bone offsets to this `.json` file: per slider, the translation each joint's rest local translation gains at weight 1, which an engine scales by the slider's weight alongside its morph target")
	fs.StringVar(&facePartsPath, "face-parts", "", "replace the face of a rigged character facing +Z with the parts design's, from the concept's front view `image`: a head template fitted to the model's head, under its hair, with eyes, lashes, brows and a mouth redrawn from the concept as meshes of their own on a crisp atlas, jaw and eye joints under the Head joint, and the -add-shapes sets moving those parts alone (vrm also adds neutral); needs -add-shapes and a .glb output")
	fs.BoolVar(&faceBlush, "face-blush", true, "with -face-parts, paint the concept's blush on the face's skin")
	fs.StringVar(&hairPartsPath, "hair-parts", "", "with -face-parts, replace the model's hair with the parts design's, from the concept's front view and this back view `image`: anime clumps swept over the face's head template, one per tip along the views' hair, over a darker cap, with a cel hair material, the hairpin the front view wears, and a spring chain Hair<n>_0 to _2 down each clump with colliders fitted to the head, neck and shoulders, written as the VRMC_springBone setup; needs a rig without hair chains (kiln rig -chains skirt)")
	fs.StringVar(&hairFrom, "hair-from", "views", "with -hair-parts, what the clumps are built from: `views`, the front and back views' outline, or mesh, the model's own hair, rebuilt as clean clumps that follow its locks")
	fs.BoolVar(&keepSurface, "parts-keep-surface", false, "with -face-parts, -hair-parts and -hair-from mesh, keep the model's own painted face and textured hair: the head template is only fitted, to place the hair's chains, which are traced along the model's locks as -hair-from mesh traces them, join the rig under the Head joint with their colliders and spring setup, and weight the model's hair to the lock nearest each vertex; the -add-shapes sets move the painted face as without -face-parts")
	fs.StringVar(&hairKinds, "hair-kinds", "", "with -hair-parts, the clump `kinds` to build, comma-separated, of ahoge, fringe, side and back; all when empty")
	fs.BoolVar(&toon, "toon", false, "before decimation, split a generated character's one material into face, skin, hair and cloth by its texture colours and the head found at the top of the model, or keep each material of a model of several whole as the part its name says (such as Hair, Face, Body_SKIN or Hood) or most of its surface reads as, warning toon-material-unsure where that is under three quarters, each with a toon look of its own (warm skin shadows, cool hair and cloth shadows, outlines in the part's own hue) in the material's extras and as VRMC_materials_mtoon, which kiln render and import read; the look carries a shade ramp, a rim colour and, on the skin, face and hair, an outline width mask in the vertex colours' alpha, thicker under the chin, thinner at hair tips and none on lashes or about the painted eyes and mouth; the parts draw a delit albedo (-toon-flat) without metal-roughness or normal maps, which the .glb leaves out; hair is opaque; needs a .glb output; the decimation and -lods treat the parts as one surface, which -protect weights as before")
	fs.Float64Var(&toonFace, "toon-face", 0.85, "with -toon, the `share` (0-1) by which the face's normals turn toward an ellipsoid around the head, so bands cross the face as they cross a ball, without nose and cheek shadows, and the outline does not trace the nose and lips; the lips' groove, which no longer shades, is inked into the face's base colour by the same share")
	fs.Float64Var(&toonRing, "toon-ring", 0.6, "with -toon, the `strength` (0-1) of the hair's angel ring, a toon strand highlight that rings the crown and moves with the view")
	fs.Float64Var(&toonLines, "toon-lines", 0, "with -toon, the `strength` (0-1) of ink painted into the clothes' base colour along folds and hems")
	fs.Float64Var(&toonFlat, "toon-flat", 1, "with -toon, the `share` (0-1) by which the base colour moves to a delit cel albedo: the shading the generator painted in divided out within each colour region, so the toon bands are the only shading, while stripes, trims, a gem or painted eyes keep theirs; the plain area of each region takes one colour and hair loses its painted sheen")
	fs.StringVar(&toonFlatKeep, "toon-flat-keep", "", "with -toon, the `parts`, of cloth, skin, face and hair, comma-separated, whose base colour -toon-flat leaves as painted, such as a texture projected from concept views whose highlights and gradients are the design's")
	fs.BoolVar(&toonShadow, "toon-face-shadow", true, "with -toon, shade the face from a threshold map of the light's angle about the head, NSGo Game's toon.faceShadow on the head joint, instead of its normals, so its shadow sweeps across it in one clean line as the light turns: the face moves into a texture twice as wide whose left half holds its colours texel for texel and whose map's right half holds the thresholds for a light on the left, as the map is read mirrored for one; the map rides in the face's occlusion texture at strength 0")
	fs.BoolVar(&toonDebug, "toon-debug", false, "with -toon, paint each part a flat colour instead of its texture (face red, skin orange, hair green, cloth blue) to check the split")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		var presets []string
		bodyShapes := false
		if strings.TrimSpace(presetsStr) != "" {
			all, err := sceneface.ParseShapePresets(presetsStr)
			if err != nil {
				return clicore.Usagef("-add-shapes: %v", err)
			}
			for _, p := range all {
				if p == scenebodyshapes.BodyShapeSet {
					bodyShapes = true
				} else {
					presets = append(presets, p)
				}
			}
		}
		if bodyOffsets != "" && !bodyShapes {
			return clicore.Usagef("-body-offsets needs -add-shapes body")
		}
		if bodyOffsets != "" && !strings.EqualFold(filepath.Ext(bodyOffsets), ".json") {
			return clicore.Usagef("-body-offsets %q must end with .json", bodyOffsets)
		}
		if clipMode != "keep" && clipMode != "drop" {
			return clicore.Usagef("-model-clips must be keep or drop, got %q", clipMode)
		}
		colMode, cerr := clicore.ParseCollisionFlag("collision", collisionStr)
		if cerr != nil {
			return cerr
		}
		if len(args) != 1 {
			return clicore.Usagef("mesh takes one scene or model file, got %d arguments", len(args))
		}
		if err := climesh.CheckUVSize(fs, uvSize, unwrapUV); err != nil {
			return err
		}
		if subdivide < 0 || subdivide > render3d.MaxSubdivideLevels {
			return clicore.Usagef("-subdivide must be between 0 and %d, got %d", render3d.MaxSubdivideLevels, subdivide)
		}
		if decimate != 0 && targetTris != 0 {
			return clicore.Usagef("-decimate and -target-tris cannot be used together")
		}
		var lodTargets []climesh.LodTarget
		if strings.TrimSpace(lodsStr) != "" {
			if decimate != 0 || targetTris != 0 {
				return clicore.Usagef("-lods cannot be used with -decimate or -target-tris")
			}
			var err error
			if lodTargets, err = climesh.ParseLODTargets(lodsStr); err != nil {
				return err
			}
		}
		if lodShapes < 0 || lodShapes > 0 && len(lodTargets) == 0 {
			return clicore.Usagef("-lod-shapes needs -lods and a count of levels from 1, got %d", lodShapes)
		}
		if decimate != 0 && (math.IsNaN(decimate) || math.IsInf(decimate, 0) || decimate <= 0 || decimate >= 1) {
			return clicore.Usagef("-decimate must be in (0, 1), got %v", decimate)
		}
		if targetTris < 0 {
			return clicore.Usagef("-target-tris must be non-negative, got %d", targetTris)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return clicore.Usagef("-max-error must be non-negative, got %v", maxError)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return clicore.Usagef("-normalize-size must be non-negative, got %v", normalizeSize)
		}
		if math.IsNaN(normHeight) || math.IsInf(normHeight, 0) || normHeight < 0 {
			return clicore.Usagef("-normalize-height must be non-negative, got %v", normHeight)
		}
		if normHeight > 0 && normalizeSize > 0 {
			return clicore.Usagef("-normalize-height cannot be used with -normalize-size")
		}
		var orgOpts scenemesh.OrganicDeformOptions
		mirrorAxis = strings.ToLower(strings.TrimSpace(mirrorAxis))
		if mirrorAxis != "" {
			if mirrorAxis != "x" && mirrorAxis != "y" && mirrorAxis != "z" {
				return clicore.Usagef("-mirror must be x, y or z, got %q", mirrorAxis)
			}
			orgOpts.MirrorAxis = mirrorAxis
		}
		if smoothIters < 0 || smoothIters > 50 {
			return clicore.Usagef("-smooth must be between 0 and 50, got %d", smoothIters)
		}
		orgOpts.SmoothIterations = smoothIters
		if strings.TrimSpace(taperStr) != "" {
			ax, val, perr := climesh.ParseAxisValue("-taper", taperStr)
			if perr != nil {
				return perr
			}
			orgOpts.TaperAxis, orgOpts.TaperFactor = ax, float32(val)
		}
		if strings.TrimSpace(twistStr) != "" {
			ax, val, perr := climesh.ParseAxisValue("-twist", twistStr)
			if perr != nil {
				return perr
			}
			orgOpts.TwistAxis, orgOpts.TwistDeg = ax, float32(val)
		}
		if strings.TrimSpace(bendStr) != "" {
			ax, val, perr := climesh.ParseAxisValue("-bend", bendStr)
			if perr != nil {
				return perr
			}
			orgOpts.BendAxis, orgOpts.BendDeg = ax, float32(val)
		}

		modOpts, merr := climesh.ParseMeshModifierFlags(fs, weldDist, latticePath, castStr, waveStr, waveAxisStr, shearStr, stretchStr, displaceStr, shrinkwrapTarget, shrinkwrapOffset, solidifyThickness, solidifyOffset, arrayCount, arrayOffsetStr, arrayRadialStr, edgeSplitDeg, weightedNormal, weightedNormalMode)
		if merr != nil {
			return merr
		}

		inPath := args[0]
		inExt := strings.ToLower(filepath.Ext(inPath))
		stem := clicore.SceneBase(inPath)
		if clicore.IsMeshModel(inPath) {
			stem = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		}

		var format string
		var lodDir, lodStem, lodExt string
		if len(lodTargets) > 0 {
			if out == "" {
				lodDir = filepath.Join("out", stem+"-lods")
				lodStem = stem
				lodExt = ".glb"
				format = "glb"
			} else {
				ext := strings.ToLower(filepath.Ext(out))
				f, ok := clibakemaps.MeshFormat(out)
				switch {
				case ok:
					lodDir = filepath.Dir(out)
					lodStem = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
					lodExt = ext
					format = f
				case ext == "":
					lodDir = out
					lodStem = stem
					lodExt = ".glb"
					format = "glb"
				default:
					return clicore.Usagef("-o %q with -lods must be a directory or end with %s", out, clibakemaps.MeshFormatExts)
				}
			}
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-processed.glb")
			}
			f, ok := clibakemaps.MeshFormat(out)
			if !ok {
				return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
			}
			format = f
		}
		if err := axes.Check(format); err != nil {
			return err
		}
		if colMode != nil && format != "glb" {
			return clicore.Usagef("-collision needs a .glb output, which alone carries collision nodes")
		}
		texOpts, err := textures.Options(format)
		if err != nil {
			return err
		}
		protect, err := climesh.ParseProtectFlag(protectStr)
		if err != nil {
			return err
		}
		if err := climesh.CheckToonFlags(fs, toon, format, toonFace, toonRing, toonLines, toonFlat, repair, subdivide, mirrorAxis, unwrapUV); err != nil {
			return err
		}
		var flatKeep []string
		if toonFlatKeep != "" {
			for n := range strings.SplitSeq(toonFlatKeep, ",") {
				if n = strings.TrimSpace(n); !scenefbx.IsToonPart(n) {
					return clicore.Usagef("-toon-flat-keep takes cloth, skin, face and hair, got %q", n)
				}
				flatKeep = append(flatKeep, n)
			}
		}
		decimating := decimate != 0 || targetTris != 0 || len(lodTargets) > 0
		if freeSeams && !decimating {
			return clicore.Usagef("-free-seams needs -decimate, -target-tris or -lods")
		}
		if err := climesh.ParseLODLayout(lodLayout); err != nil {
			return err
		}
		if lodLayout != climesh.LodLayoutAuto && (len(lodTargets) == 0 || format != "glb") {
			return clicore.Usagef("-lod-layout needs -lods and a .glb output")
		}
		if keepSeams && (len(lodTargets) == 0 || format != "glb" || freeSeams) {
			return clicore.Usagef("-keep-seams needs -lods and a .glb output, and excludes -free-seams")
		}
		if keepHidden && !decimating {
			return clicore.Usagef("-keep-hidden needs -decimate, -target-tris or -lods")
		}
		if freeSeams && toon {
			// -toon decimates the parts it splits as one surface (scene.MeshProcessOptions.JoinParts), a path -free-seams does not reach.
			return clicore.Usagef("-free-seams does not combine with -toon, which decimates the parts it splits as one surface")
		}
		if len(protect) > 0 && !decimating {
			return clicore.Usagef("-protect needs -decimate, -target-tris or -lods, the decimation it weights")
		}
		cleanup, err := climesh.ParseCleanupFlag(cleanupStr)
		if err != nil {
			return err
		}
		minIslandSet := false
		fs.Visit(func(f *flag.Flag) { minIslandSet = minIslandSet || f.Name == "min-island" })
		if math.IsNaN(minIsland) || minIsland <= 0 || minIsland >= 1 {
			return clicore.Usagef("-min-island must be in (0, 1), got %v", minIsland)
		}
		if minIslandSet && !cleanup.Islands {
			return clicore.Usagef("-min-island needs -cleanup islands or all")
		}
		cleanup.MinIsland = minIsland
		if err := visibleFrom.Validate(fs); err != nil {
			return err
		}
		if reportPath != "" {
			if !decimating {
				return clicore.Usagef("-report-out needs -decimate, -target-tris or -lods, the decimation it compares")
			}
			if !strings.EqualFold(filepath.Ext(reportPath), ".png") {
				return clicore.Usagef("-report-out %q must end with .png", reportPath)
			}
		}
		if len(addShapes) > 0 && !sceneexportmesh.FormatKeepsMorphs(format) {
			return clicore.Usagef("-add-shape needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output, which keep morph targets, not .%s", format)
		}
		if (len(presets) > 0 || bodyShapes) && !sceneexportmesh.FormatKeepsMorphs(format) {
			return clicore.Usagef("-add-shapes needs a .glb, .fbx, .dae, .usda, .usdc or .usdz output, which keep morph targets, not .%s", format)
		}
		if facePartsPath != "" && format != "glb" {
			return clicore.Usagef("-face-parts needs a .glb output")
		}
		var concept, backView image.Image
		var hairLooks map[uint32]scenefbx.ToonLook
		if hairPartsPath != "" {
			if facePartsPath == "" {
				return clicore.Usagef("-hair-parts needs -face-parts, the head template the hair lies on")
			}
			var err error
			if backView, err = clibakemaps.ReadImage(hairPartsPath); err != nil {
				return clicore.Usagef("-hair-parts: %v", err)
			}
		}
		if hairFrom != "views" && hairFrom != "mesh" {
			return clicore.Usagef("-hair-from takes views or mesh, got %q", hairFrom)
		}
		var kinds []string
		if hairKinds != "" {
			for _, k := range strings.Split(hairKinds, ",") {
				if _, ok := sceneproject.HairPartsKinds[k]; !ok {
					return clicore.Usagef("-hair-kinds takes ahoge, fringe, side and back, got %q", k)
				}
				kinds = append(kinds, k)
			}
		}
		if keepSurface && (facePartsPath == "" || hairPartsPath == "" || hairFrom != "mesh" || hairKinds != "") {
			return clicore.Usagef("-parts-keep-surface rigs the model's own hair, so it needs -face-parts, -hair-parts and -hair-from mesh, and takes no -hair-kinds")
		}
		if facePartsPath != "" {
			if len(presets) == 0 {
				return clicore.Usagef("-face-parts needs -add-shapes, the shapes that move the parts")
			}
			var err error
			if concept, err = clibakemaps.ReadImage(facePartsPath); err != nil {
				return clicore.Usagef("-face-parts: %v", err)
			}
		}

		modelInput := clicore.IsMeshModel(inPath)
		if modelInput && strings.TrimSpace(onlyStr) != "" {
			return clicore.Usagef("-only applies only to *.scene.yaml inputs")
		}
		// A .glb keeps the input's material variants, which NSGo Game's exporter writes back.
		load := climesh.LoadMeshInput
		if format == "glb" {
			load = climesh.LoadMeshInputVariants
		}
		sc, ds, err := load(inPath)
		if err != nil && sc == nil {
			return err
		}

		doc := climesh.MeshResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mesh", Diagnostics: ds},
			Input:      inPath,
			Format:     format,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		onlyIDs, err := climesh.ParseListFlag("-only", onlyStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, onlyIDs, nil)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		if cleanup.Visible, err = visibleFrom.Options(sc); err != nil {
			return err
		}

		// The shapes join the model before any modifier, so decimation and the LOD levels carry them like the targets it came with.
		for _, src := range addShapes {
			shp, sds, err := climesh.LoadMeshInput(src.Path)
			if err != nil && shp == nil {
				return fmt.Errorf("-add-shape %s: %w", src.Name, err)
			}
			if diag.HasErrors(sds) || shp == nil || shp.Built == nil {
				doc.Diagnostics = append(doc.Diagnostics, sds...)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if !clicore.IsMeshModel(src.Path) {
				restoreShape, err := scenecore6.ApplyVisibility(shp.Built, onlyIDs, nil)
				if err != nil {
					return clicore.Usagef("-add-shape %s: %v", src.Name, err)
				}
				defer restoreShape()
			}
			added, err := scenemesh.AddMorphShape(sc.Built, shp.Built, src.Name)
			if err != nil {
				return clicore.Usagef("-add-shape %s=%s: %v", src.Name, src.Path, err)
			}
			doc.Shapes = append(doc.Shapes, added)
		}
		if concept != nil && keepSurface {
			hrep, err := sceneproject.RigHairFromMesh(sc.Built, concept, backView)
			if err != nil {
				return clicore.Usagef("-hair-parts %s: %v", hairPartsPath, err)
			}
			doc.HairParts = hrep
			if len(presets) > 0 {
				added, face, err := sceneface.AddFaceShapes(sc.Built, presets)
				if err != nil {
					return clicore.Usagef("-add-shapes %s: %v", strings.Join(presets, ","), err)
				}
				doc.Shapes = append(doc.Shapes, added...)
				doc.Face = face
				doc.Diagnostics = append(doc.Diagnostics, paintedFaceWarning(inPath, presets, face)...)
				doc.Diagnostics = append(doc.Diagnostics, climesh.FaceShapeDiagnostics(inPath, "-add-shapes", added, face)...)
			}
		} else if concept != nil {
			added, parts, err := sceneproject.AddFaceParts(sc.Built, concept, presets, faceBlush)
			if err != nil {
				return clicore.Usagef("-face-parts %s: %v", facePartsPath, err)
			}
			doc.Shapes = append(doc.Shapes, added...)
			doc.FaceParts = parts
			if backView != nil {
				add := sceneproject.AddHairParts
				if hairFrom == "mesh" {
					add = sceneproject.AddHairFromMesh
				}
				hrep, looks, err := add(sc.Built, concept, backView, parts, kinds)
				var mm *hairgen.MismatchError
				if errors.As(err, &mm) {
					doc.Diagnostics = append(doc.Diagnostics, hairViewsMismatch(facePartsPath, hairPartsPath, parts.IoU, mm))
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				if err != nil {
					return clicore.Usagef("-hair-parts %s: %v", hairPartsPath, err)
				}
				doc.HairParts, hairLooks = hrep, looks
				if err := climesh.WriteHairOverlays(out, hrep); err != nil {
					return err
				}
			}
		} else if len(presets) > 0 {
			added, face, err := sceneface.AddFaceShapes(sc.Built, presets)
			if err != nil {
				return clicore.Usagef("-add-shapes %s: %v", strings.Join(presets, ","), err)
			}
			doc.Shapes = append(doc.Shapes, added...)
			doc.Face = face
			doc.Diagnostics = append(doc.Diagnostics, paintedFaceWarning(inPath, presets, face)...)
			doc.Diagnostics = append(doc.Diagnostics, climesh.FaceShapeDiagnostics(inPath, "-add-shapes", added, face)...)
		}
		if bodyShapes {
			added, rep, err := climesh.AddBodyShapes(sc, inPath)
			if err != nil {
				return err
			}
			doc.Shapes = append(doc.Shapes, added...)
			doc.BodyShapes = rep
			if bodyOffsets != "" {
				if err := os.MkdirAll(filepath.Dir(bodyOffsets), 0o755); err != nil {
					return err
				}
				if err := climesh.WriteJSONFile(bodyOffsets, rep); err != nil {
					return err
				}
			}
		}

		// The models' clips key their nodes' local transforms, which -center, -ground, -normalize-size and -normalize-height bake into the vertices, so those leave the clips out.
		var modelAnims []scenemodel.GLBAnimation
		if clipMode == "keep" {
			modelClips, drops := scenefbx.ModelClips(sc.Built, 30)
			baked := center || ground || normalizeSize > 0 || normHeight > 0
			var lost scenefbx.Rig
			if sceneexportmesh.FormatKeepsSkins(format) {
				for _, dr := range drops {
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.AnimDropped(inPath, dr.Object, dr.Clip, dr.What))
				}
			}
			for _, mc := range modelClips {
				if baked && format != "glb" {
					lost.Clips = append(lost.Clips, mc.Animation.Name)
					continue
				}
				if baked {
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.AnimDropped(inPath, mc.Object, mc.Animation.Name, "every channel, since -center, -ground, -normalize-size and -normalize-height bake the nodes it moves into the vertices"))
					continue
				}
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, lost.Dropped(inPath, "the ."+format+" output", "leave out -center, -ground, -normalize-size and -normalize-height, which bake the nodes the clips move into the vertices")...)
		}

		// dropped records each export-attribute-dropped warning once, however many LOD files repeat it.
		dropped := map[string]bool{}
		dropWarned := func(severity, object, what, fix string) {
			msg := fmt.Sprintf("the %s output drops %s", format, what)
			if object != "" {
				msg = fmt.Sprintf("%s: %s", object, msg)
			}
			if dropped[msg] {
				return
			}
			dropped[msg] = true
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: severity,
				Code:     diag.CodeExportAttributeDropped,
				Stage:    diag.StageExport,
				Object:   object,
				Message:  msg,
				Fix:      fix,
			})
		}
		warnDropped := func(object, what, fix string) { dropWarned(diag.Warning, object, what, fix) }
		// encodeCurrent encodes the meshes for the output file encodePath, leaving in encodedFiles the files to write beside it.
		var encodePath string
		var encodedFiles []sceneexportmesh.MeshFile
		modelDropsTold := false
		encodeCurrent := func() ([]byte, error) {
			switch format {
			case "glb":
				var out []byte
				var report scenemodel.ExportReport
				if len(modelAnims) > 0 || sceneexportglb.NeedsFullGLBExport(sc.Built) {
					// The same exporter as kiln export for skins, PBR maps and the models' clips, whose channels hold local transforms a flattened file has no nodes for; see scene.NeedsFullGLBExport.
					var err error
					if out, report, err = sceneexportglb.ExportGLBWith(sc.Built, scenemodel.ExportOptions{Animations: modelAnims, Cameras: true, LODs: len(lodTargets) > 0}); err != nil {
						return nil, err
					}
				} else {
					var buf bytes.Buffer
					if err := scenemodel.ExportGLB(sc.Built, &buf, scenemodel.ExportOptions{Flatten: true, Report: &report, LODs: len(lodTargets) > 0}); err != nil {
						return nil, err
					}
					out, report.Skipped = buf.Bytes(), sceneexportglb.ExportedSkips(report.Skipped)
				}
				for _, sk := range report.Skipped {
					if climesh.MeshSceneObjectKinds[sk.Kind] || climesh.LODShapesLeftOff(sk, lodShapes) {
						continue
					}
					what := strings.ReplaceAll(sk.Kind, "_", " ")
					if sk.Detail != "" {
						what += " (" + sk.Detail + ")"
					}
					warnDropped(sk.Target, what, climesh.MeshSkipFix[sk.Kind])
				}
				return out, nil
			default:
				for _, dr := range sceneexportmesh.MeshFormatDrops(sc.Built, format, "") {
					dropWarned(clibakemaps.MeshDropSeverity(dr), dr.Object, dr.What, clibakemaps.MeshDropFix(format))
				}
				if !modelDropsTold {
					modelDropsTold = true
					doc.Diagnostics = append(doc.Diagnostics, clibakemaps.ModelDrops(sc, format, inPath, onlyIDs, false)...)
				}
				b, _, files, eds, err := clibakemaps.EncodeClipMeshFile(sc.Built, modelAnims, 30, format, inPath, encodePath, axes.InternalSet(sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem, MaterialNames: sceneobject.MaterialNames(sc)}))
				for _, d := range eds {
					// Every LOD file loses the same skins and clips.
					if d.Code == diag.CodeModelDroppedContent || d.Code == diag.CodeExportAnimDropped {
						if dropped[d.Message] {
							continue
						}
						dropped[d.Message] = true
					}
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
				encodedFiles = files
				return b, err
			}
		}
		// toonLooks are the looks -toon gave the parts it made, by MaterialID; every .glb written also keeps the looks the input's materials carry.
		toonLooks := maps.Clone(hairLooks)
		if format == "glb" {
			encodeMeshes := encodeCurrent
			encodeCurrent = func() ([]byte, error) {
				return scenetoonmaterial.EncodeGLBToon(sc.Built, toonLooks, encodeMeshes)
			}
		}
		if texOpts.Active() {
			encodeMeshes := encodeCurrent
			encodeCurrent = func() ([]byte, error) {
				b, err := encodeMeshes()
				if err != nil {
					return nil, err
				}
				return climesh.ApplyTextureOptions(b, texOpts, &doc.Textures)
			}
		}
		// colliders, fitted once the modifiers ran and before any LOD decimates the meshes, go into every .glb written.
		var colliders *clicore.CollisionOutput
		if colMode != nil {
			encodeMeshes := encodeCurrent
			encodeCurrent = func() ([]byte, error) {
				b, err := encodeMeshes()
				if err != nil {
					return nil, err
				}
				return colliders.Apply(b)
			}
		}
		// A rigged model's springs name its joints, which the modifiers and the LOD levels, skinned to the same joints, keep, so every .glb written carries them.
		if format == "glb" && inExt == ".glb" {
			encodeMeshes := encodeCurrent
			encodeCurrent = func() ([]byte, error) {
				b, err := encodeMeshes()
				if err != nil {
					return nil, err
				}
				src, rerr := os.ReadFile(inPath)
				if rerr != nil {
					return b, nil
				}
				carried, _, cerr := scenelod.CarryGLBSpringBones(src, b)
				if cerr != nil {
					warnDropped(stem, "VRMC_springBone ("+cerr.Error()+")", "rig the output again with kiln rig -chains")
					return b, nil
				}
				return carried, nil
			}
		}
		// The hair parts' chains are new joints the input's springs know nothing of: the setup is fitted again over the output, the hair's colliders the ones fitted to its template.
		if hp := doc.HairParts; hp != nil && format == "glb" {
			encodeMeshes := encodeCurrent
			encodeCurrent = func() ([]byte, error) {
				b, err := encodeMeshes()
				if err != nil {
					return nil, err
				}
				return climesh.HairSpringSetup(b, hp)
			}
		}
		fitColliders := func() error {
			if colMode == nil {
				return nil
			}
			var err error
			if colliders, err = clicore.FitCollision(sc, *colMode, clicore.SanitizeFilePart(stem)); err != nil {
				return clicore.Usagef("%v", err)
			}
			doc.Collision = &colliders.Report
			if !asJSON {
				colliders.Summary(a.Stdout)
			}
			return nil
		}
		// refuse turns a modifier ApplyMeshModifiers will not run into a mesh-modifier-unsupported error, which exits 1 with the JSON document.
		refuse := func(err error) (bool, error) {
			if d, ok := climesh.UvSizeDiagnostic(err, inPath); ok {
				doc.Diagnostics = append(doc.Diagnostics, d)
				return true, a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if pe, ok := errors.AsType[*scenemesh.ProtectPresetError](err); ok {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeMeshModifierUnsupported,
					Stage:    diag.StageMesh,
					File:     inPath,
					Message:  pe.Error(),
					Fix:      "stand the character along +Y facing +Z or -Z, or name the regions as x,y,z,radius",
				})
				return true, a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			me, ok := errors.AsType[*scenemesh.MeshModifierError](err)
			if !ok {
				return false, err
			}
			fix := fmt.Sprintf("drop %s for this input", me.Modifier)
			if !modelInput {
				fix += ", or process the other objects alone with -only"
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Error,
				Code:     diag.CodeMeshModifierUnsupported,
				Stage:    diag.StageMesh,
				Object:   me.Object,
				Message:  me.Error(),
				Fix:      fix,
			})
			return true, a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if toon {
			trep, looks, terr := sceneface.ToonCharacter(sc.Built, scenefbx.ToonOptions{Face: float32(toonFace), Ring: float32(toonRing), Lines: float32(toonLines), Flat: float32(toonFlat), FlatKeep: flatKeep, Debug: toonDebug, FaceShadow: toonShadow})
			if terr != nil {
				if done, ferr := refuse(terr); done {
					return ferr
				}
				return terr
			}
			maps.Copy(looks, hairLooks)
			doc.Toon, toonLooks = &trep, looks
			doc.Diagnostics = append(doc.Diagnostics, sceneuvsets.Diagnostics(inPath, trep.Left)...)
			for _, m := range trep.Materials {
				if m.Unsure {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
						Severity: diag.Warning, Code: diag.CodeToonMaterialUnsure, Stage: diag.StageMesh, File: inPath,
						Message: fmt.Sprintf("-toon drew material %q as %s, which only %.0f%% of its surface reads as, too little to be sure", m.Name, m.Part, 100*m.Share),
						Fix:     "name the material for what it draws, with a word such as hair, face, skin or a garment's (hood, shirt, skirt), which -toon reads before its colours",
					})
				}
			}
			if !asJSON {
				for _, p := range trep.Parts {
					fmt.Fprintf(a.Stdout, "toon %s: %d triangles\n", p.Material, p.Triangles)
				}
			}
		}
		restBounds := func() *scenecore4.Box {
			wb, ok := scenemesh.RestWorldBounds(sc.Built)
			if !ok {
				return nil
			}
			return &scenecore4.Box{Min: scenecore2.Vec{clicore.Round4(wb.Min.X), clicore.Round4(wb.Min.Y), clicore.Round4(wb.Min.Z)}, Max: scenecore2.Vec{clicore.Round4(wb.Max.X), clicore.Round4(wb.Max.Y), clicore.Round4(wb.Max.Z)}}
		}

		if len(lodTargets) > 0 {
			baseRep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
				Repair:          repair,
				Cleanup:         cleanup,
				SubdivideLevels: subdivide,
				Organic:         orgOpts,
				Modifiers:       modOpts,
				UnwrapUV:        unwrapUV,
				UnwrapAtlasSize: uvSize,
				UnwrapAtlasMax:  uvSize,
				Center:          center,
				Ground:          ground,
				NormalizeSize:   float32(normalizeSize),
				NormalizeHeight: float32(normHeight),
			})
			if err != nil {
				if done, ferr := refuse(err); done {
					return ferr
				}
				return err
			}
			doc.MeshProcessReport = baseRep
			if baseRep.Cleanup != nil {
				doc.Diagnostics = append(doc.Diagnostics, climesh.VisibleDiagnostics(inPath, "the model", baseRep.Cleanup.Visible)...)
			}
			if err := fitColliders(); err != nil {
				return err
			}
			doc.Bounds = restBounds()
			doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
			lodRatios, err := climesh.ResolveLODTargets(lodTargets, baseRep.AfterTriangles)
			if err != nil {
				return err
			}
			// Presets resolve once on the base model rather than once per level.
			if protect, err = scenemesh.ResolveProtectRegions(sc.Built, protect); err != nil {
				if done, ferr := refuse(err); done {
					return ferr
				}
				return err
			}
			doc.Protected = protect
			measure, err := climesh.NewLODMeasure(sc.Built, inPath, lodTargets, reportPath, baseRep.AfterTriangles, freeSeams, maxError)
			if err != nil {
				return err
			}

			if err := os.MkdirAll(lodDir, 0o755); err != nil {
				return err
			}
			if format == "glb" {
				return writeMeshLODChain(a, &doc, sc, lodRatios, lodShapes, maxError, freeSeams, keepSeams, keepHidden, lodLayout, protect, toon, baseRep, filepath.Join(lodDir, lodStem+".glb"), len(modelAnims) == 0 && !sceneexportglb.NeedsFullGLBExport(sc.Built), encodeCurrent, &encodePath, refuse, measure, asJSON)
			}
			fur := furcoat.LevelsOf(sc.Built)
			restoreMeshes := scenemesh.SnapshotDrawableMeshes(sc.Built)
			restoreBase := func() {
				fur.Reset()
				restoreMeshes()
			}
			// Every level draws the face decals whole (see scene.CaptureFaceDecalParts).
			decals := sceneface.CaptureFaceDecalParts(sc.Built)
			decalTris, _ := climesh.CountLODParts(decals)
			share := climesh.ShareBesides(decals)
			for i, ratio := range lodRatios {
				restoreBase()
				tris, verts := baseRep.AfterTriangles, baseRep.AfterVertices
				var shells *scenelod.ShellReport
				if ratio < 1.0 {
					fur.Off()
					lrep, lerr := scenemeshops.ApplyMeshModifiersProtected(context.Background(), sc.Built, scenemesh.MeshProcessOptions{
						DecimateRatio: float32(ratio),
						MaxError:      float32(maxError),
						FreeSeams:     freeSeams,
						JoinParts:     toon,
						KeepHidden:    keepHidden,
						Share:         share,
					}, protect)
					if lerr != nil {
						if done, ferr := refuse(lerr); done {
							return ferr
						}
						return fmt.Errorf("lod %d (ratio %g): %w", i, ratio, lerr)
					}
					if lrep.Decimation != nil {
						shells = lrep.Decimation.Shells
					}
					dt, dv := climesh.RestoreFaceDecals(sc.Built, decals)
					ft, fv, err := fur.On(ratio)
					if err != nil {
						return fmt.Errorf("lod %d (ratio %g): %w", i, ratio, err)
					}
					furcoat.Shed(sc.Built)
					tris, verts = lrep.AfterTriangles+dt+ft, lrep.AfterVertices+dv+fv
				}
				lodPath := filepath.Join(lodDir, fmt.Sprintf("%s_lod%d%s", lodStem, i, lodExt))
				encodePath, encodedFiles = lodPath, nil
				outBytes, eerr := encodeCurrent()
				if eerr != nil {
					return fmt.Errorf("lod %d: %w", i, eerr)
				}
				if diag.HasErrors(doc.Diagnostics) {
					diag.Sort(doc.Diagnostics)
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				if err := mediaexr.WriteFile(lodPath, outBytes); err != nil {
					return err
				}
				sidecars, err := clibakemaps.WriteMeshFiles(lodPath, encodedFiles)
				if err != nil {
					return err
				}
				lv := clicore.LodLevelResult{
					Level:         i,
					Ratio:         ratio,
					File:          lodPath,
					Sidecars:      sidecars,
					Triangles:     tris,
					KeptTriangles: decalTris,
					Shells:        shells,
					Vertices:      verts,
					Bytes:         len(outBytes),
				}
				if err := measure.Level(sc.Built, &lv); err != nil {
					return err
				}
				doc.LODs = append(doc.LODs, lv)
				if !asJSON {
					fmt.Fprintf(a.Stdout, "lod%d (%.0f%%): %s (%d triangles, %d bytes)\n", i, ratio*100, lodPath, tris, len(outBytes))
				}
			}
			restoreBase()
			doc.Diagnostics = append(doc.Diagnostics, measure.Diagnostics()...)

			manPath, err := climesh.WriteLODManifest(lodDir, inPath, format, doc.LODs)
			if err != nil {
				return err
			}
			doc.LODManifest = manPath
			if doc.Report, err = measure.InternalWrite(len(lodRatios)); err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		opts := scenemesh.MeshProcessOptions{
			Repair:          repair,
			Cleanup:         cleanup,
			SubdivideLevels: subdivide,
			DecimateRatio:   float32(decimate),
			TargetTriangles: targetTris,
			WholeModel:      true,
			MaxError:        float32(maxError),
			FreeSeams:       freeSeams,
			KeepHidden:      keepHidden,
			JoinParts:       toon,
			JoinMeeting:     true,
			Share:           scenemeshops.ShareByError(nil),
			Organic:         orgOpts,
			Modifiers:       modOpts,
			UnwrapUV:        unwrapUV,
			UnwrapAtlasSize: uvSize,
			UnwrapAtlasMax:  uvSize,
			Center:          center,
			Ground:          ground,
			NormalizeSize:   float32(normalizeSize),
			NormalizeHeight: float32(normHeight),
		}
		procRep, err := climesh.DecimateMeasured(sc.Built, opts, protect, reportPath, &doc)
		if err != nil {
			if done, ferr := refuse(err); done {
				return ferr
			}
			return err
		}
		doc.MeshProcessReport = procRep
		if r := procRep.Decimation; r != nil {
			if d := climesh.DecimationMissed(inPath, "the model", r.Triangles, r.TargetTriangles, freeSeams, maxError); d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
			if d := climesh.FurDropped(inPath, r); d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
		}
		if procRep.Cleanup != nil {
			doc.Diagnostics = append(doc.Diagnostics, climesh.VisibleDiagnostics(inPath, "the model", procRep.Cleanup.Visible)...)
		}
		if err := fitColliders(); err != nil {
			return err
		}

		encodePath = out
		outBytes, err := encodeCurrent()
		if err != nil {
			return err
		}
		if diag.HasErrors(doc.Diagnostics) {
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, encodedFiles); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)
		doc.Bounds = restBounds()
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d -> %d triangles, %d bytes)\n", out, procRep.BeforeTriangles, procRep.AfterTriangles, doc.Bytes)
			doc.Textures.Summary(a.Stdout)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// paintedFaceWarning warns when the arkit or visemes sets, given without vrm, found the face's eyes and mouth painted on it: they move the surface alone, which carries painted features only as far as its vertices move, so a painted eye far taller than a modelled one stays mostly open under eyeBlink.
// hairViewsMismatch is the error for -hair-parts views, front and back, whose hair the front view's registration to the model's head, at head silhouette IoU iou, places off the head template's scalp, as mm measures.
func hairViewsMismatch(front, back string, iou float64, mm *hairgen.MismatchError) diag.Diagnostic {
	msg := fmt.Sprintf("the hair of the views %s and %s has no part thicker than %.1f mm to lay over the head template", front, back, 2000*mm.Opened)
	if !mm.Thin {
		where := "above"
		if mm.Below() {
			where = "below"
		}
		msg = fmt.Sprintf("the hair of the views %s and %s, placed on the model as %s registered to its head (head silhouette IoU %.3f), lies from %.3f to %.3f m, %s the head template's scalp, from %.3f to %.3f m, so none of it lies over the head", front, back, front, iou, mm.HairLo, mm.HairHi, where, mm.ScalpLo, mm.ScalpHi)
	}
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeHairViewsMismatch, Stage: diag.StageMesh, File: front,
		Message: msg,
		Fix:     "give -face-parts and -hair-parts a front and a back view of this character, framed alike, whose head and hair outline match the model's, as a matching front view registers with an IoU near 1, or build the clumps from the model's own hair with -hair-from mesh",
	}
}

func paintedFaceWarning(inPath string, presets []string, face *sceneface.FaceLandmarks) []diag.Diagnostic {
	if face == nil || face.Painted == nil || slices.Contains(presets, "vrm") {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeShapePaintedFace, Stage: diag.StageMesh, File: inPath,
		Message: fmt.Sprintf("the face's eyes and mouth are painted on it (skin %s); -add-shapes %s moves only the surface under them, so eyeBlink and the mouth shapes close and open them only as far as its vertices move", face.Painted.Skin, strings.Join(presets, ",")),
		Fix:     "add vrm, as -add-shapes vrm," + strings.Join(presets, ",") + ", to draw lids and a mouth over the painted features, which these sets then close and open too",
	}}
}
