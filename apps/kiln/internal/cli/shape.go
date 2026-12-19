package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nsgo-dev/game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
)

var shapeCommand = &command{
	name:    "shape",
	args:    "list|check|mix|blend|split|mirror|prune|rename|normalize|corrective|join|transfer|propagate|from-pose|from-poses|compress <model.glb>",
	summary: "Inspect, check against the ARKit or viseme set, mix, blend, bake, split, mirror, prune, rename, normalize and author pose-space corrective morph targets (shape keys) on a GLB, join deformed copies as shapes, transfer shapes across topologies, propagate body sliders to outfits, save a pose as a shape, bake a pose library into the ARKit or viseme set and store morph deltas as sparse, optionally quantized, accessors",
	define:  defineShape,
}

const (
	shapeOpList       = "list"
	shapeOpCheck      = "check"
	shapeOpMix        = "mix"
	shapeOpBlend      = "blend"
	shapeOpSplit      = "split"
	shapeOpMirror     = "mirror"
	shapeOpPrune      = "prune"
	shapeOpRename     = "rename"
	shapeOpNormalize  = "normalize"
	shapeOpCorrective = "corrective"
	shapeOpJoin       = "join"
	shapeOpTransfer   = "transfer"
	shapeOpPropagate  = "propagate"
	shapeOpFromPose   = "from-pose"
	shapeOpFromPoses  = "from-poses"
	shapeOpCompress   = "compress"
)

// shapeFlags lists the flags each shape operation accepts besides -json.
var shapeFlags = map[string][]string{
	shapeOpList:       {},
	shapeOpCheck:      {"set"},
	shapeOpMix:        {"weights", "name", "bake", "o"},
	shapeOpBlend:      {"target", "blend-from", "factor", "add", "o"},
	shapeOpSplit:      {"target", "suffix-l", "suffix-r", "falloff", "mode", "o"},
	shapeOpMirror:     {"target", "name", "o"},
	shapeOpPrune:      {"drop", "threshold", "o"},
	shapeOpRename:     {"map", "o"},
	shapeOpNormalize:  {"target", "scale", "max-delta", "o"},
	shapeOpCorrective: {"sculpt", "name", "anim", "frame", "t", "fps", "joint", "o"},
	shapeOpJoin:       {"from", "names", "match", "tolerance", "normals", "o"},
	shapeOpTransfer:   {"source", "shapes", "bind-max-dist", "o"},
	shapeOpPropagate:  {"to", "names", "bind-max-dist", "o-dir"},
	shapeOpFromPose:   {"clip", "time", "name", "relative-to", "o"},
	shapeOpFromPoses:  {"poses", "set", "map", "strict", "drop-bones", "o"},
	shapeOpCompress:   {"tolerance", "normal-tolerance", "quantize", "o"},
}

type shapeResult struct {
	result
	Op         string                           `json:"op"`
	Input      string                           `json:"input"`
	File       string                           `json:"file,omitempty"`
	Bytes      int                              `json:"bytes,omitempty"`
	Shapes     []sceneface.MorphShapeInfo       `json:"shapes,omitempty"`
	Check      *sceneface.ShapeSetReport        `json:"check,omitempty"`
	Mix        *sceneface.MixShapeReport        `json:"mix,omitempty"`
	Blend      *sceneface.BlendShapeReport      `json:"blend,omitempty"`
	Split      *sceneface.SplitShapeReport      `json:"split,omitempty"`
	Mirror     *sceneface.MirrorShapeReport     `json:"mirror,omitempty"`
	Prune      *sceneface.PruneShapeReport      `json:"prune,omitempty"`
	Rename     *sceneface.RenameShapeReport     `json:"rename,omitempty"`
	Normalize  *sceneface.NormalizeShapeReport  `json:"normalize,omitempty"`
	Corrective *sceneface.CorrectiveShapeReport `json:"corrective,omitempty"`
	Join       *sceneface.JoinShapeReport       `json:"join,omitempty"`
	Transfer   *sceneface.TransferShapeReport   `json:"transfer,omitempty"`
	Propagate  *shapePropagateReport            `json:"propagate,omitempty"`
	FromPose   *sceneface.FromPoseReport        `json:"fromPose,omitempty"`
	FromPoses  *sceneface.FromPosesReport       `json:"fromPoses,omitempty"`
	Compress   *scenecore6.MorphCompressReport  `json:"compress,omitempty"`
}

// shapePropagateReport is what kiln shape propagate carried: the body's morph targets it matched and, per outfit, the file it wrote, the transfer and the outfit's penetration of the body.
type shapePropagateReport struct {
	Names   []string                `json:"names"`
	Outfits []shapePropagatedOutfit `json:"outfits"`
}

type shapePropagatedOutfit struct {
	Input string `json:"input"`
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	sceneface.PropagateShapeReport
}

// jointRotationFlag parses repeatable -joint name=rx,ry,rz degree flags.
type jointRotationFlag []sceneface.JointRotation

func (j *jointRotationFlag) String() string {
	if j == nil || len(*j) == 0 {
		return ""
	}
	parts := make([]string, len(*j))
	for i, r := range *j {
		parts[i] = fmt.Sprintf("%s=%g,%g,%g", r.Name, r.DegXYZ[0], r.DegXYZ[1], r.DegXYZ[2])
	}
	return strings.Join(parts, " ")
}

