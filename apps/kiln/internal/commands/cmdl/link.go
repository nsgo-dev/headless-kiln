package cmdl

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink/linkbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// LinkCommand builds *.link.yaml files, each a .glb linked with one instance's overrides, into .glb files of their own, rebuilding only what changed.
var LinkCommand = &clikit.Command{
	Name:    "link",
	Args:    "<file.link.yaml|dir>...",
	Summary: "Build linked assets: each *.link.yaml references a .glb by path with one instance's overrides (a KHR_materials_variants choice, material parameters, morph target weights and a root transform) and is written to <name>.glb beside it, rebuilt from the source only when the source, the overrides or kiln's link schema changed, so a change to a shared model reaches every instance while each keeps its overrides",
	Define:  linkDefine,
}

// Link statuses.
const (
	LinkBuilt      = "built"
	LinkUpToDate   = "up-to-date"
	LinkWouldBuild = "would-build"
	LinkFailed     = "failed"
	LinkNotRun     = "not-run"
)

// Reasons kiln link gives beside assetlink's.
const (
	LinkReasonUpstreamRebuilds = "upstream-rebuilds"
	LinkReasonUpstreamFailed   = "upstream-failed"
)

// LinkResult is kiln link -json's document.
type LinkResult struct {
	clikit.Result
	DryRun   bool        `json:"dryRun,omitempty"`
	Links    []LinkEntry `json:"links"`
	Built    int         `json:"built"`
	UpToDate int         `json:"upToDate"`
	Failed   int         `json:"failed"`
}

// LinkEntry is one link file and what became of it.
type LinkEntry struct {
	Link   string `json:"link"`
	Source string `json:"source,omitempty"`
	Output string `json:"output"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	// Upstream is the link file whose output this link's source is, built first.
	Upstream string `json:"upstream,omitempty"`
	// SHA256 and Bytes describe the output a build wrote or would write.
	SHA256 string `json:"sha256,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	linkbuild.Applied
}

// linkJob is one link file being built.
type linkJob struct {
	entry    LinkEntry
	file     *assetlink.File
	data     []byte
	upstream int
}

func linkDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out                   string
		force, dryRun, asJSON bool
	)
	fs.StringVar(&out, "o", "", "output .glb `file` of a single link file (default <name>.glb beside it, for <name>.link.yaml)")
	fs.BoolVar(&force, "force", false, "rebuild every link, even those whose output is up to date")
	fs.BoolVar(&dryRun, "dry-run", false, "check every link and report which would be rebuilt and why, writing nothing")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("link takes one or more *.link.yaml files or directories holding them")
		}
		files, err := linkFiles(args)
		if err != nil {
			return err
		}
		if out != "" {
			if len(files) != 1 {
				return clikit.Usagef("-o names the output of one link file, but %d were given", len(files))
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clikit.Usagef("-o must end in .glb, got %q", out)
			}
		}
		doc := LinkResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "link", Diagnostics: []diag.Diagnostic{}}, DryRun: dryRun, Links: []LinkEntry{}}
		jobs := make([]*linkJob, len(files))
		byOutput := map[string]int{}
		for i, file := range files {
			j := &linkJob{entry: LinkEntry{Link: file, Output: linkOutput(file)}, upstream: -1}
			if out != "" {
				// Cleaned so it is written with the OS's separators, as the default outputs are.
				j.entry.Output = filepath.Clean(out)
			}
			if j.data, err = os.ReadFile(file); err != nil {
				return err
			}
			if j.file, err = assetlink.Parse(file, j.data); err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Message: err.Error()}
				}
				doc.Diagnostics = append(doc.Diagnostics, d)
				j.entry.Status = LinkFailed
			} else {
				j.entry.Source = filepath.Join(filepath.Dir(file), filepath.FromSlash(j.file.Source))
			}
			key := linkKey(j.entry.Output)
			if prev, dup := byOutput[key]; dup {
				return clikit.Usagef("%s and %s both write %s", files[prev], file, j.entry.Output)
			}
			byOutput[key] = i
			jobs[i] = j
		}
		for _, j := range jobs {
			if j.entry.Source == "" {
				continue
			}
			if up, ok := byOutput[linkKey(j.entry.Source)]; ok {
				j.upstream = up
				j.entry.Upstream = jobs[up].entry.Link
			}
		}
		order, cycles := linkOrder(jobs)
		for _, i := range cycles {
			j := jobs[i]
			if j.upstream == i {
				doc.Diagnostics = append(doc.Diagnostics, linkSelfDiag(j))
			} else {
				doc.Diagnostics = append(doc.Diagnostics, linkDiag(j, diag.CodeLinkCycle, "source", fmt.Sprintf("the source %s is built by a link that depends on this one, so neither can be built first", j.entry.Source), "link the original model instead of another link's output in a loop"))
			}
			j.entry.Status = LinkFailed
		}
		for _, i := range order {
			j := jobs[i]
			if j.entry.Status == "" {
				ds, err := buildLink(j, jobs, force, dryRun)
				if err != nil {
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
			}
		}
		for _, j := range jobs {
			doc.Links = append(doc.Links, j.entry)
			switch j.entry.Status {
			case LinkBuilt, LinkWouldBuild:
				doc.Built++
			case LinkUpToDate:
				doc.UpToDate++
			default:
				doc.Failed++
			}
		}
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			for _, e := range doc.Links {
				line := e.Status + " " + e.Output
				if e.Reason != "" {
					line += " (" + e.Reason + ")"
				}
				fmt.Fprintln(a.Stdout, line)
			}
			built := "built"
			if dryRun {
				built = "would build"
			}
			fmt.Fprintf(a.Stdout, "%d %s, %d up to date, %d failed\n", doc.Built, built, doc.UpToDate, doc.Failed)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// buildLink builds j once the link it depends on, if any, has run, setting its status; an error is one reading or writing files, which stops the command.
func buildLink(j *linkJob, jobs []*linkJob, force, dryRun bool) ([]diag.Diagnostic, error) {
	e := &j.entry
	if j.upstream >= 0 {
		switch jobs[j.upstream].entry.Status {
		case LinkFailed, LinkNotRun:
			e.Status, e.Reason = LinkNotRun, LinkReasonUpstreamFailed
			return nil, nil
		case LinkWouldBuild:
			// The source is the output of a link this dry run would rebuild, so checking this link now would only check it against the output that is about to be replaced.
			e.Status, e.Reason = LinkWouldBuild, LinkReasonUpstreamRebuilds
			return nil, nil
		}
	}
	src, err := os.ReadFile(e.Source)
	if errors.Is(err, fs.ErrNotExist) {
		e.Status = LinkFailed
		return []diag.Diagnostic{linkDiag(j, diag.CodeMissingAsset, "source", fmt.Sprintf("the linked model %s does not exist", e.Source), "point source at a .glb, relative to the link file")}, nil
	}
	if err != nil {
		return nil, err
	}
	prev, err := os.ReadFile(e.Output)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if prev != nil && sameFile(e.Source, e.Output) {
		e.Status = LinkFailed
		return []diag.Diagnostic{linkSelfDiag(j)}, nil
	}
	stamp := linkbuild.NewStamp(j.file, src)
	e.Reason = linkbuild.Outdated(prev, stamp)
	if force {
		e.Reason = linkbuild.ReasonForced
	}
	if e.Reason == "" {
		e.Status = LinkUpToDate
		return nil, nil
	}
	name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(e.Link), ".yaml"), ".yml")
	name = strings.TrimSuffix(name, ".link")
	built, ap, err := linkbuild.Apply(src, j.file, name, stamp)
	if err != nil {
		e.Status, e.Reason = LinkFailed, ""
		var oe *linkbuild.OverrideError
		if errors.As(err, &oe) {
			return []diag.Diagnostic{linkDiag(j, diag.CodeLinkOverride, oe.Field, oe.Message, oe.Fix)}, nil
		}
		return []diag.Diagnostic{linkDiag(j, diag.CodeBuildFailed, "source", fmt.Sprintf("%s: %v", e.Source, err), "link a self-contained .glb")}, nil
	}
	sum := sha256.Sum256(built)
	e.Applied, e.SHA256, e.Bytes = ap, hex.EncodeToString(sum[:]), len(built)
	if dryRun {
		e.Status = LinkWouldBuild
		return nil, nil
	}
	if dir := filepath.Dir(e.Output); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	if err := mediaexr.WriteFile(e.Output, built); err != nil {
		return nil, err
	}
	e.Status = LinkBuilt
	return nil, nil
}

