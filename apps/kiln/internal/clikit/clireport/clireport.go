// Package clireport writes the findings of a kiln checking command as a CI report, JUnit XML or SARIF 2.1.0, for the commands' -report and -report-out flags. It depends on the standard library, diag and mediaexr's atomic write only, and the same findings always give the same bytes: no timestamps, durations or host paths go into a report.
package clireport

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Formats -report takes.
const (
	JUnit = "junit"
	SARIF = "sarif"
)

// DiagnosticsHelpURI is where Kiln's diagnostic codes are described.
const DiagnosticsHelpURI = "https://nsgo.dev/kiln/docs/authoring/#diagnostic-codes"

// Flags are -report and -report-out.
type Flags struct {
	Format string
	Out    string
}

// Define adds -report and -report-out to fs.
func Define(fs *flag.FlagSet) *Flags {
	f := &Flags{}
	fs.StringVar(&f.Format, "report", "", "also write the findings as a CI report in `format` junit (JUnit XML) or sarif (SARIF 2.1.0, for GitHub code scanning); the exit status is unchanged")
	fs.StringVar(&f.Out, "report-out", "", "with -report, the `file` to write the report to (default stdout, where the command's own output then goes to stderr)")
	return f
}

// Active reports whether a report was asked for.
func (f *Flags) Active() bool { return f.Format != "" }

func (f *Flags) toStdout() bool { return f.Out == "" || f.Out == "-" }

// Validate checks the flags; asJSON is whether the command's -json is on, which cannot share stdout with a report. The error is a usage mistake.
func (f *Flags) Validate(asJSON bool) error {
	f.Format = strings.ToLower(strings.TrimSpace(f.Format))
	switch f.Format {
	case "", JUnit, SARIF:
	default:
		return fmt.Errorf("-report must be junit or sarif, got %q", f.Format)
	}
	if f.Format == "" && f.Out != "" {
		return errors.New("-report-out needs -report junit or -report sarif")
	}
	if f.Active() && asJSON && f.toStdout() {
		return errors.New("-report and -json both write to stdout; give -report-out a file")
	}
	return nil
}

// Stdout returns where the command writes what it would write to stdout: stderr when the report takes stdout, else stdout.
func (f *Flags) Stdout(stdout, stderr io.Writer) io.Writer {
	if f.Active() && f.toStdout() {
		return stderr
	}
	return stdout
}

