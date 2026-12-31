package cliuv

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb/glbrules"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var BudgetfitCommand = &cliassemble2.Command{
	Name:    "budgetfit",
	Args:    "<model.glb>",
	Summary: "Reduce a GLB until it fits each platform's budget, least visual damage first, and report every step",
	Define:  defineBudgetFit,
}

// Budget metrics, named as authorglb.CheckGLBBudget names its violations.
const (
	BfFile       = "file_bytes"
	bfVRAM       = "total_vram_bytes"
	bfTriangles  = "triangles"
	bfDrawCalls  = "draw_calls"
	bfMaterials  = "materials"
	bfBones      = "max_skin_joints"
	bfInfluences = "max_influences"
	bfTexDim     = "max_texture_dim"
)

// Reduction steps in the order budgetfit tries them, the least visual damage first.
const (
	BfStepMerge      = "merge-materials"
	BfStepAtlas      = "atlas"
	BfStepTextures   = "textures"
	BfStepInfluences = "skin-influences"
	BfStepBones      = "bone-lod"
	BfStepMorphs     = "morph-prune"
	BfStepDecimate   = "decimate"
)

// bfMorphThreshold is the largest vertex offset, in metres, of a morph target budgetfit prunes: one that moves nothing visibly.
const bfMorphThreshold = 1e-4

// bfMinDecimateRatio is the smallest fraction of its triangles one decimation keeps; another pass may go further.
const bfMinDecimateRatio = 0.05

// budgetfitMetrics is what authorglb.MeasureGLBBudget measures of a GLB, as budgetfit reports it before and after each step.
type budgetfitMetrics struct {
	FileBytes     int64 `json:"fileBytes"`
	VRAMBytes     int64 `json:"vramBytes"`
	Triangles     int   `json:"triangles"`
	DrawCalls     int   `json:"drawCalls"`
	Materials     int   `json:"materials"`
	MaxTextureDim int   `json:"maxTextureDim"`
	MaxBones      int   `json:"maxBones"`
	MaxInfluences int   `json:"maxInfluences"`
	MorphTargets  int   `json:"morphTargets"`
	Animations    int   `json:"animations"`
}

// budgetfitStep is one reduction budgetfit applied.
type budgetfitStep struct {
	Pass int    `json:"pass"`
	Step string `json:"step"`
	// For lists the metrics over budget that called for the step.
	For    []string         `json:"for"`
	Detail string           `json:"detail"`
	Before budgetfitMetrics `json:"before"`
	After  budgetfitMetrics `json:"after"`
}

// budgetfitFailure is a metric still over budget once budgetfit stops, and why it could not be brought within.
type budgetfitFailure struct {
	Metric string `json:"metric"`
	Actual int64  `json:"actual"`
	Limit  int64  `json:"limit"`
	Reason string `json:"reason"`
}

// budgetfitClip is an animation clip of the written GLB.
type budgetfitClip struct {
	Name   string `json:"name"`
	Events int    `json:"events"`
}

type BudgetfitProfileReport struct {
	Profile string                    `json:"profile"`
	Limits  authorglb.GLBBudgetLimits `json:"limits"`
	File    string                    `json:"file"`
	Report  string                    `json:"report"`
	// Copied is set when the input was within budget and File is a byte-identical copy of it.
	Copied   bool               `json:"copied"`
	Passed   bool               `json:"passed"`
	Passes   int                `json:"passes"`
	Before   budgetfitMetrics   `json:"before"`
	After    budgetfitMetrics   `json:"after"`
	Steps    []budgetfitStep    `json:"steps"`
	Failures []budgetfitFailure `json:"failures,omitempty"`
	Clips    []budgetfitClip    `json:"clips,omitempty"`
}

type budgetfitResult struct {
	clicore.JSONResult
	Input    string                   `json:"input"`
	Profiles []BudgetfitProfileReport `json:"profiles"`
	Quality  *BudgetfitQuality        `json:"quality,omitempty"`
}

// budgetfitLimitsDoc is one profile's entry in a -budget-file; a field left out keeps the profile's limit.
type budgetfitLimitsDoc = glbrules.BudgetLimits

