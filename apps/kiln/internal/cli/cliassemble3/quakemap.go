package cliassemble3

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/quakemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
)

func printMapReport(a *cliassemble2.App, r *scenepagoda.MapReport) {
	fmt.Fprintf(a.Stdout, "  map %s at %g m per unit: %d entities, %d brush entities, %d brushes, %d faces, %d triangles, %d materials, %d lights, %d point entities, %.3g x %.3g x %.3g m\n", r.Format, r.Scale, r.Entities, r.BrushEntities, r.Brushes, r.Faces, r.Triangles, r.Materials, r.Lights, len(r.Points), r.Size[0], r.Size[1], r.Size[2])
	for _, d := range r.Dropped {
		fmt.Fprintf(a.Stdout, "  left out %s on line %d: %s\n", d.Kind, d.Line, d.Detail)
	}
}

// runExportMap writes a scene as a Valve 220 .map: every visible drawable as convex brushes, entities from the objects that carry classname properties.
func runExportMap(a *cliassemble2.App, o climesh.ExportMapOptions) error {
	for name := range o.Set {
		if !slices.Contains(climesh.ExportMapFlags, name) {
			return clicore.Usagef("-%s does not apply to a .map output", name)
		}
	}
	if o.Scale <= 0 || math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) {
		return clicore.Usagef("-map-scale must be positive metres per unit, got %v", o.Scale)
	}
	sc, ds, err := sceneclothedit1.Load(o.ScenePath, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := clibakemaps.ExportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "export", Diagnostics: ds}, Scene: o.ScenePath, Format: "map", Only: o.Only}
	if diag.HasErrors(ds) || sc.Built == nil {
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, o.Only, nil)
	if err != nil {
		return clicore.Usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
	}
	defer restoreVis()
	opts := scenepagoda.MapExportOptions{Scale: o.Scale, Objects: climesh.MapSceneObjects(sc.Doc)}
	if o.Decompose {
		opts.Decompose = climesh.DecomposeMapMesh
	}
	data, rep, err := scenepagoda.ExportMap(sc.Built, opts)
	doc.Map = &rep
	if err != nil {
		var me *scenepagoda.MapMeshError
		if errors.As(err, &me) && !o.Decompose && (errors.Is(err, quakemap.ErrNotConvex) || errors.Is(err, quakemap.ErrOpenBrush)) {
			err = fmt.Errorf("%w: a brush is one closed convex solid; split the object into convex pieces, or pass -decompose to split it by voxel-guided convex decomposition, which approximates its shape", err)
		}
		doc.Error = err.Error()
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	if err := mediaexr.WriteFile(o.Out, data); err != nil {
		return err
	}
	doc.File, doc.Bytes = o.Out, len(data)
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "%s (%d bytes): %d entities, %d brushes, %d faces\n", o.Out, len(data), rep.Entities, rep.Brushes, rep.Faces)
		if len(rep.Decomposed) > 0 {
			fmt.Fprintf(a.Stdout, "  decomposed %s into %d brushes\n", strings.Join(rep.Decomposed, ", "), rep.Pieces)
		}
		for _, s := range rep.Skipped {
			fmt.Fprintf(a.Stdout, "  skipped %s: %s\n", s.Target, s.Detail)
		}
	}
	return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
}
