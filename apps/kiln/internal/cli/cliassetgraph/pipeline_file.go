package cliassetgraph

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// stepLookup is lookup, reached through a variable because the command table lookup reads holds kiln pipeline itself.
var stepLookup func(name string) *cliassemble2.Command

// stepUnknown is unknownCommand, reached the same way.
var stepUnknown func(name string, args []string) error

func init() { stepLookup, stepUnknown = Lookup, unknownCommand }

// stepCommand returns the command a step runs, given its command and args: a command of the table, or a generator, named gen <family> <kind> by the command alone or by gen and args that start with the family and kind. When there is none, msg says why.
func stepCommand(command string, args []string) (c *cliassemble2.Command, msg string) {
	words := strings.Fields(command)
	if len(words) > 0 && words[0] == clikit.GenCommand {
		all := append(slices.Clone(words[1:]), args...)
		if len(all) > 0 && cligen.IsFamily(all[0]) {
			g, _, err := cligen.Resolve(all)
			if err != nil {
				return nil, err.Error()
			}
			return g.Named(), ""
		}
	}
	if len(words) == 1 {
		if c := stepLookup(command); c != nil {
			return c, ""
		}
		return nil, stepUnknown(command, args).Error()
	}
	return nil, fmt.Sprintf("unknown command %q", command)
}

// loadPipeline reads and validates the pipeline file at file. Every mistake it finds is a diagnostic with its line; the error is for a file it cannot read.
func loadPipeline(file string) (*clicore.Pipeline, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var ds []diag.Diagnostic
	report := func(line int, format string, args ...any) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: clicore.PipelineCode, Stage: diag.StageSchema, File: file, Line: line, Message: fmt.Sprintf(format, args...)})
	}
	raws := clicore.ParsePipelineYAML(raw, report)
	if len(ds) > 0 {
		return nil, ds, nil
	}
	if len(raws) == 0 {
		report(0, "the pipeline has no steps")
		return nil, ds, nil
	}
	p := &clicore.Pipeline{File: file, Root: filepath.Dir(file), ByName: map[string]*clicore.PipelineStep{}}
	steps := make([]*clicore.PipelineStep, len(raws))
	outputs := map[string]clicore.OutputClaim{}
	for i, r := range raws {
		s := &clicore.PipelineStep{Name: r.Name, Line: r.Line, Command: r.Command, Args: clicore.NormaliseStepArgs(r.Args)}
		steps[i] = s
		p.ByName[s.Name] = s
		switch c, msg := stepCommand(r.Command, s.Args); {
		case r.Command == "":
			report(r.Line, "step %s has no command", r.Name)
		case c == nil:
			report(r.CommandLine, "step %s: %s", r.Name, msg)
		case c.NoStep != "":
			report(r.CommandLine, "step %s: %s cannot be a step: %s", r.Name, r.Command, c.NoStep)
		}
		if len(r.Outputs) == 0 {
			report(r.Line, "step %s lists no outputs", r.Name)
		}
		for _, o := range r.Outputs {
			rel, err := p.OutputPath(o.Path)
			if err != nil {
				report(o.Line, "step %s: output %s %v", r.Name, o.Path, err)
				continue
			}
			for prev, c := range outputs {
				if prev == rel || clicore.Within(rel, prev) || clicore.Within(prev, rel) {
					report(o.Line, "step %s writes %s, which step %s (line %d) also writes", r.Name, rel, c.Step, c.Line)
				}
			}
			outputs[rel] = clicore.OutputClaim{Step: r.Name, Line: o.Line}
			s.Outputs = append(s.Outputs, rel)
		}
		slices.Sort(s.Outputs)
	}
	for i, r := range raws {
		s := steps[i]
		deps := map[string]bool{}
		for _, d := range r.Deps {
			switch {
			case p.ByName[d.Path] == nil:
				report(d.Line, "step %s: deps names %s, which is not a step", r.Name, d.Path)
			case d.Path == r.Name:
				report(d.Line, "step %s depends on itself", r.Name)
			default:
				deps[d.Path] = true
			}
		}
		seen := map[string]bool{}
		for _, in := range r.Inputs {
			matches, err := p.ExpandInput(in.Path, outputs)
			if err != nil {
				report(in.Line, "step %s: input %s %v", r.Name, in.Path, err)
				continue
			}
			for _, m := range matches {
				if seen[m] {
					continue
				}
				seen[m] = true
				s.Inputs = append(s.Inputs, m)
				// A step that writes the input, a file inside it or the directory holding it runs first.
				written := false
				for o, c := range outputs {
					if o != m && !clicore.Within(m, o) && !clicore.Within(o, m) {
						continue
					}
					written = true
					if c.Step == r.Name {
						report(in.Line, "step %s reads %s, which it writes itself", r.Name, m)
					} else {
						deps[c.Step] = true
					}
				}
				if !written {
					if _, err := os.Stat(p.Abs(m)); err != nil {
						report(in.Line, "step %s: input %s does not exist and no step writes it", r.Name, m)
					}
				}
			}
		}
		slices.Sort(s.Inputs)
		for d := range deps {
			s.Deps = append(s.Deps, d)
		}
		slices.Sort(s.Deps)
	}
	if len(ds) > 0 {
		slices.SortStableFunc(ds, func(a, b diag.Diagnostic) int { return cmp.Or(a.Line-b.Line, strings.Compare(a.Message, b.Message)) })
		return nil, ds, nil
	}
	order, cycle := clicore.TopoOrder(steps)
	if cycle != nil {
		report(cycle[0].Line, "the steps depend on one another in a cycle: %s", strings.Join(clicore.StepNames(cycle), " -> "))
		return nil, ds, nil
	}
	p.Steps = order
	return p, nil, nil
}
