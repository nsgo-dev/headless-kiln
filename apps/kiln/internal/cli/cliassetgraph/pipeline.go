package cliassetgraph

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var pipelineCommand = &cliassemble2.Command{
	Name:    "pipeline",
	Args:    "build <file.pipeline.yaml> | graph <file.pipeline.yaml>",
	Summary: "Build a YAML pipeline of kiln steps incrementally, rerunning only the steps whose command, inputs or kiln build changed or whose outputs are missing, keyed by content in a manifest beside the file, or print the order its steps run in",
	Define:  definePipeline,
	NoStep:  "a pipeline cannot run another pipeline",
}

func definePipeline(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		dryRun, force, asJSON bool
		only                  string
		jobs                  int
	)
	fs.BoolVar(&dryRun, "dry-run", false, "build: print which steps would run and why, running none")
	fs.BoolVar(&force, "force", false, "build: rerun every selected step, up to date or not")
	fs.StringVar(&only, "only", "", "build: run only these comma-separated `steps` and the steps they depend on")
	fs.IntVar(&jobs, "j", 1, "build: run up to `N` independent steps at once")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("pipeline needs an operation: build or graph")
		}
		op := args[0]
		allowed, ok := clicore.PipelineFlags[op]
		if !ok {
			return clicore.Usagef("unknown pipeline operation %q: want build or graph", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("pipeline %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if len(args) != 2 {
			return clicore.Usagef("pipeline %s takes one pipeline file, got %d arguments", op, len(args)-1)
		}
		if jobs < 1 {
			return clicore.Usagef("-j must be at least 1, got %d", jobs)
		}
		p, ds, err := loadPipeline(args[1])
		if err != nil {
			return err
		}
		if op == "graph" {
			doc := clicore.PipelineGraphResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "pipeline", Diagnostics: ds}, Pipeline: args[1], Steps: []clicore.PipelineGraphStep{}}
			if p != nil {
				for _, s := range p.Steps {
					doc.Steps = append(doc.Steps, clicore.PipelineGraphStep{Name: s.Name, Command: s.Command, Args: clicore.NonNil(s.Args), Inputs: clicore.NonNil(s.Inputs), Outputs: s.Outputs, Deps: clicore.NonNil(s.Deps)})
				}
			}
			if !asJSON && p != nil {
				clicore.WritePipelineGraph(a.Stdout, p)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc := clicore.PipelineResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "pipeline", Diagnostics: ds}, Pipeline: args[1], DryRun: dryRun, Steps: []clicore.PipelineStepResult{}}
		if p == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		selected, err := p.SelectSteps(only)
		if err != nil {
			return err
		}
		doc.Manifest = p.ManifestPath()
		doc.Kiln = clicore.PipelineBuildID()
		b := &pipelineBuild{a: a, p: p, kiln: doc.Kiln, force: force, jobs: jobs}
		if b.inProcess, err = clicore.SameDir(p.Root); err != nil {
			return err
		}
		if b.man, err = clicore.ReadPipelineManifest(doc.Manifest, p); err != nil {
			return err
		}
		start := time.Now()
		if dryRun {
			doc.Steps = b.plan(selected)
		} else {
			doc.Steps = b.Run(selected)
		}
		doc.MS = time.Since(start).Milliseconds()
		for _, s := range doc.Steps {
			switch s.Status {
			case clicore.StepRan, clicore.StepWouldRun:
				doc.Ran++
			case clicore.StepSkipped:
				doc.Skipped++
			case clicore.StepFailed:
				doc.Failed++
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: clicore.PipelineStepCode, File: p.File, Line: p.ByName[s.Name].Line, Message: fmt.Sprintf("step %s: %s", s.Name, s.Error)})
			}
		}
		if !asJSON {
			clicore.WritePipelineReport(a.Stdout, &doc)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// pipelineBuild is one kiln pipeline build or dry run.
type pipelineBuild struct {
	a         *cliassemble2.App
	p         *clicore.Pipeline
	man       *clicore.PipelineManifest
	kiln      string
	force     bool
	jobs      int
	inProcess bool
}

// state hashes s's inputs and makes its key from them, the kiln build, the command, its arguments and the step's paths.
func (b *pipelineBuild) state(s *clicore.PipelineStep) (clicore.StepState, error) {
	st := clicore.StepState{Inputs: make(map[string]string, len(s.Inputs))}
	h := sha256.New()
	write := func(v string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(v)))
		h.Write(n[:])
		h.Write([]byte(v))
	}
	write(clicore.PipelineKeySchema)
	write(b.kiln)
	write(s.Command)
	write(fmt.Sprint(len(s.Args)))
	for _, a := range s.Args {
		write(a)
	}
	write("inputs")
	for _, in := range s.Inputs {
		sum, err := clicore.HashPath(b.p.Abs(in))
		if err != nil {
			return st, fmt.Errorf("input %s: %w", in, err)
		}
		st.Inputs[in] = sum
		write(in)
		write(sum)
	}
	write("outputs")
	for _, o := range s.Outputs {
		write(o)
	}
	st.Key = hex.EncodeToString(h.Sum(nil))
	return st, nil
}

