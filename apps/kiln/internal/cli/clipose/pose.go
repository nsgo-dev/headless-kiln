package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var PoseCommand = &cliassemble2.Command{
	Name:    "pose",
	Args:    "[bake]|save|apply|rename|bones|add-bone|delete-bone|reparent|symmetrize|align-roll|rescale <rig.glb>",
	Summary: "Bake an animated/rigged pose snapshot to a static .glb, save and apply *.pose.yaml pose library assets, rename or inspect skeleton bones, and edit rig armatures (add-bone, delete-bone, reparent, symmetrize, align-roll, rescale with clips)",
	Define:  definePose,
}

const (
	PoseOpBake       = "bake"
	poseOpSave       = "save"
	poseOpApply      = "apply"
	poseOpRename     = "rename"
	poseOpBones      = "bones"
	poseOpAddBone    = "add-bone"
	poseOpDeleteBone = "delete-bone"
	poseOpReparent   = "reparent"
	poseOpSymmetrize = "symmetrize"
	poseOpAlignRoll  = "align-roll"
	poseOpRescale    = "rescale"
)

var poseOpFlags = map[string][]string{
	PoseOpBake:       {"o", "clip", "time", "frame", "fps", "ratio", "ground", "center-xz", "recalc-tangents", "recalc-normals", "json"},
	poseOpSave:       {"o", "name", "clip", "anim", "t", "frame", "fps", "json"},
	poseOpApply:      {"o", "pose", "blend", "mask", "mask-children", "mirror", "as-clip", "bake-rest", "json"},
	poseOpRename:     {"o", "map", "preset", "json"},
	poseOpBones:      {"json"},
	poseOpAddBone:    {"o", "name", "parent", "pos", "rot", "json"},
	poseOpDeleteBone: {"o", "name", "json"},
	poseOpReparent:   {"o", "bone", "parent", "json"},
	poseOpSymmetrize: {"o", "dir", "json"},
	poseOpAlignRoll:  {"o", "axis", "json"},
	poseOpRescale:    {"o", "scale", "json"},
}

type PoseResult struct {
	clicore.JSONResult
	Op         string                          `json:"op"`
	Input      string                          `json:"input"`
	Output     string                          `json:"output,omitempty"`
	Bones      int                             `json:"bones,omitempty"`
	Bake       *animrootmotion.PoseBakeReport  `json:"bake,omitempty"`
	Pose       *scenelod.PoseAsset             `json:"pose,omitempty"`
	Apply      *scenelod.PoseApplyReport       `json:"apply,omitempty"`
	Rename     *scenelod.BoneRenameReport      `json:"rename,omitempty"`
	Skeleton   *scenelod.SkeletonReport        `json:"skeleton,omitempty"`
	AddBone    *scenecore1.AddBoneReport       `json:"addBone,omitempty"`
	DeleteBone *scenecore1.DeleteBoneReport    `json:"deleteBone,omitempty"`
	Reparent   *scenecore1.ReparentBoneReport  `json:"reparent,omitempty"`
	Symmetrize *scenecore1.SymmetrizeRigReport `json:"symmetrize,omitempty"`
	AlignRoll  *scenecore1.AlignBoneRollReport `json:"alignRoll,omitempty"`
	Rescale    *scenecore1.RescaleRigReport    `json:"rescale,omitempty"`
}

// renameMapFlag parses repeatable or comma-separated old=new bone rename pairs.
type renameMapFlag map[string]string

func (m *renameMapFlag) String() string {
	if m == nil || len(*m) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*m))
	for _, k := range scenelod.SortedRenameKeys(*m) {
		parts = append(parts, k+"="+(*m)[k])
	}
	return strings.Join(parts, ",")
}

func (m *renameMapFlag) Set(s string) error {
	if *m == nil {
		*m = renameMapFlag{}
	}
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		from, to, ok := strings.Cut(entry, "=")
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if !ok || from == "" || to == "" {
			return fmt.Errorf("want old=new pairs, got %q", entry)
		}
		(*m)[from] = to
	}
	return nil
}

