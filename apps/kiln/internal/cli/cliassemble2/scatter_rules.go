package cliassemble2

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// runScatterRules places a rules file's layers on the surface and exports every layer's assets into one .glb.
func (a *App) RunScatterRules(surfPath, rulesPath, out string, seed int64, includeSurface, pointsOnly, asJSON bool) error {
	if !pointsOnly {
		if out == "" {
			return clicore.Usagef("scatter needs -o <out.glb> (or -points-only)")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
	}
	data, err := os.ReadFile(rulesPath)
	if err != nil {
		return err
	}
	rules, err := scenewaterbody.ParseScatterRules(data)
	if err != nil {
		return clicore.Usagef("-rules %s: %v", rulesPath, err)
	}
	dir := filepath.Dir(rulesPath)
	resolve := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	if !pointsOnly {
		for _, l := range rules.Layers {
			if len(l.Assets) == 0 {
				return clicore.Usagef("-rules %s: layer %q needs assets (or -points-only)", rulesPath, l.Name)
			}
		}
	}

	surfScene, ds, surfStem, err := clibakemaps.LoadBakeInput(surfPath)
	if err != nil {
		return err
	}
	doc := clispatial.ScatterResult{
		JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "scatter", Diagnostics: ds},
		Surface:        surfPath,
		Rules:          rulesPath,
		IncludeSurface: includeSurface,
		PointsOnly:     pointsOnly,
		Points:         []scenescatter.ScatterPoint{},
	}
	if diag.HasErrors(ds) {
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
	}

	loader := scenewaterbody.ScatterRuleLoader{
		Mesh: func(p string) (*sceneclothedit1.Scene, error) {
			sc, mds, _, err := clibakemaps.LoadBakeInput(resolve(p))
			doc.Diagnostics = append(doc.Diagnostics, mds...)
			if err == nil && diag.HasErrors(mds) {
				err = fmt.Errorf("%s has errors", p)
			}
			return sc, err
		},
		Image: func(p string) (image.Image, error) { return climesh.DecodeImageFile(resolve(p)) },
		File:  func(p string) ([]byte, error) { return os.ReadFile(resolve(p)) },
	}
	layers, err := scenewaterbody.ScatterByRules(surfScene, rules, seed, loader)
	if err != nil {
		return err
	}

	// Each asset file is loaded once, however many layers list it, so the export shares its mesh.
	assetIndex := map[string]int{}
	for li := range layers {
		for k := range layers[li].Points {
			pt := &layers[li].Points[k]
			if len(layers[li].Assets) > 0 {
				p := resolve(layers[li].Assets[pt.InstanceIndex])
				idx, ok := assetIndex[p]
				if !ok {
					idx = len(doc.Instances)
					assetIndex[p] = idx
					doc.Instances = append(doc.Instances, p)
				}
				pt.InstanceIndex = idx
			}
			doc.Points = append(doc.Points, *pt)
		}
		st := layers[li].Stats
		if li == 0 {
			doc.Stats.SurfaceTriangles, doc.Stats.SurfaceArea = st.SurfaceTriangles, st.SurfaceArea
		}
		doc.Stats.TargetCount += st.TargetCount
		doc.Stats.Attempts += st.Attempts
		doc.Stats.PlacedCount += st.PlacedCount
	}
	doc.Layers = layers
	stats := doc.Stats
	if pointsOnly {
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			for _, l := range layers {
				fmt.Fprintf(w, "%s: placed %d/%d\n", l.Name, l.Stats.PlacedCount, l.Stats.TargetCount)
			}
			fmt.Fprintf(w, "placed %d/%d points in %d layers on %s\n", stats.PlacedCount, stats.TargetCount, len(layers), surfPath)
		})
	}

	instScenes := make([]*sceneclothedit1.Scene, 0, len(doc.Instances))
	for _, ip := range doc.Instances {
		isc, ids, _, ierr := clibakemaps.LoadBakeInput(ip)
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if ierr != nil {
			return ierr
		}
		if diag.HasErrors(ids) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}
		instScenes = append(instScenes, isc)
	}
	built, err := sceneclothedit1.BuildScatteredScene(surfStem, surfScene, instScenes, doc.Points, includeSurface)
	if err != nil {
		return err
	}
	glbBytes, report, err := sceneexportglb.ExportGLB(built.Built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, glbBytes); err != nil {
		return err
	}
	doc.File = out
	doc.Bytes = len(glbBytes)
	doc.Meshes = report.Meshes
	doc.Materials = report.Materials
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		for _, l := range layers {
			fmt.Fprintf(w, "%s: placed %d/%d\n", l.Name, l.Stats.PlacedCount, l.Stats.TargetCount)
		}
		fmt.Fprintf(w, "placed %d/%d instances in %d layers -> %s (%d bytes, %d shared meshes)\n",
			stats.PlacedCount, stats.TargetCount, len(layers), out, len(glbBytes), report.Meshes)
	})
}