func defineBudgetFit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		profileStr string
		budgetFile string
		outDir     string
		maxPasses  int
		asJSON     bool
		qflags     bfQualityFlags
	)
	fs.StringVar(&profileStr, "profile", "", "comma-separated platform `profiles` to fit: "+scenepreflight.PlatformProfileNames()+", the per-asset budgets kiln check -budget holds a model to, or a profile the -budget-file defines")
	var oldBudget string
	fs.StringVar(&oldBudget, "budget", "", "the limits `file`, now -budget-file; -budget names a platform preset on kiln check, so budgetfit takes its platforms with -profile")
	fs.StringVar(&budgetFile, "budget-file", "", "YAML `file` mapping profile names to limits (maxTriangles, maxDrawCalls, maxMaterials, maxBones, maxInfluences, maxTextureDim, maxFileMB, maxVramMB) that override a platform profile's, or define a new profile whose other limits are unchecked")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for <stem>.<profile>.glb and its <stem>.<profile>.json report")
	fs.IntVar(&maxPasses, "max-passes", 4, "most `passes` through the reduction steps per profile")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	qflags.define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("budgetfit takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("budgetfit input %q must end with .glb", inPath)
		}
		if oldBudget != "" {
			return clicore.Usagef("-budget %s: pass the limits file as -budget-file %s; budgetfit takes its platform profiles with -profile", oldBudget, oldBudget)
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("budgetfit requires -out-dir <dir>")
		}
		if maxPasses < 1 {
			return clicore.Usagef("-max-passes must be >= 1, got %d", maxPasses)
		}
		overrides, err := readBudgetFitFile(budgetFile)
		if err != nil {
			return err
		}
		var names []string
		for raw := range strings.SplitSeq(profileStr, ",") {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" {
				continue
			}
			if slices.Contains(names, name) {
				return clicore.Usagef("-profile names %q twice", name)
			}
			names = append(names, name)
		}
		if len(names) == 0 {
			return clicore.Usagef("budgetfit requires -profile, such as mobile or mobile,desktop")
		}
		limits := make([]authorglb.GLBBudgetLimits, len(names))
		for i, name := range names {
			if limits[i], err = budgetFitLimits(name, overrides); err != nil {
				return clicore.Usagef("-profile: %v", err)
			}
		}
		qin, err := prepareBudgetfitQuality(fs, qflags, names, limits)
		if err != nil {
			return err
		}

		doc := budgetfitResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "budgetfit"}, Input: inPath, Profiles: []BudgetfitProfileReport{}}
		data, err := os.ReadFile(inPath)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		var failed []string
		for i, name := range names {
			rep, out, ds, err := fitBudget(inPath, data, name, limits[i], maxPasses)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				doc.Error = fmt.Sprintf("%s: %v", name, err)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			rep.File = filepath.Join(outDir, stem+"."+name+".glb")
			rep.Report = filepath.Join(outDir, stem+"."+name+".json")
			if err := WriteBytesAtomic(rep.File, out); err != nil {
				return err
			}
			var buf bytes.Buffer
			if err := clicore.WriteJSON(&buf, rep); err != nil {
				return err
			}
			if err := WriteBytesAtomic(rep.Report, buf.Bytes()); err != nil {
				return err
			}
			doc.Profiles = append(doc.Profiles, rep)
			if !rep.Passed {
				var why []string
				for _, f := range rep.Failures {
					why = append(why, f.Metric+": "+f.Reason)
				}
				failed = append(failed, fmt.Sprintf("%s still over budget (%s)", name, strings.Join(why, "; ")))
			}
		}
		if qin != nil {
			q, ds, err := writeBudgetfitQuality(qin, doc.Profiles)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				return err
			}
			doc.Quality = q
		}
		if len(failed) > 0 {
			doc.Error = strings.Join(failed, "; ")
		}
		if !asJSON {
			printBudgetFit(a, doc)
			if doc.Quality != nil {
				printBudgetfitQuality(a, doc.Quality)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// readBudgetFitFile reads the -budget-file, if any: limits by profile name.
func readBudgetFitFile(path string) (map[string]budgetfitLimitsDoc, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out, err := glbrules.ParseBudgetFile(raw)
	if err != nil {
		return nil, clicore.Usagef("-budget-file %s: %v", path, err)
	}
	return out, nil
}

// budgetFitLimits returns the limits of the profile name: a platform profile's, with what the -budget-file sets for it over them, or only what the file sets.
func budgetFitLimits(name string, overrides map[string]budgetfitLimitsDoc) (authorglb.GLBBudgetLimits, error) {
	var l authorglb.GLBBudgetLimits
	o, inFile := overrides[name]
	if p, err := authorglb.ParseGLBBudgetProfile(name); err == nil {
		l = authorglb.GLBBudgetLimitsForProfile(p)
	} else if !inFile {
		return l, fmt.Errorf("unknown profile %q (want %s, or a profile the -budget-file defines)", name, scenepreflight.PlatformProfileNames())
	}
	ints := []struct {
		v   *int
		dst *int
		key string
	}{{o.MaxTriangles, &l.MaxTriangles, "maxTriangles"}, {o.MaxDrawCalls, &l.MaxDrawCalls, "maxDrawCalls"}, {o.MaxMaterials, &l.MaxMaterials, "maxMaterials"}, {o.MaxBones, &l.MaxBones, "maxBones"}, {o.MaxInfluences, &l.MaxInfluences, "maxInfluences"}, {o.MaxTextureDim, &l.MaxTexDim, "maxTextureDim"}}
	for _, f := range ints {
		if f.v == nil {
			continue
		}
		if *f.v < 0 {
			return l, fmt.Errorf("%s.%s must be >= 0, got %d", name, f.key, *f.v)
		}
		*f.dst = *f.v
	}
	mbs := []struct {
		v   *float64
		dst *int64
		key string
	}{{o.MaxFileMB, &l.MaxFileBytes, "maxFileMB"}, {o.MaxVRAMMB, &l.MaxVRAMBytes, "maxVramMB"}}
	for _, f := range mbs {
		if f.v == nil {
			continue
		}
		if math.IsNaN(*f.v) || math.IsInf(*f.v, 0) || *f.v < 0 {
			return l, fmt.Errorf("%s.%s must be >= 0, got %v", name, f.key, *f.v)
		}
		*f.dst = int64(math.Round(*f.v * 1024 * 1024))
	}
	return l, nil
}

// budgetFitter fits one GLB to one profile's limits.
type budgetFitter struct {
	inPath string
	limits authorglb.GLBBudgetLimits
	data   []byte
	rep    authorglb.GLBBudgetReport
	// notes are why a step could not do more for a metric, for the failures.
	notes map[string][]string
	tried map[string][]string
	steps []budgetfitStep
	diags []diag.Diagnostic
}

// fitBudget fits data, the GLB at inPath, to limits, and returns its report and the fitted GLB: data itself when it is already within them.
func fitBudget(inPath string, data []byte, profile string, limits authorglb.GLBBudgetLimits, maxPasses int) (BudgetfitProfileReport, []byte, []diag.Diagnostic, error) {
	f := &budgetFitter{inPath: inPath, limits: limits, data: data, notes: map[string][]string{}, tried: map[string][]string{}}
	if err := f.Measure(); err != nil {
		return BudgetfitProfileReport{}, nil, nil, err
	}
	rep := BudgetfitProfileReport{Profile: profile, Limits: limits, Before: bfMetrics(f.rep), Steps: []budgetfitStep{}}
	inClips, err := glbClips(data)
	if err != nil {
		return rep, nil, nil, err
	}
	if f.rep.Pass {
		rep.Copied, rep.Passed, rep.After, rep.Clips = true, true, rep.Before, inClips
		return rep, data, nil, nil
	}
	for pass := 1; pass <= maxPasses && !f.rep.Pass; pass++ {
		rep.Passes = pass
		applied := len(f.steps)
		for _, step := range []func(int) error{f.merge, f.atlas, f.textures, f.influences, f.bones, f.morphs, f.decimate} {
			if f.rep.Pass {
				break
			}
			if err := step(pass); err != nil {
				return rep, nil, f.diags, err
			}
		}
		if len(f.steps) == applied {
			break
		}
	}
	rep.Steps = f.steps
	rep.After = bfMetrics(f.rep)
	rep.Passed = f.rep.Pass
	if rep.Clips, err = glbClips(f.data); err != nil {
		return rep, nil, f.diags, err
	}
	for _, v := range f.rep.Violations {
		rep.Failures = append(rep.Failures, budgetfitFailure{Metric: v.Metric, Actual: v.Actual, Limit: v.Limit, Reason: f.reason(v)})
	}
	for _, c := range inClips {
		i := slices.IndexFunc(rep.Clips, func(o budgetfitClip) bool { return o.Name == c.Name })
		switch {
		case i < 0:
			rep.Failures = append(rep.Failures, budgetfitFailure{Metric: "animations", Reason: fmt.Sprintf("clip %q did not survive the reductions", c.Name)})
		case rep.Clips[i].Events < c.Events:
			rep.Failures = append(rep.Failures, budgetfitFailure{Metric: "animations", Actual: int64(rep.Clips[i].Events), Limit: int64(c.Events), Reason: fmt.Sprintf("clip %q kept %d of its %d events", c.Name, rep.Clips[i].Events, c.Events)})
		}
	}
	if len(rep.Failures) > 0 {
		rep.Passed = false
	}
	return rep, f.data, f.diags, nil
}

func (f *budgetFitter) Measure() error {
	rep, err := authorglb.MeasureGLBBudget(f.data)
	if err != nil {
		return err
	}
	authorglb.CheckGLBBudget(&rep, f.limits)
	f.rep = rep
	return nil
}

// over returns which of metrics are over budget now.
func (f *budgetFitter) over(metrics ...string) []string {
	var out []string
	for _, v := range f.rep.Violations {
		if slices.Contains(metrics, v.Metric) {
			out = append(out, v.Metric)
		}
	}
	return out
}

// mark records that step tried to bring the metrics why within budget.
func (f *budgetFitter) mark(step string, why []string) {
	for _, m := range why {
		if !slices.Contains(f.tried[m], step) {
			f.tried[m] = append(f.tried[m], step)
		}
	}
}

// apply makes out the GLB if it changed anything, recording the step; why names the metrics that called for it.
func (f *budgetFitter) Apply(pass int, step string, why []string, detail string, out []byte) error {
	f.mark(step, why)
	if out == nil || bytes.Equal(out, f.data) {
		return nil
	}
	before := bfMetrics(f.rep)
	prev, prevRep := f.data, f.rep
	f.data = out
	if err := f.Measure(); err != nil {
		f.data, f.rep = prev, prevRep
		return fmt.Errorf("%s: %w", step, err)
	}
	f.steps = append(f.steps, budgetfitStep{Pass: pass, Step: step, For: why, Detail: detail, Before: before, After: bfMetrics(f.rep)})
	return nil
}

func (f *budgetFitter) note(metric, msg string) {
	if !slices.Contains(f.notes[metric], msg) {
		f.notes[metric] = append(f.notes[metric], msg)
	}
}

// load loads the current GLB as a built scene.
func (f *budgetFitter) load() (*scenemodel.Built, error) {
	sc, ds, err := climesh.LoadGLBAt(f.inPath, f.data)
	for _, d := range ds {
		if d.Severity == diag.Error {
			f.diags = append(f.diags, d)
		}
	}
	if sc == nil || sc.Built == nil || diag.HasErrors(ds) {
		if err == nil {
			err = errors.New("the model did not load")
		}
		return nil, err
	}
	return sc.Built, nil
}

// budgetFitAnims returns the clips of b, with their events, for an export.
func budgetFitAnims(b *scenemodel.Built) []scenemodel.GLBAnimation {
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	return anims
}

func budgetFitExport(b *scenemodel.Built) ([]byte, error) {
	out, _, err := sceneexportglb.ExportGLB(b, budgetFitAnims(b))
	return out, err
}

// merge deduplicates near-identical materials and joins static parts sharing one, which changes no pixel.
func (f *budgetFitter) merge(pass int) error {
	why := f.over(bfDrawCalls, bfMaterials)
	if len(why) == 0 {
		return nil
	}
	b, err := f.load()
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMerge, err)
	}
	mr, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{Tolerance: scenelod.DefaultMaterialMergeTolerance, JoinParts: true})
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMerge, err)
	}
	if mr.MaterialsAfter >= mr.MaterialsBefore && mr.DrawCallsAfter >= mr.DrawCallsBefore {
		f.mark(BfStepMerge, why)
		f.note(bfMaterials, "no two materials match")
		return nil
	}
	out, err := budgetFitExport(b)
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMerge, err)
	}
	return f.Apply(pass, BfStepMerge, why, fmt.Sprintf("materials %d -> %d, draw calls %d -> %d", mr.MaterialsBefore, mr.MaterialsAfter, mr.DrawCallsBefore, mr.DrawCallsAfter), out)
}