// outdated returns why s must run given its state now and prev, its manifest entry if ok, or reasonUpToDate with no detail.
func (b *pipelineBuild) outdated(s *clicore.PipelineStep, st clicore.StepState, prev clicore.PipelineEntry, ok bool) (reason, detail string) {
	switch {
	case b.force:
		return clicore.ReasonForced, ""
	case !ok:
		return clicore.ReasonNew, ""
	case prev.Kiln != b.kiln:
		return clicore.ReasonKilnChanged, ""
	case prev.Command != s.Command || !slices.Equal(prev.Args, s.Args) || !slices.Equal(slices.Sorted(maps.Keys(prev.Outputs)), s.Outputs):
		return clicore.ReasonArgsChanged, ""
	}
	var changed []string
	for _, in := range slices.Sorted(maps.Keys(st.Inputs)) {
		if prev.Inputs[in] != st.Inputs[in] {
			changed = append(changed, in)
		}
	}
	for _, in := range slices.Sorted(maps.Keys(prev.Inputs)) {
		if _, still := st.Inputs[in]; !still {
			changed = append(changed, in)
		}
	}
	if len(changed) > 0 || prev.Key != st.Key {
		return clicore.ReasonInputChanged, strings.Join(changed, ", ")
	}
	var missing, edited []string
	for _, o := range s.Outputs {
		sum, err := clicore.HashPath(b.p.Abs(o))
		switch {
		case err != nil:
			missing = append(missing, o)
		case sum != prev.Outputs[o]:
			edited = append(edited, o)
		}
	}
	if len(missing) > 0 {
		return clicore.ReasonOutputMissing, strings.Join(missing, ", ")
	}
	if len(edited) > 0 {
		return clicore.ReasonOutputChanged, strings.Join(edited, ", ")
	}
	return clicore.ReasonUpToDate, ""
}

// plan returns what a build of the selected steps would do, running none. A step whose upstream would run is reported as running, since its inputs are not known until then.
func (b *pipelineBuild) plan(selected map[string]bool) []clicore.PipelineStepResult {
	var out []clicore.PipelineStepResult
	runs := map[string]bool{}
	for _, s := range b.p.Steps {
		if !selected[s.Name] {
			continue
		}
		r := clicore.PipelineStepResult{Name: s.Name, Command: s.Command, Status: clicore.StepSkipped, Reason: clicore.ReasonUpToDate}
		var upstream []string
		for _, d := range s.Deps {
			if runs[d] {
				upstream = append(upstream, d)
			}
		}
		st, err := b.state(s)
		switch {
		case err != nil && len(upstream) == 0:
			r.Status, r.Reason, r.Error = clicore.StepFailed, "", err.Error()
		case err == nil:
			prev, ok := b.man.Steps[s.Name]
			r.Reason, r.Detail = b.outdated(s, st, prev, ok)
			if r.Reason == clicore.ReasonUpToDate && len(upstream) == 0 {
				r.Warnings = prev.Warnings
			}
		}
		if r.Reason == clicore.ReasonUpToDate || err != nil {
			if len(upstream) > 0 {
				r.Reason, r.Detail = clicore.ReasonUpstreamReruns, strings.Join(upstream, ", ")
			}
		}
		if r.Reason != clicore.ReasonUpToDate && r.Status != clicore.StepFailed {
			r.Status = clicore.StepWouldRun
			runs[s.Name] = true
		}
		out = append(out, r)
	}
	return out
}

