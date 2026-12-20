package cliassetgraph

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
	Summary: "Map a project's asset dependency graph from its scenes, kiln sidecars, glTF files and pipelines, and report unused files, missing references, unfetched Git LFS files, textures and materials stored twice and the size of every folder and root, as JSON or Graphviz DOT",
	Define:  defineAssetgraph,
}

type AssetgraphResult struct {
	clicore.JSONResult
	Dir string `json:"dir"`
	DOT string `json:"dot,omitempty"`
	*assetgraph.Report
}

func defineAssetgraph(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		roots                     clicore.MultiFlag
		dotPath                   string
		strict, lfsCheck, jsonOut bool
	)
	fs.Var(&roots, "root", "`file` or path.Match pattern, relative to the directory, that reachability starts from; repeatable (default every scene, cutscene and game.yaml)")
	fs.StringVar(&dotPath, "dot", "", "also write the graph as Graphviz DOT to `file`")
	fs.BoolVar(&strict, "strict", false, "fail (exit 1) when a reference names a missing file")
	fs.BoolVar(&lfsCheck, "lfs", false, "fail (exit 1) when a file something references is a Git LFS pointer whose content was not fetched")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")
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
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return clicore.Usagef("%s is not a directory", dir)
		}
		if dotPath != "" && !strings.EqualFold(filepath.Ext(dotPath), ".dot") && !strings.EqualFold(filepath.Ext(dotPath), ".gv") {
			return clicore.Usagef("-dot %q must end with .dot or .gv", dotPath)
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
	fmt.Fprintln(w, "folders:")
	for _, s := range r.Folders {
		fmt.Fprintf(w, "  %s: %d files, %s\n", s.Path, s.Files, size(s.Bytes))
	}
	if doc.DOT != "" {
		fmt.Fprintf(w, "graph: %s\n", doc.DOT)
	}
}
