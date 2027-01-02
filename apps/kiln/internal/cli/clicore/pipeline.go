package clicore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// pipelineFlags are the flags each pipeline operation takes, besides -json.
var PipelineFlags = map[string][]string{
	"build": {"dry-run", "force", "only", "j"},
	"graph": {},
}

// pipelineKeySchema changes whenever what a step's key covers changes, so every step reruns once.
const PipelineKeySchema = "kiln-pipeline-v1"

// Step statuses.
const (
	StepRan      = "ran"
	StepSkipped  = "skipped"
	StepFailed   = "failed"
	StepNotRun   = "not-run"
	StepWouldRun = "would-run"
)

// Why a step runs or not.
const (
	ReasonUpToDate       = "up-to-date"
	ReasonForced         = "forced"
	ReasonNew            = "new"
	ReasonKilnChanged    = "kiln-changed"
	ReasonArgsChanged    = "args-changed"
	ReasonInputChanged   = "input-changed"
	ReasonOutputMissing  = "output-missing"
	ReasonOutputChanged  = "output-changed"
	ReasonUpstreamReruns = "upstream-reruns"
	ReasonStopped        = "stopped"
)

// pipelineManifest is what a pipeline keeps beside its file: for each step it built, the key and the hashes the key was made from, and the hashes of its outputs. It holds no times, and the same build writes the same bytes.
type PipelineManifest struct {
	Version  int                      `json:"version"`
	Pipeline string                   `json:"pipeline"`
	Steps    map[string]PipelineEntry `json:"steps"`
}

