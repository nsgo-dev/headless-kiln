package climesh

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// parseLODRatios reads -lods: triangle ratios in (0, 1], finest first and strictly decreasing, since each names a coarser level than the one before.
func ParseLODRatios(s string) ([]float64, error) {
	var out []float64
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, clicore.Usagef("-lods ratio %q must be in (0, 1]", tok)
		}
		if n := len(out); n > 0 && v >= out[n-1] {
			return nil, clicore.Usagef("-lods ratios must decrease from the finest level to the coarsest, got %g after %g", v, out[n-1])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, clicore.Usagef("-lods must list at least one ratio in (0, 1]")
	}
	return out, nil
}

// decimateLODLevels decimates b to each ratio in turn, each from the geometry b holds now, and returns the parts of every level after the first, the triangle and vertex counts of every level, and the function that restores b's geometry as it was. It leaves b holding level 0, which a ratio below 1 decimates too. The parts of a level share its triangles by the error each suffers. Face decals keep their parts at every level (scene.CaptureFaceDecalParts), and the seams check below measures the rest. baseTris and baseVerts count b's geometry as it is; measure, when not nil, measures each level while b holds it. A coarser level counts without the drawables that draw nothing there, which the chain leaves out: those blank at rest whose morph targets, if any, the level loses to keeping shapes on the shapeLevels finest levels only (0 keeps them everywhere). With autoFreeSeams, a coarser level that keeps more than lodSlack past its share of baseTris with the UV seams held is decimated again across them, as -free-seams does, since the seams' corners are what stop QEM on a generated model cut into many charts; each part takes the seamless result only when it missed its own share, so a part that reached it keeps its texture coordinates. keepHidden keeps the shells nothing outside the model sees. joinParts decimates the parts a drawable splits as one surface, which does not reach -free-seams, so it turns autoFreeSeams off.
func DecimateLODLevels(b *scenemodel.Built, ratios []float64, shapeLevels int, maxError float64, freeSeams, autoFreeSeams bool, protect []scenemesh.ProtectRegion, joinParts, keepHidden bool, baseTris, baseVerts int, measure *LodMeasure) ([]scenelod.LODParts, []clicore.LodLevelResult, func(), error) {
	fur := furcoat.LevelsOf(b)
	restoreMeshes := scenemesh.SnapshotDrawableMeshes(b)
	restore := func() {
		fur.Reset()
		restoreMeshes()
	}
	coarse := make([]scenelod.LODParts, len(ratios)-1)
	stats := make([]clicore.LodLevelResult, len(ratios))
	autoFreeSeams = autoFreeSeams && !freeSeams && !joinParts
	var baseParts scenelod.LODParts
	if autoFreeSeams {
		baseParts = scenelod.CaptureLODParts(b)
	}
	decals := sceneface.CaptureFaceDecalParts(b)
	decalTris, _ := CountLODParts(decals)
	// The levels share what the decimation measures, once with the UV seams held and once across them.
	shares := map[bool]*scenemesh.TriangleShare{false: ShareBesides(decals), true: ShareBesides(decals)}
	shells := make([]*scenelod.ShellReport, len(ratios))
	decimate := func(i int, free bool) (int, int, error) {
		restore()
		if ratios[i] >= 1 {
			return baseTris, baseVerts, nil
		}
		fur.Off()
		rep, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, scenemesh.MeshProcessOptions{DecimateRatio: float32(ratios[i]), MaxError: float32(maxError), FreeSeams: free, JoinParts: joinParts, KeepHidden: keepHidden, Share: shares[free]}, protect)
		if err != nil {
			return 0, 0, fmt.Errorf("lod %d (ratio %g): %w", i, ratios[i], err)
		}
		if rep.Decimation != nil && shells[i] == nil {
			shells[i] = rep.Decimation.Shells
		}
		dt, dv := RestoreFaceDecals(b, decals)
		ft, fv, err := fur.On(ratios[i])
		if err != nil {
			return 0, 0, fmt.Errorf("lod %d (ratio %g): %w", i, ratios[i], err)
		}
		return rep.AfterTriangles + dt + ft, rep.AfterVertices + dv + fv, nil
	}
	// level decimates level i, counting it without the drawables that draw nothing there.
	level := func(i int, free bool) (int, int, error) {
		tris, verts, err := decimate(i, free)
		if err != nil || i == 0 {
			return tris, verts, err
		}
		for d := range scenelod.CaptureLODParts(b) {
			if t, v, blank := sceneface.BlankDrawable(d, shapeLevels > 0 && i >= shapeLevels); blank {
				tris, verts = tris-t, verts-v
			}
		}
		return tris, verts, nil
	}
	// Coarsest first, so b ends on level 0.
	for i := len(ratios) - 1; i >= 0; i-- {
		tris, verts, err := level(i, freeSeams)
		if err != nil {
			return nil, nil, restore, err
		}
		freed := freeSeams && ratios[i] < 1
		// The face decals keep every triangle at every level, so the share a level missed is the rest's.
		if autoFreeSeams && i > 0 && float64(tris-decalTris) > float64(baseTris-decalTris)*ratios[i]*(1+clicore.LodSlack) {
			held := scenelod.CaptureLODParts(b)
			if _, _, err := level(i, true); err != nil {
				return nil, nil, restore, err
			}
			var dt, dv int
			dt, dv, freed = mixFreedParts(b, baseParts, held, ratios[i], shapeLevels > 0 && i >= shapeLevels)
			tris, verts = tris+dt, verts+dv
		}
		if i > 0 {
			coarse[i-1] = scenelod.CaptureLODParts(b)
		}
		stats[i] = clicore.LodLevelResult{Level: i, Ratio: ratios[i], Triangles: tris, KeptTriangles: decalTris, Vertices: verts, FreeSeams: freed, Shells: shells[i]}
		if err := measure.Level(b, &stats[i]); err != nil {
			return nil, nil, restore, err
		}
	}
	return coarse, stats, restore, nil
}

