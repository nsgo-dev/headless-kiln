package cliassemble3

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
)

// runSpatialInspect adds the -measure, -contacts, -section and -thickness results to doc.
func runSpatialInspect(doc *InspectResult, sc *sceneclothedit1.Scene, f clispatial.SpatialFlags, plane clispatial.SectionPlane, measureA, measureB string) error {
	if measureA != "" {
		mr, err := clispatial.MeasureObjects(sc, measureA, measureB)
		if err != nil {
			return clicore.Usagef("-measure: %v", err)
		}
		doc.Measure = mr
	}
	if !f.Contacts && plane.Axis == "" && !f.Thickness {
		return nil
	}
	parts := clispatial.SpatialParts(sc)
	if f.Contacts {
		doc.Contacts = clispatial.ContactsOf(parts, f.NearGap)
	}
	if plane.Axis != "" {
		s, err := clispatial.SectionOf(parts, plane)
		if err != nil {
			return err
		}
		if f.SectionSVG != "" {
			if err := os.MkdirAll(filepath.Dir(f.SectionSVG), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(f.SectionSVG, clispatial.SectionSVG(s)); err != nil {
				return err
			}
			s.SVG = f.SectionSVG
		}
		doc.Section = s
	}
	if f.Thickness {
		doc.Thickness = clispatial.ThicknessOf(parts, f.MinWall)
	}
	return nil
}

// writeSpatialSummary writes the text form of the spatial results.
func writeSpatialSummary(w io.Writer, doc *InspectResult) {
	if c := doc.Contacts; c != nil {
		fmt.Fprintf(w, "contacts: %d intersecting, %d touching, %d near gap, %d disjoint\n", c.IntersectingPairs, c.ContactPairs, c.NearGapPairs, c.DisjointPairs)
		for _, p := range c.Pairs {
			if p.State == cadcore.ContactDisjoint {
				continue
			}
			fmt.Fprintf(w, "  %s %s - %s: clearance %g m at %s\n", p.State, p.PartA, p.PartB, p.Clearance, clicore.FmtVec(p.PointB))
		}
	}
	if s := doc.Section; s != nil {
		fmt.Fprintf(w, "section %s=%g: %d loops, area %g m2, perimeter %g m\n", s.Axis, s.Coord, s.LoopCount, s.Area, s.Perimeter)
		for _, l := range s.Loops {
			fmt.Fprintf(w, "  %s: area %g m2, perimeter %g m, bounds %s..%s\n", l.Object, l.Area, l.Perimeter, clicore.FmtVec(l.Bounds.Min), clicore.FmtVec(l.Bounds.Max))
		}
	}
	for _, id := range clicore.SortedKeys(doc.Thickness) {
		t := doc.Thickness[id]
		fmt.Fprintf(w, "thickness %s: min %g m at %s, p05 %g m, median %g m, %d samples", id, t.Min, clicore.FmtVec(t.MinAt), t.P05, t.Median, t.Samples)
		if t.Thin > 0 {
			fmt.Fprintf(w, ", %d thinner than -min-wall", t.Thin)
		}
		fmt.Fprintln(w)
	}
}

// budgetScene is the scene a model's game-asset budget is measured on. A model file that kiln cad, kiln sculpt or kiln assemble builds is measured as the .glb that command writes, the file an engine imports, so the triangle count follows the sculpt's triangles, the bones its skin and the textures its baked maps; an imported model is measured as loaded, in sc. The scene is nil, with the build's diagnostics, when that build fails.
func budgetScene(path string, sc *sceneclothedit1.Scene, vars clicore.ModelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, climesh.BuildCacheUse, error) {
	if name, _ := cliassemble2.ModelBuilder(path); name != "" {
		return cliassemble2.LoadShippedGLB(path, vars)
	}
	return sc, nil, "", nil
}

// cachedReport runs run, the command name on the model file at path, or writes what an earlier run of it wrote when the file, every file it refers to and the flags are the same. Only a run without errors is kept, and only of a file kiln has to build.
func cachedReport(a *cliassemble2.App, fs *flag.FlagSet, name, path string, asJSON bool, vars clicore.ModelVars, run func(a *cliassemble2.App) error) error {
	kind, _ := cliassemble2.ModelBuilder(path)
	if kind == "" || a.OnResult != nil {
		return run(a)
	}
	cache := clicore.OpenReportCache(fs, name, path, asJSON, vars)
	if stdout, stderr, ok := cache.LookupReport(); ok {
		_, err := a.Stdout.Write(stdout)
		_, eerr := a.Stderr.Write(stderr)
		return errors.Join(err, eerr)
	}
	var stdout, stderr bytes.Buffer
	sub := *a
	sub.Stdout, sub.Stderr = io.MultiWriter(a.Stdout, &stdout), io.MultiWriter(a.Stderr, &stderr)
	if err := run(&sub); err != nil {
		return err
	}
	// A later run that writes this report again did take its build from the cache.
	cache.StoreReport(bytes.Replace(stdout.Bytes(), []byte(`"buildCache": "miss"`), []byte(`"buildCache": "hit"`), 1), stderr.Bytes())
	return nil
}

// inspectModel measures a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml model as built, with no camera, lights or animation.
func inspectModel(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, path string, sf clispatial.SpatialFlags, plane clispatial.SectionPlane, measureA, measureB string, topology, featuresOn bool, isolateStr, hideStr string, ps *clispatial.PrintSetup) error {
	if err := clispatial.RejectSceneFlags(fs, path); err != nil {
		return err
	}
	isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
	if err != nil {
		return err
	}
	hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
	if err != nil {
		return err
	}
	sc, ds, _, err := clispatial.LoadModelFile(path, sf.Vars)
	if err != nil {
		return err
	}
	doc := InspectResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "inspect", Diagnostics: ds},
		Scene:      inspectScene{File: path, GOARCH: runtime.GOARCH},
		Lights:     []scenescatter.LightInfo{}, Islands: []scenescatter.Island{},
	}
	if fi, err := os.Stat(path); err == nil {
		doc.Scene.FileBytes = fi.Size()
	}
	if sc == nil {
		return a.FinishReport(c.Json, &doc, &doc.JSONResult, nil)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
	if err != nil {
		return clicore.Usagef("%v", err)
	}
	defer restoreVis()
	if err := inspectModelAsset(&doc, path, sc, sf.Vars, isoIDs, hideIDs); err != nil {
		return err
	}
	if doc.Variants, err = clispatial.ModelVariants(path); err != nil {
		return err
	}
	doc.Clips = modelClips(sc.Built)
	if b, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
		doc.Scene.WorldBounds = &scenecore4.Box{Min: scenecore2.Vec{clicore.Round4(b.Min.X), clicore.Round4(b.Min.Y), clicore.Round4(b.Min.Z)}, Max: scenecore2.Vec{clicore.Round4(b.Max.X), clicore.Round4(b.Max.Y), clicore.Round4(b.Max.Z)}}
	}
	if err := runSpatialInspect(&doc, sc, sf, plane, measureA, measureB); err != nil {
		return err
	}
	if topology {
		doc.Topology, doc.ModelTopology = sceneclothedit2.AnalyzeTopology(sc), scenetopology.AnalyzeModel(sc.Built)
	}
	if ps != nil {
		run, err := clispatial.RunPrint(sc, ps)
		if err != nil {
			return err
		}
		doc.Print = run.Info
	}
	if featuresOn {
		units, scale, err := clicore.ModelUnits(path)
		if err != nil {
			return err
		}
		doc.Features = clicore.FeaturesOf(sc, units, scale)
	}
	diag.Sort(doc.Diagnostics)
	return a.FinishReport(c.Json, &doc, &doc.JSONResult, func(w io.Writer) { writeInspectSummary(w, &doc) })
}