// atlas draws every material into one texture atlas and joins the parts, skinned ones sharing a skeleton included, into as few draw calls as their skins and nodes allow. It unwraps the model afresh, so that every texel goes to the surface that shows it; a model that cannot be unwrapped keeps its UVs, each material's textures shrunk into a tile. Triangles over budget go first, for the atlas to be laid out on the surface that stays.
func (f *budgetFitter) atlas(pass int) error {
	why := f.over(bfDrawCalls, bfMaterials)
	if len(why) == 0 {
		return nil
	}
	if err := f.simplify(pass, bfTriangles); err != nil {
		return err
	}
	size := scenelod.DefaultMaterialAtlasSize
	if f.limits.MaxTexDim > 0 && f.limits.MaxTexDim < size {
		size = max(f.limits.MaxTexDim, 16)
	}
	build := func(size int, mode scenelod.MaterialAtlasMode) (*scenemodel.Built, scenelod.MaterialAtlasResult, error) {
		b, err := f.load()
		if err != nil {
			return nil, scenelod.MaterialAtlasResult{}, err
		}
		opts := scenelod.MaterialAtlasOptions{Size: size, Margin: min(scenelod.DefaultMaterialAtlasMargin, size/8), JoinParts: true, KeepSkins: true, Mode: mode}
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				m := &d.Parts[pi].Material
				opts.Emissive = opts.Emissive || m.Emissive.X > 0 || m.Emissive.Y > 0 || m.Emissive.Z > 0
				opts.Opacity = opts.Opacity || m.AlphaMode != render3d.AlphaOpaque
			}
		}
		res, err := sceneperf.BuildMaterialAtlas(b, opts)
		return b, res, err
	}
	// The unwrap needs a power of two.
	if s := bfHalfPow2(size + 1); s >= 64 {
		size = s
	}
	b, res, err := build(size, scenelod.MaterialAtlasRebake)
	if err != nil {
		b, res, err = build(size, scenelod.MaterialAtlasRemap)
	}
	if err != nil {
		f.mark(BfStepAtlas, why)
		for _, m := range why {
			f.note(m, "the atlas failed: "+err.Error())
		}
		return nil
	}
	r := res.Report
	if r.MaterialsAfter >= r.MaterialsBefore && r.DrawCallsAfter >= r.DrawCallsBefore {
		f.mark(BfStepAtlas, why)
		return nil
	}
	out, err := budgetFitExport(b)
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepAtlas, err)
	}
	f.diags = append(f.diags, res.Diagnostics...)
	return f.Apply(pass, BfStepAtlas, why, fmt.Sprintf("%dpx atlas, materials %d -> %d, draw calls %d -> %d", size, r.MaterialsBefore, r.MaterialsAfter, r.DrawCallsBefore, r.DrawCallsAfter), out)
}