type PipelineEntry struct {
	Key     string            `json:"key"`
	Kiln    string            `json:"kiln"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Inputs  map[string]string `json:"inputs"`
	Outputs map[string]string `json:"outputs"`
	// Warnings is what the step's command warned of when it ran, which a build that skips the step still reports.
	Warnings []string `json:"warnings,omitempty"`
}

type PipelineResult struct {
	JSONResult
	Pipeline string `json:"pipeline"`
	Manifest string `json:"manifest,omitempty"`
	DryRun   bool   `json:"dryRun,omitempty"`
	// Kiln is the build id every step's key covers.
	Kiln    string               `json:"kiln,omitempty"`
	Steps   []PipelineStepResult `json:"steps"`
	Ran     int                  `json:"ran"`
	Skipped int                  `json:"skipped"`
	Failed  int                  `json:"failed"`
	MS      int64                `json:"ms"`
}

type PipelineStepResult struct {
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
	// Warnings is what the step's command warned of though it succeeded, a line each; for a skipped step, what it warned of when it last ran.
	Warnings []string `json:"warnings,omitempty"`
}

type PipelineGraphResult struct {
	JSONResult
	Pipeline string              `json:"pipeline"`
	Steps    []PipelineGraphStep `json:"steps"`
}

type PipelineGraphStep struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Inputs  []string `json:"inputs"`
	Outputs []string `json:"outputs"`
	Deps    []string `json:"deps"`
}

func NonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// selectSteps returns which steps a build runs: those -only names and every step they depend on, or all of them.
func (p *Pipeline) SelectSteps(only string) (map[string]bool, error) {
	sel := map[string]bool{}
	if strings.TrimSpace(only) == "" {
		for _, s := range p.Steps {
			sel[s.Name] = true
		}
		return sel, nil
	}
	var add func(name string)
	add = func(name string) {
		if sel[name] {
			return
		}
		sel[name] = true
		for _, d := range p.ByName[name].Deps {
			add(d)
		}
	}
	for _, name := range strings.Split(only, ",") {
		name = strings.TrimSpace(name)
		if p.ByName[name] == nil {
			return nil, Usagef("-only names %q, which is not a step of %s", name, p.File)
		}
		add(name)
	}
	return sel, nil
}

// sameDir reports whether dir is the working directory, where a step's relative paths mean what the pipeline file means by them.
func SameDir(dir string) (bool, error) {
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
var PipelineBuildID = sync.OnceValue(func() string {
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
	sum, err := HashPath(exe)
	if err != nil {
		return id + "|exe=unknown"
	}
	return id + "|exe=" + sum
})

// readPipelineManifest reads the manifest at path, keeping only the entries of p's steps; a missing manifest is an empty one.
func ReadPipelineManifest(path string, p *Pipeline) (*PipelineManifest, error) {
	man := &PipelineManifest{Version: 1, Pipeline: filepath.Base(p.File), Steps: map[string]PipelineEntry{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return man, nil
	}
	if err != nil {
		return nil, err
	}
	var prev PipelineManifest
	if err := json.Unmarshal(raw, &prev); err != nil || prev.Version != 1 {
		// An unreadable manifest only costs a full rebuild.
		return man, nil
	}
	for name, e := range prev.Steps {
		if p.ByName[name] != nil {
			man.Steps[name] = e
		}
	}
	return man, nil
}

// write writes the manifest to path atomically.
func (m *PipelineManifest) InternalWrite(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, m); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, buf.Bytes())
}

// stepState is what a step's key is made from now: the hash of each input, and the key itself.
type StepState struct {
	Key    string            `json:"-" yaml:"-" xml:"-"`
	Inputs map[string]string `json:"-" yaml:"-" xml:"-"`
}

// stepOutcome is what running or skipping one step came to.
type StepOutcome struct {
	Idx   int `json:"-" yaml:"-" xml:"-"`
	Res   PipelineStepResult
	Entry *PipelineEntry `json:"-" yaml:"-" xml:"-"`
}

func AllDone(names []string, done map[string]bool) bool {
	for _, n := range names {
		if !done[n] {
			return false
		}
	}
	return true
}

// stepProgress matches the lines commands count their frames or passes and follow an online job with on stderr, and their notes, which say nothing of a fault in the result.
var stepProgress = regexp.MustCompile(`^kiln \w+: .*\(\d+/\d+\) \d+ ms$|^kiln \w+: sweep \d+ |^kiln \w+: task \S+ \S+ \d+%$` +
	`|^kiln \w+: .+: (reused the cached result of |(created|submitted|resuming) \S+ (task|job) |(task|job) \S+ \S+$|.+ with \S+ \.\.\.$)|^note: ` +
	`|^kiln: (the CPU path-traces this picture in about |path-traced \d+% )`)

// stepWarning matches the warnings in the text a command writes to stdout: a diagnostic, as commands whose findings are their output list them, or a line of its own.
var stepWarning = regexp.MustCompile(`^(\S.*: )?warning( [a-z][a-z0-9-]*)?: `)

// StepWarnings returns what a step that succeeded warned of: the lines of stderr that are neither progress nor notes, and the warnings in stdout, which is the command's text or, with -json, its document.
func StepWarnings(stdout, stderr string) []string {
	var lines []string
	for l := range strings.SplitSeq(stderr, "\n") {
		if l = strings.TrimSpace(l); l != "" && !stepProgress.MatchString(l) {
			lines = append(lines, l)
		}
	}
	var doc JSONResult
	if strings.HasPrefix(stdout, "{") && json.Unmarshal([]byte(stdout), &doc) == nil {
		for _, d := range doc.Diagnostics {
			if d.Severity == diag.Warning {
				lines = append(lines, d.String())
			}
		}
		return lines
	}
	for l := range strings.SplitSeq(stdout, "\n") {
		if l = strings.TrimSpace(l); stepWarning.MatchString(l) {
			lines = append(lines, l)
		}
	}
	return lines
}

// lastLines returns the last n non-empty lines of s, joined by "; ".
func LastLines(s string, n int) string {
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
func HashPath(path string) (string, error) {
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
func WritePipelineReport(w io.Writer, doc *PipelineResult) {
	var lines bytes.Buffer
	tw := tabwriter.NewWriter(&lines, 0, 0, 2, ' ', 0)
	for _, s := range doc.Steps {
		why := s.Reason
		if s.Detail != "" {
			why += ": " + s.Detail
		}
		if s.Error != "" {
			why = strings.TrimPrefix(why+"; ", "; ") + s.Error
		}
		took := ""
		if !doc.DryRun && s.Status != StepNotRun {
			took = fmt.Sprintf("%.1fs", float64(s.MS)/1000)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Status, s.Name, took, why)
	}
	_ = tw.Flush()
	// The warnings go in once the columns are laid out, so a long one does not widen them.
	for _, s := range doc.Steps {
		line, _ := lines.ReadString('\n')
		fmt.Fprint(w, line)
		for _, warn := range s.Warnings {
			fmt.Fprintf(w, "    %s\n", warn)
		}
	}
	verb := "ran"
	if doc.DryRun {
		verb = "would run"
	}
	fmt.Fprintf(w, "%d %s, %d skipped, %d failed\n", doc.Ran, verb, doc.Skipped, doc.Failed)
}

// writePipelineGraph writes each step in the order a build runs them, with the steps it depends on.
func WritePipelineGraph(w io.Writer, p *Pipeline) {
	for _, s := range p.Steps {
		line := s.Name + " (" + s.Command + ")"
		if len(s.Deps) > 0 {
			line += " <- " + strings.Join(s.Deps, ", ")
		}
		fmt.Fprintln(w, line)
	}
}
