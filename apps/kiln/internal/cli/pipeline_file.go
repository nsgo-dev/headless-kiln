package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// pipelineStateDir is the directory beside a pipeline file that holds its manifests.
const pipelineStateDir = ".kiln-pipeline"

// pipelineCode is the code of every finding about a pipeline file, and pipelineStepCode that of a step that failed.
const (
	pipelineCode     = "pipeline"
	pipelineStepCode = "pipeline-step"
)

var stepNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// stepLookup is lookup, reached through a variable because the command table lookup reads holds kiln pipeline itself.
var stepLookup func(name string) *command

func init() { stepLookup = lookup }

// pipeline is a parsed and validated pipeline file.
type pipeline struct {
	// file is the pipeline file as given, root its directory, which every path of the file is relative to.
	file, root string
	// steps are in topological order, ties kept in the file's order.
	steps  []*pipelineStep
	byName map[string]*pipelineStep
}

// pipelineStep is one step of a pipeline. Paths are relative to the pipeline's directory, with forward slashes.
type pipelineStep struct {
	name    string
	line    int
	command string
	// args are the command's arguments, normalised: trimmed, with --flag written -flag.
	args []string
	// inputs are the files and directories the step reads, its globs expanded, sorted; outputs those it writes, sorted.
	inputs, outputs []string
	// deps are the steps that run first: those the file names and those that write one of the step's inputs, sorted.
	deps []string
}

// manifestPath is where the pipeline keeps what each step last built.
func (p *pipeline) manifestPath() string {
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(p.file), ".yaml"), ".yml")
	return filepath.Join(p.root, pipelineStateDir, stem+".json")
}

// abs returns the file path of rel, a path of the pipeline file.
func (p *pipeline) abs(rel string) string {
	return filepath.Join(p.root, filepath.FromSlash(rel))
}

// outputClaim is the step that writes an output, and the line that lists it.
type outputClaim struct {
	step string
	line int
}

// pathSpec is one path the file lists, with its line.
type pathSpec struct {
	path string
	line int
}

// rawStep is a step as written, before its paths are resolved.
type rawStep struct {
	name                  string
	line                  int
	command               string
	commandLine           int
	args                  []string
	inputs, outputs, deps []pathSpec
}

// loadPipeline reads and validates the pipeline file at file. Every mistake it finds is a diagnostic with its line; the error is for a file it cannot read.
func loadPipeline(file string) (*pipeline, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var ds []diag.Diagnostic
	report := func(line int, format string, args ...any) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: pipelineCode, Stage: diag.StageSchema, File: file, Line: line, Message: fmt.Sprintf(format, args...)})
	}
	raws := parsePipelineYAML(raw, report)
	if len(ds) > 0 {
		return nil, ds, nil
	}
	if len(raws) == 0 {
		report(0, "the pipeline has no steps")
		return nil, ds, nil
	}
	p := &pipeline{file: file, root: filepath.Dir(file), byName: map[string]*pipelineStep{}}
	steps := make([]*pipelineStep, len(raws))
	outputs := map[string]outputClaim{}
	for i, r := range raws {
		s := &pipelineStep{name: r.name, line: r.line, command: r.command, args: normaliseStepArgs(r.args)}
		steps[i] = s
		p.byName[s.name] = s
		switch c := stepLookup(r.command); {
		case r.command == "":
			report(r.line, "step %s has no command", r.name)
		case c == nil:
			report(r.commandLine, "step %s: unknown command %q", r.name, r.command)
		case c.noStep != "":
			report(r.commandLine, "step %s: %s cannot be a step: %s", r.name, r.command, c.noStep)
		}
		if len(r.outputs) == 0 {
			report(r.line, "step %s lists no outputs", r.name)
		}
		for _, o := range r.outputs {
			rel, err := p.outputPath(o.path)
			if err != nil {
				report(o.line, "step %s: output %s %v", r.name, o.path, err)
				continue
			}
			for prev, c := range outputs {
				if prev == rel || within(rel, prev) || within(prev, rel) {
					report(o.line, "step %s writes %s, which step %s (line %d) also writes", r.name, rel, c.step, c.line)
				}
			}
			outputs[rel] = outputClaim{step: r.name, line: o.line}
			s.outputs = append(s.outputs, rel)
		}
		slices.Sort(s.outputs)
	}
	for i, r := range raws {
		s := steps[i]
		deps := map[string]bool{}
		for _, d := range r.deps {
			switch {
			case p.byName[d.path] == nil:
				report(d.line, "step %s: deps names %s, which is not a step", r.name, d.path)
			case d.path == r.name:
				report(d.line, "step %s depends on itself", r.name)
			default:
				deps[d.path] = true
			}
		}
		seen := map[string]bool{}
		for _, in := range r.inputs {
			matches, err := p.expandInput(in.path, outputs)
			if err != nil {
				report(in.line, "step %s: input %s %v", r.name, in.path, err)
				continue
			}
			for _, m := range matches {
				if seen[m] {
					continue
				}
				seen[m] = true
				s.inputs = append(s.inputs, m)
				// A step that writes the input, a file inside it or the directory holding it runs first.
				written := false
				for o, c := range outputs {
					if o != m && !within(m, o) && !within(o, m) {
						continue
					}
					written = true
					if c.step == r.name {
						report(in.line, "step %s reads %s, which it writes itself", r.name, m)
					} else {
						deps[c.step] = true
					}
				}
				if !written {
					if _, err := os.Stat(p.abs(m)); err != nil {
						report(in.line, "step %s: input %s does not exist and no step writes it", r.name, m)
					}
				}
			}
		}
		slices.Sort(s.inputs)
		for d := range deps {
			s.deps = append(s.deps, d)
		}
		slices.Sort(s.deps)
	}
	if len(ds) > 0 {
		slices.SortStableFunc(ds, func(a, b diag.Diagnostic) int { return cmp.Or(a.Line-b.Line, strings.Compare(a.Message, b.Message)) })
		return nil, ds, nil
	}
	order, cycle := topoOrder(steps)
	if cycle != nil {
		report(cycle[0].line, "the steps depend on one another in a cycle: %s", strings.Join(stepNames(cycle), " -> "))
		return nil, ds, nil
	}
	p.steps = order
	return p, nil, nil
}