// mixFreedParts leaves b, which holds a level decimated across the UV seams, with the seamless parts only where held, the same level decimated with the seams kept, missed a part's share ratio of its triangles in base by more than lodSlack, and puts held's parts back elsewhere. Drawables blank at the level, which the chain leaves out, keep held's parts. It returns how many triangles and vertices the level gained against held, and whether any part kept the seamless result.
func mixFreedParts(b *scenemodel.Built, base, held scenelod.LODParts, ratio float64, withoutShapes bool) (dTris, dVerts int, freed bool) {
	for d, hp := range held {
		fp := d.Parts
		if len(fp) != len(hp) || len(base[d]) != len(hp) {
			d.Parts = slices.Clone(hp)
			continue
		}
		if _, _, blank := sceneface.BlankDrawable(d, withoutShapes); blank {
			d.Parts = slices.Clone(hp)
			continue
		}
		mixed := slices.Clone(hp)
		for pi := range hp {
			ht, ft := PartTriangles(hp[pi]), PartTriangles(fp[pi])
			if float64(ht) <= float64(PartTriangles(base[d][pi]))*ratio*(1+clicore.LodSlack) || ft >= ht {
				continue
			}
			mixed[pi] = fp[pi]
			dTris += ft - ht
			dVerts += len(fp[pi].Mesh.Positions) - len(hp[pi].Mesh.Positions)
			freed = true
		}
		d.Parts = mixed
	}
	return dTris, dVerts, freed
}

// ShareBesides shares the triangles of a decimation among the parts of a model by the error each suffers, leaving the drawables of decals, which keep theirs, out of it.
func ShareBesides(decals scenelod.LODParts) *scenemesh.TriangleShare {
	whole := make(map[*scenemodel.Drawable]bool, len(decals))
	for d := range decals {
		whole[d] = true
	}
	return scenemeshops.ShareByError(whole)
}

// restoreFaceDecals gives the face decals of b, which a decimation just cut, back their parts in decals, as every level draws them whole (see scene.CaptureFaceDecalParts), and returns how many triangles and vertices that adds back.
func RestoreFaceDecals(b *scenemodel.Built, decals scenelod.LODParts) (tris, verts int) {
	ct, cv := CountLODParts(sceneface.CaptureFaceDecalParts(b))
	scenelod.RestoreLODParts(decals)
	dt, dv := CountLODParts(decals)
	return dt - ct, dv - cv
}

// countLODParts counts the triangles and vertices of parts.
func CountLODParts(parts scenelod.LODParts) (tris, verts int) {
	for _, ps := range parts {
		for _, p := range ps {
			tris += PartTriangles(p)
			verts += len(p.Mesh.Positions)
		}
	}
	return tris, verts
}

// partTriangles counts the triangles p draws.
func PartTriangles(p scenemodel.Part) int {
	if len(p.Mesh.Indices) > 0 {
		return len(p.Mesh.Indices) / 3
	}
	return len(p.Mesh.Positions) / 3
}

// lodScreenRatios returns the minScreenRatio of each of n levels that the import sidecar of a LOD chain sets: NSGo Game's defaults for a chain found by node name, the coarsest 0 so it draws however small the model gets.
func lodScreenRatios(n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = scenemodel.DefaultLODScreenRatio(i, n)
	}
	return out
}

// lodThresholds returns the minScreenRatio of each of the levels of the chain the .glb at path holds: what its import sidecar already sets for that many levels with no geometry of their own, which a person may have tuned, or NSGo Game's defaults.
func lodThresholds(path string, levels int) ([]float32, error) {
	f, err := importsidecar.Read(path)
	if err != nil {
		return nil, err
	}
	if f != nil && f.Model != nil && thresholdsOnly(f.Model.LODs, levels) {
		out := make([]float32, levels)
		for i, lv := range f.Model.LODs {
			out[i] = lv.MinScreenRatio
		}
		return out, nil
	}
	return lodScreenRatios(levels), nil
}

