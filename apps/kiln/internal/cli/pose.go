package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var poseCommand = &command{
	name:    "pose",
	args:    "save|apply|rename|bones <rig.glb>",
	summary: "Save a rig's rest or sampled clip pose to a *.pose.yaml pose library asset, apply a saved pose with blending, bone masks, L/R X-mirroring, clip export or rest-pose baking, rename skeleton bones cleanly across skins and animation channels, or inspect the skeleton hierarchy and symmetry",
	define:  definePose,
}

const (
	poseOpSave   = "save"
	poseOpApply  = "apply"
	poseOpRename = "rename"
	poseOpBones  = "bones"
)

var poseOpFlags = map[string][]string{
	poseOpSave:   {"o", "name", "clip", "anim", "t", "frame", "fps", "json"},
	poseOpApply:  {"o", "pose", "blend", "mask", "mask-children", "mirror", "as-clip", "bake-rest", "json"},
	poseOpRename: {"o", "map", "preset", "json"},
	poseOpBones:  {"json"},
}

type poseResult struct {
	result
	Op       string                  `json:"op"`
	Input    string                  `json:"input"`
	Output   string                  `json:"output,omitempty"`
	Bones    int                     `json:"bones,omitempty"`
	Pose     *scene.PoseAsset        `json:"pose,omitempty"`
	Apply    *scene.PoseApplyReport  `json:"apply,omitempty"`
	Rename   *scene.BoneRenameReport `json:"rename,omitempty"`
	Skeleton *scene.SkeletonReport   `json:"skeleton,omitempty"`
}

// renameMapFlag parses repeatable or comma-separated old=new bone rename pairs.
type renameMapFlag map[string]string

