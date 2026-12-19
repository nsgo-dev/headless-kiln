package clibakemaps

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// usdCompositionInput is what export -usd-variants reads beside the scene: its .glb and .gltf models, by path from the scene's directory in document order, the .glb models whose MSFT_lod alternates it loads laid out beside their finest nodes, with their import sidecars, and what it reports.
type UsdCompositionInput struct {
	path        string
	sc          *sceneclothedit1.Scene
	models      []string
	unpacked    map[string][]byte
	Diagnostics []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
}

// loadExportScene loads the scene export writes. With comp, a .glb model whose LOD chain is MSFT_lod alternates, which NSGo Game does not load (https://github.com/nsgo-dev/nsgo-game/issues/3918), loads with its coarser levels as Part.LODs, as the lod variant set writes them.
func LoadExportScene(path string, comp *UsdCompositionInput) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if comp == nil || err != nil || diag.HasErrors(ds) || sc.Doc == nil {
		return sc, ds, err
	}
	comp.path, comp.sc, comp.unpacked = path, sc, map[string][]byte{}
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			m := objs[i].Model
			if ext := strings.ToLower(filepath.Ext(m)); (ext == ".glb" || ext == ".gltf") && !slices.Contains(comp.models, m) {
				comp.models = append(comp.models, m)
			}
			walk(objs[i].Children)
		}
	}
	for _, l := range sc.Doc.Layers {
		walk(l.Objects)
	}
	for _, m := range comp.models {
		if !strings.EqualFold(filepath.Ext(m), ".glb") {
			continue
		}
		abs := filepath.Join(sc.Dir, filepath.FromSlash(m))
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, nil, err
		}
		unpacked, chains, err := scenelod.UnpackGLBLODs(data)
		if err != nil || !chains.MSFT || len(chains.Bases) == 0 {
			continue
		}
		comp.unpacked[m] = unpacked
		// The sidecar's lods name the levels by the names they load without, as loadUnpackedGLB leaves them out.
		if f, err := importsidecar.Read(abs); err == nil && f != nil && f.Model != nil && len(f.Model.LODs) > 0 {
			f.Model.LODs = nil
			if enc, err := importsettings.Encode(f); err == nil {
				comp.unpacked[m+importsettings.Suffix] = enc
			}
		}
	}
	if len(comp.unpacked) == 0 {
		return sc, ds, nil
	}
	sc, ds, err = comp.loadWith(comp.unpacked)
	if err != nil || diag.HasErrors(ds) {
		return sc, ds, err
	}
	comp.sc = sc
	for _, obj := range scenelod.PackLODDrawables(sc.Built) {
		comp.Diagnostics = append(comp.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     path,
			Object:   obj,
			Message:  fmt.Sprintf("%s: its LOD levels do not pair part by part, so the USD output writes its finest level alone", obj),
			Fix:      "give every level the finest level's parts and materials, as kiln lodgen writes them",
		})
	}
	return sc, ds, nil
}

// loadWith loads the scene again with files in place of the files of the same paths.
func (c *UsdCompositionInput) loadWith(files map[string][]byte) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return sceneclothedit1.Load(c.path, scenecore2.LoadOptions{FS: scenelod.ReplaceFS(os.DirFS(c.sc.Dir), files)})
}

// variants loads the scene once per KHR_materials_variants variant of its models, every model with the variant drawing it (author.SelectGLBVariant), for scene.SolidOptions.USDVariants. Variants of the same name in different models are one variant.
func (c *UsdCompositionInput) Variants() ([]scenecore.USDVariant, error) {
	if c == nil || c.sc == nil {
		return nil, nil
	}
	type model struct {
		path  string
		data  []byte
		names []string
	}
	var models []model
	var names []string
	for _, m := range c.models {
		data, ok := c.unpacked[m]
		if !ok {
			var err error
			if data, err = os.ReadFile(filepath.Join(c.sc.Dir, filepath.FromSlash(m))); err != nil {
				return nil, err
			}
		}
		infos, err := authorbuild.ListGLBVariants(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m, err)
		}
		if len(infos) == 0 {
			continue
		}
		md := model{path: m, data: data}
		for _, in := range infos {
			md.names = append(md.names, in.Name)
			if !slices.Contains(names, in.Name) {
				names = append(names, in.Name)
			}
		}
		models = append(models, md)
	}
	var out []scenecore.USDVariant
	for _, name := range names {
		files := maps.Clone(c.unpacked)
		for _, m := range models {
			if !slices.Contains(m.names, name) {
				continue
			}
			sel, err := authorbuild.SelectGLBVariant(m.data, name)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.path, err)
			}
			files[m.path] = sel
		}
		vsc, ds, err := c.loadWith(files)
		if err == nil && diag.HasErrors(ds) {
			err = fmt.Errorf("%s", ds[slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Error })].Message)
		}
		if err != nil {
			return nil, fmt.Errorf("variant %q: %w", name, err)
		}
		if len(c.unpacked) > 0 {
			scenelod.PackLODDrawables(vsc.Built)
		}
		out = append(out, scenecore.USDVariant{Name: name, Built: vsc.Built})
	}
	return out, nil
}
