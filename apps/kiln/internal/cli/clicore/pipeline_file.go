package clicore

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// pipelineStateDir is the directory beside a pipeline file that holds its manifests.
const pipelineStateDir = ".kiln-pipeline"

// pipelineCode is the code of every finding about a pipeline file, and pipelineStepCode that of a step that failed.
const (
	PipelineCode     = "pipeline"
	PipelineStepCode = "pipeline-step"
)

var stepNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// pipeline is a parsed and validated pipeline file.
type Pipeline struct {
	// file is the pipeline file as given, root its directory, which every path of the file is relative to.
	File, Root string `json:"-" yaml:"-" xml:"-"`
	// steps are in topological order, ties kept in the file's order.
	Steps  []*PipelineStep `json:"-" yaml:"-" xml:"-"`
	ByName map[string]*PipelineStep
}

// pipelineStep is one step of a pipeline. Paths are relative to the pipeline's directory, with forward slashes.
type PipelineStep struct {
	Name    string `json:"-" yaml:"-" xml:"-"`
	Line    int    `json:"-" yaml:"-" xml:"-"`
	Command string
	// args are the command's arguments, normalised: trimmed, with --flag written -flag.
	Args []string `json:"-" yaml:"-" xml:"-"`
	// inputs are the files and directories the step reads, its globs expanded, sorted; outputs those it writes, sorted.
	Inputs, Outputs []string `json:"-" yaml:"-" xml:"-"`
	// deps are the steps that run first: those the file names and those that write one of the step's inputs, sorted.
	Deps []string `json:"-" yaml:"-" xml:"-"`
}

// manifestPath is where the pipeline keeps what each step last built.
func (p *Pipeline) ManifestPath() string {
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(p.File), ".yaml"), ".yml")
	return filepath.Join(p.Root, pipelineStateDir, stem+".json")
}

// abs returns the file path of rel, a path of the pipeline file.
func (p *Pipeline) Abs(rel string) string {
	return filepath.Join(p.Root, filepath.FromSlash(rel))
}

// outputClaim is the step that writes an output, and the line that lists it.
type OutputClaim struct {
	Step string `json:"-" yaml:"-" xml:"-"`
	Line int    `json:"-" yaml:"-" xml:"-"`
}

// pathSpec is one path the file lists, with its line.
type pathSpec struct {
	Path string `json:"-" yaml:"-" xml:"-"`
	Line int    `json:"-" yaml:"-" xml:"-"`
}

// rawStep is a step as written, before its paths are resolved.
type rawStep struct {
	Name                  string `json:"-" yaml:"-" xml:"-"`
	Line                  int    `json:"-" yaml:"-" xml:"-"`
	Command               string `json:"-" yaml:"-" xml:"-"`
	CommandLine           int    `json:"-" yaml:"-" xml:"-"`
	Args                  []string
	Inputs, Outputs, Deps []pathSpec `json:"-" yaml:"-" xml:"-"`
}