func (m *renameMapFlag) String() string {
	if m == nil || len(*m) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*m))
	for _, k := range scene.SortedRenameKeys(*m) {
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

func definePose(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out, name, clipName, animName string
		poseFile, mask, asClip        string
		preset                        string
		renameMap                     renameMapFlag
		tSec, blend                   float64
		frame, fps                    int
		maskChildren, mirror          bool
		bakeRest, asJSON              bool
	)
	fs.StringVar(&out, "o", "", "output `file` (save: <stem>.pose.yaml; apply: <stem>.posed.glb; rename: <stem>.renamed.glb)")
	fs.StringVar(&name, "name", "", "save: pose `name` recorded in the *.pose.yaml asset (default output stem or clip name)")
	fs.StringVar(&clipName, "clip", "", "save: glTF clip `name` to sample from the rig (default rest pose)")
	fs.StringVar(&animName, "anim", "", "save: alias for -clip, naming the glTF clip to sample")
	fs.Float64Var(&tSec, "t", 0, "save: sample time in `seconds` within -clip; excludes -frame")
	fs.IntVar(&frame, "frame", 0, "save: 1-based `frame` within -clip at t=(frame-1)/fps; excludes -t")
	fs.IntVar(&fps, "fps", anim.DefaultFPS, fmt.Sprintf("save: frame rate `N` used with -frame (1-%d)", anim.MaxFPS))
	fs.StringVar(&poseFile, "pose", "", "apply: input *.pose.yaml `file` to apply")
	fs.Float64Var(&blend, "blend", 1, "apply: blend `factor` from rest pose (0) to target pose (1)")
	fs.StringVar(&mask, "mask", "", "apply: comma-separated bone `names` or presets (upper_body, lower_body, arms, legs, head, spine, left, right, all)")
	fs.BoolVar(&maskChildren, "mask-children", true, "apply: expand explicit bone names in -mask to their hierarchy descendants")
	fs.BoolVar(&mirror, "mirror", false, "apply: flip the pose left-to-right across the YZ plane (X=0) and swap L/R bone pairs")
	fs.StringVar(&asClip, "as-clip", "", "apply: write the pose as a named 1-second hold glTF animation `clip` instead of modifying rest nodes; excludes -bake-rest")
	fs.BoolVar(&bakeRest, "bake-rest", false, "apply: bake the pose into the model's rest pose, deforming skinned meshes and recomputing inverse bind matrices; excludes -as-clip")
	fs.Var(&renameMap, "map", "rename: comma-separated `old=new` bone rename pairs (repeatable; overrides -preset)")
	fs.StringVar(&preset, "preset", "", fmt.Sprintf("rename: built-in bone naming `preset` (%s or %s)", scene.RenamePresetMixamoToVRM, scene.RenamePresetVRMToUnity))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		ops := []string{poseOpSave, poseOpApply, poseOpRename, poseOpBones}
		if len(args) != 2 {
			return usagef("pose takes an operation (%s) and a rig .glb, got %q", strings.Join(ops, ", "), args)
		}
		op, inPath := args[0], args[1]
		allowed, ok := poseOpFlags[op]
		if !ok {
			return usagef("unknown pose operation %q: want %s", op, strings.Join(ops, ", "))
		}
		var wrong []string
		var tSet, frameSet bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "t" {
				tSet = true
			}
			if f.Name == "frame" {
				frameSet = true
			}
			if !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return usagef("pose %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return usagef("%q must be a .glb rig file", inPath)
		}

		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := poseResult{
			result: result{Version: jsonVersion, Command: "pose", Diagnostics: []diag.Diagnostic{}},
			Op:     op,
			Input:  inPath,
		}
		stem := strings.TrimSuffix(inPath, filepath.Ext(inPath))

		switch op {
		case poseOpSave:
			if clipName != "" && animName != "" && clipName != animName {
				return usagef("-clip %q and -anim %q disagree; pass only one", clipName, animName)
			}
			clip := clipName
			if clip == "" {
				clip = animName
			}
			if tSet && frameSet {
				return usagef("-t and -frame are mutually exclusive")
			}
			if tSet && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
				return usagef("-t must be >= 0, got %v", tSec)
			}
			if frameSet {
				if frame < 1 {
					return usagef("-frame is 1-based, got %d", frame)
				}
				if clip == "" {
					return usagef("-frame needs -clip or -anim")
				}
			}
			if fps < 1 || fps > anim.MaxFPS {
				return usagef("-fps must be between 1 and %d, got %d", anim.MaxFPS, fps)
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
			asset, err := scene.ExtractPose(raw, scene.PoseExtractOptions{
				Name:   poseName,
				Source: filepath.Base(inPath),
				Clip:   clip,
				Time:   tSec,
				Frame:  frame,
				FPS:    fps,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			encoded, err := scene.MarshalPoseYAML(asset)
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			if err := media.WriteFile(out, encoded); err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			doc.Output = out
			doc.Bones = len(asset.Bones)
			doc.Pose = asset
			if !asJSON {
				srcDesc := "rest pose"
				if asset.Clip != "" {
					srcDesc = fmt.Sprintf("clip %q at %.3fs", asset.Clip, asset.Time)
				}
				fmt.Fprintf(a.stdout, "%s (%d bones from %s)\n", out, len(asset.Bones), srcDesc)
			}
			return a.finish(asJSON, &doc, &doc.result)

		case poseOpApply:
			if poseFile == "" {
				return usagef("pose apply needs -pose <file.pose.yaml>")
			}
			if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 || blend > 1 {
				return usagef("-blend must be in [0, 1], got %g", blend)
			}
			if asClip != "" && bakeRest {
				return usagef("-as-clip and -bake-rest are mutually exclusive")
			}
			if out == "" {
				out = stem + ".posed.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
			poseRaw, err := os.ReadFile(poseFile)
			if err != nil {
				return err
			}
			asset, err := scene.UnmarshalPoseYAML(poseRaw)
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			var maskList []string
			if mask != "" {
				for _, part := range strings.Split(mask, ",") {
					if part = strings.TrimSpace(part); part != "" {
						maskList = append(maskList, part)
					}
				}
			}
			outGLB, rep, err := scene.ApplyPose(raw, asset, scene.PoseApplyOptions{
				Blend:        blend,
				Mask:         maskList,
				MaskChildren: maskChildren,
				Mirror:       mirror,
				AsClip:       asClip,
				BakeRest:     bakeRest,
			})
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			if err := media.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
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
				fmt.Fprintf(a.stdout, "%s (%d bones applied, blend=%.2f, %s)\n", out, len(rep.AppliedBones), rep.Blend, extra)
			}
			return a.finish(asJSON, &doc, &doc.result)

		case poseOpRename:
			if preset == "" && len(renameMap) == 0 {
				return usagef("pose rename needs -map old=new,... or -preset (%s|%s)", scene.RenamePresetMixamoToVRM, scene.RenamePresetVRMToUnity)
			}
			if preset != "" && preset != scene.RenamePresetMixamoToVRM && preset != scene.RenamePresetVRMToUnity {
				return usagef("-preset must be %s or %s, got %q", scene.RenamePresetMixamoToVRM, scene.RenamePresetVRMToUnity, preset)
			}
			if out == "" {
				out = stem + ".renamed.glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
			outGLB, rep, err := scene.RenameBones(raw, scene.BoneRenameOptions{
				Preset: preset,
				Map:    map[string]string(renameMap),
			})
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			if err := media.WriteFile(out, outGLB); err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			doc.Output = out
			doc.Bones = len(rep.Renamed)
			doc.Rename = &rep
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%d renamed, %d unchanged, %d skins, %d anim channels)\n", out, len(rep.Renamed), rep.Unchanged, rep.AffectedSkins, rep.AffectedChannels)
			}
			return a.finish(asJSON, &doc, &doc.result)

		case poseOpBones:
			rep, err := scene.InspectBones(raw)
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			doc.Bones = rep.Total
			doc.Skeleton = rep
			if !asJSON {
				fmt.Fprint(a.stdout, scene.FormatSkeletonTree(rep))
			}
			return a.finish(asJSON, &doc, &doc.result)
		}
		return nil
	}
}