// inspectModelAsset sets doc's asset to what check -budget measures on the model, with -isolate and -hide applied. A failed build leaves it unset and adds the build's errors.
func inspectModelAsset(doc *InspectResult, path string, sc *sceneclothedit1.Scene, vars clicore.ModelVars, isoIDs, hideIDs []string) error {
	asc, bds, use, err := budgetScene(path, sc, vars)
	doc.BuildCache = use
	if err != nil {
		return err
	}
	if asc == nil {
		for _, d := range bds {
			if d.Severity == diag.Error {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		return nil
	}
	if asc != sc {
		restore, err := scenecore6.ApplyVisibility(asc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restore()
	}
	doc.Scene.Asset = sceneprop.MeasureAsset(asc)
	return nil
}

// checkModel builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml model and checks its clearances and walls against -min-clearance and -min-wall.
func checkModel(a *cliassemble2.App, fs *flag.FlagSet, c *clicore.Common, path string, sf clispatial.SpatialFlags, ps *clispatial.PrintSetup, budget sceneprop.BudgetOptions, fix checkFix, colliderTol float64, lm lightmapGate, pen *penetrationRun) error {
	if err := clispatial.RejectSceneFlags(fs, path); err != nil {
		return err
	}
	m, ds, err := clispatial.LoadModelBuild(path, sf.Vars)
	if err != nil {
		return err
	}
	if sf.Units, _, err = clicore.ModelUnits(path); err != nil {
		return err
	}
	if !clicore.IsStandaloneModelPath(path) {
		pds, err := authorglb.PaletteFindings(context.Background(), path, sf.Palette)
		if err != nil {
			if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
				return clicore.Usagef("%s", ue.Msg)
			}
			return err
		}
		ds = append(ds, pds...)
	}
	doc := CheckResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", Diagnostics: ds}, Scene: path}
	if m != nil {
		mds, info, err := clispatial.ModelFindings(path, m.Sc, m.Loc, sf, ps)
		if err != nil {
			return err
		}
		doc.Diagnostics, doc.Print = append(doc.Diagnostics, mds...), info
		if m.BuildFindings != nil {
			if doc.Diagnostics, err = m.BuildFindings(doc.Diagnostics); err != nil {
				return err
			}
		}
		if budget.Active() {
			if err = modelBudgetFindings(&doc, path, m.Sc, budget, fix, sf.Vars); err != nil {
				return err
			}
		}
		doc.CheckCoverage = clispatial.ModelCoverage(path, budget)
		if clicore.IsStandaloneModelPath(path) {
			doc.Diagnostics = append(doc.Diagnostics, authorglb.DegenerateWarnings(path, m.Sc, budget)...)
		}
		doc.Diagnostics = append(doc.Diagnostics, lm.Findings(path, m.Sc, false)...)
		cds, cr := clicore.ColliderFindings(path, m.Sc, colliderTol)
		doc.Diagnostics, doc.Collision = append(doc.Diagnostics, cds...), cr
		drawn := m.Sc
		if doc.Fix != nil && doc.Fix.separated {
			fixed, _, err := clispatial.LoadModelBuild(doc.Fix.File, clicore.ModelVars{})
			if err != nil {
				return err
			}
			if fixed != nil {
				drawn = fixed.Sc
			}
		}
		doc.Diagnostics = append(doc.Diagnostics, authorglb.CoplanarFindings(path, drawn, authorglb.SpatialLocator(m.Loc))...)
	}
	pen.Add(&doc)
	diag.Sort(doc.Diagnostics)
	return doc.finish(a, c.Json, budget.Profile)
}

// modelBudgetFindings adds to doc the findings of path held to a game-asset budget, measured on the scene budgetScene gives, the -budget preset's score and how that build used the build cache; with -fix it first repairs that scene and writes it, and holds the repaired model to the budget. When that build fails, its errors that doc lacks are added instead.
func modelBudgetFindings(doc *CheckResult, path string, sc *sceneclothedit1.Scene, budget sceneprop.BudgetOptions, fix checkFix, vars clicore.ModelVars) error {
	sc, bds, use, err := budgetScene(path, sc, vars)
	doc.BuildCache = use
	if err != nil {
		return err
	}
	if sc == nil {
		have := make(map[string]bool, len(doc.Diagnostics))
		for _, d := range doc.Diagnostics {
			have[d.String()] = true
		}
		for _, d := range bds {
			if d.Severity == diag.Error && !have[d.String()] {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		return nil
	}
	var glb []byte
	if fix.on {
		var lost scenefbx.Rig
		if doc.Fix, glb, lost, err = fix.apply(sc, budget.Profile); err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, lost.Dropped(path, "check -fix, which bakes the node transforms into the vertices here,", "apply the scale of the nodes where the model was made, then run -fix again")...)
	}
	ds, score, err := modelBudget(path, sc, glb, budget)
	if err != nil {
		return err
	}
	doc.Diagnostics, doc.BudgetScore = append(doc.Diagnostics, ds...), score
	return nil
}