// writeLODSidecar sets model.lods in the import sidecar beside the .glb at path to thresholds, one entry per level, which NSGo Game applies to every LOD chain of the file, and returns the sidecar's path.
func WriteLODSidecar(path string, thresholds []float32) (string, error) {
	return importsidecar.Update(path, func(f *importsettings.File) {
		if f.Model == nil {
			f.Model = &importsettings.Model{}
		}
		// Entries a person tuned for as many levels keep what else they set, such as maxDistance.
		if !thresholdsOnly(f.Model.LODs, len(thresholds)) {
			f.Model.LODs = make([]importsettings.ModelLOD, len(thresholds))
		}
		for i, r := range thresholds {
			f.Model.LODs[i].MinScreenRatio = r
			f.Model.LODs[i].Node = ""
		}
	})
}

// thresholdsOnly reports whether lods are n entries that set no geometry other than a node of this file, as writeLODSidecar writes them and once named the first node's levels.
func thresholdsOnly(lods []importsettings.ModelLOD, n int) bool {
	if len(lods) != n {
		return false
	}
	for _, lv := range lods {
		if lv.Model != "" || lv.Mesh != "" || lv.Ratio != nil {
			return false
		}
	}
	return true
}

// LODShapesLeftOff reports whether sk is a coarser level written without morph targets because kiln mesh -lod-shapes keeps them on the keep finest levels alone.
func LODShapesLeftOff(sk scenemodel.ExportSkipped, keep int) bool {
	var level int
	if keep <= 0 || sk.Kind != "lod_morph_targets" || !strings.Contains(sk.Detail, "has no morph targets") {
		return false
	}
	_, err := fmt.Sscanf(sk.Detail, "LOD %d:", &level)
	return err == nil && level >= keep
}

// LODLevelDiagnostics reports the drawables left at one level and those whose own levels the written ones replace.
func LODLevelDiagnostics(file string, rep scenelod.LODAttachment) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, object := range rep.Replaced {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Object:   object,
			Message:  "the coarser LOD levels it came with are left out; the output holds the generated ones alone",
			Fix:      "process a model that holds its finest level alone",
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
func WriteLODManifest(dir, input, format string, lods []clicore.LodLevelResult) (string, error) {
	rel := make([]clicore.LodLevelResult, len(lods))
	for i, l := range lods {
		rel[i] = l
		rel[i].File = filepath.ToSlash(filepath.Base(l.File))
		rel[i].Sidecars = nil
		for _, s := range l.Sidecars {
			rel[i].Sidecars = append(rel[i].Sidecars, filepath.ToSlash(filepath.Base(s)))
		}
	}
	data, err := json.MarshalIndent(map[string]any{
		"version": clicore.JsonVersion,
		"input":   input,
		"format":  format,
		"lods":    rel,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "lods.json")
	return p, mediaexr.WriteFile(p, append(data, '\n'))
}

// LOD chain layouts of -lod-layout.
const (
	LodLayoutAuto     = "auto"
	lodLayoutMSFT     = "msft"
	lodLayoutSiblings = "siblings"
)

// lodLayoutUsage is the help of -lod-layout, shared by kiln mesh and kiln bakemaps.
const LodLayoutUsage = "`layout` of a .glb -lods chain: msft lists each node's coarser levels as MSFT_lod alternates the scene does not draw, which NSGo Game switches on every node; siblings keeps each level as a <node>_LOD<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft; face decals switch with the body they lie on under msft"

// parseLODLayout checks a -lod-layout value.
func ParseLODLayout(s string) error {
	switch s {
	case LodLayoutAuto, lodLayoutMSFT, lodLayoutSiblings:
		return nil
	}
	return clicore.Usagef("-lod-layout must be auto, msft or siblings, got %q", s)
}

// layoutLODChain lays out data, the encoded .glb of a LOD chain of levels to be written to path whose coarser levels stand beside the nodes bases names, as layout asks, and returns the file, the levels' thresholds and the MSFT_lod chains it wrote. auto and msft write MSFT_lod, which NSGo Game reads on every node.
func LayoutLODChain(path string, data []byte, bases []string, levels int, layout string) ([]byte, []float32, scenelod.GLBLODReport, error) {
	thresholds, err := lodThresholds(path, levels)
	if err != nil {
		return nil, nil, scenelod.GLBLODReport{}, err
	}
	if layout == lodLayoutSiblings {
		return data, thresholds, scenelod.GLBLODReport{}, nil
	}
	msft, rep, err := sceneface.WriteGLBMSFTLOD(data, bases, levels, thresholds)
	if err != nil {
		return nil, nil, scenelod.GLBLODReport{}, err
	}
	return msft, thresholds, rep, nil
}
