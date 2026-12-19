package cliassemble3

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// writeMeshLODChain writes kiln mesh -lods to one .glb at path, each coarser level as a <node>_LOD<n> node its finest level lists as an MSFT_lod alternate, and its import sidecar. sc holds the modified base geometry; flat says encode flattens every node to a root. encode encodes sc for the file *encodePath names, and refuse turns a modifier ApplyMeshModifiers will not run into the command's JSON error. keepSeams stops a level that misses its target from being decimated across the UV seams, and layout is -lod-layout (see layoutLODChain).
func writeMeshLODChain(a *cliassemble2.App, doc *climesh.MeshResult, sc *sceneclothedit1.Scene, ratios []float64, shapeLevels int, maxError float64, freeSeams, keepSeams bool, layout string, protect []scenemesh.ProtectRegion, joinParts bool, base scenemesh.MeshProcessReport, path string, flat bool, encode func() ([]byte, error), encodePath *string, refuse func(error) (bool, error), measure *climesh.LodMeasure, asJSON bool) error {
	coarse, stats, restoreBase, err := climesh.DecimateLODLevels(sc.Built, ratios, shapeLevels, maxError, freeSeams, !keepSeams, protect, joinParts, base.AfterTriangles, base.AfterVertices, measure)
	defer restoreBase()
	if err != nil {
		if done, ferr := refuse(err); done {
			return ferr
		}
		return err
	}
	doc.Diagnostics = append(doc.Diagnostics, measure.Diagnostics()...)
	n := len(sc.Built.Drawables)
	sib, removeSiblings := scenelod.AddLODSiblings(sc.Built, coarse, flat)
	if shapeLevels > 0 {
		if err := sceneface.DropLODMorphs(sc.Built.Drawables[n:], shapeLevels); err != nil {
			removeSiblings()
			return err
		}
	}
	sceneface.DropBlankLODSiblings(sc.Built, n)
	*encodePath = path
	data, err := encode()
	removeSiblings()
	if err != nil {
		return err
	}
	data, thresholds, chains, err := climesh.LayoutLODChain(path, data, sib.Nodes, len(ratios), layout)
	if err != nil {
		return err
	}
	doc.LODNodes = chains.Chains
	doc.Diagnostics = append(doc.Diagnostics, climesh.LodSiblingDiagnostics(path, sib)...)
	if diag.HasErrors(doc.Diagnostics) {
		diag.Sort(doc.Diagnostics)
		return a.Finish(asJSON, doc, &doc.JSONResult)
	}
	if err := mediaexr.WriteFile(path, data); err != nil {
		return err
	}
	if err := finishLODChain(a, path, len(data), stats, thresholds, &doc.File, &doc.Bytes, &doc.ImportSidecar, &doc.LODs, asJSON); err != nil {
		return err
	}
	if doc.Report, err = measure.InternalWrite(len(ratios)); err != nil {
		return err
	}
	if !asJSON {
		doc.Textures.Summary(a.Stdout)
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}

// finishLODChain writes the import sidecar of the LOD chain in the .glb at path with its levels' thresholds, and records the file, its size, the sidecar and the levels with their thresholds.
func finishLODChain(a *cliassemble2.App, path string, size int, stats []clicore.LodLevelResult, thresholds []float32, file *string, bytes *int, sidecar *string, lods *[]clicore.LodLevelResult, asJSON bool) error {
	sp, err := climesh.WriteLODSidecar(path, thresholds)
	if err != nil {
		return err
	}
	for i := range stats {
		stats[i].File = path
		stats[i].MinScreenRatio = &thresholds[i]
		if !asJSON {
			fmt.Fprintf(a.Stdout, "lod%d (%.0f%%): %d triangles, minScreenRatio %g\n", i, stats[i].Ratio*100, stats[i].Triangles, thresholds[i])
		}
	}
	*file, *bytes, *sidecar, *lods = path, size, sp, stats
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%d bytes)\n%s\n", path, size, sp)
	}
	return nil
}
