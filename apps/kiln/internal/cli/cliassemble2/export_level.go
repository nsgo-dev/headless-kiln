package cliassemble2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/worldpartition"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// runExportLevel is export -level: the scene's prototypes and each engine's level in l.outDir. set names the flags given, of which -level takes only its own and -json.
func RunExportLevel(a *App, l clibakemaps.LevelFlags, set map[string]bool, scenePath string, asJSON bool) error {
	var other []string
	for name := range set {
		if !slices.Contains([]string{"level", "out-dir", "instance-threshold", "usd-layers", "unitypackage", "unity-root", "data-layers", "partition", "cell-budget", "json"}, name) {
			other = append(other, "-"+name)
		}
	}
	if len(other) > 0 {
		sort.Strings(other)
		return clicore.Usagef("-level writes a level directory and takes only -out-dir, -instance-threshold, -usd-layers, -unitypackage, -unity-root, -data-layers, -partition, -cell-budget and -json, not %s", strings.Join(other, ", "))
	}
	var engines []string
	for _, e := range clicore.SplitClipList(l.Engines) {
		e = strings.ToLower(e)
		if !slices.Contains(authormeshislands.LevelEngines, e) {
			return clicore.Usagef("-level %q: want %s", e, strings.Join(authormeshislands.LevelEngines, ", "))
		}
		if !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	if len(engines) == 0 {
		return clicore.Usagef("-level needs at least one of %s", strings.Join(authormeshislands.LevelEngines, ", "))
	}
	usdLayers, err := climesh.ParseListFlag("-usd-layers", *l.UsdLayers)
	if err != nil {
		return err
	}
	if len(usdLayers) > 0 && !slices.Contains(engines, "usd") {
		return clicore.Usagef("-usd-layers needs -level usd")
	}
	for _, p := range usdLayers {
		if !slices.Contains(authormeshislands.LevelUSDLayers, p) {
			return clicore.Usagef("-usd-layers %q: want %s", p, strings.Join(authormeshislands.LevelUSDLayers, ", "))
		}
	}
	if err := l.Unity.Check(slices.Contains(engines, "unity"), "-level unity", "Assets/Kiln/"+clicore.SceneBase(scenePath)); err != nil {
		return err
	}
	var dataLayers []authormeshislands.LevelDataLayerRule
	if l.DataLayers != "" {
		if !slices.Contains(engines, "nsgo") {
			return clicore.Usagef("-data-layers needs -level nsgo")
		}
		if dataLayers, err = authormeshislands.ParseLevelDataLayers(l.DataLayers); err != nil {
			return clicore.Usagef("-data-layers %v", err)
		}
	}
	var partition *worldpartition.Spec
	if l.Partition != "" {
		if !slices.Contains(engines, "nsgo") {
			return clicore.Usagef("-partition needs -level nsgo")
		}
		sp, err := worldpartition.ParseSpec(l.Partition)
		if err != nil {
			return clicore.Usagef("-partition %v", err)
		}
		partition = &sp
	}
	budget, err := clibakemaps.ParseCellBudget(l.CellBudget)
	if err != nil {
		return clicore.Usagef("%v", err)
	}
	if budget > 0 && partition == nil {
		return clicore.Usagef("-cell-budget needs -partition")
	}
	if l.Threshold < 0 {
		return clicore.Usagef("-instance-threshold must be at least 0, got %d", l.Threshold)
	}
	dir := l.OutDir
	if dir == "" {
		dir = filepath.Join("out", clicore.SceneBase(scenePath)+"-level")
	}
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := clibakemaps.ExportLevelResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "export", Diagnostics: ds}, Scene: scenePath, Dir: dir}
	if diag.HasErrors(ds) || sc.Built == nil {
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	files, rep, err := authormeshislands.ExportLevel(sc, authormeshislands.LevelOptions{Name: clicore.SceneBase(scenePath), Engines: engines, InstanceThreshold: l.Threshold, USDLayers: usdLayers, DataLayers: dataLayers})
	if err != nil {
		return fmt.Errorf("export -level: %w", err)
	}
	for _, d := range rep.DataLayerDiagnostics {
		d.File = scenePath
		doc.Diagnostics = append(doc.Diagnostics, d)
	}
	var preview string
	if partition != nil {
		if files, doc.Partition, preview, err = clibakemaps.PartitionLevel(files, clicore.SceneBase(scenePath), *partition, budget); err != nil {
			return fmt.Errorf("export -level: %w", err)
		}
		for i := range rep.Engines {
			if rep.Engines[i].Engine == "nsgo" {
				rep.Engines[i].Files = append(rep.Engines[i].Files, preview)
			}
		}
		for _, d := range doc.Partition.Diagnostics {
			d.File = scenePath
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := mediaexr.WriteFile(filepath.Join(dir, f.Name), f.Data); err != nil {
			return err
		}
	}
	// Each prototype with animation clips or a skin gets its import settings, for the engines that have them, beside its .glb as clip import-settings writes them. A static prop's would hold no clips, root motion or avatar, only what the engines default to, so it gets none and the placement files never name them.
	glbs := make([][]byte, len(rep.Prototypes))
	for pi, p := range rep.Prototypes {
		glb, err := os.ReadFile(filepath.Join(dir, p.File))
		if err != nil {
			return err
		}
		rigged, err := levelPrototypeRigged(glb)
		if err != nil {
			return fmt.Errorf("export -level %s: %w", p.File, err)
		}
		if rigged {
			glbs[pi] = glb
		}
	}
	for ei, engine := range engines {
		if engine == "usd" {
			// A USD stage pulls its prototypes in by reference and needs no import settings.
			continue
		}
		for pi := range rep.Prototypes {
			p := &rep.Prototypes[pi]
			if glbs[pi] == nil {
				continue
			}
			glbPath := filepath.Join(dir, p.File)
			written, _, err := clibakemaps.WriteImportSettings([]string{engine}, glbs[pi], glbPath, 0, "")
			if err != nil {
				return fmt.Errorf("export -level %s: %w", p.File, err)
			}
			for _, w := range written {
				rel, err := filepath.Rel(dir, w)
				if err != nil {
					return err
				}
				rel = filepath.ToSlash(rel)
				rep.Engines[ei].Files = append(rep.Engines[ei].Files, rel)
				p.ImportSettings = append(p.ImportSettings, rel)
			}
		}
	}
	doc.LevelReport = rep
	if l.Unity.File != "" {
		// The package holds what a Unity project needs of the level: the prototypes, the Unity placement file and editor script, and the import settings of the rigged prototypes.
		files := []string{}
		for _, p := range rep.Prototypes {
			files = append(files, p.File)
		}
		for _, e := range rep.Engines {
			if e.Engine == "unity" {
				files = append(files, e.Files...)
			}
		}
		if err := l.Unity.Pack(dir, files); err != nil {
			return fmt.Errorf("export -level: %w", err)
		}
		doc.UnityPackage = l.Unity.File
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s: %d prototype(s), %d instance(s), %d node(s)\n", dir, len(rep.Prototypes), rep.Instances, rep.Nodes)
		for _, p := range rep.Prototypes {
			fmt.Fprintf(a.Stdout, "  %s x%d (%d triangles) <- %s\n", p.File, p.Instances, p.Triangles, p.Source)
			if len(p.ImportSettings) > 0 {
				fmt.Fprintf(a.Stdout, "    import settings: %s\n", strings.Join(p.ImportSettings, ", "))
			}
		}
		for _, n := range rep.Notes {
			fmt.Fprintf(a.Stdout, "note: %s\n", n)
		}
		for _, e := range rep.Engines {
			fmt.Fprintf(a.Stdout, "%s: %s\n", e.Engine, strings.Join(e.Files, ", "))
			for _, n := range e.Notes {
				fmt.Fprintf(a.Stdout, "  note: %s\n", n)
			}
		}
		for _, d := range rep.DataLayers {
			editor := ""
			if d.EditorOnly {
				editor = ", editor-only"
			}
			fmt.Fprintf(a.Stdout, "data layer %s (%s%s): %s\n", d.Name, d.State, editor, strings.Join(d.Objects, ", "))
		}
		if doc.Partition != nil {
			clibakemaps.PrintPartition(a.Stdout, doc.Partition, preview)
		}
		if doc.UnityPackage != "" {
			fmt.Fprintf(a.Stdout, "unitypackage: %s\n", doc.UnityPackage)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// levelPrototypeRigged reports whether a prototype's .glb has animation clips or a skin, the only prototypes whose engine import settings carry anything: clips with their loops and root motion, a skeleton for Unity's avatar.
func levelPrototypeRigged(glb []byte) (bool, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return false, err
	}
	return len(doc.Animations) > 0 || len(doc.Skins) > 0, nil
}