// parsePipelineYAML decodes the pipeline file's steps in their order, reporting every unknown key and value of the wrong kind with its line.
func ParsePipelineYAML(raw []byte, report func(line int, format string, args ...any)) []rawStep {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		report(yamlErrLine(err), "%v", err)
		return nil
	}
	if len(doc.Content) == 0 {
		report(0, "the pipeline file is empty")
		return nil
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		report(top.Line, "the pipeline file must be a mapping with steps")
		return nil
	}
	var stepsNode *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i]
		if k.Value != "steps" {
			report(k.Line, "unknown key %s: a pipeline file has steps", k.Value)
			continue
		}
		stepsNode = top.Content[i+1]
	}
	if stepsNode == nil {
		report(top.Line, "the pipeline file has no steps")
		return nil
	}
	if stepsNode.Kind != yaml.MappingNode {
		report(stepsNode.Line, "steps must map each step's name to the step")
		return nil
	}
	var steps []rawStep
	names := map[string]int{}
	for i := 0; i+1 < len(stepsNode.Content); i += 2 {
		k, v := stepsNode.Content[i], stepsNode.Content[i+1]
		r := rawStep{Name: k.Value, Line: k.Line}
		if !stepNameRE.MatchString(r.Name) {
			report(k.Line, "step name %q may hold only letters, digits, '.', '_' and '-'", r.Name)
		}
		if prev, dup := names[r.Name]; dup {
			report(k.Line, "step %s is defined twice, first on line %d", r.Name, prev)
		}
		names[r.Name] = k.Line
		if v.Kind != yaml.MappingNode {
			report(v.Line, "step %s must be a mapping with command, args, inputs, outputs and deps", r.Name)
			continue
		}
		for j := 0; j+1 < len(v.Content); j += 2 {
			fk, fv := v.Content[j], v.Content[j+1]
			switch fk.Value {
			case "command":
				if fv.Kind != yaml.ScalarNode {
					report(fv.Line, "step %s: command must be a kiln command's name", r.Name)
					continue
				}
				r.Command, r.CommandLine = strings.TrimSpace(fv.Value), fv.Line
			case "args", "inputs", "outputs", "deps":
				list, ok := scalarList(fv)
				if !ok {
					report(fv.Line, "step %s: %s must be a list of strings", r.Name, fk.Value)
					continue
				}
				switch fk.Value {
				case "args":
					for _, a := range list {
						r.Args = append(r.Args, a.Path)
					}
				case "inputs":
					r.Inputs = list
				case "outputs":
					r.Outputs = list
				case "deps":
					r.Deps = list
				}
			default:
				report(fk.Line, "step %s: unknown key %s: a step has command, args, inputs, outputs and deps", r.Name, fk.Value)
			}
		}
		steps = append(steps, r)
	}
	return steps
}

// scalarList returns the items of a YAML sequence of scalars with their lines.
func scalarList(n *yaml.Node) ([]pathSpec, bool) {
	if n.Kind != yaml.SequenceNode {
		return nil, false
	}
	out := make([]pathSpec, 0, len(n.Content))
	for _, c := range n.Content {
		if c.Kind != yaml.ScalarNode {
			return nil, false
		}
		out = append(out, pathSpec{Path: c.Value, Line: c.Line})
	}
	return out, true
}

var yamlLineRE = regexp.MustCompile(`line (\d+)`)

// yamlErrLine returns the line a YAML syntax error names, or 0.
func yamlErrLine(err error) int {
	if m := yamlLineRE.FindStringSubmatch(err.Error()); m != nil {
		line, _ := strconv.Atoi(m[1])
		return line
	}
	return 0
}

// normaliseStepArgs trims each argument and writes a --flag as -flag, which kiln's flag parsing treats alike, so the two spellings key a step alike.
func NormaliseStepArgs(args []string) []string {
	out := make([]string, len(args))
	flags := true
	for i, a := range args {
		a = strings.TrimSpace(a)
		if a == "--" {
			flags = false
		} else if flags && strings.HasPrefix(a, "--") {
			a = a[1:]
		}
		out[i] = a
	}
	return out
}

// outputPath returns an output's path relative to the pipeline's directory, which it must lie inside.
func (p *Pipeline) OutputPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("is empty")
	}
	if strings.ContainsAny(raw, "*?[") {
		return "", errors.New("is a glob; an output names one file or directory")
	}
	rel, err := p.relPath(raw)
	if err != nil {
		return "", err
	}
	switch {
	case rel == "." || rel == ".." || strings.HasPrefix(rel, "../"):
		return "", fmt.Errorf("is outside the pipeline's directory %s", p.Root)
	case rel == pipelineStateDir || Within(rel, pipelineStateDir):
		return "", fmt.Errorf("is inside %s, where the pipeline keeps its manifests", pipelineStateDir)
	}
	if self, err := p.relPath(filepath.Base(p.File)); err == nil && (rel == self || Within(self, rel)) {
		return "", errors.New("would overwrite the pipeline file")
	}
	return rel, nil
}

