package cliassemble3

import (
	"flag"
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

var RetargetmapCommand = &cliassemble2.Command{
	Name:    "retargetmap",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Detect humanoid skeleton naming conventions, rename rigs across engines (Mixamo, Unreal, Unity, Rigify, VRM) and build source-to-target retarget maps",
	Define:  defineRetargetmap,
}

func defineRetargetmap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		inspect bool
		toConv  string
		out     string
		target  string
		mapFile string
		boneMap string
		ikBones bool
		asJSON  bool
	)
	fs.BoolVar(&inspect, "inspect", false, "detect the skeleton's naming convention and map its joints to the 22 canonical humanoid slots and optional fingers (default when neither -to nor -target is given)")
	fs.StringVar(&toConv, "to", "", "rename mapped skeleton joints to target engine `convention`: mixamo, unreal, unity, rigify or vrm")
	fs.StringVar(&out, "o", "", "output `file` (.glb) for -to rename (default <stem>.<convention>.glb)")
	fs.StringVar(&target, "target", "", "target rigged model `file` (.glb, .gltf, .fbx, .usda, .usdz, .dae, ...) to compute a direct source-to-target retarget pair map and bone-length scale ratios")
	fs.BoolVar(&ikBones, "add-ik-bones", false, "with -to unreal, add the mannequin's unskinned IK bones under the skeleton root (ik_foot_root > ik_foot_l, ik_foot_r; ik_hand_root > ik_hand_gun > ik_hand_l, ik_hand_r), inserting a root joint above the hips when there is none, and bake their tracks to follow the feet and hands, ik_hand_gun the right hand, in every clip")
	fs.StringVar(&mapFile, "pair-map", "", "write the canonical bone map or source-to-target pair map JSON to `file`")
	fs.StringVar(&boneMap, "map-out", "", "write the model's humanoid roles as an NSGo Game bone map `file` (.bonemap.yaml), which a cutscene's sourceBoneMap and boneMap name to retarget a gltfClip between skeletons: the renamed model's with -to, else the input's")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("retargetmap takes one rigged model file, got %d arguments", len(args))
		}
		inPath := args[0]
		inExt := strings.ToLower(filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			return clicore.Usagef("retargetmap input %q must be a model file (%s)", inPath, clicore.ModelArgExts)
		}
		if toConv != "" && target != "" {
			return clicore.Usagef("-to and -target are mutually exclusive")
		}
		if out != "" && toConv == "" {
			return clicore.Usagef("-o requires -to <convention>")
		}
		var normConv string
		if toConv != "" {
			var ok bool
			normConv, ok = animcore.ValidRigConvention(toConv)
			if !ok {
				return clicore.Usagef("-to must be one of %s, got %q", strings.Join(animcore.StandardRigConventions, ", "), toConv)
			}
			if inExt == ".gltf" {
				return clicore.Usagef("-to rename requires a binary model input, such as a .glb, not a .gltf: got %q", inPath)
			}
			if out == "" {
				out = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + "." + normConv + ".glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		}
		if ikBones && normConv != animcore.RigConventionUnreal {
			return clicore.Usagef("-add-ik-bones requires -to unreal")
		}
		if boneMap != "" {
			if ext := strings.ToLower(filepath.Ext(boneMap)); ext != ".yaml" && ext != ".yml" {
				return clicore.Usagef("-map-out %q must end with .yaml, such as hero.bonemap.yaml", boneMap)
			}
		}
		if target != "" {
			if !clicore.IsMeshModel(target) {
				return clicore.Usagef("-target %q must be a model file (%s)", target, clicore.ModelArgExts)
			}
		}

		mode := "inspect"
		switch {
		case normConv != "":
			mode = "rename"
		case target != "":
			mode = "pair"
		default:
			_ = inspect
		}

		doc := climesh.RetargetmapResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "retargetmap"},
			Mode:       mode,
			Input:      inPath,
			Target:     target,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		writeBoneMap := func(slots map[string]string) error {
			if boneMap == "" {
				return nil
			}
			missing, err := climesh.WriteNSGoBoneMap(boneMap, slots)
			if err != nil {
				return err
			}
			doc.BoneMapFile, doc.BoneMapMissing = boneMap, missing
			if !asJSON {
				core := len(anim3d.HumanoidBones) - len(anim3d.HumanoidOptionalBones)
				fmt.Fprintf(a.Stdout, "wrote %s (%d/%d NSGo Game core humanoid roles)\n", boneMap, core-len(missing), core)
			}
			return nil
		}

		switch mode {
		case "rename":
			rawGLB, err := climesh.ReadModelGLTF(inPath)
			if err != nil {
				return fail(err)
			}
			renamedGLB, rep, err := animcore.RenameRigGLB(rawGLB, normConv)
			if err != nil {
				return fail(err)
			}
			if ikBones {
				var ikRep animcore.UnrealIKBonesReport
				if renamedGLB, ikRep, err = animcore.AddUnrealIKBones(renamedGLB); err != nil {
					return fail(err)
				}
				doc.IKBones = &ikRep
			}
			if err := mediaexr.WriteFile(out, renamedGLB); err != nil {
				return fail(err)
			}
			doc.Output = out
			doc.Rename = &rep
			if mapFile != "" {
				if err := climesh.WriteJSONFile(mapFile, rep.BoneMap); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%s -> %s: %d renamed, %d unchanged, %d/%d core mapped, confidence %.2f)\n",
					out, rep.SourceConvention, rep.TargetConvention, rep.RenamedCount, rep.UnchangedCount,
					rep.BoneMap.CoreMappedCount, len(animcore.CoreHumanoidSlots), rep.BoneMap.Confidence)
				if doc.IKBones != nil {
					fmt.Fprintf(a.Stdout, "added %d IK bones under %s, baked into %d clips\n", len(doc.IKBones.Bones), doc.IKBones.Root, doc.IKBones.Clips)
				}
			}
			// The renamed model is the one a cutscene plays, so its map names the bones -to gave the mapped slots.
			slots := maps.Clone(rep.BoneMap.Bones)
			for _, r := range rep.Renames {
				slots[r.Slot] = r.To
			}
			if err := writeBoneMap(slots); err != nil {
				return fail(err)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "pair":
			srcDoc, err := climesh.LoadGLTFModel(inPath)
			if err != nil {
				return fail(err)
			}
			dstDoc, err := climesh.LoadGLTFModel(target)
			if err != nil {
				return fail(err)
			}
			pairMap, err := animcore.BuildRigPairMap(srcDoc, dstDoc)
			if err != nil {
				return fail(err)
			}
			doc.PairMap = &pairMap
			if mapFile != "" {
				if err := climesh.WriteJSONFile(mapFile, pairMap); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%s) -> %s (%s): %d pairs (%d/%d core), hips=%.3f arm=%.3f leg=%.3f\n",
					inPath, pairMap.SourceConvention, target, pairMap.TargetConvention,
					pairMap.MatchedCount, pairMap.CoreMatchedCount, len(animcore.CoreHumanoidSlots),
					pairMap.ScaleRatios.HipsHeightRatio, pairMap.ScaleRatios.ArmLengthRatio, pairMap.ScaleRatios.LegLengthRatio)
				if mapFile != "" {
					fmt.Fprintf(a.Stdout, "wrote %s\n", mapFile)
				}
			}
			srcMap, err := animcore.DetectRigBoneMap(srcDoc)
			if err == nil {
				err = writeBoneMap(srcMap.Bones)
			}
			if err != nil {
				return fail(err)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		default:
			srcDoc, err := climesh.LoadGLTFModel(inPath)
			if err != nil {
				return fail(err)
			}
			bm, err := animcore.DetectRigBoneMap(srcDoc)
			if err != nil {
				return fail(err)
			}
			doc.RigBoneMap = &bm
			if mapFile != "" {
				if err := climesh.WriteJSONFile(mapFile, bm); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s: convention=%s mapped=%d/%d core=%d/%d confidence=%.2f\n",
					inPath, bm.DetectedConvention, bm.MappedCount, bm.TotalJoints,
					bm.CoreMappedCount, len(animcore.CoreHumanoidSlots), bm.Confidence)
				if len(bm.MissingCoreBones) > 0 {
					fmt.Fprintf(a.Stdout, "missing core: %s\n", strings.Join(bm.MissingCoreBones, ", "))
				}
				if mapFile != "" {
					fmt.Fprintf(a.Stdout, "wrote %s\n", mapFile)
				}
			}
			if err := writeBoneMap(bm.Bones); err != nil {
				return fail(err)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
	}
}