// run builds the selected steps in order, up to b.jobs at once, each once its deps are done. After a failure it starts no more steps, lets the running ones finish and reports the rest as not run. The manifest is written after every step, so a build that is stopped keeps what it finished.
func (b *pipelineBuild) Run(selected map[string]bool) []clicore.PipelineStepResult {
	var steps []*clicore.PipelineStep
	for _, s := range b.p.Steps {
		if selected[s.Name] {
			steps = append(steps, s)
		}
	}
	results := make([]clicore.PipelineStepResult, len(steps))
	state := make([]int, len(steps)) // 0 waiting, 1 running, 2 done
	done := map[string]bool{}
	for _, s := range b.p.Steps {
		if !selected[s.Name] {
			done[s.Name] = true // a step outside -only is already what its users read
		}
	}
	outcomes := make(chan clicore.StepOutcome)
	running, failed := 0, false
	for {
		for i, s := range steps {
			if failed || running >= b.jobs {
				break
			}
			if state[i] != 0 || !clicore.AllDone(s.Deps, done) {
				continue
			}
			state[i] = 1
			running++
			// The worker gets the step's entry now, since this goroutine alone touches the manifest.
			prev, ok := b.man.Steps[s.Name]
			go func() { outcomes <- b.runStep(i, s, prev, ok) }()
		}
		if running == 0 {
			break
		}
		o := <-outcomes
		running--
		state[o.Idx] = 2
		results[o.Idx] = o.Res
		name := steps[o.Idx].Name
		switch o.Res.Status {
		case clicore.StepFailed:
			failed = true
			delete(b.man.Steps, name)
		case clicore.StepRan:
			done[name] = true
			b.man.Steps[name] = *o.Entry
		default:
			done[name] = true
		}
		if o.Res.Status != clicore.StepSkipped {
			if err := b.man.InternalWrite(b.p.ManifestPath()); err != nil && o.Res.Status != clicore.StepFailed {
				results[o.Idx].Status, results[o.Idx].Error = clicore.StepFailed, "write the manifest: "+err.Error()
				failed = true
			}
		}
	}
	for i, s := range steps {
		if state[i] == 0 {
			results[i] = clicore.PipelineStepResult{Name: s.Name, Command: s.Command, Status: clicore.StepNotRun, Reason: clicore.ReasonStopped}
		}
	}
	return results
}

// runStep decides whether the idx-th step s must run, given its manifest entry prev if ok, and runs it when it must.
func (b *pipelineBuild) runStep(idx int, s *clicore.PipelineStep, prev clicore.PipelineEntry, ok bool) clicore.StepOutcome {
	start := time.Now()
	o := clicore.StepOutcome{Idx: idx, Res: clicore.PipelineStepResult{Name: s.Name, Command: s.Command}}
	fail := func(err error) clicore.StepOutcome {
		o.Res.Status, o.Res.Error, o.Res.MS = clicore.StepFailed, err.Error(), time.Since(start).Milliseconds()
		return o
	}
	st, err := b.state(s)
	if err != nil {
		return fail(err)
	}
	o.Res.Reason, o.Res.Detail = b.outdated(s, st, prev, ok)
	if o.Res.Reason == clicore.ReasonUpToDate {
		o.Res.Status, o.Res.MS, o.Res.Warnings = clicore.StepSkipped, time.Since(start).Milliseconds(), prev.Warnings
		return o
	}
	// The outputs go first, so an output the command fails to write is never taken for one it wrote.
	for _, out := range s.Outputs {
		abs := b.p.Abs(out)
		if err := os.RemoveAll(abs); err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return fail(err)
		}
	}
	o.Res.Process = !b.inProcess
	warnings, err := b.exec(s)
	if err != nil {
		return fail(err)
	}
	o.Res.Warnings = warnings
	entry := clicore.PipelineEntry{Key: st.Key, Kiln: b.kiln, Command: s.Command, Args: clicore.NonNil(s.Args), Inputs: st.Inputs, Outputs: make(map[string]string, len(s.Outputs)), Warnings: warnings}
	for _, out := range s.Outputs {
		sum, err := clicore.HashPath(b.p.Abs(out))
		if errors.Is(err, fs.ErrNotExist) {
			return fail(fmt.Errorf("kiln %s did not write %s", s.Command, out))
		}
		if err != nil {
			return fail(err)
		}
		entry.Outputs[out] = sum
	}
	o.Res.Status, o.Res.MS, o.Entry = clicore.StepRan, time.Since(start).Milliseconds(), &entry
	return o
}

// exec runs s's command: inside this process when the working directory is the pipeline's, else as a kiln process started there. It returns what a command that succeeded warned of.
func (b *pipelineBuild) exec(s *clicore.PipelineStep) ([]string, error) {
	args := append(strings.Fields(s.Command), s.Args...)
	var stdout, stderr []byte
	var code int
	if b.inProcess {
		var out, errOut bytes.Buffer
		sa := *b.a
		sa.Stdin, sa.Stdout, sa.Stderr = bytes.NewReader(nil), &out, &errOut
		code = runSub(args, &sa)
		stdout, stderr = out.Bytes(), errOut.Bytes()
	} else {
		var err error
		stdout, stderr, code, err = b.a.RunKiln(context.Background(), b.p.Root, args)
		if err != nil {
			return nil, err
		}
	}
	if code == clicore.ExitOK {
		return clicore.StepWarnings(string(stdout), string(stderr)), nil
	}
	msg := clicore.LastLines(string(stderr), 8)
	if msg == "" {
		var doc clicore.JSONResult
		if json.Unmarshal(stdout, &doc) == nil {
			msg = doc.Error
		}
	}
	if msg == "" {
		return nil, fmt.Errorf("kiln %s exited with %d", s.Command, code)
	}
	return nil, fmt.Errorf("kiln %s exited with %d: %s", s.Command, code, msg)
}