// textures downscales the embedded images to the largest size that brings texture size, VRAM and file size within budget, the normal, roughness and other data maps first, to a quarter of the colour maps' size, as a print or a painted face shows a missing texel sooner.
func (f *budgetFitter) textures(pass int) error {
	imgs, err := authorglb.GLBImages(f.data)
	if err != nil || len(imgs) == 0 {
		return err
	}
	var why []string
	if len(f.over(bfTexDim)) > 0 {
		why = append(why, bfTexDim)
	}
	var texVRAM, texBytes int64
	for _, im := range imgs {
		texVRAM += bfTexVRAM(im.Width, im.Height)
		texBytes += int64(im.Bytes)
	}
	if len(f.over(bfVRAM)) > 0 && texVRAM > 0 {
		why = append(why, bfVRAM)
	}
	if len(f.over(BfFile)) > 0 && texBytes > 0 {
		why = append(why, BfFile)
	}
	if len(why) == 0 {
		return nil
	}
	size := f.rep.MaxTextureDim
	if f.limits.MaxTexDim > 0 && size > f.limits.MaxTexDim {
		size = f.limits.MaxTexDim
	}
	roles, err := bfImageRoles(f.data)
	if err != nil {
		return err
	}
	color, data := 0, 0 // the largest side of the images of each kind
	for _, im := range imgs {
		if d := max(im.Width, im.Height); im.Index < len(roles) && scenecore6.ColorImageRole(roles[im.Index]) {
			color = max(color, d)
		} else {
			data = max(data, d)
		}
	}
	fits := func(s, sd int) bool {
		var vram, enc int64
		for _, im := range imgs {
			s := s
			if im.Index >= len(roles) || !scenecore6.ColorImageRole(roles[im.Index]) {
				s = min(s, sd)
			}
			w, h := bfScaled(im.Width, im.Height, s)
			vram += bfTexVRAM(w, h)
			enc += int64(math.Ceil(float64(im.Bytes) * float64(w*h) / float64(im.Width*im.Height)))
		}
		vramOK := f.limits.MaxVRAMBytes <= 0 || f.rep.TotalVRAMBytes-texVRAM+vram <= f.limits.MaxVRAMBytes
		fileOK := f.limits.MaxFileBytes <= 0 || f.rep.FileBytes-texBytes+enc <= f.limits.MaxFileBytes
		return (vramOK || !slices.Contains(why, bfVRAM)) && (fileOK || !slices.Contains(why, BfFile))
	}
	dataSize := min(size, max(data, 16))
	for (size > 16 || dataSize > 16) && !fits(size, dataSize) {
		if data > 0 && dataSize > 16 && (color == 0 || 4*dataSize > min(size, color)) {
			dataSize = max(16, bfHalfPow2(dataSize))
			continue
		}
		if size <= 16 {
			break
		}
		size = max(16, bfHalfPow2(size))
		dataSize = min(size, dataSize)
	}
	if !fits(size, dataSize) {
		for _, m := range why {
			if m != bfTexDim {
				f.note(m, "textures at 16px still leave it over")
			}
		}
	}
	if size >= max(color, data) && dataSize >= data {
		f.mark(BfStepTextures, why)
		return nil
	}
	detail := fmt.Sprintf("longest side %dpx -> %dpx", f.rep.MaxTextureDim, size)
	if color > 0 && data > 0 && dataSize != size {
		detail = fmt.Sprintf("colour maps %dpx -> %dpx, normal, roughness and other maps %dpx -> %dpx", color, min(color, size), data, dataSize)
	}
	out, _, _, _, err := scenecore7.CompactGLBTextures(f.data, scenecore4.TextureCompactOptions{MaxSize: size, MaxSizeData: dataSize, Format: scenecore2.TextureFormatKeep})
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepTextures, err)
	}
	return f.Apply(pass, BfStepTextures, why, detail, out)
}