// linkDiag is an error on field of j's link file.
func linkDiag(j *linkJob, code, field, msg, fix string) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageBuild, File: j.entry.Link, Field: field, Message: msg, Fix: fix}
	d.Locate(j.data)
	return d
}

// linkSelfDiag is the error for a link whose output is its own source, which building would overwrite.
func linkSelfDiag(j *linkJob) diag.Diagnostic {
	return linkDiag(j, diag.CodeLinkCycle, "source", fmt.Sprintf("the output %s is the linked model %s itself, so building would overwrite the shared source", j.entry.Output, j.entry.Source), "rename the link file or pass -o so the output is a file of its own")
}

// sameFile reports whether a and b, both existing, are one file, also when written with different case on a file system that ignores it or reached through a symbolic link.
func sameFile(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}

// linkOrder returns the order to build jobs in, each after the link whose output its source is, and the jobs on a cycle of such links, which are left out.
func linkOrder(jobs []*linkJob) (order, cycles []int) {
	const (
		unseen = iota
		active
		done
	)
	state := make([]int, len(jobs))
	onCycle := make([]bool, len(jobs))
	var visit func(i int)
	visit = func(i int) {
		state[i] = active
		if up := jobs[i].upstream; up >= 0 {
			switch state[up] {
			case unseen:
				visit(up)
			case active:
				for k := up; ; k = jobs[k].upstream {
					onCycle[k] = true
					if k == i {
						break
					}
				}
			}
		}
		state[i] = done
		if !onCycle[i] {
			order = append(order, i)
		}
	}
	for i := range jobs {
		if state[i] == unseen {
			visit(i)
		}
	}
	for i, c := range onCycle {
		if c {
			cycles = append(cycles, i)
		}
	}
	return order, cycles
}

// linkOutput is where a link file's .glb goes by default: beside it, named after it.
func linkOutput(file string) string {
	base := filepath.Base(file)
	for _, s := range []string{".link.yaml", ".link.yml"} {
		if len(base) > len(s) && strings.EqualFold(base[len(base)-len(s):], s) {
			return filepath.Join(filepath.Dir(file), base[:len(base)-len(s)]+".glb")
		}
	}
	return filepath.Join(filepath.Dir(file), base+".glb")
}

// linkKey identifies a path whichever way it is written, ignoring case where its file system does, so a link cannot name its own source or another link's output in different case and go unnoticed.
func linkKey(p string) string {
	k := filepath.Clean(p)
	if abs, err := filepath.Abs(p); err == nil {
		k = abs
	}
	if foldsCase(k) {
		k = strings.ToLower(k)
	}
	return k
}

// foldsCase reports whether the file system holding the absolute path p ignores case: it looks up p's nearest existing ancestor, or p itself, whose name has letters in the other case. With no such ancestor it assumes the default of the OS, which ignores case on macOS and Windows.
func foldsCase(p string) bool {
	for d := p; ; {
		base := filepath.Base(d)
		if other := swapCase(base); other != base {
			if a, err := os.Stat(d); err == nil {
				b, err := os.Stat(filepath.Join(filepath.Dir(d), other))
				return err == nil && os.SameFile(a, b)
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
		}
		d = parent
	}
}

// swapCase turns s's upper-case letters into lower case and its lower-case letters into upper case.
func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, s)
}

// isLinkFile reports whether name ends in .link.yaml or .link.yml.
func isLinkFile(name string) bool {
	l := strings.ToLower(name)
	return strings.HasSuffix(l, ".link.yaml") || strings.HasSuffix(l, ".link.yml")
}

// linkFiles expands args into link files: a file as given, a directory into every link file under it, skipping folders whose names start with a dot; each file once, in sorted order.
func linkFiles(args []string) ([]string, error) {
	var files []string
	seen := map[string]bool{}
	add := func(p string) {
		if k := linkKey(p); !seen[k] {
			seen[k] = true
			files = append(files, p)
		}
	}
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !isLinkFile(arg) {
				return nil, clikit.Usagef("%q is not a *.link.yaml file", arg)
			}
			add(arg)
			continue
		}
		var found []string
		err = filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != arg && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if isLinkFile(d.Name()) {
				found = append(found, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, clikit.Usagef("%s holds no *.link.yaml file", arg)
		}
		for _, p := range found {
			add(p)
		}
	}
	slices.Sort(files)
	return files, nil
}