func (j *jointRotationFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=rx,ry,rz in degrees, got %q", s)
	}
	parts := strings.Split(val, ",")
	if len(parts) != 3 {
		return fmt.Errorf("%s: want rx,ry,rz in degrees, got %q", name, val)
	}
	var deg [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s: want three finite numbers in degrees, got %q", name, val)
		}
		deg[i] = v
	}
	*j = append(*j, sceneface.JointRotation{Name: name, DegXYZ: deg})
	return nil
}

func defineShape(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		weights   string
		name      string
		bake      bool
		target    string
		suffixL   string
		suffixR   string
		falloff   float64
		mode      string
		drop      string
		threshold float64
		renameMap string
		scale     float64
		maxDelta  float64
		sculpt    string
		animSpec  string
		frame     int
		tSec      float64
		fps       int
		joints    jointRotationFlag
		froms     multiFlag
		names     string
		match     string
		tolerance float64
		normals   bool
		source    string
		shapes    string
		bindMax   float64
		outfits   string
		oDir      string
		clip      string
		poseTime  float64
		relTo     string
		shapeSet  string
		poseSrc   string
		strict    bool
		dropBones bool
		blendFrom string
		nrmTol    float64
		quantize  string
		factor    float64
		add       bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (default out/<name>-<op>.glb)")
	fs.StringVar(&weights, "weights", "", "mix: comma-separated `name=weight` pairs to blend (e.g. smile=0.6,browUp=0.4)")
	fs.StringVar(&name, "name", "", "mix, mirror, corrective, from-pose: output morph target `name` (from-pose default <clip>_<time>)")
	fs.BoolVar(&bake, "bake", false, "mix: bake blended morph deltas into the base mesh instead of adding a new morph target")
	fs.StringVar(&target, "target", "", "split, mirror: source morph target `name`; blend: morph target to change; normalize: optional comma-separated target names (empty affects all)")
	fs.StringVar(&shapeSet, "set", "arkit", "check, from-poses: shape `set` the names must match: arkit (ARKit's 52 blend shapes) or visemes (the 15 Oculus viseme_ shapes)")
	fs.StringVar(&blendFrom, "blend-from", "", "blend: morph target `name` blended into -target (Blender's Blend from Shape)")
	fs.Float64Var(&factor, "factor", 1, "blend: blend `factor`; how far -target moves toward -blend-from, or with -add how much of it is added (negative pushes away)")
	fs.BoolVar(&add, "add", false, "blend: add -factor times -blend-from's offset to -target instead of interpolating toward it")
	fs.StringVar(&suffixL, "suffix-l", "_L", "split: suffix for the +X (left) morph target `name`")
	fs.StringVar(&suffixR, "suffix-r", "_R", "split: suffix for the -X (right) morph target `name`")
	fs.Float64Var(&falloff, "falloff", 0, "split: half-width in `metres` of the smooth midline falloff band around X=0 (0 for a hard cut)")
	fs.StringVar(&mode, "mode", "cosine", "split: midline falloff curve `mode`: cosine or linear")
	fs.StringVar(&drop, "drop", "", "prune: comma-separated morph target `names` to remove")
	fs.Float64Var(&threshold, "threshold", 0, "prune: remove morph targets whose max vertex delta is <= `metres`")
	fs.StringVar(&renameMap, "map", "", "rename: comma-separated old=new target name `mappings`; from-poses: YAML file of set name: pose name entries for poses named differently from the set")
	fs.Float64Var(&scale, "scale", 1, "normalize: multiply morph target deltas by `factor`")
	fs.Float64Var(&maxDelta, "max-delta", 0, "normalize: clamp each vertex delta magnitude to at most `metres`")
	fs.StringVar(&sculpt, "sculpt", "", "corrective: sculpted target mesh `file` (.glb, .gltf, .obj or .stl) in posed world space")
	fs.StringVar(&animSpec, "anim", "", "corrective: embedded glTF animation clip `name` or animation YAML `file` to pose the rig")
	fs.IntVar(&frame, "frame", 0, "corrective: 1-based animation `frame` at -fps to pose the rig (excludes -t)")
	fs.Float64Var(&tSec, "t", 0, "corrective: animation time in `seconds` to pose the rig (excludes -frame)")
	fs.IntVar(&fps, "fps", 30, "corrective: frames per second `N` for -frame")
	fs.Var(&joints, "joint", "corrective: extra local Euler XYZ rotation `name=rx,ry,rz` in degrees applied to a joint; repeatable")
	fs.Var(&froms, "from", "join: deformed copy `file` of the model to join as a shape; repeatable")
	fs.StringVar(&names, "names", "", "join: comma-separated morph target `names`, one per -from (default each file's name); propagate: comma-separated name patterns, path.Match globs, of the body's morph targets to carry (default body_*)")
	fs.StringVar(&match, "match", "index", "join: vertex correspondence `mode`: index (same parts and vertex order) or position (nearest source vertex within -tolerance)")
	fs.Float64Var(&tolerance, "tolerance", scenecore2.DefaultMorphPositionTolerance, "join -match position: farthest a model vertex may lie from its source vertex; compress: most a decoded position delta may differ from the source, so shorter deltas are dropped, in `metres`")
	fs.Float64Var(&nrmTol, "normal-tolerance", scenecore2.DefaultMorphNormalTolerance, "compress: the same for normal and tangent deltas, in unit `lengths`")
	fs.StringVar(&quantize, "quantize", scenecore2.MorphDeltaFloat, "compress: smallest `type` deltas may take: float, int16 or int8 (KHR_mesh_quantization normalized integers, used where their rounding stays within the tolerance)")
	fs.BoolVar(&normals, "normals", false, "join: also write NORMAL deltas")
	fs.StringVar(&source, "source", "", "transfer: source mesh `file` whose morph targets are carried onto the model across topologies")
	fs.StringVar(&shapes, "shapes", "", "transfer: comma-separated source morph target `names` (default all)")
	fs.StringVar(&outfits, "to", "", "propagate: comma-separated outfit `models` (.glb, .gltf, .obj, .stl or *.scene.yaml) at the body's rest pose that receive the body's morph targets")
	fs.StringVar(&oDir, "o-dir", "out", "propagate: `directory` the outfits are written to, each as <name>.glb")
	fs.Float64Var(&bindMax, "bind-max-dist", 0, "transfer, propagate: leave model vertices farther than this many `metres` from the source unbound and unmoved (0 binds all)")
	fs.StringVar(&clip, "clip", "", "from-pose: embedded glTF animation `clip` to pose the rig with")
	fs.Float64Var(&poseTime, "time", 0, "from-pose: pose time in `seconds` on -clip")
	fs.StringVar(&relTo, "relative-to", "", "from-pose: `[clip@]seconds` of the pose the shape is relative to (default the rest pose; clip defaults to -clip)")
	fs.StringVar(&poseSrc, "poses", "", "from-poses: pose `source`: a pose library directory of *.pose.yaml files named after their poses, or an embedded clip[@marker,...] whose markers name the poses (without markers, its key times name the set's shapes in order)")
	fs.BoolVar(&strict, "strict", false, "from-poses: fail when a member of -set gets no shape")
	fs.BoolVar(&dropBones, "drop-bones", false, "from-poses: remove from the skin the posed joints the shapes fully replace, folding their weights into their parent joint, so morphs alone drive the face")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return usagef("shape takes an operation and a model file, got %d arguments", len(args))
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := shapeFlags[op]
		if !ok {
			return usagef("unknown shape operation %q (want list, check, mix, blend, split, mirror, prune, rename, normalize, corrective, join, transfer, propagate, from-pose, from-poses or compress)", op)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		for flagName := range set {
			if flagName == "json" {
				continue
			}
			if !slices.Contains(allowed, flagName) {
				return usagef("-%s is not used with shape %s", flagName, op)
			}
		}

		inputPath := args[1]
		doc := shapeResult{
			result: result{Version: jsonVersion, Command: "shape"},
			Op:     op,
			Input:  inputPath,
		}

		if op != shapeOpList && op != shapeOpCheck && op != shapeOpPropagate {
			if out == "" {
				stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
				out = filepath.Join("out", stem+"-"+op+".glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb", out)
			}
		}

		// Validate op-specific flags before loading the model.
		var (
			mixWeights  []sceneface.ShapeWeight
			dropNames   []string
			renames     []sceneface.ShapeRename
			normNames   []string
			joinNames   []string
			xferNames   []string
			relPose     *sceneface.ShapePose
			poseLib     []sceneface.NamedPose
			poseClip    string
			poseMarkers []string
			poseMap     map[string]string
			outfitPaths []string
			namePats    []string
		)
		switch op {
		case shapeOpMix:
			var err error
			mixWeights, err = parseShapeWeights(weights)
			if err != nil {
				return usagef("-weights: %v", err)
			}
			if bake && name != "" {
				return usagef("-bake cannot be combined with -name")
			}
			if !bake && name == "" {
				return usagef("shape mix requires -name <new> or -bake")
			}
		case shapeOpCheck, shapeOpFromPoses:
			if _, ok := sceneface.ShapeSetNames(shapeSet); !ok {
				return usagef("-set must be arkit or visemes, got %q", shapeSet)
			}
			if op == shapeOpFromPoses {
				if strings.TrimSpace(poseSrc) == "" {
					return usagef("shape from-poses requires -poses <dir|clip[@marker,...]>")
				}
				var err error
				if fi, serr := os.Stat(poseSrc); serr == nil && fi.IsDir() {
					if poseLib, err = sceneface.LoadPoseLibrary(poseSrc); err != nil {
						return usagef("-poses: %v", err)
					}
				} else {
					c, ms, hasMarkers := strings.Cut(poseSrc, "@")
					poseClip = strings.TrimSpace(c)
					if hasMarkers {
						if poseMarkers, err = parseListFlag("-poses markers", ms); err != nil {
							return err
						}
					}
				}
				if set["map"] {
					data, err := os.ReadFile(renameMap)
					if err != nil {
						return usagef("-map: %v", err)
					}
					var raw map[string]string
					if err := yaml.Unmarshal(data, &raw); err != nil {
						return usagef("-map %s: want set name: pose name entries: %v", renameMap, err)
					}
					if poseMap, err = sceneface.ResolvePoseMap(shapeSet, raw); err != nil {
						return usagef("-map %s: %v", renameMap, err)
					}
				}
			}
		case shapeOpBlend:
			if strings.TrimSpace(target) == "" || strings.TrimSpace(blendFrom) == "" {
				return usagef("shape blend requires -target <name> and -blend-from <name>")
			}
			if target == blendFrom {
				return usagef("-blend-from %q is -target itself", blendFrom)
			}
			if math.IsNaN(factor) || math.IsInf(factor, 0) {
				return usagef("-factor must be finite, got %v", factor)
			}
		case shapeOpSplit:
			if strings.TrimSpace(target) == "" {
				return usagef("shape split requires -target <name>")
			}
			if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
				return usagef("-falloff must be finite and nonnegative, got %v", falloff)
			}
			mode = strings.ToLower(strings.TrimSpace(mode))
			if mode != "cosine" && mode != "linear" {
				return usagef("-mode must be cosine or linear, got %q", mode)
			}
		case shapeOpMirror:
			if strings.TrimSpace(target) == "" {
				return usagef("shape mirror requires -target <name>")
			}
			if strings.TrimSpace(name) == "" {
				return usagef("shape mirror requires -name <out>")
			}
		case shapeOpPrune:
			var err error
			if strings.TrimSpace(drop) != "" {
				dropNames, err = parseListFlag("-drop", drop)
				if err != nil {
					return err
				}
			}
			if len(dropNames) == 0 && !set["threshold"] {
				return usagef("shape prune requires -drop and/or -threshold")
			}
			if set["threshold"] && (math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0) {
				return usagef("-threshold must be finite and nonnegative, got %v", threshold)
			}
		case shapeOpRename:
			var err error
			renames, err = parseShapeRenames(renameMap)
			if err != nil {
				return usagef("-map: %v", err)
			}
		case shapeOpNormalize:
			var err error
			if strings.TrimSpace(target) != "" {
				normNames, err = parseListFlag("-target", target)
				if err != nil {
					return err
				}
			}
			if !set["scale"] && !set["max-delta"] {
				return usagef("shape normalize requires -scale and/or -max-delta")
			}
			if set["scale"] && (math.IsNaN(scale) || math.IsInf(scale, 0)) {
				return usagef("-scale must be finite, got %v", scale)
			}
			if set["max-delta"] && (math.IsNaN(maxDelta) || math.IsInf(maxDelta, 0) || maxDelta <= 0) {
				return usagef("-max-delta must be finite and > 0, got %v", maxDelta)
			}
		case shapeOpCorrective:
			if strings.TrimSpace(sculpt) == "" {
				return usagef("shape corrective requires -sculpt <file>")
			}
			if strings.TrimSpace(name) == "" {
				return usagef("shape corrective requires -name <out>")
			}
			if set["frame"] && set["t"] {
				return usagef("-frame and -t cannot be combined")
			}
			if (set["frame"] || set["t"]) && strings.TrimSpace(animSpec) == "" {
				return usagef("-frame and -t require -anim")
			}
			if set["frame"] && frame < 1 {
				return usagef("-frame must be >= 1, got %d", frame)
			}
			if set["t"] && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
				return usagef("-t must be finite and >= 0, got %v", tSec)
			}
			if fps < 1 {
				return usagef("-fps must be >= 1, got %d", fps)
			}
		case shapeOpJoin:
			if len(froms) == 0 {
				return usagef("shape join requires -from <file>")
			}
			if set["names"] {
				var err error
				if joinNames, err = parseListFlag("-names", names); err != nil {
					return err
				}
			} else {
				for _, f := range froms {
					joinNames = append(joinNames, strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)))
				}
			}
			if len(joinNames) != len(froms) {
				return usagef("-names gives %d distinct names for %d -from files", len(joinNames), len(froms))
			}
			for i, n := range joinNames {
				if slices.Contains(joinNames[:i], n) {
					return usagef("-from %s and an earlier -from are both named %q; set -names", froms[i], n)
				}
			}
			if match != "index" && match != "position" {
				return usagef("-match must be index or position, got %q", match)
			}
			if set["tolerance"] && match != "position" {
				return usagef("-tolerance applies only with -match position")
			}
			if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 {
				return usagef("-tolerance must be finite and >= 0, got %v", tolerance)
			}
		case shapeOpTransfer:
			if strings.TrimSpace(source) == "" {
				return usagef("shape transfer requires -source <file>")
			}
			if strings.TrimSpace(shapes) != "" {
				var err error
				if xferNames, err = parseListFlag("-shapes", shapes); err != nil {
					return err
				}
			}
			if math.IsNaN(bindMax) || math.IsInf(bindMax, 0) || bindMax < 0 {
				return usagef("-bind-max-dist must be finite and >= 0, got %v", bindMax)
			}
		case shapeOpPropagate:
			if strings.TrimSpace(outfits) == "" {
				return usagef("shape propagate requires -to <outfit.glb>[,<outfit.glb>...]")
			}
			var err error
			if outfitPaths, err = parseListFlag("-to", outfits); err != nil {
				return err
			}
			if strings.TrimSpace(names) == "" {
				names = "body_*"
			}
			if namePats, err = parseListFlag("-names", names); err != nil {
				return err
			}
			for _, pat := range namePats {
				if _, err := path.Match(pat, ""); err != nil {
					return usagef("-names %q: %v", pat, err)
				}
			}
			if math.IsNaN(bindMax) || math.IsInf(bindMax, 0) || bindMax < 0 {
				return usagef("-bind-max-dist must be finite and >= 0, got %v", bindMax)
			}
			if strings.TrimSpace(oDir) == "" {
				return usagef("-o-dir must name a directory")
			}
		case shapeOpCompress:
			if strings.ToLower(filepath.Ext(inputPath)) != ".glb" {
				return usagef("shape compress rewrites a .glb, not %s", inputPath)
			}
			if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 {
				return usagef("-tolerance must be finite and >= 0, got %v", tolerance)
			}
			if math.IsNaN(nrmTol) || math.IsInf(nrmTol, 0) || nrmTol < 0 {
				return usagef("-normal-tolerance must be finite and >= 0, got %v", nrmTol)
			}
			if !slices.Contains([]string{scenecore2.MorphDeltaFloat, scenecore2.MorphDeltaInt16, scenecore2.MorphDeltaInt8}, quantize) {
				return usagef("-quantize must be float, int16 or int8, got %q", quantize)
			}
		case shapeOpFromPose:
			if strings.TrimSpace(clip) == "" {
				return usagef("shape from-pose requires -clip <name>")
			}
			if math.IsNaN(poseTime) || math.IsInf(poseTime, 0) || poseTime < 0 {
				return usagef("-time must be finite and >= 0, got %v", poseTime)
			}
			if strings.TrimSpace(name) == "" {
				name = fmt.Sprintf("%s_%g", clip, poseTime)
			}
			if set["relative-to"] {
				rc, rt, ok := strings.Cut(relTo, "@")
				if !ok {
					rc, rt = clip, relTo
				}
				v, err := strconv.ParseFloat(strings.TrimSpace(rt), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || strings.TrimSpace(rc) == "" {
					return usagef("-relative-to wants [clip@]seconds with seconds >= 0, got %q", relTo)
				}
				relPose = &sceneface.ShapePose{Clip: strings.TrimSpace(rc), Time: v}
			}
		}

		if op == shapeOpCompress {
			return a.compressShapes(&doc, asJSON, inputPath, out, scenecore2.MorphCompressOptions{PositionTolerance: tolerance, NormalTolerance: nrmTol, Quantize: quantize})
		}

		sc, ds, err := loadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		if op == shapeOpPropagate {
			return a.propagateShapes(&doc, asJSON, sc.Built, inputPath, outfitPaths, namePats, bindMax, oDir)
		}

		switch op {
		case shapeOpList:
			shapes := sceneface.ListMorphShapes(sc.Built)
			doc.Shapes = shapes
			if !asJSON {
				if len(shapes) == 0 {
					fmt.Fprintln(a.stdout, "no morph targets")
				} else {
					tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
					fmt.Fprintln(tw, "NAME\tVERTICES\tMAX_DELTA\tDELTA_BOUNDS")
					for _, s := range shapes {
						fmt.Fprintf(tw, "%s\t%d\t%.6g\t[%.6g,%.6g,%.6g]..[%.6g,%.6g,%.6g]\n",
							s.Name, s.Vertices, s.MaxDelta,
							s.DeltaMin[0], s.DeltaMin[1], s.DeltaMin[2],
							s.DeltaMax[0], s.DeltaMax[1], s.DeltaMax[2])
					}
					_ = tw.Flush()
				}
			}
			return a.finish(asJSON, &doc, &doc.result)

		case shapeOpCheck:
			rep, err := sceneface.CheckShapeSet(sc.Built, shapeSet)
			if err != nil {
				return err
			}
			doc.Check = &rep
			doc.Diagnostics = append(doc.Diagnostics, shapeSetDiagnostics(inputPath, rep)...)
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s: %d/%d present, %d misnamed, %d missing, %d extra\n", rep.Set, len(rep.Present), rep.Expected, len(rep.Misnamed), len(rep.Missing), len(rep.Extra))
			}
			return a.finish(asJSON, &doc, &doc.result)

		case shapeOpBlend:
			rep, err := sceneface.BlendFromShape(sc.Built, target, sceneface.BlendShapeOptions{From: blendFrom, Factor: factor, Add: add})
			if err != nil {
				return usagef("shape blend: %v", err)
			}
			doc.Blend = &rep
			if len(rep.Skipped) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeShapeBlendSkipped, Stage: diag.StageMesh, File: inputPath,
					Message: fmt.Sprintf("left %q unchanged on %s, which have no %q", target, strings.Join(rep.Skipped, ", "), blendFrom),
					Fix:     fmt.Sprintf("add %q to those meshes, for example with kiln shape transfer, to blend them too", blendFrom),
				})
			}

		case shapeOpMix:
			rep, err := sceneface.MixMorphShapes(sc.Built, mixWeights, sceneface.MixShapeOptions{
				Name: name,
				Bake: bake,
			})
			if err != nil {
				return err
			}
			doc.Mix = &rep

		case shapeOpSplit:
			rep, err := sceneface.SplitMorphShape(sc.Built, target, sceneface.SplitShapeOptions{
				SuffixL: suffixL,
				SuffixR: suffixR,
				Falloff: falloff,
				Mode:    mode,
			})
			if err != nil {
				return err
			}
			doc.Split = &rep

		case shapeOpMirror:
			rep, err := sceneface.MirrorMorphShape(sc.Built, target, name)
			if err != nil {
				return err
			}
			doc.Mirror = &rep

		case shapeOpPrune:
			rep, err := sceneface.PruneMorphShapes(sc.Built, sceneface.PruneShapeOptions{
				Drop:         dropNames,
				UseThreshold: set["threshold"],
				Threshold:    threshold,
			})
			if err != nil {
				return err
			}
			doc.Prune = &rep

		case shapeOpRename:
			rep, err := sceneface.RenameMorphShapes(sc.Built, renames)
			if err != nil {
				return err
			}
			doc.Rename = &rep

		case shapeOpNormalize:
			rep, err := sceneface.NormalizeMorphShapes(sc.Built, sceneface.NormalizeShapeOptions{
				Targets:  normNames,
				HasScale: set["scale"],
				Scale:    scale,
				MaxDelta: maxDelta,
			})
			if err != nil {
				return err
			}
			doc.Normalize = &rep

		case shapeOpCorrective:
			sculptSc, sds, err := loadMeshInput(sculpt)
			if err != nil && sculptSc == nil {
				return fmt.Errorf("-sculpt %s: %w", sculpt, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || sculptSc == nil || sculptSc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}

			restore := scenecore5.SnapshotNodeLocals(sc.Built)
			var animClip *animimport.Clip
			if animSpec != "" {
				if dur, ok := scenecore5.GLTFClipDuration(sc.Built, animSpec); ok {
					poseT := 0.0
					switch {
					case set["frame"]:
						poseT = float64(frame-1) / float64(fps)
					case set["t"]:
						poseT = tSec
					}
					if poseT > dur+1e-6 {
						restore()
						return usagef("pose time %g s is past the end of embedded clip %q (%g s)", poseT, animSpec, dur)
					}
					if _, err := scenecore5.PoseGLTFClip(sc.Built, animSpec, min(poseT, dur)); err != nil {
						restore()
						return err
					}
				} else {
					clip, ads, err := animimport.Load(animSpec, sc, animimport.Options{FPS: fps})
					if err != nil {
						restore()
						return err
					}
					doc.Diagnostics = append(doc.Diagnostics, ads...)
					if diag.HasErrors(ads) || clip == nil {
						restore()
						return a.finish(asJSON, &doc, &doc.result)
					}
					var poseDur time.Duration
					switch {
					case set["frame"]:
						if frame > clip.Frames {
							restore()
							return usagef("-frame %d is past the last frame of %s, which has %d at -fps %d", frame, animSpec, clip.Frames, fps)
						}
						poseDur = clip.Time(frame)
					case set["t"]:
						if tSec > clip.Length().Seconds() {
							restore()
							return usagef("-t %v is past the end of %s, which is %v long", tSec, animSpec, clip.Length())
						}
						poseDur = min(time.Duration(math.Round(tSec*float64(time.Second))), clip.Length())
					}
					clip.Pose(poseDur)
					animClip = clip
				}
			}
			if len(joints) > 0 {
				if err := sceneface.ApplyJointRotations(sc.Built, joints); err != nil {
					if animClip != nil {
						animClip.Reset()
					}
					restore()
					return err
				}
			}

			rep, err := sceneface.AddCorrectiveShape(sc.Built, sculptSc.Built, name)
			if animClip != nil {
				animClip.Reset()
			}
			restore()
			if err != nil {
				return err
			}
			doc.Corrective = &rep

		case shapeOpJoin:
			var srcs []*scenemodel.Built
			for _, f := range froms {
				ssc, sds, err := loadMeshInput(f)
				if err != nil && ssc == nil {
					return fmt.Errorf("-from %s: %w", f, err)
				}
				doc.Diagnostics = append(doc.Diagnostics, sds...)
				if diag.HasErrors(sds) || ssc == nil || ssc.Built == nil {
					return a.finish(asJSON, &doc, &doc.result)
				}
				srcs = append(srcs, ssc.Built)
			}
			rep, err := sceneface.JoinMorphShapes(sc.Built, srcs, sceneface.JoinShapeOptions{
				Names:         joinNames,
				MatchPosition: match == "position",
				Tolerance:     tolerance,
				Normals:       normals,
			})
			if err != nil {
				return usagef("shape join: %v", err)
			}
			doc.Join = &rep

		case shapeOpTransfer:
			ssc, sds, err := loadMeshInput(source)
			if err != nil && ssc == nil {
				return fmt.Errorf("-source %s: %w", source, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || ssc == nil || ssc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if len(xferNames) > 0 {
				var have []string
				for _, s := range sceneface.ListMorphShapes(ssc.Built) {
					have = append(have, s.Name)
				}
				for _, n := range xferNames {
					if !slices.Contains(have, n) {
						return usagef("-shapes: the source has no morph target %q (it has %s)", n, strings.Join(have, ", "))
					}
				}
			}
			rep, err := sceneface.TransferMorphShapes(sc.Built, ssc.Built, sceneface.TransferShapeOptions{Shapes: xferNames, BindMaxDist: bindMax})
			if err != nil {
				return err
			}
			doc.Transfer = &rep

		case shapeOpFromPose:
			poses := []sceneface.ShapePose{{Clip: clip, Time: poseTime}}
			if relPose != nil {
				poses = append(poses, *relPose)
			}
			for _, ps := range poses {
				dur, ok := scenecore5.GLTFClipDuration(sc.Built, ps.Clip)
				if !ok {
					return usagef("the model has no embedded clip %q", ps.Clip)
				}
				if ps.Time > dur+1e-6 {
					return usagef("time %g s is past the end of clip %q (%g s)", ps.Time, ps.Clip, dur)
				}
			}
			rep, err := sceneface.ShapeFromPose(sc.Built, name, sceneface.ShapePose{Clip: clip, Time: poseTime}, relPose)
			if err != nil {
				return err
			}
			doc.FromPose = &rep

		case shapeOpFromPoses:
			poses := poseLib
			if poses == nil {
				var err error
				if poses, err = sceneface.ClipPoses(sc.Built, poseClip, poseMarkers, shapeSet); err != nil {
					return usagef("-poses: %v", err)
				}
			}
			rep, err := sceneface.ShapesFromPoses(sc.Built, poses, sceneface.FromPosesOptions{Set: shapeSet, Map: poseMap, DropBones: dropBones})
			if err != nil {
				return usagef("shape from-poses: %v", err)
			}
			doc.FromPoses = &rep
			doc.Diagnostics = append(doc.Diagnostics, fromPosesDiagnostics(inputPath, rep, strict)...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		// Preserve embedded animations when writing the output GLB.
		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}
		if doc.FromPoses != nil {
			modelAnims = doc.FromPoses.ExportAnims(modelAnims)
		}
		sceneface.PadMorphWeightChannels(sc.Built, modelAnims)
		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			switch op {
			case shapeOpMix:
				if doc.Mix.Baked {
					fmt.Fprintf(a.stdout, "%s (baked %d vertices, max delta %.6g, %d bytes)\n", out, doc.Mix.Vertices, doc.Mix.MaxDelta, doc.Bytes)
				} else {
					fmt.Fprintf(a.stdout, "%s (mixed %q, %d vertices, max delta %.6g, %d bytes)\n", out, doc.Mix.Name, doc.Mix.Vertices, doc.Mix.MaxDelta, doc.Bytes)
				}
			case shapeOpBlend:
				fmt.Fprintf(a.stdout, "%s (blended %q into %q at %g, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.Blend.From, doc.Blend.Target, doc.Blend.Factor, doc.Blend.Vertices, doc.Blend.MaxDelta, doc.Bytes)
			case shapeOpSplit:
				fmt.Fprintf(a.stdout, "%s (split %q -> %q [%d verts], %q [%d verts], %d bytes)\n",
					out, doc.Split.Source, doc.Split.Left, doc.Split.LeftVertices, doc.Split.Right, doc.Split.RightVertices, doc.Bytes)
			case shapeOpMirror:
				fmt.Fprintf(a.stdout, "%s (mirrored %q -> %q, %d vertices, max match %.6g, %d bytes)\n",
					out, doc.Mirror.Source, doc.Mirror.Name, doc.Mirror.Vertices, doc.Mirror.MaxMatchDist, doc.Bytes)
			case shapeOpPrune:
				fmt.Fprintf(a.stdout, "%s (removed %d, kept %d, %d bytes)\n", out, len(doc.Prune.Removed), doc.Prune.Kept, doc.Bytes)
			case shapeOpRename:
				fmt.Fprintf(a.stdout, "%s (renamed %d targets, %d bytes)\n", out, len(doc.Rename.Renamed), doc.Bytes)
			case shapeOpNormalize:
				fmt.Fprintf(a.stdout, "%s (normalized %d targets, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.Normalize.Targets, doc.Normalize.Vertices, doc.Normalize.MaxDelta, doc.Bytes)
			case shapeOpCorrective:
				fmt.Fprintf(a.stdout, "%s (corrective %q, %d vertices, max posed %.6g, max bind %.6g, %d bytes)\n",
					out, doc.Corrective.Name, doc.Corrective.Vertices, doc.Corrective.MaxPosedDelta, doc.Corrective.MaxBindDelta, doc.Bytes)
			case shapeOpJoin:
				for _, s := range doc.Join.Shapes {
					fmt.Fprintf(a.stdout, "joined %q (%d vertices, max delta %.6g)\n", s.Name, s.Vertices, s.MaxDelta)
				}
				fmt.Fprintf(a.stdout, "%s (%d shapes, %d bytes)\n", out, len(doc.Join.Shapes), doc.Bytes)
			case shapeOpTransfer:
				for _, s := range doc.Transfer.Shapes {
					fmt.Fprintf(a.stdout, "transferred %q (%d vertices, max delta %.6g, mean %.6g)\n", s.Name, s.Vertices, s.MaxDelta, s.MeanDelta)
				}
				fmt.Fprintf(a.stdout, "%s (bound %d/%d, unbound %d, %d bytes)\n", out, doc.Transfer.BoundVertices, doc.Transfer.Vertices, doc.Transfer.UnboundVertices, doc.Bytes)
			case shapeOpFromPose:
				fmt.Fprintf(a.stdout, "%s (shape %q from %s at %g s, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.FromPose.Name, doc.FromPose.Pose.Clip, doc.FromPose.Pose.Time, doc.FromPose.Vertices, doc.FromPose.MaxDelta, doc.Bytes)
			case shapeOpFromPoses:
				fp := doc.FromPoses
				for _, s := range fp.Shapes {
					fmt.Fprintf(a.stdout, "baked %q from pose %q (%d vertices, max delta %.6g)\n", s.Name, s.Pose, s.Vertices, s.MaxDelta)
				}
				if len(fp.DroppedJoints) > 0 {
					fmt.Fprintf(a.stdout, "dropped joints %s\n", strings.Join(fp.DroppedJoints, ", "))
				}
				fmt.Fprintf(a.stdout, "%s (%d/%d %s shapes, %d missing, %d bytes)\n", out, len(fp.Shapes), fp.Expected, fp.Set, len(fp.Missing), doc.Bytes)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func parseShapeWeights(s string) ([]sceneface.ShapeWeight, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("requires at least one name=weight pair")
	}
	var out []sceneface.ShapeWeight
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		name, val, ok := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("want name=weight, got %q", part)
		}
		w, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil, fmt.Errorf("%s: want finite weight, got %q", name, val)
		}
		out = append(out, sceneface.ShapeWeight{Name: name, Weight: w})
	}
	return out, nil
}

func parseShapeRenames(s string) ([]sceneface.ShapeRename, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("requires at least one old=new pair")
	}
	var out []sceneface.ShapeRename
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		oldName, newName, ok := strings.Cut(part, "=")
		oldName = strings.TrimSpace(oldName)
		newName = strings.TrimSpace(newName)
		if !ok || oldName == "" || newName == "" {
			return nil, fmt.Errorf("want old=new, got %q", part)
		}
		out = append(out, sceneface.ShapeRename{Old: oldName, New: newName})
	}
	return out, nil
}

// shapeSetDiagnostics reports as errors the set names a checked model lacks or spells differently, so a gate on kiln shape check fails until the face binds by name.
func shapeSetDiagnostics(file string, rep sceneface.ShapeSetReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if len(rep.Misnamed) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error, Code: diag.CodeShapeSetMisnamed, Stage: diag.StageInspect, File: file,
			Message: fmt.Sprintf("%d morph targets are named differently from the %s set", len(rep.Misnamed), rep.Set),
			Fix:     fmt.Sprintf("kiln shape rename -map '%s' %s", rep.Map, file),
		})
	}
	if len(rep.Missing) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error, Code: diag.CodeShapeSetMissing, Stage: diag.StageInspect, File: file,
			Message: fmt.Sprintf("%d of the %d %s shapes are missing: %s", len(rep.Missing), rep.Expected, rep.Set, strings.Join(rep.Missing, ", ")),
			Fix:     "author them, carry them from another face with kiln shape transfer, or start from kiln mesh -add-shapes " + rep.Set,
		})
	}
	return ds
}