func definePose(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, name, clipName, animName string
		poseFile, mask, asClip        string
		preset                        string
		parentName, posStr, rotStr    string
		boneName, dir, axis           string
		renameMap                     renameMapFlag
		tSec, timeSec, ratio, blend   float64
		rescale                       float64
		frame, fps                    int
		maskChildren, mirror          bool
		ground, centerXZ              bool
		recalcTangents, recalcNormals bool
		bakeRest, asJSON              bool
	)
	fs.StringVar(&out, "o", "", "output `file` (bake: <stem>.static.glb; save: <stem>.pose.yaml; apply: <stem>.posed.glb; rename: <stem>.renamed.glb; armature edits: <stem>.edited.glb; rescale: <stem>.rescaled.glb)")
	fs.StringVar(&name, "name", "", "save: pose `name`; add-bone: new bone/socket `name`; delete-bone: bone `name` to remove")
	fs.StringVar(&clipName, "clip", "", "bake/save: glTF clip `name` to sample, or a 0-based index for bake (bake defaults to first clip or rest pose; save defaults to rest pose)")
	fs.StringVar(&animName, "anim", "", "save: alias for -clip, naming the glTF clip to sample")
	fs.Float64Var(&tSec, "t", 0, "save: sample time in `seconds` within -clip; excludes -frame")
	fs.Float64Var(&timeSec, "time", 0, "bake: sample time in `seconds` clamped to [0, clipDuration]")
	fs.IntVar(&frame, "frame", 0, "bake: 0-based `frame` at frame/fps (overrides -time when >= 0); save: 1-based `frame` at (frame-1)/fps (excludes -t)")
	fs.IntVar(&fps, "fps", animcore.DefaultFPS, fmt.Sprintf("bake/save: frame rate `N` used with -frame (1-%d)", animcore.MaxFPS))
	fs.Float64Var(&ratio, "ratio", -1, "bake: normalized clip progress in [0, 1] (overrides -time when set)")
	fs.BoolVar(&ground, "ground", false, "bake: snap baked static mesh minY to y=0")
	fs.BoolVar(&centerXZ, "center-xz", false, "bake: center baked static mesh horizontally around X=0, Z=0")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "bake: recompute vertex tangents for triangle primitives with normals and UV0")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "bake: recompute smooth area-weighted vertex normals from the baked triangle positions")
	fs.StringVar(&poseFile, "pose", "", "apply: input *.pose.yaml `file` to apply")
	fs.Float64Var(&blend, "blend", 1, "apply: blend `factor` from rest pose (0) to target pose (1)")
	fs.StringVar(&mask, "mask", "", "apply: comma-separated bone `names` or presets (upper_body, lower_body, arms, legs, head, spine, left, right, all)")
	fs.BoolVar(&maskChildren, "mask-children", true, "apply: expand explicit bone names in -mask to their hierarchy descendants")
	fs.BoolVar(&mirror, "mirror", false, "apply: flip the pose left-to-right across the YZ plane (X=0) and swap L/R bone pairs")
	fs.StringVar(&asClip, "as-clip", "", "apply: write the pose as a named 1-second hold glTF animation `clip` instead of modifying rest nodes; excludes -bake-rest")
	fs.BoolVar(&bakeRest, "bake-rest", false, "apply: bake the pose into the model's rest pose, deforming skinned meshes, recomputing inverse bind matrices and keeping clips playing as before; excludes -as-clip")
	fs.Var(&renameMap, "map", "rename: comma-separated `old=new` bone rename pairs (repeatable; overrides -preset)")
	fs.StringVar(&preset, "preset", "", fmt.Sprintf("rename: built-in bone naming `preset` (%s or %s)", scenelod.RenamePresetMixamoToVRM, scenelod.RenamePresetVRMToUnity))
	fs.StringVar(&parentName, "parent", "", "add-bone: parent bone `name` (defaults to skeleton root); reparent: new parent bone `name`")
	fs.StringVar(&posStr, "pos", "", "add-bone: local translation `x,y,z` relative to -parent (default 0,0,0)")
	fs.StringVar(&rotStr, "rot", "", "add-bone: local Euler XYZ rotation `rx,ry,rz` in degrees relative to -parent (default 0,0,0)")
	fs.StringVar(&boneName, "bone", "", "reparent: bone `name` to re-parent")
	fs.StringVar(&dir, "dir", "+to-", "symmetrize: mirror direction across X=0 (`+to-` or `-to+`)")
	fs.StringVar(&axis, "axis", "+y", "align-roll: local bone primary axis aligned to head->tail (`+y` or `+z`)")
	fs.Float64Var(&rescale, "scale", 0, "rescale: uniform `factor` for the model, its armature and clips (0.01 turns a centimetre rig into metres)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		ops := []string{
			PoseOpBake, poseOpSave, poseOpApply, poseOpRename, poseOpBones,
			poseOpAddBone, poseOpDeleteBone, poseOpReparent, poseOpSymmetrize, poseOpAlignRoll, poseOpRescale,
		}
		var op, inPath string
		switch len(args) {
		case 1:
			if !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
				return clicore.Usagef("pose takes an operation (%s) and a rig .glb, or a single .glb to bake, got %q", strings.Join(ops, ", "), args)
			}
			op = PoseOpBake
			inPath = args[0]
		case 2:
			op, inPath = args[0], args[1]
		default:
			return clicore.Usagef("pose takes an operation (%s) and a rig .glb, or a single .glb to bake, got %q", strings.Join(ops, ", "), args)
		}
		allowed, ok := poseOpFlags[op]
		if !ok {
			return clicore.Usagef("unknown pose operation %q: want %s", op, strings.Join(ops, ", "))
		}
		var wrong []string
		var tSet, timeSet, frameSet, ratioSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "t":
				tSet = true
			case "time":
				timeSet = true
			case "frame":
				frameSet = true
			case "ratio":
				ratioSet = true
			}
			if !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("pose %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("%q must be a .glb rig file", inPath)
		}

		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := PoseResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "pose", Diagnostics: []diag.Diagnostic{}},
			Op:         op,
			Input:      inPath,
		}
		stem := strings.TrimSuffix(inPath, filepath.Ext(inPath))

		switch op {
		case PoseOpBake:
			if timeSet && (math.IsNaN(timeSec) || math.IsInf(timeSec, 0) || timeSec < 0) {
				return clicore.Usagef("-time must be >= 0, got %v", timeSec)
			}
			if ratioSet && (math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio > 1) {
				return clicore.Usagef("-ratio must be in [0, 1] (or < 0 to disable), got %v", ratio)
			}
			if fps < 1 || fps > animcore.MaxFPS {
				return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
			}
			if out == "" {
				out = stem + ".static.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			bakeFrame := -1
			if frameSet && frame >= 0 {
				bakeFrame = frame
			}
			bakeRatio := -1.0
			if ratioSet && ratio >= 0 {
				bakeRatio = ratio
			}
			outGLB, rep, err := animrootmotion.BakePoseGLB(raw, animrootmotion.PoseBakeOptions{
				Clip:           clipName,
				Time:           timeSec,
				Frame:          bakeFrame,
				FPS:            float64(fps),
				Ratio:          bakeRatio,
				Ground:         ground,
				CenterXZ:       centerXZ,
				RecalcTangents: recalcTangents,
				RecalcNormals:  recalcNormals,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bake = &rep
			if !asJSON {
				clipLabel := rep.Clip
				if clipLabel == "" {
					clipLabel = "rest"
				}
				fmt.Fprintf(a.Stdout, "%s (clip=%q t=%.3fs, %d verts, %d tris, %d skinned, %d rigid)\n",
					out, clipLabel, rep.SampleTime, rep.VerticesBaked, rep.TrianglesBaked, rep.SkinnedPrimitives, rep.RigidPrimitives)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpSave:
			if clipName != "" && animName != "" && clipName != animName {
				return clicore.Usagef("-clip %q and -anim %q disagree; pass only one", clipName, animName)
			}
			clip := clipName
			if clip == "" {
				clip = animName
			}
			if tSet && frameSet {
				return clicore.Usagef("-t and -frame are mutually exclusive")
			}
			if tSet && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
				return clicore.Usagef("-t must be >= 0, got %v", tSec)
			}
			if frameSet {
				if frame < 1 {
					return clicore.Usagef("-frame is 1-based, got %d", frame)
				}
				if clip == "" {
					return clicore.Usagef("-frame needs -clip or -anim")
				}
			}
			if fps < 1 || fps > animcore.MaxFPS {
				return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
			}
			if out == "" {
				out = stem + ".pose.yaml"
			}
			poseName := name
			if poseName == "" {
				if clip != "" {
					poseName = clip
				} else {
					poseName = strings.TrimSuffix(filepath.Base(out), ".pose.yaml")
					poseName = strings.TrimSuffix(poseName, filepath.Ext(poseName))
				}
			}
			asset, err := scenelod.ExtractPose(raw, scenelod.PoseExtractOptions{
				Name:   poseName,
				Source: filepath.Base(inPath),
				Clip:   clip,
				Time:   tSec,
				Frame:  frame,
				FPS:    fps,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			encoded, err := scenelod.MarshalPoseYAML(asset)
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, encoded); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = len(asset.Bones)
			doc.Pose = asset
			if !asJSON {
				srcDesc := "rest pose"
				if asset.Clip != "" {
					srcDesc = fmt.Sprintf("clip %q at %.3fs", asset.Clip, asset.Time)
				}
				fmt.Fprintf(a.Stdout, "%s (%d bones from %s)\n", out, len(asset.Bones), srcDesc)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpApply:
			if poseFile == "" {
				return clicore.Usagef("pose apply needs -pose <file.pose.yaml>")
			}
			if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 || blend > 1 {
				return clicore.Usagef("-blend must be in [0, 1], got %g", blend)
			}
			if asClip != "" && bakeRest {
				return clicore.Usagef("-as-clip and -bake-rest are mutually exclusive")
			}
			if out == "" {
				out = stem + ".posed.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			poseRaw, err := os.ReadFile(poseFile)
			if err != nil {
				return err
			}
			asset, err := scenelod.UnmarshalPoseYAML(poseRaw)
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var maskList []string
			if mask != "" {
				for _, part := range strings.Split(mask, ",") {
					if part = strings.TrimSpace(part); part != "" {
						maskList = append(maskList, part)
					}
				}
			}
			outGLB, rep, err := scenevertex.ApplyPose(raw, asset, scenelod.PoseApplyOptions{
				Blend:        blend,
				Mask:         maskList,
				MaskChildren: maskChildren,
				Mirror:       mirror,
				AsClip:       asClip,
				BakeRest:     bakeRest,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = len(rep.AppliedBones)
			doc.Apply = &rep
			if !asJSON {
				extra := rep.Mode
				if rep.Clip != "" {
					extra = fmt.Sprintf("clip %q", rep.Clip)
				}
				if rep.Mirrored {
					extra += fmt.Sprintf(", mirrored %d pairs", rep.MirroredPairs)
				}
				fmt.Fprintf(a.Stdout, "%s (%d bones applied, blend=%.2f, %s)\n", out, len(rep.AppliedBones), rep.Blend, extra)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpRename:
			if preset == "" && len(renameMap) == 0 {
				return clicore.Usagef("pose rename needs -map old=new,... or -preset (%s|%s)", scenelod.RenamePresetMixamoToVRM, scenelod.RenamePresetVRMToUnity)
			}
			if preset != "" && preset != scenelod.RenamePresetMixamoToVRM && preset != scenelod.RenamePresetVRMToUnity {
				return clicore.Usagef("-preset must be %s or %s, got %q", scenelod.RenamePresetMixamoToVRM, scenelod.RenamePresetVRMToUnity, preset)
			}
			if out == "" {
				out = stem + ".renamed.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenelod.RenameBones(raw, scenelod.BoneRenameOptions{
				Preset: preset,
				Map:    map[string]string(renameMap),
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = len(rep.Renamed)
			doc.Rename = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%d renamed, %d unchanged, %d skins, %d anim channels)\n", out, len(rep.Renamed), rep.Unchanged, rep.AffectedSkins, rep.AffectedChannels)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpBones:
			rep, err := scenelod.InspectBones(raw)
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Bones = rep.Total
			doc.Skeleton = rep
			if !asJSON {
				fmt.Fprint(a.Stdout, scenelod.FormatSkeletonTree(rep))
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpAddBone:
			if strings.TrimSpace(name) == "" {
				return clicore.Usagef("pose add-bone needs -name <BoneName>")
			}
			var pos, rot [3]float64
			if posStr != "" {
				v, err := parsePoseFloat3Flag("-pos", posStr)
				if err != nil {
					return err
				}
				pos = v
			}
			if rotStr != "" {
				v, err := parsePoseFloat3Flag("-rot", rotStr)
				if err != nil {
					return err
				}
				rot = v
			}
			if out == "" {
				out = stem + ".edited.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenelod.AddBone(raw, scenecore1.AddBoneOptions{
				Name:   name,
				Parent: parentName,
				Pos:    pos,
				Rot:    rot,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = rep.TotalBones
			doc.AddBone = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (added %q under %q, joint %d, %d total bones)\n", out, rep.Name, rep.Parent, rep.JointIndex, rep.TotalBones)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpDeleteBone:
			if strings.TrimSpace(name) == "" {
				return clicore.Usagef("pose delete-bone needs -name <BoneName>")
			}
			if out == "" {
				out = stem + ".edited.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenecore8.DeleteBone(raw, scenecore1.DeleteBoneOptions{Name: name})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = rep.TotalBones
			doc.DeleteBone = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (deleted %q -> merged weights into %q, %d vertices, %d children reparented, %d channels removed, %d total bones)\n",
					out, rep.Deleted, rep.MergedInto, rep.ReweightedVertices, len(rep.ReparentedChildren), rep.RemovedChannels, rep.TotalBones)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpReparent:
			if strings.TrimSpace(boneName) == "" {
				return clicore.Usagef("pose reparent needs -bone <Child>")
			}
			if strings.TrimSpace(parentName) == "" {
				return clicore.Usagef("pose reparent needs -parent <NewParent>")
			}
			if out == "" {
				out = stem + ".edited.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenecore8.ReparentBone(raw, scenecore1.ReparentBoneOptions{
				Bone:   boneName,
				Parent: parentName,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Reparent = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (reparented %q from %q to %q, %d skins updated)\n", out, rep.Bone, rep.OldParent, rep.NewParent, rep.AffectedSkins)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpSymmetrize:
			if dir != "+to-" && dir != "-to+" {
				return clicore.Usagef("-dir must be +to- or -to+, got %q", dir)
			}
			if out == "" {
				out = stem + ".symmetrized.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenelod.SymmetrizeRig(raw, scenecore1.SymmetrizeRigOptions{Dir: dir})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = rep.TotalBones
			doc.Symmetrize = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (symmetrized %s: %d created, %d aligned, %d total bones)\n", out, rep.Dir, len(rep.Created), len(rep.Aligned), rep.TotalBones)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpAlignRoll:
			if axis != "+y" && axis != "+z" {
				return clicore.Usagef("-axis must be +y or +z, got %q", axis)
			}
			if out == "" {
				out = stem + ".aligned.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenecore8.AlignBoneRoll(raw, scenecore1.AlignBoneRollOptions{Axis: axis})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Bones = len(rep.AlignedBones)
			doc.AlignRoll = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (aligned %d bones to %s, %d skins updated)\n", out, len(rep.AlignedBones), rep.Axis, rep.AffectedSkins)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case poseOpRescale:
			if math.IsNaN(rescale) || math.IsInf(rescale, 0) || rescale <= 0 {
				return clicore.Usagef("pose rescale needs -scale <factor> > 0, got %g", rescale)
			}
			if out == "" {
				out = stem + ".rescaled.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scenecore8.RescaleRig(raw, scenecore1.RescaleRigOptions{Scale: rescale})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			for _, ext := range rep.UnscaledExtensions {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath, Message: fmt.Sprintf("%s stores lengths that pose rescale leaves unscaled", ext)})
			}
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Output = out
			doc.Rescale = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (scaled x%g: %d nodes, %d meshes, %d morph targets, %d skins, %d translation channels)\n", out, rep.Scale, rep.Nodes, rep.PositionAccessors, rep.MorphTargets, rep.Skins, rep.TranslationChannels)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		return nil
	}
}

func parsePoseFloat3Flag(flagName, s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, clicore.Usagef("%s expects three comma-separated numbers (e.g. 0,0.1,0), got %q", flagName, s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, clicore.Usagef("%s expects three finite numbers, got %q", flagName, s)
		}
		out[i] = v
	}
	return out, nil
}
