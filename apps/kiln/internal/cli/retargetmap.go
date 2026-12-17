package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var retargetmapCommand = &command{
	name:    "retargetmap",
	args:    "<model.glb>",
	summary: "Detect humanoid skeleton naming conventions, rename rigs across engines (Mixamo, Unreal, Unity, Rigify, VRM) and build source-to-target retarget maps",
	define:  defineRetargetmap,
}

type retargetmapResult struct {
	result
	Mode    string `json:"mode"`
	Input   string `json:"input"`
	Target  string `json:"target,omitempty"`
	Output  string `json:"output,omitempty"`
	MapFile string `json:"mapFile,omitempty"`
	*anim.RigBoneMap
	Rename  *anim.RigRenameReport     `json:"rename,omitempty"`
	IKBones *anim.UnrealIKBonesReport `json:"ikBones,omitempty"`
	PairMap *anim.RigPairMap          `json:"pairMap,omitempty"`
}

func defineRetargetmap(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inspect bool
		toConv  string
		out     string
		target  string
		mapFile string
		ikBones bool
		asJSON  bool
	)
	fs.BoolVar(&inspect, "inspect", false, "detect the skeleton's naming convention and map its joints to the 22 canonical humanoid slots and optional fingers (default when neither -to nor -target is given)")
	fs.StringVar(&toConv, "to", "", "rename mapped skeleton joints to target engine `convention`: mixamo, unreal, unity, rigify or vrm")
	fs.StringVar(&out, "o", "", "output `file` (.glb) for -to rename (default <stem>.<convention>.glb)")
	fs.StringVar(&target, "target", "", "target rigged `file` (.glb or .gltf) to compute a direct source-to-target retarget pair map and bone-length scale ratios")
	fs.BoolVar(&ikBones, "add-ik-bones", false, "with -to unreal, add the mannequin's unskinned IK bones under the skeleton root (ik_foot_root > ik_foot_l, ik_foot_r; ik_hand_root > ik_hand_gun > ik_hand_l, ik_hand_r), inserting a root joint above the hips when there is none, and bake their tracks to follow the feet and hands, ik_hand_gun the right hand, in every clip")
	fs.StringVar(&mapFile, "map", "", "write the canonical bone map or source-to-target pair map JSON to `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("retargetmap takes one rigged model file, got %d arguments", len(args))
		}
		inPath := args[0]
		inExt := strings.ToLower(filepath.Ext(inPath))
		if inExt != ".glb" && inExt != ".gltf" {
			return usagef("retargetmap input %q must end with .glb or .gltf", inPath)
		}
		if toConv != "" && target != "" {
			return usagef("-to and -target are mutually exclusive")
		}
		if out != "" && toConv == "" {
			return usagef("-o requires -to <convention>")
		}
		var normConv string
		if toConv != "" {
			var ok bool
			normConv, ok = anim.ValidRigConvention(toConv)
			if !ok {
				return usagef("-to must be one of %s, got %q", strings.Join(anim.StandardRigConventions, ", "), toConv)
			}
			if inExt != ".glb" {
				return usagef("-to rename requires a .glb input, got %q", inPath)
			}
			if out == "" {
				out = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + "." + normConv + ".glb"
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
		}
		if ikBones && normConv != anim.RigConventionUnreal {
			return usagef("-add-ik-bones requires -to unreal")
		}
		if target != "" {
			tExt := strings.ToLower(filepath.Ext(target))
			if tExt != ".glb" && tExt != ".gltf" {
				return usagef("-target %q must end with .glb or .gltf", target)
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

		doc := retargetmapResult{
			result: result{Version: jsonVersion, Command: "retargetmap"},
			Mode:   mode,
			Input:  inPath,
			Target: target,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		switch mode {
		case "rename":
			rawGLB, err := os.ReadFile(inPath)
			if err != nil {
				return fail(err)
			}
			renamedGLB, rep, err := anim.RenameRigGLB(rawGLB, normConv)
			if err != nil {
				return fail(err)
			}
			if ikBones {
				var ikRep anim.UnrealIKBonesReport
				if renamedGLB, ikRep, err = anim.AddUnrealIKBones(renamedGLB); err != nil {
					return fail(err)
				}
				doc.IKBones = &ikRep
			}
			if err := media.WriteFile(out, renamedGLB); err != nil {
				return fail(err)
			}
			doc.Output = out
			doc.Rename = &rep
			if mapFile != "" {
				if err := writeJSONFile(mapFile, rep.BoneMap); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%s -> %s: %d renamed, %d unchanged, %d/%d core mapped, confidence %.2f)\n",
					out, rep.SourceConvention, rep.TargetConvention, rep.RenamedCount, rep.UnchangedCount,
					rep.BoneMap.CoreMappedCount, len(anim.CoreHumanoidSlots), rep.BoneMap.Confidence)
				if doc.IKBones != nil {
					fmt.Fprintf(a.stdout, "added %d IK bones under %s, baked into %d clips\n", len(doc.IKBones.Bones), doc.IKBones.Root, doc.IKBones.Clips)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)

		case "pair":
			srcDoc, err := loadGLTFModel(inPath)
			if err != nil {
				return fail(err)
			}
			dstDoc, err := loadGLTFModel(target)
			if err != nil {
				return fail(err)
			}
			pairMap, err := anim.BuildRigPairMap(srcDoc, dstDoc)
			if err != nil {
				return fail(err)
			}
			doc.PairMap = &pairMap
			if mapFile != "" {
				if err := writeJSONFile(mapFile, pairMap); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%s) -> %s (%s): %d pairs (%d/%d core), hips=%.3f arm=%.3f leg=%.3f\n",
					inPath, pairMap.SourceConvention, target, pairMap.TargetConvention,
					pairMap.MatchedCount, pairMap.CoreMatchedCount, len(anim.CoreHumanoidSlots),
					pairMap.ScaleRatios.HipsHeightRatio, pairMap.ScaleRatios.ArmLengthRatio, pairMap.ScaleRatios.LegLengthRatio)
				if mapFile != "" {
					fmt.Fprintf(a.stdout, "wrote %s\n", mapFile)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)

		default:
			srcDoc, err := loadGLTFModel(inPath)
			if err != nil {
				return fail(err)
			}
			bm, err := anim.DetectRigBoneMap(srcDoc)
			if err != nil {
				return fail(err)
			}
			doc.RigBoneMap = &bm
			if mapFile != "" {
				if err := writeJSONFile(mapFile, bm); err != nil {
					return fail(err)
				}
				doc.MapFile = mapFile
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s: convention=%s mapped=%d/%d core=%d/%d confidence=%.2f\n",
					inPath, bm.DetectedConvention, bm.MappedCount, bm.TotalJoints,
					bm.CoreMappedCount, len(anim.CoreHumanoidSlots), bm.Confidence)
				if len(bm.MissingCoreBones) > 0 {
					fmt.Fprintf(a.stdout, "missing core: %s\n", strings.Join(bm.MissingCoreBones, ", "))
				}
				if mapFile != "" {
					fmt.Fprintf(a.stdout, "wrote %s\n", mapFile)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)
		}
	}
}

func loadGLTFModel(path string) (*gltf.Document, error) {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", path, err)
		}
		return doc, nil
	}
	doc, err := gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return doc, nil
}

func writeJSONFile(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	return media.WriteFile(path, buf.Bytes())
}