// fromPosesDiagnostics reports the set members kiln shape from-poses baked no shape for, as errors under -strict, and the poses that name no member.
func fromPosesDiagnostics(file string, rep sceneface.FromPosesReport, strict bool) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if len(rep.Missing) > 0 {
		sev := diag.Warning
		if strict {
			sev = diag.Error
		}
		msg := fmt.Sprintf("%d of the %d %s shapes have no pose: %s", len(rep.Missing), rep.Expected, rep.Set, strings.Join(rep.Missing, ", "))
		if len(rep.Still) > 0 {
			msg += fmt.Sprintf("; poses %s move no vertex", strings.Join(rep.Still, ", "))
		}
		ds = append(ds, diag.Diagnostic{
			Severity: sev, Code: diag.CodeShapeSetMissing, Stage: diag.StageInspect, File: file,
			Message: msg,
			Fix:     "add a pose for each, or map differently named poses to them with -map",
		})
	}
	if len(rep.Unused) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeShapePoseUnused, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("%d poses name no %s shape: %s", len(rep.Unused), rep.Set, strings.Join(rep.Unused, ", ")),
			Fix:     "rename them after the set's shapes, or map them with -map",
		})
	}
	return ds
}

// compressShapes rewrites the morph targets of the .glb at inputPath as sparse, optionally quantized, accessors and writes the result to out, leaving everything else in the file as it was.
func (a *app) compressShapes(doc *shapeResult, asJSON bool, inputPath, out string, opts scenecore2.MorphCompressOptions) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	outBytes, rep, err := scenecore8.CompressMorphTargetsGLB(data, opts)
	if err != nil {
		return err
	}
	doc.Compress = &rep
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return err
	}
	doc.File = out
	doc.Bytes = len(outBytes)
	if !asJSON {
		for _, t := range rep.Targets {
			var parts []string
			for _, at := range t.Attributes {
				layout := "sparse"
				if at.Dense {
					layout = "dense"
				}
				parts = append(parts, fmt.Sprintf("%s %s %s max error %.3g", at.Semantic, layout, at.Type, at.MaxError))
			}
			fmt.Fprintf(a.stdout, "%s/%s: %d/%d vertices moved, %d -> %d bytes, %s\n", t.Mesh, t.Name, t.Moved, t.Vertices, t.BytesBefore, t.BytesAfter, strings.Join(parts, ", "))
		}
		for _, s := range rep.Skipped {
			fmt.Fprintf(a.stdout, "skipped %s\n", s)
		}
		fmt.Fprintf(a.stdout, "%s (%d targets, %d -> %d bytes)\n", out, len(rep.Targets), rep.BytesBefore, rep.BytesAfter)
	}
	return a.finish(asJSON, doc, &doc.result)
}