// bfImageRoles is how the materials of the binary glTF data use each of its images, as scenecore6.GlbImageRoles names it.
func bfImageRoles(data []byte) ([]string, error) {
	raw, err := bfGLBJSON(data)
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var images []json.RawMessage
	if err := json.Unmarshal(doc["images"], &images); err != nil {
		return nil, err
	}
	return scenecore6.GlbImageRoles(doc, len(images)), nil
}

// bfGLBJSON returns the JSON chunk of the binary glTF data.
func bfGLBJSON(data []byte) ([]byte, error) {
	if len(data) < 20 || binary.LittleEndian.Uint32(data[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	n := int(binary.LittleEndian.Uint32(data[12:16]))
	if 20+n > len(data) {
		return nil, errors.New("truncated binary glTF JSON chunk")
	}
	return data[20 : 20+n], nil
}

// bfTexVRAM is the VRAM authorglb.MeasureGLBBudget counts for a w x h image: mipmapped RGBA8.
func bfTexVRAM(w, h int) int64 { return int64(w) * int64(h) * 4 * 4 / 3 }

// bfScaled is the size of a w x h image whose longer side is at most s, keeping its aspect ratio, as scene.CompactGLBTextures scales it.
func bfScaled(w, h, s int) (int, int) {
	if w <= s && h <= s {
		return w, h
	}
	if w >= h {
		return s, max(1, int(math.Round(float64(h)*float64(s)/float64(w))))
	}
	return max(1, int(math.Round(float64(w)*float64(s)/float64(h)))), s
}

// bfHalfPow2 is the largest power of two below s.
func bfHalfPow2(s int) int {
	p := 1
	for p*2 < s {
		p *= 2
	}
	return p
}

// influences drops each vertex's weakest bone influences beyond the budget and renormalizes the rest.
func (f *budgetFitter) influences(pass int) error {
	why := f.over(bfInfluences)
	if len(why) == 0 {
		return nil
	}
	n := f.limits.MaxInfluences
	if n > 4 {
		n = 4
	}
	out, sr, err := animconstraints.PruneSkinWeightsGLB(f.data, animconstraints.SkinPruneOptions{MaxInfluences: n, Threshold: animconstraints.DefaultSkinPruneThreshold, WeightFormat: animconstraints.SkinWeightFloat})
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepInfluences, err)
	}
	return f.Apply(pass, BfStepInfluences, why, fmt.Sprintf("at most %d influences, %d vertices pruned, %d secondary sets removed", n, sr.VerticesPruned, sr.SecondarySetsRemoved), out)
}

