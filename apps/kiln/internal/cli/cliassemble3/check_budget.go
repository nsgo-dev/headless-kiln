package cliassemble3

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// checkFix is kiln check -fix and its -o.
type checkFix struct {
	on  bool
	out string
}

// CheckFixResult is what kiln check -fix repaired and wrote.
type CheckFixResult struct {
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	// ScoreBefore is the -budget score of the model before the repairs; the check's budgetScore is the repaired model's.
	ScoreBefore int `json:"scoreBefore"`
	// FixedChecks are the game-readiness and budget checks the repairs improved, by scenepreflight check id.
	FixedChecks  []string `json:"fixedChecks,omitempty"`
	AppliedFixes []string `json:"appliedFixes,omitempty"`
	// separated is whether surfaces moved in the file that the scene it was written from still has in one plane.
	separated bool
}

// Validate rejects -o without -fix and -fix without a -budget preset, a model and a .glb -o.
func (f checkFix) Validate(path string, budget sceneprop.BudgetOptions) error {
	if !f.on {
		if f.out != "" {
			return clicore.Usagef("-o writes the model -fix repairs; add -fix")
		}
		return nil
	}
	if budget.Profile == "" {
		return clicore.Usagef("-fix repairs what a -budget preset's checks find; add -budget, such as -budget nsgo")
	}
	if !clispatial.IsModelFile(path) {
		return clicore.Usagef("-fix repairs a model, and %s is not one", path)
	}
	if f.out == "" {
		return clicore.Usagef("-fix needs -o, the .glb file the repaired model is written to")
	}
	if !strings.EqualFold(filepath.Ext(f.out), ".glb") {
		return clicore.Usagef("-o must end in .glb, got %q", f.out)
	}
	return nil
}

// apply repairs sc in place as the game-readiness checks of profile can and writes it to f.out, keeping the model's animations unless its transforms were baked. It returns what it did, the .glb written and the clips it left out.
func (f checkFix) apply(sc *sceneclothedit1.Scene, profile string) (*CheckFixResult, []byte, scenefbx.Rig, error) {
	rep, err := scenepreflight.PreflightFix(sc.Built, scenepreflight.PreflightProfile(profile))
	if err != nil {
		return nil, nil, scenefbx.Rig{}, err
	}
	baked := false
	for _, msg := range rep.AppliedFixes {
		if strings.Contains(msg, "transforms") {
			baked = true
			break
		}
	}
	var lost scenefbx.Rig
	anims := scenefbx.ModelAnimations(sc.Built)
	if baked {
		for _, an := range anims {
			lost.Clips = append(lost.Clips, an.Name)
		}
		anims = nil
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		return nil, nil, scenefbx.Rig{}, fmt.Errorf("check -fix: export: %w", err)
	}
	glb, lifted, err := authorglb.SeparateCoplanar(glb)
	if err != nil {
		return nil, nil, scenefbx.Rig{}, fmt.Errorf("check -fix: %w", err)
	}
	applied := rep.AppliedFixes
	if lifted > 0 {
		applied = append(applied, fmt.Sprintf("lifted %d surfaces off those they shared a plane with", lifted))
	}
	if err := os.MkdirAll(filepath.Dir(f.out), 0o755); err != nil {
		return nil, nil, scenefbx.Rig{}, err
	}
	if err := mediaexr.WriteFile(f.out, glb); err != nil {
		return nil, nil, scenefbx.Rig{}, err
	}
	return &CheckFixResult{File: f.out, Bytes: len(glb), ScoreBefore: rep.Before.Score, FixedChecks: rep.FixedChecks, AppliedFixes: applied, separated: lifted > 0}, glb, lost, nil
}

// modelBudget holds the model at path, measured on sc, to budget: its budget and game-readiness findings, the limits of its .glb (glb, or the file or sc exported when nil) and the score of budget's preset.
func modelBudget(path string, sc *sceneclothedit1.Scene, glb []byte, budget sceneprop.BudgetOptions) ([]diag.Diagnostic, *int, error) {
	ds, score, err := authorglb.BudgetFindings(path, sc, budget)
	if err != nil || !budget.GLBLimits() {
		return ds, score, err
	}
	if glb == nil {
		if glb, err = authorglb.ModelGLB(path, sc); err != nil {
			return nil, nil, err
		}
	}
	gds, err := authorglb.GLBBudgetFindings(path, glb, budget)
	return append(ds, gds...), score, err
}

// finish reports doc: its summary, its findings and, on a model that passed, a last line of what was checked and what was not.
func (doc *CheckResult) finish(a *cliassemble2.App, asJSON bool, profile string) error {
	err := a.FinishReport(asJSON, doc, &doc.JSONResult, doc.writeSummary(profile))
	if err == nil && !asJSON {
		c := doc.CheckCoverage
		if len(c.Checked) == 0 {
			c.Checked = doc.looked
		}
		clispatial.WriteCoverage(a.Stdout, doc.Diagnostics, c)
	}
	return err
}

// writeSummary returns the summary kiln check writes before its findings: the -budget preset's score and what -fix wrote, then the collision summary.
func (doc *CheckResult) writeSummary(profile string) func(w io.Writer) {
	return func(w io.Writer) {
		if doc.BudgetScore != nil {
			fmt.Fprintf(w, "budget %s: score %d/100\n", profile, *doc.BudgetScore)
		}
		if f := doc.Fix; f != nil {
			fmt.Fprintf(w, "fixed: %s (score %d -> %d, %d checks fixed, %d bytes)\n", f.File, f.ScoreBefore, *doc.BudgetScore, len(f.FixedChecks), f.Bytes)
		}
		clicore.WriteCollisionSummary(w, doc.Collision)
	}
}

// budgetPresetHelp lists the -budget presets with their limits, from the platform table.
func budgetPresetHelp() string {
	var parts []string
	for _, p := range scenepreflight.PlatformProfiles() {
		b, err := scenepreflight.PlatformBudgetFor(p)
		if err != nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%dk tris, %d draw calls, %d materials, %d joints per skin, %d texels, %d MiB file, %d MiB VRAM)", p, b.MaxTriangles/1000, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim, b.MaxFileBytes>>20, b.MaxVRAMBytes>>20))
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}
