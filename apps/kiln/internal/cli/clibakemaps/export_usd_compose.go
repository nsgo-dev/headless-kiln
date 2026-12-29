package clibakemaps

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// usdCompositionInput is what export -usd-variants reads beside the scene: its .glb and .gltf models, by path from the scene's directory in document order, the .glb models it loads with the face decals under their MSFT_lod alternates laid out beside their finest nodes, with their import sidecars, and what it reports.
type UsdCompositionInput struct {
	sc          *sceneclothedit1.Scene
	models      []string
	unpacked    map[string][]byte
	Diagnostics []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
}

// loadExportScene loads the scene or model file export writes, a model through a wrapper scene of it alone. With variants, for a .glb output, the parts keep their models' KHR_materials_variants. With comp, a .glb model with face decals under its MSFT_lod alternates loads with the decals' coarser levels as Part.LODs too, as the lod variant set writes them.
func LoadExportScene(path string, comp *UsdCompositionInput, variants bool) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	load := climesh.LoadMeshInput
	if variants {
		load = climesh.LoadMeshInputVariants
	}
	sc, ds, err := load(path)
	if comp == nil || err != nil || diag.HasErrors(ds) || sc.Doc == nil {
		return sc, ds, err
	}
	comp.sc, comp.unpacked = sc, map[string][]byte{}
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
		data, err := comp.read(m)
		if err != nil {
			return nil, nil, err
		}
		unpacked, err := scenelod.UnpackLODDecals(data)
		if err != nil || bytes.Equal(unpacked, data) {
			continue
		}
		comp.unpacked[m] = unpacked
		// The sidecar's lods would replace the levels of the file.
		if f, err := importsidecar.Read(abs); err == nil && f != nil && f.Model != nil && len(f.Model.LODs) > 0 {
			f.Model.LODs = nil
			if enc, err := importsettings.Encode(f); err == nil {
				comp.unpacked[m+importsettings.Suffix] = enc
			}
		}
	}
	if len(comp.unpacked) > 0 {
		sc, ds, err = comp.loadWith(comp.unpacked)
		if err != nil || diag.HasErrors(ds) {
			return sc, ds, err
		}
		comp.sc = sc
	}
	for _, obj := range dropSplitLODs(sc.Built) {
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

// dropSplitLODs leaves the drawables of b whose coarser levels do not draw its parts one for one with their materials, which the lod variant set cannot write, their finest level alone, and returns their objects.
func dropSplitLODs(b *scenemodel.Built) []string {
	var dropped []string
	for _, d := range b.Drawables {
		if d == nil || !slices.ContainsFunc(d.Parts, func(p scenemodel.Part) bool {
			return len(p.LODs) > 1 && slices.ContainsFunc(p.LODs[1:], func(lv scenemodel.PartLOD) bool {
				return len(lv.Mesh.Positions) == 0 || lv.Material != nil || len(lv.Extra) > 0
			})
		}) {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].LODs = nil
		}
		dropped = append(dropped, d.Object)
	}
	return dropped
}

// loadWith loads the scene again, as LoadMeshInput did, with files in place of the files of the same paths.
func (c *UsdCompositionInput) loadWith(files map[string][]byte) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return climesh.FinestLevels(sceneclothedit1.LoadBytes(c.sc.Path, c.sc.Data, scenecore2.LoadOptions{FS: scenelod.ReplaceFS(c.sc.Fsys, files)}))
}

// read returns the model file m, a path from the scene's directory, as the scene loaded it.
func (c *UsdCompositionInput) read(m string) ([]byte, error) {
	return fs.ReadFile(c.sc.Fsys, path.Clean(m))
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
			if data, err = c.read(m); err != nil {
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
		dropSplitLODs(vsc.Built)
		out = append(out, scenecore.USDVariant{Name: name, Built: vsc.Built})
	}
	return out, nil
}
