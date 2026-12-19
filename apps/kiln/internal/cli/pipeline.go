package cli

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
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var pipelineCommand = &command{
	name:    "pipeline",
	args:    "build <file.pipeline.yaml> | graph <file.pipeline.yaml>",
	summary: "Build a YAML pipeline of kiln steps incrementally, rerunning only the steps whose command, inputs or kiln build changed or whose outputs are missing, keyed by content in a manifest beside the file, or print the order its steps run in",
	define:  definePipeline,
	noStep:  "a pipeline cannot run another pipeline",
}

// pipelineFlags are the flags each pipeline operation takes, besides -json.
var pipelineFlags = map[string][]string{
	"build": {"dry-run", "force", "only", "j"},
	"graph": {},
}

// pipelineKeySchema changes whenever what a step's key covers changes, so every step reruns once.
const pipelineKeySchema = "kiln-pipeline-v1"

// Step statuses.
const (
	stepRan      = "ran"
	stepSkipped  = "skipped"
	stepFailed   = "failed"
	stepNotRun   = "not-run"
	stepWouldRun = "would-run"
)

// Why a step runs or not.
const (
	reasonUpToDate       = "up-to-date"
	reasonForced         = "forced"
	reasonNew            = "new"
	reasonKilnChanged    = "kiln-changed"
	reasonArgsChanged    = "args-changed"
	reasonInputChanged   = "input-changed"
	reasonOutputMissing  = "output-missing"
	reasonOutputChanged  = "output-changed"
	reasonUpstreamReruns = "upstream-reruns"
	reasonStopped        = "stopped"
)

// pipelineManifest is what a pipeline keeps beside its file: for each step it built, the key and the hashes the key was made from, and the hashes of its outputs. It holds no times, and the same build writes the same bytes.
type pipelineManifest struct {
	Version  int                      `json:"version"`
	Pipeline string                   `json:"pipeline"`
	Steps    map[string]pipelineEntry `json:"steps"`
}

