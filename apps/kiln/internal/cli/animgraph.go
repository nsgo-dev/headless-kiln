package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var animgraphCommand = &command{
	name:    "animgraph",
	args:    "<clips-dir|clip.glb> [clip2.glb ...]",
	summary: "Audit animation clip sets for skeleton compatibility, loop continuity and root-motion parity, and export a game animation state machine JSON and optional Mermaid state diagram",
	define:  defineAnimGraph,
}

type animgraphResult struct {
	result
	Inputs      []string `json:"inputs"`
	Output      string   `json:"output,omitempty"`
	MermaidFile string   `json:"mermaidFile,omitempty"`
	Strict      bool     `json:"strict,omitempty"`
	*animrootmotion.AnimGraphDocument
}

func defineAnimGraph(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("animgraph takes a directory of .glb clips or one or more .glb/.gltf clip paths")
		}
		normTmpl, ok := animrootmotion.ValidAnimGraphTemplate(template)
		if !ok {
			return usagef("-template must be full, locomotion or combat, got %q", template)
		}
		if loopTol < 0 || math.IsNaN(loopTol) || math.IsInf(loopTol, 0) {
			return usagef("-loop-tol must be finite and nonnegative, got %v", loopTol)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".json") {
			return usagef("-o %q must end with .json", out)
		}

		doc := animgraphResult{
			result: result{Version: jsonVersion, Command: "animgraph"},
			Strict: strict,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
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
					ext := strings.ToLower(filepath.Ext(ent.Name()))
					if ext == ".glb" || ext == ".gltf" {
						dirFiles = append(dirFiles, filepath.Join(arg, ent.Name()))
					}
				}
				slices.Sort(dirFiles)
				paths = append(paths, dirFiles...)
				continue
			}
			ext := strings.ToLower(filepath.Ext(arg))
			if ext != ".glb" && ext != ".gltf" {
				return usagef("animgraph input %q must be a directory or a .glb/.gltf file", arg)
			}
			paths = append(paths, arg)
		}
		if len(paths) == 0 {
			return fail(fmt.Errorf("no .glb or .gltf files found in %v", args))
		}
		doc.Inputs = paths

		sources := make([]animrootmotion.AnimGraphClipSource, 0, len(paths))
		for _, p := range paths {
			model, err := loadGLTFModel(p)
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
			if err := writeJSONFile(out, graph); err != nil {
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
			fmt.Fprintf(a.stdout, "animgraph (%s): entry=%s clips=%d states=%d blendspaces=%d transitions=%d errors=%d warnings=%d\n",
				graph.Template, graph.Entry, len(graph.Clips), len(graph.States), len(graph.BlendSpaces), len(graph.Transitions),
				graph.Validation.ErrorCount, graph.Validation.WarningCount)
			for _, iss := range graph.Validation.Issues {
				fmt.Fprintf(a.stdout, "  [%s] %s: %s\n", iss.Severity, iss.Code, iss.Message)
			}
			if out != "" {
				fmt.Fprintf(a.stdout, "wrote %s\n", out)
			}
			if mermaidOut != "" {
				fmt.Fprintf(a.stdout, "wrote %s\n", mermaidOut)
			}
		}

		if strict && !graph.Validation.Valid {
			doc.Error = fmt.Sprintf("clip-set validation failed with %d error(s)", graph.Validation.ErrorCount)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// graphSettings is the repeatable -set flag of kiln clip graph.
type graphSettings []animclipedit.GraphSetting

func (s *graphSettings) String() string {
	var parts []string
	for _, v := range *s {
		parts = append(parts, v.Name)
	}
	return strings.Join(parts, ",")
}

func (s *graphSettings) Set(v string) error {
	set, err := animclipedit.ParseGraphSetting(v)
	if err != nil {
		return err
	}
	*s = append(*s, set)
	return nil
}

// checkGraph is kiln check of an NSGo Game animation graph: the graph validated against its model as game check does, with its findings located in the graph file.
func checkGraph(a *app, fs *flag.FlagSet, c *common, path string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "json" {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("%s is an animation graph, which check validates against its model and takes only -json; %s apply to scenes and models", path, strings.Join(bad, ", "))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, _, ds := animclipedit.CheckGraph(path, data, "")
	doc := checkResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: ds}, Scene: path}
	return a.finishReport(c.json, &doc, &doc.result, nil)
}