// relPath returns raw, absolute or relative to the pipeline's directory, as a clean relative path with forward slashes.
func (p *Pipeline) relPath(raw string) (string, error) {
	native := filepath.FromSlash(raw)
	if !filepath.IsAbs(native) {
		return path.Clean(filepath.ToSlash(native)), nil
	}
	rootAbs, err := filepath.Abs(p.Root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, native)
	if err != nil {
		return "", fmt.Errorf("is outside the pipeline's directory %s", p.Root)
	}
	return filepath.ToSlash(rel), nil
}

// expandInput returns the paths an input names: itself, or for a glob every file and directory it matches on disk and every output it matches, sorted.
func (p *Pipeline) ExpandInput(raw string, outputs map[string]OutputClaim) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("is empty")
	}
	rel, err := p.relPath(raw)
	if err != nil {
		return nil, err
	}
	if !strings.ContainsAny(raw, "*?[") {
		return []string{rel}, nil
	}
	if _, err := path.Match(rel, ""); err != nil {
		return nil, fmt.Errorf("is not a valid glob: %v", err)
	}
	found := map[string]bool{}
	matches, err := filepath.Glob(p.Abs(rel))
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		r, err := filepath.Rel(p.Root, m)
		if err != nil {
			return nil, err
		}
		r = filepath.ToSlash(r)
		if r != pipelineStateDir && !Within(r, pipelineStateDir) {
			found[r] = true
		}
	}
	for o := range outputs {
		if ok, _ := path.Match(rel, o); ok {
			found[o] = true
		}
	}
	if len(found) == 0 {
		return nil, errors.New("matches nothing; to read files an earlier step writes into a directory, list that directory")
	}
	out := make([]string, 0, len(found))
	for m := range found {
		out = append(out, m)
	}
	slices.Sort(out)
	return out, nil
}

// within reports whether the relative path child lies inside the directory dir.
func Within(child, dir string) bool {
	return strings.HasPrefix(child, dir+"/")
}

// topoOrder returns steps so each comes after its deps, ties kept in the given order, or the steps of a cycle when there is one.
func TopoOrder(steps []*PipelineStep) (order, cycle []*PipelineStep) {
	index := map[string]int{}
	for i, s := range steps {
		index[s.Name] = i
	}
	waiting := make([]int, len(steps))
	users := make([][]int, len(steps))
	for i, s := range steps {
		waiting[i] = len(s.Deps)
		for _, d := range s.Deps {
			users[index[d]] = append(users[index[d]], i)
		}
	}
	done := make([]bool, len(steps))
	for len(order) < len(steps) {
		next := -1
		for i := range steps {
			if !done[i] && waiting[i] == 0 {
				next = i
				break
			}
		}
		if next < 0 {
			return nil, findCycle(steps, index, done)
		}
		done[next] = true
		order = append(order, steps[next])
		for _, u := range users[next] {
			waiting[u]--
		}
	}
	return order, nil
}

// findCycle returns one cycle among the steps not done, which all wait on one another, closed by its first step.
func findCycle(steps []*PipelineStep, index map[string]int, done []bool) []*PipelineStep {
	start := slices.Index(done, false)
	seen := map[int]int{}
	var walk []*PipelineStep
	for i := start; ; {
		if at, ok := seen[i]; ok {
			return append(walk[at:], steps[i])
		}
		seen[i] = len(walk)
		walk = append(walk, steps[i])
		for _, d := range steps[i].Deps {
			if j := index[d]; !done[j] {
				i = j
				break
			}
		}
	}
}

func StepNames(steps []*PipelineStep) []string {
	names := make([]string, len(steps))
	for i, s := range steps {
		names[i] = s.Name
	}
	return names
}
