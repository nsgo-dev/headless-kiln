package cliassetgraph

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/assets"
	"github.com/nsgo-dev/nsgo-game/pkg/project"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var assetgraphCommand = &cliassemble2.Command{
	Name:    "assetgraph",
	Args:    "[dir]",
	Summary: "Map a project's asset dependency graph from its scenes, kiln sidecars, glTF files and pipelines, and report unused files, missing references, unfetched Git LFS files, textures and materials stored twice and the size of every folder and root, as JSON or Graphviz DOT, or write and check NSGo Game's asset groups manifest",
	Define:  defineAssetgraph,
}

type AssetgraphResult struct {
	clicore.JSONResult
	Dir string `json:"dir"`
	DOT string `json:"dot,omitempty"`

	// GroupsFile is the asset groups manifest -groups wrote or -groups-check read.
	GroupsFile  string                     `json:"groupsFile,omitempty"`
	AssetGroups *assetgraph.GroupReport    `json:"assetGroups,omitempty"`
	Subpackages *assetgraph.SubpackagePlan `json:"subpackages,omitempty"`
	*assetgraph.Report
}

func defineAssetgraph(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		roots, groupLabels                                   clicore.MultiFlag
		dotPath, groupsOut, groupsIn, groupMax, platformName string
		strict, lfsCheck, jsonOut                            bool
	)
	fs.Var(&roots, "root", "`file` or path.Match pattern, relative to the directory, that reachability starts from; repeatable (default every scene, cutscene and game.yaml)")
	fs.StringVar(&dotPath, "dot", "", "also write the graph as Graphviz DOT to a .dot or .gv `file`")
	fs.BoolVar(&strict, "strict", false, "fail (exit 1) when a reference names a missing file")
	fs.BoolVar(&lfsCheck, "lfs", false, "fail (exit 1) when a file something references is a Git LFS pointer whose content was not fetched")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&groupsOut, "groups", "", "write NSGo Game's asset groups manifest (assets-groups.v1) to a .yaml `file`: a group per root, a shared group per set of roots sharing files, each labelled with the roots that load it; paths are relative to the directory")
	fs.StringVar(&groupsIn, "groups-check", "", "check the asset groups manifest `file` against the graph instead of writing one")
	fs.Var(&groupLabels, "group-label", "with -groups, label every group holding a file `label=pattern` matches: kind:<kind>, a folder ending in /, or a path.Match pattern; repeatable")
	fs.StringVar(&groupMax, "group-max", "", "with -groups or -groups-check, fail when a group holds more than `size` bytes, such as 2MiB")
	fs.StringVar(&platformName, "platform", "", "with -groups or -groups-check, lay out resources/ in packages as game release does for the mini game `platform` (wechat or douyin) and fail on its package limits and the export preset's caps")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("expected at most one project directory, got %d", len(args))
		}
		if err := report.Validate(jsonOut); err != nil {
			return clicore.Usagef("%v", err)
		}
		dir := "."
		if len(args) == 1 {
			dir = args[0]
		}
		if info, err := os.Stat(dir); err != nil {
			return err
		} else if !info.IsDir() {
			return clicore.Usagef("%s is not a directory", dir)
		}
		if dotPath != "" && !strings.EqualFold(filepath.Ext(dotPath), ".dot") && !strings.EqualFold(filepath.Ext(dotPath), ".gv") {
			return clicore.Usagef("-dot %q must end with .dot or .gv", dotPath)
		}
		grouping := groupsOut != "" || groupsIn != ""
		if groupsOut != "" && groupsIn != "" {
			return clicore.Usagef("-groups and -groups-check are exclusive")
		}
		for _, f := range []struct{ name, value string }{{"-groups", groupsOut}, {"-groups-check", groupsIn}} {
			if f.value != "" && !strings.EqualFold(filepath.Ext(f.value), ".yaml") && !strings.EqualFold(filepath.Ext(f.value), ".yml") {
				return clicore.Usagef("%s %q must end with .yaml or .yml", f.name, f.value)
			}
		}
		if !grouping && (len(groupLabels) > 0 || groupMax != "" || platformName != "") {
			return clicore.Usagef("-group-label, -group-max and -platform need -groups or -groups-check")
		}
		if groupsIn != "" && len(groupLabels) > 0 {
			return clicore.Usagef("-group-label labels the groups -groups writes, not the ones -groups-check reads")
		}
		var gopts assetgraph.GroupOptions
		for _, s := range groupLabels {
			l, err := assetgraph.ParseGroupLabel(s)
			if err != nil {
				return clicore.Usagef("-group-label: %v", err)
			}
			gopts.Labels = append(gopts.Labels, l)
		}
		if groupMax != "" {
			n, err := project.ParseByteSize(groupMax)
			if err != nil || n <= 0 {
				return clicore.Usagef("-group-max %q is not a byte size above 0, such as 2MiB", groupMax)
			}
			gopts.MaxBytes = n
		}
		var platform assetgraph.MiniGamePlatform
		if platformName != "" {
			var ok bool
			if platform, ok = assetgraph.MiniGamePlatformNamed(platformName); !ok {
				return clicore.Usagef("-platform %q is not wechat or douyin", platformName)
			}
		}
		doc := &AssetgraphResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assetgraph"}, Dir: dir}
		rep, err := assetgraph.Build(dir, assetgraph.Options{Roots: roots, Pipeline: pipelineSteps})
		if err != nil {
			doc.Error = err.Error()
			return a.FinishReport(jsonOut, doc, &doc.JSONResult, nil)
		}
		doc.Report = rep
		display := func(p string) string { return filepath.Join(dir, filepath.FromSlash(p)) }
		sev := diag.Warning
		if strict {
			sev = diag.Error
		}
		for _, d := range rep.Warnings {
			d.File = display(d.File)
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
		for _, m := range rep.Missing {
			msg := fmt.Sprintf("%s %q names no file", m.Field, m.Value)
			if m.Target == "" {
				msg = fmt.Sprintf("%s %q leads outside %s", m.Field, m.Value, dir)
			}
			d := diag.Diagnostic{Severity: sev, Code: diag.CodeMissingAsset, Stage: diag.StageInspect, File: display(m.File), Line: m.Line, Message: msg}
			switch {
			case m.ProducedBy != "":
				d.Fix = "kiln pipeline build writes it: " + m.ProducedBy
			case m.BuiltFrom != "":
				d.Fix = "build it from " + m.BuiltFrom
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
		for _, lp := range rep.LFSPointers {
			doc.Diagnostics = append(doc.Diagnostics, lfsPointerDiag(lp, display(lp.Path), lfsCheck))
		}
		if grouping {
			if err := assetGroups(doc, rep, gopts, groupsOut, groupsIn, display); err != nil {
				doc.Error = err.Error()
				return a.FinishReport(jsonOut, doc, &doc.JSONResult, nil)
			}
			if platformName != "" {
				plan, ds, err := assetgraph.PlanSubpackages(dir, platform)
				if err != nil {
					doc.Error = err.Error()
					return a.FinishReport(jsonOut, doc, &doc.JSONResult, nil)
				}
				doc.Subpackages = plan
				for _, d := range ds {
					d.File = display(d.File)
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
			}
		}
		if dotPath != "" {
			var buf bytes.Buffer
			if err := assetgraph.WriteDOT(&buf, rep); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dotPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(dotPath, buf.Bytes()); err != nil {
				return err
			}
			doc.DOT = dotPath
		}
		stdout := a.Stdout
		if err := report.Write(stdout, &clireport.Run{Command: "assetgraph", Findings: clireport.Diagnostics(doc.Diagnostics)}); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(jsonOut, doc, &doc.JSONResult, func(w io.Writer) { writeAssetgraphSummary(w, doc) })
	}
}

// assetGroups writes the asset groups manifest to out, or reads it from in, and adds what checking it found to doc.
func assetGroups(doc *AssetgraphResult, rep *assetgraph.Report, opts assetgraph.GroupOptions, out, in string, display func(string) string) error {
	var (
		f      *assets.GroupsFile
		checks *assetgraph.GroupReport
		err    error
	)
	absDir, errDir := filepath.Abs(doc.Dir)
	absManifest, errManifest := filepath.Abs(out + in)
	if rel, err := filepath.Rel(absDir, absManifest); errDir == nil && errManifest == nil && err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		opts.Manifest = filepath.ToSlash(rel)
	}
	if out != "" {
		if f, checks, err = assetgraph.Groups(rep, opts); err != nil {
			return err
		}
		data, err := assets.EncodeGroups(f)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		doc.GroupsFile = out
	} else {
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		if f, err = assets.ParseGroups(data); err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		checks = assetgraph.CheckGroups(rep, f, opts)
		doc.GroupsFile = in
	}
	doc.AssetGroups = checks
	for _, d := range checks.Diagnostics {
		if d.File == "" {
			d.File = doc.GroupsFile
		} else {
			d.File = display(d.File)
		}
		doc.Diagnostics = append(doc.Diagnostics, d)
	}
	return nil
}

// lfsPointerDiag reports a file that is an unfetched Git LFS pointer: an error with -lfs when anything references it, otherwise a warning.
func lfsPointerDiag(lp assetgraph.LFSPointer, file string, failReferenced bool) diag.Diagnostic {
	sev := diag.Warning
	if failReferenced && (len(lp.ReferencedBy) > 0 || len(lp.Roots) > 0) {
		sev = diag.Error
	}
	by := "referenced by nothing"
	if len(lp.ReferencedBy) > 0 {
		by = "referenced by " + strings.Join(lp.ReferencedBy, ", ")
	}
	return diag.Diagnostic{
		Severity: sev, Code: diag.CodeLFSPointer, Stage: diag.StageInspect, File: file,
		Message: fmt.Sprintf("Git LFS pointer, content not fetched (oid sha256:%s, %d bytes), %s", lfsguard.ShortOID(lp.OID), lp.Size, by),
		Fix:     lfsguard.FetchCommand(file),
	}
}

// pipelineSteps reads a pipeline file for kiln assetgraph.
func pipelineSteps(file string) ([]assetgraph.PipelineStep, error) {
	p, ds, err := loadPipeline(file)
	if err != nil {
		return nil, err
	}
	if len(ds) > 0 {
		return nil, fmt.Errorf("%s", ds[0].Message)
	}
	steps := make([]assetgraph.PipelineStep, len(p.Steps))
	for i, s := range p.Steps {
		steps[i] = assetgraph.PipelineStep{Name: s.Name, Line: s.Line, Inputs: s.Inputs, Outputs: s.Outputs}
	}
	return steps, nil
}

// writeAssetgraphSummary writes the text form of a kiln assetgraph report; the missing references follow as diagnostics.
func writeAssetgraphSummary(w io.Writer, doc *AssetgraphResult) {
	r := doc.Report
	size := assetgraph.FormatBytes
	fmt.Fprintf(w, "%s: %d asset files, %s in all; %d references, %d missing, %d unused (%s), %d duplicate textures, %d duplicate materials\n",
		doc.Dir, len(r.Files), size(r.TotalBytes), len(r.Edges), len(r.Missing), len(r.Unused), size(r.UnusedBytes), len(r.DuplicateTextures), len(r.DuplicateMaterials))
	if len(r.RootSizes) > 0 {
		fmt.Fprintln(w, "roots:")
		for _, s := range r.RootSizes {
			fmt.Fprintf(w, "  %s: %d files, %s\n", s.Path, s.Files, size(s.Bytes))
		}
	}
	if len(r.LFSPointers) > 0 {
		fmt.Fprintln(w, "git lfs pointers (content not fetched):")
		for _, lp := range r.LFSPointers {
			fmt.Fprintf(w, "  %s (oid %s, %s)", lp.Path, lfsguard.ShortOID(lp.OID), size(lp.Size))
			if len(lp.Roots) > 0 {
				fmt.Fprintf(w, " needed by %s", strings.Join(lp.Roots, ", "))
			}
			fmt.Fprintln(w)
		}
	}
	if len(r.Unused) > 0 {
		fmt.Fprintln(w, "unused:")
		for _, f := range r.Files {
			if !f.Used {
				fmt.Fprintf(w, "  %s (%s)\n", f.Path, size(f.Bytes))
			}
		}
	}
	for _, g := range r.DuplicateTextures {
		fmt.Fprintf(w, "duplicate texture %.12s, %dx%d %s, %s redundant:\n", g.Hash, g.Width, g.Height, g.Format, size(g.RedundantBytes))
		for _, it := range g.Items {
			if it.Image != nil {
				fmt.Fprintf(w, "  %s image %d %s\n", it.File, *it.Image, it.Name)
			} else {
				fmt.Fprintf(w, "  %s\n", it.File)
			}
		}
	}
	for _, g := range r.DuplicateMaterials {
		fmt.Fprintf(w, "duplicate material %.12s:\n", g.Hash)
		for _, it := range g.Items {
			if it.Material != nil {
				fmt.Fprintf(w, "  %s material %d %s\n", it.File, *it.Material, it.Name)
			} else {
				fmt.Fprintf(w, "  %s %s\n", it.File, it.Name)
			}
		}
	}
	if g := doc.AssetGroups; g != nil {
		fmt.Fprintf(w, "asset groups (%s): %d groups, %d ungrouped, %d in two groups\n", doc.GroupsFile, len(g.Groups), len(g.Ungrouped), len(g.Overlaps))
		for _, ag := range g.Groups {
			fmt.Fprintf(w, "  %s: %d files, %s", ag.Name, len(ag.Files), size(ag.Bytes))
			if len(ag.Labels) > 0 {
				fmt.Fprintf(w, ", labels %s", strings.Join(ag.Labels, ", "))
			}
			fmt.Fprintln(w)
		}
	}
	if p := doc.Subpackages; p != nil {
		fmt.Fprintf(w, "packages (%s", p.Target)
		if p.Preset != "" {
			fmt.Fprintf(w, ", preset %s", p.Preset)
		}
		fmt.Fprintf(w, "): %s packaged, %s remote\n", size(p.TotalBytes), size(p.RemoteBytes))
		for _, s := range p.Packages {
			fmt.Fprintf(w, "  %s: %d files, %s\n", s.Path, s.Files, size(s.Bytes))
		}
	}
	fmt.Fprintln(w, "folders:")
	for _, s := range r.Folders {
		fmt.Fprintf(w, "  %s: %d files, %s\n", s.Path, s.Files, size(s.Bytes))
	}
	if doc.DOT != "" {
		fmt.Fprintf(w, "graph: %s\n", doc.DOT)
	}
}
