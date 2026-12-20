package cliassemble3

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scatterplacement"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

const placementSuffix = ".placement.yaml"

// scatterPlacementRun is what kiln scatter -engine nsgo writes: rules (from -rules or the per-layer flags) whose asset paths are relative to dir.
type scatterPlacementRun struct {
	surface      string
	rules        *scenewaterbody.ScatterRules
	rulesPath    string
	dir          string
	out          string
	seed         int64
	heightmapRes int
	apply        bool
	asJSON       bool
}

// runScatterPlacement writes the rules as an NSGo Game placement beside its prototypes and baked terrain, and with apply a scene of the terrain with the placement applied.
func runScatterPlacement(a *cliassemble2.App, run scatterPlacementRun) error {
	if run.out == "" || !strings.HasSuffix(strings.ToLower(run.out), placementSuffix) {
		return clicore.Usagef("-engine nsgo needs -o <name>%s, got %q", placementSuffix, run.out)
	}
	if run.heightmapRes < 2 || run.heightmapRes > 4097 {
		return clicore.Usagef("-heightmap-res must be in [2, 4097], got %d", run.heightmapRes)
	}
	for _, l := range run.rules.Layers {
		if len(l.Assets) == 0 {
			return clicore.Usagef("-engine nsgo: layer %q needs assets (-instance) to spawn", l.Name)
		}
	}
	resolve := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(run.dir, p)
	}
	outDir := filepath.Dir(run.out)
	base := filepath.Base(run.out)
	stem := base[:len(base)-len(placementSuffix)]
	if stem == "" {
		return clicore.Usagef("-o %q has no name before %s", run.out, placementSuffix)
	}

	surfScene, ds, _, err := clibakemaps.LoadBakeInput(run.surface)
	if err != nil {
		return err
	}
	doc := clispatial.ScatterResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "scatter", Diagnostics: ds},
		Surface:    run.surface,
		Rules:      run.rulesPath,
		Points:     []scenescatter.ScatterPoint{},
	}
	if diag.HasErrors(ds) {
		return a.FinishReport(run.asJSON, &doc, &doc.JSONResult, nil)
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

	// Every asset becomes one prototype .glb beside the placement, named after it, which the placement spawns by file name.
	protos := map[string]string{}
	protoData := map[string][]byte{}
	var protoNames []string
	used := map[string]bool{}
	for _, l := range run.rules.Layers {
		for _, asset := range l.Assets {
			if _, ok := protos[asset]; ok {
				continue
			}
			sc, ids, _, err := clibakemaps.LoadBakeInput(resolve(asset))
			doc.Diagnostics = append(doc.Diagnostics, ids...)
			if err != nil {
				return err
			}
			if diag.HasErrors(ids) {
				return a.FinishReport(run.asJSON, &doc, &doc.JSONResult, nil)
			}
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				return fmt.Errorf("%s: %w", asset, err)
			}
			name := protoName(stem, asset, used)
			protos[asset] = name
			protoData[name] = glb
			protoNames = append(protoNames, name)
			doc.Instances = append(doc.Instances, resolve(asset))
		}
	}

	res, err := scatterplacement.Build(surfScene, run.rules, loader, scatterplacement.Options{Seed: run.seed, Name: stem, HeightmapRes: run.heightmapRes, Protos: protos})
	if err != nil {
		return err
	}
	rep := &res.Report
	rep.File = run.out
	rep.Prototypes = protoNames
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	write := func(name string, data []byte) error {
		p := filepath.Join(outDir, name)
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		rep.Files = append(rep.Files, p)
		return nil
	}
	for _, f := range res.Files {
		if err := write(f.Name, f.Data); err != nil {
			return err
		}
	}
	for _, name := range protoNames {
		if err := write(name, protoData[name]); err != nil {
			return err
		}
	}
	if run.apply {
		sd, ar, err := res.Apply(stem)
		if err != nil {
			return fmt.Errorf("-apply: %w", err)
		}
		data, err := sceneformat.Encode(sd)
		if err != nil {
			return fmt.Errorf("-apply: %w", err)
		}
		if err := write(stem+".scene.yaml", data); err != nil {
			return err
		}
		rep.Scene = filepath.Join(outDir, stem+".scene.yaml")
		rep.Objects = ar.ObjectsPlaced
	}

	for i, l := range res.Kiln {
		st := l.Stats
		if i == 0 {
			doc.Stats.SurfaceTriangles, doc.Stats.SurfaceArea = st.SurfaceTriangles, st.SurfaceArea
		}
		doc.Stats.TargetCount += st.TargetCount
		doc.Stats.Attempts += st.Attempts
		doc.Stats.PlacedCount += st.PlacedCount
	}
	doc.Layers = res.Kiln
	doc.File = run.out
	doc.Bytes = len(res.Files[0].Data)
	doc.Placement = rep
	return a.FinishReport(run.asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		total := 0
		for _, l := range rep.Layers {
			total += l.NSGo
			fmt.Fprintf(w, "%s: %d points here (kiln %d) through %s\n", l.Name, l.NSGo, l.Kiln, strings.Join(l.Steps, ", "))
		}
		for _, n := range rep.Notes {
			where := n.Option
			if n.Layer != "" {
				where = n.Layer + " " + n.Option
			}
			fmt.Fprintf(w, "%s %s: %s\n", n.Handling, where, n.Detail)
		}
		fmt.Fprintf(w, "wrote %s for NSGo Game (%d layers, %d points on %s, %d prototypes, terrain %s)\n", run.out, len(rep.Layers), total, run.surface, len(protoNames), rep.Terrain)
		if rep.Scene != "" {
			fmt.Fprintf(w, "applied %d objects -> %s\n", rep.Objects, rep.Scene)
		}
	})
}

// protoName names an asset's prototype <stem>.<asset name>.glb, the asset name being its file name up to the first dot with anything but letters, digits, - and _ replaced, and numbered when two assets share it.
func protoName(stem, asset string, used map[string]bool) string {
	b := filepath.Base(asset)
	if i := strings.IndexByte(b, '.'); i > 0 {
		b = b[:i]
	}
	b = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, b)
	name := stem + "." + b + ".glb"
	for n := 2; used[name]; n++ {
		name = fmt.Sprintf("%s.%s-%d.glb", stem, b, n)
	}
	used[name] = true
	return name
}
