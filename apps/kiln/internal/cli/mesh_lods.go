package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"slices"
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

// decimateLODLevels decimates b to each ratio in turn, each from the geometry b holds now, and returns the parts of every level after the first, the triangle and vertex counts of every level, and the function that restores b's geometry as it was. It leaves b holding level 0, which a ratio below 1 decimates too. Face decals keep their parts at every level (scene.CaptureFaceDecalParts), and the seams check below measures the rest. baseTris and baseVerts count b's geometry as it is; measure, when not nil, measures each level while b holds it. A coarser level counts without the drawables that draw nothing there, which the chain leaves out: those blank at rest whose morph targets, if any, the level loses to keeping shapes on the shapeLevels finest levels only (0 keeps them everywhere). With autoFreeSeams, a coarser level that keeps more than lodSlack past its share of baseTris with the UV seams held is decimated again across them, as -free-seams does, since the seams' corners are what stop QEM on a generated model cut into many charts; each part takes the seamless result only when it missed its own share, so a part that reached it keeps its texture coordinates. joinParts decimates the parts a drawable splits as one surface, which does not reach -free-seams, so it turns autoFreeSeams off.
func decimateLODLevels(b *scenemodel.Built, ratios []float64, shapeLevels int, maxError float64, freeSeams, autoFreeSeams bool, protect []scene.ProtectRegion, joinParts bool, baseTris, baseVerts int, measure *lodMeasure) ([]scene.LODParts, []lodLevelResult, func(), error) {
	restore := scene.SnapshotDrawableMeshes(b)
	coarse := make([]scene.LODParts, len(ratios)-1)
	stats := make([]lodLevelResult, len(ratios))
	autoFreeSeams = autoFreeSeams && !freeSeams && !joinParts
	var baseParts scene.LODParts
	if autoFreeSeams {
		baseParts = scene.CaptureLODParts(b)
	}
	decals := scene.CaptureFaceDecalParts(b)
	decalTris, _ := countLODParts(decals)
	decimate := func(i int, free bool) (int, int, error) {
		restore()
		if ratios[i] >= 1 {
			return baseTris, baseVerts, nil
		}
		rep, err := scene.ApplyMeshModifiersProtected(context.Background(), b, scene.MeshProcessOptions{DecimateRatio: float32(ratios[i]), MaxError: float32(maxError), FreeSeams: free, JoinParts: joinParts}, protect)
		if err != nil {
			return 0, 0, fmt.Errorf("lod %d (ratio %g): %w", i, ratios[i], err)
		}
		dt, dv := restoreFaceDecals(b, decals)
		return rep.AfterTriangles + dt, rep.AfterVertices + dv, nil
	}
	// level decimates level i, counting it without the drawables that draw nothing there.
	level := func(i int, free bool) (int, int, error) {
		tris, verts, err := decimate(i, free)
		if err != nil || i == 0 {
			return tris, verts, err
		}
		for d := range scene.CaptureLODParts(b) {
			if t, v, blank := scene.BlankDrawable(d, shapeLevels > 0 && i >= shapeLevels); blank {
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
		if autoFreeSeams && i > 0 && float64(tris-decalTris) > float64(baseTris-decalTris)*ratios[i]*(1+lodSlack) {
			held := scene.CaptureLODParts(b)
			if _, _, err := level(i, true); err != nil {
				return nil, nil, restore, err
			}
			var dt, dv int
			dt, dv, freed = mixFreedParts(b, baseParts, held, ratios[i], shapeLevels > 0 && i >= shapeLevels)
			tris, verts = tris+dt, verts+dv
		}
		if i > 0 {
			coarse[i-1] = scene.CaptureLODParts(b)
		}
		stats[i] = lodLevelResult{Level: i, Ratio: ratios[i], Triangles: tris, KeptTriangles: decalTris, Vertices: verts, FreeSeams: freed}
		if err := measure.level(b, &stats[i]); err != nil {
			return nil, nil, restore, err
		}
	}
	return coarse, stats, restore, nil
}

// mixFreedParts leaves b, which holds a level decimated across the UV seams, with the seamless parts only where held, the same level decimated with the seams kept, missed a part's share ratio of its triangles in base by more than lodSlack, and puts held's parts back elsewhere. Drawables blank at the level, which the chain leaves out, keep held's parts. It returns how many triangles and vertices the level gained against held, and whether any part kept the seamless result.
func mixFreedParts(b *scenemodel.Built, base, held scene.LODParts, ratio float64, withoutShapes bool) (dTris, dVerts int, freed bool) {
	for d, hp := range held {
		fp := d.Parts
		if len(fp) != len(hp) || len(base[d]) != len(hp) {
			d.Parts = slices.Clone(hp)
			continue
		}
		if _, _, blank := scene.BlankDrawable(d, withoutShapes); blank {
			d.Parts = slices.Clone(hp)
			continue
		}
		mixed := slices.Clone(hp)
		for pi := range hp {
			ht, ft := partTriangles(hp[pi]), partTriangles(fp[pi])
			if float64(ht) <= float64(partTriangles(base[d][pi]))*ratio*(1+lodSlack) || ft >= ht {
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

// restoreFaceDecals gives the face decals of b, which a decimation just cut, back their parts in decals, as every level draws them whole (see scene.CaptureFaceDecalParts), and returns how many triangles and vertices that adds back.
func restoreFaceDecals(b *scenemodel.Built, decals scene.LODParts) (tris, verts int) {
	ct, cv := countLODParts(scene.CaptureFaceDecalParts(b))
	scene.RestoreLODParts(decals)
	dt, dv := countLODParts(decals)
	return dt - ct, dv - cv
}

// countLODParts counts the triangles and vertices of parts.
func countLODParts(parts scene.LODParts) (tris, verts int) {
	for _, ps := range parts {
		for _, p := range ps {
			tris += partTriangles(p)
			verts += len(p.Mesh.Positions)
		}
	}
	return tris, verts
}

// partTriangles counts the triangles p draws.
func partTriangles(p scenemodel.Part) int {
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

// writeLODSidecar sets model.lods in the import sidecar beside the .glb at path to thresholds, one entry per level, and names the nodes of chain, which NSGo Game reads instead of MSFT_lod, as the geometry of the coarser levels. NSGo Game applies named levels to the first drawable node of the file only (https://github.com/nsgo-dev/nsgo-game/issues/3918), so chain is that node's or nil, which leaves the file's levels to MSFT_lod importers. It returns the sidecar's path.
func writeLODSidecar(path string, thresholds []float32, chain *scene.GLBLODChain) (string, error) {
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
			if i > 0 && chain != nil {
				f.Model.LODs[i].Node = chain.Levels[i-1]
			}
		}
	})
}

// thresholdsOnly reports whether lods are n entries that set no geometry other than a node of this file, as writeLODSidecar writes them.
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

// lodSiblingDiagnostics reports the drawables left at one level.
func lodSiblingDiagnostics(file string, rep scene.LODSiblings) []diag.Diagnostic {
	var ds []diag.Diagnostic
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

// writeMeshLODChain writes kiln mesh -lods to one .glb at path, each coarser level as a <node>_LOD<n> node its finest level lists as an MSFT_lod alternate, and its import sidecar. sc holds the modified base geometry; flat says encode flattens every node to a root. encode encodes sc for the file *encodePath names, and refuse turns a modifier ApplyMeshModifiers will not run into the command's JSON error. keepSeams stops a level that misses its target from being decimated across the UV seams, and layout is -lod-layout (see layoutLODChain).
func writeMeshLODChain(a *app, doc *meshResult, sc *scene.Scene, ratios []float64, shapeLevels int, maxError float64, freeSeams, keepSeams bool, layout string, protect []scene.ProtectRegion, joinParts bool, base scene.MeshProcessReport, path string, flat bool, encode func() ([]byte, error), encodePath *string, refuse func(error) (bool, error), measure *lodMeasure, asJSON bool) error {
	coarse, stats, restoreBase, err := decimateLODLevels(sc.Built, ratios, shapeLevels, maxError, freeSeams, !keepSeams, protect, joinParts, base.AfterTriangles, base.AfterVertices, measure)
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
	scene.DropBlankLODSiblings(sc.Built, n)
	*encodePath = path
	data, err := encode()
	removeSiblings()
	if err != nil {
		return err
	}
	data, thresholds, chains, layoutDiags, err := layoutLODChain(path, data, sib.Nodes, len(ratios), layout)
	if err != nil {
		return err
	}
	doc.LODNodes = chains.Chains
	doc.Diagnostics = append(doc.Diagnostics, lodSiblingDiagnostics(path, sib)...)
	doc.Diagnostics = append(doc.Diagnostics, layoutDiags...)
	if diag.HasErrors(doc.Diagnostics) {
		diag.Sort(doc.Diagnostics)
		return a.finish(asJSON, doc, &doc.result)
	}
	if err := media.WriteFile(path, data); err != nil {
		return err
	}
	if err := finishLODChain(a, path, len(data), stats, thresholds, chains.FirstChain(), &doc.File, &doc.Bytes, &doc.ImportSidecar, &doc.LODs, asJSON); err != nil {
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

// LOD chain layouts of -lod-layout.
const (
	lodLayoutAuto     = "auto"
	lodLayoutMSFT     = "msft"
	lodLayoutSiblings = "siblings"
)

// lodLayoutUsage is the help of -lod-layout, shared by kiln mesh and kiln bakemaps.
const lodLayoutUsage = "`layout` of a .glb -lods chain: msft lists each node's coarser levels as MSFT_lod alternates the scene does not draw, which NSGo Game, reading the import sidecar instead, switches for the file's first drawable node only; siblings keeps each level as a <node>_LOD<n> node beside its finest one in the scene, which NSGo Game pairs on every node but importers without LOD support draw on top of each other; auto writes msft unless that leaves NSGo Game drawing a node's real coarser levels at its finest level, and siblings then; face decals switch with the body they lie on under msft, and NSGo Game draws their finest level"

// parseLODLayout checks a -lod-layout value.
func parseLODLayout(s string) error {
	switch s {
	case lodLayoutAuto, lodLayoutMSFT, lodLayoutSiblings:
		return nil
	}
	return usagef("-lod-layout must be auto, msft or siblings, got %q", s)
}

// layoutLODChain lays out data, the encoded .glb of a LOD chain of levels to be written to path whose coarser levels AddLODSiblings added beside the nodes bases names, as layout asks, and returns the file, the levels' thresholds, the MSFT_lod chains it wrote and its diagnostics. auto picks msft when NSGo Game, which switches the levels of the file's first drawable node only under it (https://github.com/nsgo-dev/nsgo-game/issues/3918), loses nothing it should switch: every other node's coarser levels draw nothing, or they are face decals that WriteGLBMSFTLOD made children of that node's levels, whose finest level NSGo Game draws over every level of the body, a few thousand triangles that keep its expressions at any distance. Otherwise it keeps the siblings, which NSGo Game pairs on every node, and says so.
func layoutLODChain(path string, data []byte, bases []string, levels int, layout string) ([]byte, []float32, scene.GLBLODReport, []diag.Diagnostic, error) {
	none := scene.GLBLODReport{First: -1}
	thresholds, err := lodThresholds(path, levels)
	if err != nil {
		return nil, nil, none, nil, err
	}
	if layout == lodLayoutSiblings {
		return data, thresholds, none, nil, nil
	}
	msft, rep, err := scene.WriteGLBMSFTLOD(data, bases, levels, thresholds)
	if err != nil {
		return nil, nil, none, nil, err
	}
	lost := lodFirstNodeOnly(rep)
	if layout == lodLayoutAuto && slices.ContainsFunc(lost, func(c scene.GLBLODChain) bool { return c.Dropped != 1 }) {
		var ds []diag.Diagnostic
		for _, c := range lost {
			if c.Dropped == 1 {
				continue
			}
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Info,
				Code:     diag.CodeLODSceneSiblings,
				Stage:    diag.StageMesh,
				File:     path,
				Object:   c.Node,
				Message:  fmt.Sprintf("%s's coarser levels stay in the scene as %s_LOD<n> nodes, which NSGo Game switches on every node but importers without LOD support draw on top of each other: as MSFT_lod alternates, NSGo Game would draw %s at its finest level at every distance, since its import sidecar can name the levels of the file's first drawable node only", c.Node, c.Node, c.Node),
				Fix:      "join the parts into one node before -lods, or pass -lod-layout msft for engines that read MSFT_lod",
			})
		}
		return data, thresholds, none, ds, nil
	}
	var ds []diag.Diagnostic
	for _, c := range lost {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeLODFirstNodeOnly,
			Stage:    diag.StageMesh,
			File:     path,
			Object:   c.Node,
			Message:  fmt.Sprintf("NSGo Game draws %s at its finest level at every distance: its import sidecar can name the levels of the file's first drawable node only, and it does not read MSFT_lod, which other engines switch %s's levels by", c.Node, c.Node),
			Fix:      "join the parts into one node before -lods, or pass -lod-layout siblings to write the levels as scene nodes NSGo Game pairs on every node, which importers without LOD support draw on top of each other",
		})
	}
	return msft, thresholds, rep, ds, nil
}

// lodFirstNodeOnly returns the chains of rep whose coarser levels NSGo Game does not switch: all but the first drawable node's, and that one's too when it draws nothing at some level, which the import sidecar cannot name. Face decals under the first node's levels are left out: their finest level over every level of the body is the fallback WriteGLBMSFTLOD chose for them.
func lodFirstNodeOnly(rep scene.GLBLODReport) []scene.GLBLODChain {
	var out []scene.GLBLODChain
	for i, c := range rep.Chains {
		if i == rep.First && c.Dropped == 0 || c.Under != "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// finishLODChain writes the import sidecar of the LOD chain in the .glb at path, its levels' thresholds and, for NSGo Game, the nodes of first, and records the file, its size, the sidecar and the levels with their thresholds.
func finishLODChain(a *app, path string, size int, stats []lodLevelResult, thresholds []float32, first *scene.GLBLODChain, file *string, bytes *int, sidecar *string, lods *[]lodLevelResult, asJSON bool) error {
	sp, err := writeLODSidecar(path, thresholds, first)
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
