package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/importsettings"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/importsidecar"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// parseLODRatios reads -lods: triangle ratios in (0, 1], finest first and strictly decreasing, since each names a coarser level than the one before.
func parseLODRatios(s string) ([]float64, error) {
	var out []float64
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, usagef("-lods ratio %q must be in (0, 1]", tok)
		}
		if n := len(out); n > 0 && v >= out[n-1] {
			return nil, usagef("-lods ratios must decrease from the finest level to the coarsest, got %g after %g", v, out[n-1])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, usagef("-lods must list at least one ratio in (0, 1]")
	}
	return out, nil
}

// decimateLODLevels decimates b to each ratio in turn, each from the geometry b holds now, and returns the parts of every level after the first, the triangle and vertex counts of every level, and the function that restores b's geometry as it was. It leaves b holding level 0, which a ratio below 1 decimates too. baseTris and baseVerts count b's geometry as it is; measure, when not nil, measures each level while b holds it.
func decimateLODLevels(b *scenemodel.Built, ratios []float64, maxError float64, freeSeams bool, protect []scene.ProtectRegion, joinParts bool, baseTris, baseVerts int, measure *lodMeasure) ([]scene.LODParts, []lodLevelResult, func(), error) {
	restore := scene.SnapshotDrawableMeshes(b)
	coarse := make([]scene.LODParts, len(ratios)-1)
	stats := make([]lodLevelResult, len(ratios))
	// Coarsest first, so b ends on level 0.
	for i := len(ratios) - 1; i >= 0; i-- {
		restore()
		tris, verts := baseTris, baseVerts
		if ratios[i] < 1 {
			rep, err := scene.ApplyMeshModifiersProtected(context.Background(), b, scene.MeshProcessOptions{DecimateRatio: float32(ratios[i]), MaxError: float32(maxError), FreeSeams: freeSeams, JoinParts: joinParts}, protect)
			if err != nil {
				return nil, nil, restore, fmt.Errorf("lod %d (ratio %g): %w", i, ratios[i], err)
			}
			tris, verts = rep.AfterTriangles, rep.AfterVertices
		}
		if i > 0 {
			coarse[i-1] = scene.CaptureLODParts(b)
		}
		stats[i] = lodLevelResult{Level: i, Ratio: ratios[i], Triangles: tris, Vertices: verts}
		if err := measure.level(b, &stats[i]); err != nil {
			return nil, nil, restore, err
		}
	}
	return coarse, stats, restore, nil
}

// lodScreenRatios returns the minScreenRatio of each of n levels that the import sidecar of a LOD chain sets: NSGo Game's defaults for a chain found by node name, the coarsest 0 so it draws however small the model gets.
func lodScreenRatios(n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = scenemodel.DefaultLODScreenRatio(i, n)
	}
	return out
}

// writeLODSidecar sets model.lods in the import sidecar beside the .glb at path to one threshold-only entry per level, which the engine applies to the _LOD<n> nodes of the file. Thresholds an earlier run or a person set for the same number of levels are kept. It returns the sidecar's path and the thresholds it holds.
func writeLODSidecar(path string, levels int) (string, []float32, error) {
	var ratios []float32
	p, err := importsidecar.Update(path, func(f *importsettings.File) {
		if f.Model == nil {
			f.Model = &importsettings.Model{}
		}
		if !thresholdsOnly(f.Model.LODs, levels) {
			f.Model.LODs = make([]importsettings.ModelLOD, levels)
			for i, r := range lodScreenRatios(levels) {
				f.Model.LODs[i].MinScreenRatio = r
			}
		}
		for _, lv := range f.Model.LODs {
			ratios = append(ratios, lv.MinScreenRatio)
		}
	})
	return p, ratios, err
}

// thresholdsOnly reports whether lods are n entries that set only thresholds, which pair with a file's _LOD<n> nodes rather than name geometry of their own.
func thresholdsOnly(lods []importsettings.ModelLOD, n int) bool {
	if len(lods) != n {
		return false
	}
	for _, lv := range lods {
		if lv.Model != "" || lv.Node != "" || lv.Mesh != "" || lv.Ratio != nil {
			return false
		}
	}
	return true
}

// lodSiblingDiagnostics reports the skinned objects whose coarser levels the engine does not draw and the drawables left at one level.
func lodSiblingDiagnostics(file string, rep scene.LODSiblings) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, obj := range rep.Skinned {
		// NSGo Game draws a skinned part at LOD 0 only: nsgo-dev/nsgo-game#3866.
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeLODSkinnedIgnored,
			Stage:    diag.StageMesh,
			File:     file,
			Object:   obj,
			Message:  fmt.Sprintf("%s is skinned, and NSGo Game draws a skinned part at its finest level only, so its coarser levels in the file are never drawn", obj),
			Fix:      "use the coarser levels for distant characters with a separate decimated file, or leave -lods out for skinned models",
		})
	}
	for _, sk := range rep.Skipped {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeLODSkipped,
			Stage:    diag.StageMesh,
			File:     file,
			Object:   sk.Object,
			Message:  fmt.Sprintf("node %q keeps one level: %s", sk.Node, sk.Reason),
			Fix:      sk.Fix,
		})
	}
	return ds
}