type pipelineEntry struct {
	Key     string            `json:"key"`
	Kiln    string            `json:"kiln"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Inputs  map[string]string `json:"inputs"`
	Outputs map[string]string `json:"outputs"`
}

type pipelineResult struct {
	result
	Pipeline string `json:"pipeline"`
	Manifest string `json:"manifest,omitempty"`
	DryRun   bool   `json:"dryRun,omitempty"`
	// Kiln is the build id every step's key covers.
	Kiln    string               `json:"kiln,omitempty"`
	Steps   []pipelineStepResult `json:"steps"`
	Ran     int                  `json:"ran"`
	Skipped int                  `json:"skipped"`
	Failed  int                  `json:"failed"`
	MS      int64                `json:"ms"`
}

type pipelineStepResult struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	// Detail names what the reason is about: the inputs or outputs that changed, the steps upstream.
	Detail string `json:"detail,omitempty"`
	// Process is set when the step ran as a kiln process of its own rather than inside the pipeline's.
	Process bool   `json:"process,omitempty"`
	MS      int64  `json:"ms"`
	Error   string `json:"error,omitempty"`
}

type pipelineGraphResult struct {
	result
	Pipeline string              `json:"pipeline"`
	Steps    []pipelineGraphStep `json:"steps"`
}

type pipelineGraphStep struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Inputs  []string `json:"inputs"`
	Outputs []string `json:"outputs"`
	Deps    []string `json:"deps"`
}

func definePipeline(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("pipeline needs an operation: build or graph")
		}
		op := args[0]
		allowed, ok := pipelineFlags[op]
		if !ok {
			return usagef("unknown pipeline operation %q: want build or graph", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return usagef("pipeline %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if len(args) != 2 {
			return usagef("pipeline %s takes one pipeline file, got %d arguments", op, len(args)-1)
		}
		if jobs < 1 {
			return usagef("-j must be at least 1, got %d", jobs)
		}
		p, ds, err := loadPipeline(args[1])
		if err != nil {
			return err
		}
		if op == "graph" {
			doc := pipelineGraphResult{result: result{Version: jsonVersion, Command: "pipeline", Diagnostics: ds}, Pipeline: args[1], Steps: []pipelineGraphStep{}}
			if p != nil {
				for _, s := range p.steps {
					doc.Steps = append(doc.Steps, pipelineGraphStep{Name: s.name, Command: s.command, Args: nonNil(s.args), Inputs: nonNil(s.inputs), Outputs: s.outputs, Deps: nonNil(s.deps)})
				}
			}
			if !asJSON && p != nil {
				writePipelineGraph(a.stdout, p)
			}
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc := pipelineResult{result: result{Version: jsonVersion, Command: "pipeline", Diagnostics: ds}, Pipeline: args[1], DryRun: dryRun, Steps: []pipelineStepResult{}}
		if p == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		selected, err := p.selectSteps(only)
		if err != nil {
			return err
		}
		doc.Manifest = p.manifestPath()
		doc.Kiln = pipelineBuildID()
		b := &pipelineBuild{a: a, p: p, kiln: doc.Kiln, force: force, jobs: jobs}
		if b.inProcess, err = sameDir(p.root); err != nil {
			return err
		}
		if b.man, err = readPipelineManifest(doc.Manifest, p); err != nil {
			return err
		}
		start := time.Now()
		if dryRun {
			doc.Steps = b.plan(selected)
		} else {
			doc.Steps = b.run(selected)
		}
		doc.MS = time.Since(start).Milliseconds()
		for _, s := range doc.Steps {
			switch s.Status {
			case stepRan, stepWouldRun:
				doc.Ran++
			case stepSkipped:
				doc.Skipped++
			case stepFailed:
				doc.Failed++
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: pipelineStepCode, File: p.file, Line: p.byName[s.Name].line, Message: fmt.Sprintf("step %s: %s", s.Name, s.Error)})
			}
		}
		if !asJSON {
			writePipelineReport(a.stdout, &doc)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// selectSteps returns which steps a build runs: those -only names and every step they depend on, or all of them.
func (p *pipeline) selectSteps(only string) (map[string]bool, error) {
	sel := map[string]bool{}
	if strings.TrimSpace(only) == "" {
		for _, s := range p.steps {
			sel[s.name] = true
		}
		return sel, nil
	}
	var add func(name string)
	add = func(name string) {
		if sel[name] {
			return
		}
		sel[name] = true
		for _, d := range p.byName[name].deps {
			add(d)
		}
	}
	for _, name := range strings.Split(only, ",") {
		name = strings.TrimSpace(name)
		if p.byName[name] == nil {
			return nil, usagef("-only names %q, which is not a step of %s", name, p.file)
		}
		add(name)
	}
	return sel, nil
}

// sameDir reports whether dir is the working directory, where a step's relative paths mean what the pipeline file means by them.
func sameDir(dir string) (bool, error) {
	wd, err := os.Getwd()
	if err != nil {
		return false, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return false, err
	}
	a, err := filepath.EvalSymlinks(wd)
	if err != nil {
		return false, err
	}
	b, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false, err
	}
	return a == b, nil
}

// pipelineBuildID identifies the kiln a step's key covers: the build's version and revision with GOOS and GOARCH, and for a build that is not a tagged, unmodified one the hash of the executable too, so rebuilding kiln from changed sources reruns every step. Tests replace it.
var pipelineBuildID = sync.OnceValue(func() string {
	id := authorglb.BuildVersion() + "|" + runtime.GOOS + "/" + runtime.GOARCH
	release := false
	if info, ok := debug.ReadBuildInfo(); ok {
		release = info.Main.Version != "" && info.Main.Version != "(devel)"
		for _, s := range info.Settings {
			if s.Key == "vcs.modified" && s.Value == "true" {
				release = false
			}
		}
	}
	if release {
		return id
	}
	exe, err := os.Executable()
	if err != nil {
		return id + "|exe=unknown"
	}
	sum, err := hashPath(exe)
	if err != nil {
		return id + "|exe=unknown"
	}
	return id + "|exe=" + sum
})

// readPipelineManifest reads the manifest at path, keeping only the entries of p's steps; a missing manifest is an empty one.
func readPipelineManifest(path string, p *pipeline) (*pipelineManifest, error) {
	man := &pipelineManifest{Version: 1, Pipeline: filepath.Base(p.file), Steps: map[string]pipelineEntry{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return man, nil
	}
	if err != nil {
		return nil, err
	}
	var prev pipelineManifest
	if err := json.Unmarshal(raw, &prev); err != nil || prev.Version != 1 {
		// An unreadable manifest only costs a full rebuild.
		return man, nil
	}
	for name, e := range prev.Steps {
		if p.byName[name] != nil {
			man.Steps[name] = e
		}
	}
	return man, nil
}

// write writes the manifest to path atomically.
func (m *pipelineManifest) write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := writeJSON(&buf, m); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, buf.Bytes())
}

// pipelineBuild is one kiln pipeline build or dry run.
type pipelineBuild struct {
	a         *app
	p         *pipeline
	man       *pipelineManifest
	kiln      string
	force     bool
	jobs      int
	inProcess bool
}

// stepState is what a step's key is made from now: the hash of each input, and the key itself.
type stepState struct {
	key    string
	inputs map[string]string
}

// state hashes s's inputs and makes its key from them, the kiln build, the command, its arguments and the step's paths.
func (b *pipelineBuild) state(s *pipelineStep) (stepState, error) {
	st := stepState{inputs: make(map[string]string, len(s.inputs))}
	h := sha256.New()
	write := func(v string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(v)))
		h.Write(n[:])
		h.Write([]byte(v))
	}
	write(pipelineKeySchema)
	write(b.kiln)
	write(s.command)
	write(fmt.Sprint(len(s.args)))
	for _, a := range s.args {
		write(a)
	}
	write("inputs")
	for _, in := range s.inputs {
		sum, err := hashPath(b.p.abs(in))
		if err != nil {
			return st, fmt.Errorf("input %s: %w", in, err)
		}
		st.inputs[in] = sum
		write(in)
		write(sum)
	}
	write("outputs")
	for _, o := range s.outputs {
		write(o)
	}
	st.key = hex.EncodeToString(h.Sum(nil))
	return st, nil
}

// outdated returns why s must run given its state now and prev, its manifest entry if ok, or reasonUpToDate with no detail.
func (b *pipelineBuild) outdated(s *pipelineStep, st stepState, prev pipelineEntry, ok bool) (reason, detail string) {
	switch {
	case b.force:
		return reasonForced, ""
	case !ok:
		return reasonNew, ""
	case prev.Kiln != b.kiln:
		return reasonKilnChanged, ""
	case prev.Command != s.command || !slices.Equal(prev.Args, s.args) || !slices.Equal(slices.Sorted(maps.Keys(prev.Outputs)), s.outputs):
		return reasonArgsChanged, ""
	}
	var changed []string
	for _, in := range slices.Sorted(maps.Keys(st.inputs)) {
		if prev.Inputs[in] != st.inputs[in] {
			changed = append(changed, in)
		}
	}
	for _, in := range slices.Sorted(maps.Keys(prev.Inputs)) {
		if _, still := st.inputs[in]; !still {
			changed = append(changed, in)
		}
	}
	if len(changed) > 0 || prev.Key != st.key {
		return reasonInputChanged, strings.Join(changed, ", ")
	}
	var missing, edited []string
	for _, o := range s.outputs {
		sum, err := hashPath(b.p.abs(o))
		switch {
		case err != nil:
			missing = append(missing, o)
		case sum != prev.Outputs[o]:
			edited = append(edited, o)
		}
	}
	if len(missing) > 0 {
		return reasonOutputMissing, strings.Join(missing, ", ")
	}
	if len(edited) > 0 {
		return reasonOutputChanged, strings.Join(edited, ", ")
	}
	return reasonUpToDate, ""
}

// plan returns what a build of the selected steps would do, running none. A step whose upstream would run is reported as running, since its inputs are not known until then.
func (b *pipelineBuild) plan(selected map[string]bool) []pipelineStepResult {
	var out []pipelineStepResult
	runs := map[string]bool{}
	for _, s := range b.p.steps {
		if !selected[s.name] {
			continue
		}
		r := pipelineStepResult{Name: s.name, Command: s.command, Status: stepSkipped, Reason: reasonUpToDate}
		var upstream []string
		for _, d := range s.deps {
			if runs[d] {
				upstream = append(upstream, d)
			}
		}
		st, err := b.state(s)
		switch {
		case err != nil && len(upstream) == 0:
			r.Status, r.Reason, r.Error = stepFailed, "", err.Error()
		case err == nil:
			prev, ok := b.man.Steps[s.name]
			r.Reason, r.Detail = b.outdated(s, st, prev, ok)
		}
		if r.Reason == reasonUpToDate || err != nil {
			if len(upstream) > 0 {
				r.Reason, r.Detail = reasonUpstreamReruns, strings.Join(upstream, ", ")
			}
		}
		if r.Reason != reasonUpToDate && r.Status != stepFailed {
			r.Status = stepWouldRun
			runs[s.name] = true
		}
		out = append(out, r)
	}
	return out
}

// stepOutcome is what running or skipping one step came to.
type stepOutcome struct {
	idx   int
	res   pipelineStepResult
	entry *pipelineEntry
}

// run builds the selected steps in order, up to b.jobs at once, each once its deps are done. After a failure it starts no more steps, lets the running ones finish and reports the rest as not run. The manifest is written after every step, so a build that is stopped keeps what it finished.
func (b *pipelineBuild) run(selected map[string]bool) []pipelineStepResult {
	var steps []*pipelineStep
	for _, s := range b.p.steps {
		if selected[s.name] {
			steps = append(steps, s)
		}
	}
	results := make([]pipelineStepResult, len(steps))
	state := make([]int, len(steps)) // 0 waiting, 1 running, 2 done
	done := map[string]bool{}
	for _, s := range b.p.steps {
		if !selected[s.name] {
			done[s.name] = true // a step outside -only is already what its users read
		}
	}
	outcomes := make(chan stepOutcome)
	running, failed := 0, false
	for {
		for i, s := range steps {
			if failed || running >= b.jobs {
				break
			}
			if state[i] != 0 || !allDone(s.deps, done) {
				continue
			}
			state[i] = 1
			running++
			// The worker gets the step's entry now, since this goroutine alone touches the manifest.
			prev, ok := b.man.Steps[s.name]
			go func() { outcomes <- b.runStep(i, s, prev, ok) }()
		}
		if running == 0 {
			break
		}
		o := <-outcomes
		running--
		state[o.idx] = 2
		results[o.idx] = o.res
		name := steps[o.idx].name
		switch o.res.Status {
		case stepFailed:
			failed = true
			delete(b.man.Steps, name)
		case stepRan:
			done[name] = true
			b.man.Steps[name] = *o.entry
		default:
			done[name] = true
		}
		if o.res.Status != stepSkipped {
			if err := b.man.write(b.p.manifestPath()); err != nil && o.res.Status != stepFailed {
				results[o.idx].Status, results[o.idx].Error = stepFailed, "write the manifest: "+err.Error()
				failed = true
			}
		}
	}
	for i, s := range steps {
		if state[i] == 0 {
			results[i] = pipelineStepResult{Name: s.name, Command: s.command, Status: stepNotRun, Reason: reasonStopped}
		}
	}
	return results
}

func allDone(names []string, done map[string]bool) bool {
	for _, n := range names {
		if !done[n] {
			return false
		}
	}
	return true
}

// runStep decides whether the idx-th step s must run, given its manifest entry prev if ok, and runs it when it must.
func (b *pipelineBuild) runStep(idx int, s *pipelineStep, prev pipelineEntry, ok bool) stepOutcome {
	start := time.Now()
	o := stepOutcome{idx: idx, res: pipelineStepResult{Name: s.name, Command: s.command}}
	fail := func(err error) stepOutcome {
		o.res.Status, o.res.Error, o.res.MS = stepFailed, err.Error(), time.Since(start).Milliseconds()
		return o
	}
	st, err := b.state(s)
	if err != nil {
		return fail(err)
	}
	o.res.Reason, o.res.Detail = b.outdated(s, st, prev, ok)
	if o.res.Reason == reasonUpToDate {
		o.res.Status, o.res.MS = stepSkipped, time.Since(start).Milliseconds()
		return o
	}
	// The outputs go first, so an output the command fails to write is never taken for one it wrote.
	for _, out := range s.outputs {
		abs := b.p.abs(out)
		if err := os.RemoveAll(abs); err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return fail(err)
		}
	}
	o.res.Process = !b.inProcess
	if err := b.exec(s); err != nil {
		return fail(err)
	}
	entry := pipelineEntry{Key: st.key, Kiln: b.kiln, Command: s.command, Args: nonNil(s.args), Inputs: st.inputs, Outputs: make(map[string]string, len(s.outputs))}
	for _, out := range s.outputs {
		sum, err := hashPath(b.p.abs(out))
		if errors.Is(err, fs.ErrNotExist) {
			return fail(fmt.Errorf("kiln %s did not write %s", s.command, out))
		}
		if err != nil {
			return fail(err)
		}
		entry.Outputs[out] = sum
	}
	o.res.Status, o.res.MS, o.entry = stepRan, time.Since(start).Milliseconds(), &entry
	return o
}

// exec runs s's command: inside this process when the working directory is the pipeline's, else as a kiln process started there.
func (b *pipelineBuild) exec(s *pipelineStep) error {
	args := append([]string{s.command}, s.args...)
	var stdout, stderr []byte
	var code int
	if b.inProcess {
		var out, errOut bytes.Buffer
		sa := *b.a
		sa.stdin, sa.stdout, sa.stderr = bytes.NewReader(nil), &out, &errOut
		code = runSub(args, &sa)
		stdout, stderr = out.Bytes(), errOut.Bytes()
	} else {
		var err error
		stdout, stderr, code, err = b.a.runKiln(context.Background(), b.p.root, args)
		if err != nil {
			return err
		}
	}
	if code == ExitOK {
		return nil
	}
	msg := lastLines(string(stderr), 8)
	if msg == "" {
		var doc result
		if json.Unmarshal(stdout, &doc) == nil {
			msg = doc.Error
		}
	}
	if msg == "" {
		return fmt.Errorf("kiln %s exited with %d", s.command, code)
	}
	return fmt.Errorf("kiln %s exited with %d: %s", s.command, code, msg)
}

// lastLines returns the last n non-empty lines of s, joined by "; ".
func lastLines(s string, n int) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "; ")
}

// hashPath returns the SHA-256 of a file's bytes, or for a directory of the slash path and hash of every file under it in order.
func hashPath(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return hashFile(path)
	}
	h := sha256.New()
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		sum, err := hashFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(path, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%s\n", filepath.ToSlash(rel), sum)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writePipelineReport writes the text form of a build: one line per step with its status, time and reason, then the totals.
func writePipelineReport(w io.Writer, doc *pipelineResult) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, s := range doc.Steps {
		why := s.Reason
		if s.Detail != "" {
			why += ": " + s.Detail
		}
		if s.Error != "" {
			why = strings.TrimPrefix(why+"; ", "; ") + s.Error
		}
		took := ""
		if !doc.DryRun && s.Status != stepNotRun {
			took = fmt.Sprintf("%.1fs", float64(s.MS)/1000)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Status, s.Name, took, why)
	}
	_ = tw.Flush()
	verb := "ran"
	if doc.DryRun {
		verb = "would run"
	}
	fmt.Fprintf(w, "%d %s, %d skipped, %d failed\n", doc.Ran, verb, doc.Skipped, doc.Failed)
}

// writePipelineGraph writes each step in the order a build runs them, with the steps it depends on.
func writePipelineGraph(w io.Writer, p *pipeline) {
	for _, s := range p.steps {
		line := s.name + " (" + s.command + ")"
		if len(s.deps) > 0 {
			line += " <- " + strings.Join(s.deps, ", ")
		}
		fmt.Fprintln(w, line)
	}
}