// Write writes run as the report asked for to -report-out, or to stdout; it does nothing without -report.
func (f *Flags) Write(stdout io.Writer, run *Run) error {
	if !f.Active() {
		return nil
	}
	wd, err := os.Getwd()
	if err != nil {
		wd = ""
	}
	encode := func(w io.Writer) error { return Encode(w, f.Format, run, wd) }
	if f.toStdout() {
		return encode(stdout)
	}
	if dir := filepath.Dir(f.Out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return mediaexr.WriteFileAtomic(f.Out, encode)
}

// Encode writes run to w in format, with paths relative to workDir (which only absolute paths need).
func Encode(w io.Writer, format string, run *Run, workDir string) error {
	switch format {
	case JUnit:
		return writeJUnit(w, run, workDir)
	case SARIF:
		return writeSARIF(w, run, workDir)
	}
	return fmt.Errorf("unknown report format %q", format)
}

// Run is one run of a checking command: what it checked and what it found.
type Run struct {
	// Command is the kiln command, such as check or gltfcheck.
	Command string
	// Inputs are the files the command checked, in order; each appears in the report, also without findings.
	Inputs []string
	// Findings are what the command found, in any order.
	Findings []Finding
	// Describe describes a rule; nil describes Kiln's diagnostic codes.
	Describe func(id string) Rule
}

// Finding is one finding of a rule.
type Finding struct {
	// Rule is the stable code of the check that found it.
	Rule string
	// Severity is diag.Error, diag.Warning or diag.Info; only errors fail.
	Severity string
	Message  string
	// File is the file the finding is in; empty means the run's only input.
	File string
	// Line and Column are 1-based, 0 when unknown.
	Line, Column int
	// Offset is a byte offset into File, for binary files; nil when unknown.
	Offset *int64
	// Logical names what in the file the finding is about, such as a node, mesh or material.
	Logical []Logical
	// Category groups the rule, such as the diagnostic's stage; it becomes a SARIF rule tag.
	Category string
}

// Logical is a named thing in a file: Name is its own name, such as a node's, and FullyQualifiedName its path, such as meshes[0].name or a JSON pointer.
type Logical struct {
	Name, FullyQualifiedName, Kind string
}

// Rule describes a check.
type Rule struct {
	// Short is one line, Full a sentence or two.
	Short, Full string
	// HelpURI is where the rule is documented.
	HelpURI string
}

// Diagnostics returns ds as findings.
func Diagnostics(ds []diag.Diagnostic) []Finding {
	out := make([]Finding, 0, len(ds))
	for _, d := range ds {
		msg := d.Message
		if len(d.Frames) > 0 {
			msg += " [frames " + diag.FormatRanges(d.Frames) + "]"
		}
		if d.Fix != "" {
			msg += "; fix: " + d.Fix
		}
		f := Finding{Rule: d.Code, Severity: d.Severity, Message: msg, File: d.File, Line: d.Line, Column: d.Column, Category: d.Stage}
		switch {
		case d.Object != "":
			f.Logical = []Logical{{Name: d.Object, FullyQualifiedName: d.Field, Kind: "object"}}
		case d.Field != "":
			f.Logical = []Logical{{FullyQualifiedName: d.Field, Kind: "element"}}
		}
		out = append(out, f)
	}
	return out
}

// DescribeDiagnostic describes one of Kiln's diagnostic codes, which the authoring guide's table explains.
func DescribeDiagnostic(id string) Rule {
	short := Humanize(id)
	return Rule{
		Short:   short,
		Full:    "Kiln diagnostic " + id + ": " + strings.ToLower(short) + ". The authoring guide's Diagnostic codes table explains when it is reported and how to fix it.",
		HelpURI: DiagnosticsHelpURI,
	}
}

// Humanize turns a code, kebab-case or SCREAMING_SNAKE_CASE, into a sentence-case phrase: budget-exceeded gives "Budget exceeded".
func Humanize(id string) string {
	s := strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(id))
	if s == "" {
		return id
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// prepared is a run with every finding's file filled in and sorted, shared by both encoders.
type prepared struct {
	assets   []string // display paths: the inputs in order, then other files the findings name, sorted
	findings []Finding
	describe func(string) Rule
}

func prepare(run *Run, workDir string) *prepared {
	p := &prepared{describe: run.Describe}
	show := func(path string) string { return displayPath(path, workDir) }
	if p.describe == nil {
		p.describe = DescribeDiagnostic
	}
	seen := map[string]bool{}
	for _, in := range run.Inputs {
		d := show(in)
		if !seen[d] {
			seen[d] = true
			p.assets = append(p.assets, d)
		}
	}
	var extra []string
	for _, f := range run.Findings {
		if f.File == "" && len(run.Inputs) > 0 {
			f.File = run.Inputs[0]
		}
		f.File = show(f.File)
		if f.Severity != diag.Error && f.Severity != diag.Warning {
			f.Severity = diag.Info
		}
		if !seen[f.File] {
			seen[f.File] = true
			extra = append(extra, f.File)
		}
		p.findings = append(p.findings, f)
	}
	slices.Sort(extra)
	p.assets = append(p.assets, extra...)
	slices.SortStableFunc(p.findings, compareFindings)
	return p
}

func compareFindings(a, b Finding) int {
	return cmp.Or(
		cmp.Compare(a.File, b.File),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Column, b.Column),
		cmp.Compare(offsetOf(a), offsetOf(b)),
		cmp.Compare(a.Rule, b.Rule),
		cmp.Compare(severityRank(a.Severity), severityRank(b.Severity)),
		slices.CompareFunc(a.Logical, b.Logical, func(x, y Logical) int {
			return cmp.Or(cmp.Compare(x.FullyQualifiedName, y.FullyQualifiedName), cmp.Compare(x.Name, y.Name), cmp.Compare(x.Kind, y.Kind))
		}),
		cmp.Compare(a.Message, b.Message),
	)
}

func offsetOf(f Finding) int64 {
	if f.Offset == nil {
		return -1
	}
	return *f.Offset
}

func severityRank(s string) int {
	switch s {
	case diag.Error:
		return 0
	case diag.Warning:
		return 1
	}
	return 2
}

// displayPath is a path as the report shows it: cleaned, with forward slashes, and relative to workDir when it is an absolute path inside it.
func displayPath(p, workDir string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(filepath.FromSlash(p))
	if filepath.IsAbs(p) && workDir != "" {
		if rel, err := filepath.Rel(workDir, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			p = rel
		}
	}
	return filepath.ToSlash(p)
}

// URI returns path as a SARIF artifact URI: relative to workDir, percent-encoded, with forward slashes, or a file URI when the path is absolute and outside workDir. It reports whether the URI is relative, so it resolves against %SRCROOT%.
func URI(path, workDir string) (string, bool) {
	p := filepath.FromSlash(path)
	if filepath.IsAbs(p) {
		if workDir != "" {
			if rel, err := filepath.Rel(workDir, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return relativeURI(filepath.ToSlash(rel)), true
			}
		}
		abs := filepath.ToSlash(p)
		if !strings.HasPrefix(abs, "/") {
			abs = "/" + abs // a Windows drive path, C:/x, is file:///C:/x
		}
		return (&url.URL{Scheme: "file", Path: abs}).String(), false
	}
	return relativeURI(filepath.ToSlash(filepath.Clean(p))), true
}

// relativeURI percent-encodes a relative slash path; url.URL also puts ./ before a first segment holding a colon, which would read as a scheme.
func relativeURI(p string) string {
	return (&url.URL{Path: p}).String()
}

// countSeverity counts the findings of one severity.
func countSeverity(fs []Finding, sev string) int {
	n := 0
	for _, f := range fs {
		if f.Severity == sev {
			n++
		}
	}
	return n
}

// position is a finding's place in its file as text, file:line:col or file@offset.
func position(f Finding) string {
	s := f.File
	switch {
	case f.Line > 0:
		s += ":" + strconv.Itoa(f.Line)
		if f.Column > 0 {
			s += ":" + strconv.Itoa(f.Column)
		}
	case f.Offset != nil:
		s += "@" + strconv.FormatInt(*f.Offset, 10)
	}
	return s
}

// describeLine is one finding as one line of text, for JUnit bodies.
func describeLine(f Finding) string {
	var b strings.Builder
	b.WriteString(position(f))
	b.WriteString(": ")
	b.WriteString(f.Severity)
	b.WriteByte(' ')
	b.WriteString(f.Rule)
	for _, l := range f.Logical {
		name := cmp.Or(l.Name, l.FullyQualifiedName)
		if l.Name != "" && l.FullyQualifiedName != "" {
			name += " (" + l.FullyQualifiedName + ")"
		}
		b.WriteString(" [")
		b.WriteString(name)
		b.WriteByte(']')
	}
	b.WriteString(": ")
	b.WriteString(f.Message)
	return b.String()
}