// writeLODManifest writes lods.json beside the separate files of a LOD chain in a format NSGo Game does not load as levels, naming each file relative to the manifest.
func writeLODManifest(dir, input, format string, lods []lodLevelResult) (string, error) {
	rel := make([]lodLevelResult, len(lods))
	for i, l := range lods {
		rel[i] = l
		rel[i].File = filepath.ToSlash(filepath.Base(l.File))
		rel[i].Sidecars = nil
		for _, s := range l.Sidecars {
			rel[i].Sidecars = append(rel[i].Sidecars, filepath.ToSlash(filepath.Base(s)))
		}
	}
	data, err := json.MarshalIndent(map[string]any{
		"version": jsonVersion,
		"input":   input,
		"format":  format,
		"lods":    rel,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "lods.json")
	return p, media.WriteFile(p, append(data, '\n'))
}

// writeMeshLODChain writes kiln mesh -lods to one .glb at path, each coarser level as <node>_LOD<n> sibling nodes, and its import sidecar. sc holds the modified base geometry; flat says encode flattens every node to a root. encode encodes sc for the file *encodePath names, and refuse turns a modifier ApplyMeshModifiers will not run into the command's JSON error.
func writeMeshLODChain(a *app, doc *meshResult, sc *scene.Scene, ratios []float64, shapeLevels int, maxError float64, freeSeams bool, protect []scene.ProtectRegion, joinParts bool, base scene.MeshProcessReport, path string, flat bool, encode func() ([]byte, error), encodePath *string, refuse func(error) (bool, error), measure *lodMeasure, asJSON bool) error {
	coarse, stats, restoreBase, err := decimateLODLevels(sc.Built, ratios, maxError, freeSeams, protect, joinParts, base.AfterTriangles, base.AfterVertices, measure)
	defer restoreBase()
	if err != nil {
		if done, ferr := refuse(err); done {
			return ferr
		}
		return err
	}
	doc.Diagnostics = append(doc.Diagnostics, measure.diagnostics()...)
	n := len(sc.Built.Drawables)
	sib, removeSiblings := scene.AddLODSiblings(sc.Built, coarse, flat)
	if shapeLevels > 0 {
		if err := scene.DropLODMorphs(sc.Built.Drawables[n:], shapeLevels); err != nil {
			removeSiblings()
			return err
		}
	}
	*encodePath = path
	data, err := encode()
	removeSiblings()
	if err != nil {
		return err
	}
	doc.Diagnostics = append(doc.Diagnostics, lodSiblingDiagnostics(path, sib)...)
	if diag.HasErrors(doc.Diagnostics) {
		diag.Sort(doc.Diagnostics)
		return a.finish(asJSON, doc, &doc.result)
	}
	if err := media.WriteFile(path, data); err != nil {
		return err
	}
	if err := finishLODChain(a, path, len(data), stats, &doc.File, &doc.Bytes, &doc.ImportSidecar, &doc.LODs, asJSON); err != nil {
		return err
	}
	if doc.Report, err = measure.write(len(ratios)); err != nil {
		return err
	}
	if !asJSON {
		doc.Textures.summary(a.stdout)
	}
	return a.finish(asJSON, doc, &doc.result)
}

// finishLODChain writes the import sidecar of the LOD chain in the .glb at path and records the file, its size, the sidecar and the levels with their thresholds.
func finishLODChain(a *app, path string, size int, stats []lodLevelResult, file *string, bytes *int, sidecar *string, lods *[]lodLevelResult, asJSON bool) error {
	sp, thresholds, err := writeLODSidecar(path, len(stats))
	if err != nil {
		return err
	}
	for i := range stats {
		stats[i].File = path
		stats[i].MinScreenRatio = &thresholds[i]
		if !asJSON {
			fmt.Fprintf(a.stdout, "lod%d (%.0f%%): %d triangles, minScreenRatio %g\n", i, stats[i].Ratio*100, stats[i].Triangles, thresholds[i])
		}
	}
	*file, *bytes, *sidecar, *lods = path, size, sp, stats
	if !asJSON {
		fmt.Fprintf(a.stdout, "%s (%d bytes)\n%s\n", path, size, sp)
	}
	return nil
}