// bones drops the skin joints a distant or small-screen character needs least, folding each one's influences into its nearest kept ancestor, as kiln lodgen -bone-lod does for a coarser level: joints that move no vertex, then helpers, twist, finger and face joints, then the joints that weigh least.
func (f *budgetFitter) bones(pass int) error {
	why := f.over(bfBones)
	if len(why) == 0 || f.limits.MaxBones <= 0 {
		return nil
	}
	b, err := f.load()
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepBones, err)
	}
	drop := map[string]bool{}
	var skins []*scenemodel.Skin
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && !slices.Contains(skins, d.Skin) {
			skins = append(skins, d.Skin)
		}
	}
	for _, sk := range skins {
		excess := len(sk.Joints) - f.limits.MaxBones
		if excess <= 0 {
			continue
		}
		cands := bfBoneCandidates(b, sk)
		if len(cands) < excess {
			f.note(bfBones, fmt.Sprintf("skin %q has only %d joints below its roots to drop", sk.Name, len(cands)))
			excess = len(cands)
		}
		for _, j := range cands[:excess] {
			drop[sk.Joints[j].Name] = true
		}
	}
	if len(drop) == 0 {
		f.mark(BfStepBones, why)
		return nil
	}
	base := scenelod.CaptureLODParts(b)
	chain := &scenelod.LODGenChain{Levels: []scenelod.LODGenLevel{{Parts: base}, {Parts: scenelod.CaptureLODParts(b)}}, Reports: make([]scenelod.LODGenLevelReport, 2)}
	scenelod.ApplyBoneLOD(b, chain, scenelod.BoneLODOptions{Drop: func(level int, name string) bool { return level > 0 && drop[name] }})
	out, err := scenelodgen.ExportLODLevelGLB(b, chain.Levels[1], budgetFitAnims(b))
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepBones, err)
	}
	return f.Apply(pass, BfStepBones, why, fmt.Sprintf("dropped %d joints: %s", len(chain.Reports[1].DroppedJoints), strings.Join(chain.Reports[1].DroppedJoints, ", ")), out)
}

