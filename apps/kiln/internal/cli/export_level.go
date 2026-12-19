package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

// levelFlags are the export flags -level takes.
type levelFlags struct {
	engines   string
	outDir    string
	threshold int
	// usdLayers is -usd-layers, which export defines for its .usda and .usdz outputs too.
	usdLayers *string
}

func (l *levelFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&l.engines, "level", "", "write the scene as an engine level in -out-dir instead of one file: each distinct prototype once as a .glb with its import settings, placed by comma-separated `engines`: unity (<name>.unity.json and the editor script <name>.unity.cs), unreal (<name>.unreal.json and <name>.unreal.py), godot (<name>.tscn), nsgo (<name>.scene.yaml) or usd (<name>.level.usda referencing a <prototype>.usda layer of each prototype, instanceable where it is placed more than once)")
	fs.StringVar(&l.outDir, "out-dir", "", "-level: output `directory` (default out/<scene name>-level)")
	fs.IntVar(&l.threshold, "instance-threshold", authormeshislands.DefaultLevelInstanceThreshold, "-level unreal: draw a prototype placed more than `N` times from one Hierarchical Instanced Static Mesh component")
}

type exportLevelResult struct {
	result
	Scene string `json:"scene"`
	Dir   string `json:"dir"`
	authormeshislands.LevelReport
}

// runExportLevel is export -level: the scene's prototypes and each engine's level in l.outDir. set names the flags given, of which -level takes only its own and -json.
func runExportLevel(a *app, l levelFlags, set map[string]bool, scenePath string, asJSON bool) error {
	var other []string
	for name := range set {
		if !slices.Contains([]string{"level", "out-dir", "instance-threshold", "usd-layers", "json"}, name) {
			other = append(other, "-"+name)
		}
	}
	if len(other) > 0 {
		sort.Strings(other)
		return usagef("-level writes a level directory and takes only -out-dir, -instance-threshold, -usd-layers and -json, not %s", strings.Join(other, ", "))
	}
	var engines []string
	for _, e := range splitClipList(l.engines) {
		e = strings.ToLower(e)
		if !slices.Contains(authormeshislands.LevelEngines, e) {
			return usagef("-level %q: want %s", e, strings.Join(authormeshislands.LevelEngines, ", "))
		}
		if !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	if len(engines) == 0 {
		return usagef("-level needs at least one of %s", strings.Join(authormeshislands.LevelEngines, ", "))
	}
	usdLayers, err := parseListFlag("-usd-layers", *l.usdLayers)
	if err != nil {
		return err
	}
	if len(usdLayers) > 0 && !slices.Contains(engines, "usd") {
		return usagef("-usd-layers needs -level usd")
	}
	for _, p := range usdLayers {
		if !slices.Contains(authormeshislands.LevelUSDLayers, p) {
			return usagef("-usd-layers %q: want %s", p, strings.Join(authormeshislands.LevelUSDLayers, ", "))
		}
	}
	if l.threshold < 0 {
		return usagef("-instance-threshold must be at least 0, got %d", l.threshold)
	}
	dir := l.outDir
	if dir == "" {
		dir = filepath.Join("out", sceneBase(scenePath)+"-level")
	}
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := exportLevelResult{result: result{Version: jsonVersion, Command: "export", Diagnostics: ds}, Scene: scenePath, Dir: dir}
	if diag.HasErrors(ds) || sc.Built == nil {
		return a.finish(asJSON, &doc, &doc.result)
	}
	files, rep, err := authormeshislands.ExportLevel(sc, authormeshislands.LevelOptions{Name: sceneBase(scenePath), Engines: engines, InstanceThreshold: l.threshold, USDLayers: usdLayers})
	if err != nil {
		return fmt.Errorf("export -level: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := mediaexr.WriteFile(filepath.Join(dir, f.Name), f.Data); err != nil {
			return err
		}
	}
	// Each prototype's import settings, for the engines that have them, go beside its .glb as clip import-settings writes them.
	for ei, engine := range engines {
		if engine == "usd" {
			// A USD stage pulls its prototypes in by reference and needs no import settings.
			continue
		}
		for _, p := range rep.Prototypes {
			glbPath := filepath.Join(dir, p.File)
			glb, err := os.ReadFile(glbPath)
			if err != nil {
				return err
			}
			written, _, err := writeImportSettings([]string{engine}, glb, glbPath, 0)
			if err != nil {
				return fmt.Errorf("export -level %s: %w", p.File, err)
			}
			for _, w := range written {
				rel, err := filepath.Rel(dir, w)
				if err != nil {
					return err
				}
				rep.Engines[ei].Files = append(rep.Engines[ei].Files, filepath.ToSlash(rel))
			}
		}
	}
	doc.LevelReport = rep
	if !asJSON {
		fmt.Fprintf(a.stdout, "%s: %d prototype(s), %d instance(s), %d node(s)\n", dir, len(rep.Prototypes), rep.Instances, rep.Nodes)
		for _, p := range rep.Prototypes {
			fmt.Fprintf(a.stdout, "  %s x%d (%d triangles) <- %s\n", p.File, p.Instances, p.Triangles, p.Source)
		}
		for _, n := range rep.Notes {
			fmt.Fprintf(a.stdout, "note: %s\n", n)
		}
		for _, e := range rep.Engines {
			fmt.Fprintf(a.stdout, "%s: %s\n", e.Engine, strings.Join(e.Files, ", "))
			for _, n := range e.Notes {
				fmt.Fprintf(a.stdout, "  note: %s\n", n)
			}
		}
	}
	return a.finish(asJSON, &doc, &doc.result)
}
