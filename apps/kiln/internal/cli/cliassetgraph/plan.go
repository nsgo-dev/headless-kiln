package cliassetgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/project"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// planCommand is kiln plan: NSGo Game's assets.plan.yaml, a project's queue of asset work, checked against the project's files, and fulfilled by running the kiln command lines its items name as generators. It lives beside kiln pipeline because, like it, it runs other commands through the command table.
var planCommand = &cliassemble2.Command{
	Name:    "plan",
	Args:    "[dir | assets.plan.yaml]",
	Summary: "Check a project's NSGo Game asset work plan (assets.plan.yaml) against its files, reporting picked or imported targets that are missing, missing placeholders, targets whose extension or content is not of the item's kind, duplicate targets, imported targets no scene reaches and kiln generator lines naming a command or flag kiln lacks; or fulfil it, running each planned or placeholder item's kiln generator line to write its target and marking it picked, and never running a generator that is not kiln's or a kiln command that reaches a paid or network service",
	Define:  definePlan,
	NoStep:  "kiln plan runs other kiln commands itself and rewrites its plan",
}

// Plan statuses, as NSGo Game's ValidateAssetsPlan lists them; an item without a status is planned.
const (
	planPlanned     = "planned"
	planPlaceholder = "placeholder"
	planGenerating  = "generating"
	planPicked      = "picked"
	planImported    = "imported"
)

// What kiln plan -fulfil did with an item.
const (
	planRan      = "ran"
	planWouldRun = "would-run"
	planFailed   = "failed"
	planSkipped  = "skipped"
)

// planNetwork are kiln's commands that reach asset libraries or paid generation services, with what they reach. kiln plan -fulfil never runs them: a batch's approval covers spending a person decides on, and kiln has no way to tell it was given.
// kiln gen's catalog generators, which a line names as gen <family> <kind>, run locally, so planGenerator looks them up as gen mesh <kind> or gen tex <kind>, which no entry names.
var planNetwork = map[string]string{
	"assets":    "downloads from asset libraries",
	"character": "calls paid generation services",
	"gen":       "calls paid generation services",
	"tripo":     "calls Tripo's paid service",
}