// bfBoneCandidates returns the indices of the joints of sk that have an ancestor joint in sk, in the order bones drops them.
func bfBoneCandidates(b *scenemodel.Built, sk *scenemodel.Skin) []int {
	weight := make([]float32, len(sk.Joints))
	for _, d := range b.Drawables {
		if d == nil || d.Skin != sk {
			continue
		}
		for _, p := range d.Parts {
			if p.Skin == nil {
				continue
			}
			for v, js := range p.Skin.Joints {
				if v >= len(p.Skin.Weights) {
					break
				}
				w := p.Skin.Weights[v]
				for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if j := int(js[k]); j < len(weight) && wk > weight[j] {
						weight[j] = wk
					}
				}
			}
		}
	}
	in := map[*scene3d.Node]bool{}
	for _, n := range sk.Joints {
		in[n] = true
	}
	rank := func(j int) int {
		if weight[j] == 0 {
			return 0
		}
		name := sk.Joints[j].Name
		for i, g := range []string{animimport.BoneGroupHelpers, animimport.BoneGroupTwist, animimport.BoneGroupFingers, animimport.BoneGroupFace} {
			if animimport.BoneInGroup(name, g) {
				return i + 1
			}
		}
		return 5
	}
	var out []int
	for j, n := range sk.Joints {
		if n == nil {
			continue
		}
		for p := n.Parent(); p != nil; p = p.Parent() {
			if in[p] {
				out = append(out, j)
				break
			}
		}
	}
	slices.SortStableFunc(out, func(a, b int) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(weight[a], weight[b]), cmp.Compare(b, a))
	})
	return out
}

// morphs removes morph targets that move no vertex visibly.
func (f *budgetFitter) morphs(pass int) error {
	if f.rep.MorphTargets == 0 {
		return nil
	}
	why := f.over(bfVRAM, BfFile)
	if len(why) == 0 {
		return nil
	}
	b, err := f.load()
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMorphs, err)
	}
	pr, err := sceneface.PruneMorphShapes(b, sceneface.PruneShapeOptions{UseThreshold: true, Threshold: bfMorphThreshold})
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMorphs, err)
	}
	if len(pr.Removed) == 0 {
		f.mark(BfStepMorphs, why)
		return nil
	}
	out, err := budgetFitExport(b)
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepMorphs, err)
	}
	return f.Apply(pass, BfStepMorphs, why, fmt.Sprintf("removed %d targets: %s", len(pr.Removed), strings.Join(pr.Removed, ", ")), out)
}

// decimate simplifies every mesh by the fraction of triangles the remaining excess of triangles, geometry VRAM and file size calls for.
func (f *budgetFitter) decimate(pass int) error {
	return f.simplify(pass, bfTriangles, bfVRAM, BfFile)
}

// simplify is decimate for the excess of metrics alone.
func (f *budgetFitter) simplify(pass int, metrics ...string) error {
	tris := f.rep.Triangles
	if tris == 0 {
		return nil
	}
	ratio := 1.0
	var why []string
	over := func(m string) bool { return slices.Contains(metrics, m) && len(f.over(m)) > 0 }
	if over(bfTriangles) {
		why = append(why, bfTriangles)
		ratio = min(ratio, float64(f.limits.MaxTriangles)/float64(tris))
	}
	if over(bfVRAM) && f.rep.GeometryVRAMBytes > 0 {
		why = append(why, bfVRAM)
		keep := f.rep.GeometryVRAMBytes - (f.rep.TotalVRAMBytes - f.limits.MaxVRAMBytes)
		ratio = min(ratio, float64(keep)/float64(f.rep.GeometryVRAMBytes))
	}
	if over(BfFile) {
		var texBytes int64
		if imgs, err := authorglb.GLBImages(f.data); err == nil {
			for _, im := range imgs {
				texBytes += int64(im.Bytes)
			}
		}
		if geom := f.rep.FileBytes - texBytes; geom > 0 {
			why = append(why, BfFile)
			ratio = min(ratio, float64(geom-(f.rep.FileBytes-f.limits.MaxFileBytes))/float64(geom))
		}
	}
	if len(why) == 0 {
		return nil
	}
	// Decimation lands near its target rather than on it, so aim a little under.
	ratio *= 0.97
	if ratio < bfMinDecimateRatio {
		for _, m := range why {
			f.note(m, fmt.Sprintf("it needs more than one decimation can take (%.0f%% of the triangles kept at most per pass)", 100*bfMinDecimateRatio))
		}
		ratio = bfMinDecimateRatio
	}
	b, err := f.load()
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepDecimate, err)
	}
	mr, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, scenemesh.MeshProcessOptions{DecimateRatio: float32(ratio), JoinMeeting: true, Share: scenemeshops.ShareByError(nil)}, nil)
	if err != nil {
		f.mark(BfStepDecimate, why)
		for _, m := range why {
			f.note(m, "decimation failed: "+err.Error())
		}
		return nil
	}
	if mr.AfterTriangles >= mr.BeforeTriangles {
		f.mark(BfStepDecimate, why)
		for _, m := range why {
			f.note(m, "decimation removes no more triangles")
		}
		return nil
	}
	out, err := budgetFitExport(b)
	if err != nil {
		return fmt.Errorf("%s: %w", BfStepDecimate, err)
	}
	return f.Apply(pass, BfStepDecimate, why, fmt.Sprintf("kept %.1f%% of the triangles, %d -> %d", 100*ratio, mr.BeforeTriangles, mr.AfterTriangles), out)
}

