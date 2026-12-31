package cliassemble3

import (
	"flag"
	"fmt"
	iofs "io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

var AnimgraphCommand = &cliassemble2.Command{
	Name:    "animgraph",
	Args:    "[<clips-dir|clip" + clicore.ModelArgExts + "> ...]",
	Summary: "Audit animation clip sets for skeleton compatibility, loop continuity and root-motion parity, and export a game animation state machine as Kiln JSON or an NSGo Game animgraph, with an optional Mermaid state diagram",
	Define:  defineAnimGraph,
}

func defineAnimGraph(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		template   string
		loopTol    float64
		strict     bool
		mermaidOut string
		out        string
		format     string
		rigPath    string
		modifiers  string
		asJSON     bool
	)
	fs.StringVar(&template, "template", animrootmotion.AnimGraphTemplateFull, "state machine `template`: full, locomotion or combat")
	fs.Float64Var(&loopTol, "loop-tol", animrootmotion.DefaultAnimGraphLoopTol, "maximum allowed start-vs-end pose delta (`rad/m`) for cyclic clips")
	fs.BoolVar(&strict, "strict", false, "exit non-zero if validation errors exist")
	fs.StringVar(&mermaidOut, "mermaid", "", "optional output `file` (.mmd) for a Mermaid stateDiagram-v2 visualization")
	fs.StringVar(&out, "o", "", "output `file` for the exported animation state machine: .json, or for -format nsgo .animgraph.yaml (default <rig>.animgraph.yaml beside the rig)")
	fs.StringVar(&format, "format", "json", "output `format`: json (Kiln's engine-neutral state machine) or nsgo (an NSGo Game animgraph resource over -rig)")
	fs.StringVar(&rigPath, "rig", "", "the rigged model `file` whose clips an -format nsgo graph plays, by name; without clip inputs its own clips are the clip set")
	fs.StringVar(&modifiers, "modifiers", "", "comma-separated post-animation modifier `kinds` for -format nsgo, filled in from the rig's humanoid bones: foot (foot placement), ik (arm and leg IK chains with the rig's ragdoll joint limits), lookat (the head) and springs (the rig's VRMC_springBone chains)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		nsgo := false
		switch format {
		case "json":
			if rigPath != "" {
				return clicore.Usagef("-rig applies to -format nsgo")
			}
		case "nsgo":
			nsgo = true
			if rigPath == "" {
				return clicore.Usagef("-format nsgo needs -rig, the model whose clips the graph plays")
			}
		default:
			return clicore.Usagef("-format must be json or nsgo, got %q", format)
		}
		var kinds []string
		for k := range strings.SplitSeq(modifiers, ",") {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			if !slices.Contains(animrootmotion.NSGoModifierKinds, k) {
				return clicore.Usagef("-modifiers takes %s, got %q", strings.Join(animrootmotion.NSGoModifierKinds, ", "), k)
			}
			if !slices.Contains(kinds, k) {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) > 0 && !nsgo {
			return clicore.Usagef("-modifiers applies to -format nsgo")
		}
		if len(args) == 0 && !nsgo {
			return clicore.Usagef("animgraph takes a directory of clips or one or more clip model files")
		}
		if len(args) == 0 {
			args = []string{rigPath}
		}
		normTmpl, ok := animrootmotion.ValidAnimGraphTemplate(template)
		if !ok {
			return clicore.Usagef("-template must be full, locomotion or combat, got %q", template)
		}
		if loopTol < 0 || math.IsNaN(loopTol) || math.IsInf(loopTol, 0) {
			return clicore.Usagef("-loop-tol must be finite and nonnegative, got %v", loopTol)
		}
		if nsgo {
			if out == "" {
				out = strings.TrimSuffix(rigPath, filepath.Ext(rigPath)) + ".animgraph.yaml"
			}
			if !animclipedit.IsGraphFile(out) {
				return clicore.Usagef("-o %q must end with .animgraph.yaml for -format nsgo", out)
			}
		} else if out != "" && !strings.EqualFold(filepath.Ext(out), ".json") {
			return clicore.Usagef("-o %q must end with .json", out)
		}

		doc := clicore.AnimgraphResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animgraph"},
			Strict:     strict,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		var paths []string
		for _, arg := range args {
			info, err := os.Stat(arg)
			if err != nil {
				return fail(err)
			}
			if info.IsDir() {
				entries, err := os.ReadDir(arg)
				if err != nil {
					return fail(err)
				}
				var dirFiles []string
				for _, ent := range entries {
					if ent.IsDir() {
						continue
					}
					// A directory gives the files that carry clips: glTF, FBX, USD, Collada and Blender.
					switch strings.ToLower(filepath.Ext(ent.Name())) {
					case ".glb", ".gltf", ".fbx", ".usda", ".usdc", ".usdz", ".usd", ".dae", ".blend":
						dirFiles = append(dirFiles, filepath.Join(arg, ent.Name()))
					}
				}
				slices.Sort(dirFiles)
				paths = append(paths, dirFiles...)
				continue
			}
			if !clicore.IsMeshModel(arg) {
				return clicore.Usagef("animgraph input %q must be a directory or a model file (%s)", arg, clicore.ModelArgExts)
			}
			paths = append(paths, arg)
		}
		if len(paths) == 0 {
			return fail(fmt.Errorf("no .glb, .gltf, .fbx, USD, Collada or .blend files found in %v", args))
		}
		doc.Inputs = paths

		sources := make([]animrootmotion.AnimGraphClipSource, 0, len(paths))
		for _, p := range paths {
			model, err := climesh.LoadGLTFModel(p)
			if err != nil {
				return fail(err)
			}
			sources = append(sources, animrootmotion.AnimGraphClipSource{
				Path:     p,
				Document: model,
			})
		}

		graph, err := animrootmotion.BuildAnimGraph(sources, animrootmotion.AnimGraphOptions{
			Template: normTmpl,
			LoopTol:  loopTol,
		})
		if err != nil {
			return fail(err)
		}
		doc.AnimGraphDocument = &graph

		if nsgo {
			res, data, err := buildNSGoGraph(graph, rigPath, out, kinds)
			if err != nil {
				return fail(err)
			}
			doc.NSGo = &res
			if res.ErrorCount > 0 {
				doc.Error = fmt.Sprintf("the NSGo Game graph has %d error(s), so %s was not written", res.ErrorCount, out)
			} else if err := mediaexr.WriteFile(out, data); err != nil {
				return fail(err)
			} else {
				doc.Output = out
			}
		} else if out != "" {
			if err := climesh.WriteJSONFile(out, graph); err != nil {
				return fail(err)
			}
			doc.Output = out
		}
		if mermaidOut != "" {
			mmd := animrootmotion.FormatAnimGraphMermaid(graph)
			if err := mediaexr.WriteFile(mermaidOut, []byte(mmd)); err != nil {
				return fail(err)
			}
			doc.MermaidFile = mermaidOut
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "animgraph (%s): entry=%s clips=%d states=%d blendspaces=%d transitions=%d errors=%d warnings=%d\n",
				graph.Template, graph.Entry, len(graph.Clips), len(graph.States), len(graph.BlendSpaces), len(graph.Transitions),
				graph.Validation.ErrorCount, graph.Validation.WarningCount)
			for _, iss := range graph.Validation.Issues {
				fmt.Fprintf(a.Stdout, "  [%s] %s: %s\n", iss.Severity, iss.Code, iss.Message)
			}
			if n := doc.NSGo; n != nil {
				mods := ""
				if len(n.Modifiers) > 0 {
					mods = " modifiers=" + strings.Join(n.Modifiers, ",")
				}
				fmt.Fprintf(a.Stdout, "nsgo graph (model %s): layers=%s states=%s%s errors=%d warnings=%d\n", n.Model, strings.Join(n.Layers, ","), strings.Join(n.States, ","), mods, n.ErrorCount, n.WarningCount)
				for _, iss := range n.Issues {
					fmt.Fprintf(a.Stdout, "  [%s] %s: %s\n", iss.Severity, iss.Code, iss.Message)
				}
			}
			if doc.Output != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", doc.Output)
			}
			if mermaidOut != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", mermaidOut)
			}
		}

		if strict && !graph.Validation.Valid && doc.Error == "" {
			doc.Error = fmt.Sprintf("clip-set validation failed with %d error(s)", graph.Validation.ErrorCount)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// buildNSGoGraph writes graph as an NSGo Game animation graph over the rig at rigPath for the file out, with the post-animation modifiers of kinds, and loads the result back with NSGo Game's parser and anim3d against the rig, as the game will. It returns the encoded graph only when the graph has no errors.
func buildNSGoGraph(graph animrootmotion.AnimGraphDocument, rigPath, out string, kinds []string) (animrootmotion.NSGoAnimGraph, []byte, error) {
	var none animrootmotion.NSGoAnimGraph
	rig, err := animclipedit.LoadGraphModel(rigPath)
	if err != nil {
		return none, nil, fmt.Errorf("-rig: %w", err)
	}
	model, err := graphModelRef(out, rigPath)
	if err != nil {
		return none, nil, err
	}
	res := animrootmotion.BuildNSGoAnimGraph(graph, rig, model)
	if res.ErrorCount == 0 && len(kinds) > 0 {
		var joints []collision.RagdollJoint
		if slices.Contains(kinds, animrootmotion.NSGoModifierIK) || slices.Contains(kinds, animrootmotion.NSGoModifierLookAt) {
			// The joint limits are kiln collision -ragdoll's, fitted to the rig's skin as kiln ragdoll fits them; a rig without a skin to fit gets none.
			sc, ds, _, err := cliassemble2.LoadModelGLB(rigPath, clicore.ModelVars{})
			if err != nil {
				return none, nil, fmt.Errorf("-rig: %w", err)
			}
			if !diag.HasErrors(ds) {
				if rag, err := clicore.FitRagdoll(sc, collision.DefaultRagdollMass); err == nil {
					joints = rag.Joints
				}
			}
		}
		res.AddModifiers(rig, kinds, joints)
	}
	if res.ErrorCount > 0 || res.Graph == nil {
		return res, nil, nil
	}
	data, err := resource.Encode(res.Graph)
	if err != nil {
		return none, nil, fmt.Errorf("encode the NSGo Game graph: %w", err)
	}
	if _, _, ds := animclipedit.CheckGraph(out, data, rigPath); len(ds) > 0 {
		return none, nil, fmt.Errorf("NSGo Game rejects the graph written for %s: %s", rigPath, ds[0].Message)
	}
	return res, data, nil
}

// graphModelRef is the model path a graph at graphFile names rigPath by: relative to the graph's directory, or to the nearest directory above it that holds the rig, which animclipedit.GraphModelPath resolves back the way NSGo Game projects name paths from their root.
func graphModelRef(graphFile, rigPath string) (string, error) {
	g, err := filepath.Abs(graphFile)
	if err != nil {
		return "", err
	}
	r, err := filepath.Abs(rigPath)
	if err != nil {
		return "", err
	}
	for dir := filepath.Dir(g); ; dir = filepath.Dir(dir) {
		if rel, err := filepath.Rel(dir, r); err == nil && iofs.ValidPath(filepath.ToSlash(rel)) && rel != "." {
			return filepath.ToSlash(rel), nil
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("-rig %s is on no path below a directory of -o %s, so the graph cannot name it as its model", rigPath, graphFile)
		}
	}
}

// checkGraph is kiln check of an NSGo Game animation graph: the graph validated against its model as game check does, with its findings located in the graph file.
func checkGraph(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, path string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "json" && f.Name != "report" && f.Name != "report-out" {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return clicore.Usagef("%s is an animation graph, which check validates against its model and takes only -json, -report and -report-out; %s apply to scenes and models", path, strings.Join(bad, ", "))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, _, ds := animclipedit.CheckGraph(path, data, "")
	doc := CheckResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", Diagnostics: ds}, Scene: path}
	doc.looked = []string{"the graph", "its clips"}
	return doc.finish(a, c.Json, "")
}
