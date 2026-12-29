package cliassemble3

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

var ShapeCommand = &cliassemble2.Command{
	Name:    "shape",
	Args:    "list|check|mix|blend|split|mirror|prune|rename|normalize|corrective|join|transfer|propagate|from-pose|from-poses|compress <model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Inspect, check against the ARKit or viseme set, mix, blend, bake, split, mirror, prune, rename, normalize and author pose-space corrective morph targets (shape keys) on a GLB, join deformed copies as shapes, transfer shapes across topologies, propagate body sliders to outfits, save a pose as a shape, bake a pose library into the ARKit or viseme set and store morph deltas as sparse, optionally quantized, accessors",
	Define:  defineShape,
}

func defineShape(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		weights   string
		name      string
		bake      bool
		strip     bool
		keepOld   bool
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
		joints    climesh.JointRotationFlag
		froms     clicore.MultiFlag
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
	fs.StringVar(&name, "name", "", "mix, mirror, corrective, from-pose: output morph target `name` (from-pose default <clip>_<t>)")
	fs.BoolVar(&bake, "bake", false, "mix: bake blended morph deltas into the base mesh instead of adding a new morph target")
	fs.BoolVar(&strip, "strip-targets", false, "mix -bake: remove every morph target after baking, leaving a static mesh")
	fs.StringVar(&target, "target", "", "split, mirror: source morph target `name`; blend: morph target to change; normalize: optional comma-separated target names (empty affects all)")
	fs.StringVar(&shapeSet, "set", "arkit", "check, from-poses: shape `set` the names must match: arkit (ARKit's 52 blend shapes) or visemes (the 15 Oculus viseme_ shapes), which kiln mesh -add-shapes generates; check also takes none, to audit only the deltas")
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
	fs.Float64Var(&scale, "scale", 1, "normalize: multiply morph target deltas by `factor`; join: multiply the joined shapes' deltas")
	fs.Float64Var(&maxDelta, "max-delta", 0, "normalize: clamp each vertex delta magnitude to at most `metres`")
	fs.StringVar(&sculpt, "sculpt", "", "corrective: sculpted target mesh `file` ("+clicore.ModelArgExts+") in posed world space")
	fs.StringVar(&animSpec, "anim", "", "corrective: animation YAML `file` to pose the rig (an embedded clip is -clip)")
	fs.IntVar(&frame, "frame", 0, "corrective: 1-based animation `frame` at -fps to pose the rig (excludes -t)")
	fs.Float64Var(&tSec, "t", 0, "corrective, from-pose: pose time in `seconds` on -clip or -anim (corrective: excludes -frame)")
	fs.IntVar(&fps, "fps", 30, "corrective: frames per second `N` for -frame")
	fs.Var(&joints, "joint", "corrective: extra local Euler XYZ rotation `name=rx,ry,rz` in degrees applied to a joint; repeatable")
	fs.Var(&froms, "from", "join: deformed copy `file` of the model to join as a shape; repeatable")
	fs.StringVar(&names, "names", "", "join: comma-separated morph target `names`, one per -from (default each file's name); propagate: comma-separated name patterns, path.Match globs, of the body's morph targets to carry (default body_*)")
	fs.StringVar(&match, "match", "index", "join: vertex correspondence `mode`: index (same parts and vertex order) or position (nearest source vertex within -tolerance)")
	fs.Float64Var(&tolerance, "tolerance", scenecore2.DefaultMorphPositionTolerance, "join -match position: farthest a model vertex may lie from its source vertex; compress: most a decoded position delta may differ from the source, so shorter deltas are dropped, in `metres`")
	fs.Float64Var(&nrmTol, "normal-tolerance", scenecore2.DefaultMorphNormalTolerance, "compress: the same for normal and tangent deltas, in unit `lengths`")
	fs.StringVar(&quantize, "quantize", scenecore2.MorphDeltaFloat, "compress: smallest `type` deltas may take: float, int16 or int8 (KHR_mesh_quantization normalized integers, used where their rounding stays within the tolerance)")
	fs.BoolVar(&normals, "normals", false, "join: also write NORMAL deltas")
	fs.BoolVar(&keepOld, "keep-existing", true, "join: keep the morph targets the model already has")
	fs.StringVar(&source, "source", "", "transfer: source mesh `file` whose morph targets are carried onto the model across topologies")
	fs.StringVar(&shapes, "shapes", "", "transfer: comma-separated source morph target `names` (default all)")
	fs.StringVar(&outfits, "to", "", "propagate: comma-separated outfit `models` ("+clicore.ModelArgExts+" or *.scene.yaml) at the body's rest pose that receive the body's morph targets")
	fs.StringVar(&oDir, "o-dir", "out", "propagate: `directory` the outfits are written to, each as <name>.glb")
	fs.Float64Var(&bindMax, "bind-max-dist", 0, "transfer, propagate: leave model vertices farther than this many `metres` from the source unbound and unmoved (0 binds all)")
	fs.StringVar(&clip, "clip", "", "corrective, from-pose: embedded glTF animation `clip`, a name or 0-based index, to pose the rig with")
	fs.StringVar(&relTo, "relative-to", "", "from-pose: `[clip@]seconds` of the pose the shape is relative to (default the rest pose; clip defaults to -clip)")
	fs.StringVar(&poseSrc, "poses", "", "from-poses: pose `source`: a pose library directory of *.pose.yaml files named after their poses, or an embedded clip[@marker,...] whose markers name the poses (without markers, its key times name the set's shapes in order)")
	fs.BoolVar(&strict, "strict", false, "from-poses: fail when a member of -set gets no shape")
	fs.BoolVar(&dropBones, "drop-bones", false, "from-poses: remove from the skin the posed joints the shapes fully replace, folding their weights into their parent joint, so morphs alone drive the face")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("shape takes an operation and a model file, got %d arguments", len(args))
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := climesh.ShapeFlags[op]
		if !ok {
			return clicore.Usagef("unknown shape operation %q (want list, check, mix, blend, split, mirror, prune, rename, normalize, corrective, join, transfer, propagate, from-pose, from-poses or compress)", op)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		for flagName := range set {
			if flagName == "json" {
				continue
			}
			if !slices.Contains(allowed, flagName) {
				return clicore.Usagef("-%s is not used with shape %s", flagName, op)
			}
		}

		inputPath := args[1]
		doc := climesh.ShapeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "shape"},
			Op:         op,
			Input:      inputPath,
		}

		if op != climesh.ShapeOpList && op != climesh.ShapeOpCheck && op != climesh.ShapeOpPropagate {
			if out == "" {
				stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
				out = filepath.Join("out", stem+"-"+op+".glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o %q must end with .glb", out)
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
		case climesh.ShapeOpMix:
			var err error
			mixWeights, err = climesh.ParseShapeWeights(weights)
			if err != nil {
				return clicore.Usagef("-weights: %v", err)
			}
			if bake && name != "" {
				return clicore.Usagef("-bake cannot be combined with -name")
			}
			if !bake && name == "" {
				return clicore.Usagef("shape mix requires -name <new> or -bake")
			}
			if strip && !bake {
				return clicore.Usagef("-strip-targets needs -bake")
			}
		case climesh.ShapeOpCheck, climesh.ShapeOpFromPoses:
			if _, ok := sceneface.ShapeSetNames(shapeSet); !ok && (op != climesh.ShapeOpCheck || shapeSet != "none") {
				if op == climesh.ShapeOpCheck {
					return clicore.Usagef("-set must be arkit, visemes or none, got %q", shapeSet)
				}
				return clicore.Usagef("-set must be arkit or visemes, got %q", shapeSet)
			}
			if op == climesh.ShapeOpFromPoses {
				if strings.TrimSpace(poseSrc) == "" {
					return clicore.Usagef("shape from-poses requires -poses <dir|clip[@marker,...]>")
				}
				var err error
				if fi, serr := os.Stat(poseSrc); serr == nil && fi.IsDir() {
					if poseLib, err = sceneface.LoadPoseLibrary(poseSrc); err != nil {
						return clicore.Usagef("-poses: %v", err)
					}
				} else {
					c, ms, hasMarkers := strings.Cut(poseSrc, "@")
					poseClip = strings.TrimSpace(c)
					if hasMarkers {
						if poseMarkers, err = climesh.ParseListFlag("-poses markers", ms); err != nil {
							return err
						}
					}
				}
				if set["map"] {
					data, err := os.ReadFile(renameMap)
					if err != nil {
						return clicore.Usagef("-map: %v", err)
					}
					var raw map[string]string
					if err := yaml.Unmarshal(data, &raw); err != nil {
						return clicore.Usagef("-map %s: want set name: pose name entries: %v", renameMap, err)
					}
					if poseMap, err = sceneface.ResolvePoseMap(shapeSet, raw); err != nil {
						return clicore.Usagef("-map %s: %v", renameMap, err)
					}
				}
			}
		case climesh.ShapeOpBlend:
			if strings.TrimSpace(target) == "" || strings.TrimSpace(blendFrom) == "" {
				return clicore.Usagef("shape blend requires -target <name> and -blend-from <name>")
			}
			if target == blendFrom {
				return clicore.Usagef("-blend-from %q is -target itself", blendFrom)
			}
			if math.IsNaN(factor) || math.IsInf(factor, 0) {
				return clicore.Usagef("-factor must be finite, got %v", factor)
			}
		case climesh.ShapeOpSplit:
			if strings.TrimSpace(target) == "" {
				return clicore.Usagef("shape split requires -target <name>")
			}
			if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
				return clicore.Usagef("-falloff must be finite and nonnegative, got %v", falloff)
			}
			mode = strings.ToLower(strings.TrimSpace(mode))
			if mode != "cosine" && mode != "linear" {
				return clicore.Usagef("-mode must be cosine or linear, got %q", mode)
			}
		case climesh.ShapeOpMirror:
			if strings.TrimSpace(target) == "" {
				return clicore.Usagef("shape mirror requires -target <name>")
			}
			if strings.TrimSpace(name) == "" {
				return clicore.Usagef("shape mirror requires -name <out>")
			}
		case climesh.ShapeOpPrune:
			var err error
			if strings.TrimSpace(drop) != "" {
				dropNames, err = climesh.ParseListFlag("-drop", drop)
				if err != nil {
					return err
				}
			}
			if len(dropNames) == 0 && !set["threshold"] {
				return clicore.Usagef("shape prune requires -drop and/or -threshold")
			}
			if set["threshold"] && (math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0) {
				return clicore.Usagef("-threshold must be finite and nonnegative, got %v", threshold)
			}
		case climesh.ShapeOpRename:
			var err error
			renames, err = climesh.ParseShapeRenames(renameMap)
			if err != nil {
				return clicore.Usagef("-map: %v", err)
			}
		case climesh.ShapeOpNormalize:
			var err error
			if strings.TrimSpace(target) != "" {
				normNames, err = climesh.ParseListFlag("-target", target)
				if err != nil {
					return err
				}
			}
			if !set["scale"] && !set["max-delta"] {
				return clicore.Usagef("shape normalize requires -scale and/or -max-delta")
			}
			if set["scale"] && (math.IsNaN(scale) || math.IsInf(scale, 0)) {
				return clicore.Usagef("-scale must be finite, got %v", scale)
			}
			if set["max-delta"] && (math.IsNaN(maxDelta) || math.IsInf(maxDelta, 0) || maxDelta <= 0) {
				return clicore.Usagef("-max-delta must be finite and > 0, got %v", maxDelta)
			}
		case climesh.ShapeOpCorrective:
			if strings.TrimSpace(sculpt) == "" {
				return clicore.Usagef("shape corrective requires -sculpt <file>")
			}
			if strings.TrimSpace(name) == "" {
				return clicore.Usagef("shape corrective requires -name <out>")
			}
			if set["frame"] && set["t"] {
				return clicore.Usagef("-frame and -t cannot be combined")
			}
			if animSpec != "" && clip != "" {
				return clicore.Usagef("-anim and -clip cannot be combined")
			}
			if ext := strings.ToLower(filepath.Ext(animSpec)); animSpec != "" && ext != ".yaml" && ext != ".yml" {
				return clicore.Usagef("-anim takes an animation YAML file; name an embedded clip such as %q with -clip", animSpec)
			}
			if (set["frame"] || set["t"]) && strings.TrimSpace(animSpec) == "" && strings.TrimSpace(clip) == "" {
				return clicore.Usagef("-frame and -t require -clip or -anim")
			}
			if set["frame"] && frame < 1 {
				return clicore.Usagef("-frame must be >= 1, got %d", frame)
			}
			if set["t"] && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
				return clicore.Usagef("-t must be finite and >= 0, got %v", tSec)
			}
			if fps < 1 {
				return clicore.Usagef("-fps must be >= 1, got %d", fps)
			}
		case climesh.ShapeOpJoin:
			if len(froms) == 0 {
				return clicore.Usagef("shape join requires -from <file>")
			}
			if set["names"] {
				var err error
				if joinNames, err = climesh.ParseListFlag("-names", names); err != nil {
					return err
				}
			} else {
				for _, f := range froms {
					joinNames = append(joinNames, strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)))
				}
			}
			if len(joinNames) != len(froms) {
				return clicore.Usagef("-names gives %d distinct names for %d -from files", len(joinNames), len(froms))
			}
			for i, n := range joinNames {
				if slices.Contains(joinNames[:i], n) {
					return clicore.Usagef("-from %s and an earlier -from are both named %q; set -names", froms[i], n)
				}
			}
			if match != "index" && match != "position" {
				return clicore.Usagef("-match must be index or position, got %q", match)
			}
			if set["tolerance"] && match != "position" {
				return clicore.Usagef("-tolerance applies only with -match position")
			}
			if math.IsNaN(scale) || math.IsInf(scale, 0) || scale == 0 {
				return clicore.Usagef("-scale must be finite and not 0, got %v", scale)
			}
			if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 {
				return clicore.Usagef("-tolerance must be finite and >= 0, got %v", tolerance)
			}
		case climesh.ShapeOpTransfer:
			if strings.TrimSpace(source) == "" {
				return clicore.Usagef("shape transfer requires -source <file>")
			}
			if strings.TrimSpace(shapes) != "" {
				var err error
				if xferNames, err = climesh.ParseListFlag("-shapes", shapes); err != nil {
					return err
				}
			}
			if math.IsNaN(bindMax) || math.IsInf(bindMax, 0) || bindMax < 0 {
				return clicore.Usagef("-bind-max-dist must be finite and >= 0, got %v", bindMax)
			}
		case climesh.ShapeOpPropagate:
			if strings.TrimSpace(outfits) == "" {
				return clicore.Usagef("shape propagate requires -to <outfit.glb>[,<outfit.glb>...]")
			}
			var err error
			if outfitPaths, err = climesh.ParseListFlag("-to", outfits); err != nil {
				return err
			}
			if strings.TrimSpace(names) == "" {
				names = "body_*"
			}
			if namePats, err = climesh.ParseListFlag("-names", names); err != nil {
				return err
			}
			for _, pat := range namePats {
				if _, err := path.Match(pat, ""); err != nil {
					return clicore.Usagef("-names %q: %v", pat, err)
				}
			}
			if math.IsNaN(bindMax) || math.IsInf(bindMax, 0) || bindMax < 0 {
				return clicore.Usagef("-bind-max-dist must be finite and >= 0, got %v", bindMax)
			}
			if strings.TrimSpace(oDir) == "" {
				return clicore.Usagef("-o-dir must name a directory")
			}
		case climesh.ShapeOpCompress:
			if strings.ToLower(filepath.Ext(inputPath)) != ".glb" {
				return clicore.Usagef("shape compress rewrites a .glb, not %s", inputPath)
			}
			if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 {
				return clicore.Usagef("-tolerance must be finite and >= 0, got %v", tolerance)
			}
			if math.IsNaN(nrmTol) || math.IsInf(nrmTol, 0) || nrmTol < 0 {
				return clicore.Usagef("-normal-tolerance must be finite and >= 0, got %v", nrmTol)
			}
			if !slices.Contains([]string{scenecore2.MorphDeltaFloat, scenecore2.MorphDeltaInt16, scenecore2.MorphDeltaInt8}, quantize) {
				return clicore.Usagef("-quantize must be float, int16 or int8, got %q", quantize)
			}
		case climesh.ShapeOpFromPose:
			if strings.TrimSpace(clip) == "" {
				return clicore.Usagef("shape from-pose requires -clip <name>")
			}
			if math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0 {
				return clicore.Usagef("-t must be finite and >= 0, got %v", tSec)
			}
			if strings.TrimSpace(name) == "" {
				name = fmt.Sprintf("%s_%g", clip, tSec)
			}
			if set["relative-to"] {
				rc, rt, ok := strings.Cut(relTo, "@")
				if !ok {
					rc, rt = clip, relTo
				}
				v, err := strconv.ParseFloat(strings.TrimSpace(rt), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || strings.TrimSpace(rc) == "" {
					return clicore.Usagef("-relative-to wants [clip@]seconds with seconds >= 0, got %q", relTo)
				}
				relPose = &sceneface.ShapePose{Clip: strings.TrimSpace(rc), Time: v}
			}
		}

		if op == climesh.ShapeOpCompress {
			return a.CompressShapes(&doc, asJSON, inputPath, out, scenecore2.MorphCompressOptions{PositionTolerance: tolerance, NormalTolerance: nrmTol, Quantize: quantize})
		}

		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if op == climesh.ShapeOpPropagate {
			return a.PropagateShapes(&doc, asJSON, sc.Built, inputPath, outfitPaths, namePats, bindMax, oDir)
		}

		switch op {
		case climesh.ShapeOpList:
			shapes := sceneface.ListMorphShapes(sc.Built)
			doc.Shapes = shapes
			if !asJSON {
				if len(shapes) == 0 {
					fmt.Fprintln(a.Stdout, "no morph targets")
				} else {
					tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
					fmt.Fprintln(tw, "NAME\tWEIGHT\tVERTICES\tMAX_DELTA\tMEAN_DELTA\tBOUNDS_RATIO\tNORMALS\tDELTA_BOUNDS")
					for _, s := range shapes {
						fmt.Fprintf(tw, "%s\t%g\t%d/%d\t%.6g\t%.6g\t%.4g\t%t\t[%.6g,%.6g,%.6g]..[%.6g,%.6g,%.6g]\n",
							s.Name, s.Weight, s.Vertices, s.TotalVertices, s.MaxDelta, s.MeanDelta, s.BoundsRatio, s.HasNormals,
							s.DeltaMin[0], s.DeltaMin[1], s.DeltaMin[2],
							s.DeltaMax[0], s.DeltaMax[1], s.DeltaMax[2])
					}
					_ = tw.Flush()
				}
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case climesh.ShapeOpCheck:
			if shapeSet != "none" {
				rep, err := sceneface.CheckShapeSet(sc.Built, shapeSet)
				if err != nil {
					return err
				}
				doc.Check = &rep
				doc.Diagnostics = append(doc.Diagnostics, climesh.ShapeSetDiagnostics(inputPath, rep)...)
				if !asJSON {
					fmt.Fprintf(a.Stdout, "%s: %d/%d present, %d misnamed, %d missing, %d extra\n", rep.Set, len(rep.Present), rep.Expected, len(rep.Misnamed), len(rep.Missing), len(rep.Extra))
				}
			}
			audit := authormorph.AuditMorphTargets(sc.Built)
			doc.Audit = &audit
			doc.Diagnostics = append(doc.Diagnostics, climesh.ShapeAuditDiagnostics(inputPath, audit)...)
			if !asJSON {
				status := "PASS"
				if !audit.Passed {
					status = "FAIL"
				}
				fmt.Fprintf(a.Stdout, "audit: %s (%d targets, mesh diagonal %.6g)\n", status, audit.TargetCount, audit.MeshDiagonal)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case climesh.ShapeOpBlend:
			rep, err := sceneface.BlendFromShape(sc.Built, target, sceneface.BlendShapeOptions{From: blendFrom, Factor: factor, Add: add})
			if err != nil {
				return clicore.Usagef("shape blend: %v", err)
			}
			doc.Blend = &rep
			if len(rep.Skipped) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeShapeBlendSkipped, Stage: diag.StageMesh, File: inputPath,
					Message: fmt.Sprintf("left %q unchanged on %s, which have no %q", target, strings.Join(rep.Skipped, ", "), blendFrom),
					Fix:     fmt.Sprintf("add %q to those meshes, for example with kiln shape transfer, to blend them too", blendFrom),
				})
			}

		case climesh.ShapeOpMix:
			rep, err := sceneface.MixMorphShapes(sc.Built, mixWeights, sceneface.MixShapeOptions{
				Name:         name,
				Bake:         bake,
				StripTargets: strip,
			})
			if err != nil {
				return err
			}
			doc.Mix = &rep

		case climesh.ShapeOpSplit:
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

		case climesh.ShapeOpMirror:
			rep, err := sceneface.MirrorMorphShape(sc.Built, target, name)
			if err != nil {
				return err
			}
			doc.Mirror = &rep

		case climesh.ShapeOpPrune:
			rep, err := sceneface.PruneMorphShapes(sc.Built, sceneface.PruneShapeOptions{
				Drop:         dropNames,
				UseThreshold: set["threshold"],
				Threshold:    threshold,
			})
			if err != nil {
				return err
			}
			doc.Prune = &rep

		case climesh.ShapeOpRename:
			rep, err := sceneface.RenameMorphShapes(sc.Built, renames)
			if err != nil {
				return err
			}
			doc.Rename = &rep

		case climesh.ShapeOpNormalize:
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

		case climesh.ShapeOpCorrective:
			sculptSc, sds, err := climesh.LoadMeshInput(sculpt)
			if err != nil && sculptSc == nil {
				return fmt.Errorf("-sculpt %s: %w", sculpt, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || sculptSc == nil || sculptSc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}

			restore := scenecore5.SnapshotNodeLocals(sc.Built)
			var animClip *animimport.Clip
			if clip != "" {
				dur, ok := scenecore5.GLTFClipDuration(sc.Built, clip)
				if !ok {
					restore()
					return clicore.Usagef("the model has no embedded clip %q", clip)
				}
				poseT := 0.0
				switch {
				case set["frame"]:
					poseT = float64(frame-1) / float64(fps)
				case set["t"]:
					poseT = tSec
				}
				if poseT > dur+1e-6 {
					restore()
					return clicore.Usagef("pose time %g s is past the end of embedded clip %q (%g s)", poseT, clip, dur)
				}
				if _, err := scenecore5.PoseGLTFClip(sc.Built, clip, min(poseT, dur)); err != nil {
					restore()
					return err
				}
			} else if animSpec != "" {
				clip, ads, err := animimport.Load(animSpec, sc, animimport.Options{FPS: fps})
				if err != nil {
					restore()
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, ads...)
				if diag.HasErrors(ads) || clip == nil {
					restore()
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				var poseDur time.Duration
				switch {
				case set["frame"]:
					if frame > clip.Frames {
						restore()
						return clicore.Usagef("-frame %d is past the last frame of %s, which has %d at -fps %d", frame, animSpec, clip.Frames, fps)
					}
					poseDur = clip.Time(frame)
				case set["t"]:
					if tSec > clip.Length().Seconds()+1e-6 {
						restore()
						return clicore.Usagef("-t %v is past the end of %s, which is %v long", tSec, animSpec, clip.Length())
					}
					poseDur = min(time.Duration(math.Round(tSec*float64(time.Second))), clip.Length())
				}
				clip.Pose(poseDur)
				animClip = clip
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

		case climesh.ShapeOpJoin:
			var srcs []*scenemodel.Built
			for _, f := range froms {
				ssc, sds, err := climesh.LoadMeshInput(f)
				if err != nil && ssc == nil {
					return fmt.Errorf("-from %s: %w", f, err)
				}
				doc.Diagnostics = append(doc.Diagnostics, sds...)
				if diag.HasErrors(sds) || ssc == nil || ssc.Built == nil {
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				srcs = append(srcs, ssc.Built)
			}
			rep, err := sceneface.JoinMorphShapes(sc.Built, srcs, sceneface.JoinShapeOptions{
				Names:         joinNames,
				MatchPosition: match == "position",
				Tolerance:     tolerance,
				Normals:       normals,
				Scale:         scale,
				DropExisting:  !keepOld,
			})
			if err != nil {
				return clicore.Usagef("shape join: %v", err)
			}
			doc.Join = &rep

		case climesh.ShapeOpTransfer:
			ssc, sds, err := climesh.LoadMeshInput(source)
			if err != nil && ssc == nil {
				return fmt.Errorf("-source %s: %w", source, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || ssc == nil || ssc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if len(xferNames) > 0 {
				var have []string
				for _, s := range sceneface.ListMorphShapes(ssc.Built) {
					have = append(have, s.Name)
				}
				for _, n := range xferNames {
					if !slices.Contains(have, n) {
						return clicore.Usagef("-shapes: the source has no morph target %q (it has %s)", n, strings.Join(have, ", "))
					}
				}
			}
			rep, err := sceneface.TransferMorphShapes(sc.Built, ssc.Built, sceneface.TransferShapeOptions{Shapes: xferNames, BindMaxDist: bindMax})
			if err != nil {
				return err
			}
			doc.Transfer = &rep

		case climesh.ShapeOpFromPose:
			poses := []sceneface.ShapePose{{Clip: clip, Time: tSec}}
			if relPose != nil {
				poses = append(poses, *relPose)
			}
			for _, ps := range poses {
				dur, ok := scenecore5.GLTFClipDuration(sc.Built, ps.Clip)
				if !ok {
					return clicore.Usagef("the model has no embedded clip %q", ps.Clip)
				}
				if ps.Time > dur+1e-6 {
					return clicore.Usagef("time %g s is past the end of clip %q (%g s)", ps.Time, ps.Clip, dur)
				}
			}
			rep, err := sceneface.ShapeFromPose(sc.Built, name, sceneface.ShapePose{Clip: clip, Time: tSec}, relPose)
			if err != nil {
				return err
			}
			doc.FromPose = &rep

		case climesh.ShapeOpFromPoses:
			poses := poseLib
			if poses == nil {
				var err error
				if poses, err = sceneface.ClipPoses(sc.Built, poseClip, poseMarkers, shapeSet); err != nil {
					return clicore.Usagef("-poses: %v", err)
				}
			}
			rep, err := sceneface.ShapesFromPoses(sc.Built, poses, sceneface.FromPosesOptions{Set: shapeSet, Map: poseMap, DropBones: dropBones})
			if err != nil {
				return clicore.Usagef("shape from-poses: %v", err)
			}
			doc.FromPoses = &rep
			doc.Diagnostics = append(doc.Diagnostics, climesh.FromPosesDiagnostics(inputPath, rep, strict)...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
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
		if strip || !keepOld {
			// The clips drove targets that are gone.
			for i := range modelAnims {
				modelAnims[i].Channels = slices.DeleteFunc(modelAnims[i].Channels, func(ch scenemodel.GLBChannel) bool { return ch.Path == scenemodel.GLBPathWeights })
			}
			modelAnims = slices.DeleteFunc(modelAnims, func(an scenemodel.GLBAnimation) bool { return len(an.Channels) == 0 })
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
			case climesh.ShapeOpMix:
				if doc.Mix.Baked {
					fmt.Fprintf(a.Stdout, "%s (baked %d vertices, max delta %.6g, %d bytes)\n", out, doc.Mix.Vertices, doc.Mix.MaxDelta, doc.Bytes)
				} else {
					fmt.Fprintf(a.Stdout, "%s (mixed %q, %d vertices, max delta %.6g, %d bytes)\n", out, doc.Mix.Name, doc.Mix.Vertices, doc.Mix.MaxDelta, doc.Bytes)
				}
			case climesh.ShapeOpBlend:
				fmt.Fprintf(a.Stdout, "%s (blended %q into %q at %g, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.Blend.From, doc.Blend.Target, doc.Blend.Factor, doc.Blend.Vertices, doc.Blend.MaxDelta, doc.Bytes)
			case climesh.ShapeOpSplit:
				fmt.Fprintf(a.Stdout, "%s (split %q -> %q [%d verts], %q [%d verts], %d bytes)\n",
					out, doc.Split.Source, doc.Split.Left, doc.Split.LeftVertices, doc.Split.Right, doc.Split.RightVertices, doc.Bytes)
			case climesh.ShapeOpMirror:
				fmt.Fprintf(a.Stdout, "%s (mirrored %q -> %q, %d vertices, max match %.6g, %d bytes)\n",
					out, doc.Mirror.Source, doc.Mirror.Name, doc.Mirror.Vertices, doc.Mirror.MaxMatchDist, doc.Bytes)
			case climesh.ShapeOpPrune:
				fmt.Fprintf(a.Stdout, "%s (removed %d, kept %d, %d bytes)\n", out, len(doc.Prune.Removed), doc.Prune.Kept, doc.Bytes)
			case climesh.ShapeOpRename:
				fmt.Fprintf(a.Stdout, "%s (renamed %d targets, %d bytes)\n", out, len(doc.Rename.Renamed), doc.Bytes)
			case climesh.ShapeOpNormalize:
				fmt.Fprintf(a.Stdout, "%s (normalized %d targets, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.Normalize.Targets, doc.Normalize.Vertices, doc.Normalize.MaxDelta, doc.Bytes)
			case climesh.ShapeOpCorrective:
				fmt.Fprintf(a.Stdout, "%s (corrective %q, %d vertices, max posed %.6g, max bind %.6g, %d bytes)\n",
					out, doc.Corrective.Name, doc.Corrective.Vertices, doc.Corrective.MaxPosedDelta, doc.Corrective.MaxBindDelta, doc.Bytes)
			case climesh.ShapeOpJoin:
				for _, s := range doc.Join.Shapes {
					fmt.Fprintf(a.Stdout, "joined %q (%d vertices, max delta %.6g)\n", s.Name, s.Vertices, s.MaxDelta)
				}
				fmt.Fprintf(a.Stdout, "%s (%d shapes, %d bytes)\n", out, len(doc.Join.Shapes), doc.Bytes)
			case climesh.ShapeOpTransfer:
				for _, s := range doc.Transfer.Shapes {
					fmt.Fprintf(a.Stdout, "transferred %q (%d vertices, max delta %.6g, mean %.6g)\n", s.Name, s.Vertices, s.MaxDelta, s.MeanDelta)
				}
				fmt.Fprintf(a.Stdout, "%s (bound %d/%d, unbound %d, %d bytes)\n", out, doc.Transfer.BoundVertices, doc.Transfer.Vertices, doc.Transfer.UnboundVertices, doc.Bytes)
			case climesh.ShapeOpFromPose:
				fmt.Fprintf(a.Stdout, "%s (shape %q from %s at %g s, %d vertices, max delta %.6g, %d bytes)\n",
					out, doc.FromPose.Name, doc.FromPose.Pose.Clip, doc.FromPose.Pose.Time, doc.FromPose.Vertices, doc.FromPose.MaxDelta, doc.Bytes)
			case climesh.ShapeOpFromPoses:
				fp := doc.FromPoses
				for _, s := range fp.Shapes {
					fmt.Fprintf(a.Stdout, "baked %q from pose %q (%d vertices, max delta %.6g)\n", s.Name, s.Pose, s.Vertices, s.MaxDelta)
				}
				if len(fp.DroppedJoints) > 0 {
					fmt.Fprintf(a.Stdout, "dropped joints %s\n", strings.Join(fp.DroppedJoints, ", "))
				}
				fmt.Fprintf(a.Stdout, "%s (%d/%d %s shapes, %d missing, %d bytes)\n", out, len(fp.Shapes), fp.Expected, fp.Set, len(fp.Missing), doc.Bytes)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