// reason says why the metric of v is still over budget: which steps tried it and what stopped them.
func (f *budgetFitter) reason(v authorglb.GLBBudgetViolation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d over the limit of %d", v.Actual, v.Limit)
	if tried := f.tried[v.Metric]; len(tried) > 0 {
		fmt.Fprintf(&b, " after %s", strings.Join(tried, ", "))
	} else {
		b.WriteString("; no step reduces it")
		switch v.Metric {
		case bfVRAM, BfFile:
			b.WriteString(" further: it holds neither textures nor triangles to give up")
		}
	}
	if notes := f.notes[v.Metric]; len(notes) > 0 {
		fmt.Fprintf(&b, ": %s", strings.Join(notes, "; "))
	}
	return b.String()
}

func bfMetrics(r authorglb.GLBBudgetReport) budgetfitMetrics {
	return budgetfitMetrics{
		FileBytes:     r.FileBytes,
		VRAMBytes:     r.TotalVRAMBytes,
		Triangles:     r.Triangles,
		DrawCalls:     r.DrawCalls,
		Materials:     r.Materials,
		MaxTextureDim: r.MaxTextureDim,
		MaxBones:      r.MaxSkinJoints,
		MaxInfluences: r.MaxInfluences,
		MorphTargets:  r.MorphTargets,
		Animations:    r.Animations,
	}
}

// glbClips returns the animations of the binary glTF data with how many clip events each carries.
func glbClips(data []byte) ([]budgetfitClip, error) {
	ed, err := bfGLBJSON(data)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Animations []struct {
			Name   string `json:"name"`
			Extras struct {
				Events     []json.RawMessage `json:"events"`
				NSGoEvents []json.RawMessage `json:"nsgo_events"`
			} `json:"extras"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(ed, &doc); err != nil {
		return nil, err
	}
	var out []budgetfitClip
	for _, a := range doc.Animations {
		out = append(out, budgetfitClip{Name: a.Name, Events: len(a.Extras.Events) + len(a.Extras.NSGoEvents)})
	}
	return out, nil
}

func printBudgetFit(a *cliassemble2.App, doc budgetfitResult) {
	for _, p := range doc.Profiles {
		verdict := "PASS"
		if !p.Passed {
			verdict = "FAIL"
		}
		switch {
		case p.Copied:
			fmt.Fprintf(a.Stdout, "%s: %s, already within budget, copied to %s\n", p.Profile, verdict, p.File)
		default:
			fmt.Fprintf(a.Stdout, "%s: %s after %d pass(es), %d step(s) -> %s\n", p.Profile, verdict, p.Passes, len(p.Steps), p.File)
		}
		for _, s := range p.Steps {
			fmt.Fprintf(a.Stdout, "  %d %s (%s): %s; tris %d -> %d, draws %d -> %d, vram %d -> %d, file %d -> %d\n",
				s.Pass, s.Step, strings.Join(s.For, ","), s.Detail, s.Before.Triangles, s.After.Triangles, s.Before.DrawCalls, s.After.DrawCalls, s.Before.VRAMBytes, s.After.VRAMBytes, s.Before.FileBytes, s.After.FileBytes)
		}
		for _, f := range p.Failures {
			fmt.Fprintf(a.Stdout, "  still failing %s: %s\n", f.Metric, f.Reason)
		}
	}
}
