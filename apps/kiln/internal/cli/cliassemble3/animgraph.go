package cliassemble3

import (
	"flag"
	"fmt"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var AnimgraphCommand = &cliassemble2.Command{
	Name:    "animgraph",
	Args:    "<clips-dir|clip" + clicore.ModelArgExts + "> [clip2.glb ...]",
	Summary: "Audit animation clip sets for skeleton compatibility, loop continuity and root-motion parity, and export a game animation state machine JSON and optional Mermaid state diagram",
	Define:  defineAnimGraph,
}

func defineAnimGraph(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		template   string
		loopTol    float64
		strict     bool
		mermaidOut string
		out        string
		asJSON     bool
	)
	fs.StringVar(&template, "template", animrootmotion.AnimGraphTemplateFull, "state machine `template`: full, locomotion or combat")
	fs.Float64Var(&loopTol, "loop-tol", animrootmotion.DefaultAnimGraphLoopTol, "maximum allowed start-vs-end pose delta (`rad/m`) for cyclic clips")
	fs.BoolVar(&strict, "strict", false, "exit non-zero if validation errors exist")
	fs.StringVar(&mermaidOut, "mermaid", "", "optional output `file` (.mmd) for a Mermaid stateDiagram-v2 visualization")
	fs.StringVar(&out, "o", "", "optional output `file` (.json) for the exported animation state machine")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("animgraph takes a directory of clips or one or more clip model files")
		}
		normTmpl, ok := animrootmotion.ValidAnimGraphTemplate(template)
		if !ok {
			return clicore.Usagef("-template must be full, locomotion or combat, got %q", template)
		}
		if loopTol < 0 || math.IsNaN(loopTol) || math.IsInf(loopTol, 0) {
			return clicore.Usagef("-loop-tol must be finite and nonnegative, got %v", loopTol)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".json") {
			return clicore.Usagef("-o %q must end with .json", out)
		}

		doc := clicore.AnimgraphResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animgraph"},
			Strict:     strict,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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
					// A directory gives the files that carry clips: glTF, FBX, USD and Collada.
					switch strings.ToLower(filepath.Ext(ent.Name())) {
					case ".glb", ".gltf", ".fbx", ".usda", ".usdz", ".usd", ".dae":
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
			return fail(fmt.Errorf("no .glb, .gltf, .fbx, USD or Collada files found in %v", args))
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

		if out != "" {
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
			if out != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", out)
			}
			if mermaidOut != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", mermaidOut)
			}
		}

		if strict && !graph.Validation.Valid {
			doc.Error = fmt.Sprintf("clip-set validation failed with %d error(s)", graph.Validation.ErrorCount)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
	return a.FinishReport(c.Json, &doc, &doc.JSONResult, nil)
}