// parsePipelineYAML decodes the pipeline file's steps in their order, reporting every unknown key and value of the wrong kind with its line.
func parsePipelineYAML(raw []byte, report func(line int, format string, args ...any)) []rawStep {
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
		r := rawStep{name: k.Value, line: k.Line}
		if !stepNameRE.MatchString(r.name) {
			report(k.Line, "step name %q may hold only letters, digits, '.', '_' and '-'", r.name)
		}
		if prev, dup := names[r.name]; dup {
			report(k.Line, "step %s is defined twice, first on line %d", r.name, prev)
		}
		names[r.name] = k.Line
		if v.Kind != yaml.MappingNode {
			report(v.Line, "step %s must be a mapping with command, args, inputs, outputs and deps", r.name)
			continue
		}
		for j := 0; j+1 < len(v.Content); j += 2 {
			fk, fv := v.Content[j], v.Content[j+1]
			switch fk.Value {
			case "command":
				if fv.Kind != yaml.ScalarNode {
					report(fv.Line, "step %s: command must be a kiln command's name", r.name)
					continue
				}
				r.command, r.commandLine = strings.TrimSpace(fv.Value), fv.Line
			case "args", "inputs", "outputs", "deps":
				list, ok := scalarList(fv)
				if !ok {
					report(fv.Line, "step %s: %s must be a list of strings", r.name, fk.Value)
					continue
				}
				switch fk.Value {
				case "args":
					for _, a := range list {
						r.args = append(r.args, a.path)
					}
				case "inputs":
					r.inputs = list
				case "outputs":
					r.outputs = list
				case "deps":
					r.deps = list
				}
			default:
				report(fk.Line, "step %s: unknown key %s: a step has command, args, inputs, outputs and deps", r.name, fk.Value)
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
		out = append(out, pathSpec{path: c.Value, line: c.Line})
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
func normaliseStepArgs(args []string) []string {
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
func (p *pipeline) outputPath(raw string) (string, error) {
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
		return "", fmt.Errorf("is outside the pipeline's directory %s", p.root)
	case rel == pipelineStateDir || within(rel, pipelineStateDir):
		return "", fmt.Errorf("is inside %s, where the pipeline keeps its manifests", pipelineStateDir)
	}
	if self, err := p.relPath(filepath.Base(p.file)); err == nil && (rel == self || within(self, rel)) {
		return "", errors.New("would overwrite the pipeline file")
	}
	return rel, nil
}

// relPath returns raw, absolute or relative to the pipeline's directory, as a clean relative path with forward slashes.
func (p *pipeline) relPath(raw string) (string, error) {
	native := filepath.FromSlash(raw)
	if !filepath.IsAbs(native) {
		return path.Clean(filepath.ToSlash(native)), nil
	}
	rootAbs, err := filepath.Abs(p.root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, native)
	if err != nil {
		return "", fmt.Errorf("is outside the pipeline's directory %s", p.root)
	}
	return filepath.ToSlash(rel), nil
}

// expandInput returns the paths an input names: itself, or for a glob every file and directory it matches on disk and every output it matches, sorted.
func (p *pipeline) expandInput(raw string, outputs map[string]outputClaim) ([]string, error) {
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
	matches, err := filepath.Glob(p.abs(rel))
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		r, err := filepath.Rel(p.root, m)
		if err != nil {
			return nil, err
		}
		r = filepath.ToSlash(r)
		if r != pipelineStateDir && !within(r, pipelineStateDir) {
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
func within(child, dir string) bool {
	return strings.HasPrefix(child, dir+"/")
}

// topoOrder returns steps so each comes after its deps, ties kept in the given order, or the steps of a cycle when there is one.
func topoOrder(steps []*pipelineStep) (order, cycle []*pipelineStep) {
	index := map[string]int{}
	for i, s := range steps {
		index[s.name] = i
	}
	waiting := make([]int, len(steps))
	users := make([][]int, len(steps))
	for i, s := range steps {
		waiting[i] = len(s.deps)
		for _, d := range s.deps {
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
func findCycle(steps []*pipelineStep, index map[string]int, done []bool) []*pipelineStep {
	start := slices.Index(done, false)
	seen := map[int]int{}
	var walk []*pipelineStep
	for i := start; ; {
		if at, ok := seen[i]; ok {
			return append(walk[at:], steps[i])
		}
		seen[i] = len(walk)
		walk = append(walk, steps[i])
		for _, d := range steps[i].deps {
			if j := index[d]; !done[j] {
				i = j
				break
			}
		}
	}
}

func stepNames(steps []*pipelineStep) []string {
	names := make([]string, len(steps))
	for i, s := range steps {
		names[i] = s.name
	}
	return names
}
