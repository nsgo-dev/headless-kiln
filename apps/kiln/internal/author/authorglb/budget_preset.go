package authorglb

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// BudgetPreset returns the budget kiln check -budget holds an asset to on the platform profile name: the per-asset limits of scenepreflight.PlatformBudgetFor, its bones counted per skin, with a vertex cap of twice its triangles, UVs on every part, PBR value ranges and, on a model, the profile's game-readiness checks (GameReadyFindings) as extra rules.
func BudgetPreset(name string) (sceneprop.BudgetOptions, error) {
	p, err := scenepreflight.ParsePlatformProfile(name)
	if err != nil {
		return sceneprop.BudgetOptions{}, fmt.Errorf("unknown budget preset %q (want %s)", name, scenepreflight.PlatformProfileNames())
	}
	pb, err := scenepreflight.PlatformBudgetFor(p)
	if err != nil {
		return sceneprop.BudgetOptions{}, err
	}
	return sceneprop.BudgetOptions{
		Profile:        string(p),
		MaxTriangles:   pb.MaxTriangles,
		MaxVertices:    2 * pb.MaxTriangles,
		MaxMaterials:   pb.MaxMaterials,
		MaxDrawCalls:   pb.MaxDrawCalls,
		MaxSkinJoints:  pb.MaxBones,
		MaxInfluences:  pb.MaxInfluences,
		MaxTextureSize: pb.MaxTextureDim,
		MaxFileMB:      float64(pb.MaxFileBytes) / float64(glbbMiB),
		MaxVRAMMB:      float64(pb.MaxVRAMBytes) / float64(glbbMiB),
		RequireUV:      true,
		PBRRanges:      true,
	}, nil
}

// gameReadyChecks are the scenepreflight checks GameReadyFindings reports, with the code of each; the others repeat a budget limit CheckBudget already holds.
var gameReadyChecks = []struct {
	id, code, fix string
}{
	{"duplicate_materials", diag.CodeAssetDuplicateMaterials, "merge identical materials: rerun with -fix -o <fixed.glb>"},
	{"unapplied_transforms", diag.CodeAssetUnappliedTransform, "bake node scale and mirroring into the vertices: rerun with -fix -o <fixed.glb>"},
	{"uv0_bounds", diag.CodeAssetUVBounds, "unwrap the parts again (kiln uv), so every UV triangle has area and stays in 0..1"},
	{"topology_health", diag.CodeAssetTopology, "repair the mesh with kiln meshclean, or reorder its triangles for the vertex cache with kiln optimize"},
	{"skin_weights", diag.CodeAssetSkinWeights, "limit and normalize the weights: rerun with -fix -o <fixed.glb>, or run kiln meshskinfix"},
}

// DegenerateWarnings warns of the triangles without area and vertices that are not finite of the finished model at path, loaded as sc, which break normals, tangents and physics whatever the model is for. It finds nothing when budget has NoDegenerate, which makes them an error.
func DegenerateWarnings(path string, sc *sceneclothedit1.Scene, budget sceneprop.BudgetOptions) []diag.Diagnostic {
	if budget.NoDegenerate {
		return nil
	}
	ds := sceneprop.DegenerateFindings(sc, diag.Warning)
	for i := range ds {
		ds[i].File = path
	}
	return ds
}

// GameReadyFindings runs the game-readiness checks of the platform profile on sc, reporting each failed check as an error and each warning as a warning, and returns the profile's score from 0 to 100, which counts every check, budget limits included: a passed check scores 1, a warning 0.6 and a failed check 0.
func GameReadyFindings(path string, sc *sceneclothedit1.Scene, profile string) ([]diag.Diagnostic, int, error) {
	if sc == nil || sc.Built == nil || profile == "" {
		return nil, 0, nil
	}
	rep, err := scenepreflight.RunPreflight(sc.Built, scenepreflight.PreflightProfile(profile))
	if err != nil {
		return nil, 0, err
	}
	return GameReadyReportFindings(path, rep), rep.Score, nil
}

// GameReadyReportFindings is the findings of rep, as GameReadyFindings reports them.
func GameReadyReportFindings(path string, rep scenepreflight.PreflightReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, c := range rep.Checks {
		if c.Status == scenepreflight.PreflightPass || (c.ID == "uv0_bounds" && c.Value == "no UV0") {
			// A model without UV0 has no bounds to judge; -require-uv, on in every preset, reports the missing UVs.
			continue
		}
		for _, g := range gameReadyChecks {
			if g.id != c.ID {
				continue
			}
			sev := diag.Warning
			if c.Status == scenepreflight.PreflightFail {
				sev = diag.Error
			}
			ds = append(ds, diag.Diagnostic{Severity: sev, Code: g.code, Stage: diag.StageScene, File: path, Message: c.Message, Fix: g.fix})
		}
	}
	return ds
}

// GLBBudgetFindings holds the binary glTF glb of the model at path to the limits of opts only a .glb is measured against (sceneprop.BudgetOptions.GLBLimits), reporting each one exceeded as kiln check reports a budget.
func GLBBudgetFindings(path string, glb []byte, opts sceneprop.BudgetOptions) ([]diag.Diagnostic, error) {
	if !opts.GLBLimits() {
		return nil, nil
	}
	rep, err := MeasureGLBBudget(glb)
	if err != nil {
		return nil, err
	}
	limits := GLBBudgetLimits{MaxInfluences: opts.MaxInfluences}
	if opts.MaxFileMB > 0 {
		limits.MaxFileBytes = int64(math.Round(opts.MaxFileMB * float64(glbbMiB)))
	}
	if opts.MaxVRAMMB > 0 {
		limits.MaxVRAMBytes = int64(math.Round(opts.MaxVRAMMB * float64(glbbMiB)))
	}
	fixes := map[string]string{
		"file_bytes":       "shrink the file: kiln budgetfit, kiln glbopt -max-texture or kiln optimize",
		"total_vram_bytes": "lower texture resolution or share textures across materials, or decimate the geometry (kiln budgetfit fits a profile)",
		"max_influences":   "limit the bone influences of each vertex: kiln meshskinfix, or rerun with -fix -o <fixed.glb>",
	}
	var ds []diag.Diagnostic
	for _, v := range glbbCheckLimits(rep, limits) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBudgetExceeded, Stage: diag.StageScene, File: path, Message: v.Message, Fix: fixes[v.Metric]})
	}
	return ds, nil
}

// ModelGLB is the binary glTF a model's .glb limits are measured on: the file itself when path is a .glb, or else sc exported as one, as kiln convert writes it.
func ModelGLB(path string, sc *sceneclothedit1.Scene) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		return os.ReadFile(path)
	}
	if sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("%s: no model to export", path)
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	return glb, err
}

// BudgetFindings holds sc, the model at path, to opts as kiln check does: CheckBudget's limits and, when opts names a profile, its game-readiness checks (GameReadyFindings), whose score it returns; the score is nil without a profile. Every finding names path. The limits only a model's .glb is measured against are GLBBudgetFindings'.
func BudgetFindings(path string, sc *sceneclothedit1.Scene, opts sceneprop.BudgetOptions) ([]diag.Diagnostic, *int, error) {
	ds := sceneprop.CheckBudget(sc, opts)
	for i := range ds {
		ds[i].File = path
	}
	if opts.Profile == "" {
		return ds, nil, nil
	}
	gds, score, err := GameReadyFindings(path, sc, opts.Profile)
	if err != nil {
		return nil, nil, err
	}
	return append(ds, gds...), &score, nil
}