// planKindSuffixes are the file name endings a target of each plan kind may have.
var planKindSuffixes = map[string][]string{
	"image":     {".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg", ".ktx2", ".aseprite", ".ase"},
	"texture":   {".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".ktx2", ".dds", ".tga", ".exr", ".hdr"},
	"sound":     {".wav", ".ogg", ".opus", ".mp3", ".flac", ".m4a", ".aac"},
	"music":     {".wav", ".ogg", ".opus", ".mp3", ".flac", ".m4a", ".aac", ".music.yaml", ".music.yml"},
	"model":     {".glb", ".gltf", ".obj", ".fbx", ".blend", ".stl", ".ply", ".3mf", ".vox", ".usd", ".usda", ".usdz", ".abc"},
	"animation": {".glb", ".gltf", ".fbx", ".blend", ".bvh", ".abc", ".yaml", ".yml", ".png", ".webp", ".gif", ".aseprite", ".ase"},
	"tileset":   {".tileset.yaml", ".tileset.yml", ".tsj", ".tsx", ".png", ".aseprite", ".ase"},
}

// planSignatures are the extensions whose files start with a signature, and the format planSniff names for it.
var planSignatures = map[string]string{
	".png": "PNG", ".jpg": "JPEG", ".jpeg": "JPEG", ".gif": "GIF", ".webp": "WebP", ".bmp": "BMP",
	".glb": "binary glTF", ".wav": "WAV", ".ogg": "Ogg", ".opus": "Ogg", ".flac": "FLAC", ".mp3": "MP3",
}

// PlanResult is kiln plan -json's document. Items lists every item of the selected batches in plan order, with its status after the run.
type PlanResult struct {
	clicore.JSONResult
	Plan    string           `json:"plan"`
	Mode    string           `json:"mode"`
	DryRun  bool             `json:"dryRun,omitempty"`
	Written bool             `json:"written,omitempty"`
	Items   []PlanItemResult `json:"items"`
}

// PlanItemResult is one item of the plan: Exists says whether its target is on disk, Generator is its generator line, and, with -fulfil, Action is what was done with it (ran, would-run, failed or skipped), Reason why it was skipped or failed, Args the kiln command and arguments run or that would run, and Attempts how many times it ran.
type PlanItemResult struct {
	Batch     string   `json:"batch"`
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Target    string   `json:"target"`
	Status    string   `json:"status"`
	Exists    bool     `json:"exists"`
	Generator string   `json:"generator,omitempty"`
	Action    string   `json:"action,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Args      []string `json:"args,omitempty"`
	Attempts  int      `json:"attempts,omitempty"`
}

func definePlan(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		check, fulfil, dryRun, jsonOut bool
		batch                          string
	)
	fs.BoolVar(&check, "check", false, "check the plan against the project's files")
	fs.BoolVar(&fulfil, "fulfil", false, "run the kiln generator line of every planned or placeholder item, mark the items whose target it wrote picked and write the plan back")
	fs.StringVar(&batch, "batch", "", "check or fulfil only the batch with this `id`")
	fs.BoolVar(&dryRun, "dry-run", false, "with -fulfil, list the kiln commands that would run, running none and leaving the plan as it is")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		switch {
		case len(args) > 1:
			return clicore.Usagef("expected at most one project directory or plan file, got %d", len(args))
		case check == fulfil:
			return clicore.Usagef("give one of -check or -fulfil")
		case dryRun && !fulfil:
			return clicore.Usagef("-dry-run applies to -fulfil only")
		}
		if err := report.Validate(jsonOut); err != nil {
			return clicore.Usagef("%v", err)
		}
		dir, file := ".", filepath.Join(".", project.AssetsPlanFileName)
		if len(args) == 1 {
			info, err := os.Stat(args[0])
			switch {
			case err != nil:
				return err
			case info.IsDir():
				dir, file = args[0], filepath.Join(args[0], project.AssetsPlanFileName)
			default:
				dir, file = filepath.Dir(args[0]), args[0]
			}
		}
		doc := &PlanResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "plan"}, Plan: file, Mode: "check", DryRun: dryRun, Items: []PlanItemResult{}}
		if fulfil {
			doc.Mode = "fulfil"
		}
		data, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) && (len(args) == 0 || file != args[0]) {
			return fmt.Errorf("%s has no %s", dir, project.AssetsPlanFileName)
		}
		if err != nil {
			return err
		}
		plan, err := project.ParseAssetsPlan(data)
		if err != nil {
			d, ok := diag.FromLoadErr(err, diag.StageSchema)
			if !ok {
				d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, Message: err.Error()}
			}
			d.File = file
			d.Locate(data)
			doc.Diagnostics = append(doc.Diagnostics, d)
			return finishPlan(a, report, jsonOut, doc)
		}
		if batch != "" && !slices.ContainsFunc(plan.Batches, func(b project.AssetsPlanBatch) bool { return b.ID == batch }) {
			ids := make([]string, len(plan.Batches))
			for i, b := range plan.Batches {
				ids[i] = b.ID
			}
			return clicore.Usagef("-batch %q names no batch of %s, whose batches are %s", batch, file, strings.Join(ids, ", "))
		}
		p := &planRun{a: a, dir: dir, file: file, plan: plan, batch: batch}
		var fulfilDiags []diag.Diagnostic
		if fulfil {
			if p.inProcess, err = clicore.SameDir(dir); err != nil {
				return err
			}
			var changed bool
			doc.Items, fulfilDiags, changed = p.fulfil(dryRun)
			if changed {
				if data, err = project.EncodeAssetsPlan(plan); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(file, data); err != nil {
					return err
				}
				doc.Written = true
			}
		}
		checked := p.check()
		if !fulfil {
			doc.Items = p.items()
		}
		for i := range doc.Items {
			doc.Items[i].Exists = p.exists(doc.Items[i].Target)
		}
		for _, d := range append(checked, fulfilDiags...) {
			d.Locate(data)
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
		return finishPlan(a, report, jsonOut, doc)
	}
}

func finishPlan(a *cliassemble2.App, report *clireport.Flags, jsonOut bool, doc *PlanResult) error {
	diag.Sort(doc.Diagnostics)
	stdout := a.Stdout
	if err := report.Write(stdout, &clireport.Run{Command: "plan", Inputs: []string{doc.Plan}, Findings: clireport.Diagnostics(doc.Diagnostics)}); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(jsonOut, doc, &doc.JSONResult, func(w io.Writer) { writePlanSummary(w, doc) })
}

// writePlanSummary writes one line per item: batch/id, status, target, and what -fulfil did with it.
func writePlanSummary(w io.Writer, doc *PlanResult) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, it := range doc.Items {
		target := it.Target
		if !it.Exists {
			target += " (missing)"
		}
		line := fmt.Sprintf("%s/%s\t%s\t%s\t%s", it.Batch, it.ID, it.Kind, it.Status, target)
		switch it.Action {
		case "":
		case planRan, planWouldRun:
			line += fmt.Sprintf("\t%s: kiln %s", it.Action, strings.Join(it.Args, " "))
		default:
			line += fmt.Sprintf("\t%s: %s", it.Action, it.Reason)
		}
		fmt.Fprintln(tw, line)
	}
	_ = tw.Flush()
	if doc.Written {
		fmt.Fprintf(w, "wrote %s\n", doc.Plan)
	}
}

// planRun holds one run of kiln plan over a parsed plan.
type planRun struct {
	a         *cliassemble2.App
	dir, file string
	plan      *project.AssetsPlan
	batch     string
	inProcess bool
}

// selected calls f with every item of the selected batches, in plan order, with its field path in the plan.
func (p *planRun) selected(f func(b *project.AssetsPlanBatch, it *project.AssetsPlanItem, field string)) {
	for bi := range p.plan.Batches {
		b := &p.plan.Batches[bi]
		if p.batch != "" && b.ID != p.batch {
			continue
		}
		for ai := range b.Assets {
			f(b, &b.Assets[ai], fmt.Sprintf("batches[%d].assets[%d]", bi, ai))
		}
	}
}

func (p *planRun) items() []PlanItemResult {
	out := []PlanItemResult{}
	p.selected(func(b *project.AssetsPlanBatch, it *project.AssetsPlanItem, _ string) {
		out = append(out, planItem(b, it))
	})
	return out
}

func planItem(b *project.AssetsPlanBatch, it *project.AssetsPlanItem) PlanItemResult {
	return PlanItemResult{Batch: b.ID, ID: it.ID, Kind: it.Kind, Target: it.Target, Status: planStatus(it), Generator: it.Generator}
}

func planStatus(it *project.AssetsPlanItem) string {
	if it.Status == "" {
		return planPlanned
	}
	return it.Status
}

// abs returns the operating-system path of a project-relative slash path.
func (p *planRun) abs(rel string) string { return filepath.Join(p.dir, filepath.FromSlash(rel)) }

func (p *planRun) exists(rel string) bool {
	_, err := os.Stat(p.abs(rel))
	return err == nil
}

func (p *planRun) diag(sev, code, stage, field, msg, fix string) diag.Diagnostic {
	return diag.Diagnostic{Severity: sev, Code: code, Stage: stage, File: p.file, Field: field, Message: msg, Fix: fix}
}

// check returns the findings about the selected items: their targets, placeholders and generator lines.
func (p *planRun) check() []diag.Diagnostic {
	var ds []diag.Diagnostic
	// Duplicates are found across the whole plan, so an item of another batch still counts.
	owner := map[string]string{}
	for _, b := range p.plan.Batches {
		for _, it := range b.Assets {
			if t := path.Clean(it.Target); owner[t] == "" {
				owner[t] = b.ID + "/" + it.ID
			}
		}
	}
	var imported []string
	p.selected(func(b *project.AssetsPlanBatch, it *project.AssetsPlanItem, field string) {
		name := b.ID + "/" + it.ID
		if first := owner[path.Clean(it.Target)]; first != name {
			ds = append(ds, p.diag(diag.Error, diag.CodePlanDuplicateTarget, diag.StageLint, field+".target", fmt.Sprintf("%s's target %s is also the target of %s", name, it.Target, first), "give each item a target of its own"))
		}
		status := planStatus(it)
		exists := p.exists(it.Target)
		if !exists && (status == planPicked || status == planImported) {
			fix := "write the file, or set status back to planned"
			if g := planGenerator(it.Generator, it.Target); g.kiln && g.network == "" {
				fix = "set status back to planned and run kiln plan -fulfil"
			}
			ds = append(ds, p.diag(diag.Error, diag.CodePlanTargetMissing, diag.StageLint, field+".target", fmt.Sprintf("%s is %s but its target %s does not exist", name, status, it.Target), fix))
		}
		if it.Placeholder != "" && !p.exists(it.Placeholder) {
			ds = append(ds, p.diag(diag.Error, diag.CodePlanPlaceholderMissing, diag.StageLint, field+".placeholder", fmt.Sprintf("%s's placeholder %s does not exist", name, it.Placeholder), "write the placeholder file, or remove placeholder"))
		}
		ds = append(ds, p.checkKind(name, it, field, exists)...)
		if exists && status == planImported {
			imported = append(imported, path.Clean(it.Target))
		}
		g := planGenerator(it.Generator, it.Target)
		for _, pr := range g.problems {
			ds = append(ds, p.diag(pr.severity, pr.code, diag.StageLint, field+".generator", name+": "+pr.msg, pr.fix))
		}
	})
	return append(ds, p.checkUnused(imported)...)
}

// checkKind reports a target whose name does not end as its kind's files do, or whose content starts with another format's signature than its extension's.
func (p *planRun) checkKind(name string, it *project.AssetsPlanItem, field string, exists bool) []diag.Diagnostic {
	lower := strings.ToLower(it.Target)
	if !slices.ContainsFunc(planKindSuffixes[it.Kind], func(s string) bool { return strings.HasSuffix(lower, s) }) {
		return []diag.Diagnostic{p.diag(diag.Error, diag.CodePlanKindMismatch, diag.StageLint, field+".target", fmt.Sprintf("%s is a %s, but its target %s does not end as a %s file does", name, it.Kind, it.Target, it.Kind), "end the target in one of "+strings.Join(planKindSuffixes[it.Kind], ", ")+", or correct kind")}
	}
	want := planSignatures[path.Ext(lower)]
	if !exists || want == "" {
		return nil
	}
	abs := p.abs(it.Target)
	if ptr, ok := lfsguard.Sniff(abs); ok {
		return []diag.Diagnostic{p.diag(diag.Warning, diag.CodeLFSPointer, diag.StageLint, field+".target", fmt.Sprintf("%s's target %s is a Git LFS pointer, content not fetched (oid sha256:%s), so its format is unchecked", name, it.Target, lfsguard.ShortOID(ptr.OID)), lfsguard.FetchCommand(abs))}
	}
	head, err := planHead(abs)
	if err != nil {
		return []diag.Diagnostic{p.diag(diag.Error, diag.CodePlanKindMismatch, diag.StageLint, field+".target", fmt.Sprintf("%s's target %s cannot be read: %v", name, it.Target, err), "")}
	}
	if got := planSniff(head); got != want {
		holds := "no " + want + " signature"
		if got != "" {
			holds = got + " data"
		}
		return []diag.Diagnostic{p.diag(diag.Error, diag.CodePlanKindMismatch, diag.StageLint, field+".target", fmt.Sprintf("%s's target %s is named as %s but holds %s", name, it.Target, want, holds), "rename it after its format, or regenerate it")}
	}
	return nil
}

func planHead(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 16)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return head[:n], nil
}

// planSniff names the format data starts with, among those planSignatures lists, or "" for other data.
func planSniff(b []byte) string {
	riff := func(form string) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == form }
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "PNG"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "JPEG"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "GIF"
	case riff("WEBP"):
		return "WebP"
	case riff("WAVE"):
		return "WAV"
	case bytes.HasPrefix(b, []byte("BM")):
		return "BMP"
	case bytes.HasPrefix(b, []byte("glTF")):
		return "binary glTF"
	case bytes.HasPrefix(b, []byte("OggS")):
		return "Ogg"
	case bytes.HasPrefix(b, []byte("fLaC")):
		return "FLAC"
	case bytes.HasPrefix(b, []byte("ID3")), len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0:
		return "MP3"
	}
	return ""
}

// checkUnused warns about imported targets that kiln assetgraph finds no root reaching. A project with no scene, cutscene, game.yaml or embedding Go file has no roots, and then nothing is reported.
func (p *planRun) checkUnused(imported []string) []diag.Diagnostic {
	if len(imported) == 0 {
		return nil
	}
	rep, err := assetgraph.Build(p.dir, assetgraph.Options{Pipeline: pipelineSteps})
	if err != nil || len(rep.Roots) == 0 {
		return nil
	}
	var ds []diag.Diagnostic
	p.selected(func(b *project.AssetsPlanBatch, it *project.AssetsPlanItem, field string) {
		t := path.Clean(it.Target)
		if planStatus(it) == planImported && slices.Contains(imported, t) && slices.Contains(rep.Unused, t) {
			ds = append(ds, p.diag(diag.Warning, diag.CodePlanTargetUnused, diag.StageLint, field+".target", fmt.Sprintf("%s/%s is imported but no root of the project reaches its target %s", b.ID, it.ID, it.Target), "reference it from a scene or resource, or set status to picked until it is"))
		}
	})
	return ds
}

// planProblem is one finding about a generator line.
type planProblem struct{ severity, code, msg, fix string }

// planGen is what a generator line runs: kiln reports whether it is a kiln command line at all, name the command it names, args the command and its arguments as kiln plan -fulfil runs them, network why kiln plan never runs it, and problems what is wrong with it.
type planGen struct {
	kiln     bool
	name     string
	args     []string
	network  string
	problems []planProblem
}

func (g *planGen) add(sev, code, format string, args ...any) {
	g.problems = append(g.problems, planProblem{severity: sev, code: code, msg: fmt.Sprintf(format, args...)})
}

func (g *planGen) hasErrors() bool {
	return slices.ContainsFunc(g.problems, func(pr planProblem) bool { return pr.severity == diag.Error })
}

// planGenerator reads a generator line. A line whose first word is kiln names a kiln command: it must be one kiln has that can run on its own, with flags it has, writing the target. A command whose -o takes a file and is not set gets -o target added; one whose -o takes a folder must write into the target's folder.
func planGenerator(line, target string) planGen {
	var g planGen
	words, err := planFields(line)
	if err != nil {
		if strings.HasPrefix(strings.TrimSpace(line), "kiln ") {
			g.kiln = true
			g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: %v", line, err)
		}
		return g
	}
	if len(words) == 0 || words[0] != "kiln" {
		return g
	}
	g.kiln = true
	if len(words) < 2 {
		g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q names no kiln command", line)
		return g
	}
	name, rest := words[1], words[2:]
	c := stepLookup(name)
	if name == clikit.GenCommand && len(rest) > 0 && cligen.IsFamily(rest[0]) {
		gen, after, err := cligen.Resolve(rest)
		if err != nil {
			g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: %v", line, err)
			return g
		}
		c, name, rest = gen.Named(), gen.Name(), after
	}
	g.name = name
	switch {
	case c == nil && RemovedMessage(name) != "":
		g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: %s", line, RemovedMessage(name))
		return g
	case c == nil:
		g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: kiln has no command %q", line, name)
		g.problems[len(g.problems)-1].fix = "kiln help lists the commands"
		return g
	case c.NoStep != "":
		g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: kiln %s cannot run from a plan: %s", line, name, c.NoStep)
		return g
	}
	g.network = planNetwork[name]
	fs := cliassemble2.NewFlagSet(c, io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	fs.Usage = func() {}
	positional, err := clikit.ParseInterspersed(fs, rest)
	if err != nil {
		g.add(diag.Error, diag.CodePlanGeneratorUnknown, "generator %q: %v", line, err)
		g.problems[len(g.problems)-1].fix = "kiln help " + name + " lists its flags"
		return g
	}
	want := path.Clean(target)
	same := func(v string) bool { return v != "" && path.Clean(filepath.ToSlash(v)) == want }
	set := map[string]bool{}
	mentions := slices.ContainsFunc(positional, same)
	fs.Visit(func(f *flag.Flag) {
		set[f.Name] = true
		mentions = mentions || same(f.Value.String())
	})
	g.args = append(strings.Fields(name), rest...)
	o := fs.Lookup("o")
	switch {
	case o == nil:
		if !mentions {
			g.add(diag.Warning, diag.CodePlanGeneratorOutput, "generator %q: kiln %s has no -o flag and the line does not name the target %s, so whether it writes it shows only once it runs", line, name, target)
		}
	case planFolderFlag(o):
		if d := path.Clean(filepath.ToSlash(o.Value.String())); d != path.Dir(want) {
			g.add(diag.Error, diag.CodePlanGeneratorOutput, "generator %q: kiln %s writes into -o %s, not %s, the folder of the target %s", line, name, d, path.Dir(want), target)
			g.problems[len(g.problems)-1].fix = "set -o " + path.Dir(want)
		}
	case set["o"]:
		if !same(o.Value.String()) {
			g.add(diag.Error, diag.CodePlanGeneratorOutput, "generator %q writes -o %s, not the target %s", line, o.Value.String(), target)
			g.problems[len(g.problems)-1].fix = "set -o " + target + ", or drop -o so kiln plan adds it"
		}
	default:
		g.args = append(g.args, "-o", target)
	}
	return g
}

// planFolderFlag reports whether f, an -o flag, names a folder rather than a file, as kiln sfx's and kiln music's do.
func planFolderFlag(f *flag.Flag) bool {
	name, _ := flag.UnquoteUsage(f)
	return name == "dir"
}

// planFields splits a generator line into words: blanks separate them, single quotes keep everything up to the next one, double quotes everything up to the next unescaped one, and a backslash outside single quotes keeps the character after it. Pipes, redirections, command separators and expansions are refused, since a generator runs one kiln command and no shell.
func planFields(line string) ([]string, error) {
	var (
		words  []string
		cur    strings.Builder
		inWord bool
		quote  rune
		escape bool
	)
	for _, r := range line {
		switch {
		case escape:
			cur.WriteRune(r)
			escape = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch r {
			case '"':
				quote = 0
			case '\\':
				escape = true
			default:
				cur.WriteRune(r)
			}
		case r == '\\':
			escape, inWord = true, true
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case unicode.IsSpace(r):
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		case strings.ContainsRune("|&;<>`$()*?", r):
			return nil, fmt.Errorf("%q is shell syntax, and a generator runs one kiln command without a shell; quote it to pass it as is", r)
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escape {
		return nil, fmt.Errorf("unterminated quote or escape")
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}

// fulfil runs the kiln generator of every planned or placeholder item of the selected batches, or with dryRun lists what it would run, and returns every selected item with what was done, the failures and whether the plan changed.
//
// NSGo Game's assets plan records an item's maxRetries and fallbackReason but no count of the attempts made (pkg/project/assets_plan.go, AssetsPlanItem), so the retries are counted within one run: an item gets 1 + maxRetries attempts, and when they all fail its fallbackReason records why and later runs skip it until fallbackReason is cleared. https://github.com/nsgo-dev/nsgo-game/issues/4172
func (p *planRun) fulfil(dryRun bool) ([]PlanItemResult, []diag.Diagnostic, bool) {
	out := []PlanItemResult{}
	var ds []diag.Diagnostic
	changed := false
	p.selected(func(b *project.AssetsPlanBatch, it *project.AssetsPlanItem, field string) {
		res := planItem(b, it)
		g := planGenerator(it.Generator, it.Target)
		res.Action = planSkipped
		switch status := planStatus(it); {
		case status != planPlanned && status != planPlaceholder:
			res.Reason = "status is " + status
		case it.Generator == "":
			res.Reason = "no generator"
		case !g.kiln:
			res.Reason = "the generator belongs to the editor or a plugin, which runs it under the batch's approval"
		case g.network != "":
			res.Reason = fmt.Sprintf("kiln %s %s; run it under the batch's approval yourself", g.name, g.network)
		case g.hasErrors():
			res.Reason = "the generator line has errors"
		case it.FallbackReason != "":
			res.Reason = "it fell back (" + it.FallbackReason + "); clear fallbackReason to try again"
		case dryRun:
			res.Action, res.Reason, res.Args = planWouldRun, "", g.args
		default:
			res.Args = g.args
			var err error
			for res.Attempts < 1+it.MaxRetries {
				res.Attempts++
				if err = p.run(it.Target, g.args); err == nil {
					break
				}
			}
			changed = true
			if err == nil {
				it.Status, it.FallbackReason = planPicked, ""
				res.Action, res.Status = planRan, planPicked
				break
			}
			attempts := "1 attempt"
			if res.Attempts > 1 {
				attempts = fmt.Sprintf("%d attempts", res.Attempts)
			}
			it.FallbackReason = fmt.Sprintf("kiln %s failed %s: %v", g.name, attempts, err)
			res.Action, res.Reason = planFailed, err.Error()
			ds = append(ds, p.diag(diag.Error, diag.CodePlanFulfilFailed, diag.StageBuild, field+".generator", fmt.Sprintf("%s/%s: %s", b.ID, it.ID, it.FallbackReason), "fix the generator line or its inputs, then clear fallbackReason and run kiln plan -fulfil again"))
		}
		out = append(out, res)
	})
	return out, ds, changed
}

// run runs one kiln command for target and returns an error unless it succeeded and wrote target: inside this process when the working directory is the project's, since the line's paths are relative to it, else as a kiln process started there.
func (p *planRun) run(target string, args []string) error {
	abs := p.abs(target)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	before, _ := os.Stat(abs)
	var stdout, stderr []byte
	code := clicore.ExitOK
	if p.inProcess {
		var out, errOut bytes.Buffer
		sa := *p.a
		sa.Stdin, sa.Stdout, sa.Stderr = strings.NewReader(""), &out, &errOut
		code = runSub(args, &sa)
		stdout, stderr = out.Bytes(), errOut.Bytes()
	} else {
		var err error
		if stdout, stderr, code, err = p.a.RunKiln(context.Background(), p.dir, args); err != nil {
			return err
		}
	}
	if code != clicore.ExitOK {
		msg := clicore.LastLines(string(stderr), 4)
		if msg == "" {
			var doc clicore.JSONResult
			if json.Unmarshal(stdout, &doc) == nil {
				msg = doc.Error
			}
		}
		if msg == "" {
			return fmt.Errorf("exit %d", code)
		}
		return fmt.Errorf("exit %d: %s", code, msg)
	}
	after, err := os.Stat(abs)
	switch {
	case err != nil:
		return fmt.Errorf("it did not write %s", target)
	case before != nil && os.SameFile(before, after) && after.ModTime().Equal(before.ModTime()) && after.Size() == before.Size():
		return fmt.Errorf("it left %s as it was", target)
	}
	return nil
}
